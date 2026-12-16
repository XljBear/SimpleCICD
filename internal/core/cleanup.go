package core

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"cicd/internal/store"
)

// WorkspaceStats 工作区占用概览
type WorkspaceStats struct {
	TotalDirs  int    `json:"total_dirs"`
	TotalBytes int64  `json:"total_bytes"`
	TotalSize  string `json:"total_size"`
	OldestAt   string `json:"oldest_at"`
	NewestAt   string `json:"newest_at"`
}

type wsEntry struct {
	path    string
	project int64
	build   int64
	mod     time.Time
	size    int64
}

func (e *Engine) workspaceRoot() string { return e.Git.Root }

// WorkspaceStats 统计所有构建工作区的数量与磁盘占用
func (e *Engine) WorkspaceStats() WorkspaceStats {
	entries := e.scanWorkspaces()
	st := WorkspaceStats{TotalDirs: len(entries)}
	var oldest, newest time.Time
	for _, x := range entries {
		st.TotalBytes += x.size
		if oldest.IsZero() || x.mod.Before(oldest) { oldest = x.mod }
		if newest.IsZero() || x.mod.After(newest) { newest = x.mod }
	}
	st.TotalSize = humanSize(st.TotalBytes)
	if !oldest.IsZero() { st.OldestAt = oldest.Format("2006-01-02 15:04:05") }
	if !newest.IsZero() { st.NewestAt = newest.Format("2006-01-02 15:04:05") }
	return st
}

// CleanupWorkspaces 清理历史工作区。
// keep >= 0: 每个项目保留最近 keep 个已完成构建的工作区（0 表示不保留）；keep < 0: 按 5 处理。
// 孤儿目录（项目或构建记录已不存在）始终清理；排队/运行中的构建始终保留。
// 返回删除的目录数、释放字节数与被删除目录列表。
func (e *Engine) CleanupWorkspaces(keep int) (int, int64, []string) {
	if keep < 0 { keep = 5 }
	entries := e.scanWorkspaces()

	// 按项目分组
	byProject := map[int64][]wsEntry{}
	for _, x := range entries { byProject[x.project] = append(byProject[x.project], x) }

	removed, freed := 0, int64(0)
	details := []string{}
	remove := func(x wsEntry) {
		size := dirSize(x.path)
		if err := os.RemoveAll(x.path); err == nil {
			removed++
			freed += size
			details = append(details, fmt.Sprintf("p%d/b%d (%s)", x.project, x.build, humanSize(size)))
		}
	}
	for _, group := range byProject {
		sort.Slice(group, func(i, j int) bool { return group[i].build > group[j].build })
		kept := 0
		for _, x := range group {
			// 项目已不存在（孤儿目录）→ 直接清理
			if _, perr := e.Store.GetProject(x.project); perr != nil && store.IsNotFound(perr) { remove(x); continue }
			b, err := e.Store.GetBuild(x.build)
			if err != nil || b.ProjectID != x.project {
				// 构建记录不存在或不属于该项目（孤儿目录）→ 直接清理
				remove(x); continue
			}
			if b.Status == "running" || b.Status == "queued" {
				// 正在排队/运行，保留且不占用 keep 名额
				continue
			}
			if kept < keep { kept++; continue }
			remove(x)
		}
	}
	e.pruneEmptyProjectDirs()
	return removed, freed, details
}

// ClearAllWorkspaces 一键清空所有工作区（排队/运行中的构建除外）。
func (e *Engine) ClearAllWorkspaces() (int, int64, []string) {
	removed, freed := 0, int64(0)
	details := []string{}
	for _, x := range e.scanWorkspaces() {
		if b, err := e.Store.GetBuild(x.build); err == nil && (b.Status == "running" || b.Status == "queued") {
			continue
		}
		size := dirSize(x.path)
		if err := os.RemoveAll(x.path); err == nil {
			removed++
			freed += size
			details = append(details, fmt.Sprintf("p%d/b%d (%s)", x.project, x.build, humanSize(size)))
		}
	}
	e.pruneEmptyProjectDirs()
	return removed, freed, details
}

func (e *Engine) scanWorkspaces() []wsEntry {
	root := e.workspaceRoot()
	out := []wsEntry{}
	pDirs, err := os.ReadDir(root)
	if err != nil { return out }
	for _, pd := range pDirs {
		if !pd.IsDir() || !strings.HasPrefix(pd.Name(), "p") { continue }
		pid, err := strconv.ParseInt(strings.TrimPrefix(pd.Name(), "p"), 10, 64)
		if err != nil { continue }
		pPath := filepath.Join(root, pd.Name())
		bDirs, err := os.ReadDir(pPath)
		if err != nil { continue }
		for _, bd := range bDirs {
			if !bd.IsDir() || !strings.HasPrefix(bd.Name(), "b") { continue }
			bid, err := strconv.ParseInt(strings.TrimPrefix(bd.Name(), "b"), 10, 64)
			if err != nil { continue }
			bPath := filepath.Join(pPath, bd.Name())
			info, err := bd.Info()
			if err != nil { continue }
			out = append(out, wsEntry{path: bPath, project: pid, build: bid, mod: info.ModTime(), size: dirSize(bPath)})
		}
	}
	return out
}

// pruneEmptyProjectDirs 删除没有工作区的空项目目录
func (e *Engine) pruneEmptyProjectDirs() {
	root := e.workspaceRoot()
	pDirs, _ := os.ReadDir(root)
	for _, pd := range pDirs {
		if !pd.IsDir() || !strings.HasPrefix(pd.Name(), "p") { continue }
		pPath := filepath.Join(root, pd.Name())
		entries, _ := os.ReadDir(pPath)
		if len(entries) == 0 { _ = os.Remove(pPath) }
	}
}

func dirSize(path string) int64 {
	var total int64
	_ = filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err == nil && info.Mode().IsRegular() { total += info.Size() }
		return nil
	})
	return total
}

func humanSize(b int64) string {
	const unit = 1024
	if b < unit { return fmt.Sprintf("%d B", b) }
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit { div *= unit; exp++ }
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}
