package core

import "testing"

func TestBuildLimiterDynamicMax(t *testing.T) {
	l := newBuildLimiter(1)
	if l.value() != 1 {
		t.Fatalf("初始上限应为 1，实际 %d", l.value())
	}
	l.acquire()
	l.setMax(3)
	if l.value() != 3 {
		t.Fatalf("调整后上限应为 3，实际 %d", l.value())
	}
	l.release()
	l.setMax(0)
	if l.value() != 1 {
		t.Fatalf("下限应被钳制为 1，实际 %d", l.value())
	}
}
