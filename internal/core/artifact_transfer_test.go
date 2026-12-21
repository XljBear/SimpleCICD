package core

import (
	"archive/zip"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWorkspacePathSafety(t *testing.T) {
	ws := t.TempDir()
	if _, err := workspacePath(ws, "dist/app"); err != nil {
		t.Fatalf("构建目录内相对路径应允许: %v", err)
	}
	for _, bad := range []string{"../outside", "/tmp/outside"} {
		if _, err := workspacePath(ws, bad); err == nil {
			t.Errorf("越界路径 %q 应被拒绝", bad)
		}
	}

	if runtime.GOOS == "windows" {
		return
	}
	outside := t.TempDir()
	link := filepath.Join(ws, "escape")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("无法创建符号链接: %v", err)
	}
	if _, err := workspacePath(ws, "escape/file"); err == nil {
		t.Fatal("指向构建目录外的符号链接应被拒绝")
	}
}

func TestCreateZipArchiveInsideWorkspace(t *testing.T) {
	ws := t.TempDir()
	src := filepath.Join(ws, "dist")
	if err := os.MkdirAll(filepath.Join(src, "sub"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "app.txt"), []byte("hello"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "sub", "b.txt"), []byte("world"), 0644); err != nil {
		t.Fatal(err)
	}

	dst := filepath.Join(ws, "dist.zip")
	size, err := createZipArchive(src, dst, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	if size <= 0 {
		t.Fatal("压缩包大小应大于 0")
	}
	if _, err := workspacePath(ws, "dist.zip"); err != nil {
		t.Fatalf("压缩包必须位于构建目录内: %v", err)
	}

	zr, err := zip.OpenReader(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	found := map[string]bool{}
	for _, f := range zr.File {
		found[f.Name] = true
	}
	if !found["dist/app.txt"] || !found["dist/sub/b.txt"] {
		t.Fatalf("压缩包内容不完整: %v", found)
	}
}
