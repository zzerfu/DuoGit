package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"duogit/internal/domain"
	"duogit/internal/proxy"
)

const defaultBaseURL = "https://api.github.com"

// Client is a GitHub REST API v3 client using an injected *http.Client.
type Client struct {
	baseURL        string
	token          string
	httpClient     *http.Client
	downloadClient *http.Client
}

// NewClient creates a GitHub API client. If baseURL is empty, https://api.github.com is used.
func NewClient(baseURL, token string, httpClient *http.Client) *Client {
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	baseURL = strings.TrimRight(baseURL, "/")
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 30 * time.Second}
	}
	return &Client{
		baseURL:        baseURL,
		token:          strings.TrimSpace(token),
		httpClient:     httpClient,
		downloadClient: proxy.CloneClientForDownload(httpClient),
	}
}

func (c *Client) newRequest(ctx context.Context, method, rawURL string, accept string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, nil)
	if err != nil {
		return nil, err
	}
	if accept == "" {
		accept = "application/vnd.github+json"
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "DuoGit/1.0")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	return req, nil
}

func (c *Client) doJSON(ctx context.Context, method, rawURL string, out any) (http.Header, error) {
	return c.doJSONWithBody(ctx, method, rawURL, nil, out)
}

func (c *Client) doJSONWithBody(ctx context.Context, method, rawURL string, payload any, out any) (http.Header, error) {
	var body io.Reader
	if payload != nil {
		buf, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("marshal github request: %w", err)
		}
		body = bytes.NewReader(buf)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "DuoGit/1.0")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json;charset=UTF-8")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("github request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.Header, mapHTTPError(resp)
	}
	if out != nil && resp.StatusCode != http.StatusNoContent {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return resp.Header, fmt.Errorf("decode github response: %w", err)
		}
	}
	return resp.Header, nil
}

func mapHTTPError(resp *http.Response) error {
	bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	var apiErr struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(bodyBytes, &apiErr)
	msg := strings.TrimSpace(apiErr.Message)
	if msg == "" {
		msg = http.StatusText(resp.StatusCode)
	}

	switch resp.StatusCode {
	case http.StatusUnauthorized:
		return domain.NewAppError("github_unauthorized",
			fmt.Sprintf("GitHub 鉴权失败 (401): %s", msg),
			"GitHub PAT 无效或已过期，请在设置中更新并重新校验。",
			resp.StatusCode, domain.ErrUnauthorized)
	case http.StatusForbidden:
		if resp.Header.Get("X-RateLimit-Remaining") == "0" || strings.Contains(strings.ToLower(msg), "rate limit") {
			return domain.NewAppError("github_rate_limited",
				fmt.Sprintf("GitHub API 触发限流 (403): %s", msg),
				"GitHub 请求次数已达上限，请稍后重试。",
				resp.StatusCode, domain.ErrRateLimited)
		}
		return domain.NewAppError("github_forbidden",
			fmt.Sprintf("GitHub 权限不足 (403): %s", msg),
			"请确认 PAT 已勾选 repo 权限（Fine-grained PAT 需授予目标仓库只读权限）。",
			resp.StatusCode, domain.ErrForbidden)
	case http.StatusNotFound:
		return domain.NewAppError("github_not_found",
			fmt.Sprintf("GitHub 资源不存在 (404): %s", msg),
			"请检查仓库路径是否存在或当前 Token 是否有权访问私有仓库。",
			resp.StatusCode, domain.ErrNotFound)
	case http.StatusUnprocessableEntity:
		return domain.NewAppError("github_validation_failed",
			fmt.Sprintf("GitHub 请求参数校验失败 (422): %s", msg),
			"请检查请求参数是否合法。",
			resp.StatusCode, domain.ErrValidationFailed)
	case http.StatusTooManyRequests:
		return domain.NewAppError("github_rate_limited",
			fmt.Sprintf("GitHub API 限流 (429): %s", msg),
			"请求过于频繁，请稍后重试。",
			resp.StatusCode, domain.ErrRateLimited)
	default:
		return domain.NewAppError("github_api_error",
			fmt.Sprintf("GitHub API 错误 (%d): %s", resp.StatusCode, msg),
			"请检查代理连通性或稍后重试。",
			resp.StatusCode, nil)
	}
}

// parseNextLink extracts the RFC 5988 rel="next" URL from a GitHub Link header.
func parseNextLink(header string) string {
	if header == "" {
		return ""
	}
	parts := strings.Split(header, ",")
	for _, part := range parts {
		segments := strings.Split(strings.TrimSpace(part), ";")
		if len(segments) < 2 {
			continue
		}
		rawURL := strings.TrimSpace(segments[0])
		if !strings.HasPrefix(rawURL, "<") || !strings.HasSuffix(rawURL, ">") {
			continue
		}
		for _, seg := range segments[1:] {
			if strings.TrimSpace(seg) == `rel="next"` {
				return strings.TrimSuffix(strings.TrimPrefix(rawURL, "<"), ">")
			}
		}
	}
	return ""
}
