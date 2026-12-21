package core

import (
	"os/exec"
	"strings"
	"sync"
)

// streamLogMaxBytes 与原 CombinedOutput 版本的日志上限保持一致。
const streamLogMaxBytes = 30000

// streamLogWriter 把命令输出的每一行立即送给 log，避免 CombinedOutput 缓存到命令结束。
// 同时兼容 Docker 进度条常用的 \r 刷新：每个 \r 也视为一行结束。
type streamLogWriter struct {
	mu        sync.Mutex
	log       func(string)
	buf       []byte
	written   int
	truncated bool
}

func newStreamLogWriter(log func(string)) *streamLogWriter {
	return &streamLogWriter{log: log}
}

func (w *streamLogWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := len(p)
	for _, c := range p {
		if w.written >= streamLogMaxBytes {
			if !w.truncated {
				w.truncated = true
				w.log("...(输出已截断)")
			}
			continue
		}
		if c == '\n' || c == '\r' {
			w.flushLine()
			continue
		}
		w.buf = append(w.buf, c)
		w.written++
		// 没有换行的超长进度条也定期输出，避免看起来卡住。
		if len(w.buf) >= 2048 {
			w.flushLine()
		}
	}
	return n, nil
}

// Close 输出最后不足一行的内容。可重复调用。
func (w *streamLogWriter) Close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.flushLine()
}

func (w *streamLogWriter) flushLine() {
	if len(w.buf) == 0 {
		return
	}
	line := strings.TrimSpace(string(w.buf))
	w.buf = w.buf[:0]
	if line != "" {
		w.log(line)
	}
}

// runCommandStreaming 执行命令并把 stdout/stderr 实时写入构建日志。
func runCommandStreaming(cmd *exec.Cmd, log func(string)) error {
	lw := newStreamLogWriter(log)
	cmd.Stdout = lw
	cmd.Stderr = lw
	err := cmd.Run()
	lw.Close()
	return err
}
