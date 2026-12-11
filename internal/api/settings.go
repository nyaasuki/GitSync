package api

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/nyaasuki/GitSync/internal/gitlab"
	"github.com/nyaasuki/GitSync/internal/schedule"
	"github.com/nyaasuki/GitSync/internal/store"
)

// tokenView：令牌只写不读，返回给前端的只有「是否已配置」和末尾 4 位
type tokenView struct {
	Set  bool   `json:"set"`
	Hint string `json:"hint"`
}

type settingsView struct {
	store.Settings
	GitlabToken tokenView `json:"gitlabToken"`
	GithubToken tokenView `json:"githubToken"`
}

func hint(tok string) tokenView {
	if tok == "" {
		return tokenView{}
	}
	tail := tok
	if len(tail) > 4 {
		tail = tail[len(tail)-4:]
	}
	return tokenView{Set: true, Hint: "…" + tail}
}

func (s *Server) settingsView(ctx context.Context) (*settingsView, error) {
	st, err := s.Store.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	gl, err := s.Store.GetToken(ctx, "gitlab_token")
	if err != nil {
		return nil, err
	}
	gh, err := s.Store.GetToken(ctx, "github_token")
	if err != nil {
		return nil, err
	}
	return &settingsView{Settings: st, GitlabToken: hint(gl), GithubToken: hint(gh)}, nil
}

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	v, err := s.settingsView(r.Context())
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		store.Settings
		// nil = 不修改；"" = 清除；其他 = 替换
		GitlabToken *string `json:"gitlabToken"`
		GithubToken *string `json:"githubToken"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	st := body.Settings
	st.GitlabURL = strings.TrimRight(strings.TrimSpace(st.GitlabURL), "/")
	st.DefaultGroup = strings.Trim(strings.TrimSpace(st.DefaultGroup), "/")
	if st.GitlabURL != "" {
		if u, err := url.Parse(st.GitlabURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			writeErr(w, http.StatusBadRequest, "GitLab 地址应以 http:// 或 https:// 开头")
			return
		}
	}
	if st.Concurrency < 1 || st.Concurrency > 10 {
		writeErr(w, http.StatusBadRequest, "最大并发应在 1 到 10 之间")
		return
	}
	if schedule.Validate(st.DefaultSchedule) != nil {
		writeErr(w, http.StatusBadRequest, "无效的默认同步频率")
		return
	}
	if st.DefaultGroup == "" {
		writeErr(w, http.StatusBadRequest, "默认分组不能为空")
		return
	}
	ctx := r.Context()
	if err := s.Store.SaveSettings(ctx, st); err != nil {
		s.internal(w, err)
		return
	}
	for key, tok := range map[string]*string{"gitlab_token": body.GitlabToken, "github_token": body.GithubToken} {
		if tok != nil {
			if err := s.Store.SetToken(ctx, key, strings.TrimSpace(*tok)); err != nil {
				s.internal(w, err)
				return
			}
		}
	}
	v, err := s.settingsView(ctx)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

// testGitlab 用表单里尚未保存的地址/令牌测试连接；未提供令牌时用已保存的
func (s *Server) testGitlab(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL   string  `json:"url"`
		Token *string `json:"token"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	tok := ""
	if body.Token != nil && *body.Token != "" {
		tok = *body.Token
	} else {
		tok, _ = s.Store.GetToken(r.Context(), "gitlab_token")
	}
	u, err := url.Parse(strings.TrimSpace(body.URL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "地址格式不正确"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	version, err := gitlab.New(u.String(), tok).Version(ctx)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": version})
}
