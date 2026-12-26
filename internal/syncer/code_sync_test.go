package syncer

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"duogit/internal/domain"
	"duogit/internal/gitee"
	"duogit/internal/gitexec"
	"duogit/internal/store"
)

type mockGiteeWriter struct {
	mu          sync.Mutex
	createCalls int
	updateCalls int
	getCalls    int
	createErr   error
	existing    domain.Repo
	lastCreate  gitee.CreateRepoRequest
	lastUpdate  gitee.UpdateRepoRequest
}

func (m *mockGiteeWriter) GetRepo(ctx context.Context, owner, repo string) (domain.Repo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.getCalls++
	if m.existing.FullName != "" {
		return m.existing, nil
	}
	return domain.Repo{
		Platform: domain.PlatformGitee,
		Owner:    owner,
		Name:     repo,
		Path:     repo,
		FullName: owner + "/" + repo,
		Private:  true,
		CloneURL: "https://gitee.com/" + owner + "/" + repo + ".git",
		SSHURL:   "git@gitee.com:" + owner + "/" + repo + ".git",
	}, nil
}

func (m *mockGiteeWriter) CreateRepo(ctx context.Context, req gitee.CreateRepoRequest) (domain.Repo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.createCalls++
	m.lastCreate = req
	if m.createErr != nil {
		return domain.Repo{}, m.createErr
	}
	return domain.Repo{
		Platform: domain.PlatformGitee,
		Owner:    "alice-gt",
		Name:     req.Name,
		Path:     req.Path,
		FullName: "alice-gt/" + req.Path,
		Private:  req.Private,
		CloneURL: "https://gitee.com/alice-gt/" + req.Path + ".git",
		SSHURL:   "git@gitee.com:alice-gt/" + req.Path + ".git",
	}, nil
}

func (m *mockGiteeWriter) UpdateRepo(ctx context.Context, owner, repo string, req gitee.UpdateRepoRequest) (domain.Repo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.updateCalls++
	m.lastUpdate = req
	return domain.Repo{
		Platform:    domain.PlatformGitee,
		Owner:       owner,
		Name:        req.Name,
		Path:        repo,
		FullName:    owner + "/" + repo,
		Description: req.Description,
		Homepage:    req.Homepage,
		Private:     req.Private,
		CloneURL:    "https://gitee.com/" + owner + "/" + repo + ".git",
	}, nil
}

type mockGitEngine struct {
	mu        sync.Mutex
	blobs     []domain.OversizedBlob
	fetchErr  error
	pushCalls int
	lastFetch gitexec.FetchOptions
	lastPush  gitexec.PushOptions
	fetchFn   func(ctx context.Context) error
	pushFn    func(ctx context.Context) error
}

func (m *mockGitEngine) FetchMirror(ctx context.Context, repoKey string, opts gitexec.FetchOptions) (string, error) {
	m.mu.Lock()
	m.lastFetch = opts
	fn := m.fetchFn
	err := m.fetchErr
	m.mu.Unlock()
	if fn != nil {
		if e := fn(ctx); e != nil {
			return "", e
		}
	}
	if opts.OnLog != nil {
		opts.OnLog("stdout", "fetched "+repoKey)
	}
	if err != nil {
		return "", err
	}
	return "/tmp/bare/" + repoKey, nil
}

func (m *mockGitEngine) ScanOversizedBlobs(ctx context.Context, bareDir string, maxBytes int64) ([]domain.OversizedBlob, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]domain.OversizedBlob(nil), m.blobs...), nil
}

func (m *mockGitEngine) PushMirror(ctx context.Context, bareDir string, opts gitexec.PushOptions) error {
	m.mu.Lock()
	m.pushCalls++
	m.lastPush = opts
	fn := m.pushFn
	m.mu.Unlock()
	if fn != nil {
		return fn(ctx)
	}
	return nil
}

type mockStateRecorder struct {
	mu      sync.Mutex
	records map[string]store.RepoSyncRecord
}

func (m *mockStateRecorder) RecordSync(repoKey string, rec store.RepoSyncRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.records == nil {
		m.records = make(map[string]store.RepoSyncRecord)
	}
	m.records[repoKey] = rec
	return nil
}

func TestCodeSyncer_AutoCreateAndMetadataSync(t *testing.T) {
	writer := &mockGiteeWriter{}
	engine := &mockGitEngine{}
	state := &mockStateRecorder{}
	sink := &recordingSink{}
	cs := NewCodeSyncer(writer, engine, state, sink, make(chan struct{}, 2))

	pair := domain.RepoPair{
		Key: "alice/new-app",
		GitHub: &domain.Repo{
			Owner:       "alice",
			Name:        "new-app",
			Path:        "new-app",
			FullName:    "alice/new-app",
			Description: "New app description",
			Homepage:    "https://example.com",
			HeadSHA:     "deadbeef",
			CloneURL:    "https://github.com/alice/new-app.git",
			SSHURL:      "git@github.com:alice/new-app.git",
		},
		Mapping: &domain.RepoMapping{
			GitHubFullName: "alice/new-app",
			GiteePath:      "custom-slug",
		},
	}

	updated, err := cs.SyncRepoCode(context.Background(), CodeSyncParams{
		TaskID:        "t1",
		Pair:          pair,
		Options:       domain.SyncOptions{SyncCode: true, CreatePrivateRepo: true},
		Transport:     domain.TransportHTTPS,
		GitHubToken:   "ghp_tok",
		GiteeUsername: "alice-gt",
		GiteeToken:    "gt_tok",
	})
	if err != nil {
		t.Fatalf("SyncRepoCode failed: %v", err)
	}
	if writer.createCalls != 1 || !writer.lastCreate.Private || writer.lastCreate.AutoInit || writer.lastCreate.Path != "custom-slug" {
		t.Fatalf("unexpected CreateRepo call: %+v (calls=%d)", writer.lastCreate, writer.createCalls)
	}
	if engine.pushCalls != 1 || updated.Gitee == nil || updated.Gitee.Path != "custom-slug" {
		t.Fatalf("expected push to custom-slug, got calls=%d gitee=%+v", engine.pushCalls, updated.Gitee)
	}
	if state.records["alice/new-app"].LastHeadSHA != "deadbeef" {
		t.Fatalf("expected sync state persisted, got %+v", state.records)
	}

	// Second sync with existing repo & changed description calls UpdateRepo, not CreateRepo.
	pair2 := updated
	pair2.GitHub = &domain.Repo{
		Owner:       "alice",
		Name:        "new-app",
		FullName:    "alice/new-app",
		Description: "Updated description",
		CloneURL:    "https://github.com/alice/new-app.git",
	}
	if _, err := cs.SyncRepoCode(context.Background(), CodeSyncParams{
		TaskID:    "t2",
		Pair:      pair2,
		Options:   domain.SyncOptions{SyncCode: true, CreatePrivateRepo: true},
		Transport: domain.TransportHTTPS,
	}); err != nil {
		t.Fatalf("second SyncRepoCode failed: %v", err)
	}
	if writer.createCalls != 1 || writer.updateCalls != 1 || writer.lastUpdate.Description != "Updated description" {
		t.Fatalf("expected UpdateRepo only, got create=%d update=%d (%+v)", writer.createCalls, writer.updateCalls, writer.lastUpdate)
	}
}

func TestCodeSyncer_PreflightBlocksOversizedBlob(t *testing.T) {
	writer := &mockGiteeWriter{}
	engine := &mockGitEngine{
		blobs: []domain.OversizedBlob{
			{SHA: "abc123", Path: "assets/huge.bin", Size: domain.MaxGitBlobBytes + 1},
		},
	}
	cs := NewCodeSyncer(writer, engine, &mockStateRecorder{}, nil, nil)

	pair := domain.RepoPair{
		Key:    "alice/big",
		GitHub: &domain.Repo{Owner: "alice", Name: "big", FullName: "alice/big", CloneURL: "https://github.com/alice/big.git"},
		Gitee:  &domain.Repo{Owner: "alice", Name: "big", Path: "big", FullName: "alice/big", CloneURL: "https://gitee.com/alice/big.git"},
	}
	out, err := cs.SyncRepoCode(context.Background(), CodeSyncParams{
		TaskID:    "t-big",
		Pair:      pair,
		Options:   domain.SyncOptions{SyncCode: true},
		Transport: domain.TransportHTTPS,
	})
	if !errors.Is(err, domain.ErrFileTooLarge) {
		t.Fatalf("expected ErrFileTooLarge, got %v", err)
	}
	if engine.pushCalls != 0 {
		t.Fatalf("expected push to be aborted, got %d pushes", engine.pushCalls)
	}
	if out.Preflight == nil || !out.Preflight.HasGitRisk || len(out.Preflight.OversizedBlobs) != 1 {
		t.Fatalf("expected OversizedBlobs populated, got %+v", out.Preflight)
	}
}

func TestCodeSyncer_ConcurrencyCapAndCancel(t *testing.T) {
	var inFlight atomic.Int32
	var maxInFlight atomic.Int32

	engine := &mockGitEngine{
		fetchFn: func(ctx context.Context) error {
			cur := inFlight.Add(1)
			defer inFlight.Add(-1)
			for {
				prev := maxInFlight.Load()
				if cur <= prev || maxInFlight.CompareAndSwap(prev, cur) {
					break
				}
			}
			select {
			case <-time.After(40 * time.Millisecond):
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		},
	}

	sem := make(chan struct{}, 2)
	cs := NewCodeSyncer(&mockGiteeWriter{}, engine, &mockStateRecorder{}, nil, sem)

	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			key := "alice/r" + string(rune('a'+idx))
			_, err := cs.SyncRepoCode(context.Background(), CodeSyncParams{
				TaskID: key,
				Pair: domain.RepoPair{
					Key:    key,
					GitHub: &domain.Repo{Owner: "alice", Name: "r", CloneURL: "https://github.com/alice/r.git"},
					Gitee:  &domain.Repo{Owner: "alice", Name: "r", Path: "r", CloneURL: "https://gitee.com/alice/r.git"},
				},
				Options:   domain.SyncOptions{SyncCode: true},
				Transport: domain.TransportHTTPS,
			})
			if err != nil {
				t.Errorf("task %s failed: %v", key, err)
			}
		}(i)
	}
	wg.Wait()

	if maxInFlight.Load() > 2 {
		t.Fatalf("git concurrency exceeded cap 2: got %d", maxInFlight.Load())
	}

	// Verify context cancellation stops cleanly with ErrCancelled.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := cs.SyncRepoCode(ctx, CodeSyncParams{
		TaskID: "cancel-me",
		Pair: domain.RepoPair{
			Key:    "alice/c",
			GitHub: &domain.Repo{Owner: "alice", Name: "c", CloneURL: "https://github.com/alice/c.git"},
			Gitee:  &domain.Repo{Owner: "alice", Name: "c", Path: "c", CloneURL: "https://gitee.com/alice/c.git"},
		},
		Options:   domain.SyncOptions{SyncCode: true},
		Transport: domain.TransportHTTPS,
	})
	if !errors.Is(err, domain.ErrCancelled) {
		t.Fatalf("expected ErrCancelled, got %v", err)
	}
}

func TestCodeSyncer_RecoversExistingGiteeRepoOn422(t *testing.T) {
	writer := &mockGiteeWriter{
		createErr: domain.NewAppError("gitee_validation_failed",
			`Gitee 参数校验失败 (422): 已存在同地址仓库（忽略大小写）`,
			"", 422, domain.ErrValidationFailed),
		existing: domain.Repo{
			Platform: domain.PlatformGitee,
			Owner:    "zzerfu",
			Name:     "filo",
			Path:     "filo",
			FullName: "zzerfu/filo",
			HTMLURL:  "https://gitee.com/zzerfu/filo",
			// Intentionally leave CloneURL empty to verify resolveRemoteURL fallback too.
		},
	}
	engine := &mockGitEngine{}
	cs := NewCodeSyncer(writer, engine, &mockStateRecorder{}, nil, nil)

	updated, err := cs.SyncRepoCode(context.Background(), CodeSyncParams{
		TaskID: "t-recover",
		Pair: domain.RepoPair{
			Key: "zzerfu/filo",
			GitHub: &domain.Repo{
				Owner:    "zzerfu",
				Name:     "filo",
				Path:     "filo",
				FullName: "zzerfu/filo",
				CloneURL: "https://github.com/zzerfu/filo.git",
			},
		},
		Options:       domain.SyncOptions{SyncCode: true, CreatePrivateRepo: true},
		Transport:     domain.TransportHTTPS,
		GiteeUsername: "zzerfu",
		GiteeToken:    "gt_tok",
	})
	if err != nil {
		t.Fatalf("expected 422 recovery to succeed, got err: %v", err)
	}
	if writer.createCalls != 1 || writer.getCalls != 1 {
		t.Fatalf("expected 1 create + 1 get recovery call, got create=%d get=%d", writer.createCalls, writer.getCalls)
	}
	if engine.pushCalls != 1 || engine.lastPush.TargetURL != "https://gitee.com/zzerfu/filo.git" {
		t.Fatalf("expected push to recovered URL https://gitee.com/zzerfu/filo.git, got calls=%d url=%q", engine.pushCalls, engine.lastPush.TargetURL)
	}
	if updated.Gitee == nil || updated.Gitee.FullName != "zzerfu/filo" {
		t.Fatalf("expected recovered Gitee repo attached, got %+v", updated.Gitee)
	}
}

func TestCodeSyncer_NewRepoVisibilityModes(t *testing.T) {
	cases := []struct {
		name          string
		mode          domain.RepoVisibilityMode
		sourcePrivate bool
		wantPrivate   bool
	}{
		{name: "private_on_public_source", mode: domain.RepoVisibilityPrivate, sourcePrivate: false, wantPrivate: true},
		{name: "public_on_private_source", mode: domain.RepoVisibilityPublic, sourcePrivate: true, wantPrivate: false},
		{name: "follow_source_public", mode: domain.RepoVisibilityFollowSource, sourcePrivate: false, wantPrivate: false},
		{name: "follow_source_private", mode: domain.RepoVisibilityFollowSource, sourcePrivate: true, wantPrivate: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			writer := &mockGiteeWriter{}
			engine := &mockGitEngine{}
			cs := NewCodeSyncer(writer, engine, &mockStateRecorder{}, nil, nil)

			_, err := cs.SyncRepoCode(context.Background(), CodeSyncParams{
				TaskID: "t-" + tc.name,
				Pair: domain.RepoPair{
					Key: "alice/demo",
					GitHub: &domain.Repo{
						Owner:    "alice",
						Name:     "demo",
						Path:     "demo",
						FullName: "alice/demo",
						Private:  tc.sourcePrivate,
						CloneURL: "https://github.com/alice/demo.git",
					},
				},
				Options: domain.SyncOptions{
					SyncCode:          true,
					NewRepoVisibility: tc.mode,
				},
				Transport: domain.TransportHTTPS,
			})
			if err != nil {
				t.Fatalf("SyncRepoCode failed: %v", err)
			}
			if writer.lastCreate.Private != tc.wantPrivate {
				t.Fatalf("mode=%s sourcePrivate=%v: got Private=%v, want %v", tc.mode, tc.sourcePrivate, writer.lastCreate.Private, tc.wantPrivate)
			}
		})
	}
}
