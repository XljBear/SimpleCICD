package core

import (
	"context"
	"fmt"
	"strings"

	"cicd/internal/model"
)

// runRegistryPush 把本次构建的镜像推送到指定镜像仓库。
func (e *Engine) runRegistryPush(ctx context.Context, step model.Step, p *model.Project, b *model.Build, tag string, log func(string)) error {
	if step.RegistryID <= 0 {
		return fmt.Errorf("请选择镜像仓库")
	}
	reg, err := e.Store.GetRegistry(step.RegistryID)
	if err != nil {
		return fmt.Errorf("镜像仓库不存在: %w", err)
	}
	if !reg.Enabled {
		return fmt.Errorf("镜像仓库 %s 已停用", reg.Name)
	}

	vars := e.stepTemplateVarsWithProject(b, p)
	// 源镜像：默认用本次构建的 tag
	source := strings.TrimSpace(renderStepTemplate(step.SourceImage, vars))
	source = strings.TrimPrefix(source, "docker://")
	if source == "" {
		source = tag
	}
	if source == "" {
		return fmt.Errorf("没有可用的源镜像，请先执行 docker_build 步骤或填写源镜像")
	}

	// 目标镜像名：默认项目镜像名
	targetName := strings.TrimSpace(renderStepTemplate(step.TargetImage, vars))
	if targetName == "" {
		targetName = strings.TrimSpace(p.ImageName)
	}
	if targetName == "" {
		targetName = strings.TrimSpace(p.Name)
	}
	targetName = strings.ToLower(targetName)

	// 目标 tag：默认取源镜像的 tag 部分
	targetTag := strings.TrimSpace(renderStepTemplate(step.TargetTag, vars))
	if targetTag == "" {
		if i := strings.LastIndex(source, ":"); i > 0 && !strings.Contains(source[i:], "/") {
			targetTag = source[i+1:]
		} else {
			targetTag = "latest"
		}
	}

	// 拼接仓库地址 + 命名空间 + 镜像名
	parts := []string{strings.TrimRight(reg.Address, "/")}
	if ns := strings.Trim(strings.TrimSpace(reg.Namespace), "/"); ns != "" {
		parts = append(parts, ns)
	}
	parts = append(parts, strings.Trim(targetName, "/"))
	target := strings.Join(parts, "/") + ":" + targetTag

	log(fmt.Sprintf("推送镜像到仓库 %s: %s -> %s", reg.Name, source, target))
	if err := e.Docker.RegistryPush(ctx, source, target, reg.Address, reg.Username, reg.Password, log); err != nil {
		return err
	}
	return nil
}
