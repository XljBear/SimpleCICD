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
