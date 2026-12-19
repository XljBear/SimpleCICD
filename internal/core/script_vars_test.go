package core

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"cicd/internal/model"
	"cicd/internal/store"
)

// TestScriptStepTemplateVars 验证执行脚本步骤中的构建变量会被替换为实际值。
func TestScriptStepTemplateVars(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	proj := &model.Project{Name: "demo-proj", GitURL: "git@example.com/demo.git", Branch: "main", Enabled: true}
	pid, err := st.CreateProject(proj)
	if err != nil {
		t.Fatal(err)
	}
	proj.ID = pid
	buildID, err := st.CreateBuild(&model.Build{
		ProjectID: pid, PipelineID: 1, Trigger: "manual", Branch: "release/v1",
		Commit: "abc123", Operator: "tester", BuildNo: 7,
	})
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.GetBuild(buildID)
	if err != nil {
		t.Fatal(err)
	}
	// 写入 IMAGE_TAG 供变量替换使用
	_ = st.UpdateBuildResult(buildID, "abc123", "demo:tag")

	outFile := filepath.Join(t.TempDir(), "vars.txt")
	step := model.Step{
		ID: "sv", Name: "变量测试", Type: "script",
		Command: "printf '%s|%s|%s|%s|%s|%s' '${BUILD_ID}' '${BUILD_NO}' '${PROJECT_NAME}' '${BRANCH}' '${TRIGGER}' '${OPERATOR}' > '" + outFile + "'",
	}
	e := &Engine{Store: st}
	stepID, err := st.CreateBuildStep(&model.BuildStep{
		BuildID: buildID, StepID: step.ID, Name: step.Name, Type: step.Type, Status: "pending",
	})
	if err != nil {
		t.Fatal(err)
	}
	w := &logWriter{st: st, stepID: stepID}
	if _, err := e.executeStep(context.Background(), step, proj, b, t.TempDir(), "", w); err != nil {
		t.Fatalf("脚本步骤执行失败: %v", err)
	}
	w.Close()

	data, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	// BUILD_ID 是实际数据库自增 id，单独校验其余字段
	parts := strings.Split(string(data), "|")
	if len(parts) != 6 {
		t.Fatalf("变量输出格式错误: %q", string(data))
	}
	if parts[0] == "" || parts[0] != strings.TrimSpace(parts[0]) {
		t.Fatalf("BUILD_ID 应替换为正整数，实际 %q", parts[0])
	}
	gotRest := strings.Join(parts[1:], "|")
	wantRest := strings.Join([]string{
		strconv.FormatInt(b.BuildNo, 10), "demo-proj", "release/v1", "manual", "tester",
	}, "|")
	if gotRest != wantRest {
		t.Fatalf("变量替换错误: got %q, want %q", gotRest, wantRest)
	}
}

// TestScriptStepUnknownVarKept 验证脚本中未识别的变量保持原样，交给 shell 处理。
func TestScriptStepUnknownVarKept(t *testing.T) {
	vars := stepTemplateVars(&model.Build{ID: 1, BuildNo: 2}, &model.Project{Name: "p"})
	got := renderStepTemplate("echo ${BUILD_NO} ${HOME} ${UNKNOWN_VAR}", vars)
	want := "echo 2 ${HOME} ${UNKNOWN_VAR}"
	if got != want {
		t.Fatalf("未识别变量应原样保留: got %q, want %q", got, want)
	}
}
