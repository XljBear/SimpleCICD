package core

import (
	"regexp"
	"strings"

	"cicd/internal/model"
	"cicd/internal/store"
)

// 敏感信息脱敏：日志在落库前统一处理，避免明文进入构建记录/部署记录。
var (
	// URL 中的 user:password@host 凭证，如 https://user:token@github.com/...
	urlCredentialRe = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)[^/@\s]+@`)
	// URL 查询参数中的敏感键
	querySecretRe = regexp.MustCompile(`(?i)([?&](?:token|access_token|api[_-]?key|key|secret|password|passwd|pwd|auth|signature|sig)=)([^&#\s]+)`)
	// 部署日志中的 user@host:port 服务器连接信息
	serverInfoRe = regexp.MustCompile(`[\w.\-]+@[\w.\-]+:\d+`)
)

// redactor 收集当前项目需要精确替换的敏感值（项目变量值、仓库密码等）。
type redactor struct {
	secrets []string
}

func newRedactor(st *store.Store, p *model.Project) *redactor {
	r := &redactor{}
	if st == nil || p == nil {
		return r
	}
	if list, err := st.ListProjectVariables(p.ID); err == nil {
		for _, v := range list {
			if v.Value != "" {
				r.secrets = append(r.secrets, v.Value)
			}
		}
	}
	// 镜像仓库密码：部署/推送日志理论上不输出密码，但做兜底防御
	if list, err := st.ListRegistries(); err == nil {
		for _, reg := range list {
			if reg.Password != "" {
				r.secrets = append(r.secrets, reg.Password)
			}
		}
	}
	// 服务器密码（SSH password 认证）与主机地址（作为精确值兜底脱敏）
	if list, err := st.ListServers(p.ID); err == nil {
		for _, s := range list {
			if s.Password != "" {
				r.secrets = append(r.secrets, s.Password)
			}
			if s.Host != "" {
				r.secrets = append(r.secrets, s.Host)
			}
		}
	}
	return r
}

// Redact 对一段文本做脱敏：URL 凭证、查询参数、服务器连接信息，以及精确的敏感值替换。
func (r *redactor) Redact(s string) string {
	if s == "" || r == nil {
		return s
	}
	s = urlCredentialRe.ReplaceAllString(s, "${1}***@")
	s = querySecretRe.ReplaceAllString(s, "${1}******")
	s = serverInfoRe.ReplaceAllString(s, "***@***:***")
	// 全部替换而非边界匹配：变量值可能连续拼接（如 ${A}${A}${A} -> 123123123），
	// 边界匹配会漏掉中间部分。安全优先，接受对 b123、版本号等少量误伤。
	for _, secret := range r.secrets {
		if secret != "" {
			s = strings.ReplaceAll(s, secret, "******")
		}
	}
	return s
}

// RedactBuildText 供 API 读取时对历史明文记录兜底脱敏。
func RedactBuildText(text string, p *model.Project, st *store.Store) string {
	return newRedactor(st, p).Redact(text)
}

// redactBuildStep 对构建步骤的 command/output 做脱敏（读取时兜底，兼容历史数据）。
func redactBuildStep(st *model.BuildStep, r *redactor) {
	if st == nil || r == nil {
		return
	}
	st.Command = r.Redact(st.Command)
	st.Output = r.Redact(st.Output)
}
