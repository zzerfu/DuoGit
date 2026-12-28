package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"duogit/internal/domain"
)

const appDirName = "DuoGit"

// ConfigStore persists non-secret DuoGit settings as JSON using atomic writes.
type ConfigStore struct {
	mu              sync.RWMutex
	path            string
	defaultCacheDir string
}

// DefaultConfigDir returns os.UserConfigDir()/DuoGit.
func DefaultConfigDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(base, appDirName), nil
}

// DefaultCacheDir returns os.UserCacheDir()/DuoGit.
func DefaultCacheDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("resolve user cache dir: %w", err)
	}
	return filepath.Join(base, appDirName), nil
}

// NewConfigStore creates a ConfigStore rooted at configDir.
// If configDir is empty, it uses DefaultConfigDir().
func NewConfigStore(configDir, defaultCacheDir string) (*ConfigStore, error) {
	if configDir == "" {
		dir, err := DefaultConfigDir()
		if err != nil {
			return nil, err
		}
		configDir = dir
	}
	if defaultCacheDir == "" {
		cache, err := DefaultCacheDir()
		if err != nil {
			return nil, err
		}
		defaultCacheDir = cache
	}
	return &ConfigStore{
		path:            filepath.Join(configDir, "config.json"),
		defaultCacheDir: defaultCacheDir,
	}, nil
}

// Path returns the backing JSON file path.
func (s *ConfigStore) Path() string {
	return s.path
}

// Load returns the persisted configuration, or defaults when the file does not yet exist.
func (s *ConfigStore) Load() (domain.AppConfig, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	defaults := domain.DefaultAppConfig(s.defaultCacheDir)
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return defaults, nil
	}
	if err != nil {
		return defaults, fmt.Errorf("read config %s: %w", s.path, err)
	}

	cfg := defaults
	cfg.NewRepoVisibility = ""
	cfg.OversizedAssetPolicy = ""
	if err := json.Unmarshal(data, &cfg); err != nil {
		return defaults, fmt.Errorf("parse config %s: %w", s.path, err)
	}
	if cfg.CacheDir == "" {
		cfg.CacheDir = s.defaultCacheDir
	}
	if cfg.GitHubProxy.Mode == "" {
		cfg.GitHubProxy.Mode = domain.ProxySystem
	}
	if cfg.GiteeProxy.Mode == "" {
		cfg.GiteeProxy.Mode = domain.ProxyNone
	}
	if cfg.GitTransport == "" {
		cfg.GitTransport = domain.TransportHTTPS
	}
	cfg.ThemeMode = domain.NormalizeThemeMode(cfg.ThemeMode)
	if cfg.NewRepoVisibility == "" {
		if cfg.CreatePrivateRepo {
			cfg.NewRepoVisibility = domain.RepoVisibilityPrivate
		} else {
			cfg.NewRepoVisibility = domain.RepoVisibilityPublic
		}
	} else {
		cfg.ThemeMode = domain.NormalizeThemeMode(cfg.ThemeMode)
	cfg.NewRepoVisibility = domain.NormalizeRepoVisibility(cfg.NewRepoVisibility)
	}
	cfg.CreatePrivateRepo = cfg.NewRepoVisibility == domain.RepoVisibilityPrivate
	if cfg.OversizedAssetPolicy == "" {
		if cfg.SkipOversizedAssets {
			cfg.OversizedAssetPolicy = domain.OversizedPolicySkip
		} else {
			cfg.OversizedAssetPolicy = domain.OversizedPolicySplit
		}
	} else {
		cfg.OversizedAssetPolicy = domain.NormalizeOversizedAssetPolicy(cfg.OversizedAssetPolicy)
	}
	cfg.SkipOversizedAssets = cfg.OversizedAssetPolicy == domain.OversizedPolicySkip
	cfg.DownloadThreads = domain.NormalizeDownloadThreads(cfg.DownloadThreads)
	if cfg.RepoMappings == nil {
		cfg.RepoMappings = []domain.RepoMapping{}
	}
	cfg.ExcludedRepos = domain.NormalizeExcludedRepos(cfg.ExcludedRepos)
	return cfg, nil
}

// Save atomically persists cfg as formatted JSON with 0600 permissions.
func (s *ConfigStore) Save(cfg domain.AppConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if cfg.CacheDir == "" {
		cfg.CacheDir = s.defaultCacheDir
	}
	if cfg.GitHubProxy.Mode == "" {
		cfg.GitHubProxy.Mode = domain.ProxySystem
	}
	if cfg.GiteeProxy.Mode == "" {
		cfg.GiteeProxy.Mode = domain.ProxyNone
	}
	cfg.ThemeMode = domain.NormalizeThemeMode(cfg.ThemeMode)
	cfg.NewRepoVisibility = domain.NormalizeRepoVisibility(cfg.NewRepoVisibility)
	cfg.CreatePrivateRepo = cfg.NewRepoVisibility == domain.RepoVisibilityPrivate
	cfg.OversizedAssetPolicy = domain.NormalizeOversizedAssetPolicy(cfg.OversizedAssetPolicy)
	cfg.SkipOversizedAssets = cfg.OversizedAssetPolicy == domain.OversizedPolicySkip
	cfg.DownloadThreads = domain.NormalizeDownloadThreads(cfg.DownloadThreads)
	if cfg.RepoMappings == nil {
		cfg.RepoMappings = []domain.RepoMapping{}
	}
	cfg.ExcludedRepos = domain.NormalizeExcludedRepos(cfg.ExcludedRepos)
	return writeJSONAtomic(s.path, cfg)
}

func writeJSONAtomic(targetPath string, v any) error {
	dir := filepath.Dir(targetPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create directory %s: %w", dir, err)
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal json: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, filepath.Base(targetPath)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp file: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Rename(tmpName, targetPath); err != nil {
		return fmt.Errorf("rename temp file to %s: %w", targetPath, err)
	}
	cleanup = false
	return nil
}
