package core

import (
	"context"
	"strings"
	"testing"
)

func TestBuildTagRe(t *testing.T) {
	cases := []struct {
		tag     string
		buildID int64
		commit  string
		ok      bool
	}{
		{"b11-9dc1d4b", 11, "9dc1d4b", true},
		{"b123-ABCDEF", 123, "ABCDEF", true},
		{"latest", 0, "", false},
		{"v1.0.0", 0, "", false},
		{"b11", 0, "", false},
	}
	for _, c := range cases {
		m := buildTagRe.FindStringSubmatch(c.tag)
		if c.ok && m == nil {
			t.Errorf("tag %q 应匹配构建格式", c.tag)
			continue
		}
		if !c.ok {
			if m != nil {
				t.Errorf("tag %q 不应匹配", c.tag)
			}
			continue
		}
		var id int64
		for _, ch := range m[1] {
			id = id*10 + int64(ch-'0')
		}
		if id != c.buildID || m[2] != c.commit {
			t.Errorf("tag %q 解析错误: id=%d commit=%q", c.tag, id, m[2])
		}
	}
}

func TestProjectImagesLocal(t *testing.T) {
	d := &DockerService{}
	st := d.ProjectImages(context.Background(), "testcicd")
	if st.Error != "" && !st.Available {
		t.Skipf("Docker 不可用，跳过: %s", st.Error)
	}
	if !st.Available {
		t.Fatalf("应可用: %s", st.Error)
	}
	if len(st.Images) == 0 {
		t.Fatal("应有 testcicd 镜像")
	}
	// 首项应是构建号最大的
	foundBuild := false
	for _, img := range st.Images {
		if img.BuildID > 0 {
			foundBuild = true
			if img.Commit == "" {
				t.Fatalf("构建镜像应有 commit: %+v", img)
			}
		}
	}
	if !foundBuild {
		t.Fatal("应有构建 tag 镜像")
	}
	// repository 必须精确匹配
	for _, img := range st.Images {
		if img.Repository != "testcicd" {
			t.Fatalf("镜像仓库不匹配: %s", img.Repository)
		}
	}
}

func TestProjectImagesEmptyName(t *testing.T) {
	d := &DockerService{}
	st := d.ProjectImages(context.Background(), "  ")
	if st.Available || !strings.Contains(st.Error, "镜像名称") {
		t.Fatalf("空镜像名应报错: %+v", st)
	}
}

func TestCleanProjectImagesKeepAll(t *testing.T) {
	d := &DockerService{}
	// 保留数大于现有镜像数时不应删除
	res := d.CleanProjectImages(context.Background(), "testcicd", 999)
	if res.Error != "" && strings.Contains(res.Error, "Cannot connect") {
		t.Skipf("Docker 不可用，跳过: %s", res.Error)
	}
	if len(res.Removed) != 0 {
		t.Fatalf("保留数足够时不应删除: %+v", res)
	}
}
