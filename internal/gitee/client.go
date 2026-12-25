package gitee

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"duogit/internal/domain"
)

const defaultBaseURL = "https://gitee.com/api/v5"

// Client is a Gitee Open API v5 client using an injected *http.Client
// (which must have Proxy: nil in production).
type Client struct {
	baseURL      string
	token        string
	httpClient   *http.Client
	uploadClient *http.Client
}

// NewClient creates a Gitee API client. If baseURL is empty, https://gitee.com/api/v5 is used.
func NewClient(baseURL, token string, httpClient *http.Client) *Client {
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	baseURL = strings.TrimRight(baseURL, "/")
	if httpClient == nil {
		tr := http.DefaultTransport.(*http.Transport).Clone()
		tr.Proxy = nil
		httpClient = &http.Client{Transport: tr, Timeout: 30 * time.Second}
	}
	uploadClient := &http.Client{
		Transport: httpClient.Transport,
		Timeout:   0,
	}
	return &Client{
		baseURL:      baseURL,
		token:        strings.TrimSpace(token),
		httpClient:   httpClient,
		uploadClient: uploadClient,
	}
}

func (c *Client) newRequest(ctx context.Context, method, rawURL string, body io.Reader, contentType string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "DuoGit/1.0")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	// Never place the token in URL query strings so it cannot leak into logs or errors.
	if c.token != "" {
		req.Header.Set("Authorization", "token "+c.token)
	}
	return req, nil
}

func (c *Client) doJSON(ctx context.Context, method, rawURL string, payload any, out any) (http.Header, error) {
	var body io.Reader
	contentType := ""
	if payload != nil {
		buf, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("marshal gitee request: %w", err)
		}
		body = bytes.NewReader(buf)
		contentType = "application/json;charset=UTF-8"
	}

	req, err := c.newRequest(ctx, method, rawURL, body, contentType)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gitee request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.Header, mapHTTPError(resp)
	}
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return resp.Header, fmt.Errorf("decode gitee response: %w", err)
		}
	}
	return resp.Header, nil
}

func mapHTTPError(resp *http.Response) error {
	bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	var apiErr struct {
		Message string `json:"message"`
		Error   struct {
			Base []string `json:"base"`
		} `json:"error"`
	}
	_ = json.Unmarshal(bodyBytes, &apiErr)
	msg := strings.TrimSpace(apiErr.Message)
	if msg == "" && len(apiErr.Error.Base) > 0 {
		parts := make([]string, 0, len(apiErr.Error.Base))
		for _, p := range apiErr.Error.Base {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				parts = append(parts, trimmed)
			}
		}
		msg = strings.Join(parts, "；")
	}
	if msg == "" {
		msg = strings.TrimSpace(string(bodyBytes))
	}
	if msg == "" {
		msg = http.StatusText(resp.StatusCode)
	}

	switch resp.StatusCode {
	case http.StatusUnauthorized:
		return domain.NewAppError("gitee_unauthorized",
			fmt.Sprintf("Gitee 鉴权失败 (401): %s", msg),
			"Gitee 私人令牌无效或已过期，请在设置中更新并重新校验。",
			resp.StatusCode, domain.ErrUnauthorized)
	case http.StatusForbidden:
		return domain.NewAppError("gitee_forbidden",
			fmt.Sprintf("Gitee 权限不足 (403): %s", msg),
			"请确认 Gitee 私人令牌已勾选 projects / user_info 权限。",
			resp.StatusCode, domain.ErrForbidden)
	case http.StatusNotFound:
		return domain.NewAppError("gitee_not_found",
			fmt.Sprintf("Gitee 资源不存在 (404): %s", msg),
			"请检查仓库路径是否正确或当前账号是否有权限访问。",
			resp.StatusCode, domain.ErrNotFound)
	case http.StatusUnprocessableEntity:
		return domain.NewAppError("gitee_validation_failed",
			fmt.Sprintf("Gitee 参数校验失败 (422): %s", msg),
			"请检查仓库名/路径、Release 必填字段或 Tag 是否已存在。",
			resp.StatusCode, domain.ErrValidationFailed)
	case http.StatusTooManyRequests:
		return domain.NewAppError("gitee_rate_limited",
			fmt.Sprintf("Gitee API 触发限流 (429): %s", msg),
			"写入或查询过于频繁，请稍后重试。",
			resp.StatusCode, domain.ErrRateLimited)
	default:
		return domain.NewAppError("gitee_api_error",
			fmt.Sprintf("Gitee API 错误 (%d): %s", resp.StatusCode, msg),
			"请检查 Gitee 直连网络或稍后重试。",
			resp.StatusCode, nil)
	}
}

// parseTotalPage reads Gitee's total_page / Total-Page / X-Total-Pages headers.
// Returns 0 when absent or unparseable (caller uses len(items) < perPage fallback).
func parseTotalPage(h http.Header) int {
	for _, key := range []string{"total_page", "Total-Page", "X-Total-Pages"} {
		if raw := strings.TrimSpace(h.Get(key)); raw != "" {
			if n, err := strconv.Atoi(raw); err == nil && n > 0 {
				return n
			}
		}
	}
	return 0
}
