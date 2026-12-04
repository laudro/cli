// Package tokenstore keeps the CLI token: in the OS keychain, or in a 0600 file when there is none.
package tokenstore

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/zalando/go-keyring"
)

// Service is the keychain service name. The account is the api url, so local and prod do not collide.
const Service = "laudro"

// ErrNotFound means no token is stored for the api url.
var ErrNotFound = errors.New("no stored token")

// Token is what login stores.
type Token struct {
	Token     string    `json:"token"`
	TokenID   string    `json:"tokenId"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// Store loads, saves and deletes the token of one api url.
type Store interface {
	Load(apiURL string) (Token, error)
	Save(apiURL string, t Token) error
	Delete(apiURL string) error
}

type store struct{ dir string }

// New returns the keychain store with a file fallback in dir (0700). Use DefaultDir for the real one.
func New(dir string) Store { return &store{dir: dir} }

// DefaultDir is os.UserConfigDir()/laudro.
func DefaultDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "laudro"), nil
}

func (s *store) file() string { return filepath.Join(s.dir, "credentials.json") }

func (s *store) Load(apiURL string) (Token, error) {
	if raw, err := keyring.Get(Service, apiURL); err == nil {
		var t Token
		if json.Unmarshal([]byte(raw), &t) == nil && t.Token != "" {
			return t, nil
		}
	}
	m, err := s.readFile()
	if err != nil {
		return Token{}, err
	}
	if t, ok := m[apiURL]; ok && t.Token != "" {
		return t, nil
	}
	return Token{}, ErrNotFound
}

func (s *store) Save(apiURL string, t Token) error {
	raw, err := json.Marshal(t)
	if err != nil {
		return err
	}
	if err := keyring.Set(Service, apiURL, string(raw)); err == nil {
		return s.dropFileEntry(apiURL)
	}
	m, err := s.readFile()
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	if m == nil {
		m = map[string]Token{}
	}
	m[apiURL] = t
	return s.writeFile(m)
}

func (s *store) Delete(apiURL string) error {
	// A missing entry or an unavailable keychain is fine: the file may still hold the token.
	_ = keyring.Delete(Service, apiURL)
	return s.dropFileEntry(apiURL)
}

func (s *store) dropFileEntry(apiURL string) error {
	m, err := s.readFile()
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		return err
	}
	if _, ok := m[apiURL]; !ok {
		return nil
	}
	delete(m, apiURL)
	return s.writeFile(m)
}

func (s *store) readFile() (map[string]Token, error) {
	raw, err := os.ReadFile(s.file())
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	m := map[string]Token{}
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return m, nil
}

func (s *store) writeFile(m map[string]Token) error {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.dir, "credentials-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.file())
}
