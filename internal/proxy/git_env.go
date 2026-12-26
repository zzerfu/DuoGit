package proxy

import (
	"fmt"
	"strings"

	"duogit/internal/domain"
)

var proxyEnvKeys = []string{
	"HTTP_PROXY",
	"HTTPS_PROXY",
	"ALL_PROXY",
	"http_proxy",
	"https_proxy",
	"all_proxy",
}

// BuildGitEnv builds isolated environment variables and git -c arguments
// for a remote Git operation using the given proxy configuration.
func BuildGitEnv(baseEnv []string, cfg domain.ProxyConfig) (env []string, extraArgs []string, err error) {
	switch cfg.Mode {
	case domain.ProxySystem:
		if hasProxyEnv(baseEnv) {
			return append([]string(nil), baseEnv...), nil, nil
		}
		if sys, ok := systemProxyResolver(); ok {
			return buildGitEnvFromSystemProxy(baseEnv, sys), buildGitArgsFromSystemProxy(sys), nil
		}
		return append([]string(nil), baseEnv...), nil, nil
	case "", domain.ProxyNone:
		return stripEnvKeys(baseEnv, proxyEnvKeys), []string{"-c", "http.proxy=", "-c", "https.proxy="}, nil
	case domain.ProxyHTTP:
		u, parseErr := parseProxyURL(cfg.Address, "http", "https")
		if parseErr != nil {
			return nil, nil, parseErr
		}
		addr := u.String()
		clean := stripEnvKeys(baseEnv, proxyEnvKeys)
		clean = append(clean,
			"HTTP_PROXY="+addr,
			"HTTPS_PROXY="+addr,
			"http_proxy="+addr,
			"https_proxy="+addr,
		)
		return clean, []string{"-c", "http.proxy=" + addr, "-c", "https.proxy=" + addr}, nil
	case domain.ProxySOCKS5:
		u, parseErr := parseProxyURL(cfg.Address, "socks5", "socks5h")
		if parseErr != nil {
			return nil, nil, parseErr
		}
		addr := u.String()
		clean := stripEnvKeys(baseEnv, proxyEnvKeys)
		clean = append(clean,
			"ALL_PROXY="+addr,
			"all_proxy="+addr,
		)
		return clean, []string{"-c", "http.proxy=" + addr, "-c", "https.proxy=" + addr}, nil
	default:
		return nil, nil, domain.NewAppError(
			"proxy_invalid",
			fmt.Sprintf("不支持的代理模式: %s", cfg.Mode),
			"请选择直连、跟随系统代理、HTTP 代理或 SOCKS5 代理。",
			0,
			domain.ErrProxyInvalid,
		)
	}
}

// BuildGitHubGitEnv builds isolated environment variables and git -c arguments
// for fetching/cloning from GitHub (empty mode defaults to ProxySystem).
func BuildGitHubGitEnv(baseEnv []string, cfg domain.ProxyConfig) (env []string, extraArgs []string, err error) {
	if cfg.Mode == "" {
		cfg.Mode = domain.ProxySystem
	}
	return BuildGitEnv(baseEnv, cfg)
}

// BuildGiteeGitEnvWithProxy builds isolated environment variables and git -c arguments
// for pushing to Gitee (empty mode defaults to ProxyNone / direct).
func BuildGiteeGitEnvWithProxy(baseEnv []string, cfg domain.ProxyConfig) (env []string, extraArgs []string, err error) {
	if cfg.Mode == "" {
		cfg.Mode = domain.ProxyNone
	}
	return BuildGitEnv(baseEnv, cfg)
}

// BuildGiteeGitEnv explicitly strips all proxy environment variables (upper and lower case)
// and appends empty git proxy config flags so Gitee pushes bypass proxies.
func BuildGiteeGitEnv(baseEnv []string) (env []string, extraArgs []string) {
	env, args, _ := BuildGiteeGitEnvWithProxy(baseEnv, domain.ProxyConfig{Mode: domain.ProxyNone})
	return env, args
}

func stripEnvKeys(base []string, keys []string) []string {
	drop := make(map[string]struct{}, len(keys))
	for _, k := range keys {
		drop[k] = struct{}{}
	}
	out := make([]string, 0, len(base))
	for _, entry := range base {
		name, _, ok := strings.Cut(entry, "=")
		if !ok {
			out = append(out, entry)
			continue
		}
		if _, shouldDrop := drop[name]; shouldDrop {
			continue
		}
		out = append(out, entry)
	}
	return out
}

func buildGitEnvFromSystemProxy(baseEnv []string, sys SystemProxySettings) []string {
	clean := stripEnvKeys(baseEnv, proxyEnvKeys)
	if sys.HTTPSProxy != "" || sys.HTTPProxy != "" {
		httpAddr := sys.HTTPProxy
		if httpAddr == "" {
			httpAddr = sys.HTTPSProxy
		}
		httpsAddr := sys.HTTPSProxy
		if httpsAddr == "" {
			httpsAddr = sys.HTTPProxy
		}
		clean = append(clean,
			"HTTP_PROXY="+httpAddr,
			"HTTPS_PROXY="+httpsAddr,
			"http_proxy="+httpAddr,
			"https_proxy="+httpsAddr,
		)
	} else if sys.SOCKSProxy != "" {
		clean = append(clean,
			"ALL_PROXY="+sys.SOCKSProxy,
			"all_proxy="+sys.SOCKSProxy,
		)
	}
	if sys.NoProxy != "" {
		clean = stripEnvKeys(clean, []string{"NO_PROXY", "no_proxy"})
		clean = append(clean,
			"NO_PROXY="+sys.NoProxy,
			"no_proxy="+sys.NoProxy,
		)
	}
	return clean
}

func buildGitArgsFromSystemProxy(sys SystemProxySettings) []string {
	if sys.HTTPSProxy != "" || sys.HTTPProxy != "" {
		preferred := sys.HTTPSProxy
		if preferred == "" {
			preferred = sys.HTTPProxy
		}
		return []string{"-c", "http.proxy=" + preferred, "-c", "https.proxy=" + preferred}
	}
	if sys.SOCKSProxy != "" {
		return []string{"-c", "http.proxy=" + sys.SOCKSProxy, "-c", "https.proxy=" + sys.SOCKSProxy}
	}
	return nil
}
