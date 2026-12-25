package domain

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

// AppConfig holds non-secret user preferences persisted as JSON.
type AppConfig struct {
	GitHubProxy         ProxyConfig   `json:"githubProxy"`
	GitTransport        GitTransport  `json:"gitTransport"`
	CacheDir            string        `json:"cacheDir"`
	CreatePrivateRepo   bool          `json:"createPrivateRepo"`
	SkipOversizedAssets bool          `json:"skipOversizedAssets"`
	DownloadThreads     int           `json:"downloadThreads"`
	RepoMappings        []RepoMapping `json:"repoMappings"`
}

// DefaultAppConfig returns safe defaults for first launch.
func DefaultAppConfig(defaultCacheDir string) AppConfig {
	return AppConfig{
		GitHubProxy: ProxyConfig{
			Mode: ProxySystem,
		},
		GitTransport:        TransportHTTPS,
		CacheDir:            defaultCacheDir,
		CreatePrivateRepo:   true,
		SkipOversizedAssets: false,
		DownloadThreads:     DefaultDownloadThreads,
		RepoMappings:        []RepoMapping{},
	}
}
