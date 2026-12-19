package core

import (
	"path/filepath"
	"strings"
	"testing"

	"cicd/internal/model"
	"cicd/internal/store"
)

func TestRedactPatterns(t *testing.T) {
	r := &redactor{}
	cases := []struct{ in, want string }{
		{"git clone https://user:token123@github.com/a/b.git", "git clone https://***@github.com/a/b.git"},
		{"git@github.com:org/repo.git", "git@github.com:org/repo.git"}, // SSH 形式无密码，保留
		{"GET https://api.example.com/hook?token=abcdef123&x=1", "GET https://api.example.com/hook?token=******&x=1"},
		{"POST /x?api_key=secretvalue&foo=bar", "POST /x?api_key=******&foo=bar"},
		{"==== 部署到服务器 web (root@192.168.1.10:22, docker run) ====", "==== 部署到服务器 web (***@***:***, docker run) ===="},
	}
	for _, c := range cases {
		if got := r.Redact(c.in); got != c.want {
			t.Errorf("Redact(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestRedactProjectVariables(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	p := &model.Project{ID: 1, Name: "demo"}
	_, _ = st.Exec(`INSERT INTO project_variables(project_id,name,value,created_at) VALUES(1,'API_TOKEN','supersecretvalue','2026-01-01')`)
	_, _ = st.Exec(`INSERT INTO project_variables(project_id,name,value,created_at) VALUES(1,'SHORT','abc','2026-01-01')`)

	r := newRedactor(st, p)
	s := "token=supersecretvalue done; short=abc"
	got := r.Redact(s)
	if strings.Contains(got, "supersecretvalue") {
		t.Fatalf("长变量值未脱敏: %s", got)
	}
	// 短值（>=6 才替换）应保留，避免破坏正常日志
	if !strings.Contains(got, "short=abc") {
		t.Fatalf("短值被误替换: %s", got)
	}
}

func TestRedactBuildStep(t *testing.T) {
	r := &redactor{}
	st := &model.BuildStep{Command: "curl https://x.com/?token=secret123", Output: "user@10.0.0.1:22 ok"}
	redactBuildStep(st, r)
	if strings.Contains(st.Command, "secret123") || strings.Contains(st.Output, "10.0.0.1") {
		t.Fatalf("步骤脱敏失败: %+v", st)
	}
}

// 验证 logWriter 在落库前完成脱敏：数据库中不应出现明文凭证。
func TestLogWriterRedactsOnWrite(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	stepID, _ := st.CreateBuildStep(&model.BuildStep{BuildID: 1, StepID: "s", Name: "n", Type: "script", Status: "running"})

	r := &redactor{secrets: []string{"supersecretvalue"}}
	w := &logWriter{st: st, stepID: stepID, red: r}
	w.Log("echo supersecretvalue")
	w.Log("curl https://user:token123@api.example.com/x?token=abcdef123")
	w.Close()

	steps, _ := st.ListBuildSteps(1)
	if len(steps) == 0 {
		t.Fatal("未找到构建步骤")
	}
	out := steps[0].Output
	for _, secret := range []string{"supersecretvalue", "token123", "abcdef123"} {
		if strings.Contains(out, secret) {
			t.Fatalf("数据库日志中残留明文 %q: %s", secret, out)
		}
	}
	if !strings.Contains(out, "******") {
		t.Fatalf("未找到脱敏标记: %s", out)
	}
}
