package core

import "sync"

// buildLimiter 是可动态调整上限的构建并发控制器。
// 调小上限时不会中断已运行的构建，新构建会等待已有构建释放槽位。
type buildLimiter struct {
	mu     sync.Mutex
	cond   *sync.Cond
	max    int
	active int
}

func newBuildLimiter(max int) *buildLimiter {
	if max < 1 {
		max = 1
	}
	l := &buildLimiter{max: max}
	l.cond = sync.NewCond(&l.mu)
	return l
}

func (l *buildLimiter) acquire() {
	l.mu.Lock()
	for l.active >= l.max {
		l.cond.Wait()
	}
	l.active++
	l.mu.Unlock()
}

func (l *buildLimiter) release() {
	l.mu.Lock()
	l.active--
	l.cond.Broadcast()
	l.mu.Unlock()
}

func (l *buildLimiter) setMax(max int) {
	if max < 1 {
		max = 1
	}
	l.mu.Lock()
	l.max = max
	l.cond.Broadcast()
	l.mu.Unlock()
}

func (l *buildLimiter) value() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.max
}
