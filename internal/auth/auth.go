package auth

import (
	"context"
	"net/http"
	"strings"

	"cicd/internal/model"
	"cicd/internal/store"
	"cicd/internal/util"

	"golang.org/x/crypto/bcrypt"
)

type ctxKey struct{}

func HashPassword(p string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(p), bcrypt.DefaultCost)
	return string(b), err
}
func CheckPassword(hash, p string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(p)) == nil
}

// Middleware 解析 JWT 并把用户放进 context
func Middleware(st *store.Store, secret string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := r.Header.Get("Authorization")
		if !strings.HasPrefix(h, "Bearer ") {
			util.Fail(w, 401, "未登录或令牌缺失")
			return
		}
		c, err := util.ParseToken(strings.TrimSpace(strings.TrimPrefix(h, "Bearer ")), secret)
		if err != nil || c.Pending2FA {
			util.Fail(w, 401, "登录已失效，请重新登录")
			return
		}
		u, err := st.GetUserByID(c.UserID)
		if err != nil {
			util.Fail(w, 401, "用户不存在")
			return
		}
		ctx := context.WithValue(r.Context(), ctxKey{}, u)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func User(r *http.Request) *model.User {
	u, _ := r.Context().Value(ctxKey{}).(*model.User)
	return u
}

// RequireRole 要求特定系统角色（admin）
func RequireRole(role string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := User(r)
		if u == nil || u.Role != role {
			util.Fail(w, 403, "需要管理员权限")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireProject 要求对项目有至少 level 的权限
// level: 0=view 1=build 2=manage；管理员始终通过
func RequireProject(st *store.Store, level int, projectIDFn func(*http.Request) int64, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := User(r)
		if u == nil {
			util.Fail(w, 401, "未登录")
			return
		}
		if st.Can(u.ID, u.Role, projectIDFn(r)) < level {
			util.Fail(w, 403, "没有该项目的操作权限")
			return
		}
		next.ServeHTTP(w, r)
	})
}
