package store

import (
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
