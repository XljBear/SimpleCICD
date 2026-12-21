package core

import (
	"strings"
	"testing"
)

func TestStreamLogWriterEmitsEachLine(t *testing.T) {
	var lines []string
	w := newStreamLogWriter(func(s string) { lines = append(lines, s) })

	_, _ = w.Write([]byte("Step 1/3 : FROM alpine\n"))
	if len(lines) != 1 || lines[0] != "Step 1/3 : FROM alpine" {
		t.Fatalf("第一行未实时输出: %#v", lines)
	}

	_, _ = w.Write([]byte("Step 2/3 : RUN echo"))
	if len(lines) != 1 {
		t.Fatalf("不完整的一行不应提前输出: %#v", lines)
	}

	_, _ = w.Write([]byte(" hi\r"))
	if len(lines) != 2 || lines[1] != "Step 2/3 : RUN echo hi" {
		t.Fatalf("\\r 应作为行结束实时输出: %#v", lines)
	}

	_, _ = w.Write([]byte("last line"))
	w.Close()
	if len(lines) != 3 || lines[2] != "last line" {
		t.Fatalf("Close 应输出剩余内容: %#v", lines)
	}
	w.Close()
	if len(lines) != 3 {
		t.Fatalf("Close 不应重复输出: %#v", lines)
	}
}

func TestStreamLogWriterTruncates(t *testing.T) {
	var lines []string
	w := newStreamLogWriter(func(s string) { lines = append(lines, s) })
	_, _ = w.Write([]byte(strings.Repeat("a", streamLogMaxBytes+1)))
	w.Close()

	found := false
	for _, line := range lines {
		if strings.Contains(line, "输出已截断") {
			found = true
		}
	}
	if !found {
		t.Fatal("超过上限应输出截断提示")
	}
}
