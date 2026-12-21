package core

import (
	"context"
	"path/filepath"
	"testing"

	"cicd/internal/model"
	"cicd/internal/store"
)

func TestStepPathKey(t *testing.T) {
	if got := stepPathKey([]int{0, 2, 1}); got != "0.2.1" {
		t.Fatalf("路径 key 错误: %s", got)
	}
	if got := stepPathKey([]int{-1, 0}); got != "-1.0" {
		t.Fatalf("失败流水线路径 key 错误: %s", got)
	}
}

func TestFailurePipelineSteps(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	p := &model.Project{Name: "demo", GitURL: "git@example.com/demo.git", Branch: "main", Enabled: true}
	pid, err := st.CreateProject(p)
	if err != nil {
		t.Fatal(err)
	}
	p.ID = pid
	buildID, err := st.CreateBuild(&model.Build{ProjectID: pid, PipelineID: 1, Trigger: "manual", Branch: "main", Operator: "test"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.GetBuild(buildID)
	if err != nil {
		t.Fatal(err)
	}

	mainSteps := []model.Step{
		{ID: "main-fail", Name: "故意失败", Type: "script", Command: "exit 1"},
		{ID: "after", Name: "不会执行", Type: "script", Command: "echo after"},
	}
	failureSteps := []model.Step{{ID: "notify", Name: "失败通知", Type: "script", Command: "echo notify"}}

	e := &Engine{Store: st}
	mainIDs := map[string]int64{}
	e.createBuildSteps(buildID, mainSteps, p, nil, mainIDs, nil)
	failureIDs := map[string]int64{}
	e.createBuildSteps(buildID, failureSteps, p, []int{-1}, failureIDs, nil)

	_, failed, err := e.runSteps(context.Background(), mainSteps, p, b, t.TempDir(), "", mainIDs, nil, nil)
	if err == nil || !failed {
		t.Fatalf("主步骤失败应返回 failed=true，failed=%v err=%v", failed, err)
	}
	_, failureFailed, failureErr := e.runSteps(context.Background(), failureSteps, p, b, t.TempDir(), "", failureIDs, []int{-1}, nil)
	if failureErr != nil || failureFailed {
		t.Fatalf("失败流水线应成功执行，failed=%v err=%v", failureFailed, failureErr)
	}

	records, err := st.ListBuildSteps(buildID)
	if err != nil {
		t.Fatal(err)
	}
	status := map[string]string{}
	for _, rec := range records {
		status[rec.StepID] = rec.Status
	}
	if status["main-fail"] != "failed" {
		t.Fatalf("主步骤应标记为 failed，实际 %s", status["main-fail"])
	}
	if status["notify"] != "success" {
		t.Fatalf("失败流水线步骤应成功，实际 %s", status["notify"])
	}
}

// TestFailurePipelineItselfFails 验证失败流水线自身执行失败时不会递归触发自己，
// 且失败流水线内的后续步骤会被跳过。
func TestFailurePipelineItselfFails(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	p := &model.Project{Name: "demo", GitURL: "git@example.com/demo.git", Branch: "main", Enabled: true}
	pid, err := st.CreateProject(p)
	if err != nil {
		t.Fatal(err)
	}
	p.ID = pid
	buildID, err := st.CreateBuild(&model.Build{ProjectID: pid, PipelineID: 1, Trigger: "manual", Branch: "main", Operator: "test"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.GetBuild(buildID)
	if err != nil {
		t.Fatal(err)
	}

	// 失败流水线的第一步就失败，第二步不应执行；失败流水线的执行结果不会再次触发失败流水线。
	failureSteps := []model.Step{
		{ID: "fail-step", Name: "失败步骤", Type: "script", Command: "exit 1"},
		{ID: "fail-after", Name: "不应执行", Type: "script", Command: "echo after"},
	}
	e := &Engine{Store: st}
	failureIDs := map[string]int64{}
	e.createBuildSteps(buildID, failureSteps, p, []int{-1}, failureIDs, nil)

	_, failed, err := e.runSteps(context.Background(), failureSteps, p, b, t.TempDir(), "", failureIDs, []int{-1}, nil)
	if err == nil || !failed {
		t.Fatalf("失败流水线自身失败应返回 failed=true，failed=%v err=%v", failed, err)
	}

	records, err := st.ListBuildSteps(buildID)
	if err != nil {
		t.Fatal(err)
	}
	status := map[string]string{}
	for _, rec := range records {
		status[rec.StepID] = rec.Status
	}
	if status["fail-step"] != "failed" {
		t.Fatalf("失败流水线首步应标记为 failed，实际 %s", status["fail-step"])
	}
	// runSteps 在第一步失败后立即返回，第二步保持 pending（由调用方 fail() 统一标记 skipped）
	if status["fail-after"] != "pending" {
		t.Fatalf("失败流水线后续步骤不应被执行，实际 %s", status["fail-after"])
	}
	// 关键：不会额外创建"失败流水线的失败流水线"步骤。这里只有 2 个步骤记录，
	// 若发生递归，步骤记录会成倍增加。
	if len(records) != 2 {
		t.Fatalf("失败流水线应只创建 2 条步骤记录（无递归），实际 %d", len(records))
	}
}
