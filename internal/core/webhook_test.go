package core

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCheckWebhookCredentialGiteeToken(t *testing.T) {
	body := []byte(`{"ref":"refs/heads/main","after":"abc123"}`)

	req := httptest.NewRequest(http.MethodPost, "/api/webhook/1", strings.NewReader(string(body)))
	req.Header.Set("X-Gitee-Token", "s3cr3t")
	if err := checkWebhookCredential(req, body, "s3cr3t"); err != nil {
		t.Fatalf("正确的 X-Gitee-Token 应通过校验: %v", err)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/webhook/1", strings.NewReader(string(body)))
	req.Header.Set("X-Gitee-Token", "wrong")
	if err := checkWebhookCredential(req, body, "s3cr3t"); err == nil || err.Error() != "Gitee Token 校验失败" {
		t.Fatalf("错误的 X-Gitee-Token 应被拒绝，实际: %v", err)
	}
}

func TestIsPushWebhook(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/webhook/1", strings.NewReader("{}"))
	req.Header.Set("X-Gitee-Event", "Push Hook")
	if !isPushWebhook(req, hookPayload{}) {
		t.Fatal("Push Hook 应被接受")
	}

	req = httptest.NewRequest(http.MethodPost, "/api/webhook/1", strings.NewReader("{}"))
	req.Header.Set("X-Gitee-Event", "Merge Request Hook")
	if isPushWebhook(req, hookPayload{HookName: "merge_requests"}) {
		t.Fatal("Merge Request Hook 不应触发构建")
	}

	req = httptest.NewRequest(http.MethodPost, "/api/webhook/1", strings.NewReader("{}"))
	if !isPushWebhook(req, hookPayload{HookName: "push_hooks"}) {
		t.Fatal("无事件头时应按 hook_name 判断为 Push")
	}

	// Gitee 合并请求可能带 Push Hook 头但 body 仍是 merge_requests，必须拒绝。
	req = httptest.NewRequest(http.MethodPost, "/api/webhook/1", strings.NewReader("{}"))
	req.Header.Set("X-Gitee-Event", "Push Hook")
	if isPushWebhook(req, hookPayload{HookName: "merge_requests"}) {
		t.Fatal("请求头与请求体事件冲突时不应触发构建")
	}

	req = httptest.NewRequest(http.MethodPost, "/api/webhook/1", strings.NewReader("{}"))
	if isPushWebhook(req, hookPayload{HookName: "merge_requests"}) {
		t.Fatal("hook_name 为 merge_requests 时不应触发构建")
	}

	req = httptest.NewRequest(http.MethodPost, "/api/webhook/1", strings.NewReader("{}"))
	req.Header.Set("X-Gitee-Event", "Merge Request Hook")
	if isPushWebhook(req, hookPayload{HookName: "push_hooks"}) {
		t.Fatal("请求头与请求体事件冲突时不应触发构建")
	}
}

func TestIsPushWebhookAcrossProviders(t *testing.T) {
	cases := []struct {
		name    string
		header  string
		value   string
		payload hookPayload
		want    bool
	}{
		{name: "GitHub Push", header: "X-GitHub-Event", value: "push", want: true},
		{name: "GitHub PR", header: "X-GitHub-Event", value: "pull_request", want: false},
		{name: "GitLab Push", header: "X-Gitlab-Event", value: "Push Hook", payload: hookPayload{ObjectKind: "push"}, want: true},
		{name: "GitLab MR", header: "X-Gitlab-Event", value: "Merge Request Hook", payload: hookPayload{ObjectKind: "merge_request"}, want: false},
		{name: "Gitea Push", header: "X-Gitea-Event", value: "push", want: true},
		{name: "Gogs PR", header: "X-Gogs-Event", value: "pull_request", want: false},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodPost, "/api/webhook/1", strings.NewReader("{}"))
		req.Header.Set(tc.header, tc.value)
		if got := isPushWebhook(req, tc.payload); got != tc.want {
			t.Errorf("%s: isPushWebhook() = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestPayloadCommit(t *testing.T) {
	pl := hookPayload{After: "aaa"}
	if got := payloadCommit(pl); got != "aaa" {
		t.Fatalf("after 提取失败: %s", got)
	}
	pl = hookPayload{}
	pl.HeadCommit.ID = "bbb"
	if got := payloadCommit(pl); got != "bbb" {
		t.Fatalf("head_commit.id 提取失败: %s", got)
	}
	pl = hookPayload{Commits: []struct {
		ID string `json:"id"`
	}{{ID: "ccc"}}}
	if got := payloadCommit(pl); got != "ccc" {
		t.Fatalf("commits[].id 提取失败: %s", got)
	}
}

func TestCheckWebhookCredentialExistingModes(t *testing.T) {
	body := []byte(`{"ref":"refs/heads/main","secret":"s3cr3t"}`)

	req := httptest.NewRequest(http.MethodPost, "/api/webhook/1", strings.NewReader(string(body)))
	req.Header.Set("X-Gitlab-Token", "s3cr3t")
	if err := checkWebhookCredential(req, body, "s3cr3t"); err != nil {
		t.Fatalf("GitLab Token 校验回归失败: %v", err)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/webhook/1", strings.NewReader(string(body)))
	req.Header.Set("X-CICD-Token", "wrong")
	if err := checkWebhookCredential(req, body, "s3cr3t"); err == nil || err.Error() != "Token 校验失败" {
		t.Fatalf("通用 Token 校验回归失败，实际: %v", err)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/webhook/1", strings.NewReader(string(body)))
	if err := checkWebhookCredential(req, body, "s3cr3t"); err != nil {
		t.Fatalf("body.secret 校验回归失败: %v", err)
	}
}
