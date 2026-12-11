// Package syncer 负责把一个 GitHub 仓库镜像到 GitLab：
// 在本地缓存一个 bare 仓库，从源端 fetch，再 push 到目标端。
package syncer

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Credential 通过 http.<prefix>.extraHeader 注入认证头。
// 走环境变量（GIT_CONFIG_COUNT），令牌不会出现在进程参数里，ps 看不到。
type Credential struct {
	URLPrefix string // 例如 https://gitlab.example.com/
	Username  string // GitLab 用 oauth2，GitHub 用 x-access-token
	Token     string
}

type Job struct {
	SourceURL  string
	TargetURL  string
	SourceAuth *Credential
	TargetAuth *Credential
	SyncTags   bool
	SyncLFS    bool
	// CacheDir 是该镜像的本地 bare 仓库路径，多次同步复用以实现增量拉取
	CacheDir string
}

type Stage string

const (
	StageFetch Stage = "fetch"
	StagePush  Stage = "push"
	StageLFS   Stage = "lfs"
	StageDone  Stage = "done"
)

type Progress struct {
	Stage   Stage
	Percent float64 // 0-100，整个任务的总进度
}

type Result struct {
	RefsUpdated int
	Log         []string
	Duration    time.Duration
}

// Run 执行一次完整同步。onProgress 可能被并发调用方以外的 goroutine 调用，需自行保证线程安全。
func Run(ctx context.Context, job Job, onProgress func(Progress)) (Result, error) {
	start := time.Now()
	r := &runner{job: job, onProgress: onProgress}
	err := r.run(ctx)
	return Result{RefsUpdated: r.refsUpdated, Log: r.logLines(), Duration: time.Since(start)}, err
}

type runner struct {
	job         Job
	onProgress  func(Progress)
	refsUpdated int
	mu          sync.Mutex
	// 日志过长时保留开头 logHead 行和最后 logTail 行：出错信息总在末尾，不能被截掉
	log     []string
	tail    []string
	dropped int
}

const (
	logHead = 300
	logTail = 100
)

func (r *runner) run(ctx context.Context) error {
	if err := r.ensureRepo(ctx); err != nil {
		return err
	}
	r.report(StageFetch, 0)

	refspecs := []string{"+refs/heads/*:refs/heads/*"}
	if r.job.SyncTags {
		refspecs = append(refspecs, "+refs/tags/*:refs/tags/*")
	}

	// 不用 clone --mirror：GitHub 会带上 refs/pull/*，推到 GitLab 会失败或无谓膨胀
	fetchArgs := []string{"fetch", "--prune", "--force", "--progress"}
	if !r.job.SyncTags {
		fetchArgs = append(fetchArgs, "--no-tags")
	}
	fetchArgs = append(fetchArgs, "origin")
	fetchArgs = append(fetchArgs, refspecs...)
	pushEnd := 100.0
	if r.job.SyncLFS {
		pushEnd = 90
	}
	if _, err := r.git(ctx, fetchArgs, func(phase string, pct float64) {
		switch phase {
		case "Receiving objects":
			r.report(StageFetch, pct*0.40)
		case "Resolving deltas":
			r.report(StageFetch, 40+pct*0.05)
		}
	}); err != nil {
		return fmt.Errorf("从源仓库拉取失败: %w", err)
	}

	r.report(StagePush, 45)
	pushArgs := append([]string{"push", "--porcelain", "--prune", "--force", "--progress", "gitlab"}, refspecs...)
	out, err := r.git(ctx, pushArgs, func(phase string, pct float64) {
		if phase == "Writing objects" {
			r.report(StagePush, 45+pct*(pushEnd-45)/100)
		}
	})
	r.refsUpdated = countPushedRefs(out)
	if err != nil {
		return fmt.Errorf("推送到 GitLab 失败: %w", err)
	}

	if r.job.SyncLFS {
		r.report(StageLFS, 90)
		if _, err := r.git(ctx, []string{"lfs", "fetch", "--all", "origin"}, nil); err != nil {
			return fmt.Errorf("拉取 LFS 对象失败: %w", err)
		}
		r.report(StageLFS, 95)
		// 不用 lfs push --all：它会对每个分支、标签各遍历一遍完整历史找 LFS 指针，
		// 分支标签多的仓库要跑几个小时（即使仓库里根本没有 LFS 文件）。
		// 上一步已把所有 LFS 对象拉到本地，这里直接按对象 ID 推送，GitLab 上已有的会自动跳过。
		oids, err := localLFSObjects(r.job.CacheDir)
		if err != nil {
			return fmt.Errorf("读取本地 LFS 对象失败: %w", err)
		}
		if len(oids) == 0 {
			r.appendLog("没有 LFS 对象，跳过推送")
		} else {
			r.appendLog(fmt.Sprintf("推送 %d 个 LFS 对象（GitLab 上已有的会自动跳过）", len(oids)))
			if _, err := r.gitIn(ctx, []string{"lfs", "push", "--object-id", "--stdin", "gitlab"}, strings.Join(oids, "\n")+"\n", nil); err != nil {
				return fmt.Errorf("推送 LFS 对象失败: %w", err)
			}
		}
	}

	r.report(StageDone, 100)
	r.appendLog(fmt.Sprintf("✓ 已更新 %d 个引用", r.refsUpdated))
	return nil
}

func (r *runner) ensureRepo(ctx context.Context) error {
	if _, err := os.Stat(filepath.Join(r.job.CacheDir, "HEAD")); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(r.job.CacheDir, 0o755); err != nil {
			return err
		}
		if _, err := r.git(ctx, []string{"init", "--bare", "--quiet", "."}, nil); err != nil {
			return fmt.Errorf("初始化缓存仓库失败: %w", err)
		}
	}
	// 每次都重写远端地址，配置里改了源或目标路径也能生效
	for name, url := range map[string]string{"origin": r.job.SourceURL, "gitlab": r.job.TargetURL} {
		if _, err := r.git(ctx, []string{"config", "remote." + name + ".url", url}, nil); err != nil {
			return err
		}
	}
	return nil
}

var progressRe = regexp.MustCompile(`^(?:remote: )?([A-Za-z ]+):\s+(\d+)%`)

// git 在缓存仓库里执行命令；stderr 里的进度行回调给 onPhase，其余输出记入日志。返回 stdout。
func (r *runner) git(ctx context.Context, args []string, onPhase func(phase string, pct float64)) (string, error) {
	return r.gitIn(ctx, args, "", onPhase)
}

// gitIn 同 git，stdin 非空时作为命令的标准输入
func (r *runner) gitIn(ctx context.Context, args []string, stdin string, onPhase func(phase string, pct float64)) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = r.job.CacheDir
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	cmd.Env = append(os.Environ(), r.env()...)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return "", err
	}

	quiet := args[0] == "config" || args[0] == "init"
	if !quiet {
		r.appendLog("$ git " + r.redact(strings.Join(args, " ")))
	}
	if err := cmd.Start(); err != nil {
		return "", err
	}

	var lastErrLine string
	scanErr := scanLines(stderr, func(line string) {
		line = strings.TrimSpace(r.redact(line))
		if line == "" || isRemoteNoise(line) || isLFSLockHint(line) {
			return
		}
		if m := progressRe.FindStringSubmatch(line); m != nil {
			pct, _ := strconv.ParseFloat(m[2], 64)
			if onPhase != nil {
				onPhase(m[1], pct)
			}
			// 只保留每个阶段的最终行（带 done），中间刷新的百分比不记
			if !strings.Contains(line, "done") {
				return
			}
		}
		lastErrLine = line
		r.appendLog(line)
	})

	waitErr := cmd.Wait()
	for _, line := range strings.Split(strings.TrimSpace(r.redact(stdout.String())), "\n") {
		// push --porcelain 里 '=' 开头的是没有变化的引用，分支标签多时会把日志刷满
		if line != "" && !quiet && !strings.HasPrefix(line, "=\t") {
			r.appendLog(line)
		}
	}
	if waitErr != nil {
		if lastErrLine != "" {
			return stdout.String(), fmt.Errorf("%s", lastErrLine)
		}
		return stdout.String(), waitErr
	}
	return stdout.String(), scanErr
}

func (r *runner) env() []string {
	env := []string{"GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=never", "LC_ALL=C"}
	var creds []*Credential
	for _, c := range []*Credential{r.job.SourceAuth, r.job.TargetAuth} {
		if c != nil && c.Token != "" {
			creds = append(creds, c)
		}
	}
	// 第 0 项清空凭据助手：服务器上不能弹出 GCM / 1Password 之类的交互窗口
	// 关闭 LFS 锁校验：镜像推送用不到 LFS 锁，见 run 里 lfs push 的说明
	cfg := [][2]string{{"credential.helper", ""}, {"lfs.locksverify", "false"}}
	if r.job.TargetURL != "" {
		// git-lfs 按 LFS 端点地址查这个配置，精确写一份，不依赖它对无地址键的回退
		cfg = append(cfg, [2]string{"lfs." + r.job.TargetURL + "/info/lfs.locksverify", "false"})
	}
	for _, c := range creds {
		basic := base64.StdEncoding.EncodeToString([]byte(c.Username + ":" + c.Token))
		cfg = append(cfg, [2]string{"http." + c.URLPrefix + ".extraHeader", "Authorization: Basic " + basic})
	}
	env = append(env, "GIT_CONFIG_COUNT="+strconv.Itoa(len(cfg)))
	for i, kv := range cfg {
		env = append(env, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", i, kv[0]), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", i, kv[1]))
	}
	return env
}

// redact 把日志里可能出现的令牌替换掉，防止泄漏到运行记录
func (r *runner) redact(s string) string {
	for _, c := range []*Credential{r.job.SourceAuth, r.job.TargetAuth} {
		if c != nil && c.Token != "" {
			s = strings.ReplaceAll(s, c.Token, "***")
			s = strings.ReplaceAll(s, base64.StdEncoding.EncodeToString([]byte(c.Username+":"+c.Token)), "***")
		}
	}
	return s
}

func (r *runner) report(stage Stage, pct float64) {
	if r.onProgress != nil {
		r.onProgress(Progress{Stage: stage, Percent: pct})
	}
}

func (r *runner) appendLog(line string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.log) < logHead {
		r.log = append(r.log, line)
		return
	}
	r.tail = append(r.tail, line)
	if len(r.tail) > logTail {
		r.tail = r.tail[1:]
		r.dropped++
	}
}

func (r *runner) logLines() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := append([]string{}, r.log...)
	if r.dropped > 0 {
		out = append(out, fmt.Sprintf("…（日志过长，省略中间 %d 行）", r.dropped))
	}
	return append(out, r.tail...)
}

// localLFSObjects 列出缓存仓库里已有的 LFS 对象（lfs/objects/ab/cd/abcd…），目录不存在时返回空
func localLFSObjects(repo string) ([]string, error) {
	var oids []string
	root := filepath.Join(repo, "lfs", "objects")
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return filepath.SkipAll
			}
			return err
		}
		if name := d.Name(); !d.IsDir() && lfsOID.MatchString(name) && filepath.Base(filepath.Dir(p)) == name[2:4] {
			oids = append(oids, name)
		}
		return nil
	})
	sort.Strings(oids)
	return oids, err
}

var lfsOID = regexp.MustCompile(`^[0-9a-f]{64}$`)

// isLFSLockHint：git-lfs 在锁校验没配置时会对每个引用打印一段「考虑开启/关闭锁校验」的提示，
// 既不是错误也没用，而且会顶掉真正的报错行
func isLFSLockHint(line string) bool {
	return strings.HasPrefix(line, "Locking support detected on remote") ||
		strings.Contains(line, "does not support the Git LFS locking API") ||
		strings.Contains(line, "does not support the LFS locking API") ||
		(strings.HasPrefix(line, "$ git config") && strings.Contains(line, ".locksverify"))
}

// isRemoteNoise：GitLab 每推一个新分支都会回一段「创建合并请求请访问……」的提示，
// 首次同步几十上百个分支时会把运行日志刷满，这里过滤掉
func isRemoteNoise(line string) bool {
	if !strings.HasPrefix(line, "remote:") {
		return false
	}
	rest := strings.TrimSpace(strings.TrimPrefix(line, "remote:"))
	return rest == "" ||
		strings.HasPrefix(rest, "To create a merge request for") ||
		strings.HasPrefix(rest, "View merge request for") ||
		strings.Contains(rest, "/merge_requests/new?") ||
		(strings.HasPrefix(rest, "http") && strings.Contains(rest, "/merge_requests/"))
}

// countPushedRefs 统计 push --porcelain 输出中真正发生变化的引用。
// 每行格式：<flag>\t<from>:<to>\t<summary>；'=' 表示未变化，'!' 表示被拒绝。
func countPushedRefs(porcelain string) int {
	n := 0
	for _, line := range strings.Split(porcelain, "\n") {
		if len(line) < 2 || line[1] != '\t' {
			continue
		}
		switch line[0] {
		case ' ', '+', '-', '*':
			n++
		}
	}
	return n
}

// scanLines 按 \n 或 \r 切分（git 的进度条用 \r 原地刷新）
func scanLines(rd io.Reader, fn func(string)) error {
	sc := bufio.NewScanner(rd)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	sc.Split(func(data []byte, atEOF bool) (int, []byte, error) {
		if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
			return i + 1, data[:i], nil
		}
		if atEOF && len(data) > 0 {
			return len(data), data, nil
		}
		return 0, nil, nil
	})
	for sc.Scan() {
		fn(sc.Text())
	}
	return sc.Err()
}
