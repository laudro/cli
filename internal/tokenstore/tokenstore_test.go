package tokenstore

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
)

var tok = Token{Token: "lcli_secret", TokenID: "id-1", ExpiresAt: time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)}

func TestKeychainRoundTrip(t *testing.T) {
	keyring.MockInit()
	dir := t.TempDir()
	s := New(dir)
	if _, err := s.Load("http://a"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	if err := s.Save("http://a", tok); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load("http://a")
	if err != nil || got.Token != tok.Token || got.TokenID != "id-1" || !got.ExpiresAt.Equal(tok.ExpiresAt) {
		t.Fatalf("got %+v, %v", got, err)
	}
	// Nothing on disk while the keychain works.
	if _, err := os.Stat(filepath.Join(dir, "credentials.json")); !os.IsNotExist(err) {
		t.Fatalf("file written: %v", err)
	}
	// Another api url does not collide.
	if _, err := s.Load("http://b"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("collision: %v", err)
	}
	if err := s.Delete("http://a"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load("http://a"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("not deleted: %v", err)
	}
}

func TestFileFallback(t *testing.T) {
	keyring.MockInitWithError(errors.New("no keychain"))
	base := t.TempDir()
	dir := filepath.Join(base, "laudro")
	s := New(dir)
	if err := s.Save("http://a", tok); err != nil {
		t.Fatal(err)
	}
	if err := s.Save("http://b", Token{Token: "lcli_other"}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load("http://a")
	if err != nil || got.Token != tok.Token {
		t.Fatalf("got %+v, %v", got, err)
	}
	if runtime.GOOS != "windows" {
		di, _ := os.Stat(dir)
		fi, _ := os.Stat(filepath.Join(dir, "credentials.json"))
		if di.Mode().Perm() != 0o700 {
			t.Errorf("dir perm = %o", di.Mode().Perm())
		}
		if fi.Mode().Perm() != 0o600 {
			t.Errorf("file perm = %o", fi.Mode().Perm())
		}
	}
	if err := s.Delete("http://a"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load("http://a"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("not deleted: %v", err)
	}
	if got, err := s.Load("http://b"); err != nil || got.Token != "lcli_other" {
		t.Fatalf("other entry lost: %+v %v", got, err)
	}
}

func TestDeleteMissingIsOK(t *testing.T) {
	keyring.MockInit()
	if err := New(t.TempDir()).Delete("http://nothing"); err != nil {
		t.Fatal(err)
	}
}

func TestSaveFallsBackWhenKeychainHangs(t *testing.T) {
	keyring.MockInitWithError(errors.New("no keychain for reads"))
	dir := t.TempDir()
	release := make(chan struct{})
	defer close(release)
	s := &store{dir: dir, timeout: 100 * time.Millisecond, set: func(_, _, _ string) error {
		<-release
		return nil
	}}
	start := time.Now()
	if err := s.Save("http://a", tok); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("Save took %s", d)
	}
	got, err := s.readFile()
	if err != nil || got["http://a"].Token != tok.Token {
		t.Fatalf("file: %+v %v", got, err)
	}
	if runtime.GOOS != "windows" {
		fi, _ := os.Stat(filepath.Join(dir, "credentials.json"))
		if fi.Mode().Perm() != 0o600 {
			t.Errorf("file perm = %o", fi.Mode().Perm())
		}
	}
}
