package core

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"cicd/internal/model"
)

var templateVarRe = regexp.MustCompile(`\$\{([A-Z_]+)\}`)

// parseHeaders 解析每行 "Key: Value" 格式的请求头。
func parseHeaders(raw string) (http.Header, error) {
	h := http.Header{}
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		i := strings.Index(line, ":")
		if i <= 0 {
			return nil, fmt.Errorf("请求头格式错误: %s", line)
		}
		key := strings.TrimSpace(line[:i])
		value := strings.TrimSpace(line[i+1:])
		if key == "" {
			return nil, fmt.Errorf("请求头名称不能为空: %s", line)
		}
		h.Set(key, value)
	}
	return h, nil
}

// renderStepTemplate 替换构建上下文变量，未识别的变量保持原样。
func renderStepTemplate(s string, vars map[string]string) string {
	return templateVarRe.ReplaceAllStringFunc(s, func(m string) string {
		key := strings.TrimSuffix(strings.TrimPrefix(m, "${"), "}")
		if v, ok := vars[key]; ok {
			return v
		}
		return m
	})
}

func stepTemplateVars(b *model.Build, p *model.Project) map[string]string {
	return map[string]string{
		"BUILD_ID":     strconv.FormatInt(b.ID, 10),
		"BUILD_NO":     strconv.FormatInt(b.BuildNo, 10),
		"PROJECT_ID":   strconv.FormatInt(b.ProjectID, 10),
		"PROJECT_NAME": p.Name,
		"BRANCH":       b.Branch,
		"COMMIT":       b.Commit,
		"IMAGE_TAG":    b.ImageTag,
		"TRIGGER":      b.Trigger,
		"OPERATOR":     b.Operator,
	}
}

// runHTTPRequest 执行流水线中的自定义网络请求步骤。
func (e *Engine) runHTTPRequest(ctx context.Context, s model.Step, b *model.Build, p *model.Project, log func(string)) error {
	method := strings.ToUpper(strings.TrimSpace(s.Method))
	if method == "" {
		method = http.MethodGet
	}
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodHead:
	default:
		return fmt.Errorf("不支持的 HTTP 方法: %s", method)
	}

	vars := stepTemplateVars(b, p)
	url := strings.TrimSpace(renderStepTemplate(s.URL, vars))
	if url == "" {
		return fmt.Errorf("未配置请求地址")
	}
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return fmt.Errorf("请求地址必须以 http:// 或 https:// 开头")
	}

	headers, err := parseHeaders(renderStepTemplate(s.Headers, vars))
	if err != nil {
		return err
	}
	body := renderStepTemplate(s.Body, vars)

	timeout := s.Timeout
	if timeout <= 0 {
		timeout = 30
	}
	if timeout > 300 {
		timeout = 300
	}
	reqCtx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, method, url, strings.NewReader(body))
	if err != nil {
		return fmt.Errorf("创建请求失败: %w", err)
	}
	req.Header = headers

	log(fmt.Sprintf("$ %s %s", method, url))
	client := &http.Client{Timeout: time.Duration(timeout) * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("读取响应失败: %w", err)
	}
	log(fmt.Sprintf("HTTP %d %s", resp.StatusCode, http.StatusText(resp.StatusCode)))
	if len(data) == 0 {
		log("(空响应体)")
	} else {
		log(limitHTTPBody(string(data)))
	}

	if s.ExpectStatus > 0 {
		if resp.StatusCode != s.ExpectStatus {
			return fmt.Errorf("期望状态码 %d，实际 %d", s.ExpectStatus, resp.StatusCode)
		}
		return nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP 状态码 %d", resp.StatusCode)
	}
	return nil
}

func limitHTTPBody(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 10000 {
		return s[:10000] + "\n...(响应体已截断)"
	}
	return s
}
