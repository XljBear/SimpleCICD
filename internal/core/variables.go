package core

import (
	"strconv"

	"cicd/internal/model"
)

// BuildVariable 描述一个可在流水线步骤中使用的构建变量。
type BuildVariable struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Example     string `json:"example"`
}

// buildVariableDef 同时保存变量的展示信息与取值函数，确保「展示的变量」与
// 「实际替换的变量」来自同一份定义，不会不同步。
type buildVariableDef struct {
	BuildVariable
	resolve func(b *model.Build, p *model.Project) string
}

var buildVariableDefs = []buildVariableDef{
	{BuildVariable{"BUILD_ID", "本次构建的数据库 ID", "128"}, func(b *model.Build, p *model.Project) string { return strconv.FormatInt(b.ID, 10) }},
	{BuildVariable{"BUILD_NO", "本项目内的构建编号，从 1 开始", "7"}, func(b *model.Build, p *model.Project) string { return strconv.FormatInt(b.BuildNo, 10) }},
	{BuildVariable{"PROJECT_ID", "项目 ID", "3"}, func(b *model.Build, p *model.Project) string { return strconv.FormatInt(b.ProjectID, 10) }},
	{BuildVariable{"PROJECT_NAME", "项目名称", "my-app"}, func(b *model.Build, p *model.Project) string { return p.Name }},
	{BuildVariable{"BRANCH", "本次构建的代码分支", "main"}, func(b *model.Build, p *model.Project) string { return b.Branch }},
	{BuildVariable{"COMMIT", "本次构建的提交号", "a1b2c3d"}, func(b *model.Build, p *model.Project) string { return b.Commit }},
	{BuildVariable{"IMAGE_TAG", "本次构建的镜像标签，未构建镜像时为空", "my-app:b7-a1b2c3d"}, func(b *model.Build, p *model.Project) string { return b.ImageTag }},
	{BuildVariable{"TRIGGER", "触发方式：manual / webhook", "manual"}, func(b *model.Build, p *model.Project) string { return b.Trigger }},
	{BuildVariable{"OPERATOR", "触发构建的用户名", "admin"}, func(b *model.Build, p *model.Project) string { return b.Operator }},
}

// ListBuildVariables 返回全部构建变量的展示信息（供前端查看）。
func ListBuildVariables() []BuildVariable {
	out := make([]BuildVariable, 0, len(buildVariableDefs))
	for _, d := range buildVariableDefs {
		out = append(out, d.BuildVariable)
	}
	return out
}

// stepTemplateVars 根据构建上下文生成变量名到实际值的映射。
func stepTemplateVars(b *model.Build, p *model.Project) map[string]string {
	vars := make(map[string]string, len(buildVariableDefs))
	for _, d := range buildVariableDefs {
		vars[d.Name] = d.resolve(b, p)
	}
	return vars
}
