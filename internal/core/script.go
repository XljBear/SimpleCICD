package core

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
)

const (
	shellBash       = "bash"
	shellCmd        = "cmd"
	shellPowerShell = "powershell"
)

var (
	exportLineRe = regexp.MustCompile(`^\s*export\s+([A-Za-z_][A-Za-z0-9_]*)=(.*)$`)
	envBraceRe   = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)
	envPlainRe   = regexp.MustCompile(`\$([A-Za-z_][A-Za-z0-9_]*)`)
)

// scriptShellName 决定 script 步骤使用哪个 shell。
// 默认 Unix 使用 bash，Windows 使用系统自带的 cmd.exe。
// 可通过环境变量 CICD_SHELL 覆盖：bash / cmd / powershell。
func scriptShellName() string {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("CICD_SHELL"))) {
	case "bash", "sh":
		return shellBash
	case "cmd", "cmd.exe", "bat":
		return shellCmd
	case "powershell", "powershell.exe", "pwsh":
		return shellPowerShell
	}
	if runtime.GOOS == "windows" {
		return shellCmd
	}
	return shellBash
}

// buildScriptCommand 根据当前平台构造脚本执行命令。
// cleanup 用于删除为 Windows 脚本创建的临时文件。
func buildScriptCommand(ctx context.Context, command string) (*exec.Cmd, func(), string, error) {
	switch scriptShellName() {
	case shellBash:
		return exec.CommandContext(ctx, "bash", "-lc", command), func() {}, "bash", nil
	case shellCmd:
		content := "@echo off\r\nsetlocal\r\n" + toCmdScript(command) + "\r\n"
		path, err := writeTempScript(".cmd", content)
		if err != nil {
			return nil, nil, "", err
		}
		cmd := exec.CommandContext(ctx, "cmd.exe", "/D", "/S", "/C", path)
		return cmd, func() { _ = os.Remove(path) }, "cmd.exe", nil
	case shellPowerShell:
		content := "$ErrorActionPreference = 'Stop'\r\n" + toPowerShellScript(command) + "\r\n"
		path, err := writeTempScript(".ps1", content)
		if err != nil {
			return nil, nil, "", err
		}
		cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", path)
		return cmd, func() { _ = os.Remove(path) }, "powershell.exe", nil
	default:
		return nil, nil, "", fmt.Errorf("未知的 shell 配置")
	}
}

func writeTempScript(ext, content string) (string, error) {
	f, err := os.CreateTemp("", "cicd-script-*"+ext)
	if err != nil {
		return "", err
	}
	name := f.Name()
	if _, err := f.WriteString(content); err != nil {
		_ = f.Close()
		_ = os.Remove(name)
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(name)
		return "", err
	}
	return name, nil
}

// toCmdScript 把常见 bash 写法转换为 cmd.exe 可识别的写法。
// 复杂 bash 语法仍建议在非 Windows 机器执行，或使用 CICD_SHELL=bash。
func toCmdScript(command string) string {
	lines := strings.Split(strings.ReplaceAll(command, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	for _, raw := range lines {
		line := strings.TrimRight(raw, " \t")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "#!") {
			continue
		}
		if m := exportLineRe.FindStringSubmatch(line); m != nil {
			line = `set "` + m[1] + `=` + strings.TrimSpace(m[2]) + `"`
		} else if arg, ok := bashFlagArg(trimmed, "mkdir", "-p"); ok {
			q := cmdQuote(arg)
			line = "if not exist " + q + " mkdir " + q
		} else if arg, ok := bashRmArg(trimmed); ok {
			q := cmdQuote(arg)
			line = "if exist " + q + " rmdir /S /Q " + q
		}
		line = envBraceRe.ReplaceAllString(line, "%$1%")
		line = envPlainRe.ReplaceAllString(line, "%$1%")
		out = append(out, line)
	}
	return strings.Join(out, "\r\n")
}

func bashFlagArg(line, cmd, flag string) (string, bool) {
	if !strings.HasPrefix(line, cmd) {
		return "", false
	}
	rest := strings.TrimSpace(strings.TrimPrefix(line, cmd))
	for strings.HasPrefix(rest, flag) {
		rest = strings.TrimSpace(strings.TrimPrefix(rest, flag))
	}
	if rest == "" || rest == line {
		return "", false
	}
	return rest, true
}

func bashRmArg(line string) (string, bool) {
	if !strings.HasPrefix(line, "rm") {
		return "", false
	}
	rest := strings.TrimSpace(strings.TrimPrefix(line, "rm"))
	if !strings.HasPrefix(rest, "-r") && !strings.HasPrefix(rest, "-f") {
		return "", false
	}
	for strings.HasPrefix(rest, "-r") || strings.HasPrefix(rest, "-f") {
		if strings.HasPrefix(rest, "-rf") {
			rest = strings.TrimSpace(strings.TrimPrefix(rest, "-rf"))
		} else if strings.HasPrefix(rest, "-fr") {
			rest = strings.TrimSpace(strings.TrimPrefix(rest, "-fr"))
		} else if strings.HasPrefix(rest, "-r") {
			rest = strings.TrimSpace(strings.TrimPrefix(rest, "-r"))
		} else {
			rest = strings.TrimSpace(strings.TrimPrefix(rest, "-f"))
		}
	}
	return rest, rest != ""
}

func cmdQuote(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, `"'`)
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

// toPowerShellScript 生成 PowerShell 脚本内容。
// Windows PowerShell 5.1 不支持 &&，这里转换为换行顺序执行。
func toPowerShellScript(command string) string {
	s := strings.ReplaceAll(command, "\r\n", "\n")
	s = strings.ReplaceAll(s, " && ", "\n")
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		// 先替换 $VAR，再替换 ${VAR}，避免把已生成的 $env:VAR 再次处理。
		line = envPlainRe.ReplaceAllString(line, "$$env:${1}")
		line = envBraceRe.ReplaceAllString(line, "$$env:${1}")
		if m := exportLineRe.FindStringSubmatch(line); m != nil {
			line = `$env:` + m[1] + ` = "` + strings.TrimSpace(m[2]) + `"`
		} else if arg, ok := bashFlagArg(trimmed, "mkdir", "-p"); ok {
			line = `New-Item -ItemType Directory -Force -Path ` + powershellQuote(arg)
		} else if arg, ok := bashRmArg(trimmed); ok {
			line = `Remove-Item -Recurse -Force -ErrorAction SilentlyContinue -Path ` + powershellQuote(arg)
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func powershellQuote(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, `"'`)
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}
