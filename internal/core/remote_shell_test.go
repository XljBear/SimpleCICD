package core

import (
	"strings"
	"testing"

	"cicd/internal/model"
)

func TestSelectEnabledServers(t *testing.T) {
	servers := []model.DeployServer{
		{ID: 1, Name: "a", Enabled: true},
		{ID: 2, Name: "b", Enabled: false},
		{ID: 3, Name: "c", Enabled: true},
	}

	all := selectEnabledServers(servers, nil)
	if len(all) != 2 || all[0].ID != 1 || all[1].ID != 3 {
		t.Fatalf("默认应返回全部启用服务器: %v", all)
	}

	selected := selectEnabledServers(servers, []int64{2, 3})
	if len(selected) != 1 || selected[0].ID != 3 {
		t.Fatalf("应只返回启用且被选中的服务器: %v", selected)
	}
}

func TestBuildRemoteScript(t *testing.T) {
	got := buildRemoteScript("/opt/demo", "echo 'hello'")
	if !strings.HasPrefix(got, "cd '/opt/demo'\n") || !strings.Contains(got, "echo 'hello'") {
		t.Fatalf("远程脚本构造失败: %q", got)
	}
	if buildRemoteScript("", "ls") != "ls" {
		t.Fatal("无工作目录时应直接使用原命令")
	}
}
