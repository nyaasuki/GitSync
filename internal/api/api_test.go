package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nyaasuki/GitSync/internal/auth"
	"github.com/nyaasuki/GitSync/internal/db"
	"github.com/nyaasuki/GitSync/internal/engine"
	"github.com/nyaasuki/GitSync/internal/events"
	"github.com/nyaasuki/GitSync/internal/secret"
	"github.com/nyaasuki/GitSync/internal/store"
)

func TestMain(m *testing.M) {
	// 隔离开发机的全局 git 配置
	dir, _ := os.MkdirTemp("", "gitsync-api-test")
	cfg := filepath.Join(dir, "gitconfig")
	os.WriteFile(cfg, nil, 0o644)
	os.Setenv("GIT_CONFIG_GLOBAL", cfg)
	os.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type env struct {
	t      *testing.T
	srv    *httptest.Server
	client *http.Client
	store  *store.Store
	hub    *events.Hub
	github string // 充当 GitHub 的本地目录
	gitlab string // 充当 GitLab 的本地目录
}

func newEnv(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	d, err := db.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	box, _ := secret.LoadOrCreate(filepath.Join(dir, "secret.key"))
	st := store.New(d, box)
	hash, _ := auth.HashPassword("correct-horse")
	st.CreateUser(context.Background(), "admin", "管理员", hash)

	e := &env{t: t, store: st, github: filepath.Join(dir, "github"), gitlab: filepath.Join(dir, "gitlab")}
	os.MkdirAll(e.github, 0o755)
	os.MkdirAll(e.gitlab, 0o755)

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	e.hub = events.NewHub()
	mgr := engine.New(engine.Config{DataDir: dir, GitHubURL: filepath.ToSlash(e.github), SchedulerTick: time.Hour}, st, e.hub, log)
	s := &Server{Store: st, Engine: mgr, Hub: e.hub, Log: log, Version: "test"}
	e.srv = httptest.NewServer(s.Handler())
	ctx, cancel := context.WithCancel(context.Background())
	go mgr.Run(ctx)
	t.Cleanup(func() { cancel(); e.srv.Close(); d.Close() })

	jar, _ := cookiejar.New(nil)
	e.client = &http.Client{Jar: jar}
	return e
}

func (e *env) do(method, path string, body any, header bool) (int, map[string]any) {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, rd)
	req.Header.Set("Content-Type", "application/json")
	if header {
		req.Header.Set("X-GitSync", "1")
	}
	resp, err := e.client.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	raw, _ := io.ReadAll(resp.Body)
	json.Unmarshal(raw, &out)
	if out == nil && len(raw) > 0 && raw[0] == '[' {
		var arr []any
		json.Unmarshal(raw, &arr)
		out = map[string]any{"items": arr}
	}
	return resp.StatusCode, out
}

func (e *env) login() {
	if code, body := e.do("POST", "/api/auth/login", map[string]any{"username": "admin", "password": "correct-horse"}, true); code != 200 {
		e.t.Fatalf("login = %d %v", code, body)
	}
}

func TestAuthFlow(t *testing.T) {
	e := newEnv(t)

	if code, _ := e.do("GET", "/api/mirrors", nil, true); code != 401 {
		t.Errorf("unauthenticated list = %d, want 401", code)
	}
	if code, _ := e.do("POST", "/api/auth/login", map[string]any{"username": "admin", "password": "correct-horse"}, false); code != 403 {
		t.Errorf("login without X-GitSync = %d, want 403 (CSRF guard)", code)
	}
	code, body := e.do("POST", "/api/auth/login", map[string]any{"username": "admin", "password": "nope"}, true)
	if code != 401 || body["remaining"] != float64(4) {
		t.Errorf("wrong password = %d %v", code, body)
	}
	e.login()
	if code, body := e.do("GET", "/api/auth/me", nil, false); code != 200 || body["user"].(map[string]any)["username"] != "admin" {
		t.Errorf("me = %d %v", code, body)
	}
	if code, _ := e.do("POST", "/api/auth/logout", nil, true); code != 204 {
		t.Errorf("logout = %d", code)
	}
	if code, _ := e.do("GET", "/api/auth/me", nil, false); code != 401 {
		t.Errorf("me after logout = %d, want 401", code)
	}
}

func TestLoginLockout(t *testing.T) {
	e := newEnv(t)
	for i := 0; i < 4; i++ {
		e.do("POST", "/api/auth/login", map[string]any{"username": "admin", "password": "x"}, true)
	}
	code, body := e.do("POST", "/api/auth/login", map[string]any{"username": "admin", "password": "x"}, true)
	if code != 429 || body["retryAfter"] != float64(30) {
		t.Fatalf("5th failure = %d %v, want 429", code, body)
	}
	// 锁定期间即使密码正确也拒绝
	if code, _ := e.do("POST", "/api/auth/login", map[string]any{"username": "admin", "password": "correct-horse"}, true); code != 429 {
		t.Errorf("correct password during lockout = %d, want 429", code)
	}
}

func TestSettingsTokensAreWriteOnly(t *testing.T) {
	e := newEnv(t)
	e.login()
	code, body := e.do("PUT", "/api/settings", map[string]any{
		"gitlabUrl": "https://gitlab.example.com/", "defaultGroup": "mirrors", "concurrency": 2,
		"defaultSchedule": "6h", "gitlabToken": "glpat-1234567890abcd",
	}, true)
	if code != 200 {
		t.Fatalf("put settings = %d %v", code, body)
	}
	raw, _ := json.Marshal(body)
	if strings.Contains(string(raw), "glpat-1234567890") {
		t.Errorf("token leaked in response: %s", raw)
	}
	if body["gitlabUrl"] != "https://gitlab.example.com" {
		t.Errorf("trailing slash not trimmed: %v", body["gitlabUrl"])
	}
	tok := body["gitlabToken"].(map[string]any)
	if tok["set"] != true || tok["hint"] != "…abcd" {
		t.Errorf("token view = %v", tok)
	}
	// 不传 gitlabToken = 保持不变
	e.do("PUT", "/api/settings", map[string]any{"gitlabUrl": "https://gitlab.example.com", "defaultGroup": "mirrors", "concurrency": 3, "defaultSchedule": "1h"}, true)
	if got, _ := e.store.GetToken(context.Background(), "gitlab_token"); got != "glpat-1234567890abcd" {
		t.Errorf("token changed although omitted: %q", got)
	}
	if code, _ := e.do("PUT", "/api/settings", map[string]any{"gitlabUrl": "ftp://x", "defaultGroup": "m", "concurrency": 1, "defaultSchedule": "1h"}, true); code != 400 {
		t.Errorf("bad url = %d, want 400", code)
	}
}

func gitCmd(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// 端到端：通过 API 新建镜像 → 引擎自动同步 → 运行记录与 SSE 事件 → 目标仓库内容正确
func TestCreateMirrorSyncsEndToEnd(t *testing.T) {
	e := newEnv(t)
	e.login()

	// 「GitHub」上的 octo/demo
	work := t.TempDir()
	gitCmd(t, work, "init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(work, "README.md"), []byte("hi"), 0o644)
	gitCmd(t, work, "add", ".")
	gitCmd(t, work, "commit", "-qm", "init")
	src := filepath.Join(e.github, "octo", "demo.git")
	os.MkdirAll(filepath.Dir(src), 0o755)
	gitCmd(t, e.github, "init", "-q", "--bare", src)
	gitCmd(t, work, "push", "-q", src, "main")
	// 「GitLab」上的空项目
	dst := filepath.Join(e.gitlab, "mirrors", "demo.git")
	os.MkdirAll(filepath.Dir(dst), 0o755)
	gitCmd(t, e.gitlab, "init", "-q", "--bare", dst)

	// 测试里 GitLab 是本地目录，绕过地址校验直接写配置，并关掉自动建项目
	st := store.DefaultSettings
	st.GitlabURL = filepath.ToSlash(e.gitlab)
	st.AutoCreateProject = false
	e.store.SaveSettings(context.Background(), st)

	sub, cancel := e.hub.Subscribe()
	defer cancel()

	code, body := e.do("POST", "/api/mirrors", map[string]any{"source": "octo/demo", "schedule": "6h"}, true)
	if code != 201 {
		t.Fatalf("create = %d %v", code, body)
	}
	if body["target"] != "mirrors/demo" || body["status"] != "queued" {
		t.Errorf("create response = %v", body)
	}
	if code, _ := e.do("POST", "/api/mirrors", map[string]any{"source": "octo/demo"}, true); code != 409 {
		t.Errorf("duplicate = %d, want 409", code)
	}
	if code, _ := e.do("POST", "/api/mirrors", map[string]any{"source": "not a repo"}, true); code != 400 {
		t.Errorf("invalid source = %d, want 400", code)
	}

	var run map[string]any
	timeout := time.After(60 * time.Second)
	for run == nil {
		select {
		case ev := <-sub:
			if ev.Type == "run" {
				b, _ := json.Marshal(ev.Data)
				json.Unmarshal(b, &run)
			}
		case <-timeout:
			t.Fatal("timed out waiting for run event")
		}
	}
	if run["result"] != "success" {
		t.Fatalf("run = %v", run)
	}

	_, list := e.do("GET", "/api/mirrors", nil, false)
	m := list["items"].([]any)[0].(map[string]any)
	if m["status"] != "success" || m["branches"] != float64(1) || m["nextRunAt"] == nil {
		t.Errorf("mirror after sync = %v", m)
	}
	_, runs := e.do("GET", "/api/runs", nil, false)
	if n := len(runs["items"].([]any)); n != 1 {
		t.Errorf("runs = %d, want 1", n)
	}
	_, stats := e.do("GET", "/api/stats/hourly", nil, false)
	if last := stats["items"].([]any)[23].(map[string]any); last["success"] != float64(1) {
		t.Errorf("hourly last bucket = %v", last)
	}

	// 暂停后显示为 paused，且不能手动同步
	id := m["id"].(string)
	if code, body := e.do("PATCH", "/api/mirrors/"+id, map[string]any{"enabled": false}, true); code != 200 || body["status"] != "paused" || body["nextRunAt"] != nil {
		t.Errorf("pause = %d %v", code, body)
	}
	if code, _ := e.do("POST", "/api/mirrors/"+id+"/sync", nil, true); code != 409 {
		t.Errorf("sync paused = %d, want 409", code)
	}
	if code, _ := e.do("DELETE", "/api/mirrors/"+id, nil, true); code != 204 {
		t.Errorf("delete = %d", code)
	}
}

func TestReleasesRequireTags(t *testing.T) {
	e := newEnv(t)
	e.login()
	code, body := e.do("POST", "/api/mirrors", map[string]any{"source": "o/r", "syncTags": false, "syncReleases": true}, true)
	if code != 400 || !strings.Contains(body["error"].(string), "Tags") {
		t.Errorf("releases without tags = %d %v", code, body)
	}
}
