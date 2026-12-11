package syncer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// 这些测试不依赖网络：源和目标都是本地 bare 仓库，用文件路径代替 GitHub / GitLab 地址。

// 隔离开发机的全局 git 配置（提交签名、凭据助手等），测试只用临时仓库
func TestMain(m *testing.M) {
	dir, _ := os.MkdirTemp("", "gitsync-test")
	empty := filepath.Join(dir, "gitconfig")
	os.WriteFile(empty, nil, 0o644)
	os.Setenv("GIT_CONFIG_GLOBAL", empty)
	os.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t",
		"GIT_CONFIG_NOSYSTEM=1",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// newSource 建一个带两个分支、一个标签和一个 GitHub 风格 refs/pull 的源仓库，返回 bare 仓库路径和工作区路径
func newSource(t *testing.T) (bare, work string) {
	root := t.TempDir()
	work = filepath.Join(root, "work")
	bare = filepath.Join(root, "src.git")
	os.MkdirAll(work, 0o755)
	git(t, work, "init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(work, "a.txt"), []byte("one"), 0o644)
	git(t, work, "add", ".")
	git(t, work, "commit", "-qm", "first")
	git(t, work, "tag", "v1.0.0")
	git(t, work, "branch", "dev")
	git(t, root, "init", "-q", "--bare", bare)
	git(t, work, "remote", "add", "origin", bare)
	git(t, work, "push", "-q", "origin", "main", "dev", "v1.0.0")
	// 模拟 GitHub 的 PR 引用，不应被镜像
	git(t, work, "push", "-q", "origin", "main:refs/pull/1/head")
	return bare, work
}

func newTarget(t *testing.T) string {
	dst := filepath.Join(t.TempDir(), "dst.git")
	git(t, filepath.Dir(dst), "init", "-q", "--bare", dst)
	return dst
}

func refs(t *testing.T, repo string) []string {
	out := git(t, repo, "for-each-ref", "--format=%(refname) %(objectname)")
	lines := strings.Split(out, "\n")
	sort.Strings(lines)
	return lines
}

func filterRefs(rs []string, prefixes ...string) []string {
	var out []string
	for _, r := range rs {
		for _, p := range prefixes {
			if strings.HasPrefix(r, p) {
				out = append(out, r)
			}
		}
	}
	return out
}

func TestMirrorInitialAndIncremental(t *testing.T) {
	src, work := newSource(t)
	dst := newTarget(t)
	job := Job{SourceURL: src, TargetURL: dst, SyncTags: true, CacheDir: filepath.Join(t.TempDir(), "cache.git")}

	var last Progress
	res, err := Run(context.Background(), job, func(p Progress) { last = p })
	if err != nil {
		t.Fatalf("first sync: %v\nlog:\n%s", err, strings.Join(res.Log, "\n"))
	}
	if last.Stage != StageDone || last.Percent != 100 {
		t.Errorf("final progress = %+v, want done/100", last)
	}
	want := filterRefs(refs(t, src), "refs/heads/", "refs/tags/")
	if got := refs(t, dst); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("target refs mismatch\n got: %v\nwant: %v", got, want)
	}
	if res.RefsUpdated != 3 {
		t.Errorf("RefsUpdated = %d, want 3 (main, dev, v1.0.0)", res.RefsUpdated)
	}

	// 源端：main 新增提交，删除 dev 分支 —— 第二次同步应增量推送并在目标端删除 dev
	os.WriteFile(filepath.Join(work, "a.txt"), []byte("two"), 0o644)
	git(t, work, "commit", "-qam", "second")
	git(t, work, "push", "-q", "origin", "main", ":dev")

	res, err = Run(context.Background(), job, nil)
	if err != nil {
		t.Fatalf("second sync: %v\nlog:\n%s", err, strings.Join(res.Log, "\n"))
	}
	want = filterRefs(refs(t, src), "refs/heads/", "refs/tags/")
	if got := refs(t, dst); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("after incremental sync\n got: %v\nwant: %v", got, want)
	}
	if res.RefsUpdated != 2 {
		t.Errorf("RefsUpdated = %d, want 2 (main updated, dev deleted)", res.RefsUpdated)
	}

	// 第三次：没有变化
	res, err = Run(context.Background(), job, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.RefsUpdated != 0 {
		t.Errorf("no-op sync RefsUpdated = %d, want 0", res.RefsUpdated)
	}
}

func TestMirrorWithoutTags(t *testing.T) {
	src, _ := newSource(t)
	dst := newTarget(t)
	job := Job{SourceURL: src, TargetURL: dst, SyncTags: false, CacheDir: filepath.Join(t.TempDir(), "cache.git")}
	if _, err := Run(context.Background(), job, nil); err != nil {
		t.Fatal(err)
	}
	for _, r := range refs(t, dst) {
		if strings.HasPrefix(r, "refs/tags/") {
			t.Errorf("tag mirrored although SyncTags=false: %s", r)
		}
	}
}

func TestMirrorFailureReportsGitError(t *testing.T) {
	src, _ := newSource(t)
	job := Job{SourceURL: src, TargetURL: filepath.Join(t.TempDir(), "missing.git"), CacheDir: filepath.Join(t.TempDir(), "cache.git")}
	res, err := Run(context.Background(), job, nil)
	if err == nil {
		t.Fatal("expected push to a missing repo to fail")
	}
	if !strings.Contains(err.Error(), "推送到 GitLab 失败") {
		t.Errorf("error = %v", err)
	}
	if len(res.Log) == 0 {
		t.Error("expected log lines on failure")
	}
}

func TestCredentialsStayOutOfArgsAndLogs(t *testing.T) {
	r := &runner{job: Job{TargetAuth: &Credential{URLPrefix: "https://gitlab.example.com/", Username: "oauth2", Token: "glpat-secret"}}}
	env := strings.Join(r.env(), "\n")
	if !strings.Contains(env, "=http.https://gitlab.example.com/.extraHeader\n") {
		t.Errorf("missing extraHeader env:\n%s", env)
	}
	if strings.Contains(env, "glpat-secret") {
		t.Error("token must be base64-encoded inside the header, not raw")
	}
	if got := r.redact("fatal: https://oauth2:glpat-secret@gitlab.example.com"); strings.Contains(got, "glpat-secret") {
		t.Errorf("redact leaked token: %s", got)
	}
}

func TestCountPushedRefs(t *testing.T) {
	out := "To dst\n*\trefs/heads/a:refs/heads/a\t[new branch]\n=\trefs/heads/b:refs/heads/b\t[up to date]\n+\trefs/heads/c:refs/heads/c\tabc...def (forced update)\n-\t:refs/heads/d\t[deleted]\n!\trefs/heads/e:refs/heads/e\t[rejected]\nDone\n"
	if n := countPushedRefs(out); n != 3 {
		t.Errorf("countPushedRefs = %d, want 3", n)
	}
}

func TestRemoteNoiseFilter(t *testing.T) {
	noise := []string{
		"remote:",
		"remote: To create a merge request for dev, visit:",
		"remote:   https://gitlab.example.com/g/p/-/merge_requests/new?merge_request%5Bsource_branch%5D=dev",
		"remote: View merge request for main:",
		"remote:   https://gitlab.example.com/g/p/-/merge_requests/3",
	}
	for _, l := range noise {
		if !isRemoteNoise(l) {
			t.Errorf("should filter %q", l)
		}
	}
	keep := []string{
		"remote: GitLab: You are not allowed to force push code to a protected branch on this project.",
		"remote: Enumerating objects: 13, done.",
		"To https://gitlab.example.com/g/p.git",
	}
	for _, l := range keep {
		if isRemoteNoise(l) {
			t.Errorf("must keep %q", l)
		}
	}
}

// 改了 GitLab 地址后，复用同一个缓存仓库也必须推到新地址，旧地址不再收到任何更新
func TestTargetChangeReusesCache(t *testing.T) {
	src, work := newSource(t)
	oldDst, newDst := newTarget(t), newTarget(t)
	cache := filepath.Join(t.TempDir(), "cache.git")
	if _, err := Run(context.Background(), Job{SourceURL: src, TargetURL: oldDst, SyncTags: true, CacheDir: cache}, nil); err != nil {
		t.Fatal(err)
	}
	before := refs(t, oldDst)

	os.WriteFile(filepath.Join(work, "a.txt"), []byte("two"), 0o644)
	git(t, work, "commit", "-qam", "second")
	git(t, work, "push", "-q", "origin", "main")
	if res, err := Run(context.Background(), Job{SourceURL: src, TargetURL: newDst, SyncTags: true, CacheDir: cache}, nil); err != nil {
		t.Fatalf("sync to new target: %v\n%s", err, strings.Join(res.Log, "\n"))
	}
	want := filterRefs(refs(t, src), "refs/heads/", "refs/tags/")
	if got := refs(t, newDst); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("new target refs\n got: %v\nwant: %v", got, want)
	}
	if after := refs(t, oldDst); strings.Join(after, "\n") != strings.Join(before, "\n") {
		t.Errorf("old target was updated: %v", after)
	}
	if got := git(t, cache, "config", "--get-all", "remote.gitlab.url"); got != newDst {
		t.Errorf("remote.gitlab.url = %q", got)
	}
}

// 日志超长时保留开头和结尾：失败原因总在最后，不能被截掉
func TestLogKeepsHeadAndTail(t *testing.T) {
	r := &runner{}
	for i := 0; i < logHead+logTail+50; i++ {
		r.appendLog(fmt.Sprintf("line %d", i))
	}
	r.appendLog("✗ the real error")
	got := r.logLines()
	if len(got) != logHead+1+logTail {
		t.Fatalf("len = %d", len(got))
	}
	if got[0] != "line 0" || got[logHead] != "…（日志过长，省略中间 51 行）" || got[len(got)-1] != "✗ the real error" {
		t.Errorf("head/marker/tail = %q / %q / %q", got[0], got[logHead], got[len(got)-1])
	}

	short := &runner{}
	short.appendLog("a")
	if got := short.logLines(); len(got) != 1 || got[0] != "a" {
		t.Errorf("short log = %v", got)
	}
}

func TestLFSLockHintsAndConfig(t *testing.T) {
	for _, l := range []string{
		`Locking support detected on remote "gitlab". Consider enabling it with:`,
		`$ git config lfs.https://kami.kim/mirrors/rea.git/info/lfs.locksverify true`,
		`Remote "gitlab" does not support the Git LFS locking API. Consider disabling it with:`,
		`$ git config 'lfs.https://gitlab.example.com/g/p.git/info/lfs.locksverify' false`,
	} {
		if !isLFSLockHint(l) {
			t.Errorf("should be hint: %q", l)
		}
	}
	for _, l := range []string{
		"batch response: Authorization error: https://gitlab.example.com/g/p.git/info/lfs/objects/batch",
		"error: failed to push some references to 'https://gitlab.example.com/g/p.git'",
	} {
		if isLFSLockHint(l) {
			t.Errorf("real error filtered: %q", l)
		}
	}

	r := &runner{job: Job{TargetURL: "https://gitlab.example.com/g/p.git"}}
	env := strings.Join(r.env(), "\n")
	for _, want := range []string{"=lfs.locksverify\n", "=lfs.https://gitlab.example.com/g/p.git/info/lfs.locksverify\n"} {
		if !strings.Contains(env, want) {
			t.Errorf("env missing %q:\n%s", want, env)
		}
	}
}

// 真实走一遍 LFS：源仓库有一个 LFS 文件，同步后目标仓库要有这个对象
func TestMirrorLFSByObjectID(t *testing.T) {
	if err := exec.Command("git", "lfs", "version").Run(); err != nil {
		t.Skip("git-lfs not installed")
	}
	root := t.TempDir()
	work, src := filepath.Join(root, "work"), filepath.Join(root, "src.git")
	os.MkdirAll(work, 0o755)
	git(t, work, "init", "-q", "-b", "main")
	git(t, work, "lfs", "install", "--local")
	git(t, work, "lfs", "track", "*.bin")
	content := []byte("pretend this is a large binary\n")
	os.WriteFile(filepath.Join(work, "big.bin"), content, 0o644)
	git(t, work, "add", ".")
	git(t, work, "commit", "-qm", "lfs")
	git(t, root, "init", "-q", "--bare", src)
	git(t, work, "remote", "add", "origin", src)
	git(t, work, "push", "-q", "origin", "main")

	dst := newTarget(t)
	cache := filepath.Join(t.TempDir(), "cache.git")
	res, err := Run(context.Background(), Job{SourceURL: src, TargetURL: dst, SyncTags: true, SyncLFS: true, CacheDir: cache}, nil)
	if err != nil {
		t.Fatalf("sync: %v\n%s", err, strings.Join(res.Log, "\n"))
	}
	sum := sha256.Sum256(content)
	oid := hex.EncodeToString(sum[:])
	if _, err := os.Stat(filepath.Join(dst, "lfs", "objects", oid[:2], oid[2:4], oid)); err != nil {
		t.Errorf("LFS object missing on target: %v\n%s", err, strings.Join(res.Log, "\n"))
	}
	log := strings.Join(res.Log, "\n")
	if !strings.Contains(log, "推送 1 个 LFS 对象") || strings.Contains(log, "push --all") {
		t.Errorf("log:\n%s", log)
	}
}

// 开了 LFS 但仓库里没有 LFS 文件：直接跳过推送，不去遍历所有引用
func TestMirrorLFSNothingToPush(t *testing.T) {
	if err := exec.Command("git", "lfs", "version").Run(); err != nil {
		t.Skip("git-lfs not installed")
	}
	src, _ := newSource(t)
	dst := newTarget(t)
	res, err := Run(context.Background(), Job{SourceURL: src, TargetURL: dst, SyncTags: true, SyncLFS: true, CacheDir: filepath.Join(t.TempDir(), "cache.git")}, nil)
	if err != nil {
		t.Fatalf("sync: %v\n%s", err, strings.Join(res.Log, "\n"))
	}
	if log := strings.Join(res.Log, "\n"); !strings.Contains(log, "没有 LFS 对象，跳过推送") || strings.Contains(log, "lfs push") {
		t.Errorf("log:\n%s", log)
	}
}
