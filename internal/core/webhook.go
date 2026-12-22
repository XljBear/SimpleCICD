package core

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"cicd/internal/model"
	"cicd/internal/store"
	"cicd/internal/util"
)

type WebhookService struct {
	Store  *store.Store
	Engine *Engine
}

type hookPayload struct {
	Ref        string `json:"ref"`
	After      string `json:"after"`
	Branch     string `json:"branch"`
	Secret     string `json:"secret"`
	HookName   string `json:"hook_name"`
	ObjectKind string `json:"object_kind"` // GitLab: push / merge_request / tag_push
	HeadCommit struct {
		ID string `json:"id"`
	} `json:"head_commit"`
	Commits []struct {
		ID string `json:"id"`
	} `json:"commits"`
}

func isPushEventName(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "push", "push hook", "push_hooks":
		return true
	default:
		return false
	}
}

// webhookEventHeaders 收集各 Git 平台声明事件类型的请求头。
func webhookEventHeaders(r *http.Request) []string {
	out := []string{}
	for _, h := range []string{
		"X-Gitee-Event", "X-Gitlab-Event", "X-GitHub-Event", "X-Gitea-Event", "X-Gogs-Event",
	} {
		if v := strings.TrimSpace(r.Header.Get(h)); v != "" {
			out = append(out, h+"="+v)
		}
	}
	return out
}

// isPushWebhook 只接受代码 Push 事件，避免各平台的 Merge Request / PR / Issue / Note / Tag 等事件误触发构建。
// 请求头、hook_name、object_kind 只要有一处明确表示非 Push，就拒绝触发；
// 全部为空时按通用 Webhook 兼容处理，再由 commit 去重兜底。
func isPushWebhook(r *http.Request, pl hookPayload) bool {
	indicators := webhookEventHeaders(r)
	if v := strings.TrimSpace(pl.HookName); v != "" {
		indicators = append(indicators, "hook_name="+v)
	}
	if v := strings.TrimSpace(pl.ObjectKind); v != "" {
		indicators = append(indicators, "object_kind="+v)
	}
	if len(indicators) == 0 {
		return true
	}
	for _, item := range indicators {
		value := item
		if i := strings.IndexByte(value, '='); i >= 0 {
			value = value[i+1:]
		}
		if !isPushEventName(value) {
			return false
		}
	}
	return true
}

// payloadCommit 兼容从 Gitee / GitHub / GitLab payload 中提取本次推送的 commit。
func payloadCommit(pl hookPayload) string {
	if pl.After != "" {
		return pl.After
	}
	if pl.HeadCommit.ID != "" {
		return pl.HeadCommit.ID
	}
	for _, c := range pl.Commits {
		if c.ID != "" {
			return c.ID
		}
	}
	return ""
}

// checkWebhookCredential 校验 Webhook 请求凭证。
// 优先级：GitHub 签名 > GitLab / Gitee / 通用 Token > 请求体 secret。
func checkWebhookCredential(r *http.Request, body []byte, secret string) error {
	if sig := r.Header.Get("X-Hub-Signature-256"); sig != "" {
		mac := hmac.New(sha256.New, []byte(secret))
		_, _ = mac.Write(body)
		want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
		if !hmac.Equal([]byte(sig), []byte(want)) {
			return errors.New("GitHub 签名校验失败")
		}
		return nil
	}
	for _, item := range []struct{ header, message string }{
		{"X-Gitlab-Token", "GitLab Token 校验失败"},
		{"X-Gitee-Token", "Gitee Token 校验失败"},
		{"X-CICD-Token", "Token 校验失败"},
	} {
		if tok := r.Header.Get(item.header); tok != "" {
			if tok != secret {
				return errors.New(item.message)
			}
			return nil
		}
	}
	var probe hookPayload
	if json.Unmarshal(body, &probe) != nil || probe.Secret != secret {
		return errors.New("缺少有效的 Webhook 凭证")
	}
	return nil
}

// Handle 支持 GitHub / GitLab / Gitee / 通用 webhook；只有目标分支变化才触发构建
func (h *WebhookService) Handle(w http.ResponseWriter, r *http.Request, projectID int64) {
	p, err := h.Store.GetProject(projectID)
	if err != nil {
		util.Fail(w, 404, "项目不存在")
		return
	}
	if !p.Enabled {
		util.OK(w, map[string]any{"triggered": false, "reason": "项目已停用，已忽略 Webhook 触发"})
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		util.Fail(w, 400, "读取请求体失败")
		return
	}
	if p.WebhookSecret == "" {
		util.Fail(w, 400, "项目未配置 Webhook Secret")
		return
	}

	if err := checkWebhookCredential(r, body, p.WebhookSecret); err != nil {
		util.Fail(w, 401, err.Error())
		return
	}

	var pl hookPayload
	if err := json.Unmarshal(body, &pl); err != nil {
		util.Fail(w, 400, "无效的 JSON")
		return
	}
	if !isPushWebhook(r, pl) {
		util.OK(w, map[string]any{
			"triggered":   false,
			"reason":      "仅处理 Push 事件，已忽略当前事件",
			"events":      webhookEventHeaders(r),
			"hook_name":   pl.HookName,
			"object_kind": pl.ObjectKind,
		})
		return
	}
	branch := pl.Branch
	if branch == "" && strings.HasPrefix(pl.Ref, "refs/heads/") {
		branch = strings.TrimPrefix(pl.Ref, "refs/heads/")
	}
	if branch == "" {
		branch = p.Branch
	}
	want := p.Branch
	if want == "" {
		want = "main"
	}
	if branch != want {
		util.OK(w, map[string]any{"triggered": false, "reason": "分支不匹配", "branch": branch, "watch": want})
		return
	}

	commit := payloadCommit(pl)
	if commit == "" {
		util.OK(w, map[string]any{"triggered": false, "reason": "未获取到 commit，已忽略", "branch": branch})
		return
	}
	var exists int
	err = h.Store.QueryRow(`SELECT 1 FROM builds WHERE project_id=? AND branch=? AND trigger='webhook'
		AND commit_hash=? LIMIT 1`, projectID, branch, commit).Scan(&exists)
	if err == nil {
		util.OK(w, map[string]any{"triggered": false, "reason": "该提交已触发过构建", "branch": branch, "commit": commit})
		return
	}

	pipes, err := h.Store.ListPipelines(projectID)
	if err != nil || len(pipes) == 0 {
		util.Fail(w, 400, "项目尚未配置流水线")
		return
	}
	pipe := pipes[0]
	b := &model.Build{
		ProjectID: projectID, PipelineID: pipe.ID, PipelineName: pipe.Name,
		Trigger: "webhook", Branch: branch, Commit: commit,
		CreatedBy: p.CreatedBy, Operator: "webhook", StartedAt: util.Now(),
	}
	res, err := h.Store.Exec(`INSERT INTO builds(build_no,project_id,pipeline_id,pipeline_name,trigger,branch,commit_hash,
		status,created_by,operator,started_at)
		VALUES((SELECT COALESCE(MAX(build_no),0)+1 FROM builds WHERE project_id=?),?,?,?,?,?,?,'queued',?,?,?)`,
		b.ProjectID, b.ProjectID, b.PipelineID, b.PipelineName, b.Trigger, b.Branch, b.Commit,
		b.CreatedBy, b.Operator, b.StartedAt)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") || strings.Contains(err.Error(), "idx_builds_webhook_commit") {
			util.OK(w, map[string]any{"triggered": false, "reason": "该提交已触发过构建", "branch": branch, "commit": commit})
			return
		}
		util.Fail(w, 500, "创建构建失败: "+err.Error())
		return
	}
	id, _ := res.LastInsertId()
	h.Engine.Start(id)
	util.OK(w, map[string]any{"triggered": true, "build_id": id, "branch": branch, "commit": commit})
}
