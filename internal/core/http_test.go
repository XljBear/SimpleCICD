package core

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"cicd/internal/model"
)

func TestParseHeaders(t *testing.T) {
	h, err := parseHeaders("# comment\nContent-Type: application/json\nX-Token: abc\n")
	if err != nil {
		t.Fatalf("解析请求头失败: %v", err)
	}
	if h.Get("Content-Type") != "application/json" || h.Get("X-Token") != "abc" {
		t.Fatalf("请求头解析结果错误: %v", h)
	}
	if _, err := parseHeaders("invalid-line"); err == nil {
		t.Fatal("格式错误的请求头应返回错误")
	}
}

func TestRenderStepTemplate(t *testing.T) {
	vars := map[string]string{"BUILD_ID": "12", "PROJECT_NAME": "demo"}
	got := renderStepTemplate("${BUILD_ID}/${PROJECT_NAME}/${UNKNOWN}", vars)
	if got != "12/demo/${UNKNOWN}" {
		t.Fatalf("模板变量替换错误: %s", got)
	}
}

func TestRunHTTPRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("期望 POST，实际 %s", r.Method)
		}
		if r.URL.Path != "/hook/12" {
			t.Errorf("期望路径 /hook/12，实际 %s", r.URL.Path)
		}
		if r.Header.Get("X-Test") != "yes" {
			t.Errorf("请求头未正确传递: %v", r.Header)
		}
		body, _ := io.ReadAll(r.Body)
		if string(body) != "demo-7" {
			t.Errorf("请求体错误: %s", string(body))
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	logs := []string{}
	s := model.Step{
		Method:  "POST",
		URL:     srv.URL + "/hook/${BUILD_ID}",
		Headers: "X-Test: yes",
		Body:    "${PROJECT_NAME}-${BUILD_NO}",
		Timeout: 5,
	}
	b := &model.Build{ID: 12, BuildNo: 7, ProjectID: 3, Branch: "main"}
	p := &model.Project{Name: "demo"}
	if err := (&Engine{}).runHTTPRequest(context.Background(), s, b, p, func(msg string) { logs = append(logs, msg) }); err != nil {
		t.Fatalf("HTTP 请求步骤失败: %v", err)
	}
	if !strings.Contains(strings.Join(logs, "\n"), "HTTP 200") {
		t.Fatalf("日志缺少状态码: %v", logs)
	}
}

func TestRunHTTPRequestExpectStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	s := model.Step{Method: "GET", URL: srv.URL, ExpectStatus: 201}
	b := &model.Build{ID: 1}
	p := &model.Project{}
	err := (&Engine{}).runHTTPRequest(context.Background(), s, b, p, func(string) {})
	if err == nil || !strings.Contains(err.Error(), "期望状态码 201") {
		t.Fatalf("期望状态码不匹配时应失败，实际: %v", err)
	}
}
