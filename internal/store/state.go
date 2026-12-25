package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// RepoSyncRecord tracks the last known successful sync metadata for a repository.
type RepoSyncRecord struct {
	LastSyncedAt string `json:"lastSyncedAt"`
	LastHeadSHA  string `json:"lastHeadSha,omitempty"`
}

// StateStore persists non-secret sync metadata in state.json.
type StateStore struct {
	mu   sync.RWMutex
	path string
}

// NewStateStore creates a StateStore rooted at configDir.
func NewStateStore(configDir string) (*StateStore, error) {
	if configDir == "" {
		dir, err := DefaultConfigDir()
		if err != nil {
			return nil, err
		}
		configDir = dir
	}
	return &StateStore{path: filepath.Join(configDir, "state.json")}, nil
}

// Load returns all saved sync records.
func (s *StateStore) Load() (map[string]RepoSyncRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.loadLocked()
}

// RecordSync updates and atomically persists the sync record for repoKey.
func (s *StateStore) RecordSync(repoKey string, rec RepoSyncRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.loadLocked()
	if err != nil {
		return err
	}
	all[repoKey] = rec
	return writeJSONAtomic(s.path, all)
}

func (s *StateStore) loadLocked() (map[string]RepoSyncRecord, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return make(map[string]RepoSyncRecord), nil
	}
	if err != nil {
		return nil, fmt.Errorf("read state %s: %w", s.path, err)
	}
	var out map[string]RepoSyncRecord
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("parse state %s: %w", s.path, err)
	}
	if out == nil {
		out = make(map[string]RepoSyncRecord)
	}
	return out, nil
}
