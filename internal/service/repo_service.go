package service

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"duogit/internal/domain"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// RepoListResultDTO wraps bilateral repository list results returned to the UI.
type RepoListResultDTO struct {
	Pairs          []domain.RepoPair `json:"pairs"`
	GitHubReady    bool              `json:"githubReady"`
	GiteeReady     bool              `json:"giteeReady"`
	DetailSyncing  bool              `json:"detailSyncing"`
	WarningMessage string            `json:"warningMessage,omitempty"`
}

// RepoService exposes bilateral repository comparison and custom mapping management.
type RepoService struct {
	rt           *Runtime
	mu           sync.Mutex
	appCtx       context.Context
	enrichCancel context.CancelFunc
}

// NewRepoService creates a RepoService backed by Runtime.
func NewRepoService(rt *Runtime) *RepoService {
	return &RepoService{rt: rt}
}

func (s *RepoService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	s.mu.Lock()
	s.appCtx = ctx
	s.mu.Unlock()
	return nil
}

func (s *RepoService) ServiceShutdown() error {
	s.cancelEnrichment()
	return nil
}

func (s *RepoService) cancelEnrichment() {
	s.mu.Lock()
	cancel := s.enrichCancel
	s.enrichCancel = nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// ListRepos executes Stage A (concurrent GitHub + Gitee repository listing & pairing)
// and schedules Stage B bounded-concurrency enrichment emitting sync:repo_updated events.
func (s *RepoService) ListRepos() (RepoListResultDTO, error) {
	s.cancelEnrichment()

	ghTok, err := s.rt.creds.GetToken(domain.PlatformGitHub)
	if err != nil {
		return RepoListResultDTO{}, err
	}
	gtTok, err := s.rt.creds.GetToken(domain.PlatformGitee)
	if err != nil {
		return RepoListResultDTO{}, err
	}

	res := RepoListResultDTO{
		Pairs:       []domain.RepoPair{},
		GitHubReady: strings.TrimSpace(ghTok) != "",
		GiteeReady:  strings.TrimSpace(gtTok) != "",
	}
	if !res.GitHubReady {
		res.WarningMessage = "请先在设置中配置 GitHub PAT 以拉取仓库列表。"
		return res, nil
	}
	if !res.GiteeReady {
		res.WarningMessage = "尚未配置 Gitee 私人令牌，当前仅展示 GitHub 仓库。"
	}

	comp, err := s.rt.ensureComparator()
	if err != nil {
		return RepoListResultDTO{}, err
	}
	cfg, err := s.rt.loadConfig()
	if err != nil {
		return RepoListResultDTO{}, err
	}
	lastSynced, err := s.rt.lastSyncedMap()
	if err != nil {
		return RepoListResultDTO{}, err
	}

	parent := s.baseContext()
	comp.ApplyExcludedRepos(cfg.ExcludedRepos)
	pairs, err := comp.FetchBilateralRepos(parent, cfg.RepoMappings, lastSynced)
	if err != nil {
		return RepoListResultDTO{}, err
	}
	res.Pairs = pairs
	res.DetailSyncing = len(pairs) > 0

	if len(pairs) > 0 {
		enrichCtx, cancel := context.WithCancel(parent)
		s.mu.Lock()
		s.enrichCancel = cancel
		s.mu.Unlock()

		keys := make([]string, len(pairs))
		for i, p := range pairs {
			keys[i] = p.Key
		}
		go func() {
			defer cancel()
			_ = comp.EnrichRepoDetails(enrichCtx, keys)
		}()
	}

	return res, nil
}

// RefreshRepoDetail immediately refreshes branch HeadSHA and Release/AttachFiles diff
// for a single repository pair.
func (s *RepoService) RefreshRepoDetail(repoKey string) (domain.RepoPair, error) {
	comp, err := s.rt.ensureComparator()
	if err != nil {
		return domain.RepoPair{}, err
	}
	pair, err := comp.RefreshRepoDetail(s.baseContext(), repoKey)
	if err != nil {
		return domain.RepoPair{}, err
	}
	return *pair, nil
}

// SaveRepoMapping persists a custom GitHub -> Gitee repository mapping override
// and returns the refreshed bilateral list result.
func (s *RepoService) SaveRepoMapping(mapping domain.RepoMapping) (RepoListResultDTO, error) {
	ghFull := strings.TrimSpace(mapping.GitHubFullName)
	gtPath := strings.TrimSpace(mapping.GiteePath)
	if ghFull == "" || gtPath == "" {
		return RepoListResultDTO{}, domain.NewAppError(
			"invalid_mapping",
			"自定义映射参数不完整",
			"请填写目标 Gitee 仓库路径（path）。",
			0, domain.ErrValidationFailed,
		)
	}
	mapping.GitHubFullName = ghFull
	mapping.GiteeOwner = strings.TrimSpace(mapping.GiteeOwner)
	mapping.GiteePath = gtPath

	cfg, err := s.rt.loadConfig()
	if err != nil {
		return RepoListResultDTO{}, err
	}
	updated := false
	for i, existing := range cfg.RepoMappings {
		if strings.EqualFold(existing.GitHubFullName, ghFull) {
			cfg.RepoMappings[i] = mapping
			updated = true
			break
		}
	}
	if !updated {
		cfg.RepoMappings = append(cfg.RepoMappings, mapping)
	}
	if err := s.rt.saveConfig(cfg); err != nil {
		return RepoListResultDTO{}, err
	}
	return s.ListRepos()
}

// DeleteRepoMapping removes a custom mapping override for the given GitHub repository.
func (s *RepoService) DeleteRepoMapping(githubFullName string) (RepoListResultDTO, error) {
	target := strings.TrimSpace(githubFullName)
	if target == "" {
		return RepoListResultDTO{}, fmt.Errorf("githubFullName 不能为空")
	}
	cfg, err := s.rt.loadConfig()
	if err != nil {
		return RepoListResultDTO{}, err
	}
	next := make([]domain.RepoMapping, 0, len(cfg.RepoMappings))
	for _, m := range cfg.RepoMappings {
		if !strings.EqualFold(m.GitHubFullName, target) {
			next = append(next, m)
		}
	}
	cfg.RepoMappings = next
	if err := s.rt.saveConfig(cfg); err != nil {
		return RepoListResultDTO{}, err
	}
	return s.ListRepos()
}

// SetRepoExcluded toggles whether a repository is excluded from synchronization
// and immediately updates the cached pair without refetching remote APIs.
func (s *RepoService) SetRepoExcluded(repoKey string, excluded bool) (domain.RepoPair, error) {
	key := strings.TrimSpace(repoKey)
	if key == "" {
		return domain.RepoPair{}, fmt.Errorf("repoKey 不能为空")
	}

	cfg, err := s.rt.loadConfig()
	if err != nil {
		return domain.RepoPair{}, err
	}

	if excluded {
		cfg.ExcludedRepos = domain.NormalizeExcludedRepos(append(cfg.ExcludedRepos, key))
	} else {
		_, slug, hasSlash := strings.Cut(key, "/")
		next := make([]string, 0, len(cfg.ExcludedRepos))
		for _, item := range cfg.ExcludedRepos {
			if strings.EqualFold(item, key) {
				continue
			}
			if hasSlash && !strings.Contains(item, "/") && strings.EqualFold(item, slug) {
				continue
			}
			next = append(next, item)
		}
		cfg.ExcludedRepos = domain.NormalizeExcludedRepos(next)
	}

	if err := s.rt.config.Save(cfg); err != nil {
		return domain.RepoPair{}, err
	}

	comp, err := s.rt.ensureComparator()
	if err != nil {
		return domain.RepoPair{}, err
	}
	comp.ApplyExcludedRepos(cfg.ExcludedRepos)
	pair, ok := comp.GetPair(key)
	if !ok {
		return domain.RepoPair{}, domain.ErrNotFound
	}
	return pair, nil
}

func (s *RepoService) baseContext() context.Context {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.appCtx != nil {
		return s.appCtx
	}
	return context.Background()
}
