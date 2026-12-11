package releases

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/nyaasuki/GitSync/internal/github"
	"github.com/nyaasuki/GitSync/internal/gitlab"
	"github.com/nyaasuki/GitSync/internal/store"
)

type fakeSource struct{ rels []github.Release }

func (f *fakeSource) ListReleases(context.Context, string) ([]github.Release, error) {
	return f.rels, nil
}

// fakeGitLab 模拟 GitLab：existing 是用户手动建的 Release，failTag 的创建会失败，findErr 让查询出错
type fakeGitLab struct {
	releases map[string]gitlab.ReleaseInput
	existing map[string]bool
	failTag  string
	findErr  error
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

func (f *fakeGitLab) FindRelease(_ context.Context, _, tag string) (*gitlab.Release, error) {
	f.calls = append(f.calls, "find "+tag)
	if f.findErr != nil {
		return nil, f.findErr
	}
	if in, ok := f.releases[tag]; ok {
		return &gitlab.Release{TagName: tag, Description: in.Description}, nil
	}
	if f.existing[tag] {
		return &gitlab.Release{TagName: tag, Description: "hand-made"}, nil
	}
	return nil, nil
}

type memState map[string]store.ReleaseRecord

func (m memState) ReleaseState(context.Context, string) (map[string]store.ReleaseRecord, error) {
	out := map[string]store.ReleaseRecord{}
	for k, v := range m {
		out[k] = v
	}
	return out, nil
}
func (m memState) SaveReleaseState(_ context.Context, _, tag string, r store.ReleaseRecord) error {
	m[tag] = r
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
	job := Job{MirrorID: "m", Source: "o/r", Target: "mirrors/r", Destination: "https://gl/mirrors/r"}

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

// 改了 GitLab 地址后：旧记录不能当成「未变化」，新地址上没有的要重新创建，
// 上游已删掉的不能再去新地址删（以前这里会撞上 GitLab 的 403）
func TestSyncAfterDestinationChange(t *testing.T) {
	src := &fakeSource{rels: []github.Release{rel("v2", "second"), rel("v1", "first")}}
	old := &fakeGitLab{releases: map[string]gitlab.ReleaseInput{}, existing: map[string]bool{}}
	st := memState{}
	job := Job{MirrorID: "m", Source: "o/r", Target: "mirrors/r", Destination: "https://old/mirrors/r"}
	if _, err := Sync(context.Background(), job, src, old, st); err != nil {
		t.Fatal(err)
	}

	// 上游删掉 v1；同时 GitLab 换了地址，新实例上只有 v2（例如从旧实例导入过来的）
	src.rels = []github.Release{rel("v2", "second"), rel("v3", "third")}
	nw := &fakeGitLab{releases: map[string]gitlab.ReleaseInput{"v2": old.releases["v2"]}, existing: map[string]bool{}}
	job.Destination = "https://new/mirrors/r"
	res, err := Sync(context.Background(), job, src, nw, st)
	if err != nil {
		t.Fatalf("sync after move: %+v %v", res, err)
	}
	if res.Unchanged != 1 || res.Created != 1 || res.Deleted != 0 || len(res.Skipped) != 0 {
		t.Errorf("result = %+v", res)
	}
	for _, c := range nw.calls {
		if c == "delete v1" || c == "delete v2" {
			t.Errorf("unexpected %q on new GitLab: %v", c, nw.calls)
		}
	}
	if _, ok := nw.releases["v3"]; !ok {
		t.Error("v3 should be created on the new GitLab")
	}
	if _, tracked := st["v1"]; tracked {
		t.Error("v1 record should be dropped")
	}
	if st["v2"].Destination != job.Destination {
		t.Errorf("v2 should be adopted at new destination: %+v", st["v2"])
	}
	if len(old.calls) != 2 { // 只有第一次同步的两次 create
		t.Errorf("old GitLab must not be touched: %v", old.calls)
	}

	// 新地址上缺的 Release（旧记录、新实例上没有）要重新创建，而不是当成未变化
	delete(nw.releases, "v2")
	st["v2"] = store.ReleaseRecord{Fingerprint: st["v2"].Fingerprint, Destination: ""} // 旧版本留下的记录
	res, err = Sync(context.Background(), job, src, nw, st)
	if err != nil || res.Created != 1 || res.Unchanged != 1 {
		t.Errorf("legacy record: %+v %v", res, err)
	}
	if _, ok := nw.releases["v2"]; !ok {
		t.Error("v2 should be recreated on the new GitLab")
	}
}

// 新地址上同名的 Release 不是 GitSync 建的：不认领，之后也不能删它
func TestSyncAfterDestinationChangeKeepsManualRelease(t *testing.T) {
	src := &fakeSource{rels: []github.Release{rel("v1", "first")}}
	st := memState{"v1": {Fingerprint: "old", Destination: "https://old/mirrors/r"}}
	dst := &fakeGitLab{releases: map[string]gitlab.ReleaseInput{}, existing: map[string]bool{"v1": true}}
	job := Job{MirrorID: "m", Source: "o/r", Target: "mirrors/r", Destination: "https://new/mirrors/r"}
	res, err := Sync(context.Background(), job, src, dst, st)
	if err != nil || len(res.Skipped) != 1 {
		t.Errorf("manual release should be skipped: %+v %v", res, err)
	}
	if _, tracked := st["v1"]; tracked {
		t.Error("must not adopt a hand-made release")
	}
	src.rels = nil
	Sync(context.Background(), job, src, dst, st)
	for _, c := range dst.calls {
		if strings.HasPrefix(c, "delete") {
			t.Errorf("deleted a hand-made release: %v", dst.calls)
		}
	}
}

// 新地址上查不到结果（网络错误等）：这个标签本次不动，记录留到下次再确认
func TestSyncAfterDestinationChangeLookupFails(t *testing.T) {
	src := &fakeSource{rels: []github.Release{rel("v1", "first")}}
	st := memState{"v1": {Fingerprint: "old", Destination: "https://old/mirrors/r"}}
	dst := &fakeGitLab{releases: map[string]gitlab.ReleaseInput{}, existing: map[string]bool{}, findErr: errors.New("timeout")}
	job := Job{MirrorID: "m", Source: "o/r", Target: "mirrors/r", Destination: "https://new/mirrors/r"}
	res, err := Sync(context.Background(), job, src, dst, st)
	if err == nil || len(res.Failed) != 1 {
		t.Errorf("lookup failure should be reported: %+v %v", res, err)
	}
	if len(dst.calls) != 1 || dst.calls[0] != "find v1" {
		t.Errorf("must not create/delete when unsure: %v", dst.calls)
	}
	if st["v1"].Destination != "https://old/mirrors/r" {
		t.Errorf("record should be kept as is: %+v", st["v1"])
	}
}
