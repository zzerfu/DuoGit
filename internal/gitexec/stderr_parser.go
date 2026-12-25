package gitexec

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"duogit/internal/domain"
)

// ParseGitStderr maps raw git stderr output into a structured domain.AppError
// with actionable Chinese hints for UI display.
func ParseGitStderr(op, stderr string, baseErr error) *domain.AppError {
	if errors.Is(baseErr, context.Canceled) || errors.Is(baseErr, context.DeadlineExceeded) || errors.Is(baseErr, domain.ErrCancelled) {
		return domain.NewAppError("git_cancelled", "Git 操作已取消", "任务已被手动取消。", 0, domain.ErrCancelled)
	}

	low := strings.ToLower(stderr)
	tail := tailText(strings.TrimSpace(stderr), 400)
	if op == "" {
		op = "git"
	}

	switch {
	case containsAny(low, "file size limit", "larger than", "exceeds gitee", "blob size", "exceeds 50mb", "exceeds 100mb", "单文件"):
		return domain.NewAppError("git_file_too_large",
			fmt.Sprintf("Git %s 失败：存在超过平台单文件限制的对象", op),
			"Gitee 普通仓库限制单文件不超过 50MB，请清理大文件历史或使用 Git LFS / Release 附件。",
			0, fmt.Errorf("%w: %s", domain.ErrFileTooLarge, tail))

	case containsAny(low, "repository size", "storage limit", "exceeds the maximum size", "仓库容量", "仓库体积"):
		return domain.NewAppError("git_repo_limit_exceeded",
			fmt.Sprintf("Git %s 失败：目标仓库容量超限", op),
			"Gitee 目标仓库已达到空间上限，请清理历史大对象或检查仓库配额。",
			0, fmt.Errorf("%w: %s", domain.ErrRepoLimitExceeded, tail))

	case containsAny(low, "authentication failed", "401", "403", "permission denied", "publickey", "access denied", "could not read username", "invalid username"):
		return domain.NewAppError("git_auth_failed",
			fmt.Sprintf("Git %s 失败：鉴权或权限被拒绝", op),
			"HTTPS 模式请检查 Token 权限与有效期；SSH 模式请确认本机 ~/.ssh 公钥已添加到对应平台账号。",
			0, fmt.Errorf("%w: %s", domain.ErrUnauthorized, tail))

	case containsAny(low, "repository not found", "does not appear to be a git repository", "could not find repository", "404"):
		return domain.NewAppError("git_not_found",
			fmt.Sprintf("Git %s 失败：远程仓库不存在或无权访问", op),
			"请确认仓库路径（owner/path）正确且当前账号有访问权限。",
			0, fmt.Errorf("%w: %s", domain.ErrNotFound, tail))

	case containsAny(low, "protected branch", "pre-receive hook declined", "remote rejected", "non-fast-forward", "deny updating"):
		return domain.NewAppError("git_push_rejected",
			fmt.Sprintf("Git %s 失败：远端拒绝更新", op),
			"请检查 Gitee 目标仓库是否开启了保护分支、标签保护或推送规则限制。",
			0, fmt.Errorf("%w: %s", domain.ErrGitPushRejected, tail))

	case containsAny(low, "could not resolve host", "failed to connect", "connection refused", "timed out", "proxyconnect", "tls", "ssl", "network is unreachable"):
		return domain.NewAppError("git_network_error",
			fmt.Sprintf("Git %s 失败：网络连接或代理异常", op),
			"拉取 GitHub 请检查独立代理配置；推送 Gitee 已强制直连，请确认本地网络可直连 gitee.com。",
			0, fmt.Errorf("%w: %s", domain.ErrGitPushRejected, tail))

	default:
		msg := fmt.Sprintf("Git %s 执行失败", op)
		if tail != "" {
			msg = fmt.Sprintf("%s: %s", msg, tail)
		}
		return domain.NewAppError("git_failed",
			msg,
			"请展开底部日志面板查看完整 Git 输出以排查原因。",
			0, fmt.Errorf("%w: %v", domain.ErrGitPushRejected, baseErr))
	}
}

func containsAny(s string, patterns ...string) bool {
	for _, p := range patterns {
		if strings.Contains(s, p) {
			return true
		}
	}
	return false
}

func tailText(s string, maxChars int) string {
	r := []rune(s)
	if len(r) <= maxChars {
		return s
	}
	return "…" + string(r[len(r)-maxChars:])
}
