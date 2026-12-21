package core

import (
	"bufio"
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// ProjectImage 本地一个项目构建镜像
type ProjectImage struct {
	Repository string `json:"repository"`
	Tag        string `json:"tag"`
	FullRef    string `json:"full_ref"`
	ImageID    string `json:"image_id"`
	BuildID    int64  `json:"build_id"` // 从 tag 解析出的项目内构建编号，0 表示非构建 tag（如 latest）
	Commit     string `json:"commit"`
	SizeBytes  int64  `json:"size_bytes"`
	Size       string `json:"size"`
	CreatedAt  string `json:"created_at"`
	Dangling   bool   `json:"dangling"` // 是否为悬空镜像 <none>
}

// ProjectImageStats 项目镜像概览
type ProjectImageStats struct {
	Available  bool           `json:"available"`
	Error      string         `json:"error,omitempty"`
	ImageName  string         `json:"image_name"`
	Images     []ProjectImage `json:"images"`
	TotalBytes int64          `json:"total_bytes"`
	TotalSize  string         `json:"total_size"`
}

// ProjectImageCleanResult 清理结果
type ProjectImageCleanResult struct {
	Removed    []string `json:"removed"`
	FreedBytes int64    `json:"freed_bytes"`
	Freed      string   `json:"freed"`
	Kept       int      `json:"kept"`
	Error      string   `json:"error,omitempty"`
}

// buildTagRe 匹配项目构建镜像 tag: b{项目内构建编号}-{commit}
var buildTagRe = regexp.MustCompile(`^b(\d+)-([0-9a-fA-F]+)$`)

// listLocalImages 返回本机所有镜像（repository, tag, id, createdAt）
func listLocalImages(ctx context.Context) ([]ProjectImage, error) {
	cmd := exec.CommandContext(ctx, "docker", "images", "--format", "{{.Repository}}|{{.Tag}}|{{.ID}}|{{.CreatedAt}}")
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	images := []ProjectImage{}
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		parts := strings.Split(line, "|")
		if len(parts) < 4 {
			continue
		}
		img := ProjectImage{
			Repository: strings.TrimSpace(parts[0]),
			Tag:        strings.TrimSpace(parts[1]),
			ImageID:    strings.TrimSpace(parts[2]),
			CreatedAt:  strings.TrimSpace(parts[3]),
		}
		if img.Repository == "<none>" {
			img.Dangling = true
		}
		img.FullRef = img.Repository + ":" + img.Tag
		if m := buildTagRe.FindStringSubmatch(img.Tag); m != nil {
			img.BuildID, _ = strconv.ParseInt(m[1], 10, 64)
			img.Commit = m[2]
		}
		// 获取精确字节大小
		if !img.Dangling {
			szCmd := exec.CommandContext(ctx, "docker", "image", "inspect", img.FullRef, "--format", "{{.Size}}")
			if szOut, e := szCmd.Output(); e == nil {
				if n, e2 := strconv.ParseInt(strings.TrimSpace(string(szOut)), 10, 64); e2 == nil {
					img.SizeBytes = n
					img.Size = humanSize(n)
				}
			}
		}
		images = append(images, img)
	}
	return images, sc.Err()
}

// ProjectImages 列出属于指定项目镜像名的本地构建镜像（精确匹配 repository == imageName）。
// 包含 latest 等非构建 tag（BuildID=0），但只有 b{id}-{commit} 格式的才会被清理。
func (d *DockerService) ProjectImages(ctx context.Context, imageName string) ProjectImageStats {
	st := ProjectImageStats{ImageName: imageName, Images: []ProjectImage{}}
	imageName = strings.TrimSpace(imageName)
	if imageName == "" {
		st.Error = "项目未配置镜像名称"
		return st
	}
	all, err := listLocalImages(ctx)
	if err != nil {
		msg := strings.TrimSpace(err.Error())
		st.Error = msg
		return st
	}
	st.Available = true
	for _, img := range all {
		if img.Repository != imageName {
			continue
		}
		st.Images = append(st.Images, img)
		st.TotalBytes += img.SizeBytes
	}
	// 按构建号从新到旧排序（非构建 tag 排最后）
	sort.Slice(st.Images, func(i, j int) bool {
		return st.Images[i].BuildID > st.Images[j].BuildID
	})
	st.TotalSize = humanSize(st.TotalBytes)
	return st
}

// CleanProjectImages 清理项目的本地旧构建镜像，保留最近 keep 个 b{id}-{commit} 镜像。
// 非构建 tag（如 latest）、其他仓库镜像一律不动。
// 返回删除的镜像引用与释放字节数。
func (d *DockerService) CleanProjectImages(ctx context.Context, imageName string, keep int) ProjectImageCleanResult {
	res := ProjectImageCleanResult{Removed: []string{}}
	if keep < 0 {
		keep = 0
	}
	stats := d.ProjectImages(ctx, imageName)
	if !stats.Available {
		res.Error = stats.Error
		return res
	}
	// 仅收集构建 tag 镜像（BuildID > 0）
	var buildImages []ProjectImage
	for _, img := range stats.Images {
		if img.BuildID > 0 {
			buildImages = append(buildImages, img)
		}
	}
	if len(buildImages) <= keep {
		res.Kept = len(buildImages)
		return res
	}
	toRemove := buildImages[keep:]
	removed, freed := []string{}, int64(0)
	for _, img := range toRemove {
		cmd := exec.CommandContext(ctx, "docker", "rmi", "-f", img.FullRef)
		if _, err := cmd.CombinedOutput(); err == nil {
			removed = append(removed, fmt.Sprintf("%s (%s)", img.FullRef, img.Size))
			freed += img.SizeBytes
		}
	}
	res.Removed = removed
	res.FreedBytes = freed
	res.Freed = humanSize(freed)
	res.Kept = keep
	return res
}
