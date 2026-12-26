package proxy

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"duogit/internal/domain"
)

func TestNewGiteeHTTPClient_IgnoresEnvProxy(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	t.Setenv("ALL_PROXY", "socks5://127.0.0.1:1")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("gitee-direct-ok"))
	}))
	defer srv.Close()

	client := NewGiteeHTTPClient(5 * time.Second)
	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatalf("expected direct connection ignoring env proxy, got err: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "gitee-direct-ok" {
		t.Fatalf("unexpected body: %q", string(body))
	}
}

func TestNewGitHubHTTPClient_HTTPProxy(t *testing.T) {
	var sawRequest bool
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawRequest = true
		_, _ = w.Write([]byte("via-proxy"))
	}))
	defer proxySrv.Close()

	client, err := NewGitHubHTTPClient(domain.ProxyConfig{
		Mode:    domain.ProxyHTTP,
		Address: proxySrv.URL,
	}, 5*time.Second)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}

	resp, err := client.Get("http://example.invalid/api")
	if err != nil {
		t.Fatalf("proxy request failed: %v", err)
	}
	defer resp.Body.Close()
	if !sawRequest {
		t.Fatalf("expected request to route through configured HTTP proxy")
	}
}

func TestNewGitHubHTTPClient_SOCKS5AndInvalid(t *testing.T) {
	if _, err := NewGitHubHTTPClient(domain.ProxyConfig{
		Mode:    domain.ProxySOCKS5,
		Address: "socks5://127.0.0.1:1080",
	}, 5*time.Second); err != nil {
		t.Fatalf("expected valid SOCKS5 client construction, got err: %v", err)
	}

	cases := []domain.ProxyConfig{
		{Mode: domain.ProxyHTTP, Address: ""},
		{Mode: domain.ProxyHTTP, Address: "socks5://127.0.0.1:1080"},
		{Mode: domain.ProxySOCKS5, Address: "http://127.0.0.1:7890"},
		{Mode: "bogus", Address: "http://127.0.0.1:7890"},
	}
	for _, tc := range cases {
		if _, err := NewGitHubHTTPClient(tc, 5*time.Second); !errors.Is(err, domain.ErrProxyInvalid) {
			t.Errorf("cfg %+v: expected ErrProxyInvalid, got %v", tc, err)
		}
	}
}

func TestCloneClientForDownload_StripsAuthOnCrossHostRedirect(t *testing.T) {
	var targetAuth string
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetAuth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte("asset-bytes"))
	}))
	defer target.Close()

	var sourceAuth string
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sourceAuth = r.Header.Get("Authorization")
		http.Redirect(w, r, target.URL+"/blob", http.StatusFound)
	}))
	defer source.Close()

	dl := CloneClientForDownload(NewGiteeHTTPClient(5 * time.Second))
	req, _ := http.NewRequest(http.MethodGet, source.URL+"/asset", nil)
	req.Header.Set("Authorization", "Bearer secret-token")
	resp, err := dl.Do(req)
	if err != nil {
		t.Fatalf("download failed: %v", err)
	}
	defer resp.Body.Close()

	if sourceAuth != "Bearer secret-token" {
		t.Errorf("expected Authorization on initial request, got %q", sourceAuth)
	}
	if targetAuth != "" {
		t.Errorf("expected Authorization stripped on cross-host redirect, got %q", targetAuth)
	}
}

func TestBuildGitEnvs(t *testing.T) {
	base := []string{
		"PATH=/usr/bin",
		"HTTP_PROXY=http://old:1",
		"HTTPS_PROXY=http://old:1",
		"ALL_PROXY=socks5://old:1",
		"http_proxy=http://old:1",
		"https_proxy=http://old:1",
		"all_proxy=socks5://old:1",
	}

	gtEnv, gtArgs := BuildGiteeGitEnv(base)
	for _, entry := range gtEnv {
		if strings.Contains(strings.ToLower(entry), "proxy") {
			t.Errorf("gitee env leaked proxy var: %q", entry)
		}
	}
	if len(gtArgs) != 4 || gtArgs[1] != "http.proxy=" || gtArgs[3] != "https.proxy=" {
		t.Errorf("unexpected gitee args: %v", gtArgs)
	}

	ghEnv, ghArgs, err := BuildGitHubGitEnv(base, domain.ProxyConfig{
		Mode:    domain.ProxySOCKS5,
		Address: "socks5://127.0.0.1:7891",
	})
	if err != nil {
		t.Fatalf("BuildGitHubGitEnv error: %v", err)
	}
	joined := strings.Join(ghEnv, "\n")
	if !strings.Contains(joined, "ALL_PROXY=socks5://127.0.0.1:7891") || strings.Contains(joined, "old:1") {
		t.Errorf("unexpected github env: %v", ghEnv)
	}
	if len(ghArgs) != 4 || !strings.Contains(ghArgs[1], "socks5://127.0.0.1:7891") {
		t.Errorf("unexpected github args: %v", ghArgs)
	}
}

func TestParseScutilProxyOutput(t *testing.T) {
	raw := `<dictionary> {
  ExceptionsList : <array> {
    0 : *zhihu.com
    1 : localhost
    2 : *.local
    3 : 127.*
    4 : 192.168.*
  }
  HTTPEnable : 1
  HTTPPort : 7890
  HTTPProxy : 127.0.0.1
  HTTPSEnable : 1
  HTTPSPort : 7890
  HTTPSProxy : 127.0.0.1
  ProxyAutoConfigEnable : 0
  SOCKSEnable : 1
  SOCKSPort : 7891
  SOCKSProxy : 127.0.0.1
}`
	got, ok := ParseScutilProxyOutput(raw)
	if !ok {
		t.Fatalf("expected active system proxy")
	}
	if got.HTTPProxy != "http://127.0.0.1:7890" {
		t.Errorf("HTTPProxy = %q, want http://127.0.0.1:7890", got.HTTPProxy)
	}
	if got.HTTPSProxy != "http://127.0.0.1:7890" {
		t.Errorf("HTTPSProxy = %q, want http://127.0.0.1:7890", got.HTTPSProxy)
	}
	if got.SOCKSProxy != "socks5://127.0.0.1:7891" {
		t.Errorf("SOCKSProxy = %q, want socks5://127.0.0.1:7891", got.SOCKSProxy)
	}
	for _, wantNoProxy := range []string{"localhost", "127.0.0.1", "::1", ".zhihu.com", ".local", "127.0.0.0/8", "192.168.0.0/16"} {
		if !strings.Contains(got.NoProxy, wantNoProxy) {
			t.Errorf("NoProxy %q missing %q", got.NoProxy, wantNoProxy)
		}
	}

	socksOnly := `<dictionary> {
  HTTPEnable : 0
  HTTPSEnable : 0
  SOCKSEnable : 1
  SOCKSPort : 1080
  SOCKSProxy : 127.0.0.1
}`
	gotSocks, ok := ParseScutilProxyOutput(socksOnly)
	if !ok || gotSocks.HTTPProxy != "" || gotSocks.HTTPSProxy != "" || gotSocks.SOCKSProxy != "socks5://127.0.0.1:1080" {
		t.Fatalf("unexpected socks-only parse result: ok=%v got=%+v", ok, gotSocks)
	}

	disabled := `<dictionary> {
  HTTPEnable : 0
  HTTPSEnable : 0
  SOCKSEnable : 0
}`
	if _, ok := ParseScutilProxyOutput(disabled); ok {
		t.Fatalf("expected disabled proxy to return ok=false")
	}
}

func TestNewGitHubHTTPClient_SystemProxyUsesPlatformResolverAndGiteeIgnoresIt(t *testing.T) {
	// Ensure no shell proxy env vars mask the platform resolver path.
	for _, k := range proxyEnvKeys {
		t.Setenv(k, "")
	}

	var sawProxyRequest bool
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawProxyRequest = true
		_, _ = w.Write([]byte("via-system-proxy"))
	}))
	defer proxySrv.Close()

	directSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("direct-ok"))
	}))
	defer directSrv.Close()

	orig := systemProxyResolver
	systemProxyResolver = func() (SystemProxySettings, bool) {
		return SystemProxySettings{
			HTTPProxy:  proxySrv.URL,
			HTTPSProxy: proxySrv.URL,
			NoProxy:    "localhost,127.0.0.1,::1",
		}, true
	}
	t.Cleanup(func() { systemProxyResolver = orig })

	ghClient, err := NewGitHubHTTPClient(domain.ProxyConfig{Mode: domain.ProxySystem}, 5*time.Second)
	if err != nil {
		t.Fatalf("NewGitHubHTTPClient error: %v", err)
	}
	resp, err := ghClient.Get("http://example.invalid/release-asset")
	if err != nil {
		t.Fatalf("GitHub request via system proxy failed: %v", err)
	}
	_ = resp.Body.Close()
	if !sawProxyRequest {
		t.Fatalf("expected GitHub ProxySystem request to route through platform system proxy")
	}

	// Loopback requests must bypass system proxy so local servers remain directly reachable.
	sawProxyRequest = false
	localResp, err := ghClient.Get(directSrv.URL)
	if err != nil {
		t.Fatalf("loopback request failed: %v", err)
	}
	_ = localResp.Body.Close()
	if sawProxyRequest {
		t.Fatalf("expected loopback request to bypass system proxy")
	}

	// Gitee client MUST strictly ignore platform system proxy as well.
	sawProxyRequest = false
	gtClient := NewGiteeHTTPClient(5 * time.Second)
	gtResp, err := gtClient.Get(directSrv.URL)
	if err != nil {
		t.Fatalf("Gitee direct request failed: %v", err)
	}
	_ = gtResp.Body.Close()
	if sawProxyRequest {
		t.Fatalf("expected Gitee client to strictly bypass platform system proxy")
	}
}

func TestBuildGitHubGitEnv_SystemProxyUsesPlatformResolver(t *testing.T) {
	orig := systemProxyResolver
	systemProxyResolver = func() (SystemProxySettings, bool) {
		return SystemProxySettings{
			HTTPProxy:  "http://127.0.0.1:7890",
			HTTPSProxy: "http://127.0.0.1:7890",
			NoProxy:    "localhost,127.0.0.1,::1",
		}, true
	}
	t.Cleanup(func() { systemProxyResolver = orig })

	env, args, err := BuildGitHubGitEnv([]string{"PATH=/usr/bin"}, domain.ProxyConfig{Mode: domain.ProxySystem})
	if err != nil {
		t.Fatalf("BuildGitHubGitEnv error: %v", err)
	}
	joined := strings.Join(env, "\n")
	if !strings.Contains(joined, "HTTPS_PROXY=http://127.0.0.1:7890") || !strings.Contains(joined, "NO_PROXY=localhost,127.0.0.1,::1") {
		t.Errorf("expected system proxy injected into github git env, got %v", env)
	}
	if len(args) != 4 || args[1] != "http.proxy=http://127.0.0.1:7890" {
		t.Errorf("expected git -c proxy args, got %v", args)
	}

	// Explicit env vars in baseEnv take precedence and are not overwritten.
	env2, args2, err := BuildGitHubGitEnv([]string{"HTTPS_PROXY=http://127.0.0.1:9999"}, domain.ProxyConfig{Mode: domain.ProxySystem})
	if err != nil {
		t.Fatalf("BuildGitHubGitEnv error: %v", err)
	}
	if strings.Join(env2, "\n") != "HTTPS_PROXY=http://127.0.0.1:9999" || len(args2) != 0 {
		t.Errorf("expected explicit baseEnv proxy to be preserved untouched, got env=%v args=%v", env2, args2)
	}
}

func TestGiteeProxy_IndependentHTTPAndDirectFallback(t *testing.T) {
	var sawProxy bool
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawProxy = true
		_, _ = w.Write([]byte("gitee-via-proxy"))
	}))
	defer proxySrv.Close()

	// Configured HTTP proxy routes Gitee traffic through Gitee's own proxy.
	client, err := NewGiteeHTTPClientWithProxy(domain.ProxyConfig{
		Mode:    domain.ProxyHTTP,
		Address: proxySrv.URL,
	}, 5*time.Second)
	if err != nil {
		t.Fatalf("NewGiteeHTTPClientWithProxy error: %v", err)
	}
	resp, err := client.Get("http://example.invalid/gitee-api")
	if err != nil {
		t.Fatalf("gitee proxy request failed: %v", err)
	}
	_ = resp.Body.Close()
	if !sawProxy {
		t.Fatalf("expected Gitee request to route through configured Gitee HTTP proxy")
	}

	// Empty mode defaults to ProxyNone (direct), stripping env proxy in Git env.
	gtEnv, gtArgs, err := BuildGiteeGitEnvWithProxy([]string{"HTTPS_PROXY=http://127.0.0.1:1"}, domain.ProxyConfig{})
	if err != nil {
		t.Fatalf("BuildGiteeGitEnvWithProxy direct error: %v", err)
	}
	if strings.Contains(strings.Join(gtEnv, "\n"), "127.0.0.1:1") || len(gtArgs) != 4 || gtArgs[1] != "http.proxy=" {
		t.Fatalf("expected empty Gitee proxy mode to default to direct, got env=%v args=%v", gtEnv, gtArgs)
	}

	// Configured HTTP proxy injects Gitee Git proxy env and args.
	gtEnv2, gtArgs2, err := BuildGiteeGitEnvWithProxy([]string{"PATH=/usr/bin"}, domain.ProxyConfig{
		Mode:    domain.ProxyHTTP,
		Address: "http://127.0.0.1:7890",
	})
	if err != nil {
		t.Fatalf("BuildGiteeGitEnvWithProxy http error: %v", err)
	}
	if !strings.Contains(strings.Join(gtEnv2, "\n"), "HTTPS_PROXY=http://127.0.0.1:7890") || len(gtArgs2) != 4 || gtArgs2[1] != "http.proxy=http://127.0.0.1:7890" {
		t.Fatalf("expected Gitee HTTP proxy in git env/args, got env=%v args=%v", gtEnv2, gtArgs2)
	}
}

func TestParseWindowsProxySettings(t *testing.T) {
	// Single host:port format sets both HTTP and HTTPS proxies.
	single, ok := ParseWindowsProxySettings("127.0.0.1:7890", "<local>;*.internal.corp;192.168.*")
	if !ok {
		t.Fatalf("expected active proxy for single host:port")
	}
	if single.HTTPProxy != "http://127.0.0.1:7890" || single.HTTPSProxy != "http://127.0.0.1:7890" || single.SOCKSProxy != "" {
		t.Fatalf("unexpected single parse result: %+v", single)
	}
	if strings.Contains(single.NoProxy, "<local>") {
		t.Errorf("expected <local> stripped from NoProxy, got %q", single.NoProxy)
	}
	for _, want := range []string{"localhost", "127.0.0.1", "::1", ".internal.corp", "192.168.0.0/16"} {
		if !strings.Contains(single.NoProxy, want) {
			t.Errorf("NoProxy %q missing %q", single.NoProxy, want)
		}
	}

	// Single scheme-prefixed http:// URL.
	httpURL, ok := ParseWindowsProxySettings("http://127.0.0.1:8080", "")
	if !ok || httpURL.HTTPProxy != "http://127.0.0.1:8080" || httpURL.HTTPSProxy != "http://127.0.0.1:8080" {
		t.Fatalf("unexpected http URL parse result: ok=%v got=%+v", ok, httpURL)
	}

	// Single socks address sets SOCKSProxy only.
	socksOnly, ok := ParseWindowsProxySettings("socks5://127.0.0.1:1080", "")
	if !ok || socksOnly.SOCKSProxy != "socks5://127.0.0.1:1080" || socksOnly.HTTPProxy != "" || socksOnly.HTTPSProxy != "" {
		t.Fatalf("unexpected socks parse result: ok=%v got=%+v", ok, socksOnly)
	}

	// Per-protocol format.
	perProto, ok := ParseWindowsProxySettings("http=127.0.0.1:7890;https=127.0.0.1:7891;socks=127.0.0.1:7892", "localhost;*.local")
	if !ok {
		t.Fatalf("expected active proxy for per-protocol format")
	}
	if perProto.HTTPProxy != "http://127.0.0.1:7890" || perProto.HTTPSProxy != "http://127.0.0.1:7891" || perProto.SOCKSProxy != "socks5://127.0.0.1:7892" {
		t.Fatalf("unexpected per-protocol parse result: %+v", perProto)
	}
	if !strings.Contains(perProto.NoProxy, ".local") {
		t.Errorf("NoProxy %q missing .local", perProto.NoProxy)
	}

	// Empty server disables proxy.
	if _, ok := ParseWindowsProxySettings("   ", "<local>"); ok {
		t.Fatalf("expected empty ProxyServer to return ok=false")
	}
	if _, ok := ParseWindowsProxySettings("ftp=127.0.0.1:2121", ""); ok {
		t.Fatalf("expected unsupported-only protocol to return ok=false")
	}
}
