package core

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"cicd/internal/model"
	"cicd/internal/store"
	"cicd/internal/util"
)

type GitService struct {
	Store  *store.Store
	Root   string // workspaces 根目录
	KeyDir string // 临时私钥目录
}

// Checkout 把项目指定分支拉到独立工作区，返回 (工作区路径, 短 commit, error)
func (g *GitService) Checkout(ctx context.Context, p *model.Project, buildID int64, branch string, log func(string)) (string, string, error) {
	if branch == "" {
		branch = p.Branch
	}
	if branch == "" {
		branch = "main"
	}
	ws := filepath.Join(g.Root, fmt.Sprintf("p%d", p.ID), fmt.Sprintf("b%d", buildID))
	_ = os.RemoveAll(ws)
	if err := util.EnsureDir(filepath.Dir(ws)); err != nil {
		return "", "", err
	}

	env := os.Environ()
	if p.SSHKeyID > 0 {
		key, err := g.Store.GetKey(p.SSHKeyID)
		if err != nil {
			return "", "", fmt.Errorf("读取 SSH 密钥失败: %w", err)
		}
		kp, err := util.WriteTempKey(g.KeyDir, key.PrivateKey)
		if err != nil {
			return "", "", err
		}
		// Git 用自定义私钥，禁用 host key 交互提示
		env = append(env,
			"GIT_SSH_COMMAND=ssh -i '"+kp+"' -o IdentitiesOnly=yes -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o BatchMode=yes",
			"GIT_TERMINAL_PROMPT=0",
		)
		log(fmt.Sprintf("使用 SSH 私钥 #%d (%s) 拉取源码", key.ID, key.Name))
	} else {
		env = append(env, "GIT_TERMINAL_PROMPT=0")
	}

	log(fmt.Sprintf("git clone --branch %s --depth 1 %s", branch, p.GitURL))
	cmd := exec.CommandContext(ctx, "git", "clone", "--branch", branch, "--depth", "1", p.GitURL, ws)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	log(trim(string(out)))
	if err != nil {
		// 某些仓库默认分支名不同，退回全量 clone 再切分支
		log("带分支浅克隆失败，尝试普通 clone 后 checkout")
		_ = os.RemoveAll(ws)
		cmd = exec.CommandContext(ctx, "git", "clone", p.GitURL, ws)
		cmd.Env = env
		out, err = cmd.CombinedOutput()
		log(trim(string(out)))
		if err != nil {
			return "", "", fmt.Errorf("git clone 失败: %w", err)
		}
		cmd = exec.CommandContext(ctx, "git", "-C", ws, "checkout", branch)
		cmd.Env = env
		out, err = cmd.CombinedOutput()
		log(trim(string(out)))
		if err != nil {
			return "", "", fmt.Errorf("git checkout %s 失败: %w", branch, err)
		}
	}

	cmd = exec.CommandContext(ctx, "git", "-C", ws, "rev-parse", "--short", "HEAD")
	cmd.Env = env
	out, err = cmd.CombinedOutput()
	if err != nil {
		return ws, "", fmt.Errorf("读取 commit 失败: %w", err)
	}
	commit := strings.TrimSpace(string(out))
	log("源码就绪，commit=" + commit + " 目录=" + ws)
	return ws, commit, nil
}

func trim(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 20000 {
		return s[:20000] + "\n...(输出已截断)"
	}
	return s
}
