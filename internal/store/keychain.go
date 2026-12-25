package store

import (
	"errors"
	"fmt"
	"sync"

	"duogit/internal/domain"
	"github.com/zalando/go-keyring"
)

const keyringService = "com.duogit.app"

// CredentialStore abstracts platform token persistence so tests never touch the OS Keychain.
type CredentialStore interface {
	GetToken(platform domain.Platform) (string, error)
	SetToken(platform domain.Platform, token string) error
	DeleteToken(platform domain.Platform) error
}

func tokenAccountKey(platform domain.Platform) (string, error) {
	switch platform {
	case domain.PlatformGitHub:
		return "github_pat", nil
	case domain.PlatformGitee:
		return "gitee_token", nil
	default:
		return "", fmt.Errorf("unknown platform: %s", platform)
	}
}

// KeyringStore stores tokens in the OS credential store (macOS Keychain) via go-keyring.
type KeyringStore struct {
	service string
}

// NewKeyringStore creates a KeyringStore bound to DuoGit's Keychain service name.
func NewKeyringStore() *KeyringStore {
	return &KeyringStore{service: keyringService}
}

func (k *KeyringStore) GetToken(platform domain.Platform) (string, error) {
	key, err := tokenAccountKey(platform)
	if err != nil {
		return "", err
	}
	secret, err := keyring.Get(k.service, key)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read keychain token for %s: %w", platform, err)
	}
	return secret, nil
}

func (k *KeyringStore) SetToken(platform domain.Platform, token string) error {
	key, err := tokenAccountKey(platform)
	if err != nil {
		return err
	}
	if err := keyring.Set(k.service, key, token); err != nil {
		return fmt.Errorf("save keychain token for %s: %w", platform, err)
	}
	return nil
}

func (k *KeyringStore) DeleteToken(platform domain.Platform) error {
	key, err := tokenAccountKey(platform)
	if err != nil {
		return err
	}
	err = keyring.Delete(k.service, key)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("delete keychain token for %s: %w", platform, err)
	}
	return nil
}

// MemoryCredentialStore is an in-memory CredentialStore implementation for unit tests.
type MemoryCredentialStore struct {
	mu     sync.RWMutex
	tokens map[domain.Platform]string
}

func NewMemoryCredentialStore() *MemoryCredentialStore {
	return &MemoryCredentialStore{tokens: make(map[domain.Platform]string)}
}

func (m *MemoryCredentialStore) GetToken(platform domain.Platform) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.tokens[platform], nil
}

func (m *MemoryCredentialStore) SetToken(platform domain.Platform, token string) error {
	if _, err := tokenAccountKey(platform); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tokens[platform] = token
	return nil
}

func (m *MemoryCredentialStore) DeleteToken(platform domain.Platform) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.tokens, platform)
	return nil
}
