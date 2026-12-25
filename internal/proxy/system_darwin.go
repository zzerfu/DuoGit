//go:build darwin

package proxy

import (
	"context"
	"os/exec"
	"time"
)

// resolvePlatformSystemProxy queries macOS SystemConfiguration via `scutil --proxy`
// so GUI .app bundles launched from Finder (without shell HTTP_PROXY env vars)
// still honor the user's configured macOS system proxy.
func resolvePlatformSystemProxy() (SystemProxySettings, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	out, err := exec.CommandContext(ctx, "/usr/sbin/scutil", "--proxy").Output()
	if err != nil {
		return SystemProxySettings{}, false
	}
	return ParseScutilProxyOutput(string(out))
}
