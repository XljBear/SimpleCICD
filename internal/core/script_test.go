package core

import (
	"strings"
	"testing"
)

func TestToCmdScript(t *testing.T) {
	got := toCmdScript("#!/bin/bash\nexport APP_ENV=prod\nmkdir -p dist/assets\nrm -rf dist/tmp\necho ${APP_ENV}\nnpm install && npm run build\n")

	want := []string{
		`set "APP_ENV=prod"`,
		`if not exist "dist/assets" mkdir "dist/assets"`,
		`if exist "dist/tmp" rmdir /S /Q "dist/tmp"`,
		`echo %APP_ENV%`,
		`npm install && npm run build`,
	}
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Fatalf("cmd script 缺少 %q，实际内容:\n%s", w, got)
		}
	}
	if strings.Contains(got, "#!/bin/bash") {
		t.Fatal("shebang 未从 cmd 脚本中移除")
	}
}

func TestToPowerShellScript(t *testing.T) {
	got := toPowerShellScript("export APP_ENV=prod\nmkdir -p dist/assets\necho ${APP_ENV}\nnpm install && npm run build")

	for _, w := range []string{`$env:APP_ENV = "prod"`, `New-Item -ItemType Directory -Force -Path "dist/assets"`, `echo $env:APP_ENV`} {
		if !strings.Contains(got, w) {
			t.Fatalf("PowerShell 脚本缺少 %q，实际内容:\n%s", w, got)
		}
	}
	if strings.Contains(got, "$env:env") {
		t.Fatalf("环境变量转换异常:\n%s", got)
	}
}
