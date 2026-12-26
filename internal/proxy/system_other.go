//go:build !darwin && !windows

package proxy

func resolvePlatformSystemProxy() (SystemProxySettings, bool) {
	return SystemProxySettings{}, false
}
