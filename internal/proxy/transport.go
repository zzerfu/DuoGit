package proxy

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"duogit/internal/domain"
	xproxy "golang.org/x/net/proxy"
)

// NewHTTPClient constructs an isolated *http.Client honoring the configured
// direct, system, HTTP, or SOCKS5 proxy mode.
func NewHTTPClient(cfg domain.ProxyConfig, timeout time.Duration) (*http.Client, error) {
	transport := newBaseTransport()

	switch cfg.Mode {
	case domain.ProxySystem:
		if hasProxyEnv(os.Environ()) {
			transport.Proxy = http.ProxyFromEnvironment
		} else if sys, ok := systemProxyResolver(); ok {
			if err := applySystemProxyToTransport(transport, sys); err != nil {
				return nil, err
			}
		} else {
			transport.Proxy = http.ProxyFromEnvironment
		}
	case "", domain.ProxyNone:
		transport.Proxy = nil
	case domain.ProxyHTTP:
		u, err := parseProxyURL(cfg.Address, "http", "https")
		if err != nil {
			return nil, err
		}
		if cfg.Username != "" && u.User == nil {
			u.User = url.User(cfg.Username)
		}
		transport.Proxy = http.ProxyURL(u)
	case domain.ProxySOCKS5:
		u, err := parseProxyURL(cfg.Address, "socks5", "socks5h")
		if err != nil {
			return nil, err
		}
		var auth *xproxy.Auth
		if u.User != nil {
			pwd, _ := u.User.Password()
			auth = &xproxy.Auth{
				User:     u.User.Username(),
				Password: pwd,
			}
		} else if cfg.Username != "" {
			auth = &xproxy.Auth{User: cfg.Username}
		}

		dialer, err := xproxy.SOCKS5("tcp", u.Host, auth, &net.Dialer{
			Timeout:   15 * time.Second,
			KeepAlive: 30 * time.Second,
		})
		if err != nil {
			return nil, domain.NewAppError(
				"proxy_invalid",
				"SOCKS5 代理初始化失败",
				"请检查 SOCKS5 代理地址（例如 socks5://127.0.0.1:1080）及认证信息。",
				0,
				fmt.Errorf("%w: %v", domain.ErrProxyInvalid, err),
			)
		}

		transport.Proxy = nil
		if cd, ok := dialer.(xproxy.ContextDialer); ok {
			transport.DialContext = cd.DialContext
		} else {
			transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
				type result struct {
					conn net.Conn
					err  error
				}
				ch := make(chan result, 1)
				go func() {
					c, e := dialer.Dial(network, addr)
					ch <- result{conn: c, err: e}
				}()
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case res := <-ch:
					return res.conn, res.err
				}
			}
		}
	default:
		return nil, domain.NewAppError(
			"proxy_invalid",
			fmt.Sprintf("不支持的代理模式: %s", cfg.Mode),
			"请选择直连、跟随系统代理、HTTP 代理或 SOCKS5 代理。",
			0,
			domain.ErrProxyInvalid,
		)
	}

	return &http.Client{
		Transport: transport,
		Timeout:   timeout,
	}, nil
}

// NewGitHubHTTPClient constructs an isolated *http.Client for GitHub API calls
// (empty mode defaults to ProxySystem).
func NewGitHubHTTPClient(cfg domain.ProxyConfig, timeout time.Duration) (*http.Client, error) {
	if cfg.Mode == "" {
		cfg.Mode = domain.ProxySystem
	}
	return NewHTTPClient(cfg, timeout)
}

// NewGiteeHTTPClientWithProxy constructs an isolated *http.Client for Gitee API calls
// honoring Gitee's own proxy configuration (empty mode defaults to ProxyNone / direct).
func NewGiteeHTTPClientWithProxy(cfg domain.ProxyConfig, timeout time.Duration) (*http.Client, error) {
	if cfg.Mode == "" {
		cfg.Mode = domain.ProxyNone
	}
	return NewHTTPClient(cfg, timeout)
}

// NewGiteeHTTPClient constructs a direct (Proxy: nil) *http.Client for Gitee API calls.
func NewGiteeHTTPClient(timeout time.Duration) *http.Client {
	client, _ := NewGiteeHTTPClientWithProxy(domain.ProxyConfig{Mode: domain.ProxyNone}, timeout)
	return client
}

// CloneClientForDownload clones an *http.Client reusing its Transport, removes the
// overall request timeout for streaming downloads, and strips Authorization headers
// whenever a redirect crosses hosts (e.g., GitHub asset redirect to objects.githubusercontent.com).
func CloneClientForDownload(client *http.Client) *http.Client {
	var tr http.RoundTripper
	if client != nil {
		tr = client.Transport
	}
	return &http.Client{
		Transport: tr,
		Timeout:   0,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return fmt.Errorf("stopped after 10 redirects")
			}
			if len(via) > 0 && !strings.EqualFold(req.URL.Host, via[0].URL.Host) {
				req.Header.Del("Authorization")
			}
			return nil
		},
	}
}

func newBaseTransport() *http.Transport {
	return &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   15 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          32,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
}

func applySystemProxyToTransport(transport *http.Transport, sys SystemProxySettings) error {
	if sys.HTTPProxy != "" || sys.HTTPSProxy != "" {
		httpProxyRaw := sys.HTTPProxy
		httpsProxyRaw := sys.HTTPSProxy
		if httpsProxyRaw == "" {
			httpsProxyRaw = httpProxyRaw
		}
		if httpProxyRaw == "" {
			httpProxyRaw = httpsProxyRaw
		}
		httpURL, err := parseProxyURL(httpProxyRaw, "http", "https")
		if err != nil {
			return err
		}
		httpsURL, err := parseProxyURL(httpsProxyRaw, "http", "https")
		if err != nil {
			return err
		}
		transport.Proxy = func(req *http.Request) (*url.URL, error) {
			if req == nil || req.URL == nil {
				return nil, nil
			}
			if shouldBypassProxy(req.URL.Hostname(), sys.NoProxy) {
				return nil, nil
			}
			if strings.EqualFold(req.URL.Scheme, "https") {
				return httpsURL, nil
			}
			return httpURL, nil
		}
		return nil
	}

	if sys.SOCKSProxy != "" {
		u, err := parseProxyURL(sys.SOCKSProxy, "socks5", "socks5h")
		if err != nil {
			return err
		}
		var auth *xproxy.Auth
		if u.User != nil {
			pwd, _ := u.User.Password()
			auth = &xproxy.Auth{
				User:     u.User.Username(),
				Password: pwd,
			}
		}
		baseDialer := &net.Dialer{
			Timeout:   15 * time.Second,
			KeepAlive: 30 * time.Second,
		}
		dialer, err := xproxy.SOCKS5("tcp", u.Host, auth, baseDialer)
		if err != nil {
			return domain.NewAppError(
				"proxy_invalid",
				"系统 SOCKS5 代理初始化失败",
				"请检查系统网络代理中的 SOCKS5 地址与端口配置。",
				0,
				fmt.Errorf("%w: %v", domain.ErrProxyInvalid, err),
			)
		}
		transport.Proxy = nil
		transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			if isLoopbackAddr(addr) {
				return baseDialer.DialContext(ctx, network, addr)
			}
			if cd, ok := dialer.(xproxy.ContextDialer); ok {
				return cd.DialContext(ctx, network, addr)
			}
			type result struct {
				conn net.Conn
				err  error
			}
			ch := make(chan result, 1)
			go func() {
				c, e := dialer.Dial(network, addr)
				ch <- result{conn: c, err: e}
			}()
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case res := <-ch:
				return res.conn, res.err
			}
		}
	}
	return nil
}

func parseProxyURL(raw string, allowedSchemes ...string) (*url.URL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, domain.NewAppError(
			"proxy_invalid",
			"代理地址不能为空",
			"请填写完整的代理地址，例如 http://127.0.0.1:7890 或 socks5://127.0.0.1:1080。",
			0,
			domain.ErrProxyInvalid,
		)
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" {
		return nil, domain.NewAppError(
			"proxy_invalid",
			fmt.Sprintf("代理地址格式错误: %s", trimmed),
			"请填写包含协议与端口的完整地址，例如 http://127.0.0.1:7890。",
			0,
			fmt.Errorf("%w: %v", domain.ErrProxyInvalid, err),
		)
	}
	scheme := strings.ToLower(u.Scheme)
	valid := false
	for _, s := range allowedSchemes {
		if scheme == s {
			valid = true
			break
		}
	}
	if !valid {
		return nil, domain.NewAppError(
			"proxy_invalid",
			fmt.Sprintf("代理协议 %q 与所选模式不匹配", u.Scheme),
			fmt.Sprintf("当前模式仅支持协议: %s。", strings.Join(allowedSchemes, ", ")),
			0,
			domain.ErrProxyInvalid,
		)
	}
	return u, nil
}
