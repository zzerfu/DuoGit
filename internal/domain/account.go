package domain

import "strings"

// Platform identifies a supported Git hosting platform.
type Platform string

const (
	PlatformGitHub Platform = "github"
	PlatformGitee  Platform = "gitee"
)

// ProxyMode specifies how outbound GitHub traffic should be routed.
type ProxyMode string

const (
	ProxyNone   ProxyMode = "none"
	ProxySystem ProxyMode = "system"
	ProxyHTTP   ProxyMode = "http"
	ProxySOCKS5 ProxyMode = "socks5"
)

// ProxyConfig configures the isolated GitHub HTTP/Git proxy stack.
type ProxyConfig struct {
	Mode     ProxyMode `json:"mode"`
	Address  string    `json:"address"`
	Username string    `json:"username,omitempty"`
}

// GitTransport selects HTTPS or SSH for Git remote operations.
type GitTransport string

const (
	TransportHTTPS GitTransport = "https"
	TransportSSH   GitTransport = "ssh"
)

// RepoVisibilityMode controls visibility when automatically creating missing Gitee repositories.
type RepoVisibilityMode string

const (
	RepoVisibilityPrivate      RepoVisibilityMode = "private"
	RepoVisibilityPublic       RepoVisibilityMode = "public"
	RepoVisibilityFollowSource RepoVisibilityMode = "follow_source"
)

// OversizedAssetPolicy defines how Release assets exceeding Gitee's 100MB single-file limit are handled.
type OversizedAssetPolicy string

const (
	OversizedPolicySkip  OversizedAssetPolicy = "skip"
	OversizedPolicySplit OversizedAssetPolicy = "split"
	OversizedPolicyBlock OversizedAssetPolicy = "block"
)

// ThemeMode controls the application's light/dark appearance.
type ThemeMode string

const (
	ThemeSystem ThemeMode = "system"
	ThemeLight  ThemeMode = "light"
	ThemeDark   ThemeMode = "dark"
)

// NormalizeThemeMode returns a valid ThemeMode, defaulting to system.
func NormalizeThemeMode(mode ThemeMode) ThemeMode {
	switch mode {
	case ThemeSystem, ThemeLight, ThemeDark:
		return mode
	default:
		return ThemeSystem
	}
}

// NormalizeOversizedAssetPolicy returns a valid OversizedAssetPolicy, defaulting to split.
func NormalizeOversizedAssetPolicy(policy OversizedAssetPolicy) OversizedAssetPolicy {
	switch policy {
	case OversizedPolicySkip, OversizedPolicySplit, OversizedPolicyBlock:
		return policy
	default:
		return OversizedPolicySplit
	}
}

// NormalizeRepoVisibility returns a valid RepoVisibilityMode, defaulting to private.
func NormalizeRepoVisibility(mode RepoVisibilityMode) RepoVisibilityMode {
	switch mode {
	case RepoVisibilityPrivate, RepoVisibilityPublic, RepoVisibilityFollowSource:
		return mode
	default:
		return RepoVisibilityPrivate
	}
}

// ResolveTargetPrivate computes whether a newly created Gitee repository should be private
// based on the configured visibility policy and the source GitHub repository's visibility.
func ResolveTargetPrivate(mode RepoVisibilityMode, sourcePrivate bool) bool {
	switch NormalizeRepoVisibility(mode) {
	case RepoVisibilityPublic:
		return false
	case RepoVisibilityFollowSource:
		return sourcePrivate
	case RepoVisibilityPrivate:
		fallthrough
	default:
		return true
	}
}

// AccountStatus summarizes token configuration and connectivity verification state.
type AccountStatus struct {
	Platform   Platform `json:"platform"`
	Configured bool     `json:"configured"`
	Connected  bool     `json:"connected"`
	Username   string   `json:"username,omitempty"`
	Name       string   `json:"name,omitempty"`
	AvatarURL  string   `json:"avatarUrl,omitempty"`
	Scopes     []string `json:"scopes,omitempty"`
	ScopeNote  string   `json:"scopeNote,omitempty"`
	LatencyMs  int64    `json:"latencyMs,omitempty"`
	Error      string   `json:"error,omitempty"`
	ErrorHint  string   `json:"errorHint,omitempty"`
	CheckedAt  string   `json:"checkedAt,omitempty"`
}

const (
	MinDownloadThreads     = 1
	DefaultDownloadThreads = 4
	MaxDownloadThreads     = 16
)

// NormalizeDownloadThreads clamps download thread count into [MinDownloadThreads, MaxDownloadThreads],
// defaulting zero or negative values to DefaultDownloadThreads.
func NormalizeDownloadThreads(n int) int {
	if n <= 0 {
		return DefaultDownloadThreads
	}
	if n < MinDownloadThreads {
		return MinDownloadThreads
	}
	if n > MaxDownloadThreads {
		return MaxDownloadThreads
	}
	return n
}

// NormalizeExcludedRepos trims, deduplicates (case-insensitively), and returns a clean slice.
func NormalizeExcludedRepos(items []string) []string {
	if len(items) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, raw := range items {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, trimmed)
	}
	return out
}

// IsRepoExcluded reports whether repoKey (e.g. "owner/repo") matches any entry in excluded.
// Entries containing "/" match full owner/repo case-insensitively; bare names also match the repo slug.
func IsRepoExcluded(repoKey string, excluded []string) bool {
	key := strings.TrimSpace(repoKey)
	if key == "" || len(excluded) == 0 {
		return false
	}
	_, slug, hasSlash := strings.Cut(key, "/")
	for _, raw := range excluded {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		if strings.EqualFold(entry, key) {
			return true
		}
		if hasSlash && !strings.Contains(entry, "/") && strings.EqualFold(entry, slug) {
			return true
		}
	}
	return false
}

// AppConfig holds non-secret user preferences persisted as JSON.
type AppConfig struct {
	GitHubProxy          ProxyConfig          `json:"githubProxy"`
	GiteeProxy           ProxyConfig          `json:"giteeProxy"`
	GitTransport         GitTransport         `json:"gitTransport"`
	CacheDir             string               `json:"cacheDir"`
	ThemeMode            ThemeMode            `json:"themeMode"`
	NewRepoVisibility    RepoVisibilityMode   `json:"newRepoVisibility"`
	CreatePrivateRepo    bool                 `json:"createPrivateRepo"`
	OversizedAssetPolicy OversizedAssetPolicy `json:"oversizedAssetPolicy"`
	SkipOversizedAssets  bool                 `json:"skipOversizedAssets"`
	DownloadThreads      int                  `json:"downloadThreads"`
	RepoMappings         []RepoMapping        `json:"repoMappings"`
	ExcludedRepos        []string             `json:"excludedRepos"`
}

// DefaultAppConfig returns safe defaults for first launch.
func DefaultAppConfig(defaultCacheDir string) AppConfig {
	return AppConfig{
		GitHubProxy: ProxyConfig{
			Mode: ProxySystem,
		},
		GiteeProxy: ProxyConfig{
			Mode: ProxyNone,
		},
		GitTransport:         TransportHTTPS,
		CacheDir:             defaultCacheDir,
		ThemeMode:            ThemeSystem,
		NewRepoVisibility:    RepoVisibilityPrivate,
		CreatePrivateRepo:    true,
		OversizedAssetPolicy: OversizedPolicySplit,
		SkipOversizedAssets:  false,
		DownloadThreads:      DefaultDownloadThreads,
		RepoMappings:         []RepoMapping{},
		ExcludedRepos:        []string{},
	}
}
