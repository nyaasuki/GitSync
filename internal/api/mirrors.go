package api

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/nyaasuki/GitSync/internal/events"
	"github.com/nyaasuki/GitSync/internal/schedule"
	"github.com/nyaasuki/GitSync/internal/store"
)

var (
	sourceRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	targetRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)+$`)
)

// mirrorView 与前端 src/lib/types.ts 的 Mirror 一一对应
type mirrorView struct {
	*store.Mirror
	Status   string  `json:"status"`
	Progress float64 `json:"progress"`
	Stage    string  `json:"stage"`
	SizeMB   float64 `json:"sizeMB"`
}

func (s *Server) view(m *store.Mirror) mirrorView {
	v := mirrorView{Mirror: m, Status: m.LastStatus, Stage: "done", SizeMB: float64(m.SizeKB) / 1024}
	if !m.Enabled {
		v.Status = "paused"
	}
	if l := s.Engine.LiveState(m.ID); l != nil {
		v.Status, v.Stage, v.Progress = l.Status, l.Stage, l.Progress
	}
	return v
}

func (s *Server) publishMirror(id string) {
	m, err := s.Store.GetMirror(context.Background(), id)
	if err != nil {
		return
	}
	s.Hub.Publish(events.Event{Type: "mirror", Data: s.view(m)})
}

func (s *Server) listMirrors(w http.ResponseWriter, r *http.Request) {
	ms, err := s.Store.ListMirrors(r.Context())
	if err != nil {
		s.internal(w, err)
		return
	}
	out := make([]mirrorView, len(ms))
	for i, m := range ms {
		out[i] = s.view(m)
	}
	writeJSON(w, http.StatusOK, out)
}

type mirrorInput struct {
	Source       *string `json:"source"`
	Target       *string `json:"target"`
	Schedule     *string `json:"schedule"`
	Enabled      *bool   `json:"enabled"`
	SyncTags     *bool   `json:"syncTags"`
	SyncLFS      *bool   `json:"syncLfs"`
	SyncReleases *bool   `json:"syncReleases"`
}

// apply 把输入合并到镜像上并校验，返回给用户看的错误信息
func (in mirrorInput) apply(m *store.Mirror) string {
	if in.Source != nil {
		m.Source = strings.TrimSpace(*in.Source)
	}
	if in.Target != nil {
		m.Target = strings.Trim(strings.TrimSpace(*in.Target), "/")
	}
	if in.Schedule != nil {
		m.Schedule = *in.Schedule
	}
	for _, p := range []struct {
		in  *bool
		out *bool
	}{{in.Enabled, &m.Enabled}, {in.SyncTags, &m.SyncTags}, {in.SyncLFS, &m.SyncLFS}, {in.SyncReleases, &m.SyncReleases}} {
		if p.in != nil {
			*p.out = *p.in
		}
	}
	switch {
	case !sourceRe.MatchString(m.Source):
		return "GitHub 仓库格式应为 owner/repo"
	case !targetRe.MatchString(m.Target):
		return "GitLab 目标路径应为 分组/项目，例如 mirrors/react"
	case schedule.Validate(m.Schedule) != nil:
		return "无效的同步频率"
	case m.SyncReleases && !m.SyncTags:
		// GitLab 的 Release 必须挂在已存在的标签上
		return "同步 Releases 需要同时同步 Tags"
	}
	return ""
}

func (s *Server) createMirror(w http.ResponseWriter, r *http.Request) {
	var in mirrorInput
	if !readJSON(w, r, &in) {
		return
	}
	st, err := s.Store.GetSettings(r.Context())
	if err != nil {
		s.internal(w, err)
		return
	}
	m := &store.Mirror{Enabled: true, SyncTags: true, Schedule: st.DefaultSchedule}
	if in.Target == nil || *in.Target == "" {
		if in.Source != nil {
			if _, repo, ok := strings.Cut(*in.Source, "/"); ok {
				t := st.DefaultGroup + "/" + repo
				in.Target = &t
			}
		}
	}
	if msg := in.apply(m); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	if err := s.Store.CreateMirror(r.Context(), m); err != nil {
		if statusFor(err) == http.StatusConflict {
			writeErr(w, http.StatusConflict, "该仓库已在镜像列表中")
			return
		}
		s.internal(w, err)
		return
	}
	// 新建后立即同步一次，之后按频率定时
	s.Engine.Enqueue(m.ID, "manual")
	writeJSON(w, http.StatusCreated, s.view(m))
}

func (s *Server) updateMirror(w http.ResponseWriter, r *http.Request) {
	m, err := s.Store.GetMirror(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, statusFor(err), "镜像不存在")
		return
	}
	var in mirrorInput
	if !readJSON(w, r, &in) {
		return
	}
	in.Source = nil // 源仓库创建后不可改，换源请新建镜像
	oldSchedule, wasEnabled := m.Schedule, m.Enabled
	if msg := in.apply(m); msg != "" {
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	if !m.Enabled {
		m.NextRunAt = nil
	} else if m.Schedule != oldSchedule || !wasEnabled {
		m.NextRunAt = schedule.NextMs(m.Schedule, time.Now())
	}
	if err := s.Store.UpdateMirrorConfig(r.Context(), m); err != nil {
		s.internal(w, err)
		return
	}
	s.publishMirror(m.ID)
	writeJSON(w, http.StatusOK, s.view(m))
}

func (s *Server) deleteMirror(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if s.Engine.LiveState(id) != nil {
		writeErr(w, http.StatusConflict, "同步进行中，稍后再删除")
		return
	}
	if err := s.Store.DeleteMirror(r.Context(), id); err != nil {
		writeErr(w, statusFor(err), "镜像不存在")
		return
	}
	s.Engine.RemoveCache(id)
	s.Hub.Publish(events.Event{Type: "mirror.removed", Data: map[string]string{"id": id}})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) syncMirror(w http.ResponseWriter, r *http.Request) {
	m, err := s.Store.GetMirror(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, statusFor(err), "镜像不存在")
		return
	}
	if !m.Enabled {
		writeErr(w, http.StatusConflict, "镜像已暂停，请先启用")
		return
	}
	s.Engine.Enqueue(m.ID, "manual")
	writeJSON(w, http.StatusAccepted, s.view(m))
}

func (s *Server) syncAll(w http.ResponseWriter, r *http.Request) {
	ms, err := s.Store.ListMirrors(r.Context())
	if err != nil {
		s.internal(w, err)
		return
	}
	n := 0
	for _, m := range ms {
		if m.Enabled && s.Engine.Enqueue(m.ID, "manual") {
			n++
		}
	}
	writeJSON(w, http.StatusAccepted, map[string]int{"queued": n})
}

func (s *Server) listRuns(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	runs, err := s.Store.ListRuns(r.Context(), limit)
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, runs)
}

func (s *Server) hourlyStats(w http.ResponseWriter, r *http.Request) {
	b, err := s.Store.HourlyStats(r.Context(), time.Now())
	if err != nil {
		s.internal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}
