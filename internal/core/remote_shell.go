package core

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"cicd/internal/model"
)

// selectEnabledServers 按 ID 选择启用的服务器；ids 为空时选择全部。
func selectEnabledServers(servers []model.DeployServer, ids []int64) []model.DeployServer {
	selected := map[int64]bool{}
	for _, id := range ids {
		if id > 0 {
			selected[id] = true
		}
	}
	out := []model.DeployServer{}
	for _, s := range servers {
		if !s.Enabled {
			continue
		}
		if len(selected) > 0 && !selected[s.ID] {
			continue
		}
		out = append(out, s)
	}
	return out
}

// buildRemoteScript 在用户命令前拼接工作目录切换。
func buildRemoteScript(workingDir, command string) string {
	workingDir = strings.TrimSpace(workingDir)
	command = strings.TrimSpace(strings.ReplaceAll(command, "\r\n", "\n"))
	if workingDir == "" {
		return command
	}
	return "cd " + shQuote(workingDir) + "\n" + command
}

// runRemoteShell 在选中的远程服务器上执行 Shell 命令。
func (e *Engine) runRemoteShell(ctx context.Context, s model.Step, b *model.Build, p *model.Project, log func(string)) error {
	servers, err := e.Deploy.Store.ListServers(p.ID)
	if err != nil {
		return err
	}
	targets := selectEnabledServers(servers, s.ServerIDs)
	if len(targets) == 0 {
		log("没有匹配的可执行服务器（未配置、已停用，或所选服务器不属于该项目），跳过远程 Shell")
		return nil
	}

	vars := e.stepTemplateVarsWithProject(b, p)
	command := strings.TrimSpace(renderStepTemplate(s.Command, vars))
	if command == "" {
		return fmt.Errorf("未配置远程 Shell 指令")
	}
	workingDir := renderStepTemplate(s.WorkingDir, vars)
	script := buildRemoteScript(workingDir, command)

	timeout := s.Timeout
	if timeout <= 0 {
		timeout = 30
	}
	if timeout > 300 {
		timeout = 300
	}

	for _, srv := range targets {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		log(fmt.Sprintf("==== 远程执行服务器 %s ====", srv.Name))
		log("$ " + script)
		_, err := e.Deploy.runRemoteWithContext(ctx, p, srv, script, time.Duration(timeout)*time.Second, log)
		if err != nil {
			return fmt.Errorf("服务器 %s 远程 Shell 失败: %w", srv.Name, err)
		}
	}
	return nil
}

// runRemoteWithContext 执行远程命令，并支持构建取消和超时。
// 输出同时写入 buf（供调用方汇总）和 log（实时展示）。
func (d *DeployService) runRemoteWithContext(ctx context.Context, p *model.Project, s model.DeployServer, script string, timeout time.Duration, log func(string)) (string, error) {
	client, err := d.sshClient(p, s)
	if err != nil {
		return "", err
	}
	defer client.Close()

	session, err := client.NewSession()
	if err != nil {
		return "", err
	}
	defer session.Close()

	var buf bytes.Buffer
	lw := newStreamLogWriter(log)
	defer lw.Close()
	out := io.MultiWriter(&buf, lw)
	session.Stdout = out
	session.Stderr = out

	done := make(chan error, 1)
	go func() { done <- session.Run(script) }()

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case err := <-done:
		lw.Close()
		return buf.String(), err
	case <-ctx.Done():
		_ = session.Close()
		_ = client.Close()
		<-done
		lw.Close()
		return buf.String(), ctx.Err()
	case <-timer.C:
		_ = session.Close()
		_ = client.Close()
		<-done
		lw.Close()
		return buf.String(), fmt.Errorf("远程命令超时 (%s)", timeout)
	}
}
