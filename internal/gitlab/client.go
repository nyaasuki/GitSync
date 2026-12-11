// Package gitlab 是 GitLab REST API v4 的最小客户端：查版本、确保目标项目存在。
package gitlab

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"syscall"
	"time"
)

type Client struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

func New(baseURL, token string) *Client {
	return &Client{BaseURL: strings.TrimRight(baseURL, "/"), Token: token, HTTP: &http.Client{Timeout: 20 * time.Second}}
}

type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("GitLab：%s（HTTP %d）", e.Message, e.Status)
}

func IsNotFound(err error) bool {
	var ae *APIError
	return errors.As(err, &ae) && ae.Status == http.StatusNotFound
}

func (c *Client) do(ctx context.Context, method, p string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+"/api/v4"+p, rd)
	if err != nil {
		return err
	}
	if c.Token != "" {
		req.Header.Set("PRIVATE-TOKEN", c.Token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return friendly(err, req.URL.Host)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusUnauthorized {
		return &APIError{Status: 401, Message: "令牌无效或已过期"}
	}
	if resp.StatusCode == http.StatusForbidden {
		return &APIError{Status: 403, Message: "令牌权限不足（需要 api 权限）"}
	}
	if resp.StatusCode >= 300 {
		var e struct {
			Message any    `json:"message"`
			Error   string `json:"error"`
		}
		json.Unmarshal(data, &e)
		msg := e.Error
		if e.Message != nil {
			msg = fmt.Sprint(e.Message)
		}
		if msg == "" {
			msg = http.StatusText(resp.StatusCode)
		}
		return &APIError{Status: resp.StatusCode, Message: msg}
	}
	if out != nil {
		return json.Unmarshal(data, out)
	}
	return nil
}

// friendly 把底层网络错误翻译成用户看得懂的中文
func friendly(err error, host string) error {
	var dnsErr *net.DNSError
	var certErr *tls.CertificateVerificationError
	var netErr net.Error
	switch {
	case errors.As(err, &dnsErr):
		return fmt.Errorf("找不到主机 %s，请检查地址", host)
	case errors.As(err, &certErr):
		return fmt.Errorf("%s 的 HTTPS 证书校验失败", host)
	case errors.Is(err, syscall.ECONNREFUSED) || strings.Contains(err.Error(), "refused"):
		return fmt.Errorf("%s 拒绝连接，请确认端口和服务是否正常", host)
	case errors.As(err, &netErr) && netErr.Timeout():
		return fmt.Errorf("连接 %s 超时", host)
	}
	return fmt.Errorf("无法连接 %s：%v", host, err)
}

func (c *Client) Version(ctx context.Context) (string, error) {
	var v struct {
		Version string `json:"version"`
	}
	err := c.do(ctx, http.MethodGet, "/version", nil, &v)
	return v.Version, err
}

// EnsureProject 确保 group/.../name 项目存在，不存在则在已有分组下创建私有项目。
// 分组本身不会自动创建，避免拼写错误时在 GitLab 上产生一堆垃圾分组。
func (c *Client) EnsureProject(ctx context.Context, fullPath string) (created bool, err error) {
	err = c.do(ctx, http.MethodGet, "/projects/"+url.PathEscape(fullPath), nil, nil)
	if err == nil {
		return false, nil
	}
	if !IsNotFound(err) {
		return false, err
	}
	ns, name := path.Dir(fullPath), path.Base(fullPath)
	var namespace struct {
		ID int `json:"id"`
	}
	if err := c.do(ctx, http.MethodGet, "/namespaces/"+url.PathEscape(ns), nil, &namespace); err != nil {
		if IsNotFound(err) {
			return false, fmt.Errorf("GitLab 分组 %q 不存在，请先在 GitLab 上创建", ns)
		}
		return false, err
	}
	err = c.do(ctx, http.MethodPost, "/projects", map[string]any{
		"name":         name,
		"path":         name,
		"namespace_id": namespace.ID,
		"visibility":   "private",
		"description":  "由 GitSync 从 GitHub 镜像",
	}, nil)
	return err == nil, err
}

type ReleaseLink struct {
	Name     string `json:"name"`
	URL      string `json:"url"`
	LinkType string `json:"link_type"` // other | runbook | image | package
}

type ReleaseInput struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// ReleasedAt 为 ISO 8601；早于当前时间时 GitLab 会标记为「历史发布」
	ReleasedAt string `json:"released_at,omitempty"`
	Assets     struct {
		Links []ReleaseLink `json:"links"`
	} `json:"assets"`
}

// IsConflict：同名 Release 已存在
func IsConflict(err error) bool {
	var ae *APIError
	return errors.As(err, &ae) && ae.Status == http.StatusConflict
}

// CreateRelease 在已存在的标签上创建 Release；不传 ref，标签不存在时 GitLab 会报错而不是自己建标签
func (c *Client) CreateRelease(ctx context.Context, project string, in ReleaseInput) error {
	return c.do(ctx, http.MethodPost, "/projects/"+url.PathEscape(project)+"/releases", in, nil)
}

func isForbidden(err error) bool {
	var ae *APIError
	return errors.As(err, &ae) && ae.Status == http.StatusForbidden
}

// DeleteRelease 只删除 Release，不删除标签；不存在时视为成功。
//
// GitLab 删除接口先按 Release 对象鉴权，Release 不存在时返回的是 403 而不是 404，
// 直接上报会被误认为「令牌权限不足」。所以遇到 403 时再确认一次：确实不存在才算成功，
// 存在或无法确认时仍返回原来的 403。
func (c *Client) DeleteRelease(ctx context.Context, project, tag string) error {
	err := c.do(ctx, http.MethodDelete, "/projects/"+url.PathEscape(project)+"/releases/"+url.PathEscape(tag), nil, nil)
	if IsNotFound(err) {
		return nil
	}
	if isForbidden(err) {
		if rel, checkErr := c.FindRelease(ctx, project, tag); checkErr == nil && rel == nil {
			return nil
		}
	}
	return err
}

type Release struct {
	TagName     string `json:"tag_name"`
	Description string `json:"description"`
}

// FindRelease 查询项目里该标签的 Release，不存在时返回 nil, nil。项目本身不存在时返回错误。
func (c *Client) FindRelease(ctx context.Context, project, tag string) (*Release, error) {
	base := "/projects/" + url.PathEscape(project) + "/releases"
	var rel Release
	err := c.do(ctx, http.MethodGet, base+"/"+url.PathEscape(tag), nil, &rel)
	switch {
	case err == nil:
		return &rel, nil
	case IsNotFound(err):
		var ae *APIError
		errors.As(err, &ae)
		if strings.Contains(strings.ToLower(ae.Message), "project") {
			return nil, err // 404 Project Not Found
		}
		return nil, nil
	case !isForbidden(err):
		return nil, err
	}
	// 部分 GitLab 版本查询单个不存在的 Release 也返回 403，改为翻列表确认
	for page := 1; page <= 50; page++ {
		var list []Release
		if err := c.do(ctx, http.MethodGet, fmt.Sprintf("%s?per_page=100&page=%d", base, page), nil, &list); err != nil {
			return nil, err
		}
		for i := range list {
			if list[i].TagName == tag {
				return &list[i], nil
			}
		}
		if len(list) < 100 {
			return nil, nil
		}
	}
	return nil, errors.New("Release 数量过多，无法确认是否存在")
}
