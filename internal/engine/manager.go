// Package engine 管理同步任务：排队、按并发上限执行、推送实时进度、定时触发。
package engine

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/nyaasuki/GitSync/internal/events"
	"github.com/nyaasuki/GitSync/internal/github"
	"github.com/nyaasuki/GitSync/internal/gitlab"
	"github.com/nyaasuki/GitSync/internal/releases"
	"github.com/nyaasuki/GitSync/internal/schedule"
	"github.com/nyaasuki/GitSync/internal/store"
	"github.com/nyaasuki/GitSync/internal/syncer"
)

type Config struct {
	DataDir       string
	GitHubURL     string // https://github.com
	GitHubAPI     string // https://api.github.com
	JobTimeout    time.Duration
	SchedulerTick time.Duration
	KeepRuns      int
}

// Live 是只存在内存里的任务状态（排队中 / 同步中），进程重启即清空
type Live struct {
	Status   string  `json:"status"` // queued | syncing
	Stage    string  `json:"stage"`
	Progress float64 `json:"progress"`
}

type Manager struct {
	cfg   Config
	store *store.Store
	hub   *events.Hub
	log   *slog.Logger

	mu      sync.Mutex
	live    map[string]*Live
	pending []pendingJob
	running int
	wake    chan struct{}

	// OnMirrorChange 由 API 层设置：把存储里的镜像与实时状态合成视图后推送给浏览器
	OnMirrorChange func(id string)
}

type pendingJob struct {
	id      string
	trigger string
}

func New(cfg Config, st *store.Store, hub *events.Hub, log *slog.Logger) *Manager {
	if cfg.JobTimeout == 0 {
		cfg.JobTimeout = 2 * time.Hour
	}
	if cfg.SchedulerTick == 0 {
		cfg.SchedulerTick = 30 * time.Second
	}
	if cfg.KeepRuns == 0 {
		cfg.KeepRuns = 5000
	}
	return &Manager{cfg: cfg, store: st, hub: hub, log: log, live: map[string]*Live{}, wake: make(chan struct{}, 1)}
}

func (m *Manager) LiveState(id string) *Live {
	m.mu.Lock()
	defer m.mu.Unlock()
	if l, ok := m.live[id]; ok {
		cp := *l
		return &cp
	}
	return nil
}

// Enqueue 把镜像加入队列；已在排队或同步中则忽略
func (m *Manager) Enqueue(id, trigger string) bool {
	m.mu.Lock()
	if _, busy := m.live[id]; busy {
		m.mu.Unlock()
		return false
	}
	m.live[id] = &Live{Status: "queued", Stage: string(syncer.StageFetch)}
	m.pending = append(m.pending, pendingJob{id, trigger})
	m.mu.Unlock()
	m.publishMirror(id)
	m.poke()
	return true
}

func (m *Manager) poke() {
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

// Run 启动调度循环与派发循环，ctx 取消时返回（不等待进行中的任务）
func (m *Manager) Run(ctx context.Context) {
	m.initSchedules(ctx)
	tick := time.NewTicker(m.cfg.SchedulerTick)
	defer tick.Stop()
	m.scheduleDue(ctx)
	for {
		m.dispatch(ctx)
		select {
		case <-ctx.Done():
			return
		case <-m.wake:
		case <-tick.C:
			m.scheduleDue(ctx)
		}
	}
}

// 启用但没有下次运行时间的镜像（新装或改过频率）补上计划
func (m *Manager) initSchedules(ctx context.Context) {
	ms, err := m.store.ListMirrors(ctx)
	if err != nil {
		m.log.Error("list mirrors", "err", err)
		return
	}
	for _, mr := range ms {
		if mr.Enabled && mr.NextRunAt == nil && mr.Schedule != "manual" {
			m.store.SetNextRun(ctx, mr.ID, schedule.NextMs(mr.Schedule, time.Now()))
		}
	}
}

func (m *Manager) scheduleDue(ctx context.Context) {
	ids, err := m.store.DueMirrors(ctx, store.NowMs())
	if err != nil {
		m.log.Error("due mirrors", "err", err)
		return
	}
	for _, id := range ids {
		mr, err := m.store.GetMirror(ctx, id)
		if err != nil {
			continue
		}
		// 先推进下次时间，避免任务执行期间被重复触发
		m.store.SetNextRun(ctx, id, schedule.NextMs(mr.Schedule, time.Now()))
		m.Enqueue(id, "schedule")
	}
}

func (m *Manager) dispatch(ctx context.Context) {
	st, err := m.store.GetSettings(ctx)
	limit := st.Concurrency
	if err != nil || limit < 1 {
		limit = 1
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for m.running < limit && len(m.pending) > 0 {
		job := m.pending[0]
		m.pending = m.pending[1:]
		m.running++
		go m.execute(ctx, job)
	}
}

func (m *Manager) execute(parent context.Context, job pendingJob) {
	defer func() {
		m.mu.Lock()
		m.running--
		delete(m.live, job.id)
		m.mu.Unlock()
		m.publishMirror(job.id)
		m.poke()
	}()

	ctx, cancel := context.WithTimeout(parent, m.cfg.JobTimeout)
	defer cancel()

	mr, err := m.store.GetMirror(ctx, job.id)
	if err != nil {
		return // 排队期间被删除
	}
	m.setLive(job.id, "syncing", string(syncer.StageFetch), 0)

	started := time.Now()
	res, runErr := m.sync(ctx, mr)
	finished := time.Now()

	result, status := "success", "success"
	var errMsg *string
	if runErr != nil {
		result, status = "failed", "failed"
		msg := runErr.Error()
		errMsg = &msg
		res.Log = append(res.Log, "✗ "+msg)
		m.log.Warn("sync failed", "mirror", mr.Source, "err", runErr)
	}

	cache := m.cacheDir(mr.ID)
	branches, tags := countRefs(cache)
	outcome := store.SyncOutcome{
		Status: status, At: finished.UnixMilli(), DurationMs: finished.Sub(started).Milliseconds(),
		Error: errMsg, NextRunAt: mr.NextRunAt, SizeKB: dirSizeKB(cache), Branches: branches, Tags: tags,
	}
	if mr.Enabled {
		// 手动同步后也重新计时，避免刚同步完又被定时任务触发
		outcome.NextRunAt = schedule.NextMs(mr.Schedule, finished)
	}
	if repo := m.repoInfo(ctx, mr.Source); repo != nil {
		outcome.Description, outcome.Language = repo.Description, repo.Language
	}
	// 用独立 context 落库：即使任务超时被取消，也要记下结果
	bg := context.Background()
	if err := m.store.RecordSyncOutcome(bg, mr.ID, outcome); err != nil {
		m.log.Error("record outcome", "err", err)
	}
	run := &store.Run{
		MirrorID: mr.ID, Source: mr.Source, StartedAt: started.UnixMilli(), DurationMs: outcome.DurationMs,
		Result: result, Trigger: job.trigger, RefsUpdated: res.RefsUpdated, Log: res.Log,
	}
	if err := m.store.InsertRun(bg, run); err != nil {
		m.log.Error("insert run", "err", err)
	}
	m.store.PruneRuns(bg, m.cfg.KeepRuns)
	m.hub.Publish(events.Event{Type: "run", Data: run})
}

func (m *Manager) sync(ctx context.Context, mr *store.Mirror) (syncer.Result, error) {
	st, err := m.store.GetSettings(ctx)
	if err != nil {
		return syncer.Result{}, err
	}
	if st.GitlabURL == "" {
		return syncer.Result{}, errors.New("尚未配置 GitLab 服务器地址")
	}
	glToken, err := m.store.GetToken(ctx, "gitlab_token")
	if err != nil {
		return syncer.Result{}, err
	}
	ghToken, _ := m.store.GetToken(ctx, "github_token")
	gitlabBase := strings.TrimRight(st.GitlabURL, "/")
	githubBase := strings.TrimRight(m.cfg.GitHubURL, "/")

	if st.AutoCreateProject && glToken != "" && strings.HasPrefix(gitlabBase, "http") {
		if created, err := gitlab.New(gitlabBase, glToken).EnsureProject(ctx, mr.Target); err != nil {
			return syncer.Result{}, err
		} else if created {
			m.log.Info("created gitlab project", "path", mr.Target)
		}
	}

	job := syncer.Job{
		SourceURL: githubBase + "/" + mr.Source + ".git",
		TargetURL: gitlabBase + "/" + mr.Target + ".git",
		SyncTags:  mr.SyncTags,
		SyncLFS:   mr.SyncLFS,
		CacheDir:  m.cacheDir(mr.ID),
	}
	if glToken != "" {
		job.TargetAuth = &syncer.Credential{URLPrefix: gitlabBase + "/", Username: "oauth2", Token: glToken}
	}
	if ghToken != "" {
		job.SourceAuth = &syncer.Credential{URLPrefix: githubBase + "/", Username: "x-access-token", Token: ghToken}
	}

	// 进度回调很密，节流到每 250ms 推一次
	var last time.Time
	res, err := syncer.Run(ctx, job, func(p syncer.Progress) {
		m.setLiveQuiet(mr.ID, string(p.Stage), p.Percent)
		if time.Since(last) > 250*time.Millisecond || p.Stage == syncer.StageDone {
			last = time.Now()
			m.publishMirror(mr.ID)
		}
	})
	if err != nil || !mr.SyncReleases {
		return res, err
	}
	// Releases 依赖刚推送上去的标签，所以放在 git 同步成功之后
	return res, m.syncReleases(ctx, mr, gitlabBase, glToken, ghToken, &res)
}

type githubSource struct{ api, token string }

func (g githubSource) ListReleases(ctx context.Context, repo string) ([]github.Release, error) {
	return github.ListReleases(ctx, g.api, g.token, repo, 10)
}

func (m *Manager) syncReleases(ctx context.Context, mr *store.Mirror, gitlabBase, glToken, ghToken string, res *syncer.Result) error {
	res.Log = append(res.Log, "$ 同步 Releases")
	switch {
	case m.cfg.GitHubAPI == "" || !strings.HasPrefix(gitlabBase, "http"):
		res.Log = append(res.Log, "未配置 GitHub / GitLab API 地址，跳过 Releases")
		return nil
	case glToken == "":
		return errors.New("同步 Releases 需要在设置中填写 GitLab 令牌")
	}
	m.setLive(mr.ID, "syncing", "releases", 97)

	r, err := releases.Sync(ctx, releases.Job{
		MirrorID:  mr.ID,
		Source:    mr.Source,
		Target:    mr.Target,
		GitHubWeb: m.cfg.GitHubURL,
		// GitLab 路径不区分大小写，统一小写避免只改了大小写就被当成换了地址
		Destination: strings.ToLower(gitlabBase + "/" + mr.Target),
	}, githubSource{m.cfg.GitHubAPI, ghToken}, gitlab.New(gitlabBase, glToken), m.store)
	for _, tag := range r.Skipped {
		res.Log = append(res.Log, "跳过 "+tag+"：GitLab 上已有同名 Release（不是 GitSync 创建的）")
	}
	for _, f := range r.Failed {
		res.Log = append(res.Log, "✗ "+f)
	}
	res.Log = append(res.Log, "✓ "+r.Summary())
	if err != nil {
		return fmt.Errorf("Releases 同步失败：%w", err)
	}
	return nil
}

func (m *Manager) repoInfo(ctx context.Context, source string) *github.Repo {
	if m.cfg.GitHubAPI == "" {
		return nil
	}
	tok, _ := m.store.GetToken(ctx, "github_token")
	r, err := github.GetRepo(ctx, m.cfg.GitHubAPI, tok, source)
	if err != nil {
		return nil
	}
	return r
}

// RemoveCache 删除镜像后清理本地缓存仓库
func (m *Manager) RemoveCache(id string) {
	os.RemoveAll(m.cacheDir(id))
}

func (m *Manager) cacheDir(id string) string {
	return filepath.Join(m.cfg.DataDir, "repos", id+".git")
}

func (m *Manager) setLive(id, status, stage string, pct float64) {
	m.mu.Lock()
	m.live[id] = &Live{Status: status, Stage: stage, Progress: pct}
	m.mu.Unlock()
	m.publishMirror(id)
}

func (m *Manager) setLiveQuiet(id, stage string, pct float64) {
	m.mu.Lock()
	if l, ok := m.live[id]; ok {
		l.Stage, l.Progress = stage, pct
	}
	m.mu.Unlock()
}

func (m *Manager) publishMirror(id string) {
	if m.OnMirrorChange != nil {
		m.OnMirrorChange(id)
	}
}

func countRefs(repo string) (branches, tags int) {
	out, err := exec.Command("git", "-C", repo, "for-each-ref", "--format=%(refname)").Output()
	if err != nil {
		return 0, 0
	}
	for _, r := range strings.Split(string(out), "\n") {
		switch {
		case strings.HasPrefix(r, "refs/heads/"):
			branches++
		case strings.HasPrefix(r, "refs/tags/"):
			tags++
		}
	}
	return
}

func dirSizeKB(dir string) int64 {
	var total int64
	filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if info, err := d.Info(); err == nil {
				total += info.Size()
			}
		}
		return nil
	})
	return total / 1024
}
