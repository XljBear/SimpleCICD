package core

import (
	"strings"
	"testing"

	"cicd/internal/model"
)

// TestListBuildVariables 验证对外展示的变量列表与实际替换用的变量一致。
func TestListBuildVariables(t *testing.T) {
	list := ListBuildVariables()
	if len(list) == 0 {
		t.Fatal("构建变量列表不应为空")
	}

	vars := stepTemplateVars(&model.Build{ID: 1, BuildNo: 2, ProjectID: 3}, &model.Project{Name: "demo"})
	seen := map[string]bool{}
	for _, v := range list {
		if v.Name == "" {
			t.Fatal("存在空变量名")
		}
		if seen[v.Name] {
			t.Fatalf("变量名重复: %s", v.Name)
		}
		seen[v.Name] = true
		if v.Description == "" {
			t.Fatalf("变量 %s 缺少说明", v.Name)
		}
		if v.Example == "" {
			t.Fatalf("变量 %s 缺少示例", v.Name)
		}
		if _, ok := vars[v.Name]; !ok {
			t.Fatalf("展示的变量 %s 未出现在替换映射中", v.Name)
		}
	}
	if len(vars) != len(list) {
		t.Fatalf("展示变量数(%d)与替换映射数(%d)不一致", len(list), len(vars))
	}

	// 每个变量都能通过 renderStepTemplate 被替换
	for _, v := range list {
		rendered := renderStepTemplate("${"+v.Name+"}", vars)
		if strings.Contains(rendered, "${") {
			t.Fatalf("变量 %s 未被替换: %s", v.Name, rendered)
		}
	}
}
