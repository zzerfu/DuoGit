package domain

import (
	"errors"
	"fmt"
)

// Sentinel errors shared across internal packages.
var (
	ErrUnauthorized      = errors.New("unauthorized")
	ErrForbidden         = errors.New("forbidden")
	ErrNotFound          = errors.New("not found")
	ErrRateLimited       = errors.New("rate limited")
	ErrValidationFailed  = errors.New("validation failed")
	ErrFileTooLarge      = errors.New("file too large")
	ErrRepoLimitExceeded = errors.New("repository limit exceeded")
	ErrGitPushRejected   = errors.New("git push rejected")
	ErrCancelled         = errors.New("cancelled")
	ErrNotConfigured     = errors.New("not configured")
	ErrProxyInvalid      = errors.New("invalid proxy configuration")
)

// AppError wraps domain or transport errors with a user-actionable hint for UI display.
type AppError struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	UserHint   string `json:"userHint,omitempty"`
	StatusCode int    `json:"statusCode,omitempty"`
	Err        error  `json:"-"`
}

func (e *AppError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" && e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Err)
	}
	if e.Message != "" {
		return e.Message
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return e.Code
}

func (e *AppError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// NewAppError creates a structured AppError wrapping baseErr.
func NewAppError(code, message, userHint string, statusCode int, baseErr error) *AppError {
	return &AppError{
		Code:       code,
		Message:    message,
		UserHint:   userHint,
		StatusCode: statusCode,
		Err:        baseErr,
	}
}

// UserHintOf extracts a user-facing hint from err when available.
func UserHintOf(err error) string {
	var appErr *AppError
	if errors.As(err, &appErr) && appErr.UserHint != "" {
		return appErr.UserHint
	}
	switch {
	case errors.Is(err, ErrUnauthorized):
		return "Token 无效或已过期，请在设置中重新配置并校验凭证。"
	case errors.Is(err, ErrForbidden):
		return "当前 Token 权限不足，请检查仓库读写或 Release 管理权限。"
	case errors.Is(err, ErrRateLimited):
		return "触发平台 API 频率限制，请稍后重试。"
	case errors.Is(err, ErrProxyInvalid):
		return "代理地址格式不正确，请填写如 http://127.0.0.1:7890 或 socks5://127.0.0.1:1080。"
	case errors.Is(err, ErrNotConfigured):
		return "请先在设置中配置对应平台的 Token。"
	case errors.Is(err, ErrCancelled):
		return "操作已取消。"
	default:
		return ""
	}
}
