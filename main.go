package main

import (
	"flag"
	"log"
	"net"
	"net/http"

	"cicd/internal/api"
	"cicd/internal/auth"
	"cicd/internal/core"
	"cicd/internal/store"
	"cicd/internal/util"
)

func main() {
	addr := flag.String("addr", ":8080", "监听地址")
	data := flag.String("data", "./data", "数据目录（数据库/工作区/密钥）")
	webDir := flag.String("web", "", "已废弃：前端页面已内嵌到可执行文件")
	adminUser := flag.String("admin-user", "admin", "初始管理员用户名")
	adminPass := flag.String("admin-pass", "admin123", "初始管理员密码（仅首次生效）")
	flag.Parse()
	_ = webDir

	if err := util.EnsureDir(*data); err != nil {
		log.Fatal(err)
	}
	if err := util.EnsureDir(*data + "/keys"); err != nil {
		log.Fatal(err)
	}
	if err := util.EnsureDir(*data + "/workspaces"); err != nil {
		log.Fatal(err)
	}

	st, err := store.Open(*data + "/cicd.db")
	if err != nil {
		log.Fatal("数据库初始化失败: ", err)
	}
	defer st.Close()

	secret := st.GetSetting("jwt_secret")
	if secret == "" {
		secret = util.Token() + util.Token()
		_ = st.SetSetting("jwt_secret", secret)
	}

	hash, err := auth.HashPassword(*adminPass)
	if err != nil {
		log.Fatal(err)
	}
	if err := st.EnsureAdmin(*adminUser, hash); err != nil {
		log.Fatal(err)
	}

	engine := core.NewEngine(st, *data, *data+"/keys")
	hook := &core.WebhookService{Store: st, Engine: engine}
	srv := &api.Server{
		ST: st, Engine: engine, Hook: hook,
		Cfg: api.Config{JWTSecret: secret, DataDir: *data},
	}

	log.Printf("CI/CD 服务已启动: http://%s (数据目录: %s)", displayAddr(*addr), *data)
	server := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * 1e9,
	}
	log.Fatal(server.ListenAndServe())
}

// displayAddr 把监听地址转换为可展示的 HTTP 主机部分。
// ":8080" 这类只指定端口的地址展示为 localhost:8080；指定 IP 时原样展示。
func displayAddr(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	if host == "" {
		host = "localhost"
	}
	return net.JoinHostPort(host, port)
}
