package domain

import "testing"

func TestPairRepos_PriorityAndNoDoubleClaim(t *testing.T) {
	gh := []Repo{
		{FullName: "alice/Alpha", Owner: "alice", Name: "Alpha", Path: "Alpha", PushedAt: "2026-12-02T00:00:00Z"},
		{FullName: "alice/beta", Owner: "alice", Name: "beta", Path: "beta", PushedAt: "2026-12-03T00:00:00Z"},
		{FullName: "alice/gamma", Owner: "alice", Name: "gamma", Path: "gamma", PushedAt: "2026-12-01T00:00:00Z"},
		{FullName: "alice/solo", Owner: "alice", Name: "solo", Path: "solo", PushedAt: "2026-12-04T00:00:00Z"},
	}
	gt := []Repo{
		{FullName: "alice-gt/alpha", Owner: "alice-gt", Name: "alpha", Path: "alpha", PushedAt: "2026-12-02T00:00:00Z"},
		{FullName: "alice-gt/beta-mirror", Owner: "alice-gt", Name: "Beta Mirror", Path: "beta-mirror", PushedAt: "2026-12-03T00:00:00Z"},
		{FullName: "alice-gt/gamma", Owner: "alice-gt", Name: "gamma", Path: "gamma", PushedAt: "2026-12-01T00:00:00Z"},
	}
	mappings := []RepoMapping{
		{GitHubFullName: "alice/beta", GiteeOwner: "alice-gt", GiteePath: "beta-mirror"},
		// Disabled mapping should be ignored.
		{GitHubFullName: "alice/solo", GiteeOwner: "alice-gt", GiteePath: "gamma", Disabled: true},
	}

	pairs := PairRepos(gh, gt, mappings)
	if len(pairs) != 4 {
		t.Fatalf("expected 4 pairs, got %d", len(pairs))
	}

	// Sorted by GitHub PushedAt descending: solo, beta, Alpha, gamma.
	wantOrder := []string{"alice/solo", "alice/beta", "alice/Alpha", "alice/gamma"}
	for i, want := range wantOrder {
		if pairs[i].Key != want {
			t.Errorf("pair[%d].Key = %q, want %q", i, pairs[i].Key, want)
		}
	}

	byKey := make(map[string]RepoPair)
	for _, p := range pairs {
		byKey[p.Key] = p
	}

	if byKey["alice/solo"].Gitee != nil || byKey["alice/solo"].Status != StatusGitHubOnly {
		t.Errorf("solo expected github_only, got gitee=%v status=%s", byKey["alice/solo"].Gitee, byKey["alice/solo"].Status)
	}
	if byKey["alice/beta"].Gitee == nil || byKey["alice/beta"].Gitee.Path != "beta-mirror" {
		t.Errorf("beta expected custom mapping to beta-mirror, got %+v", byKey["alice/beta"].Gitee)
	}
	if byKey["alice/Alpha"].Gitee == nil || byKey["alice/Alpha"].Gitee.Path != "alpha" {
		t.Errorf("Alpha expected case-insensitive match to alpha, got %+v", byKey["alice/Alpha"].Gitee)
	}
	if byKey["alice/gamma"].Gitee == nil || byKey["alice/gamma"].Gitee.Path != "gamma" {
		t.Errorf("gamma expected exact match to gamma, got %+v", byKey["alice/gamma"].Gitee)
	}
}

func TestPairRepos_NoDoubleClaim(t *testing.T) {
	gh := []Repo{
		{FullName: "alice/app", Owner: "alice", Name: "app", Path: "app"},
		{FullName: "alice/App", Owner: "alice", Name: "App", Path: "App"},
	}
	gt := []Repo{
		{FullName: "gt/app", Owner: "gt", Name: "app", Path: "app"},
	}
	pairs := PairRepos(gh, gt, nil)
	matched := 0
	for _, p := range pairs {
		if p.Gitee != nil {
			matched++
		}
	}
	if matched != 1 {
		t.Fatalf("expected exactly 1 claimed gitee repo, got %d", matched)
	}
}

func TestComputeRepoStatus_PriorityAndMultiLabels(t *testing.T) {
	pair := RepoPair{
		Key:    "alice/repo",
		GitHub: &Repo{HeadSHA: "aaaa", PushedAt: "2026-12-02T00:00:00Z"},
		Gitee:  &Repo{HeadSHA: "bbbb", PushedAt: "2026-12-01T00:00:00Z"},
		ReleaseDiff: &ReleaseDiff{
			MissingReleases: 1,
		},
		Preflight: &PreflightReport{
			HasAssetSizeRisk: true,
		},
	}
	ComputeRepoStatus(&pair)
	if pair.Status != StatusRiskExceeded {
		t.Fatalf("expected primary status risk_exceeded, got %s", pair.Status)
	}
	if !pair.CodeBehind {
		t.Fatalf("expected CodeBehind=true")
	}
	if len(pair.Statuses) != 3 {
		t.Fatalf("expected 3 statuses, got %v", pair.Statuses)
	}

	// Remove risk -> code_behind wins over missing_release.
	pair.Preflight = nil
	ComputeRepoStatus(&pair)
	if pair.Status != StatusCodeBehind {
		t.Fatalf("expected code_behind, got %s", pair.Status)
	}

	// Equal SHA -> missing_release wins.
	pair.Gitee.HeadSHA = "AAAA"
	ComputeRepoStatus(&pair)
	if pair.CodeBehind || pair.Status != StatusMissingRelease {
		t.Fatalf("expected missing_release and CodeBehind=false, got %s (%v)", pair.Status, pair.CodeBehind)
	}

	// Clear release diff -> synced.
	pair.ReleaseDiff = &ReleaseDiff{}
	ComputeRepoStatus(&pair)
	if pair.Status != StatusSynced {
		t.Fatalf("expected synced, got %s", pair.Status)
	}
}

func TestComputeRepoStatus_MatchingHeadSHAOverridesStaleGiteeEmpty(t *testing.T) {
	pair := RepoPair{
		Key:    "zzerfu/filo",
		GitHub: &Repo{HeadSHA: "38afa23", PushedAt: "2026-12-24T12:00:00Z"},
		Gitee:  &Repo{HeadSHA: "38afa23", Empty: true, PushedAt: ""},
		ReleaseDiff: &ReleaseDiff{
			MissingReleases: 0,
			MissingAssets:   0,
		},
	}
	ComputeRepoStatus(&pair)
	if pair.CodeBehind {
		t.Fatalf("expected CodeBehind=false when HeadSHA matches despite stale Gitee.Empty=true")
	}
	if pair.Status != StatusSynced {
		t.Fatalf("expected StatusSynced, got %s", pair.Status)
	}
}

func TestComputeReleaseDiff_ChronologicalDraftsAndIncrementalAssets(t *testing.T) {
	ghReleases := []Release{
		{
			ID:          3,
			TagName:     "v2.0.0",
			PublishedAt: "2026-12-03T00:00:00Z",
			Assets: []ReleaseAsset{
				{ID: 30, Name: "big.bin", Size: MaxReleaseAssetBytes + 1},
			},
		},
		{
			ID:          4,
			TagName:     "v2.1.0-draft",
			Draft:       true,
			PublishedAt: "2026-12-04T00:00:00Z",
		},
		{
			ID:          1,
			TagName:     "v1.0.0",
			PublishedAt: "",
			CreatedAt:   "2026-12-01T00:00:00Z",
			Assets: []ReleaseAsset{
				{ID: 10, Name: "app-darwin.zip", Size: 1024},
				{ID: 11, Name: "app-linux.tar.gz", Size: 2048},
				{ID: 12, Name: "checksums.txt", Size: 128},
			},
		},
		{
			ID:          2,
			TagName:     "v1.5.0",
			PublishedAt: "2026-12-02T00:00:00Z",
		},
	}

	giteeReleases := []Release{
		{
			ID:      100,
			TagName: "v1.0.0",
			Assets: []ReleaseAsset{
				{ID: 1001, Name: "app-darwin.zip", Size: 1024},
				{ID: 1002, Name: "app-linux.tar.gz", Size: 1000}, // size mismatch
			},
		},
	}

	diff := ComputeReleaseDiff(ghReleases, giteeReleases)
	if diff.SkippedDrafts != 1 || len(diff.DraftTags) != 1 || diff.DraftTags[0] != "v2.1.0-draft" {
		t.Fatalf("expected 1 skipped draft, got %d %v", diff.SkippedDrafts, diff.DraftTags)
	}
	if diff.MissingReleases != 2 {
		t.Fatalf("expected 2 missing releases, got %d", diff.MissingReleases)
	}
	if diff.MissingAssets != 3 {
		t.Fatalf("expected 3 missing assets (2 on v1.0.0 + 1 on v2.0.0), got %d", diff.MissingAssets)
	}
	if diff.ExistingAssetSum != 2024 {
		t.Fatalf("expected ExistingAssetSum=2024, got %d", diff.ExistingAssetSum)
	}

	// Verify strict newest-to-oldest order.
	wantTags := []string{"v2.0.0", "v1.5.0", "v1.0.0"}
	wantActions := []string{"create_release", "create_release", "patch_assets"}
	for i := range wantTags {
		if diff.Items[i].TagName != wantTags[i] || diff.Items[i].Action != wantActions[i] {
			t.Errorf("item[%d] = (%s, %s), want (%s, %s)", i, diff.Items[i].TagName, diff.Items[i].Action, wantTags[i], wantActions[i])
		}
	}

	if diff.Items[2].GiteeReleaseID != 100 {
		t.Errorf("expected GiteeReleaseID=100 for patch_assets, got %d", diff.Items[2].GiteeReleaseID)
	}
	reasons := map[string]string{}
	for _, m := range diff.Items[2].MissingAssets {
		reasons[m.Asset.Name] = m.Reason
	}
	if reasons["app-linux.tar.gz"] != "size_mismatch" || reasons["checksums.txt"] != "missing" {
		t.Errorf("unexpected missing asset reasons: %v", reasons)
	}
	if !diff.Items[0].MissingAssets[0].Oversized {
		t.Errorf("expected big.bin to be flagged oversized")
	}
}

func TestEvaluatePreflight_Boundaries(t *testing.T) {
	// Exact boundary values are allowed (strictly > triggers risk).
	exactDiff := &ReleaseDiff{
		ExistingAssetSum: MaxRepoAssetsTotalBytes - MaxReleaseAssetBytes,
		PendingAssetSum:  MaxReleaseAssetBytes,
		Items: []ReleaseSyncItem{
			{
				TagName: "v1.0.0",
				MissingAssets: []AssetDiffItem{
					{Asset: ReleaseAsset{Name: "exact.bin", Size: MaxReleaseAssetBytes}},
				},
			},
		},
	}
	exactReport := EvaluatePreflight(exactDiff, []OversizedBlob{{SHA: "abc", Size: MaxGitBlobBytes}})
	if exactReport.HasGitRisk || exactReport.HasAssetSizeRisk || exactReport.HasRepoTotalSizeRisk {
		t.Fatalf("expected no risk at exact boundary, got %+v", exactReport)
	}

	// Over boundary triggers all three flags.
	overDiff := &ReleaseDiff{
		ExistingAssetSum: MaxRepoAssetsTotalBytes,
		PendingAssetSum:  MaxReleaseAssetBytes + 1,
		Items: []ReleaseSyncItem{
			{
				TagName: "v2.0.0",
				MissingAssets: []AssetDiffItem{
					{Asset: ReleaseAsset{Name: "over.bin", Size: MaxReleaseAssetBytes + 1}},
				},
			},
		},
	}
	overReport := EvaluatePreflight(overDiff, []OversizedBlob{{SHA: "def", Path: "big.pak", Size: MaxGitBlobBytes + 1}})
	if !overReport.HasGitRisk || !overReport.HasAssetSizeRisk || !overReport.HasRepoTotalSizeRisk {
		t.Fatalf("expected all 3 risk flags true, got %+v", overReport)
	}
	if len(overReport.Warnings) != 3 {
		t.Fatalf("expected 3 warnings, got %v", overReport.Warnings)
	}
}

func TestExcludedRepos_NormalizeAndMatch(t *testing.T) {
	norm := NormalizeExcludedRepos([]string{" zzerfu/Alpha ", "", "ZZERFU/alpha", "beta"})
	if len(norm) != 2 || norm[0] != "zzerfu/Alpha" || norm[1] != "beta" {
		t.Fatalf("unexpected normalized excluded repos: %v", norm)
	}

	if !IsRepoExcluded("zzerfu/alpha", norm) {
		t.Fatalf("expected case-insensitive owner/repo match")
	}
	if !IsRepoExcluded("zzerfu/Beta", norm) {
		t.Fatalf("expected bare repo name match")
	}
	if IsRepoExcluded("zzerfu/gamma", norm) {
		t.Fatalf("unexpected match for non-excluded repo")
	}
}

func TestComputeReleaseDiff_RecognizesCompleteSplitUpload(t *testing.T) {
	gh := []Release{
		{
			ID:          1,
			TagName:     "v1.0.0",
			PublishedAt: "2026-12-01T00:00:00Z",
			Assets: []ReleaseAsset{
				{ID: 10, Name: "big.dmg", Size: 125 * 1000 * 1000}, // > 100MB
				{ID: 11, Name: "huge.tar", Size: 250 * 1000 * 1000},
				{ID: 12, Name: "compressible.tar", Size: 140 * 1000 * 1000},
			},
		},
	}

	// Case 1: big.dmg has complete 2-part split, compressible.tar has single .zip, huge.tar only has 1 partial part.
	gtPartial := []Release{
		{
			ID:      200,
			TagName: "v1.0.0",
			Assets: []ReleaseAsset{
				{ID: 1, Name: "big.dmg.zip.001", Size: DefaultSplitVolumeBytes},
				{ID: 2, Name: "big.dmg.zip.002", Size: 30 * 1000 * 1000},
				{ID: 3, Name: "compressible.tar.zip", Size: 42 * 1000 * 1000},
				{ID: 4, Name: "huge.tar.zip.001", Size: DefaultSplitVolumeBytes},
			},
		},
	}
	diff1 := ComputeReleaseDiff(gh, gtPartial)
	if diff1.MissingAssets != 1 || len(diff1.Items) != 1 || diff1.Items[0].MissingAssets[0].Asset.Name != "huge.tar" {
		t.Fatalf("expected only incomplete huge.tar pending, got %+v", diff1)
	}

	// Case 2: huge.tar has 2 full 95MB volumes (sum 190MB < 250MB source) -> still incomplete!
	gtTruncated := []Release{
		{
			ID:      200,
			TagName: "v1.0.0",
			Assets: []ReleaseAsset{
				{ID: 1, Name: "big.dmg.zip.001", Size: DefaultSplitVolumeBytes},
				{ID: 2, Name: "big.dmg.zip.002", Size: 30 * 1000 * 1000},
				{ID: 3, Name: "compressible.tar.zip", Size: 42 * 1000 * 1000},
				{ID: 4, Name: "huge.tar.zip.001", Size: DefaultSplitVolumeBytes},
				{ID: 5, Name: "huge.tar.zip.002", Size: DefaultSplitVolumeBytes},
			},
		},
	}
	diff2 := ComputeReleaseDiff(gh, gtTruncated)
	if diff2.MissingAssets != 1 || len(diff2.Items) != 1 || diff2.Items[0].MissingAssets[0].Asset.Name != "huge.tar" {
		t.Fatalf("expected truncated 2-volume huge.tar still pending, got %+v", diff2)
	}

	// Case 3: huge.tar completes with 3rd tail volume -> everything synced!
	gtComplete := []Release{
		{
			ID:      200,
			TagName: "v1.0.0",
			Assets: []ReleaseAsset{
				{ID: 1, Name: "big.dmg.zip.001", Size: DefaultSplitVolumeBytes},
				{ID: 2, Name: "big.dmg.zip.002", Size: 30 * 1000 * 1000},
				{ID: 3, Name: "compressible.tar.zip", Size: 42 * 1000 * 1000},
				{ID: 4, Name: "huge.tar.zip.001", Size: DefaultSplitVolumeBytes},
				{ID: 5, Name: "huge.tar.zip.002", Size: DefaultSplitVolumeBytes},
				{ID: 6, Name: "huge.tar.zip.003", Size: 60 * 1000 * 1000},
			},
		},
	}
	diff3 := ComputeReleaseDiff(gh, gtComplete)
	if diff3.MissingAssets != 0 || len(diff3.Items) != 0 {
		t.Fatalf("expected fully synced after 3rd volume uploaded, got %+v", diff3)
	}
}
