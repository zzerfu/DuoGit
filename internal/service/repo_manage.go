package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"duogit/internal/domain"
	"duogit/internal/gitee"
	"golang.org/x/sync/errgroup"
)

// UpdateRepoInfo updates repository name, About (description/homepage), and visibility
// on "github", "gitee", or "both", then refreshes the bilateral repository list.
func (s *RepoService) UpdateRepoInfo(repoKey string, platform string, req domain.UpdateRepoInfoRequest) (RepoListResultDTO, error) {
	key := strings.TrimSpace(repoKey)
	target := strings.ToLower(strings.TrimSpace(platform))
	if key == "" {
		return RepoListResultDTO{}, fmt.Errorf("repoKey 不能为空")
	}
	if target != "github" && target != "gitee" && target != "both" {
		return RepoListResultDTO{}, fmt.Errorf("不支持的目标平台: %s", platform)
	}

	comp, err := s.rt.ensureComparator()
	if err != nil {
		return RepoListResultDTO{}, err
	}
	pair, ok := comp.GetPair(key)
	if !ok || pair.GitHub == nil {
		return RepoListResultDTO{}, domain.NewAppError("repo_not_found", fmt.Sprintf("未找到仓库 %s", key), "请先刷新双边仓库列表。", 0, domain.ErrNotFound)
	}

	ctx := s.baseContext()
	var renamedGHFullName string

	if target == "github" || target == "both" {
		ghClient, configured, err := s.rt.buildGitHubClient()
		if err != nil {
			return RepoListResultDTO{}, err
		}
		if !configured {
			return RepoListResultDTO{}, domain.NewAppError("github_not_configured", "尚未配置 GitHub PAT", "请在偏好设置中配置 GitHub PAT。", 0, domain.ErrNotConfigured)
		}
		ghReq := req
		if strings.TrimSpace(ghReq.Name) == "" {
			ghReq.Name = pair.GitHub.Name
		}
		updatedGH, err := ghClient.UpdateRepo(ctx, pair.GitHub.Owner, pair.GitHub.Name, ghReq)
		if err != nil {
			return RepoListResultDTO{}, err
		}
		if updatedGH.FullName != "" && !strings.EqualFold(updatedGH.FullName, pair.Key) {
			renamedGHFullName = updatedGH.FullName
		}
	}

	if target == "gitee" || target == "both" {
		if pair.Gitee == nil {
			if target == "gitee" {
				return RepoListResultDTO{}, domain.NewAppError("gitee_repo_missing", "Gitee 目标仓库尚未创建", "请先同步代码建仓后再编辑 Gitee 仓库信息。", 0, domain.ErrNotFound)
			}
		} else {
			gtClient, configured, err := s.rt.buildGiteeClient()
			if err != nil {
				return RepoListResultDTO{}, err
			}
			if !configured {
				return RepoListResultDTO{}, domain.NewAppError("gitee_not_configured", "尚未配置 Gitee 私人令牌", "请在偏好设置中配置 Gitee 令牌。", 0, domain.ErrNotConfigured)
			}
			gtName := strings.TrimSpace(req.Name)
			if gtName == "" {
				gtName = pair.Gitee.Name
			}
			gtPath := strings.TrimSpace(req.Path)
			if gtPath == "" {
				gtPath = pair.Gitee.Path
			}
			if _, err := gtClient.UpdateRepo(ctx, pair.Gitee.Owner, pair.Gitee.Path, gitee.UpdateRepoRequest{
				Name:        gtName,
				Path:        gtPath,
				Description: req.Description,
				Homepage:    req.Homepage,
				Private:     req.Private,
			}); err != nil {
				return RepoListResultDTO{}, err
			}
		}
	}

	// Keep custom mapping & exclusion keys aligned if the GitHub repo was renamed.
	if renamedGHFullName != "" {
		if cfg, loadErr := s.rt.loadConfig(); loadErr == nil {
			changed := false
			for i := range cfg.RepoMappings {
				if strings.EqualFold(cfg.RepoMappings[i].GitHubFullName, pair.Key) {
					cfg.RepoMappings[i].GitHubFullName = renamedGHFullName
					changed = true
				}
			}
			for i := range cfg.ExcludedRepos {
				if strings.EqualFold(cfg.ExcludedRepos[i], pair.Key) {
					cfg.ExcludedRepos[i] = renamedGHFullName
					changed = true
				}
			}
			if changed {
				_ = s.rt.config.Save(cfg)
			}
		}
	}

	return s.ListRepos()
}

// DeleteRemoteRepo permanently deletes a repository on "github" or "gitee" and refreshes the list.
func (s *RepoService) DeleteRemoteRepo(repoKey string, platform string) (RepoListResultDTO, error) {
	key := strings.TrimSpace(repoKey)
	target := strings.ToLower(strings.TrimSpace(platform))
	if key == "" {
		return RepoListResultDTO{}, fmt.Errorf("repoKey 不能为空")
	}

	comp, err := s.rt.ensureComparator()
	if err != nil {
		return RepoListResultDTO{}, err
	}
	pair, ok := comp.GetPair(key)
	if !ok || pair.GitHub == nil {
		return RepoListResultDTO{}, domain.NewAppError("repo_not_found", fmt.Sprintf("未找到仓库 %s", key), "请先刷新双边仓库列表。", 0, domain.ErrNotFound)
	}

	ctx := s.baseContext()
	switch target {
	case "github":
		ghClient, configured, err := s.rt.buildGitHubClient()
		if err != nil {
			return RepoListResultDTO{}, err
		}
		if !configured {
			return RepoListResultDTO{}, domain.ErrNotConfigured
		}
		if err := ghClient.DeleteRepo(ctx, pair.GitHub.Owner, pair.GitHub.Name); err != nil {
			return RepoListResultDTO{}, err
		}
	case "gitee":
		if pair.Gitee == nil {
			return RepoListResultDTO{}, domain.NewAppError("gitee_repo_missing", "Gitee 目标仓库不存在", "当前仓库尚未在 Gitee 配对。", 0, domain.ErrNotFound)
		}
		gtClient, configured, err := s.rt.buildGiteeClient()
		if err != nil {
			return RepoListResultDTO{}, err
		}
		if !configured {
			return RepoListResultDTO{}, domain.ErrNotConfigured
		}
		if err := gtClient.DeleteRepo(ctx, pair.Gitee.Owner, pair.Gitee.Path); err != nil {
			return RepoListResultDTO{}, err
		}
	default:
		return RepoListResultDTO{}, fmt.Errorf("不支持的删除平台: %s", platform)
	}

	return s.ListRepos()
}

// GetRepoReadme fetches and decodes the repository README from "github" or "gitee".
func (s *RepoService) GetRepoReadme(repoKey string, platform string) (domain.RepoReadme, error) {
	pair, err := s.requirePair(repoKey)
	if err != nil {
		return domain.RepoReadme{}, err
	}
	ctx := s.baseContext()
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "github":
		ghClient, configured, err := s.rt.buildGitHubClient()
		if err != nil {
			return domain.RepoReadme{}, err
		}
		if !configured {
			return domain.RepoReadme{}, domain.ErrNotConfigured
		}
		return ghClient.GetReadme(ctx, pair.GitHub.Owner, pair.GitHub.Name)
	case "gitee":
		if pair.Gitee == nil {
			return domain.RepoReadme{}, domain.NewAppError("gitee_repo_missing", "Gitee 目标仓库尚未创建", "请先同步代码建仓后再编辑 Gitee README。", 0, domain.ErrNotFound)
		}
		gtClient, configured, err := s.rt.buildGiteeClient()
		if err != nil {
			return domain.RepoReadme{}, err
		}
		if !configured {
			return domain.RepoReadme{}, domain.ErrNotConfigured
		}
		return gtClient.GetReadme(ctx, pair.Gitee.Owner, pair.Gitee.Path)
	default:
		return domain.RepoReadme{}, fmt.Errorf("不支持的平台: %s", platform)
	}
}

// SaveRepoReadme creates or updates the repository README on "github" or "gitee".
func (s *RepoService) SaveRepoReadme(repoKey string, platform string, req domain.UpdateReadmeRequest) (domain.RepoReadme, error) {
	pair, err := s.requirePair(repoKey)
	if err != nil {
		return domain.RepoReadme{}, err
	}
	ctx := s.baseContext()
	var saved domain.RepoReadme

	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "github":
		ghClient, configured, err := s.rt.buildGitHubClient()
		if err != nil {
			return domain.RepoReadme{}, err
		}
		if !configured {
			return domain.RepoReadme{}, domain.ErrNotConfigured
		}
		if strings.TrimSpace(req.Branch) == "" {
			req.Branch = pair.GitHub.DefaultBranch
		}
		saved, err = ghClient.UpdateReadme(ctx, pair.GitHub.Owner, pair.GitHub.Name, req)
		if err != nil {
			return domain.RepoReadme{}, err
		}
	case "gitee":
		if pair.Gitee == nil {
			return domain.RepoReadme{}, domain.NewAppError("gitee_repo_missing", "Gitee 目标仓库尚未创建", "请先同步代码建仓后再编辑 Gitee README。", 0, domain.ErrNotFound)
		}
		gtClient, configured, err := s.rt.buildGiteeClient()
		if err != nil {
			return domain.RepoReadme{}, err
		}
		if !configured {
			return domain.RepoReadme{}, domain.ErrNotConfigured
		}
		saved, err = gtClient.UpdateReadme(ctx, pair.Gitee.Owner, pair.Gitee.Path, req)
		if err != nil {
			return domain.RepoReadme{}, err
		}
	default:
		return domain.RepoReadme{}, fmt.Errorf("不支持的平台: %s", platform)
	}

	// Refresh branch HEAD asynchronously so bilateral status reflects the new commit.
	go func(k string) {
		if comp, e := s.rt.ensureComparator(); e == nil {
			_, _ = comp.RefreshRepoDetail(context.Background(), k)
		}
	}(pair.Key)

	return saved, nil
}

// ListRepoReleases returns full newest-first release lists from both GitHub and Gitee.
func (s *RepoService) ListRepoReleases(repoKey string) (domain.BilateralReleases, error) {
	pair, err := s.requirePair(repoKey)
	if err != nil {
		return domain.BilateralReleases{}, err
	}
	res := domain.BilateralReleases{
		GitHub: []domain.Release{},
		Gitee:  []domain.Release{},
	}

	ghClient, ghConfigured, err := s.rt.buildGitHubClient()
	if err != nil {
		return res, err
	}
	gtClient, gtConfigured, err := s.rt.buildGiteeClient()
	if err != nil {
		return res, err
	}

	eg, egCtx := errgroup.WithContext(s.baseContext())
	if ghConfigured && ghClient != nil {
		eg.Go(func() error {
			rels, err := ghClient.ListReleases(egCtx, pair.GitHub.Owner, pair.GitHub.Name)
			if err != nil {
				return err
			}
			sortReleasesNewestFirst(rels)
			res.GitHub = rels
			return nil
		})
	}
	if pair.Gitee != nil && gtConfigured && gtClient != nil {
		gtOwner := pair.Gitee.Owner
		gtPath := pair.Gitee.Path
		eg.Go(func() error {
			rels, err := gtClient.ListReleases(egCtx, gtOwner, gtPath)
			if err != nil {
				return err
			}
			for i := range rels {
				if assets, aErr := gtClient.ListAttachFiles(egCtx, gtOwner, gtPath, rels[i].ID); aErr == nil {
					rels[i].Assets = assets
				}
			}
			sortReleasesNewestFirst(rels)
			res.Gitee = rels
			return nil
		})
	}
	if err := eg.Wait(); err != nil {
		return res, err
	}
	return res, nil
}

// UpdateRepoRelease edits a release's title, notes, tag, or prerelease flag on "github" or "gitee".
func (s *RepoService) UpdateRepoRelease(repoKey string, platform string, releaseID int64, req domain.UpdateReleaseRequest) (domain.Release, error) {
	pair, err := s.requirePair(repoKey)
	if err != nil {
		return domain.Release{}, err
	}
	ctx := s.baseContext()
	var updated domain.Release

	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "github":
		ghClient, configured, err := s.rt.buildGitHubClient()
		if err != nil {
			return domain.Release{}, err
		}
		if !configured {
			return domain.Release{}, domain.ErrNotConfigured
		}
		updated, err = ghClient.UpdateRelease(ctx, pair.GitHub.Owner, pair.GitHub.Name, releaseID, req)
		if err != nil {
			return domain.Release{}, err
		}
	case "gitee":
		if pair.Gitee == nil {
			return domain.Release{}, domain.NewAppError("gitee_repo_missing", "Gitee 目标仓库不存在", "请先同步代码建仓。", 0, domain.ErrNotFound)
		}
		gtClient, configured, err := s.rt.buildGiteeClient()
		if err != nil {
			return domain.Release{}, err
		}
		if !configured {
			return domain.Release{}, domain.ErrNotConfigured
		}
		updated, err = gtClient.UpdateRelease(ctx, pair.Gitee.Owner, pair.Gitee.Path, releaseID, req)
		if err != nil {
			return domain.Release{}, err
		}
	default:
		return domain.Release{}, fmt.Errorf("不支持的平台: %s", platform)
	}

	go func(k string) {
		if comp, e := s.rt.ensureComparator(); e == nil {
			_, _ = comp.RefreshRepoDetail(context.Background(), k)
		}
	}(pair.Key)

	return updated, nil
}

// DeleteRepoRelease deletes a release on "github" or "gitee" and refreshes the repository diff.
func (s *RepoService) DeleteRepoRelease(repoKey string, platform string, releaseID int64) error {
	pair, err := s.requirePair(repoKey)
	if err != nil {
		return err
	}
	ctx := s.baseContext()

	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "github":
		ghClient, configured, err := s.rt.buildGitHubClient()
		if err != nil {
			return err
		}
		if !configured {
			return domain.ErrNotConfigured
		}
		if err := ghClient.DeleteRelease(ctx, pair.GitHub.Owner, pair.GitHub.Name, releaseID); err != nil {
			return err
		}
	case "gitee":
		if pair.Gitee == nil {
			return domain.NewAppError("gitee_repo_missing", "Gitee 目标仓库不存在", "当前仓库尚未在 Gitee 配对。", 0, domain.ErrNotFound)
		}
		gtClient, configured, err := s.rt.buildGiteeClient()
		if err != nil {
			return err
		}
		if !configured {
			return domain.ErrNotConfigured
		}
		if err := gtClient.DeleteRelease(ctx, pair.Gitee.Owner, pair.Gitee.Path, releaseID); err != nil {
			return err
		}
	default:
		return fmt.Errorf("不支持的平台: %s", platform)
	}

	if comp, e := s.rt.ensureComparator(); e == nil {
		_, _ = comp.RefreshRepoDetail(ctx, pair.Key)
	}
	return nil
}

func (s *RepoService) requirePair(repoKey string) (domain.RepoPair, error) {
	key := strings.TrimSpace(repoKey)
	if key == "" {
		return domain.RepoPair{}, fmt.Errorf("repoKey 不能为空")
	}
	comp, err := s.rt.ensureComparator()
	if err != nil {
		return domain.RepoPair{}, err
	}
	pair, ok := comp.GetPair(key)
	if !ok || pair.GitHub == nil {
		return domain.RepoPair{}, domain.NewAppError("repo_not_found", fmt.Sprintf("未找到仓库 %s", key), "请先刷新双边仓库列表。", 0, domain.ErrNotFound)
	}
	return pair, nil
}

func sortReleasesNewestFirst(rels []domain.Release) {
	sort.SliceStable(rels, func(i, j int) bool {
		ti := parseReleaseTime(rels[i])
		tj := parseReleaseTime(rels[j])
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		if rels[i].ID != rels[j].ID {
			return rels[i].ID > rels[j].ID
		}
		return rels[i].TagName > rels[j].TagName
	})
}

func parseReleaseTime(r domain.Release) time.Time {
	for _, raw := range []string{r.PublishedAt, r.CreatedAt} {
		if raw == "" {
			continue
		}
		if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
			return t
		}
		if t, err := time.Parse(time.RFC3339, raw); err == nil {
			return t
		}
	}
	return time.Time{}
}
