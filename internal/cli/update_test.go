package cli

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/laudro/cli/internal/update"
)

type updEnv struct {
	hits   int32
	srv    *httptest.Server
	dir    string
	tty    bool
	env    map[string]string
	delay  time.Duration
	status int
}

func newUpd(t *testing.T, tag string) *updEnv {
	u := &updEnv{dir: t.TempDir(), tty: true, env: map[string]string{}, status: 200}
	u.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&u.hits, 1)
		time.Sleep(u.delay)
		w.WriteHeader(u.status)
		_, _ = w.Write([]byte(`{"tag_name":"` + tag + `"}`))
	}))
	t.Cleanup(u.srv.Close)
	return u
}

func (u *updEnv) run(args ...string) (int, string, string) {
	d := Deps{
		Getenv:         func(k string) string { return u.env[k] },
		HTTP:           u.srv.Client(),
		ReleasesURL:    u.srv.URL,
		InstallURL:     "https://dev.example.com/install.sh",
		CurrentVersion: "0.2.0",
		ConfigDir:      u.dir,
		IsTerminal:     func() bool { return u.tty },
	}
	var out, errb bytes.Buffer
	code := ExecuteWith(d, args, &out, &errb)
	return code, out.String(), errb.String()
}

const noticeLine = "A new laudro CLI is out: 0.3.0 (you have 0.2.0).\nUpdate: laudro update\n"

func TestUpdateNoticeAfterOutput(t *testing.T) {
	u := newUpd(t, "v0.3.0")
	code, out, errb := u.run("version")
	if code != 0 || !strings.Contains(out, "laudro") || errb != noticeLine {
		t.Fatalf("code=%d out=%q err=%q", code, out, errb)
	}
}

func TestUpdateNoticeAlsoOnFailure(t *testing.T) {
	u := newUpd(t, "v0.3.0")
	code, _, errb := u.run("version", "--nope")
	if code == 0 || !strings.HasSuffix(errb, noticeLine) || !strings.HasPrefix(errb, "laudro: ") {
		t.Fatalf("code=%d err=%q", code, errb)
	}
}

func TestUpdateSkipped(t *testing.T) {
	cases := map[string]func(u *updEnv) []string{
		"json":      func(u *updEnv) []string { return []string{"version", "--json"} },
		"ci":        func(u *updEnv) []string { u.env["CI"] = "true"; return []string{"version"} },
		"opt out":   func(u *updEnv) []string { u.env["LAUDRO_NO_UPDATE_CHECK"] = "1"; return []string{"version"} },
		"not a tty": func(u *updEnv) []string { u.tty = false; return []string{"version"} },
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			u := newUpd(t, "v0.3.0")
			args := setup(u)
			_, _, errb := u.run(args...)
			if errb != "" || atomic.LoadInt32(&u.hits) != 0 {
				t.Fatalf("err=%q hits=%d", errb, atomic.LoadInt32(&u.hits))
			}
		})
	}
	t.Run("dev build and no url", func(t *testing.T) {
		u := newUpd(t, "v0.3.0")
		d := Deps{Getenv: func(string) string { return "" }, ReleasesURL: u.srv.URL, CurrentVersion: "dev", ConfigDir: u.dir, IsTerminal: func() bool { return true }}
		var out, errb bytes.Buffer
		ExecuteWith(d, []string{"version"}, &out, &errb)
		d.CurrentVersion, d.ReleasesURL = "0.2.0", ""
		ExecuteWith(d, []string{"version"}, &out, &errb)
		if errb.String() != "" || atomic.LoadInt32(&u.hits) != 0 {
			t.Fatalf("err=%q hits=%d", errb.String(), atomic.LoadInt32(&u.hits))
		}
	})
}

func TestUpdateCacheStopsSecondFetch(t *testing.T) {
	u := newUpd(t, "v0.3.0")
	u.run("version")
	_, _, errb := u.run("version")
	if atomic.LoadInt32(&u.hits) != 1 || errb != noticeLine {
		t.Fatalf("hits=%d err=%q", atomic.LoadInt32(&u.hits), errb)
	}
}

func TestUpdateFailedFetchPrintsNothingAndIsNotRetried(t *testing.T) {
	u := newUpd(t, "v0.3.0")
	u.status = 500
	_, _, errb := u.run("version")
	u.run("version")
	if errb != "" || atomic.LoadInt32(&u.hits) != 1 {
		t.Fatalf("err=%q hits=%d", errb, atomic.LoadInt32(&u.hits))
	}
}

func TestUpdateSlowServerDoesNotDelay(t *testing.T) {
	u := newUpd(t, "v0.3.0")
	u.delay = 2 * time.Second
	start := time.Now()
	_, _, errb := u.run("version")
	// The background fetch outlives the command: wait for its cache write before TempDir cleanup.
	cacheFile := filepath.Join(u.dir, update.CacheFile)
	before, _ := os.ReadFile(cacheFile)
	t.Cleanup(func() {
		u.srv.Close()
		for i := 0; i < 500; i++ {
			if now, _ := os.ReadFile(cacheFile); string(now) != string(before) {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Error("background fetch did not write the cache")
	})
	if errb != "" || time.Since(start) > time.Second {
		t.Fatalf("err=%q took %v", errb, time.Since(start))
	}
}

func TestAPIErrorTexts(t *testing.T) {
	old := apiErrorFor(426, http.Header{}, []byte(`{"type":"https://x/problems/cli_outdated","title":"t","detail":"This laudro CLI (0.1.0) is too old. This API needs 0.2.0 or newer."}`), "https://api.example.com")
	if old.code != "cli_outdated" || old.msg != "This laudro CLI (0.1.0) is too old. This API needs 0.2.0 or newer.\nUpdate: laudro update" {
		t.Fatalf("%+v", old)
	}
	rnf := apiErrorFor(404, http.Header{}, []byte(`{"type":"https://x/problems/route_not_found","title":"Route not found"}`), "https://api.example.com")
	want := "This command needs a newer Laudro API than https://api.example.com. The API may still be updating: try again in a few minutes."
	if rnf.code != "route_not_found" || rnf.msg != want {
		t.Fatalf("%+v", rnf)
	}
}
