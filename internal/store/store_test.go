package store

import (
	"os"
	"path/filepath"
	"testing"

	"duogit/internal/domain"
)

func TestConfigStore_RoundTripAndDefaults(t *testing.T) {
	dir := t.TempDir()
	cache := filepath.Join(dir, "cache")
	cs, err := NewConfigStore(dir, cache)
	if err != nil {
		t.Fatalf("NewConfigStore error: %v", err)
	}

	// Missing file returns defaults.
	cfg, err := cs.Load()
	if err != nil {
		t.Fatalf("Load defaults error: %v", err)
	}
	if cfg.CacheDir != cache || !cfg.CreatePrivateRepo || cfg.GitHubProxy.Mode != domain.ProxySystem {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}

	cfg.GitHubProxy = domain.ProxyConfig{Mode: domain.ProxyHTTP, Address: "http://127.0.0.1:7890"}
	cfg.GitTransport = domain.TransportSSH
	cfg.RepoMappings = []domain.RepoMapping{
		{GitHubFullName: "alice/a", GiteeOwner: "alice-gt", GiteePath: "a-mirror"},
	}
	if err := cs.Save(cfg); err != nil {
		t.Fatalf("Save error: %v", err)
	}

	loaded, err := cs.Load()
	if err != nil {
		t.Fatalf("Load saved error: %v", err)
	}
	if loaded.GitHubProxy.Address != "http://127.0.0.1:7890" || loaded.GitTransport != domain.TransportSSH {
		t.Fatalf("unexpected loaded config: %+v", loaded)
	}
	if len(loaded.RepoMappings) != 1 || loaded.RepoMappings[0].GiteePath != "a-mirror" {
		t.Fatalf("unexpected mappings: %+v", loaded.RepoMappings)
	}

	// Verify follow_source visibility mode & excluded repos round-trip cleanly.
	loaded.NewRepoVisibility = domain.RepoVisibilityFollowSource
	loaded.ExcludedRepos = []string{" alice/skip-me ", "ALICE/SKIP-ME", "legacy-tool"}
	if err := cs.Save(loaded); err != nil {
		t.Fatalf("Save follow_source error: %v", err)
	}
	reloaded, err := cs.Load()
	if err != nil {
		t.Fatalf("Reload error: %v", err)
	}
	if reloaded.NewRepoVisibility != domain.RepoVisibilityFollowSource {
		t.Fatalf("expected follow_source, got %q", reloaded.NewRepoVisibility)
	}
	if len(reloaded.ExcludedRepos) != 2 || reloaded.ExcludedRepos[0] != "alice/skip-me" || reloaded.ExcludedRepos[1] != "legacy-tool" {
		t.Fatalf("unexpected excluded repos round-trip: %v", reloaded.ExcludedRepos)
	}

	// Verify OversizedAssetPolicy defaults to split and round-trips skip <-> split cleanly.
	if reloaded.OversizedAssetPolicy != domain.OversizedPolicySplit || reloaded.SkipOversizedAssets {
		t.Fatalf("expected default split policy, got policy=%q skip=%v", reloaded.OversizedAssetPolicy, reloaded.SkipOversizedAssets)
	}
	reloaded.OversizedAssetPolicy = domain.OversizedPolicySkip
	if err := cs.Save(reloaded); err != nil {
		t.Fatalf("Save skip policy error: %v", err)
	}
	afterSkip, err := cs.Load()
	if err != nil {
		t.Fatalf("Load skip policy error: %v", err)
	}
	if afterSkip.OversizedAssetPolicy != domain.OversizedPolicySkip || !afterSkip.SkipOversizedAssets {
		t.Fatalf("expected skip policy synced, got policy=%q skip=%v", afterSkip.OversizedAssetPolicy, afterSkip.SkipOversizedAssets)
	}

	// Verify legacy config JSON without oversizedAssetPolicy migrates skipOversizedAssets accurately.
	if err := os.WriteFile(cs.Path(), []byte(`{"skipOversizedAssets": true}`), 0o600); err != nil {
		t.Fatalf("write legacy config: %v", err)
	}
	migratedSkip, err := cs.Load()
	if err != nil {
		t.Fatalf("load migrated skip config: %v", err)
	}
	if migratedSkip.OversizedAssetPolicy != domain.OversizedPolicySkip || !migratedSkip.SkipOversizedAssets {
		t.Fatalf("expected legacy skipOversizedAssets=true -> skip, got %+v", migratedSkip)
	}

	if err := os.WriteFile(cs.Path(), []byte(`{"skipOversizedAssets": false}`), 0o600); err != nil {
		t.Fatalf("write legacy config false: %v", err)
	}
	migratedSplit, err := cs.Load()
	if err != nil {
		t.Fatalf("load migrated split config: %v", err)
	}
	if migratedSplit.OversizedAssetPolicy != domain.OversizedPolicySplit || migratedSplit.SkipOversizedAssets {
		t.Fatalf("expected legacy skipOversizedAssets=false -> split, got %+v", migratedSplit)
	}
	if migratedSplit.ThemeMode != domain.ThemeSystem {
		t.Fatalf("expected default themeMode=system, got %q", migratedSplit.ThemeMode)
	}

	// Verify ThemeMode round-trips light & dark cleanly and invalid values normalize to system.
	for _, tc := range []struct {
		in   domain.ThemeMode
		want domain.ThemeMode
	}{
		{domain.ThemeLight, domain.ThemeLight},
		{domain.ThemeDark, domain.ThemeDark},
		{domain.ThemeSystem, domain.ThemeSystem},
		{domain.ThemeMode("unknown"), domain.ThemeSystem},
	} {
		migratedSplit.ThemeMode = tc.in
		if err := cs.Save(migratedSplit); err != nil {
			t.Fatalf("Save theme %q error: %v", tc.in, err)
		}
		got, err := cs.Load()
		if err != nil {
			t.Fatalf("Load theme %q error: %v", tc.in, err)
		}
		if got.ThemeMode != tc.want {
			t.Fatalf("ThemeMode(%q) = %q, want %q", tc.in, got.ThemeMode, tc.want)
		}
	}
}

func TestStateStore_RecordAndLoad(t *testing.T) {
	dir := t.TempDir()
	ss, err := NewStateStore(dir)
	if err != nil {
		t.Fatalf("NewStateStore error: %v", err)
	}

	records, err := ss.Load()
	if err != nil || len(records) != 0 {
		t.Fatalf("expected empty records, got %v err=%v", records, err)
	}

	rec := RepoSyncRecord{LastSyncedAt: "2026-12-25T10:00:00Z", LastHeadSHA: "abcdef"}
	if err := ss.RecordSync("alice/demo", rec); err != nil {
		t.Fatalf("RecordSync error: %v", err)
	}
	records, err = ss.Load()
	if err != nil {
		t.Fatalf("Load error: %v", err)
	}
	if records["alice/demo"] != rec {
		t.Fatalf("got %+v, want %+v", records["alice/demo"], rec)
	}
}

func TestMemoryCredentialStore(t *testing.T) {
	ms := NewMemoryCredentialStore()
	if err := ms.SetToken(domain.PlatformGitHub, "ghp_test"); err != nil {
		t.Fatalf("SetToken error: %v", err)
	}
	got, err := ms.GetToken(domain.PlatformGitHub)
	if err != nil || got != "ghp_test" {
		t.Fatalf("GetToken = %q, %v", got, err)
	}
	if err := ms.DeleteToken(domain.PlatformGitHub); err != nil {
		t.Fatalf("DeleteToken error: %v", err)
	}
	got, _ = ms.GetToken(domain.PlatformGitHub)
	if got != "" {
		t.Fatalf("expected empty token after delete, got %q", got)
	}
}
