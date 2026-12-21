package core

import (
	"context"
	"encoding/json"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// DockerUsageType 一类 Docker 对象的磁盘占用
type DockerUsageType struct {
	Type            string `json:"type"`
	TotalCount      int    `json:"total_count"`
	ActiveCount     int    `json:"active_count"`
	SizeBytes       int64  `json:"size_bytes"`
	Size            string `json:"size"`
	Reclaimable     int64  `json:"reclaimable_bytes"`
	ReclaimableSize string `json:"reclaimable_size"`
}

// DockerStats Docker 本地磁盘占用概览
type DockerStats struct {
	Available        bool              `json:"available"`
	Error            string            `json:"error,omitempty"`
	Items            []DockerUsageType `json:"items"`
	TotalBytes       int64             `json:"total_bytes"`
	TotalSize        string            `json:"total_size"`
	ReclaimableBytes int64             `json:"reclaimable_bytes"`
	ReclaimableSize  string            `json:"reclaimable_size"`
}

// dockerDFRow 兼容不同 Docker 版本的字段：
//   - 新版 `docker system df --format json` 输出人类可读字符串（Size:"22.51GB", TotalCount:"42"）
//   - 部分版本/模板输出原始数字字段（SizeBytes, ReclaimableBytes）
//
// 因此用 interface{} 接收，再统一转换。
type dockerDFRow struct {
	Type             string      `json:"Type"`
	TotalCount       interface{} `json:"TotalCount"`
	ActiveCount      interface{} `json:"Active"`
	ActiveCountAlt   interface{} `json:"ActiveCount"`
	Size             interface{} `json:"Size"`
	Reclaimable      interface{} `json:"Reclaimable"`
	SizeBytes        interface{} `json:"SizeBytes"`
	ReclaimableBytes interface{} `json:"ReclaimableBytes"`
}

// DockerDiskUsage 统计本地 Docker 镜像 / 容器 / 构建缓存 / 数据卷占用的磁盘空间。
// 通过 `docker system df --format json` 获取；daemon 不可用或命令失败时返回 Available=false。
func (d *DockerService) DockerDiskUsage(ctx context.Context) DockerStats {
	st := DockerStats{Items: []DockerUsageType{}}
	cmd := exec.CommandContext(ctx, "docker", "system", "df", "--format", "json")
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		st.Error = msg
		return st
	}
	return parseDockerDF(string(out))
}

// parseDockerDF 解析 docker system df --format json 的输出，兼容单个 JSON 数组与逐行 JSON 对象两种格式。
func parseDockerDF(raw string) DockerStats {
	st := DockerStats{Items: []DockerUsageType{}}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		st.Error = "docker system df 输出为空"
		return st
	}
	var rows []dockerDFRow
	if strings.HasPrefix(raw, "[") {
		if err := json.Unmarshal([]byte(raw), &rows); err != nil {
			st.Error = "解析 docker system df 失败: " + err.Error()
			return st
		}
	} else {
		dec := json.NewDecoder(strings.NewReader(raw))
		for {
			var row dockerDFRow
			if err := dec.Decode(&row); err != nil {
				break
			}
			rows = append(rows, row)
		}
	}
	if len(rows) == 0 {
		st.Error = "无法解析 docker system df 输出"
		return st
	}
	st.Available = true
	for _, r := range rows {
		// 大小：优先用数字字段，其次解析带单位字符串
		sizeBytes := toInt64(r.SizeBytes)
		sizeStr := ""
		if s, ok := r.Size.(string); ok && s != "" {
			sizeStr = s
			if sizeBytes == 0 {
				sizeBytes = parseDockerSize(s)
			}
		} else if s, ok := r.Size.(json.Number); ok {
			sizeBytes, _ = strconv.ParseInt(s.String(), 10, 64)
		} else {
			sizeStr = humanSize(sizeBytes)
		}

		reclaimBytes := toInt64(r.ReclaimableBytes)
		reclaimStr := ""
		if s, ok := r.Reclaimable.(string); ok && s != "" {
			reclaimStr = s
			if reclaimBytes == 0 {
				reclaimBytes = parseDockerSize(s)
			}
		} else if s, ok := r.Reclaimable.(json.Number); ok {
			reclaimBytes, _ = strconv.ParseInt(s.String(), 10, 64)
		} else {
			reclaimStr = humanSize(reclaimBytes)
		}

		active := toInt64(r.ActiveCount)
		if active == 0 {
			active = toInt64(r.ActiveCountAlt)
		}
		st.Items = append(st.Items, DockerUsageType{
			Type:            r.Type,
			TotalCount:      int(toInt64(r.TotalCount)),
			ActiveCount:     int(active),
			SizeBytes:       sizeBytes,
			Size:            sizeStr,
			Reclaimable:     reclaimBytes,
			ReclaimableSize: reclaimStr,
		})
		st.TotalBytes += sizeBytes
		st.ReclaimableBytes += reclaimBytes
	}
	st.TotalSize = humanSize(st.TotalBytes)
	st.ReclaimableSize = humanSize(st.ReclaimableBytes)
	return st
}

// toInt64 把 interface{} 中的数字（float64 / json.Number / 数字字符串）转为 int64。
func toInt64(v interface{}) int64 {
	switch x := v.(type) {
	case float64:
		return int64(x)
	case json.Number:
		n, _ := strconv.ParseInt(x.String(), 10, 64)
		return n
	case string:
		n, _ := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n
	}
	return 0
}

var sizeRe = regexp.MustCompile(`(?i)^([\d.]+)\s*([kmgtp]?i?b?)$`)

// parseDockerSize 把 Docker 人类可读大小（如 "22.51GB"、"1.236GB (54%)"）解析为字节数。
func parseDockerSize(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	// 去掉括号内的百分比后缀，如 "12.36GB (54%)" -> "12.36GB"
	if i := strings.Index(s, "("); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	m := sizeRe.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	num, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0
	}
	unit := strings.ToUpper(m[2])
	unit = strings.TrimSuffix(unit, "B")
	unit = strings.TrimSuffix(unit, "I")
	mult := int64(1)
	switch unit {
	case "K":
		mult = 1 << 10
	case "M":
		mult = 1 << 20
	case "G":
		mult = 1 << 30
	case "T":
		mult = 1 << 40
	case "P":
		mult = 1 << 50
	}
	return int64(num * float64(mult))
}
