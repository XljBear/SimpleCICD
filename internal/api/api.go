package api

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"cicd/internal/auth"
	"cicd/internal/core"
	"cicd/internal/model"
	"cicd/internal/store"
	"cicd/internal/util"
	"cicd/web"
)

type Config struct {
	JWTSecret string
	DataDir   string
}

type Server struct {
	ST     *store.Store
	Engine *core.Engine
	Hook   *core.WebhookService
	Cfg    Config
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("POST /api/auth/login", s.login)
	mux.HandleFunc("POST /api/auth/login/2fa", s.login2FA)
	mux.HandleFunc("POST /api/webhook/{id}", s.webhook)
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) { util.OK(w, "ok") })

	mux.Handle("GET /api/auth/me", s.authn(s.me))
	mux.Handle("GET /api/me/2fa", s.authn(s.twoFAStatus))
	mux.Handle("POST /api/me/2fa/setup", s.authn(s.twoFASetup))
	mux.Handle("POST /api/me/2fa/enable", s.authn(s.twoFAEnable))
	mux.Handle("POST /api/me/2fa/disable", s.authn(s.twoFADisable))
	mux.Handle("POST /api/me/2fa/recovery", s.authn(s.twoFARegenerate))
	mux.Handle("GET /api/users/simple", s.authn(s.listUsersSimple))
	mux.Handle("GET /api/users", s.admin(s.listUsers))
	mux.Handle("POST /api/users", s.admin(s.createUser))
	mux.Handle("PUT /api/users/{id}", s.authn(s.updateUser))
	mux.Handle("DELETE /api/users/{id}", s.admin(s.deleteUser))
	mux.Handle("PUT /api/users/{id}/role", s.admin(s.updateUserRole))

	mux.Handle("GET /api/registries", s.authn(s.listRegistries))
	mux.Handle("GET /api/registries/{id}", s.authn(s.getRegistry))
	mux.Handle("POST /api/registries", s.admin(s.saveRegistry))
	mux.Handle("PUT /api/registries/{id}", s.admin(s.saveRegistry))
	mux.Handle("DELETE /api/registries/{id}", s.admin(s.deleteRegistry))
	mux.Handle("POST /api/registries/test", s.admin(s.testRegistry))

	mux.Handle("GET /api/keys", s.authn(s.listKeys))
	mux.Handle("POST /api/keys", s.admin(s.createKey))
	mux.Handle("POST /api/keys/generate", s.admin(s.generateKey))
	mux.Handle("PUT /api/keys/{id}", s.admin(s.renameKey))
	mux.Handle("DELETE /api/keys/{id}", s.admin(s.deleteKey))

	mux.Handle("GET /api/projects", s.authn(s.listProjects))
	mux.Handle("POST /api/projects", s.admin(s.saveProject))
	mux.Handle("GET /api/projects/{id}", s.proj(0, s.getProject))
	mux.Handle("PUT /api/projects/{id}", s.proj(2, s.saveProject))
	mux.Handle("POST /api/projects/{id}/webhook-secret/reset", s.proj(2, s.resetWebhookSecret))
	mux.Handle("GET /api/projects/{id}/images", s.proj(0, s.projectImages))
	mux.Handle("POST /api/projects/{id}/images/cleanup", s.proj(2, s.cleanProjectImages))
	mux.Handle("DELETE /api/projects/{id}", s.admin(s.deleteProject))

	mux.Handle("GET /api/projects/{projectID}/members", s.proj(0, s.listMembers))
	mux.Handle("POST /api/projects/{projectID}/members", s.proj(2, s.setMember))
	mux.Handle("DELETE /api/projects/{projectID}/members/{uid}", s.proj(2, s.removeMember))

	mux.Handle("GET /api/projects/{projectID}/variables", s.proj(0, s.listProjectVariables))
	mux.Handle("POST /api/projects/{projectID}/variables", s.proj(2, s.saveProjectVariable))
	mux.Handle("PUT /api/projects/{projectID}/variables/{id}", s.proj(2, s.saveProjectVariable))
	mux.Handle("DELETE /api/projects/{projectID}/variables/{id}", s.proj(2, s.deleteProjectVariable))

	mux.Handle("GET /api/projects/{projectID}/pipelines", s.proj(0, s.listPipelines))
	mux.Handle("POST /api/pipelines", s.authn(s.savePipeline))
	mux.Handle("PUT /api/pipelines/{id}", s.authn(s.savePipeline))
	mux.Handle("DELETE /api/pipelines/{id}", s.authn(s.deletePipeline))

	mux.Handle("GET /api/projects/{projectID}/builds", s.proj(0, s.listBuilds))
	mux.Handle("POST /api/projects/{projectID}/builds", s.proj(1, s.triggerBuild))
	mux.Handle("GET /api/builds/{id}", s.authn(s.getBuild))
	mux.Handle("POST /api/builds/{id}/cancel", s.authn(s.cancelBuild))

	mux.Handle("GET /api/projects/{projectID}/servers", s.proj(0, s.listServers))
	mux.Handle("GET /api/servers", s.admin(s.listAllServers))
	mux.Handle("POST /api/servers", s.admin(s.saveServer))
	mux.Handle("PUT /api/servers/{id}", s.admin(s.saveServer))
	mux.Handle("DELETE /api/servers/{id}", s.admin(s.deleteServer))

	mux.Handle("GET /api/projects/{projectID}/records", s.proj(0, s.listRecords))
	mux.Handle("POST /api/records/{id}/rollback", s.authn(s.rollback))

	mux.Handle("GET /api/workspaces/stats", s.admin(s.workspaceStats))
	mux.Handle("GET /api/docker/stats", s.admin(s.dockerStats))
	mux.Handle("POST /api/workspaces/cleanup", s.admin(s.cleanupWorkspaces))
	mux.Handle("POST /api/workspaces/clear", s.admin(s.clearWorkspaces))

	mux.Handle("GET /api/settings", s.admin(s.getSettings))
	mux.Handle("PUT /api/settings", s.admin(s.updateSettings))

	mux.Handle("GET /api/build-variables", s.authn(s.listBuildVariables))

	mux.Handle("/", s.spa())
	return mux
}

func (s *Server) authn(h http.HandlerFunc) http.Handler {
	return auth.Middleware(s.ST, s.Cfg.JWTSecret, h)
}
func (s *Server) admin(h http.HandlerFunc) http.Handler {
	return auth.Middleware(s.ST, s.Cfg.JWTSecret, auth.RequireRole("admin", h))
}
func (s *Server) proj(level int, h http.HandlerFunc) http.Handler {
	return s.authn(func(w http.ResponseWriter, r *http.Request) {
		u := auth.User(r)
		pid := util.Int64(r.PathValue("projectID"))
		if pid == 0 {
			pid = util.Int64(r.PathValue("id"))
		}
		if s.ST.Can(u.ID, u.Role, pid) < level {
			util.Fail(w, 403, "没有该项目的操作权限")
			return
		}
		h(w, r)
	})
}

// ---------- auth ----------

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Username, Password string }
	if err := util.Body(r, &in); err != nil {
		util.Fail(w, 400, "参数错误")
		return
	}
	u, err := s.ST.GetUserByUsername(in.Username)
	if err != nil || !auth.CheckPassword(u.PasswordHash, in.Password) {
		util.Fail(w, 401, "用户名或密码错误")
		return
	}
	// 开启了两步验证：先发一个短时中间令牌，客户端用它完成二次校验
	if two, err := s.ST.Get2FA(u.ID); err == nil && two.Enabled {
		pending := util.SignToken(util.Claims{
			UserID: u.ID, Username: u.Username, Role: u.Role,
			Exp: time.Now().Add(5 * time.Minute).Unix(), Pending2FA: true,
		}, s.Cfg.JWTSecret)
		util.OK(w, map[string]any{"two_factor_required": true, "token": pending})
		return
	}
	tok := s.issueToken(u)
	util.OK(w, map[string]any{"token": tok, "user": u})
}

// issueToken 签发正式的 7 天登录令牌。
func (s *Server) issueToken(u *model.User) string {
	return util.SignToken(util.Claims{
		UserID: u.ID, Username: u.Username, Role: u.Role,
		Exp: time.Now().Add(7 * 24 * time.Hour).Unix(),
	}, s.Cfg.JWTSecret)
}

// login2FA 用中间令牌 + TOTP 验证码或恢复码完成登录。
func (s *Server) login2FA(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
		Code  string `json:"code"`
	}
	if err := util.Body(r, &in); err != nil {
		util.Fail(w, 400, "参数错误")
		return
	}
	c, err := util.ParseToken(strings.TrimSpace(in.Token), s.Cfg.JWTSecret)
	if err != nil || !c.Pending2FA {
		util.Fail(w, 401, "验证已失效，请重新登录")
		return
	}
	two, err := s.ST.Get2FA(c.UserID)
	if err != nil || !two.Enabled {
		util.Fail(w, 401, "两步验证状态已变更，请重新登录")
		return
	}
	code := strings.TrimSpace(in.Code)
	verified := false
	if auth.VerifyTOTP(two.Secret, code) {
		verified = true
	} else {
		// 尝试恢复码（单个使用）
		recs, _ := s.ST.ListRecoveryCodes(c.UserID)
		for _, rec := range recs {
			if auth.CheckPassword(rec.CodeHash, code) {
				_ = s.ST.MarkRecoveryCodeUsed(rec.ID)
				verified = true
				break
			}
		}
	}
	if !verified {
		util.Fail(w, 401, "验证码或恢复码错误")
		return
	}
	u, err := s.ST.GetUserByID(c.UserID)
	if err != nil {
		util.Fail(w, 401, "用户不存在")
		return
	}
	util.OK(w, map[string]any{"token": s.issueToken(u), "user": u})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) { util.OK(w, auth.User(r)) }

// ---------- 两步验证管理（仅本人） ----------

func (s *Server) twoFAStatus(w http.ResponseWriter, r *http.Request) {
	u := auth.User(r)
	two, err := s.ST.Get2FA(u.ID)
	enabled := err == nil && two.Enabled
	util.OK(w, map[string]any{
		"enabled":       enabled,
		"recovery_left": s.ST.CountUnusedRecoveryCodes(u.ID),
	})
}

// twoFASetup 生成新的密钥（未启用状态），返回密钥与二维码 URI。需要当前密码。
func (s *Server) twoFASetup(w http.ResponseWriter, r *http.Request) {
	u := auth.User(r)
	var in struct {
		Password string `json:"password"`
	}
	if err := util.Body(r, &in); err != nil {
		util.Fail(w, 400, "参数错误")
		return
	}
	if !auth.CheckPassword(u.PasswordHash, in.Password) {
		util.Fail(w, 401, "当前密码错误")
		return
	}
	secret, err := auth.GenerateTOTPSecret()
	if err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	// 覆盖写为未启用状态（重新绑定作废旧密钥）
	cfg := &model.User2FA{UserID: u.ID, Secret: secret, Enabled: false}
	if err := s.ST.Save2FA(cfg); err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	util.OK(w, map[string]any{
		"secret": secret,
		"uri":    auth.TOTPProvisionURI(secret, u.Username, "EasyCICD"),
	})
}

// twoFAEnable 用验证器生成的验证码确认启用，并返回一次性恢复码（仅此一次展示）。
func (s *Server) twoFAEnable(w http.ResponseWriter, r *http.Request) {
	u := auth.User(r)
	two, err := s.ST.Get2FA(u.ID)
	if err != nil || two.Secret == "" {
		util.Fail(w, 400, "请先获取并绑定密钥")
		return
	}
	var in struct {
		Code string `json:"code"`
	}
	if err := util.Body(r, &in); err != nil {
		util.Fail(w, 400, "参数错误")
		return
	}
	if !auth.VerifyTOTP(two.Secret, in.Code) {
		util.Fail(w, 400, "验证码错误，请检查时间是否同步")
		return
	}
	two.Enabled = true
	if err := s.ST.Save2FA(two); err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	codes, err := s.buildRecoveryCodes(u.ID)
	if err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	util.OK(w, map[string]any{"recovery_codes": codes})
}

// buildRecoveryCodes 生成恢复码明文并返回，库中只存 bcrypt 哈希，同时替换旧码。
func (s *Server) buildRecoveryCodes(userID int64) ([]string, error) {
	codes, err := auth.GenerateRecoveryCodes(10)
	if err != nil {
		return nil, err
	}
	hashes := make([]string, 0, len(codes))
	for _, c := range codes {
		h, err := auth.HashPassword(c)
		if err != nil {
			return nil, err
		}
		hashes = append(hashes, h)
	}
	if err := s.ST.DeleteRecoveryCodes(userID); err != nil {
		return nil, err
	}
	if err := s.ST.CreateRecoveryCodes(userID, hashes); err != nil {
		return nil, err
	}
	return codes, nil
}

// twoFADisable 关闭两步验证，需要当前密码 + 验证码（TOTP 或恢复码）。
func (s *Server) twoFADisable(w http.ResponseWriter, r *http.Request) {
	u := auth.User(r)
	var in struct{ Password, Code string }
	if err := util.Body(r, &in); err != nil {
		util.Fail(w, 400, "参数错误")
		return
	}
	if !auth.CheckPassword(u.PasswordHash, in.Password) {
		util.Fail(w, 401, "当前密码错误")
		return
	}
	if !s.verify2FACode(u, in.Code) {
		util.Fail(w, 400, "验证码或恢复码错误")
		return
	}
	_ = s.ST.Delete2FA(u.ID)
	_ = s.ST.DeleteRecoveryCodes(u.ID)
	util.OK(w, nil)
}

// twoFARegenerate 重新生成恢复码，旧码立即失效。需要当前密码 + 验证码。
func (s *Server) twoFARegenerate(w http.ResponseWriter, r *http.Request) {
	u := auth.User(r)
	var in struct{ Password, Code string }
	if err := util.Body(r, &in); err != nil {
		util.Fail(w, 400, "参数错误")
		return
	}
	if !auth.CheckPassword(u.PasswordHash, in.Password) {
		util.Fail(w, 401, "当前密码错误")
		return
	}
	if !s.verify2FACode(u, in.Code) {
		util.Fail(w, 400, "验证码或恢复码错误")
		return
	}
	codes, err := s.buildRecoveryCodes(u.ID)
	if err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	util.OK(w, map[string]any{"recovery_codes": codes})
}

// verify2FACode 校验 TOTP 或恢复码（恢复码用后失效）。
func (s *Server) verify2FACode(u *model.User, code string) bool {
	two, err := s.ST.Get2FA(u.ID)
	if err == nil && two.Enabled && auth.VerifyTOTP(two.Secret, code) {
		return true
	}
	recs, _ := s.ST.ListRecoveryCodes(u.ID)
	for _, rec := range recs {
		if auth.CheckPassword(rec.CodeHash, code) {
			_ = s.ST.MarkRecoveryCodeUsed(rec.ID)
			return true
		}
	}
	return false
}

// listBuildVariables 返回流水线步骤中可用的全部构建变量及其说明。
func (s *Server) listBuildVariables(w http.ResponseWriter, r *http.Request) {
	util.OK(w, core.ListBuildVariables())
}

// ---------- users ----------

func (s *Server) listUsersSimple(w http.ResponseWriter, r *http.Request) {
	u, err := s.ST.ListUsers()
	if err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	type item struct {
		ID       int64  `json:"id"`
		Username string `json:"username"`
		Role     string `json:"role"`
	}
	out := []item{}
	for _, v := range u {
		out = append(out, item{v.ID, v.Username, v.Role})
	}
	util.OK(w, out)
}
func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	u, err := s.ST.ListUsers()
	if err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	enabled := s.ST.ListEnabled2FAUserIDs()
	for i := range u {
		u[i].TwoFactorEnabled = enabled[u[i].ID]
	}
	util.OK(w, u)
}
func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	var in struct{ Username, Password, Role string }
	if err := util.Body(r, &in); err != nil {
		util.Fail(w, 400, "参数错误")
		return
	}
	if in.Username == "" || len(in.Password) < 6 {
		util.Fail(w, 400, "用户名非空且密码至少 6 位")
		return
	}
	if in.Role != "admin" && in.Role != "developer" {
		in.Role = "developer"
	}
	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	id, err := s.ST.CreateUser(in.Username, hash, in.Role)
	if err != nil {
		util.Fail(w, 400, "创建失败，用户名可能已存在")
		return
	}
	u, _ := s.ST.GetUserByID(id)
	util.OK(w, u)
}
func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	id := util.Int64(r.PathValue("id"))
	me := auth.User(r)
	if id <= 0 {
		util.Fail(w, 400, "无效用户")
		return
	}
	if id != me.ID && me.Role != "admin" {
		util.Fail(w, 403, "只能修改自己的账号")
		return
	}
	if _, err := s.ST.GetUserByID(id); err != nil {
		util.Fail(w, 404, "用户不存在")
		return
	}

	var in struct {
		Username    string `json:"username"`
		Password    string `json:"password"`
		OldPassword string `json:"old_password"`
	}
	if err := util.Body(r, &in); err != nil {
		util.Fail(w, 400, "参数错误")
		return
	}
	in.Username = strings.TrimSpace(in.Username)
	if in.Username == "" && in.Password == "" {
		util.Fail(w, 400, "没有需要修改的内容")
		return
	}
	if in.Password != "" && len(in.Password) < 6 {
		util.Fail(w, 400, "新密码至少 6 位")
		return
	}
	if id == me.ID && !auth.CheckPassword(me.PasswordHash, in.OldPassword) {
		util.Fail(w, 400, "当前密码错误")
		return
	}

	hash := ""
	if in.Password != "" {
		h, err := auth.HashPassword(in.Password)
		if err != nil {
			util.Fail(w, 500, err.Error())
			return
		}
		hash = h
	}
	if err := s.ST.UpdateUser(id, in.Username, hash); err != nil {
		util.Fail(w, 400, "更新失败，用户名可能已存在")
		return
	}
	u, _ := s.ST.GetUserByID(id)
	util.OK(w, u)
}
func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	if util.Int64(r.PathValue("id")) == auth.User(r).ID {
		util.Fail(w, 400, "不能删除当前登录用户")
		return
	}
	if err := s.ST.DeleteUser(util.Int64(r.PathValue("id"))); err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	util.OK(w, nil)
}
func (s *Server) updateUserRole(w http.ResponseWriter, r *http.Request) {
	var in struct{ Role string }
	_ = util.Body(r, &in)
	if in.Role != "admin" && in.Role != "developer" {
		util.Fail(w, 400, "无效角色")
		return
	}
	if err := s.ST.SetUserRole(util.Int64(r.PathValue("id")), in.Role); err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	util.OK(w, nil)
}

// ---------- project variables ----------

func (s *Server) listProjectVariables(w http.ResponseWriter, r *http.Request) {
	pid := util.Int64(r.PathValue("projectID"))
	list, err := s.ST.ListProjectVariables(pid)
	if err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	// 仅项目管理员及以上可查看变量值；其他成员只返回变量名，避免密钥类变量泄露。
	u := auth.User(r)
	if u == nil || s.ST.Can(u.ID, u.Role, pid) < 2 {
		for i := range list {
			list[i].Value = ""
		}
	}
	util.OK(w, list)
}

func (s *Server) saveProjectVariable(w http.ResponseWriter, r *http.Request) {
	var in model.ProjectVariable
	if err := util.Body(r, &in); err != nil {
		util.Fail(w, 400, "参数错误")
		return
	}
	in.ProjectID = util.Int64(r.PathValue("projectID"))
	if err := core.ValidateCustomVariableName(in.Name); err != nil {
		util.Fail(w, 400, err.Error())
		return
	}
	if in.ID > 0 {
		old, err := s.ST.GetProjectVariable(in.ID)
		if err != nil || old.ProjectID != in.ProjectID {
			util.Fail(w, 404, "变量不存在")
			return
		}
	}
	id, err := s.ST.SaveProjectVariable(&in)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			util.Fail(w, 400, "变量名已存在")
			return
		}
		util.Fail(w, 500, err.Error())
		return
	}
	v, _ := s.ST.GetProjectVariable(id)
	util.OK(w, v)
}

func (s *Server) deleteProjectVariable(w http.ResponseWriter, r *http.Request) {
	id := util.Int64(r.PathValue("id"))
	pid := util.Int64(r.PathValue("projectID"))
	if old, err := s.ST.GetProjectVariable(id); err != nil || old.ProjectID != pid {
		util.Fail(w, 404, "变量不存在")
		return
	}
	if err := s.ST.DeleteProjectVariable(id); err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	util.OK(w, nil)
}

// ---------- registries ----------

func maskRegistry(r *model.Registry) {
	if r.Password != "" {
		r.Password = "********"
	}
}

func (s *Server) listRegistries(w http.ResponseWriter, r *http.Request) {
	list, err := s.ST.ListRegistries()
	if err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	// 列表统一脱敏密码（明文仅在单条 get 中返回给管理员）
	for i := range list {
		maskRegistry(&list[i])
	}
	util.OK(w, list)
}

func (s *Server) getRegistry(w http.ResponseWriter, r *http.Request) {
	reg, err := s.ST.GetRegistry(util.Int64(r.PathValue("id")))
	if err != nil {
		util.Fail(w, 404, "镜像仓库不存在")
		return
	}
	if auth.User(r).Role != "admin" {
		maskRegistry(reg)
	}
	util.OK(w, reg)
}

func (s *Server) saveRegistry(w http.ResponseWriter, r *http.Request) {
	var in model.Registry
	if err := util.Body(r, &in); err != nil {
		util.Fail(w, 400, "参数错误")
		return
	}
	if in.Name == "" || in.Address == "" {
		util.Fail(w, 400, "名称和仓库地址不能为空")
		return
	}
	// 更新时密码留空表示保留原密码
	if in.ID > 0 && in.Password == "" {
		if old, err := s.ST.GetRegistry(in.ID); err == nil {
			in.Password = old.Password
		}
	}
	id, err := s.ST.SaveRegistry(&in)
	if err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	reg, _ := s.ST.GetRegistry(id)
	if reg != nil {
		maskRegistry(reg)
	}
	util.OK(w, reg)
}

func (s *Server) deleteRegistry(w http.ResponseWriter, r *http.Request) {
	if err := s.ST.DeleteRegistry(util.Int64(r.PathValue("id"))); err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	util.OK(w, nil)
}

// testRegistry 用 docker login 测试仓库连通性与凭证。
func (s *Server) testRegistry(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID       int64  `json:"id"`
		Address  string `json:"address"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := util.Body(r, &in); err != nil {
		util.Fail(w, 400, "参数错误")
		return
	}
	if in.Address == "" {
		util.Fail(w, 400, "仓库地址不能为空")
		return
	}
	// 编辑已有仓库时密码框留空（"留空表示不修改"），此时用库中已保存的密码测试。
	if in.ID > 0 && in.Password == "" {
		if old, err := s.ST.GetRegistry(in.ID); err == nil {
			in.Password = old.Password
		}
	}
	out, err := s.Engine.Docker.RegistryLogin(context.Background(), in.Address, in.Username, in.Password)
	if err != nil {
		util.Fail(w, 400, "连接失败: "+err.Error()+"\n"+out)
		return
	}
	util.OK(w, map[string]any{"ok": true, "message": "连接成功", "output": out})
}

// ---------- ssh keys ----------

func maskKey(s string) string {
	if s == "" {
		return ""
	}
	if len(s) <= 16 {
		return "****"
	}
	return s[:8] + "..." + s[len(s)-8:]
}
func (s *Server) listKeys(w http.ResponseWriter, r *http.Request) {
	keys, err := s.ST.ListKeys()
	if err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	if auth.User(r).Role != "admin" {
		for i := range keys {
			keys[i].PrivateKey = ""
			keys[i].PublicKey = maskKey(keys[i].PublicKey)
		}
	}
	util.OK(w, keys)
}
func (s *Server) createKey(w http.ResponseWriter, r *http.Request) {
	var in model.SSHKey
	if err := util.Body(r, &in); err != nil {
		util.Fail(w, 400, "参数错误")
		return
	}
	if in.Name == "" || in.PrivateKey == "" {
		util.Fail(w, 400, "名称和私钥不能为空")
		return
	}
	id, err := s.ST.CreateKey(&in)
	if err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	k, _ := s.ST.GetKey(id)
	util.OK(w, k)
}
func (s *Server) generateKey(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name string }
	_ = util.Body(r, &in)
	if in.Name == "" {
		in.Name = "generated"
	}
	dir := s.Cfg.DataDir + "/keys"
	_ = util.EnsureDir(dir)
	base := dir + "/gen_" + util.ID()
	cmd := exec.Command("ssh-keygen", "-t", "ed25519", "-N", "", "-f", base, "-C", in.Name)
	if out, err := cmd.CombinedOutput(); err != nil {
		util.Fail(w, 500, "生成失败: "+string(out))
		return
	}
	priv, _ := os.ReadFile(base)
	pub, _ := os.ReadFile(base + ".pub")
	_ = os.Remove(base)
	_ = os.Remove(base + ".pub")
	// 生成后直接入库，避免用户忘记保存导致密钥丢失
	id, err := s.ST.CreateKey(&model.SSHKey{Name: in.Name, PrivateKey: string(priv), PublicKey: string(pub)})
	if err != nil {
		util.Fail(w, 500, "密钥生成成功但保存失败: "+err.Error())
		return
	}
	k, _ := s.ST.GetKey(id)
	util.OK(w, k)
}
func (s *Server) renameKey(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name string }
	if err := util.Body(r, &in); err != nil || strings.TrimSpace(in.Name) == "" {
		util.Fail(w, 400, "密钥名称不能为空")
		return
	}
	if _, err := s.ST.Exec(`UPDATE ssh_keys SET name=? WHERE id=?`, strings.TrimSpace(in.Name), util.Int64(r.PathValue("id"))); err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	k, err := s.ST.GetKey(util.Int64(r.PathValue("id")))
	if err != nil {
		util.Fail(w, 404, "密钥不存在")
		return
	}
	util.OK(w, k)
}
func (s *Server) deleteKey(w http.ResponseWriter, r *http.Request) {
	if err := s.ST.DeleteKey(util.Int64(r.PathValue("id"))); err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	util.OK(w, nil)
}

// ---------- projects ----------

func (s *Server) listProjects(w http.ResponseWriter, r *http.Request) {
	u := auth.User(r)
	list, err := s.ST.ListProjects(u.ID, u.Role == "admin")
	if err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	for i := range list {
		list[i].MyPermission = s.ST.Can(u.ID, u.Role, list[i].ID)
	}
	util.OK(w, list)
}
func (s *Server) getProject(w http.ResponseWriter, r *http.Request) {
	p, err := s.ST.GetProject(util.Int64(r.PathValue("id")))
	if err != nil {
		util.Fail(w, 404, "项目不存在")
		return
	}
	u := auth.User(r)
	p.MyPermission = s.ST.Can(u.ID, u.Role, p.ID)
	util.OK(w, p)
}
func (s *Server) saveProject(w http.ResponseWriter, r *http.Request) {
	var p model.Project
	if err := util.Body(r, &p); err != nil {
		util.Fail(w, 400, "参数错误")
		return
	}
	if p.Name == "" || p.GitURL == "" {
		util.Fail(w, 400, "项目名称和 Git 地址不能为空")
		return
	}
	if p.Dockerfile == "" {
		p.Dockerfile = "Dockerfile"
	}
	if p.Branch == "" {
		p.Branch = "main"
	}
	if p.ImageName == "" {
		p.ImageName = util.SafeName(p.Name)
	}
	if p.ID > 0 {
		// 更新时保留原有 Webhook Secret，避免已有 Webhook 因未传该字段而失效
		if old, err := s.ST.GetProject(p.ID); err == nil {
			if p.WebhookSecret == "" {
				p.WebhookSecret = old.WebhookSecret
			}
		}
		if p.WebhookSecret == "" {
			p.WebhookSecret = util.Token()
		}
		if err := s.ST.UpdateProject(&p); err != nil {
			util.Fail(w, 500, err.Error())
			return
		}
	} else {
		if p.WebhookSecret == "" {
			p.WebhookSecret = util.Token()
		}
		p.CreatedBy = auth.User(r).ID
		id, err := s.ST.CreateProject(&p)
		if err != nil {
			util.Fail(w, 500, err.Error())
			return
		}
		p.ID = id
		// 新项目默认带一条空流水线，用户无需手动创建即可配置步骤或触发构建
		_, _ = s.ST.SavePipeline(&model.Pipeline{ProjectID: id, Name: "默认流水线"})
	}
	got, _ := s.ST.GetProject(p.ID)
	util.OK(w, got)
}

// resetWebhookSecret 重新生成项目的 Webhook Secret。旧 Secret 立即失效，需同步更新 Git 平台的 Webhook 配置。
func (s *Server) resetWebhookSecret(w http.ResponseWriter, r *http.Request) {
	id := util.Int64(r.PathValue("id"))
	if _, err := s.ST.GetProject(id); err != nil {
		util.Fail(w, 404, "项目不存在")
		return
	}
	secret := util.Token()
	if err := s.ST.UpdateWebhookSecret(id, secret); err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	util.OK(w, map[string]any{"webhook_secret": secret})
}

// projectImages 列出本项目在本地构建机上残留的构建镜像（只读，项目成员可看）。
func (s *Server) projectImages(w http.ResponseWriter, r *http.Request) {
	p, err := s.ST.GetProject(util.Int64(r.PathValue("id")))
	if err != nil {
		util.Fail(w, 404, "项目不存在")
		return
	}
	util.OK(w, s.Engine.Docker.ProjectImages(r.Context(), p.ImageName))
}

// cleanProjectImages 清理本项目在本地构建机上的旧构建镜像，保留最近 keep 个（项目管理员）。
func (s *Server) cleanProjectImages(w http.ResponseWriter, r *http.Request) {
	p, err := s.ST.GetProject(util.Int64(r.PathValue("id")))
	if err != nil {
		util.Fail(w, 404, "项目不存在")
		return
	}
	var in struct {
		Keep *int `json:"keep"`
	}
	_ = util.Body(r, &in)
	keep := 7
	if in.Keep != nil {
		keep = *in.Keep
	}
	if keep < 0 || keep > 100 {
		util.Fail(w, 400, "保留数量需在 0 到 100 之间")
		return
	}
	util.OK(w, s.Engine.Docker.CleanProjectImages(r.Context(), p.ImageName, keep))
}

func (s *Server) deleteProject(w http.ResponseWriter, r *http.Request) {
	if err := s.ST.DeleteProject(util.Int64(r.PathValue("id"))); err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	util.OK(w, nil)
}

// ---------- members ----------

func (s *Server) listMembers(w http.ResponseWriter, r *http.Request) {
	m, err := s.ST.ListMembers(util.Int64(r.PathValue("projectID")))
	if err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	util.OK(w, m)
}
func (s *Server) setMember(w http.ResponseWriter, r *http.Request) {
	var in struct {
		UserID     int64  `json:"user_id"`
		Permission string `json:"permission"`
	}
	if err := util.Body(r, &in); err != nil {
		util.Fail(w, 400, "参数错误")
		return
	}
	if in.Permission != "view" && in.Permission != "build" && in.Permission != "manage" {
		util.Fail(w, 400, "无效权限")
		return
	}
	if err := s.ST.SetMember(util.Int64(r.PathValue("projectID")), in.UserID, in.Permission); err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	util.OK(w, nil)
}
func (s *Server) removeMember(w http.ResponseWriter, r *http.Request) {
	if err := s.ST.RemoveMember(util.Int64(r.PathValue("projectID")), util.Int64(r.PathValue("uid"))); err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	util.OK(w, nil)
}

// ---------- pipelines ----------

func (s *Server) listPipelines(w http.ResponseWriter, r *http.Request) {
	p, err := s.ST.ListPipelines(util.Int64(r.PathValue("projectID")))
	if err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	util.OK(w, p)
}
func (s *Server) savePipeline(w http.ResponseWriter, r *http.Request) {
	var p model.Pipeline
	if err := util.Body(r, &p); err != nil {
		util.Fail(w, 400, "参数错误")
		return
	}
	if p.Name == "" {
		p.Name = "默认流水线"
	}
	if p.ID > 0 {
		old, err := s.ST.GetPipeline(p.ID)
		if err != nil {
			util.Fail(w, 404, "流水线不存在")
			return
		}
		p.ProjectID = old.ProjectID
	} else if p.ProjectID == 0 {
		util.Fail(w, 400, "缺少项目 ID")
		return
	} else {
		// 每个项目只允许一条流水线：已存在则直接更新它
		if existing, err := s.ST.ListPipelines(p.ProjectID); err == nil && len(existing) > 0 {
			p.ID = existing[0].ID
		}
	}
	u := auth.User(r)
	if s.ST.Can(u.ID, u.Role, p.ProjectID) < 2 {
		util.Fail(w, 403, "需要项目管理员权限")
		return
	}
	pid, err := s.ST.SavePipeline(&p)
	if err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	got, _ := s.ST.GetPipeline(pid)
	util.OK(w, got)
}
func (s *Server) deletePipeline(w http.ResponseWriter, r *http.Request) {
	id := util.Int64(r.PathValue("id"))
	p, err := s.ST.GetPipeline(id)
	if err == nil {
		u := auth.User(r)
		if s.ST.Can(u.ID, u.Role, p.ProjectID) < 2 {
			util.Fail(w, 403, "需要项目管理员权限")
			return
		}
	}
	if err := s.ST.DeletePipeline(id); err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	util.OK(w, nil)
}

// ---------- builds ----------

func (s *Server) listBuilds(w http.ResponseWriter, r *http.Request) {
	b, err := s.ST.ListBuilds(util.Int64(r.PathValue("projectID")), 100)
	if err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	util.OK(w, b)
}
func (s *Server) triggerBuild(w http.ResponseWriter, r *http.Request) {
	pid := util.Int64(r.PathValue("projectID"))
	var in struct {
		PipelineID int64  `json:"pipeline_id"`
		Branch     string `json:"branch"`
	}
	_ = util.Body(r, &in)
	pipes, err := s.ST.ListPipelines(pid)
	if err != nil || len(pipes) == 0 {
		util.Fail(w, 400, "请先创建流水线")
		return
	}
	var pipe *model.Pipeline
	if in.PipelineID > 0 {
		for i := range pipes {
			if pipes[i].ID == in.PipelineID {
				pipe = &pipes[i]
			}
		}
	}
	if pipe == nil {
		pipe = &pipes[0]
	}
	p, _ := s.ST.GetProject(pid)
	branch := in.Branch
	if branch == "" {
		branch = p.Branch
	}
	u := auth.User(r)
	res, err := s.ST.Exec(`INSERT INTO builds(build_no,project_id,pipeline_id,pipeline_name,trigger,branch,
		status,created_by,operator,started_at)
		VALUES((SELECT COALESCE(MAX(build_no),0)+1 FROM builds WHERE project_id=?),?,?,?,'manual',?,'queued',?,?,?)`,
		pid, pid, pipe.ID, pipe.Name, branch, u.ID, u.Username, util.Now())
	if err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	id, _ := res.LastInsertId()
	s.Engine.Start(id)
	b, _ := s.ST.GetBuild(id)
	util.OK(w, b)
}
func (s *Server) getBuild(w http.ResponseWriter, r *http.Request) {
	id := util.Int64(r.PathValue("id"))
	b, err := s.ST.GetBuild(id)
	if err != nil {
		util.Fail(w, 404, "构建不存在")
		return
	}
	if u := auth.User(r); s.ST.Can(u.ID, u.Role, b.ProjectID) < 0 {
		util.Fail(w, 403, "无权查看")
		return
	}
	b.Steps, _ = s.ST.ListBuildSteps(id)
	// 历史记录兜底脱敏：写入时已处理，此处兼容升级前的明文数据
	if p, err := s.ST.GetProject(b.ProjectID); err == nil {
		for i := range b.Steps {
			b.Steps[i].Command = core.RedactBuildText(b.Steps[i].Command, p, s.ST)
			b.Steps[i].Output = core.RedactBuildText(b.Steps[i].Output, p, s.ST)
		}
	}
	util.OK(w, b)
}
func (s *Server) cancelBuild(w http.ResponseWriter, r *http.Request) {
	id := util.Int64(r.PathValue("id"))
	b, err := s.ST.GetBuild(id)
	if err != nil {
		util.Fail(w, 404, "构建不存在")
		return
	}
	u := auth.User(r)
	if s.ST.Can(u.ID, u.Role, b.ProjectID) < 1 {
		util.Fail(w, 403, "无权操作")
		return
	}
	if err := s.Engine.Cancel(id); err != nil {
		util.Fail(w, 400, err.Error())
		return
	}
	util.OK(w, nil)
}

// ---------- servers ----------

func (s *Server) listServers(w http.ResponseWriter, r *http.Request) {
	v, err := s.ST.ListServers(util.Int64(r.PathValue("projectID")))
	if err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	for i := range v {
		v[i].Password = ""
	}
	util.OK(w, v)
}
func (s *Server) listAllServers(w http.ResponseWriter, r *http.Request) {
	u := auth.User(r)
	all, err := s.ST.ListAllServers()
	if err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	out := []model.DeployServer{}
	for _, v := range all {
		visible := u.Role == "admin"
		for _, pid := range v.ProjectIDs {
			if s.ST.Can(u.ID, u.Role, pid) >= 0 {
				visible = true
				break
			}
		}
		if visible {
			v.Password = "" // 密码不回传前端
			out = append(out, v)
		}
	}
	util.OK(w, out)
}
func (s *Server) saveServer(w http.ResponseWriter, r *http.Request) {
	var v model.DeployServer
	if err := util.Body(r, &v); err != nil {
		util.Fail(w, 400, "参数错误")
		return
	}
	if v.ID > 0 {
		old, err := s.ST.GetServer(v.ID)
		if err != nil {
			util.Fail(w, 404, "服务器不存在")
			return
		}
		// 编辑时密码留空表示沿用原密码
		if v.Password == "" {
			v.Password = old.Password
		}
	}
	ids := v.ProjectIDs
	if len(ids) == 0 {
		ids = []int64{v.ProjectID}
	}
	uniq := []int64{}
	seen := map[int64]bool{}
	for _, id := range ids {
		if id > 0 && !seen[id] {
			seen[id] = true
			uniq = append(uniq, id)
		}
	}
	if len(uniq) == 0 || v.Host == "" {
		util.Fail(w, 400, "项目和主机地址不能为空")
		return
	}
	v.ProjectIDs = uniq
	u := auth.User(r)
	for _, pid := range uniq {
		if s.ST.Can(u.ID, u.Role, pid) < 2 {
			util.Fail(w, 403, "需要对所有关联项目拥有管理权限")
			return
		}
	}
	newID, err := s.ST.SaveServer(&v)
	if err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	if v.ID == 0 {
		v.ID = newID
	}
	got, _ := s.ST.GetServer(v.ID)
	if got != nil {
		got.Password = ""
	}
	util.OK(w, got)
}
func (s *Server) deleteServer(w http.ResponseWriter, r *http.Request) {
	v, err := s.ST.GetServer(util.Int64(r.PathValue("id")))
	if err != nil {
		util.Fail(w, 404, "服务器不存在")
		return
	}
	u := auth.User(r)
	allowed := false
	for _, pid := range v.ProjectIDs {
		if s.ST.Can(u.ID, u.Role, pid) >= 2 {
			allowed = true
			break
		}
	}
	if !allowed {
		util.Fail(w, 403, "需要项目管理员权限")
		return
	}
	if err := s.ST.DeleteServer(v.ID); err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	util.OK(w, nil)
}

// ---------- records / rollback ----------

func (s *Server) listRecords(w http.ResponseWriter, r *http.Request) {
	pid := util.Int64(r.PathValue("projectID"))
	v, err := s.ST.ListRecords(pid, 0, 100)
	if err != nil {
		util.Fail(w, 500, err.Error())
		return
	}
	if p, err := s.ST.GetProject(pid); err == nil {
		for i := range v {
			v[i].Output = core.RedactBuildText(v[i].Output, p, s.ST)
		}
	}
	util.OK(w, v)
}
func (s *Server) rollback(w http.ResponseWriter, r *http.Request) {
	rec, err := s.ST.GetRecord(util.Int64(r.PathValue("id")))
	if err != nil {
		util.Fail(w, 404, "记录不存在")
		return
	}
	u := auth.User(r)
	if s.ST.Can(u.ID, u.Role, rec.ProjectID) < 2 {
		util.Fail(w, 403, "需要项目管理员权限才能回滚")
		return
	}
	out, err := s.Engine.Deploy.Rollback(rec, u.Username, func(string) {})
	if err != nil {
		util.Fail(w, 500, "回滚失败: "+err.Error()+"\n"+out)
		return
	}
	if p, e := s.ST.GetProject(rec.ProjectID); e == nil {
		out = core.RedactBuildText(out, p, s.ST)
	}
	util.OK(w, map[string]any{"message": "回滚完成", "output": out})
}

// ---------- workspace 清理 ----------

func (s *Server) workspaceStats(w http.ResponseWriter, r *http.Request) {
	util.OK(w, s.Engine.WorkspaceStats())
}
func (s *Server) dockerStats(w http.ResponseWriter, r *http.Request) {
	util.OK(w, s.Engine.Docker.DockerDiskUsage(r.Context()))
}
func (s *Server) cleanupWorkspaces(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Keep *int `json:"keep"`
	}
	_ = util.Body(r, &in)
	keep := 5
	if in.Keep != nil {
		keep = *in.Keep
	}
	removed, freed, details := s.Engine.CleanupWorkspaces(keep)
	util.OK(w, map[string]any{"removed": removed, "freed_bytes": freed, "freed": fmtHuman(freed), "details": details})
}
func (s *Server) clearWorkspaces(w http.ResponseWriter, r *http.Request) {
	removed, freed, details := s.Engine.ClearAllWorkspaces()
	util.OK(w, map[string]any{"removed": removed, "freed_bytes": freed, "freed": fmtHuman(freed), "details": details})
}

func fmtHuman(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}

// ---------- webhook ----------

func (s *Server) webhook(w http.ResponseWriter, r *http.Request) {
	s.Hook.Handle(w, r, util.Int64(r.PathValue("id")))
}

// ---------- SPA ----------

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	util.OK(w, map[string]any{
		"max_concurrent_builds": s.Engine.MaxConcurrentBuilds(),
		"keep_versions":         s.Engine.Deploy.KeepVersions(),
	})
}
func (s *Server) updateSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		MaxConcurrentBuilds *int `json:"max_concurrent_builds"`
		KeepVersions        *int `json:"keep_versions"`
	}
	if err := util.Body(r, &in); err != nil {
		util.Fail(w, 400, "参数错误")
		return
	}
	if in.MaxConcurrentBuilds != nil {
		if err := s.Engine.SetMaxConcurrentBuilds(*in.MaxConcurrentBuilds); err != nil {
			util.Fail(w, 400, err.Error())
			return
		}
	}
	if in.KeepVersions != nil {
		if err := s.Engine.Deploy.SetKeepVersions(*in.KeepVersions); err != nil {
			util.Fail(w, 400, err.Error())
			return
		}
	}
	util.OK(w, map[string]any{
		"max_concurrent_builds": s.Engine.MaxConcurrentBuilds(),
		"keep_versions":         s.Engine.Deploy.KeepVersions(),
	})
}

func (s *Server) spa() http.HandlerFunc {
	dist, err := fs.Sub(web.FS(), "dist")
	indexData, indexErr := fs.ReadFile(dist, "index.html")
	indexInfo, _ := fs.Stat(dist, "index.html")
	fileServer := http.FileServer(http.FS(dist))

	serveIndex := func(w http.ResponseWriter, r *http.Request) {
		if indexErr != nil || err != nil {
			util.Fail(w, 500, "内嵌前端页面不存在")
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		modTime := time.Time{}
		if indexInfo != nil {
			modTime = indexInfo.ModTime()
		}
		http.ServeContent(w, r, "index.html", modTime, bytes.NewReader(indexData))
	}

	return func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			util.Fail(w, 404, "接口不存在")
			return
		}
		rel := strings.TrimPrefix(r.URL.Path, "/")
		if rel == "" || rel == "index.html" {
			serveIndex(w, r)
			return
		}
		if fs.ValidPath(rel) {
			if st, e := fs.Stat(dist, rel); e == nil && !st.IsDir() {
				fileServer.ServeHTTP(w, r)
				return
			}
		}
		serveIndex(w, r)
	}
}
