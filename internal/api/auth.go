package api

import (
	"errors"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/nyaasuki/GitSync/internal/auth"
	"github.com/nyaasuki/GitSync/internal/store"
)

const day = 24 * time.Hour

func (s *Server) instance(w http.ResponseWriter, r *http.Request) {
	st, err := s.Store.GetSettings(r.Context())
	if err != nil {
		s.internal(w, err)
		return
	}
	host := ""
	if u, err := url.Parse(st.GitlabURL); err == nil {
		host = u.Host
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": "GitSync", "gitlabHost": host, "version": s.Version})
}

type sessionView struct {
	User      *store.User `json:"user"`
	ExpiresAt int64       `json:"expiresAt"`
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Remember bool   `json:"remember"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	username := strings.TrimSpace(body.Username)
	key := s.clientIP(r) + "|" + strings.ToLower(username)

	if ok, wait := s.limiter.Check(key); !ok {
		secs := int(math.Ceil(wait.Seconds()))
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "尝试次数过多，请稍后再试", "retryAfter": secs})
		return
	}

	u, err := s.Store.UserByUsername(r.Context(), username)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.internal(w, err)
		return
	}
	hash := ""
	if u != nil {
		hash = u.PasswordHash
	}
	if !auth.CheckPasswordTimingSafe(hash, u != nil, body.Password) {
		left := s.limiter.Fail(key)
		if left == 0 {
			w.Header().Set("Retry-After", "30")
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "尝试次数过多，请稍后再试", "retryAfter": 30})
			return
		}
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "用户名或密码不正确", "remaining": left})
		return
	}
	s.limiter.Success(key)

	ttl := day
	if body.Remember {
		ttl = 30 * day
	}
	token, tokenHash := auth.NewToken()
	expires := time.Now().Add(ttl)
	if err := s.Store.CreateSession(r.Context(), tokenHash, u.ID, expires.UnixMilli()); err != nil {
		s.internal(w, err)
		return
	}
	cookie := &http.Cookie{
		Name: cookieName, Value: token, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: s.isHTTPS(r),
	}
	// 不勾选「保持登录」时发会话 Cookie，关闭浏览器即失效；服务端仍按 24 小时过期
	if body.Remember {
		cookie.Expires = expires
	}
	http.SetCookie(w, cookie)
	s.Store.PurgeExpiredSessions(r.Context())
	writeJSON(w, http.StatusOK, sessionView{User: u, ExpiresAt: expires.UnixMilli()})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		s.Store.DeleteSession(r.Context(), auth.HashToken(c.Value))
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	u, exp, ok := s.currentUser(r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "未登录")
		return
	}
	writeJSON(w, http.StatusOK, sessionView{User: u, ExpiresAt: exp})
}
