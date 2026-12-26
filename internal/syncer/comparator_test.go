package syncer

import (
	"context"
	"errors"
	"sync"
	"testing"

	"duogit/internal/domain"
)

type mockGHClient struct {
	repos    []domain.Repo
	heads    map[string]string
	releases map[string][]domain.Release
	err      error
}

func (m *mockGHClient) ListRepos(ctx context.Context) ([]domain.Repo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return m.repos, m.err
}

func (m *mockGHClient) GetBranchHead(ctx context.Context, owner, repo, branch string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return m.heads[owner+"/"+repo], nil
}

func (m *mockGHClient) ListReleases(ctx context.Context, owner, repo string) ([]domain.Release, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return m.releases[owner+"/"+repo], nil
}

type mockGiteeClient struct {
	repos       []domain.Repo
	heads       map[string]string
	branchHeads map[string]string // key: owner/repo@branch
	releases    map[string][]domain.Release
	attachFiles map[int64][]domain.ReleaseAsset
}

func (m *mockGiteeClient) ListRepos(ctx context.Context) ([]domain.Repo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return m.repos, nil
}

func (m *mockGiteeClient) GetBranchHead(ctx context.Context, owner, repo, branch string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if m.branchHeads != nil {
		if sha, ok := m.branchHeads[owner+"/"+repo+"@"+branch]; ok {
			return sha, nil
		}
		return "", nil
	}
	return m.heads[owner+"/"+repo], nil
}

func (m *mockGiteeClient) ListReleases(ctx context.Context, owner, repo string) ([]domain.Release, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return m.releases[owner+"/"+repo], nil
}

func (m *mockGiteeClient) ListAttachFiles(ctx context.Context, owner, repo string, releaseID int64) ([]domain.ReleaseAsset, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return m.attachFiles[releaseID], nil
}

type recordingSink struct {
	mu     sync.Mutex
	events []string
	pairs  []domain.RepoPair
}

func (s *recordingSink) Emit(name string, payload any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, name)
	if p, ok := payload.(domain.RepoPair); ok {
		s.pairs = append(s.pairs, p)
	}
}

func TestComparator_FetchEnrichAndCancel(t *testing.T) {
	gh := &mockGHClient{
		repos: []domain.Repo{
			{FullName: "alice/alpha", Owner: "alice", Name: "alpha", Path: "alpha", DefaultBranch: "main", PushedAt: "2026-12-10T00:00:00Z"},
			{FullName: "alice/beta", Owner: "alice", Name: "beta", Path: "beta", DefaultBranch: "main", PushedAt: "2026-12-09T00:00:00Z"},
		},
		heads: map[string]string{
			"alice/alpha": "sha-new",
			"alice/beta":  "sha-beta",
		},
		releases: map[string][]domain.Release{
			"alice/alpha": {
				{
					ID: 1, TagName: "v1.0.0", PublishedAt: "2026-12-01T00:00:00Z",
					Assets: []domain.ReleaseAsset{{ID: 10, Name: "huge.bin", Size: domain.MaxReleaseAssetBytes + 10}},
				},
			},
		},
	}
	gt := &mockGiteeClient{
		repos: []domain.Repo{
			{FullName: "alice-gt/alpha-mirror", Owner: "alice-gt", Name: "Alpha", Path: "alpha-mirror", DefaultBranch: "main", PushedAt: "2026-12-10T00:00:00Z"},
		},
		heads: map[string]string{
			"alice-gt/alpha-mirror": "sha-new",
		},
		releases: map[string][]domain.Release{
			"alice-gt/alpha-mirror": {{ID: 200, TagName: "v1.0.0"}},
		},
		attachFiles: map[int64][]domain.ReleaseAsset{
			200: {},
		},
	}
	sink := &recordingSink{}
	comp := NewComparator(gh, gt, sink)

	pairs, err := comp.FetchBilateralRepos(
		context.Background(),
		[]domain.RepoMapping{{GitHubFullName: "alice/alpha", GiteeOwner: "alice-gt", GiteePath: "alpha-mirror"}},
		map[string]string{"alice/alpha": "2026-12-08T00:00:00Z"},
	)
	if err != nil {
		t.Fatalf("FetchBilateralRepos error: %v", err)
	}
	if len(pairs) != 2 {
		t.Fatalf("expected 2 pairs, got %d", len(pairs))
	}
	if pairs[0].LastSyncedAt != "2026-12-08T00:00:00Z" || pairs[0].Gitee == nil {
		t.Fatalf("expected custom mapped alpha with LastSyncedAt, got %+v", pairs[0])
	}

	if err := comp.EnrichRepoDetails(context.Background(), nil); err != nil {
		t.Fatalf("EnrichRepoDetails error: %v", err)
	}
	if len(sink.events) != 2 {
		t.Fatalf("expected 2 sync:repo_updated events, got %d", len(sink.events))
	}

	cached := comp.CachedPairs()
	if !cached[0].DetailLoaded || cached[0].ReleaseDiff == nil || cached[0].ReleaseDiff.MissingAssets != 1 {
		t.Fatalf("expected alpha missing 1 asset, got %+v", cached[0])
	}
	if cached[0].Status != domain.StatusRiskExceeded {
		t.Fatalf("expected alpha primary status risk_exceeded due to >100MB asset, got %s", cached[0].Status)
	}
	if cached[1].Status != domain.StatusGitHubOnly {
		t.Fatalf("expected beta github_only, got %s", cached[1].Status)
	}

	// Cancellation propagates cleanly.
	cancelCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := comp.EnrichRepoDetails(cancelCtx, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestComparator_RefreshRepoDetail_PrefersGitHubDefaultBranchAndClearsEmpty(t *testing.T) {
	gh := &mockGHClient{
		repos: []domain.Repo{
			{
				FullName:      "zzerfu/BarTuck",
				Owner:         "zzerfu",
				Name:          "BarTuck",
				Path:          "BarTuck",
				DefaultBranch: "main",
				PushedAt:      "2026-12-21T00:00:00Z",
			},
		},
		heads: map[string]string{
			"zzerfu/BarTuck": "42d102d",
		},
	}
	gt := &mockGiteeClient{
		repos: []domain.Repo{
			{
				FullName:      "zzer_fu/BarTuck",
				Owner:         "zzer_fu",
				Name:          "BarTuck",
				Path:          "BarTuck",
				DefaultBranch: "master", // Gitee default on newly created repo
				Empty:         true,     // Stale empty flag from list response
			},
		},
		branchHeads: map[string]string{
			"zzer_fu/BarTuck@main": "42d102d",
		},
	}

	comp := NewComparator(gh, gt, &recordingSink{})
	if _, err := comp.FetchBilateralRepos(context.Background(), nil, nil); err != nil {
		t.Fatalf("FetchBilateralRepos error: %v", err)
	}
	updated, err := comp.RefreshRepoDetail(context.Background(), "zzerfu/BarTuck")
	if err != nil {
		t.Fatalf("RefreshRepoDetail error: %v", err)
	}
	if updated.Gitee == nil || updated.Gitee.HeadSHA != "42d102d" {
		t.Fatalf("expected Gitee HeadSHA 42d102d from main branch, got %+v", updated.Gitee)
	}
	if updated.Gitee.Empty {
		t.Fatalf("expected Gitee.Empty cleared to false when HeadSHA is found")
	}
	if updated.CodeBehind || updated.Status != domain.StatusSynced {
		t.Fatalf("expected CodeBehind=false and StatusSynced, got behind=%v status=%s", updated.CodeBehind, updated.Status)
	}

	// Applying excluded repos toggles Excluded flag and emits EventRepoUpdated.
	afterExclude := comp.ApplyExcludedRepos([]string{"zzerfu/BarTuck"})
	if len(afterExclude) != 1 || !afterExclude[0].Excluded {
		t.Fatalf("expected BarTuck marked excluded, got %+v", afterExclude)
	}
	afterRestore := comp.ApplyExcludedRepos(nil)
	if len(afterRestore) != 1 || afterRestore[0].Excluded {
		t.Fatalf("expected BarTuck exclusion cleared, got %+v", afterRestore)
	}
}
