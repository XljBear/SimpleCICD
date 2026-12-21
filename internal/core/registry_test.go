package core

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"cicd/internal/model"
	"cicd/internal/store"
	"cicd/internal/util"
)

func TestRegistryStoreEncryptPassword(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	r := &model.Registry{
		Name: "内网仓库", Address: "registry.example.com:5000", Username: "admin",
		Password: "s3cr3t", Namespace: "team", Enabled: true,
	}
	id, err := st.SaveRegistry(r)
	if err != nil {
		t.Fatal(err)
	}
	// 读取时密码解密还原
	got, err := st.GetRegistry(id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Password != "s3cr3t" {
		t.Fatalf("密码应解密还原，实际 %q", got.Password)
	}
	// 数据库里不能是明文
	var raw string
	_ = st.QueryRow(`SELECT password FROM registries WHERE id=?`, id).Scan(&raw)
	if raw == "s3cr3t" || strings.Contains(raw, "s3cr3t") {
		t.Fatal("数据库里密码不应明文存储")
	}
}

func TestRegistryStoreUpdateKeepPassword(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	id, err := st.SaveRegistry(&model.Registry{Name: "r", Address: "reg.local", Password: "pass1", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	// 更新时留空密码应保留原密码
	_, err = st.SaveRegistry(&model.Registry{ID: id, Name: "r2", Address: "reg.local:5000", Password: "", Enabled: false})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := st.GetRegistry(id)
	if got.Name != "r2" || got.Address != "reg.local:5000" || got.Enabled {
		t.Fatalf("更新字段错误: %+v", got)
	}
	if got.Password != "pass1" {
		t.Fatalf("留空密码应保留原密码，实际 %q", got.Password)
	}
}

func TestEncryptDecryptSecret(t *testing.T) {
	enc, err := util.EncryptSecret("hello")
	if err != nil {
		t.Fatal(err)
	}
	if enc == "hello" {
		t.Fatal("加密后不应等于明文")
	}
	if got := util.DecryptSecret(enc); got != "hello" {
		t.Fatalf("解密错误: %q", got)
	}
	if got := util.DecryptSecret("legacy-plain"); got != "legacy-plain" {
		t.Fatalf("历史明文应原样返回: %q", got)
	}
}

func TestRunRegistryPushNoRegistry(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Store: st}
	err = e.runRegistryPush(nil, model.Step{Type: "registry_push"}, &model.Project{}, &model.Build{}, "img:tag", func(string) {})
	if err == nil || !strings.Contains(err.Error(), "请选择镜像仓库") {
		t.Fatalf("未选择仓库应报错，实际 %v", err)
	}
}

// 匿名仓库（无用户名）测试连接应跳过登录，不再触发交互式登录错误。
func TestRegistryLoginAnonymousSkipsLogin(t *testing.T) {
	d := &DockerService{}
	out, err := d.RegistryLogin(context.Background(), "registry.example.com", "", "")
	if err != nil {
		t.Fatalf("匿名仓库应跳过登录，实际报错: %v", err)
	}
	if !strings.Contains(out, "匿名") {
		t.Fatalf("应提示按匿名仓库处理，实际: %q", out)
	}
}

// 空地址应直接报错。
func TestRegistryLoginEmptyAddress(t *testing.T) {
	d := &DockerService{}
	if _, err := d.RegistryLogin(context.Background(), "", "user", "pass"); err == nil {
		t.Fatal("空地址应报错")
	}
}
