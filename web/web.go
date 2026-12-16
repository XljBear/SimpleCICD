package web

import "embed"

// distFS 包含前端构建后的静态文件，编译时会直接嵌入后端可执行文件。
//
//go:embed dist
var distFS embed.FS

// FS 返回内嵌的前端静态资源文件系统。
func FS() embed.FS {
	return distFS
}
