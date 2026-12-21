package core

import (
	"context"
	"testing"
)

// 真实 Docker 29.x 的 docker system df --format json 输出（字符串 + 带单位）
func TestParseDockerDFRealOutput(t *testing.T) {
	raw := `{"Active":"21","Reclaimable":"12.36GB (54%)","Size":"22.51GB","TotalCount":"42","Type":"Images"}
{"Active":"3","Reclaimable":"1.236GB (91%)","Size":"1.356GB","TotalCount":"22","Type":"Containers"}
{"Active":"12","Reclaimable":"2.678GB (55%)","Size":"4.837GB","TotalCount":"35","Type":"Local Volumes"}
{"Active":"0","Reclaimable":"17.49GB","Size":"17.55GB","TotalCount":"312","Type":"Build Cache"}`
	st := parseDockerDF(raw)
	if !st.Available {
		t.Fatalf("应解析成功: %s", st.Error)
	}
	if len(st.Items) != 4 {
		t.Fatalf("应有 4 类对象，实际 %d", len(st.Items))
	}
	img := st.Items[0]
	if img.Type != "Images" || img.TotalCount != 42 || img.ActiveCount != 21 {
		t.Fatalf("镜像元数据错误: %+v", img)
	}
	if img.Size != "22.51GB" || img.SizeBytes == 0 {
		t.Fatalf("镜像大小解析错误: %+v", img)
	}
	if img.ReclaimableSize != "12.36GB (54%)" || img.Reclaimable == 0 {
		t.Fatalf("可回收解析错误: %+v", img)
	}
	if st.TotalBytes == 0 || st.ReclaimableBytes == 0 {
		t.Fatalf("汇总不应为 0: total=%d reclaim=%d", st.TotalBytes, st.ReclaimableBytes)
	}
}

// 兼容数字字段（部分版本）
func TestParseDockerDFNumericFields(t *testing.T) {
	raw := `[
		{"Type":"Images","TotalCount":5,"ActiveCount":2,"ReclaimableBytes":1048576,"SizeBytes":5242880},
		{"Type":"Containers","TotalCount":2,"ActiveCount":1,"ReclaimableBytes":0,"SizeBytes":1024}
	]`
	st := parseDockerDF(raw)
	if !st.Available || len(st.Items) != 2 {
		t.Fatalf("应解析出 2 项: available=%v items=%d err=%s", st.Available, len(st.Items), st.Error)
	}
	if st.TotalBytes != 5242880+1024 {
		t.Fatalf("总字节数错误: %d", st.TotalBytes)
	}
	if st.Items[0].Size != "5.0 MB" {
		t.Fatalf("数字字段大小格式化错误: %q", st.Items[0].Size)
	}
}

func TestParseDockerSize(t *testing.T) {
	gb := float64(1 << 30)
	cases := []struct {
		in   string
		want int64
	}{
		{"22.51GB", int64(22.51 * gb)},
		{"12.36GB (54%)", int64(12.36 * gb)},
		{"1.356GB", int64(1.356 * gb)},
		{"512B", 512},
		{"", 0},
		{"bad", 0},
	}
	for _, c := range cases {
		if got := parseDockerSize(c.in); got != c.want {
			t.Errorf("parseDockerSize(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestParseDockerDFEmptyAndBad(t *testing.T) {
	if st := parseDockerDF(""); st.Available {
		t.Fatal("空输出不应标记为可用")
	}
	if st := parseDockerDF("   "); st.Available {
		t.Fatal("纯空白不应标记为可用")
	}
	if st := parseDockerDF("not json at all"); st.Available {
		t.Fatal("非法输出不应标记为可用")
	}
}

func TestDockerDiskUsageDaemonUnavailable(t *testing.T) {
	// daemon 不可用时优雅降级：Available=false 且给出原因，Items 非 nil。
	d := &DockerService{}
	st := d.DockerDiskUsage(context.Background())
	if st.Items == nil {
		t.Fatal("Items 不应为 nil")
	}
	if !st.Available && st.Error == "" {
		t.Fatal("不可用时必须给出错误原因")
	}
	if st.Available && len(st.Items) == 0 {
		t.Fatal("可用时必须有数据项")
	}
}
