package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"duogit/internal/domain"
	"duogit/internal/proxy"
)

// AccountOverviewDTO summarizes both accounts and current proxy configuration
// without ever exposing raw tokens to the frontend.
type AccountOverviewDTO struct {
	GitHub      domain.AccountStatus `json:"github"`
	Gitee       domain.AccountStatus `json:"gitee"`
	GitHubProxy domain.ProxyConfig   `json:"githubProxy"`
	GiteeProxy  domain.ProxyConfig   `json:"giteeProxy"`
}

// AccountService exposes Keychain token management, connectivity checks,
// and non-secret application settings to Wails v3 bindings.
type AccountService struct {
	rt *Runtime
}

// NewAccountService creates an AccountService backed by Runtime.
func NewAccountService(rt *Runtime) *AccountService {
	return &AccountService{rt: rt}
}

func (s *AccountService) GetAccountOverview() (AccountOverviewDTO, error) {
	cfg, err := s.rt.loadConfig()
	if err != nil {
		return AccountOverviewDTO{}, err
	}

	ghToken, err := s.rt.creds.GetToken(domain.PlatformGitHub)
	if err != nil {
		return AccountOverviewDTO{}, err
	}
	gtToken, err := s.rt.creds.GetToken(domain.PlatformGitee)
	if err != nil {
		return AccountOverviewDTO{}, err
	}

	gh := s.rt.cachedAccountStatus(domain.PlatformGitHub)
	gh.Platform = domain.PlatformGitHub
	gh.Configured = strings.TrimSpace(ghToken) != ""
	if !gh.Configured {
		gh = domain.AccountStatus{Platform: domain.PlatformGitHub, Configured: false}
	}

	gt := s.rt.cachedAccountStatus(domain.PlatformGitee)
	gt.Platform = domain.PlatformGitee
	gt.Configured = strings.TrimSpace(gtToken) != ""
	if !gt.Configured {
		gt = domain.AccountStatus{Platform: domain.PlatformGitee, Configured: false}
	}

	return AccountOverviewDTO{
		GitHub:      gh,
		Gitee:       gt,
		GitHubProxy: cfg.GitHubProxy,
		GiteeProxy:  cfg.GiteeProxy,
	}, nil
}

func (s *AccountService) SaveGitHubToken(token string) (domain.AccountStatus, error) {
	trimmed := strings.TrimSpace(token)
	if trimmed == "" {
		return domain.AccountStatus{}, domain.NewAppError("empty_token", "GitHub PAT 不能为空", "请粘贴有效的 GitHub Personal Access Token。", 0, domain.ErrValidationFailed)
	}
	if err := s.rt.creds.SetToken(domain.PlatformGitHub, trimmed); err != nil {
		return domain.AccountStatus{}, fmt.Errorf("保存 GitHub PAT 到钥匙串失败: %w", err)
	}
	s.rt.invalidateComparator()
	return s.TestConnection(string(domain.PlatformGitHub))
}

func (s *AccountService) SaveGiteeToken(token string) (domain.AccountStatus, error) {
	trimmed := strings.TrimSpace(token)
	if trimmed == "" {
		return domain.AccountStatus{}, domain.NewAppError("empty_token", "Gitee 私人令牌不能为空", "请粘贴有效的 Gitee Private Token。", 0, domain.ErrValidationFailed)
	}
	if err := s.rt.creds.SetToken(domain.PlatformGitee, trimmed); err != nil {
		return domain.AccountStatus{}, fmt.Errorf("保存 Gitee 令牌到钥匙串失败: %w", err)
	}
	s.rt.invalidateComparator()
	return s.TestConnection(string(domain.PlatformGitee))
}

func (s *AccountService) ClearToken(platform string) error {
	p := domain.Platform(strings.ToLower(strings.TrimSpace(platform)))
	if p != domain.PlatformGitHub && p != domain.PlatformGitee {
		return fmt.Errorf("不支持的平台: %s", platform)
	}
	if err := s.rt.creds.DeleteToken(p); err != nil {
		return err
	}
	s.rt.setAccountStatus(domain.AccountStatus{Platform: p, Configured: false})
	s.rt.invalidateComparator()
	return nil
}

func (s *AccountService) TestConnection(platform string) (domain.AccountStatus, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	p := domain.Platform(strings.ToLower(strings.TrimSpace(platform)))
	switch p {
	case domain.PlatformGitHub:
		client, configured, err := s.rt.buildGitHubClient()
		if !configured {
			st := domain.AccountStatus{Platform: domain.PlatformGitHub, Configured: false}
			s.rt.setAccountStatus(st)
			return st, nil
		}
		if err != nil {
			st := domain.AccountStatus{
				Platform:   domain.PlatformGitHub,
				Configured: true,
				Connected:  false,
				Error:      err.Error(),
				ErrorHint:  domain.UserHintOf(err),
				CheckedAt:  time.Now().UTC().Format(time.RFC3339),
			}
			s.rt.setAccountStatus(st)
			return st, nil
		}
		st, err := client.GetUser(ctx)
		if err != nil && !errors.Is(err, domain.ErrNotConfigured) {
			st.Platform = domain.PlatformGitHub
			st.Configured = true
			st.Connected = false
			st.Error = err.Error()
			st.ErrorHint = domain.UserHintOf(err)
		}
		s.rt.setAccountStatus(st)
		return st, nil

	case domain.PlatformGitee:
		client, configured, err := s.rt.buildGiteeClient()
		if !configured {
			st := domain.AccountStatus{Platform: domain.PlatformGitee, Configured: false}
			s.rt.setAccountStatus(st)
			return st, nil
		}
		if err != nil {
			st := domain.AccountStatus{
				Platform:   domain.PlatformGitee,
				Configured: true,
				Connected:  false,
				Error:      err.Error(),
				ErrorHint:  domain.UserHintOf(err),
				CheckedAt:  time.Now().UTC().Format(time.RFC3339),
			}
			s.rt.setAccountStatus(st)
			return st, nil
		}
		st, err := client.GetUser(ctx)
		if err != nil && !errors.Is(err, domain.ErrNotConfigured) {
			st.Platform = domain.PlatformGitee
			st.Configured = true
			st.Connected = false
			st.Error = err.Error()
			st.ErrorHint = domain.UserHintOf(err)
		}
		s.rt.setAccountStatus(st)
		return st, nil

	default:
		return domain.AccountStatus{}, fmt.Errorf("不支持的平台: %s", platform)
	}
}

func (s *AccountService) SaveProxyConfig(proxyCfg domain.ProxyConfig) (domain.ProxyConfig, error) {
	// Validate eagerly before saving so users receive immediate actionable feedback.
	if _, err := proxy.NewGitHubHTTPClient(proxyCfg, 10*time.Second); err != nil {
		return domain.ProxyConfig{}, err
	}
	cfg, err := s.rt.loadConfig()
	if err != nil {
		return domain.ProxyConfig{}, err
	}
	cfg.GitHubProxy = proxyCfg
	if err := s.rt.saveConfig(cfg); err != nil {
		return domain.ProxyConfig{}, err
	}
	s.rt.setAccountStatus(domain.AccountStatus{Platform: domain.PlatformGitHub})
	return proxyCfg, nil
}

func (s *AccountService) SaveGiteeProxyConfig(proxyCfg domain.ProxyConfig) (domain.ProxyConfig, error) {
	if _, err := proxy.NewGiteeHTTPClientWithProxy(proxyCfg, 10*time.Second); err != nil {
		return domain.ProxyConfig{}, err
	}
	cfg, err := s.rt.loadConfig()
	if err != nil {
		return domain.ProxyConfig{}, err
	}
	cfg.GiteeProxy = proxyCfg
	if err := s.rt.saveConfig(cfg); err != nil {
		return domain.ProxyConfig{}, err
	}
	s.rt.setAccountStatus(domain.AccountStatus{Platform: domain.PlatformGitee})
	return proxyCfg, nil
}

func (s *AccountService) GetAppConfig() (domain.AppConfig, error) {
	return s.rt.loadConfig()
}

func (s *AccountService) SaveAppConfig(next domain.AppConfig) (domain.AppConfig, error) {
	if _, err := proxy.NewGitHubHTTPClient(next.GitHubProxy, 10*time.Second); err != nil {
		return domain.AppConfig{}, err
	}
	if _, err := proxy.NewGiteeHTTPClientWithProxy(next.GiteeProxy, 10*time.Second); err != nil {
		return domain.AppConfig{}, err
	}
	// Preserve existing mappings if caller omitted them unintentionally.
	current, err := s.rt.loadConfig()
	if err != nil {
		return domain.AppConfig{}, err
	}
	if next.RepoMappings == nil {
		next.RepoMappings = current.RepoMappings
	}
	if next.ExcludedRepos == nil {
		next.ExcludedRepos = current.ExcludedRepos
	}
	next.ExcludedRepos = domain.NormalizeExcludedRepos(next.ExcludedRepos)
	if next.GitTransport == "" {
		next.GitTransport = domain.TransportHTTPS
	}
	if next.ThemeMode == "" {
		next.ThemeMode = current.ThemeMode
	}
	next.ThemeMode = domain.NormalizeThemeMode(next.ThemeMode)
	next.NewRepoVisibility = domain.NormalizeRepoVisibility(next.NewRepoVisibility)
	next.CreatePrivateRepo = next.NewRepoVisibility == domain.RepoVisibilityPrivate
	next.OversizedAssetPolicy = domain.NormalizeOversizedAssetPolicy(next.OversizedAssetPolicy)
	next.SkipOversizedAssets = next.OversizedAssetPolicy == domain.OversizedPolicySkip
	next.DownloadThreads = domain.NormalizeDownloadThreads(next.DownloadThreads)
	if err := s.rt.saveConfig(next); err != nil {
		return domain.AppConfig{}, err
	}
	return s.rt.loadConfig()
}

func (s *AccountService) SaveThemeMode(mode domain.ThemeMode) (domain.ThemeMode, error) {
	normalized := domain.NormalizeThemeMode(mode)
	cfg, err := s.rt.loadConfig()
	if err != nil {
		return "", err
	}
	cfg.ThemeMode = normalized
	if err := s.rt.saveConfig(cfg); err != nil {
		return "", err
	}
	return normalized, nil
}
