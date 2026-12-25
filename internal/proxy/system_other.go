//go:build !darwin

package proxy

func resolvePlatformSystemProxy() (SystemProxySettings, bool) {
	return SystemProxySettings{}, false
}
