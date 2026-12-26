package proxy

import (
	"net"
	"net/url"
	"strings"
)

// SystemProxySettings holds normalized OS-level proxy settings (such as macOS scutil --proxy).
type SystemProxySettings struct {
	HTTPProxy  string
	HTTPSProxy string
	SOCKSProxy string
	NoProxy    string
}

// Active reports whether at least one system proxy endpoint is configured.
func (s SystemProxySettings) Active() bool {
	return s.HTTPProxy != "" || s.HTTPSProxy != "" || s.SOCKSProxy != ""
}

// systemProxyResolver is a package-level hook overridden in tests.
var systemProxyResolver = resolvePlatformSystemProxy

// ParseScutilProxyOutput parses the text output of macOS `scutil --proxy` into
// normalized proxy URLs and a Go-compatible NoProxy list.
func ParseScutilProxyOutput(raw string) (SystemProxySettings, bool) {
	values := make(map[string]string)
	var exceptions []string
	inExceptions := false

	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if inExceptions {
			if trimmed == "}" {
				inExceptions = false
				continue
			}
			if _, val, ok := strings.Cut(trimmed, ":"); ok {
				if v := strings.TrimSpace(val); v != "" {
					exceptions = append(exceptions, v)
				}
			}
			continue
		}
		if strings.HasPrefix(trimmed, "ExceptionsList") && strings.Contains(trimmed, "{") {
			inExceptions = true
			continue
		}
		key, val, ok := strings.Cut(trimmed, ":")
		if !ok {
			continue
		}
		k := strings.TrimSpace(key)
		v := strings.TrimSpace(val)
		if k != "" && !strings.HasPrefix(v, "<") {
			values[k] = v
		}
	}

	var out SystemProxySettings
	if values["HTTPEnable"] == "1" && values["HTTPProxy"] != "" {
		out.HTTPProxy = formatProxyEndpoint("http", values["HTTPProxy"], values["HTTPPort"])
	}
	if values["HTTPSEnable"] == "1" && values["HTTPSProxy"] != "" {
		out.HTTPSProxy = formatProxyEndpoint("http", values["HTTPSProxy"], values["HTTPSPort"])
	}
	if values["SOCKSEnable"] == "1" && values["SOCKSProxy"] != "" {
		out.SOCKSProxy = formatProxyEndpoint("socks5", values["SOCKSProxy"], values["SOCKSPort"])
	}
	if !out.Active() {
		return SystemProxySettings{}, false
	}

	out.NoProxy = normalizeNoProxyList(exceptions)
	return out, true
}

// ParseWindowsProxySettings parses Windows Internet Settings registry values
// (`ProxyServer` and `ProxyOverride`) into normalized proxy URLs and NoProxy list.
func ParseWindowsProxySettings(proxyServer, proxyOverride string) (SystemProxySettings, bool) {
	raw := strings.TrimSpace(proxyServer)
	if raw == "" {
		return SystemProxySettings{}, false
	}

	var out SystemProxySettings
	if strings.Contains(raw, "=") {
		for _, entry := range strings.Split(raw, ";") {
			entry = strings.TrimSpace(entry)
			if entry == "" {
				continue
			}
			key, val, ok := strings.Cut(entry, "=")
			if !ok {
				continue
			}
			k := strings.ToLower(strings.TrimSpace(key))
			v := strings.TrimSpace(val)
			if v == "" {
				continue
			}
			switch k {
			case "http":
				out.HTTPProxy = formatProxyEndpoint("http", v, "")
			case "https":
				out.HTTPSProxy = formatProxyEndpoint("http", v, "")
			case "socks", "socks5":
				out.SOCKSProxy = formatProxyEndpoint("socks5", v, "")
			}
		}
	} else {
		low := strings.ToLower(raw)
		if strings.HasPrefix(low, "socks") {
			out.SOCKSProxy = formatProxyEndpoint("socks5", raw, "")
		} else {
			addr := formatProxyEndpoint("http", raw, "")
			out.HTTPProxy = addr
			out.HTTPSProxy = addr
		}
	}

	if !out.Active() {
		return SystemProxySettings{}, false
	}

	var exceptions []string
	for _, entry := range strings.Split(proxyOverride, ";") {
		e := strings.TrimSpace(entry)
		if e == "" || strings.EqualFold(e, "<local>") {
			continue
		}
		exceptions = append(exceptions, e)
	}
	out.NoProxy = normalizeNoProxyList(exceptions)
	return out, true
}

func formatProxyEndpoint(defaultScheme, host, port string) string {
	host = strings.TrimSpace(host)
	port = strings.TrimSpace(port)
	if host == "" {
		return ""
	}
	if strings.Contains(host, "://") {
		if u, err := url.Parse(host); err == nil && u.Host != "" {
			if port != "" && u.Port() == "" {
				u.Host = net.JoinHostPort(u.Hostname(), port)
			}
			return u.String()
		}
		return host
	}
	hostPort := host
	if port != "" && port != "0" {
		hostPort = net.JoinHostPort(host, port)
	}
	return defaultScheme + "://" + hostPort
}

func normalizeNoProxyList(exceptions []string) string {
	seen := make(map[string]struct{}, len(exceptions)+3)
	out := make([]string, 0, len(exceptions)+3)
	add := func(entry string) {
		e := strings.TrimSpace(entry)
		if e == "" {
			return
		}
		key := strings.ToLower(e)
		if _, dup := seen[key]; dup {
			return
		}
		seen[key] = struct{}{}
		out = append(out, e)
	}

	// Always bypass loopback hosts for system proxy mode (also protects local httptest servers).
	add("localhost")
	add("127.0.0.1")
	add("::1")

	for _, raw := range exceptions {
		e := strings.TrimSpace(raw)
		if e == "" {
			continue
		}
		// Convert IPv4 wildcard prefixes from macOS ExceptionsList (e.g., 127.*, 192.168.*, 172.16.*) to CIDR.
		if cidr, ok := ipv4WildcardToCIDR(e); ok {
			add(cidr)
			continue
		}
		// Convert leading glob wildcards (*.local, *zhihu.com) to Go httpproxy suffix syntax (.local, .zhihu.com).
		if strings.HasPrefix(e, "*.") {
			add(e[1:])
			continue
		}
		if strings.HasPrefix(e, "*") && len(e) > 1 {
			add("." + strings.TrimPrefix(e[1:], "."))
			continue
		}
		add(e)
	}
	return strings.Join(out, ",")
}

func ipv4WildcardToCIDR(pattern string) (string, bool) {
	if !strings.HasSuffix(pattern, ".*") {
		return "", false
	}
	prefix := strings.TrimSuffix(pattern, ".*")
	parts := strings.Split(prefix, ".")
	if len(parts) < 1 || len(parts) > 3 {
		return "", false
	}
	octets := make([]string, 4)
	for i := 0; i < 4; i++ {
		if i < len(parts) {
			for _, ch := range parts[i] {
				if ch < '0' || ch > '9' {
					return "", false
				}
			}
			if parts[i] == "" {
				return "", false
			}
			octets[i] = parts[i]
		} else {
			octets[i] = "0"
		}
	}
	ip := net.ParseIP(strings.Join(octets, "."))
	if ip == nil || ip.To4() == nil {
		return "", false
	}
	maskBits := len(parts) * 8
	return ip.To4().String() + "/" + itoa(maskBits), true
}

func itoa(n int) string {
	switch n {
	case 8:
		return "8"
	case 16:
		return "16"
	case 24:
		return "24"
	default:
		return "32"
	}
}

func hasProxyEnv(env []string) bool {
	for _, entry := range env {
		name, val, ok := strings.Cut(entry, "=")
		if !ok || strings.TrimSpace(val) == "" {
			continue
		}
		for _, k := range proxyEnvKeys {
			if name == k {
				return true
			}
		}
	}
	return false
}

func isLoopbackAddr(addr string) bool {
	host := addr
	if h, _, err := net.SplitHostPort(addr); err == nil {
		host = h
	}
	host = strings.Trim(strings.TrimSpace(host), "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

func shouldBypassProxy(host string, noProxy string) bool {
	h := strings.Trim(strings.TrimSpace(host), "[]")
	if h == "" {
		return false
	}
	if isLoopbackAddr(h) {
		return true
	}
	if noProxy == "" {
		return false
	}
	hostLower := strings.ToLower(h)
	hostIP := net.ParseIP(h)
	for _, raw := range strings.Split(noProxy, ",") {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		if entry == "*" {
			return true
		}
		if hostIP != nil {
			if _, ipNet, err := net.ParseCIDR(entry); err == nil {
				if ipNet.Contains(hostIP) {
					return true
				}
				continue
			}
			if entryIP := net.ParseIP(entry); entryIP != nil {
				if entryIP.Equal(hostIP) {
					return true
				}
				continue
			}
		}
		entryLower := strings.ToLower(entry)
		if strings.HasPrefix(entryLower, ".") {
			if hostLower == entryLower[1:] || strings.HasSuffix(hostLower, entryLower) {
				return true
			}
			continue
		}
		if hostLower == entryLower || strings.HasSuffix(hostLower, "."+entryLower) {
			return true
		}
	}
	return false
}
