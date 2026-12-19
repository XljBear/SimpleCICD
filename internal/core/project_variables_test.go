package core

import (
	"path/filepath"
	"strings"
	"testing"

	"cicd/internal/model"
	"cicd/internal/store"
)

func TestValidateCustomVariableName(t *testing.T) {
	valid := []string{"API_TOKEN", "MY_VAR_2", "_PRIVATE", "A1B2"}
	for _, n := range valid {
		if err := ValidateCustomVariableName(n); err != nil {
			t.Errorf("合法变量名 %q 被拒绝: %v", n, err)
		}
	}
	invalid := []string{"", "lowercase", "1START", "HAS-DASH", "HAS SPACE", "BUILD_ID", "PROJECT_NAME"}
	for _, n := range invalid {
		if err := ValidateCustomVariableName(n); err == nil {
			t.Errorf("非法变量名 %q 被接受", n)
		}
	}
}

// 项目自定义变量通过 Engine 方法注入，且与内置变量不冲突。
func TestStepTemplateVarsWithProject(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	_, _ = st.Exec(`INSERT INTO project_variables(project_id,name,value,created_at) VALUES(1,'API_TOKEN','secret-abc','2026-01-01')`)
	// 尝试覆盖内置变量：存储层允许，但注入时必须内置变量优先
	_, _ = st.Exec(`INSERT INTO project_variables(project_id,name,value,created_at) VALUES(1,'BUILD_NO','999','2026-01-01')`)

	e := &Engine{Store: st}
	b := &model.Build{ID: 5, BuildNo: 7, ProjectID: 1}
	p := &model.Project{ID: 1, Name: "demo"}
	vars := e.stepTemplateVarsWithProject(b, p)

	if vars["API_TOKEN"] != "secret-abc" {
		t.Fatalf("自定义变量未注入: %v", vars["API_TOKEN"])
	}
	if vars["BUILD_NO"] != "7" {
		t.Fatalf("内置变量被自定义变量覆盖: %v", vars["BUILD_NO"])
	}
	if got := renderStepTemplate("curl -H 'X-Token: ${API_TOKEN}' /b${BUILD_NO}", vars); got != "curl -H 'X-Token: secret-abc' /b7" {
		t.Fatalf("模板替换结果不符: %s", got)
	}
}

// 数字结尾的自定义变量名必须能被模板正则识别并替换。
func TestTemplateVarWithDigit(t *testing.T) {
	vars := map[string]string{"NODE_2": "v2"}
	if got := renderStepTemplate("echo ${NODE_2}", vars); !strings.Contains(got, "v2") {
		t.Fatalf("含数字的变量名未被替换: %s", got)
	}
}
