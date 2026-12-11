// Package api 实现前端 src/lib/api.ts 所对应的 HTTP 接口。
package api

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/nyaasuki/GitSync/internal/auth"
	"github.com/nyaasuki/GitSync/internal/engine"
	"github.com/nyaasuki/GitSync/internal/events"
	"github.com/nyaasuki/GitSync/internal/store"
)

const cookieName = "gitsync_session"

type Server struct {
	Store   *store.Store
	Engine  *engine.Manager
	Hub     *events.Hub
	Log     *slog.Logger
	Version string
	// Web 为前端静态文件；为 nil 时只提供 API（开发时由 Vite 代理）
	Web fs.FS
	// TrustProxy 为 true 时信任 X-Forwarded-For / X-Forwarded-Proto（部署在反向代理后面时开启）
	TrustProxy bool

	limiter *auth.Limiter
}

type ctxKey struct{}

func (s *Server) Handler() http.Handler {
	s.limiter = auth.NewLimiter(5, 30*time.Second)
	s.Engine.OnMirrorChange = s.publishMirror

	mux := http.NewServeMux()
	// 公开接口
	mux.HandleFunc("GET /api/instance", s.instance)
	mux.HandleFunc("POST /api/auth/login", s.login)
	mux.HandleFunc("POST /api/auth/logout", s.logout)
	mux.HandleFunc("GET /api/auth/me", s.me)

	// 需要登录
	authed := func(pattern string, h http.HandlerFunc) { mux.Handle(pattern, s.requireAuth(h)) }
	authed("GET /api/mirrors", s.listMirrors)
	authed("POST /api/mirrors", s.createMirror)
	authed("POST /api/mirrors/sync-all", s.syncAll)
	authed("PATCH /api/mirrors/{id}", s.updateMirror)
	authed("DELETE /api/mirrors/{id}", s.deleteMirror)
	authed("POST /api/mirrors/{id}/sync", s.syncMirror)
	authed("GET /api/runs", s.listRuns)
	authed("GET /api/stats/hourly", s.hourlyStats)
	authed("GET /api/settings", s.getSettings)
	authed("PUT /api/settings", s.putSettings)
	authed("POST /api/settings/test-gitlab", s.testGitlab)
	authed("GET /api/events", s.events)

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, http.StatusNotFound, "接口不存在")
	})
	if s.Web != nil {
		mux.Handle("/", spaHandler(s.Web))
	} else {
		mux.HandleFunc("/", noWebPage)
	}
	return s.recoverer(s.csrf(mux))
}

// csrf：改写类请求必须带自定义头。跨站表单和简单请求无法设置自定义头，
// 配合 SameSite=Lax 的会话 Cookie，足以挡住 CSRF。
func (s *Server) csrf(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && strings.HasPrefix(r.URL.Path, "/api/") {
			if r.Header.Get("X-GitSync") != "1" {
				writeErr(w, http.StatusForbidden, "缺少 X-GitSync 请求头")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				s.Log.Error("panic", "path", r.URL.Path, "err", v)
				writeErr(w, http.StatusInternalServerError, "服务器内部错误")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, _, ok := s.currentUser(r)
		if !ok {
			writeErr(w, http.StatusUnauthorized, "请先登录")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, u)))
	})
}

func (s *Server) currentUser(r *http.Request) (*store.User, int64, bool) {
	c, err := r.Cookie(cookieName)
	if err != nil || c.Value == "" {
		return nil, 0, false
	}
	u, exp, err := s.Store.SessionUser(r.Context(), auth.HashToken(c.Value))
	if err != nil {
		return nil, 0, false
	}
	return u, exp, true
}

func (s *Server) clientIP(r *http.Request) string {
	if s.TrustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			return strings.TrimSpace(strings.Split(xff, ",")[0])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) isHTTPS(r *http.Request) bool {
	return r.TLS != nil || (s.TrustProxy && r.Header.Get("X-Forwarded-Proto") == "https")
}

// ---------- 工具函数 ----------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return false
	}
	return true
}

func (s *Server) internal(w http.ResponseWriter, err error) {
	s.Log.Error("request failed", "err", err)
	writeErr(w, http.StatusInternalServerError, "服务器内部错误")
}

func statusFor(err error) int {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, store.ErrConflict):
		return http.StatusConflict
	}
	return http.StatusInternalServerError
}
