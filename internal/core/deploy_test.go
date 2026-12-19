package core

import (
	"path/filepath"
	"strings"
	"testing"

	"cicd/internal/model"
	"cicd/internal/store"
)

func TestKeepVersionsDefaultAndConfig(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	d := &DeployService{Store: st}

	// 未设置时返回默认值
	if got := d.KeepVersions(); got != DefaultKeepVersions {
		t.Fatalf("默认值应为 %d，实际 %d", DefaultKeepVersions, got)
	}

	// 设置为合法值后应读取到
	if err := d.SetKeepVersions(12); err != nil {
		t.Fatal(err)
	}
	if got := d.KeepVersions(); got != 12 {
		t.Fatalf("设置 12 后应返回 12，实际 %d", got)
	}
	if v := st.GetSetting(SettingKeepVersions); v != "12" {
		t.Fatalf("设置应持久化，实际 %q", v)
	}

	// 非法值回退默认值
	_ = st.SetSetting(SettingKeepVersions, "999")
	if got := d.KeepVersions(); got != DefaultKeepVersions {
		t.Fatalf("非法值应回退默认值，实际 %d", got)
	}
}

func TestSetKeepVersionsRange(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	d := &DeployService{Store: st}
	for _, n := range []int{0, -1, 51, 100} {
		if err := d.SetKeepVersions(n); err == nil {
			t.Fatalf("设置 %d 应被拒绝", n)
		}
	}
	for _, n := range []int{1, 7, 50} {
		if err := d.SetKeepVersions(n); err != nil {
			t.Fatalf("设置 %d 应成功: %v", n, err)
		}
	}
}

// TestRemoteScriptUsesKeepVersions 验证部署脚本使用配置的版本数而非固定值。
func TestRemoteScriptUsesKeepVersions(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	d := &DeployService{Store: st}
	_ = d.SetKeepVersions(9)
	p := &model.Project{Name: "demo", DeployType: "run", DeployPath: "/opt/cicd/demo"}
	script := d.remoteScript(p, model.DeployServer{}, "demo:b7-abc")

	if !strings.Contains(script, "head -n 9 ") {
		t.Fatalf("部署脚本应使用配置的保留数 9:\n%s", script)
	}
	if strings.Contains(script, "head -n 7 ") {
		t.Fatalf("部署脚本不应再使用固定值 7:\n%s", script)
	}
}

// TestKeepVersionsNilStore 验证无 Store 时安全回退默认值。
func TestKeepVersionsNilStore(t *testing.T) {
	d := &DeployService{}
	if got := d.KeepVersions(); got != DefaultKeepVersions {
		t.Fatalf("无 Store 应返回默认值，实际 %d", got)
	}
	var nilDeploy *DeployService
	if got := nilDeploy.KeepVersions(); got != DefaultKeepVersions {
		t.Fatalf("nil Deploy 应返回默认值，实际 %d", got)
	}
}
