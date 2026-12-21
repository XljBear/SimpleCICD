package core

import (
	"path/filepath"
	"testing"

	"cicd/internal/model"
	"cicd/internal/store"
)

func TestBuildImageTagUsesProjectBuildNo(t *testing.T) {
	if got := buildImageTag(" demo-app ", 1, "a1b2c3"); got != "demo-app:b1-a1b2c3" {
		t.Fatalf("buildImageTag() = %q, want %q", got, "demo-app:b1-a1b2c3")
	}
	if got := buildImageTag("app", 12, "deadbeef"); got != "app:b12-deadbeef" {
		t.Fatalf("buildImageTag() = %q, want %q", got, "app:b12-deadbeef")
	}
}

func TestStepDescRegistryPushFillsProjectImageName(t *testing.T) {
	e := &Engine{}
	p := &model.Project{Name: "demo", ImageName: "fatfish"}

	if got, want := e.stepDesc(model.Step{Type: "registry_push"}, p), "推送镜像到仓库: fatfish:构建tag"; got != want {
		t.Fatalf("stepDesc() = %q, want %q", got, want)
	}
	if got, want := e.stepDesc(model.Step{Type: "registry_push"}, &model.Project{Name: "demo"}), "推送镜像到仓库: demo:构建tag"; got != want {
		t.Fatalf("stepDesc() 无 image_name 时 = %q, want %q", got, want)
	}
	if got, want := e.stepDesc(model.Step{Type: "registry_push", TargetImage: "custom", TargetTag: "v1"}, p), "推送镜像到仓库: custom:v1"; got != want {
		t.Fatalf("stepDesc() 显式配置时 = %q, want %q", got, want)
	}
}

func TestBuildNoStartsAtOneForEachProject(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	p1, err := st.CreateProject(&model.Project{Name: "p1", Branch: "main", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	p2, err := st.CreateProject(&model.Project{Name: "p2", Branch: "main", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}

	newBuild := func(projectID int64) int64 {
		id, err := st.CreateBuild(&model.Build{ProjectID: projectID, Trigger: "manual", Branch: "main"})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	want := map[int64]int64{
		newBuild(p1): 1,
		newBuild(p2): 1,
		newBuild(p1): 2,
	}
	for id, no := range want {
		b, err := st.GetBuild(id)
		if err != nil {
			t.Fatal(err)
		}
		if b.BuildNo != no {
			t.Errorf("build %d BuildNo = %d, want %d", id, b.BuildNo, no)
		}
	}
}
