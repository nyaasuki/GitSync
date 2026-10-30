// Package github 读取仓库元数据与 Releases。只读，不需要写权限。
package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type Repo struct {
	Description string `json:"description"`
	Language    string `json:"language"`
	SizeKB      int64  `json:"size"`
}

type Release struct {
	ID          int64      `json:"id"`
	TagName     string     `json:"tag_name"`
	Name        string     `json:"name"`
	Body        string     `json:"body"`
	Draft       bool       `json:"draft"`
	Prerelease  bool       `json:"prerelease"`
	HTMLURL     string     `json:"html_url"`
	CreatedAt   time.Time  `json:"created_at"`
	PublishedAt *time.Time `json:"published_at"`
	Assets      []Asset    `json:"assets"`
}

type Asset struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

var httpClient = &http.Client{Timeout: 20 * time.Second}

func get(ctx context.Context, url, token string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("无法连接 GitHub API：%w", err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusOK:
		return json.NewDecoder(resp.Body).Decode(out)
	case (resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests) &&
		resp.Header.Get("X-RateLimit-Remaining") == "0":
		if token == "" {
			return fmt.Errorf("GitHub API 已达访问上限（未配置令牌时每小时 60 次），请在设置中填写 GitHub 令牌")
		}
		return fmt.Errorf("GitHub API 已达访问上限，请稍后再试")
	case resp.StatusCode == http.StatusNotFound:
		return fmt.Errorf("GitHub 上找不到该仓库（私有仓库需要配置令牌）")
	case resp.StatusCode == http.StatusUnauthorized:
		return fmt.Errorf("GitHub 令牌无效或已过期")
	}
	return fmt.Errorf("GitHub API 返回 %d", resp.StatusCode)
}

func GetRepo(ctx context.Context, apiBase, token, fullName string) (*Repo, error) {
	var r Repo
	if err := get(ctx, strings.TrimRight(apiBase, "/")+"/repos/"+fullName, token, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// ListReleases 按发布时间倒序返回 Releases（GitHub 的默认顺序），最多 maxPages 页、每页 100 个
func ListReleases(ctx context.Context, apiBase, token, fullName string, maxPages int) ([]Release, error) {
	var all []Release
	for page := 1; page <= maxPages; page++ {
		var batch []Release
		url := fmt.Sprintf("%s/repos/%s/releases?per_page=100&page=%d", strings.TrimRight(apiBase, "/"), fullName, page)
		if err := get(ctx, url, token, &batch); err != nil {
			return nil, err
		}
		all = append(all, batch...)
		if len(batch) < 100 {
			break
		}
	}
	return all, nil
}
