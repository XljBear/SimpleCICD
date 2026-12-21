package core

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"cicd/internal/util"
)

type DockerService struct{}

// Build 在 workspace 中构建镜像并打 tag
func (d *DockerService) Build(ctx context.Context, workspace, dockerfile, contextDir, tag string, log func(string)) error {
	if dockerfile == "" {
		dockerfile = "Dockerfile"
	}
	if contextDir == "" || contextDir == "." {
		contextDir = "."
	}
	buildCtx := filepathJoin(workspace, contextDir)
	df := filepathJoin(workspace, dockerfile)
	log(fmt.Sprintf("docker build -f %s -t %s %s", dockerfile, tag, contextDir))
	cmd := exec.CommandContext(ctx, "docker", "build", "-f", df, "-t", tag, buildCtx)
	out, err := cmd.CombinedOutput()
	log(limit(string(out)))
	if err != nil && ctx.Err() == nil {
		// 部分环境（如 Docker Desktop 受限的 HOME）BuildKit 不可用，回退到 legacy builder
		log("BuildKit 构建失败，尝试使用 legacy builder (DOCKER_BUILDKIT=0)")
		cmd = exec.CommandContext(ctx, "docker", "build", "-f", df, "-t", tag, buildCtx)
		cmd.Env = append(os.Environ(), "DOCKER_BUILDKIT=0")
		out, err = cmd.CombinedOutput()
		log(limit(string(out)))
		if err != nil {
			return fmt.Errorf("docker build 失败: %w", err)
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// 校验镜像确实生成
	chk := exec.CommandContext(ctx, "docker", "image", "inspect", tag)
	if _, err := chk.CombinedOutput(); err != nil {
		return fmt.Errorf("镜像 %s 未生成", tag)
	}
	log("镜像构建完成: " + tag)
	return nil
}

// Save 导出镜像为 tar 流，用于通过 SSH 传到目标服务器（无需镜像仓库）
func (d *DockerService) Save(tag string, w io.Writer) error {
	cmd := exec.Command("docker", "save", tag)
	cmd.Stdout = w
	cmd.Stderr = w
	return cmd.Run()
}

func (d *DockerService) RemoveLocal(tag string) {
	_ = exec.Command("docker", "rmi", "-f", tag).Run()
}

// RegistryLogin 用账号密码登录镜像仓库，用于配置页的连通性测试。
//
// 注意：必须始终使用 --password-stdin 从 stdin 传入密码，即使密码为空。
// docker login 在非 TTY 环境下若没有 --password-stdin 会尝试交互式输入密码，
// 直接报错 "cannot perform an interactive login from a non-TTY device"。
func (d *DockerService) RegistryLogin(ctx context.Context, address, username, password string) (string, error) {
	if address == "" {
		return "", fmt.Errorf("仓库地址不能为空")
	}
	// 匿名仓库（无用户名）无需登录，跳过即可，避免用空用户名触发交互式登录。
	if username == "" {
		return "未配置用户名，按匿名仓库处理，跳过登录校验", nil
	}
	// 有用户名时必须走 --password-stdin；密码为空也通过 stdin 传入空串，
	// 让 docker 给出明确的认证失败信息，而不是非 TTY 的交互式登录错误。
	cmd := exec.CommandContext(ctx, "docker", "login", "--password-stdin", "-u", username, address)
	cmd.Stdin = strings.NewReader(password)
	out, err := cmd.CombinedOutput()
	return limit(string(out)), err
}

// RegistryPush 给源镜像打上目标 tag 并推送到仓库。
func (d *DockerService) RegistryPush(ctx context.Context, source, target, address, username, password string, log func(string)) error {
	if source == "" {
		return fmt.Errorf("源镜像不能为空")
	}
	if target == "" {
		return fmt.Errorf("目标镜像不能为空")
	}
	// 登录（有账号才登录，支持匿名仓库）
	if username != "" {
		log("登录镜像仓库: " + address)
		cmd := exec.CommandContext(ctx, "docker", "login", "--password-stdin", "-u", username, address)
		cmd.Stdin = strings.NewReader(password)
		out, err := cmd.CombinedOutput()
		log(limit(string(out)))
		if err != nil && ctx.Err() == nil {
			return fmt.Errorf("docker login 失败: %w", err)
		}
	}
	// 打 tag
	log(fmt.Sprintf("docker tag %s %s", source, target))
	cmd := exec.CommandContext(ctx, "docker", "tag", source, target)
	if out, err := cmd.CombinedOutput(); err != nil {
		log(limit(string(out)))
		return fmt.Errorf("docker tag 失败: %w", err)
	}
	// 推送
	log("docker push " + target)
	cmd = exec.CommandContext(ctx, "docker", "push", target)
	cmd.Stdout = nil
	out, err := cmd.CombinedOutput()
	log(limit(string(out)))
	if err != nil && ctx.Err() == nil {
		return fmt.Errorf("docker push 失败: %w", err)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	log("镜像已推送: " + target)
	return nil
}

func filepathJoin(base, sub string) string {
	if strings.HasPrefix(sub, "/") {
		return sub
	}
	if sub == "" || sub == "." {
		return base
	}
	return strings.TrimRight(base, "/") + "/" + strings.TrimLeft(sub, "/")
}

func limit(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 30000 {
		return s[:30000] + "\n...(输出已截断)"
	}
	return s
}

var _ = util.Now
