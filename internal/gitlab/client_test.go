package gitlab

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEnsureProjectCreatesUnderExistingGroup(t *testing.T) {
	var created map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("PRIVATE-TOKEN") != "tok" {
			w.WriteHeader(401)
			return
		}
		switch {
		case r.Method == "GET" && strings.HasPrefix(r.URL.EscapedPath(), "/api/v4/projects/"):
			w.WriteHeader(404)
			w.Write([]byte(`{"message":"404 Project Not Found"}`))
		case r.Method == "GET" && r.URL.EscapedPath() == "/api/v4/namespaces/mirrors%2Ffrontend":
			w.Write([]byte(`{"id":42}`))
		case r.Method == "POST" && r.URL.Path == "/api/v4/projects":
			json.NewDecoder(r.Body).Decode(&created)
			w.WriteHeader(201)
			w.Write([]byte(`{}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.EscapedPath())
			w.WriteHeader(500)
		}
	}))
	defer srv.Close()

	ok, err := New(srv.URL, "tok").EnsureProject(context.Background(), "mirrors/frontend/react")
	if err != nil || !ok {
		t.Fatalf("EnsureProject = %v, %v", ok, err)
	}
	if created["namespace_id"] != float64(42) || created["path"] != "react" || created["visibility"] != "private" {
		t.Errorf("create payload = %v", created)
	}
}

func TestEnsureProjectMissingGroup(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(404)
	}))
	defer srv.Close()
	_, err := New(srv.URL, "tok").EnsureProject(context.Background(), "nope/repo")
	if err == nil || !strings.Contains(err.Error(), "分组") {
		t.Errorf("err = %v", err)
	}
}

func TestFriendlyNetworkErrors(t *testing.T) {
	_, err := New("http://127.0.0.1:1", "").Version(context.Background())
	if err == nil || !strings.Contains(err.Error(), "拒绝连接") {
		t.Errorf("refused: %v", err)
	}
	_, err = New("https://gitsync-test.invalid", "").Version(context.Background())
	if err == nil || !strings.Contains(err.Error(), "找不到主机") {
		t.Errorf("dns: %v", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(401) }))
	defer srv.Close()
	if _, err := New(srv.URL, "bad").Version(context.Background()); err == nil || !strings.Contains(err.Error(), "令牌无效") {
		t.Errorf("401: %v", err)
	}
}

func TestReleaseCalls(t *testing.T) {
	var got map[string]any
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.EscapedPath())
		switch r.Method {
		case "POST":
			json.NewDecoder(r.Body).Decode(&got)
			w.WriteHeader(201)
			w.Write([]byte(`{}`))
		case "DELETE":
			w.WriteHeader(404) // 已不存在视为成功
		}
	}))
	defer srv.Close()
	c := New(srv.URL, "tok")
	in := ReleaseInput{TagName: "v1/beta", Name: "n", Description: "d", ReleasedAt: "2026-01-01T00:00:00Z"}
	in.Assets.Links = []ReleaseLink{{Name: "a.zip", URL: "https://github.com/x/a.zip", LinkType: "package"}}
	if err := c.CreateRelease(context.Background(), "mirrors/r", in); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteRelease(context.Background(), "mirrors/r", "v1/beta"); err != nil {
		t.Errorf("delete of missing release should succeed: %v", err)
	}
	if paths[0] != "POST /api/v4/projects/mirrors%2Fr/releases" || paths[1] != "DELETE /api/v4/projects/mirrors%2Fr/releases/v1%2Fbeta" {
		t.Errorf("paths = %v", paths)
	}
	links := got["assets"].(map[string]any)["links"].([]any)
	if got["tag_name"] != "v1/beta" || got["released_at"] == nil || len(links) != 1 {
		t.Errorf("payload = %v", got)
	}
	if _, hasRef := got["ref"]; hasRef {
		t.Error("must not send ref: GitLab would create a tag instead of failing")
	}
}
