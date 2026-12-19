package core

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"cicd/internal/model"
	"cicd/internal/store"
	"cicd/internal/util"
)

const (
	SettingMaxConcurrentBuilds = "max_concurrent_builds"
	MinConcurrentBuilds        = 1
	MaxConcurrentBuildsLimit   = 20
)

type Engine struct {
	Store   *store.Store
	Git     *GitService
	Docker  *DockerService
	Deploy  *DeployService
	limiter *buildLimiter
	cancels sync.Map // buildID -> context.CancelFunc
}

func NewEngine(st *store.Store, root, keyDir string) *Engine {
	d := &DockerService{}
	max := MinConcurrentBuilds
	if v := st.GetSetting(SettingMaxConcurrentBuilds); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= MinConcurrentBuilds && n <= MaxConcurrentBuildsLimit {
			max = n
		}
	}
	_ = st.SetSetting(SettingMaxConcurrentBuilds, strconv.Itoa(max))
	return &Engine{
		Store:   st,
		Git:     &GitService{Store: st, Root: root + "/workspaces", KeyDir: keyDir},
		Docker:  d,
		Deploy:  &DeployService{Store: st, KeyDir: keyDir, Docker: d},
		limiter: newBuildLimiter(max),
	}
}

func (e *Engine) MaxConcurrentBuilds() int { return e.limiter.value() }

func (e *Engine) SetMaxConcurrentBuilds(n int) error {
	if n < MinConcurrentBuilds || n > MaxConcurrentBuildsLimit {
		return fmt.Errorf("同时构建数量需在 %d 到 %d 之间", MinConcurrentBuilds, MaxConcurrentBuildsLimit)
	}
	if err := e.Store.SetSetting(SettingMaxConcurrentBuilds, strconv.Itoa(n)); err != nil {
		return err
	}
	e.limiter.setMax(n)
	return nil
}

func (e *Engine) Start(buildID int64) {
	// 同一项目只保留最新一次构建：先取消该项目其它排队/运行中的构建。
	if b, err := e.Store.GetBuild(buildID); err == nil {
		oldIDs, _ := e.Store.ListActiveBuildIDsByProject(b.ProjectID, buildID)
		for _, id := range oldIDs {
			_ = e.Cancel(id)
		}
	}
	go e.run(buildID)
}

func (e *Engine) Cancel(buildID int64) error {
	b, err := e.Store.GetBuild(buildID)
	if err != nil {
		return err
	}
	if b.Status != "running" && b.Status != "queued" {
		return fmt.Errorf("构建已结束，无法取消")
	}
	if v, ok := e.cancels.Load(buildID); ok {
		v.(context.CancelFunc)()
	}
	// 立即把当前运行步骤标记为取消，剩余步骤标记为跳过。
	steps, _ := e.Store.ListBuildSteps(buildID)
	for _, st := range steps {
		if st.Status == "running" {
			_ = e.Store.UpdateBuildStep(st.ID, "canceled", "", util.Now())
		} else if st.Status == "pending" {
			_ = e.Store.UpdateBuildStep(st.ID, "skipped", "", "")
		}
	}
	_ = e.Store.UpdateBuildStatus(buildID, "canceled")
	return nil
}

func (e *Engine) IsRunning(buildID int64) bool {
	b, err := e.Store.GetBuild(buildID)
	return err == nil && (b.Status == "running" || b.Status == "queued")
}

// logWriter 把命令输出实时追加到数据库，前端轮询即可看到日志
type logWriter struct {
	st     *store.Store
	stepID int64
	buf    strings.Builder
	mu     sync.Mutex
}

func (w *logWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf.Write(p)
	// 每遇到换行就刷新一次，前端轮询时能看到终端的实时输出；
	// 没有换行的长输出（如进度条）达到 2048 字节也刷新一次。
	if strings.ContainsRune(w.buf.String(), '\n') || w.buf.Len() >= 2048 {
		w.flush()
	}
	return len(p), nil
}
func (w *logWriter) flush() {
	if w.buf.Len() == 0 {
		return
	}
	_ = w.st.AppendStepOutput(w.stepID, w.buf.String())
	w.buf.Reset()
}
func (w *logWriter) Log(s string) {
	_, _ = w.Write([]byte(s + "\n"))
}
func (w *logWriter) Close() { w.mu.Lock(); w.flush(); w.mu.Unlock() }

func (e *Engine) run(buildID int64) {
	e.limiter.acquire()
	defer e.limiter.release()
	b, err := e.Store.GetBuild(buildID)
	if err != nil {
		return
	}
	if b.Status == "canceled" {
		return
	}
	p, err := e.Store.GetProject(b.ProjectID)
	if err != nil {
		return
	}
	pipe, err := e.Store.GetPipeline(b.PipelineID)
	if err != nil {
		_ = e.Store.UpdateBuildStatus(buildID, "failed")
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	e.cancels.Store(buildID, cancel)
	defer func() { cancel(); e.cancels.Delete(buildID) }()

	_ = e.Store.UpdateBuildStatus(buildID, "running")
	log := func(s string) { e.logOnly(buildID, s) }

	// ---- 自动步骤：拉取源码 ----
	coID, _ := e.Store.CreateBuildStep(&model.BuildStep{
		BuildID: buildID, StepID: "checkout", Name: "拉取源码", Type: "checkout",
		Status: "running", Command: "git clone " + p.GitURL, StartedAt: util.Now(),
	})
	cw := &logWriter{st: e.Store, stepID: coID}
	ws, commit, err := e.Git.Checkout(ctx, p, buildID, b.Branch, cw.Log)
	if commit != "" {
		_ = e.Store.UpdateBuildResult(buildID, commit, b.ImageTag)
	}
	cw.Close()
	if err != nil {
		cw.Log("ERROR: " + err.Error())
		_ = e.Store.UpdateBuildStep(coID, "failed", "", util.Now())
		e.fail(buildID, pipe, 0)
		return
	}
	_ = e.Store.UpdateBuildStep(coID, "success", "", util.Now())

	tag := ""
	if p.ImageName != "" {
		tag = fmt.Sprintf("%s:b%d-%s", strings.TrimSpace(p.ImageName), buildID, commit)
		_ = e.Store.UpdateBuildResult(buildID, commit, tag)
	}

	// 预先创建所有步骤（pending），失败/取消时剩余步骤会显示为 skipped
	stepIDs := make([]int64, len(pipe.Steps))
	for i, step := range pipe.Steps {
		id, err := e.Store.CreateBuildStep(&model.BuildStep{
			BuildID: buildID, StepID: step.ID, Name: step.Name, Type: step.Type,
			Status: "pending", Command: stepDesc(step),
		})
		if err == nil {
			stepIDs[i] = id
		}
	}

	failed := false
	for i, step := range pipe.Steps {
		if ctx.Err() != nil {
			break
		}
		stID := stepIDs[i]
		if stID == 0 {
			failed = true
			break
		}
		_ = e.Store.UpdateBuildStep(stID, "running", util.Now(), "")
		w := &logWriter{st: e.Store, stepID: stID}
		w.Log("开始步骤: " + step.Name)
		var stepErr error
		switch step.Type {
		case "script":
			stepErr = e.runScript(ctx, ws, step.Command, w)
		case "docker_build":
			if tag == "" {
				stepErr = fmt.Errorf("项目未配置镜像名称 image_name，无法构建 Docker 镜像")
			} else {
				stepErr = e.Docker.Build(ctx, ws, step.Dockerfile, step.Context, tag, w.Log)
			}
		case "http_request":
			stepErr = e.runHTTPRequest(ctx, step, b, p, w.Log)
		case "remote_shell":
			stepErr = e.runRemoteShell(ctx, step, b, p, w.Log)
		case "deploy":
			if tag == "" {
				stepErr = fmt.Errorf("没有可用的镜像 tag，请先配置并执行 docker_build 步骤")
			} else {
				_, stepErr = e.Deploy.Deploy(p, b, tag, b.Operator, step.ServerIDs, w.Log)
			}
		default:
			stepErr = fmt.Errorf("未知步骤类型: %s", step.Type)
		}
		w.Close()
		if stepErr != nil {
			w.Log("ERROR: " + stepErr.Error())
			_ = e.Store.UpdateBuildStep(stID, "failed", "", util.Now())
			failed = true
			break
		}
		w.Log("步骤成功")
		_ = e.Store.UpdateBuildStep(stID, "success", "", util.Now())
		_ = i
	}

	if ctx.Err() != nil {
		_ = e.Store.UpdateBuildStatus(buildID, "canceled")
		e.markRemainingSkipped(buildID)
		return
	}
	if failed {
		e.fail(buildID, pipe, 0)
		return
	}
	_ = e.Store.UpdateBuildStatus(buildID, "success")
	log("构建完成: " + tag)
	// 构建完成后清理本地镜像副本（远端已有），避免占用磁盘
	if tag != "" {
		e.Docker.RemoveLocal(tag)
	}
}

func (e *Engine) runScript(ctx context.Context, dir, command string, w *logWriter) error {
	if strings.TrimSpace(command) == "" {
		w.Log("（无指令，跳过）")
		return nil
	}
	// 像终端一样回显工作目录与脚本内容，输出随后实时追加
	w.Log("工作目录: " + dir)
	w.Log("$ " + strings.TrimRight(strings.ReplaceAll(command, "\r\n", "\n"), "\n"))
	// 整块交给同一个 shell 执行，保证多行脚本间共享 export / cd / 函数等状态。
	// Unix 使用 bash；Windows 默认使用 cmd.exe，避免强制依赖 bash。
	cmd, cleanup, shell, err := buildScriptCommand(ctx, command)
	if err != nil {
		w.Log("创建脚本命令失败: " + err.Error())
		return err
	}
	defer cleanup()
	w.Log("Shell: " + shell)
	cmd.Dir = dir
	cmd.Stdout = w
	cmd.Stderr = w
	if err := cmd.Run(); err != nil {
		w.Log("脚本退出码非零: " + err.Error())
	}
	return err
}

// logOnly 往构建写一条不包含步骤的全局日志（复用一个隐藏步骤）
func (e *Engine) logOnly(buildID int64, s string) {
	steps, err := e.Store.ListBuildSteps(buildID)
	if err != nil || len(steps) == 0 {
		return
	}
	w := &logWriter{st: e.Store, stepID: steps[len(steps)-1].ID}
	w.Log(s)
	w.Close()
}

func (e *Engine) fail(buildID int64, pipe *model.Pipeline, from int) {
	_ = e.Store.UpdateBuildStatus(buildID, "failed")
	e.markRemainingSkipped(buildID)
}

func (e *Engine) markRemainingSkipped(buildID int64) {
	steps, _ := e.Store.ListBuildSteps(buildID)
	for _, st := range steps {
		if st.Status == "pending" {
			_ = e.Store.UpdateBuildStep(st.ID, "skipped", "", "")
		}
	}
}

func stepDesc(s model.Step) string {
	switch s.Type {
	case "script":
		return s.Command
	case "http_request":
		method := strings.ToUpper(strings.TrimSpace(s.Method))
		if method == "" {
			method = "GET"
		}
		return method + " " + s.URL
	case "remote_shell":
		return s.Command
	case "docker_build":
		return "docker build -f " + s.Dockerfile + " -t <image>:<tag> " + s.Context
	case "deploy":
		if len(s.ServerIDs) > 0 {
			return fmt.Sprintf("部署镜像到 %d 台指定服务器（保留最近 %d 个版本）", len(s.ServerIDs), KeepVersions)
		}
		return "部署镜像到项目所有服务器（保留最近 " + strconvI(KeepVersions) + " 个版本）"
	}
	return s.Type
}

func strconvI(i int) string { return fmt.Sprintf("%d", i) }

var _ = time.Now
