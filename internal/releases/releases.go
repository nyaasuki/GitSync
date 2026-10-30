// Package releases 把 GitHub Releases 同步为 GitLab Releases（第一步：说明与附件链接，附件仍指向 GitHub）。
//
// 规则：
//   - 草稿不同步；GitLab 上必须已有同名标签（所以开启 Releases 时必须同步 Tags）。
//   - 只更新/删除 GitSync 自己创建过的 Release；GitLab 上已存在的同名 Release（用户手动建的）跳过不动。
//   - 内容没变化（fingerprint 相同）时不调用 GitLab。
package releases

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"gitsync/internal/github"
	"gitsync/internal/gitlab"
)

type Source interface {
	ListReleases(ctx context.Context, repo string) ([]github.Release, error)
}

type Target interface {
	CreateRelease(ctx context.Context, project string, in gitlab.ReleaseInput) error
	DeleteRelease(ctx context.Context, project, tag string) error
}

type State interface {
	ReleaseState(ctx context.Context, mirrorID string) (map[string]string, error)
	SaveReleaseState(ctx context.Context, mirrorID, tag, fingerprint string) error
	DeleteReleaseState(ctx context.Context, mirrorID, tag string) error
}

type Job struct {
	MirrorID string
	Source   string // GitHub owner/repo
	Target   string // GitLab group/.../repo
	// GitHubWeb 用于把说明里的 #123、@user 改写成指向 GitHub 的完整链接，默认 https://github.com
	GitHubWeb string
}

type Result struct {
	Created, Updated, Deleted, Unchanged int
	// Skipped 是 GitLab 上已存在、但不是 GitSync 创建的 Release
	Skipped []string
	// Failed 是单个 Release 的错误（不影响其他 Release 继续同步）
	Failed []string
}

func (r Result) Summary() string {
	return fmt.Sprintf("Releases：新增 %d，更新 %d，删除 %d，未变化 %d", r.Created, r.Updated, r.Deleted, r.Unchanged)
}

func Sync(ctx context.Context, job Job, src Source, dst Target, st State) (Result, error) {
	var res Result
	if job.GitHubWeb == "" {
		job.GitHubWeb = "https://github.com"
	}
	rels, err := src.ListReleases(ctx, job.Source)
	if err != nil {
		return res, err
	}
	state, err := st.ReleaseState(ctx, job.MirrorID)
	if err != nil {
		return res, err
	}

	seen := map[string]bool{}
	for _, rel := range rels {
		if rel.Draft || rel.TagName == "" || seen[rel.TagName] {
			continue
		}
		seen[rel.TagName] = true
		in := Convert(rel, job.Source, job.GitHubWeb)
		fp := fingerprint(in)
		old, ours := state[rel.TagName]

		if ours && old == fp {
			res.Unchanged++
			continue
		}
		if ours {
			// GitLab 修改附件链接要逐条调接口，删掉重建最简单，也保证内容与 GitHub 完全一致
			if err := dst.DeleteRelease(ctx, job.Target, rel.TagName); err != nil {
				res.Failed = append(res.Failed, fmt.Sprintf("%s：%v", rel.TagName, err))
				continue
			}
		}
		if err := dst.CreateRelease(ctx, job.Target, in); err != nil {
			if !ours && gitlab.IsConflict(err) {
				res.Skipped = append(res.Skipped, rel.TagName)
				continue
			}
			res.Failed = append(res.Failed, fmt.Sprintf("%s：%v", rel.TagName, err))
			continue
		}
		if err := st.SaveReleaseState(ctx, job.MirrorID, rel.TagName, fp); err != nil {
			return res, err
		}
		if ours {
			res.Updated++
		} else {
			res.Created++
		}
	}

	// GitHub 上已经没有的 Release：只删除 GitSync 建的
	for tag := range state {
		if seen[tag] {
			continue
		}
		if err := dst.DeleteRelease(ctx, job.Target, tag); err != nil {
			res.Failed = append(res.Failed, fmt.Sprintf("%s：删除失败：%v", tag, err))
			continue
		}
		if err := st.DeleteReleaseState(ctx, job.MirrorID, tag); err != nil {
			return res, err
		}
		res.Deleted++
	}

	if len(res.Failed) > 0 {
		return res, fmt.Errorf("%d 个 Release 同步失败，首个错误：%s", len(res.Failed), res.Failed[0])
	}
	return res, nil
}

// Convert 把 GitHub Release 转成 GitLab Release 的创建参数
func Convert(rel github.Release, repo, githubWeb string) gitlab.ReleaseInput {
	name := rel.Name
	if strings.TrimSpace(name) == "" {
		name = rel.TagName
	}
	if rel.Prerelease {
		// GitLab 没有「预发布」标记，写进标题，列表里一眼能看到
		name += "（预发布）"
	}
	desc := RewriteRefs(rel.Body, repo, githubWeb)
	footer := fmt.Sprintf("由 GitSync 从 [GitHub](%s) 同步。", rel.HTMLURL)
	if len(rel.Assets) > 0 {
		footer += "附件仍托管在 GitHub。"
	}
	if strings.TrimSpace(desc) == "" {
		desc = footer
	} else {
		desc = strings.TrimRight(desc, "\n") + "\n\n---\n\n" + footer
	}

	in := gitlab.ReleaseInput{TagName: rel.TagName, Name: name, Description: desc}
	at := rel.CreatedAt
	if rel.PublishedAt != nil {
		at = *rel.PublishedAt
	}
	if !at.IsZero() {
		in.ReleasedAt = at.UTC().Format(time.RFC3339)
	}
	in.Assets.Links = []gitlab.ReleaseLink{}
	for _, a := range rel.Assets {
		in.Assets.Links = append(in.Assets.Links, gitlab.ReleaseLink{Name: a.Name, URL: a.BrowserDownloadURL, LinkType: "package"})
	}
	return in
}

func fingerprint(in gitlab.ReleaseInput) string {
	b, _ := json.Marshal(in)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

var (
	// 前缀不含 '['：已经写成 [#123](...) 链接的不再重复改写
	issueRef   = regexp.MustCompile(`(^|[\s(,])#(\d+)\b`)
	mentionRef = regexp.MustCompile(`(^|[\s(,])@([A-Za-z0-9](?:[A-Za-z0-9-]{0,38}[A-Za-z0-9])?)\b`)
)

// RewriteRefs 把 GitHub 简写引用改成完整链接，否则在 GitLab 上 #123 会指向 GitLab 自己的议题、@user 会指向 GitLab 用户。
// 代码块和行内代码里的内容保持原样。
func RewriteRefs(body, repo, githubWeb string) string {
	base := strings.TrimRight(githubWeb, "/")
	lines := strings.Split(body, "\n")
	inFence := false
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") || strings.HasPrefix(strings.TrimSpace(line), "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		// 按反引号切分：偶数段是普通文本，奇数段是行内代码
		parts := strings.Split(line, "`")
		for j := 0; j < len(parts); j += 2 {
			p := issueRef.ReplaceAllString(parts[j], "${1}[#${2}]("+base+"/"+repo+"/issues/${2})")
			p = mentionRef.ReplaceAllString(p, "${1}[@${2}]("+base+"/${2})")
			parts[j] = p
		}
		lines[i] = strings.Join(parts, "`")
	}
	return strings.Join(lines, "\n")
}
