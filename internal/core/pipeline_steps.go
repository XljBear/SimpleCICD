package core

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"cicd/internal/model"
	"cicd/internal/util"
)

func stepPathKey(path []int) string {
	parts := make([]string, len(path))
	for i, v := range path {
		parts[i] = strconv.Itoa(v)
	}
	return strings.Join(parts, ".")
}

func appendStepPath(path []int, i int) []int {
	out := make([]int, len(path), len(path)+1)
	copy(out, path)
	return append(out, i)
}

// createBuildSteps 创建一组步骤的构建记录，prefix 用于区分主流水线和失败流水线。
func (e *Engine) createBuildSteps(buildID int64, steps []model.Step, p *model.Project, prefix []int, out map[string]int64, red *redactor) {
	for i, step := range steps {
		path := appendStepPath(prefix, i)
		desc := e.stepDesc(step, p)
		if red != nil {
			desc = red.Redact(desc)
		}
		id, err := e.Store.CreateBuildStep(&model.BuildStep{
			BuildID: buildID, StepID: step.ID, Name: step.Name, Type: step.Type,
			Status: "pending", Command: desc,
		})
		if err == nil {
			out[stepPathKey(path)] = id
		}
	}
}

// runSteps 顺序执行一组步骤，失败时立即返回由调用方决定是否执行失败流水线。
func (e *Engine) runSteps(ctx context.Context, steps []model.Step, p *model.Project, b *model.Build, ws, tag string, ids map[string]int64, prefix []int, red *redactor) (string, bool, error) {
	for i, step := range steps {
		if ctx.Err() != nil {
			return tag, false, ctx.Err()
		}
		path := appendStepPath(prefix, i)
		stID := ids[stepPathKey(path)]
		if stID == 0 {
			return tag, true, fmt.Errorf("步骤 %s 的构建记录创建失败", step.Name)
		}

		_ = e.Store.UpdateBuildStep(stID, "running", util.Now(), "")
		w := &logWriter{st: e.Store, stepID: stID, red: red}
		w.Log("开始步骤: " + step.Name)

		var stepErr error
		tag, stepErr = e.executeStep(ctx, step, p, b, ws, tag, w)
		if stepErr != nil {
			w.Log("ERROR: " + stepErr.Error())
			w.Close()
			_ = e.Store.UpdateBuildStep(stID, "failed", "", util.Now())
			return tag, true, stepErr
		}

		w.Log("步骤成功")
		w.Close()
		_ = e.Store.UpdateBuildStep(stID, "success", "", util.Now())
	}
	return tag, false, nil
}

func (e *Engine) executeStep(ctx context.Context, step model.Step, p *model.Project, b *model.Build, ws, tag string, w *logWriter) (string, error) {
	switch step.Type {
	case "script":
		vars := e.stepTemplateVarsWithProject(b, p)
		dir := renderStepTemplate(step.WorkingDir, vars)
		command := renderStepTemplate(step.Command, vars)
		return tag, e.runScript(ctx, dir, command, w)
	case "docker_build":
		if tag == "" {
			return tag, fmt.Errorf("项目未配置镜像名称 image_name，无法构建 Docker 镜像")
		}
		return tag, e.Docker.Build(ctx, ws, step.Dockerfile, step.Context, tag, w.Log)
	case "http_request":
		return tag, e.runHTTPRequest(ctx, step, b, p, w.Log)
	case "remote_shell":
		return tag, e.runRemoteShell(ctx, step, b, p, w.Log)
	case "registry_push":
		return tag, e.runRegistryPush(ctx, step, p, b, tag, w.Log)
	case "zip_archive":
		vars := e.stepTemplateVarsWithProject(b, p)
		step.SourcePath = renderStepTemplate(step.SourcePath, vars)
		step.ArchivePath = renderStepTemplate(step.ArchivePath, vars)
		step.RemotePath = renderStepTemplate(step.RemotePath, vars)
		return tag, e.runZipArchive(ctx, step, p, ws, w.Log)
	case "transfer_files":
		vars := e.stepTemplateVarsWithProject(b, p)
		step.SourcePath = renderStepTemplate(step.SourcePath, vars)
		step.RemotePath = renderStepTemplate(step.RemotePath, vars)
		return tag, e.runTransferFiles(ctx, step, p, ws, w.Log)
	case "deploy":
		if tag == "" {
			return tag, fmt.Errorf("没有可用的镜像 tag，请先配置并执行 docker_build 步骤")
		}
		// 镜像来源：默认本地 docker save/load；registry 模式远端登录并拉取
		var reg *model.Registry
		var deployTag = tag
		if step.ImageSource == "registry" {
			if step.RegistryID <= 0 {
				return tag, fmt.Errorf("请为部署步骤选择镜像仓库")
			}
			r, err := e.Store.GetRegistry(step.RegistryID)
			if err != nil {
				return tag, fmt.Errorf("镜像仓库不存在: %w", err)
			}
			if !r.Enabled {
				return tag, fmt.Errorf("镜像仓库 %s 已停用", r.Name)
			}
			reg = r
			// 拉取地址与推送默认规则一致：address/namespace/project.image_name:tag
			parts := []string{strings.TrimRight(reg.Address, "/")}
			if ns := strings.Trim(strings.TrimSpace(reg.Namespace), "/"); ns != "" {
				parts = append(parts, ns)
			}
			name := strings.TrimSpace(p.ImageName)
			if name == "" {
				name = strings.TrimSpace(p.Name)
			}
			parts = append(parts, strings.Trim(strings.ToLower(name), "/"))
			tagPart := tag
			if i := strings.LastIndex(tag, ":"); i > 0 && !strings.Contains(tag[i:], "/") {
				tagPart = tag[i+1:]
			}
			deployTag = strings.Join(parts, "/") + ":" + tagPart
		}
		_, err := e.Deploy.Deploy(p, b, deployTag, b.Operator, step.ServerIDs, step.ImageSource, reg, w.Log)
		return tag, err
	default:
		return tag, fmt.Errorf("未知步骤类型: %s", step.Type)
	}
}
