package syncer

import (
	"context"
	"fmt"
	"sync"

	"duogit/internal/domain"
	"golang.org/x/sync/errgroup"
)

// GitHubReadClient defines the read operations required by Comparator.
type GitHubReadClient interface {
	ListRepos(ctx context.Context) ([]domain.Repo, error)
	GetBranchHead(ctx context.Context, owner, repo, branch string) (string, error)
	ListReleases(ctx context.Context, owner, repo string) ([]domain.Release, error)
}

// GiteeReadClient defines the read operations required by Comparator.
type GiteeReadClient interface {
	ListRepos(ctx context.Context) ([]domain.Repo, error)
	GetBranchHead(ctx context.Context, owner, repo, branch string) (string, error)
	ListReleases(ctx context.Context, owner, repo string) ([]domain.Release, error)
	ListAttachFiles(ctx context.Context, owner, repo string, releaseID int64) ([]domain.ReleaseAsset, error)
}

// Comparator fetches repositories from both platforms, pairs them, and performs
// bounded-concurrency Stage B enrichment (HeadSHA + Release/AttachFiles diff + preflight).
type Comparator struct {
	gh    GitHubReadClient
	gitee GiteeReadClient
	sink  EventSink

	mu       sync.RWMutex
	pairs    map[string]domain.RepoPair
	order    []string
	excluded []string
}

// NewComparator constructs a Comparator with the given API clients and EventSink.
func NewComparator(gh GitHubReadClient, gitee GiteeReadClient, sink EventSink) *Comparator {
	if sink == nil {
		sink = NoopEventSink{}
	}
	return &Comparator{
		gh:    gh,
		gitee: gitee,
		sink:  sink,
		pairs: make(map[string]domain.RepoPair),
	}
}

// FetchBilateralRepos concurrently fetches all GitHub and Gitee repos using errgroup,
// pairs them according to mappings, attaches lastSynced metadata, and caches the snapshot.
func (c *Comparator) FetchBilateralRepos(
	ctx context.Context,
	mappings []domain.RepoMapping,
	lastSynced map[string]string,
) ([]domain.RepoPair, error) {
	if c.gh == nil {
		return nil, domain.NewAppError("github_not_configured", "尚未配置 GitHub PAT", "请在设置中填写并校验 GitHub PAT。", 0, domain.ErrNotConfigured)
	}

	var ghRepos []domain.Repo
	var giteeRepos []domain.Repo

	eg, egCtx := errgroup.WithContext(ctx)
	eg.Go(func() error {
		repos, err := c.gh.ListRepos(egCtx)
		if err != nil {
			return fmt.Errorf("fetch github repos: %w", err)
		}
		ghRepos = repos
		return nil
	})

	if c.gitee != nil {
		eg.Go(func() error {
			repos, err := c.gitee.ListRepos(egCtx)
			if err != nil {
				return fmt.Errorf("fetch gitee repos: %w", err)
			}
			giteeRepos = repos
			return nil
		})
	}

	if err := eg.Wait(); err != nil {
		return nil, err
	}

	c.mu.RLock()
	excluded := append([]string(nil), c.excluded...)
	c.mu.RUnlock()

	paired := domain.PairRepos(ghRepos, giteeRepos, mappings)
	for i := range paired {
		if ts, ok := lastSynced[paired[i].Key]; ok {
			paired[i].LastSyncedAt = ts
		}
		paired[i].Excluded = domain.IsRepoExcluded(paired[i].Key, excluded)
		domain.ComputeRepoStatus(&paired[i])
	}

	c.mu.Lock()
	c.pairs = make(map[string]domain.RepoPair, len(paired))
	c.order = make([]string, len(paired))
	for i, p := range paired {
		c.pairs[p.Key] = clonePair(p)
		c.order[i] = p.Key
	}
	c.mu.Unlock()

	return paired, nil
}

// EnrichRepoDetails performs Stage B detail enrichment with bounded concurrency (limit=4),
// emitting EventRepoUpdated as each repository completes.
func (c *Comparator) EnrichRepoDetails(ctx context.Context, keys []string) error {
	if len(keys) == 0 {
		c.mu.RLock()
		keys = append([]string(nil), c.order...)
		c.mu.RUnlock()
	}

	eg, egCtx := errgroup.WithContext(ctx)
	eg.SetLimit(4)

	for _, key := range keys {
		repoKey := key
		eg.Go(func() error {
			if _, err := c.RefreshRepoDetail(egCtx, repoKey); err != nil {
				// Propagate cancellation promptly; individual repo errors should not abort the whole batch.
				if egCtx.Err() != nil {
					return egCtx.Err()
				}
			}
			return nil
		})
	}
	return eg.Wait()
}

// RefreshRepoDetail fetches HeadSHA and Release/AttachFiles diff for a single repository pair,
// updates the internal cache, emits EventRepoUpdated, and returns the updated snapshot.
func (c *Comparator) RefreshRepoDetail(ctx context.Context, key string) (*domain.RepoPair, error) {
	c.mu.RLock()
	pair, ok := c.pairs[key]
	c.mu.RUnlock()
	if !ok || pair.GitHub == nil {
		return nil, domain.ErrNotFound
	}
	pair = clonePair(pair)

	var (
		ghHead        string
		gtHead        string
		ghReleases    []domain.Release
		giteeReleases []domain.Release
	)

	eg, egCtx := errgroup.WithContext(ctx)
	eg.Go(func() error {
		sha, err := c.gh.GetBranchHead(egCtx, pair.GitHub.Owner, pair.GitHub.Name, pair.GitHub.DefaultBranch)
		if err != nil {
			return err
		}
		ghHead = sha
		return nil
	})
	eg.Go(func() error {
		rels, err := c.gh.ListReleases(egCtx, pair.GitHub.Owner, pair.GitHub.Name)
		if err != nil {
			return err
		}
		ghReleases = rels
		return nil
	})

	if pair.Gitee != nil && c.gitee != nil {
		gtOwner := pair.Gitee.Owner
		gtPath := pair.Gitee.Path
		ghBranch := pair.GitHub.DefaultBranch
		gtBranch := pair.Gitee.DefaultBranch
		eg.Go(func() error {
			// Prefer GitHub's default branch first because newly auto-created Gitee repos
			// keep default_branch="master" even after mirroring GitHub's "main" branch.
			primaryBranch := ghBranch
			fallbackBranch := gtBranch
			if primaryBranch == "" {
				primaryBranch = gtBranch
				fallbackBranch = ""
			}
			sha, err := c.gitee.GetBranchHead(egCtx, gtOwner, gtPath, primaryBranch)
			if err != nil {
				return err
			}
			if sha == "" && fallbackBranch != "" && fallbackBranch != primaryBranch {
				sha, err = c.gitee.GetBranchHead(egCtx, gtOwner, gtPath, fallbackBranch)
				if err != nil {
					return err
				}
			}
			gtHead = sha
			return nil
		})
		eg.Go(func() error {
			rels, err := c.gitee.ListReleases(egCtx, gtOwner, gtPath)
			if err != nil {
				return err
			}
			for i := range rels {
				assets, err := c.gitee.ListAttachFiles(egCtx, gtOwner, gtPath, rels[i].ID)
				if err != nil {
					return err
				}
				rels[i].Assets = assets
			}
			giteeReleases = rels
			return nil
		})
	}

	if err := eg.Wait(); err != nil {
		return nil, err
	}

	pair.GitHub.HeadSHA = ghHead
	if ghHead != "" {
		pair.GitHub.Empty = false
	}
	if pair.Gitee != nil {
		pair.Gitee.HeadSHA = gtHead
		if gtHead != "" {
			pair.Gitee.Empty = false
		}
	}
	diff := domain.ComputeReleaseDiff(ghReleases, giteeReleases)
	pair.ReleaseDiff = diff
	pair.Preflight = domain.EvaluatePreflight(diff, nil)
	pair.DetailLoaded = true
	domain.ComputeRepoStatus(&pair)

	c.mu.Lock()
	pair.Excluded = domain.IsRepoExcluded(key, c.excluded)
	c.pairs[key] = clonePair(pair)
	c.mu.Unlock()

	c.sink.Emit(EventRepoUpdated, clonePair(pair))
	return &pair, nil
}

// ApplyExcludedRepos updates the excluded repository list on the comparator,
// recomputes Excluded flags across cached pairs, and emits EventRepoUpdated for changed pairs.
func (c *Comparator) ApplyExcludedRepos(excluded []string) []domain.RepoPair {
	norm := domain.NormalizeExcludedRepos(excluded)

	c.mu.Lock()
	c.excluded = norm
	var changed []domain.RepoPair
	out := make([]domain.RepoPair, 0, len(c.order))
	for _, key := range c.order {
		p, ok := c.pairs[key]
		if !ok {
			continue
		}
		nextExcluded := domain.IsRepoExcluded(p.Key, norm)
		if p.Excluded != nextExcluded {
			p.Excluded = nextExcluded
			c.pairs[key] = clonePair(p)
			changed = append(changed, clonePair(p))
		}
		out = append(out, clonePair(p))
	}
	c.mu.Unlock()

	for _, p := range changed {
		c.sink.Emit(EventRepoUpdated, p)
	}
	return out
}

// CachedPairs returns a deep-enough copy of the currently cached repo pairs in display order.
func (c *Comparator) CachedPairs() []domain.RepoPair {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]domain.RepoPair, 0, len(c.order))
	for _, key := range c.order {
		if p, ok := c.pairs[key]; ok {
			out = append(out, clonePair(p))
		}
	}
	return out
}

// GetPair returns a cloned snapshot of a single cached repository pair.
func (c *Comparator) GetPair(key string) (domain.RepoPair, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	p, ok := c.pairs[key]
	if !ok {
		return domain.RepoPair{}, false
	}
	return clonePair(p), true
}

// AttachGiteeRepo associates a newly created or updated Gitee repo with the cached pair,
// recomputes its status, and emits EventRepoUpdated.
func (c *Comparator) AttachGiteeRepo(key string, repo domain.Repo) {
	c.mu.Lock()
	pair, ok := c.pairs[key]
	if !ok {
		c.mu.Unlock()
		return
	}
	gt := repo
	pair.Gitee = &gt
	domain.ComputeRepoStatus(&pair)
	c.pairs[key] = clonePair(pair)
	snapshot := clonePair(pair)
	c.mu.Unlock()
	c.sink.Emit(EventRepoUpdated, snapshot)
}

// UpdateGitPreflight attaches scanned oversized Git blobs to the cached pair's pre-flight
// report, recomputes its status, and emits EventRepoUpdated.
func (c *Comparator) UpdateGitPreflight(key string, blobs []domain.OversizedBlob) {
	c.mu.Lock()
	pair, ok := c.pairs[key]
	if !ok {
		c.mu.Unlock()
		return
	}
	pair.Preflight = domain.EvaluatePreflight(pair.ReleaseDiff, blobs)
	domain.ComputeRepoStatus(&pair)
	c.pairs[key] = clonePair(pair)
	snapshot := clonePair(pair)
	c.mu.Unlock()
	c.sink.Emit(EventRepoUpdated, snapshot)
}

func clonePair(p domain.RepoPair) domain.RepoPair {
	out := p
	if p.GitHub != nil {
		gh := *p.GitHub
		out.GitHub = &gh
	}
	if p.Gitee != nil {
		gt := *p.Gitee
		out.Gitee = &gt
	}
	if p.Mapping != nil {
		m := *p.Mapping
		out.Mapping = &m
	}
	if p.Statuses != nil {
		out.Statuses = append([]domain.SyncStatus(nil), p.Statuses...)
	}
	return out
}
