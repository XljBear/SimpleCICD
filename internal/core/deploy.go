package core

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"cicd/internal/model"
	"cicd/internal/store"
	"cicd/internal/util"

	"golang.org/x/crypto/ssh"
)

const (
	SettingKeepVersions  = "keep_versions"
	DefaultKeepVersions  = 7
	MinKeepVersions      = 1
	MaxKeepVersionsLimit = 50
)

// keepVersionsFromStore 返回每台服务器保留的镜像版本数，来自系统设置，非法值回退默认值。
func keepVersionsFromStore(st *store.Store) int {
	if st == nil {
		return DefaultKeepVersions
	}
	if v := st.GetSetting(SettingKeepVersions); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= MinKeepVersions && n <= MaxKeepVersionsLimit {
			return n
		}
	}
	return DefaultKeepVersions
}

// KeepVersions 返回每台服务器保留的镜像版本数。
func (d *DeployService) KeepVersions() int {
	if d == nil {
		return DefaultKeepVersions
	}
	return keepVersionsFromStore(d.Store)
}

// SetKeepVersions 持久化镜像版本保留数量。
func (d *DeployService) SetKeepVersions(n int) error {
	if n < MinKeepVersions || n > MaxKeepVersionsLimit {
		return fmt.Errorf("保留版本数需在 %d 到 %d 之间", MinKeepVersions, MaxKeepVersionsLimit)
	}
	return d.Store.SetSetting(SettingKeepVersions, strconv.Itoa(n))
}

type DeployService struct {
	Store  *store.Store
	KeyDir string
	Docker *DockerService
}

// Deploy 将镜像部署到项目服务器，并返回汇总日志。
// serverIDs 为空时部署到所有启用的服务器；非空时只部署到指定 ID 且仍启用的服务器。
func (d *DeployService) Deploy(p *model.Project, b *model.Build, tag, operator string, serverIDs []int64, imageSource string, reg *model.Registry, log func(string)) (string, error) {
	servers, err := d.Store.ListServers(p.ID)
	if err != nil {
		return "", err
	}
	selected := map[int64]bool{}
	for _, id := range serverIDs {
		if id > 0 {
			selected[id] = true
		}
	}
	var enabled []model.DeployServer
	for _, s := range servers {
		if !s.Enabled {
			continue
		}
		if len(selected) > 0 && !selected[s.ID] {
			continue
		}
		enabled = append(enabled, s)
	}
	if len(enabled) == 0 {
		msg := "没有匹配的可部署服务器（未配置、已停用，或所选服务器不属于该项目），跳过部署"
		log(msg)
		return msg, nil
	}
	var summary strings.Builder
	red := newRedactor(d.Store, p)
	mode := "docker run"
	if p.DeployType == "compose" {
		mode = "docker compose"
	}
	for _, s := range enabled {
		sourceLabel := "本地镜像"
		if imageSource == "registry" {
			sourceLabel = "镜像仓库"
		}
		log(fmt.Sprintf("==== 部署到服务器 %s (%s, 来源: %s) ====", s.Name, mode, sourceLabel))
		out, err := d.deployOne(p, s, tag, imageSource, reg, log)
		safeOut := red.Redact(out)
		summary.WriteString(fmt.Sprintf("[%s] %s\n", s.Name, cut(safeOut, 12000)))
		status := "success"
		if err != nil {
			status = "failed"
			log("部署失败: " + err.Error())
		}
		_, _ = d.Store.CreateRecord(&model.DeployRecord{
			BuildID: b.ID, ProjectID: p.ID, ServerID: s.ID, ServerName: s.Name,
			ImageTag: tag, Action: "deploy", Status: status, Operator: operator, Output: cut(safeOut, 20000),
		})
		if err != nil {
			return summary.String(), fmt.Errorf("服务器 %s 部署失败: %w。%s", s.Name, err, safeOut)
		}
	}
	return summary.String(), nil
}

// Rollback 把某条历史部署记录对应的镜像重新跑起来（不改动版本清单）
func (d *DeployService) Rollback(rec *model.DeployRecord, operator string, log func(string)) (string, error) {
	srv, err := d.Store.GetServer(rec.ServerID)
	if err != nil {
		return "", fmt.Errorf("服务器不存在: %w", err)
	}
	p, err := d.Store.GetProject(rec.ProjectID)
	if err != nil {
		return "", err
	}
	client, err := d.sshClient(p, *srv)
	if err != nil {
		return "", err
	}
	defer client.Close()
	path := p.DeployPath
	if path == "" {
		path = "/opt/cicd/" + util.SafeName(p.Name)
	}
	script := "set -e\nmkdir -p " + shQuote(path) + "\ncd " + shQuote(path) + "\n"
	script += envFileScript(rec.ImageTag)
	if p.DeployType == "compose" {
		compose := p.ComposeFile
		if compose == "" {
			compose = "docker-compose.yml"
		}
		svc := ""
		if p.ComposeService != "" {
			svc = " " + shQuote(p.ComposeService)
		}
		script += fmt.Sprintf(`if ! docker image inspect %s >/dev/null 2>&1; then echo "镜像 %s 在服务器上不存在（可能已被清理）"; exit 1; fi
echo "---- docker compose up (rollback) ----"
if ! docker compose -f %s up -d --no-build%s; then
  echo "ERROR: docker compose up 失败，显示 compose 配置与容器状态以便排查："
  docker compose -f %s config%s || true
  docker compose -f %s ps -a%s || true
  exit 1
fi
docker compose -f %s ps%s
`, shQuote(rec.ImageTag), shQuote(rec.ImageTag), shQuote(compose), svc, shQuote(compose), svc, shQuote(compose), svc, shQuote(compose), svc)
	} else {
		container := d.containerName(p)
		script += fmt.Sprintf(`if ! docker image inspect %s >/dev/null 2>&1; then echo "镜像 %s 在服务器上不存在（可能已被清理）"; exit 1; fi
docker rm -f %s >/dev/null 2>&1 || true
docker run -d --name %s --restart unless-stopped -e APP_IMAGE=%s %s %s
docker ps --filter name=%s --format '{{.ID}} {{.Status}} {{.Ports}}'
`, shQuote(rec.ImageTag), shQuote(rec.ImageTag), shQuote(container), shQuote(container),
			shQuote(rec.ImageTag), portArgs(p.PortMappings), shQuote(rec.ImageTag), shQuote(container))
	}
	log(fmt.Sprintf("回滚服务器 %s 到镜像 %s", srv.Name, rec.ImageTag))
	var outBuf bytes.Buffer
	lw := newStreamLogWriter(log)
	err = d.remote(client, script, io.MultiWriter(&outBuf, lw))
	lw.Close()
	out := cut(outBuf.String(), 20000)
	status := "success"
	if err != nil {
		status = "failed"
		log("回滚失败: " + err.Error())
	}
	red := newRedactor(d.Store, p)
	_, _ = d.Store.CreateRecord(&model.DeployRecord{
		BuildID: rec.BuildID, ProjectID: rec.ProjectID, ServerID: srv.ID, ServerName: srv.Name,
		ImageTag: rec.ImageTag, Action: "rollback", Status: status, Operator: operator, Output: red.Redact(out),
	})
	if err != nil {
		return out, err
	}
	return out, nil
}

// deployOne: 建立连接 -> 获取镜像(本地传输或仓库拉取) -> 远端运行 -> 版本保留
func (d *DeployService) deployOne(p *model.Project, s model.DeployServer, tag, imageSource string, reg *model.Registry, log func(string)) (string, error) {
	client, err := d.sshClient(p, s)
	if err != nil {
		return "", err
	}
	defer client.Close()

	var buf bytes.Buffer
	lw := newStreamLogWriter(log)
	defer lw.Close()
	out := io.MultiWriter(&buf, lw)
	_, _ = fmt.Fprintln(out, "已连接到 "+s.Name)

	if imageSource == "registry" {
		if reg == nil {
			return buf.String(), fmt.Errorf("未配置镜像仓库")
		}
		// 远端登录仓库并拉取镜像
		loginScript := ""
		if reg.Username != "" {
			loginScript = fmt.Sprintf("echo '%s' | docker login --username %s --password-stdin %s\n",
				shQuote(reg.Password), shQuote(reg.Username), shQuote(reg.Address))
		}
		pullScript := loginScript + fmt.Sprintf("docker pull %s\n", shQuote(tag))
		if err := d.remote(client, pullScript, out); err != nil {
			return buf.String(), fmt.Errorf("从镜像仓库拉取失败: %w", err)
		}
		_, _ = fmt.Fprintln(out, "镜像已从仓库拉取到 "+s.Name)
	} else {
		// docker save | 远程 docker load，不依赖外部镜像仓库
		if err := d.transferImage(client, tag, out); err != nil {
			return buf.String(), fmt.Errorf("镜像传输失败: %w", err)
		}
		_, _ = fmt.Fprintln(out, "镜像已传输到 "+s.Name)
	}

	// 远端运行 + 版本保留策略
	script := d.remoteScript(p, s, tag)
	if err := d.remote(client, script, out); err != nil {
		return buf.String(), err
	}
	lw.Close()
	return buf.String(), nil
}

// transferImage 把本地镜像以 tar 流通过 SSH stdin 传给远端 docker load
func (d *DeployService) transferImage(client *ssh.Client, tag string, log io.Writer) error {
	session, err := client.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()
	cmd := exec.Command("docker", "save", tag)
	saveOut, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = log
	if err := cmd.Start(); err != nil {
		return err
	}
	session.Stdin = saveOut
	session.Stdout = log
	session.Stderr = log
	runErr := session.Run("docker load")
	waitErr := cmd.Wait()
	if runErr != nil {
		return runErr
	}
	return waitErr
}

func (d *DeployService) remoteScript(p *model.Project, s model.DeployServer, tag string) string {
	path := p.DeployPath
	if path == "" {
		path = "/opt/cicd/" + util.SafeName(p.Name)
	}
	repo := tag
	if i := strings.LastIndex(tag, ":"); i > 0 {
		repo = tag[:i]
	}
	base := fmt.Sprintf(`set -e
mkdir -p %s
cd %s
touch .versions
grep -vx %s .versions > .versions.next || true
{ printf '%%s\n' %s; cat .versions.next; } > .versions.merged
head -n %d .versions.merged > .versions
rm -f .versions.next .versions.merged
for img in $(docker images --format '{{.Repository}}:{{.Tag}}' | grep -F %s || true); do
  grep -qx "$img" .versions || docker rmi -f "$img" >/dev/null 2>&1 || true
done
echo "当前保留版本:"; cat .versions
`, shQuote(path), shQuote(path), shQuote(tag), shQuote(tag), d.KeepVersions(), shQuote(repo+":"))

	// 把当前镜像 tag 写入 .env：APP_IMAGE 供服务/脚本读取，IMAGE_TAG 兼容既有 compose 文件
	base += envFileScript(tag)

	if p.DeployType == "compose" {
		compose := p.ComposeFile
		if compose == "" {
			compose = "docker-compose.yml"
		}
		svc := ""
		if p.ComposeService != "" {
			svc = " " + shQuote(p.ComposeService)
		}
		base += fmt.Sprintf(`echo "使用镜像 (APP_IMAGE): %s"
echo "---- docker compose up ----"
if ! docker compose -f %s up -d --no-build%s; then
  echo "ERROR: docker compose up 失败，显示 compose 配置与容器状态以便排查："
  docker compose -f %s config%s || true
  docker compose -f %s ps -a%s || true
  exit 1
fi
docker compose -f %s ps%s
`, tag, shQuote(compose), svc, shQuote(compose), svc, shQuote(compose), svc, shQuote(compose), svc)
		return base
	}

	container := d.containerName(p)
	base += fmt.Sprintf(`docker rm -f %s >/dev/null 2>&1 || true
docker run -d --name %s --restart unless-stopped -e APP_IMAGE=%s %s %s
docker ps --filter name=%s --format '{{.ID}} {{.Status}} {{.Ports}}'
`, shQuote(container), shQuote(container), shQuote(tag), portArgs(p.PortMappings), shQuote(tag), shQuote(container))
	return base
}

func (d *DeployService) containerName(p *model.Project) string {
	if p.ContainerName != "" {
		return p.ContainerName
	}
	return util.SafeName(p.Name)
}

// envFileScript 生成把当前镜像 tag 写入部署目录 .env 的 shell 片段。
// 同时写入 APP_IMAGE 与 IMAGE_TAG：compose 可通过 ${APP_IMAGE} / ${IMAGE_TAG} 引用，
// 其它脚本 source .env 后即可拿到 APP_IMAGE 环境变量。
func envFileScript(tag string) string {
	return fmt.Sprintf("printf 'APP_IMAGE=%%s\\nIMAGE_TAG=%%s\\n' %s %s > .env\n", shQuote(tag), shQuote(tag))
}

// portArgs 根据端口映射列表生成 docker -p 参数；无映射时不加 -p
func portArgs(mappings []model.PortMapping) string {
	args := []string{}
	for _, m := range mappings {
		if m.HostPort <= 0 || m.ContainerPort <= 0 {
			continue
		}
		proto := ""
		if m.Protocol != "" && m.Protocol != "tcp" {
			proto = "/" + m.Protocol
		}
		args = append(args, fmt.Sprintf("-p %d:%d%s", m.HostPort, m.ContainerPort, proto))
	}
	return strings.Join(args, " ")
}

// sshClient 根据认证方式建立 SSH 连接：私钥或账号密码
func (d *DeployService) sshClient(p *model.Project, s model.DeployServer) (*ssh.Client, error) {
	var auth ssh.AuthMethod
	if s.AuthType == "password" {
		if s.Password == "" {
			return nil, fmt.Errorf("服务器 %s 使用密码认证但未配置密码", s.Name)
		}
		auth = ssh.Password(s.Password)
	} else {
		keyID := s.SSHKeyID
		if keyID == 0 {
			keyID = p.SSHKeyID
		}
		if keyID == 0 {
			return nil, fmt.Errorf("服务器 %s 未配置 SSH 私钥", s.Name)
		}
		k, err := d.Store.GetKey(keyID)
		if err != nil {
			return nil, err
		}
		signer, err := ssh.ParsePrivateKey([]byte(k.PrivateKey))
		if err != nil {
			return nil, fmt.Errorf("服务器 %s 的 SSH 私钥解析失败: %w", s.Name, err)
		}
		auth = ssh.PublicKeys(signer)
	}
	port := s.Port
	if port == 0 {
		port = 22
	}
	config := &ssh.ClientConfig{
		User:            s.User,
		Auth:            []ssh.AuthMethod{auth},
		HostKeyCallback: func(hostname string, remote net.Addr, key ssh.PublicKey) error { return nil },
		Timeout:         15 * time.Second,
	}
	addr := net.JoinHostPort(s.Host, strconv.Itoa(port))
	client, err := ssh.Dial("tcp", addr, config)
	if err != nil {
		return nil, fmt.Errorf("连接服务器 %s (%s) 失败: %w", s.Name, addr, err)
	}
	return client, nil
}

func (d *DeployService) remote(client *ssh.Client, script string, w io.Writer) error {
	session, err := client.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()
	session.Stdout = w
	session.Stderr = w
	return session.Run(script)
}

// shQuote 单引号包裹，内部单引号用 '\” 转义
func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
func cut(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		return s[:n] + "\n...(输出已截断)"
	}
	return s
}
