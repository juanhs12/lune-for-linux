// SPDX-FileCopyrightText: Amolith <amolith@secluded.site>
//
// SPDX-License-Identifier: AGPL-3.0-or-later

package db

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/nacl/secretbox"
)

// This is a placeholder for the actual decryption logic.
// In a real scenario, we'd need the exact salt and parameters Lunatask uses.
// Based on common E2EE patterns in Electron apps:
// 1. Master password + salt -> Argon2id -> Encryption Key
// 2. Encryption Key + Nonce -> NaCl SecretBox -> Decrypted Content

const (
	argonTime    = 1
	argonMemory  = 64 * 1024
	argonThreads = 4
	argonKeyLen  = 32
)

// Decrypt attempts to decrypt data using the master password.
func Decrypt(encryptedData []byte, masterPassword string, salt []byte) ([]byte, error) {
	key := argon2.IDKey([]byte(masterPassword), salt, argonTime, argonMemory, argonThreads, argonKeyLen)

	if len(encryptedData) < 24 {
		return nil, fmt.Errorf("data too short")
	}

	var nonce [24]byte
	copy(nonce[:], encryptedData[:24])
	cipherText := encryptedData[24:]

	var secretKey [32]byte
	copy(secretKey[:], key)

	decrypted, ok := secretbox.Open(nil, cipherText, &nonce, &secretKey)
	if !ok {
		return nil, fmt.Errorf("decryption failed (wrong password or corrupted data)")
	}

	return decrypted, nil
}

// SecretStore provides an alternative to system keyring for systems where it's unavailable.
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
	if _, err := os.Stat(s.Path); err == nil {
		f, _ := os.ReadFile(s.Path)
		json.Unmarshal(f, &data)
	}

	data[key] = value
	f, _ := json.Marshal(data)
	os.MkdirAll(filepath.Dir(s.Path), 0700)
	return os.WriteFile(s.Path, f, 0600)
}

func (s *SecretStore) Get(key string) (string, error) {
	if _, err := os.Stat(s.Path); err != nil {
		return "", nil
	}
	f, _ := os.ReadFile(s.Path)
	data := make(map[string]string)
	json.Unmarshal(f, &data)
	return data[key], nil
}
