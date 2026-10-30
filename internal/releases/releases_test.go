package releases

import (
	"context"

	"strings"
	"testing"
	"time"

	"gitsync/internal/github"
	"gitsync/internal/gitlab"
)

type fakeSource struct{ rels []github.Release }

func (f *fakeSource) ListReleases(context.Context, string) ([]github.Release, error) {
	return f.rels, nil
}

// fakeGitLab 模拟 GitLab：existing 是用户手动建的 Release，failTag 的创建会失败
type fakeGitLab struct {
	releases map[string]gitlab.ReleaseInput
	existing map[string]bool
	failTag  string
	calls    []string
}

func (f *fakeGitLab) CreateRelease(_ context.Context, _ string, in gitlab.ReleaseInput) error {
	f.calls = append(f.calls, "create "+in.TagName)
	if in.TagName == f.failTag {
		return &gitlab.APIError{Status: 422, Message: "Tag does not exist"}
	}
	if f.existing[in.TagName] {
		return &gitlab.APIError{Status: 409, Message: "Release already exists"}
	}
	if _, ok := f.releases[in.TagName]; ok {
		return &gitlab.APIError{Status: 409, Message: "Release already exists"}
	}
	f.releases[in.TagName] = in
	return nil
}

func (f *fakeGitLab) DeleteRelease(_ context.Context, _, tag string) error {
	f.calls = append(f.calls, "delete "+tag)
	delete(f.releases, tag)
	return nil
}

type memState map[string]string

func (m memState) ReleaseState(context.Context, string) (map[string]string, error) {
	out := map[string]string{}
	for k, v := range m {
		out[k] = v
	}
	return out, nil
}
func (m memState) SaveReleaseState(_ context.Context, _, tag, fp string) error {
	m[tag] = fp
	return nil
}
func (m memState) DeleteReleaseState(_ context.Context, _, tag string) error {
	delete(m, tag)
	return nil
}

func rel(tag, body string) github.Release {
	pub := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	return github.Release{TagName: tag, Name: "Release " + tag, Body: body, HTMLURL: "https://github.com/o/r/releases/tag/" + tag, PublishedAt: &pub}
}

func TestSyncLifecycle(t *testing.T) {
	src := &fakeSource{rels: []github.Release{rel("v2", "second"), rel("v1", "first"), {TagName: "v3", Draft: true}}}
	dst := &fakeGitLab{releases: map[string]gitlab.ReleaseInput{}, existing: map[string]bool{}}
	st := memState{}
	job := Job{MirrorID: "m", Source: "o/r", Target: "mirrors/r"}

	res, err := Sync(context.Background(), job, src, dst, st)
	if err != nil || res.Created != 2 || len(dst.releases) != 2 {
		t.Fatalf("first sync: %+v %v", res, err)
	}
	if _, draft := dst.releases["v3"]; draft {
		t.Error("draft must not be synced")
	}

	// 没变化：不应调用 GitLab
	dst.calls = nil
	res, _ = Sync(context.Background(), job, src, dst, st)
	if res.Unchanged != 2 || len(dst.calls) != 0 {
		t.Errorf("no-op sync: %+v calls=%v", res, dst.calls)
	}

	// v2 说明变了 → 删掉重建；v1 在 GitHub 上被删 → GitLab 上也删
	src.rels = []github.Release{rel("v2", "second (edited)")}
	res, err = Sync(context.Background(), job, src, dst, st)
	if err != nil || res.Updated != 1 || res.Deleted != 1 {
		t.Fatalf("update/delete: %+v %v", res, err)
	}
	if !strings.Contains(dst.releases["v2"].Description, "edited") {
		t.Errorf("v2 not updated: %q", dst.releases["v2"].Description)
	}
	if _, ok := dst.releases["v1"]; ok {
		t.Error("v1 should have been deleted")
	}
}

func TestSyncLeavesManualReleasesAlone(t *testing.T) {
	src := &fakeSource{rels: []github.Release{rel("v1", "x"), rel("v2", "y")}}
	dst := &fakeGitLab{releases: map[string]gitlab.ReleaseInput{}, existing: map[string]bool{"v1": true}, failTag: "v2"}
	st := memState{}
	res, err := Sync(context.Background(), Job{MirrorID: "m", Source: "o/r", Target: "t/r"}, src, dst, st)
	if len(res.Skipped) != 1 || res.Skipped[0] != "v1" {
		t.Errorf("manual release should be skipped: %+v", res)
	}
	if err == nil || !strings.Contains(err.Error(), "v2") || len(res.Failed) != 1 {
		t.Errorf("failed tag should be reported: %+v %v", res, err)
	}
	if _, tracked := st["v1"]; tracked {
		t.Error("must not track a release GitSync did not create")
	}
	// GitHub 上删掉 v1 后，也不能去删用户手动建的那个
	src.rels = nil
	dst.calls = nil
	Sync(context.Background(), Job{MirrorID: "m", Source: "o/r", Target: "t/r"}, src, dst, st)
	for _, c := range dst.calls {
		if c == "delete v1" {
			t.Error("deleted a release GitSync did not create")
		}
	}
}

func TestConvert(t *testing.T) {
	r := rel("v1.0.0-rc1", "")
	r.Name = ""
	r.Prerelease = true
	r.Assets = []github.Asset{{Name: "app.tar.gz", BrowserDownloadURL: "https://github.com/o/r/releases/download/v1/app.tar.gz"}}
	in := Convert(r, "o/r", "https://github.com")
	if in.Name != "v1.0.0-rc1（预发布）" {
		t.Errorf("name = %q", in.Name)
	}
	if in.ReleasedAt != "2026-01-02T03:04:05Z" {
		t.Errorf("released_at = %q", in.ReleasedAt)
	}
	if len(in.Assets.Links) != 1 || in.Assets.Links[0].LinkType != "package" {
		t.Errorf("links = %+v", in.Assets.Links)
	}
	if !strings.Contains(in.Description, "附件仍托管在 GitHub") {
		t.Errorf("description = %q", in.Description)
	}
}

func TestRewriteRefs(t *testing.T) {
	in := strings.Join([]string{
		"Fix crash (#123) thanks @alice-b, see #45",
		"Already linked [#9](https://example.com) and mail me@example.com",
		"Inline `#77 @bob` stays",
		"```",
		"#88 @carol",
		"```",
	}, "\n")
	out := RewriteRefs(in, "o/r", "https://github.com")
	for _, want := range []string{
		"([#123](https://github.com/o/r/issues/123))",
		"[@alice-b](https://github.com/alice-b)",
		"see [#45](https://github.com/o/r/issues/45)",
		"[#9](https://example.com)",
		"me@example.com",
		"`#77 @bob`",
		"#88 @carol",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "[[#9]") || strings.Contains(out, "[@example]") {
		t.Errorf("double rewrite:\n%s", out)
	}
}
