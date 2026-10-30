package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestListReleasesPaginates(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := 100
		if r.URL.Query().Get("page") == "2" {
			n = 3
		}
		out := make([]Release, n)
		for i := range out {
			out[i].TagName = fmt.Sprintf("p%s-%d", r.URL.Query().Get("page"), i)
		}
		json.NewEncoder(w).Encode(out)
	}))
	defer srv.Close()
	rels, err := ListReleases(context.Background(), srv.URL, "", "o/r", 10)
	if err != nil || len(rels) != 103 {
		t.Fatalf("got %d, %v", len(rels), err)
	}
}

func TestRateLimitMessage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.WriteHeader(403)
	}))
	defer srv.Close()
	_, err := ListReleases(context.Background(), srv.URL, "", "o/r", 1)
	if err == nil || !strings.Contains(err.Error(), "60 次") {
		t.Errorf("err = %v", err)
	}
}
