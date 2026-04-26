// SPDX-FileCopyrightText: Amolith <amolith@secluded.site>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package client provides a configured Lunatask API client.
package client

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime/debug"

	"git.secluded.site/go-lunatask"
	"github.com/zalando/go-keyring"
)

const (
	keyringService = "lune"
	keyringUser    = "api-key"
)

// ErrNoToken indicates no access token is available.
var ErrNoToken = errors.New("no access token found; set LUNE_ACCESS_TOKEN or run 'lune init' to configure")

// New creates a Lunatask client using the access token from LUNE_ACCESS_TOKEN
// environment variable or system keyring. Environment variable takes precedence.
func New() (*lunatask.Client, error) {
	token, err := GetToken()
	if err != nil {
		return nil, err
	}

	if token == "" {
		return nil, ErrNoToken
	}

	return lunatask.NewClient(token, lunatask.UserAgent("lune/"+version())), nil
}

// GetToken returns the access token from LUNE_ACCESS_TOKEN environment variable
// or keyring/secret store. Environment variable takes precedence.
func GetToken() (string, error) {
	if token := os.Getenv("LUNE_ACCESS_TOKEN"); token != "" {
		return token, nil
	}

	token, err := keyring.Get(keyringService, keyringUser)
	if err == nil {
		return token, nil
	}

	// Keyring failed, try SecretStore
	store := NewSecretStore()
	return store.Get(keyringUser)
}

// SetToken stores the access token in the system keyring or SecretStore.
func SetToken(token string) error {
	err := keyring.Set(keyringService, keyringUser, token)
	if err == nil {
		return nil
	}

	// Keyring failed, save to SecretStore
	store := NewSecretStore()
	return store.Set(keyringUser, token)
}

// SecretStore implementation moved to client for simplicity or kept in db package.
// For now, I'll add a minimal version here or import it correctly.
type SecretStore struct {
	Path string
}

func NewSecretStore() *SecretStore {
	home, _ := os.UserHomeDir()
	return &SecretStore{
		Path: filepath.Join(home, ".config", "lune", "secrets.json"),
	}
}

func (s *SecretStore) Set(key, value string) error {
	data := make(map[string]string)
	if f, err := os.ReadFile(s.Path); err == nil {
		json.Unmarshal(f, &data)
	}
	data[key] = value
	f, _ := json.Marshal(data)
	os.MkdirAll(filepath.Dir(s.Path), 0700)
	return os.WriteFile(s.Path, f, 0600)
}

func (s *SecretStore) Get(key string) (string, error) {
	f, err := os.ReadFile(s.Path)
	if err != nil {
		return "", nil
	}
	data := make(map[string]string)
	json.Unmarshal(f, &data)
	return data[key], nil
}

// DeleteToken removes the access token from the system keyring and SecretStore.
func DeleteToken() error {
	keyring.Delete(keyringService, keyringUser)
	store := NewSecretStore()
	return store.Set(keyringUser, "")
}

// HasKeyringToken checks if an access token is stored in the keyring or SecretStore.
func HasKeyringToken() (bool, error) {
	_, err := keyring.Get(keyringService, keyringUser)
	if err == nil {
		return true, nil
	}

	// Keyring failed or not found, try SecretStore
	store := NewSecretStore()
	token, _ := store.Get(keyringUser)
	return token != "", nil
}

// version returns the module version from build info, or "dev" if unavailable.
func version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return "dev"
	}

	return info.Main.Version
}
