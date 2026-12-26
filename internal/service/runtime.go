package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"duogit/internal/domain"
	"duogit/internal/gitee"
	"duogit/internal/gitexec"
	"duogit/internal/github"
	"duogit/internal/proxy"
	"duogit/internal/store"
	"duogit/internal/syncer"
)

// Runtime manages shared stores, isolated API clients, and the bilateral Comparator.
// Clients are rebuilt cleanly whenever tokens or proxy configuration change.
type Runtime struct {
	mu            sync.RWMutex
	creds         store.CredentialStore
	config        *store.ConfigStore
	state         *store.StateStore
	sink          syncer.EventSink
	comp          *syncer.Comparator
	gitSem        chan struct{}
	giteeWriteSem chan struct{}
	lastGH        domain.AccountStatus
	lastGT        domain.AccountStatus
	ghBase        string
	gtBase        string
	timeout       time.Duration
}

// NewRuntime creates a Runtime wired with local stores and an EventSink.
func NewRuntime(creds store.CredentialStore, config *store.ConfigStore, state *store.StateStore, sink syncer.EventSink) *Runtime {
	if sink == nil {
		sink = syncer.NoopEventSink{}
	}
	return &Runtime{
		creds:         creds,
		config:        config,
		state:         state,
		sink:          sink,
		gitSem:        make(chan struct{}, 2),
		giteeWriteSem: make(chan struct{}, 2),
		timeout:       30 * time.Second,
	}
}

// SetEventSink updates the EventSink once the Wails application instance is initialized.
func (r *Runtime) SetEventSink(sink syncer.EventSink) {
	if sink == nil {
		sink = syncer.NoopEventSink{}
	}
	r.mu.Lock()
	r.sink = sink
	r.comp = nil
	r.mu.Unlock()
}

func (r *Runtime) loadConfig() (domain.AppConfig, error) {
	return r.config.Load()
}

func (r *Runtime) saveConfig(cfg domain.AppConfig) error {
	if err := r.config.Save(cfg); err != nil {
		return err
	}
	r.invalidateComparator()
	return nil
}

func (r *Runtime) invalidateComparator() {
	r.mu.Lock()
	r.comp = nil
	r.mu.Unlock()
}

func (r *Runtime) buildGitHubClient() (*github.Client, bool, error) {
	token, err := r.creds.GetToken(domain.PlatformGitHub)
	if err != nil {
		return nil, false, err
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, false, nil
	}
	cfg, err := r.config.Load()
	if err != nil {
		return nil, true, err
	}
	httpClient, err := proxy.NewGitHubHTTPClient(cfg.GitHubProxy, r.timeout)
	if err != nil {
		return nil, true, err
	}
	return github.NewClient(r.ghBase, token, httpClient), true, nil
}

func (r *Runtime) buildGiteeClient() (*gitee.Client, bool, error) {
	token, err := r.creds.GetToken(domain.PlatformGitee)
	if err != nil {
		return nil, false, err
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, false, nil
	}
	cfg, err := r.config.Load()
	if err != nil {
		return nil, true, err
	}
	httpClient, err := proxy.NewGiteeHTTPClientWithProxy(cfg.GiteeProxy, r.timeout)
	if err != nil {
		return nil, true, err
	}
	return gitee.NewClient(r.gtBase, token, httpClient), true, nil
}

func (r *Runtime) ensureComparator() (*syncer.Comparator, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.comp != nil {
		return r.comp, nil
	}

	ghClient, ghConfigured, err := r.buildGitHubClient()
	if err != nil {
		return nil, err
	}
	if !ghConfigured {
		return nil, domain.NewAppError("github_not_configured",
			"尚未配置 GitHub PAT",
			"请在设置中配置并校验 GitHub Personal Access Token。",
			0, domain.ErrNotConfigured)
	}

	gtClient, _, err := r.buildGiteeClient()
	if err != nil {
		return nil, err
	}

	var ghReader syncer.GitHubReadClient = ghClient
	var gtReader syncer.GiteeReadClient
	if gtClient != nil {
		gtReader = gtClient
	}

	r.comp = syncer.NewComparator(ghReader, gtReader, r.sink)
	return r.comp, nil
}

func (r *Runtime) lastSyncedMap() (map[string]string, error) {
	records, err := r.state.Load()
	if err != nil {
		return nil, fmt.Errorf("load sync state: %w", err)
	}
	out := make(map[string]string, len(records))
	for k, rec := range records {
		out[k] = rec.LastSyncedAt
	}
	return out, nil
}

func (r *Runtime) setAccountStatus(status domain.AccountStatus) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if status.Platform == domain.PlatformGitHub {
		r.lastGH = status
	} else {
		r.lastGT = status
	}
}

func (r *Runtime) cachedAccountStatus(platform domain.Platform) domain.AccountStatus {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if platform == domain.PlatformGitHub {
		return r.lastGH
	}
	return r.lastGT
}

func (r *Runtime) resolveGiteeUsername(ctx context.Context, gtClient *gitee.Client, fallbackOwner string) string {
	if cached := r.cachedAccountStatus(domain.PlatformGitee); strings.TrimSpace(cached.Username) != "" {
		return strings.TrimSpace(cached.Username)
	}
	if gtClient != nil {
		if st, err := gtClient.GetUser(ctx); err == nil && strings.TrimSpace(st.Username) != "" {
			r.setAccountStatus(st)
			return strings.TrimSpace(st.Username)
		}
	}
	return strings.TrimSpace(fallbackOwner)
}

func (r *Runtime) buildCodeSyncer(cfg domain.AppConfig, gtClient *gitee.Client) *syncer.CodeSyncer {
	var writer syncer.GiteeRepoWriter
	if gtClient != nil {
		writer = gtClient
	}
	r.mu.RLock()
	sink := r.sink
	gitSem := r.gitSem
	r.mu.RUnlock()
	pool := gitexec.NewBarePool(cfg.CacheDir, gitexec.NewRunner())
	return syncer.NewCodeSyncer(writer, pool, r.state, sink, gitSem)
}

func (r *Runtime) buildReleaseSyncer(cfg domain.AppConfig, ghClient *github.Client, gtClient *gitee.Client) *syncer.ReleaseSyncer {
	r.mu.RLock()
	sink := r.sink
	sem := r.giteeWriteSem
	r.mu.RUnlock()
	var ghReader syncer.GitHubReleaseClient
	if ghClient != nil {
		ghReader = ghClient
	}
	var gtReader syncer.GiteeReleaseClient
	if gtClient != nil {
		gtReader = gtClient
	}
	return syncer.NewReleaseSyncer(ghReader, gtReader, cfg.CacheDir, sink, sem)
}

func (r *Runtime) emitLog(taskID, repoKey, level, source, line string) {
	r.mu.RLock()
	sink := r.sink
	r.mu.RUnlock()
	sink.Emit(syncer.EventLog, domain.LogEvent{
		TaskID:    taskID,
		RepoKey:   repoKey,
		Level:     level,
		Source:    source,
		Line:      line,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	})
}

func (r *Runtime) emitTaskUpdated(task domain.SyncTask) {
	r.mu.RLock()
	sink := r.sink
	r.mu.RUnlock()
	sink.Emit(syncer.EventTaskUpdated, domain.TaskProgressEvent{Task: task})
}
