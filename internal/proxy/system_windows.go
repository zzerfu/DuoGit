//go:build windows

package proxy

import (
	"golang.org/x/sys/windows/registry"
)

// resolvePlatformSystemProxy reads Windows user-level Internet Settings proxy configuration.
func resolvePlatformSystemProxy() (SystemProxySettings, bool) {
	k, err := registry.OpenKey(
		registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Internet Settings`,
		registry.QUERY_VALUE,
	)
	if err != nil {
		return SystemProxySettings{}, false
	}
	defer k.Close()

	enabled, _, err := k.GetIntegerValue("ProxyEnable")
	if err != nil || enabled != 1 {
		return SystemProxySettings{}, false
	}
	server, _, err := k.GetStringValue("ProxyServer")
	if err != nil {
		return SystemProxySettings{}, false
	}
	override, _, _ := k.GetStringValue("ProxyOverride")
	return ParseWindowsProxySettings(server, override)
}
