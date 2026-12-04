package update

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func cfgFor(t *testing.T, url string) Config {
	return Config{ReleasesURL: url, Current: "0.2.0", Dir: t.TempDir(), HTTP: http.DefaultClient, Now: time.Now}
}

func server(t *testing.T, tag string, hits *int32) *httptest.Server {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(hits, 1)
		_, _ = w.Write([]byte(`{"tag_name":"` + tag + `"}`))
	}))
	t.Cleanup(s.Close)
	return s
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"0.3.0", "0.2.0", true}, {"0.2.0", "0.2.0", false}, {"0.10.0", "0.9.0", true}, {"0.1.0", "0.2.0", false}, {"dev", "0.1.0", false}, {"1.0.0-rc1", "0.1.0", false}} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q,%q)=%v", c.a, c.b, got)
		}
	}
}

func TestNewerVersionFoundAndCached(t *testing.T) {
	var hits int32
	s := server(t, "v0.3.0", &hits)
	cfg := cfgFor(t, s.URL)
	if got := Start(cfg).Latest(2 * time.Second); got != "0.3.0" {
		t.Fatalf("got %q", got)
	}
	if got := Start(cfg).Latest(2 * time.Second); got != "0.3.0" {
		t.Fatalf("cached got %q", got)
	}
	if n := atomic.LoadInt32(&hits); n != 1 {
		t.Fatalf("hits=%d, want 1", n)
	}
	cfg.Now = func() time.Time { return time.Now().Add(25 * time.Hour) }
	Start(cfg).Latest(2 * time.Second)
	if n := atomic.LoadInt32(&hits); n != 2 {
		t.Fatalf("hits=%d after 25h, want 2", n)
	}
}

func TestFailedFetchWritesCheckedAt(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) }))
	defer s.Close()
	cfg := cfgFor(t, s.URL)
	if got := Start(cfg).Latest(2 * time.Second); got != "" {
		t.Fatalf("got %q", got)
	}
	c, err := load(cfg.Dir)
	if err != nil || c.CheckedAt.IsZero() {
		t.Fatalf("no checkedAt: %v %+v", err, c)
	}
	if _, err := os.Stat(filepath.Join(cfg.Dir, CacheFile)); err != nil {
		t.Fatal(err)
	}
}

func TestSlowServerDoesNotDelay(t *testing.T) {
	release := make(chan struct{})
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		select {
		case <-release:
		case <-time.After(3 * time.Second):
		}
	}))
	t.Cleanup(s.Close) // registered first, so it runs last
	start := time.Now()
	c := Start(cfgFor(t, s.URL))
	// Runs before s.Close (which waits for the handler) and the TempDir cleanup: release the handler, then wait until
	// the background goroutine has written the cache.
	t.Cleanup(func() {
		close(release)
		select {
		case <-c.done:
		case <-time.After(5 * time.Second):
			t.Error("fetch did not finish")
		}
	})
	got := c.Latest(300 * time.Millisecond)
	if got != "" || time.Since(start) > time.Second {
		t.Fatalf("got %q after %v", got, time.Since(start))
	}
}

func TestOffWithoutURLOrSemver(t *testing.T) {
	var hits int32
	s := server(t, "v9.9.9", &hits)
	cfg := cfgFor(t, "")
	if Start(cfg).Latest(50*time.Millisecond) != "" {
		t.Fatal("empty url")
	}
	cfg = cfgFor(t, s.URL)
	cfg.Current = "dev"
	if Start(cfg).Latest(50*time.Millisecond) != "" || atomic.LoadInt32(&hits) != 0 {
		t.Fatal("dev build checked")
	}
}

func TestUnfinishedFetchAllowsRecheckAfterOneHour(t *testing.T) {
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { <-release }))
	t.Cleanup(slow.Close) // registered first, so it runs last
	base := time.Now()
	cfg := cfgFor(t, slow.URL)
	cfg.Now = func() time.Time { return base }
	c := Start(cfg)
	// Runs before slow.Close (which waits for the handler) and the TempDir cleanup: release the handler, then wait until
	// the background goroutine has written the cache.
	t.Cleanup(func() {
		close(release)
		select {
		case <-c.done:
		case <-time.After(5 * time.Second):
			t.Error("first fetch did not finish")
		}
	})
	if got := c.Latest(100 * time.Millisecond); got != "" {
		t.Fatalf("got %q", got)
	}
	cur, err := load(cfg.Dir)
	if err != nil || !cur.CheckedAt.Equal(base.Add(-Interval+time.Hour)) {
		t.Fatalf("pre-mark wrong: %v %+v", err, cur)
	}
	var hits int32
	fast := server(t, "v0.3.0", &hits)
	cfg.HTTP = http.DefaultClient
	cfg.ReleasesURL = fast.URL
	cfg.Now = func() time.Time { return base.Add(30 * time.Minute) }
	Start(cfg).Latest(100 * time.Millisecond)
	if n := atomic.LoadInt32(&hits); n != 0 {
		t.Fatalf("checked again after 30 min, hits=%d", n)
	}
	cfg.Now = func() time.Time { return base.Add(time.Hour) }
	if got := Start(cfg).Latest(2 * time.Second); got != "0.3.0" || atomic.LoadInt32(&hits) != 1 {
		t.Fatalf("got %q hits=%d after 1h", got, atomic.LoadInt32(&hits))
	}
}

func TestFailedFetchBlocksRecheckFor24h(t *testing.T) {
	var hits int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.WriteHeader(500)
	}))
	defer s.Close()
	base := time.Now()
	cfg := cfgFor(t, s.URL)
	cfg.Now = func() time.Time { return base }
	if got := Start(cfg).Latest(2 * time.Second); got != "" {
		t.Fatalf("got %q", got)
	}
	cur, _ := load(cfg.Dir)
	if !cur.CheckedAt.Equal(base) {
		t.Fatalf("checkedAt=%v, want %v", cur.CheckedAt, base)
	}
	cfg.Now = func() time.Time { return base.Add(23 * time.Hour) }
	if got := Start(cfg).Latest(2 * time.Second); got != "" || atomic.LoadInt32(&hits) != 1 {
		t.Fatalf("got %q hits=%d", got, atomic.LoadInt32(&hits))
	}
}

func TestParseRelease(t *testing.T) {
	r, err := ParseRelease([]byte(`{"tag_name":"v1.2.3","assets":[{"name":"a","browser_download_url":"https://x/a"}]}`))
	if err != nil || r.Version != "1.2.3" || r.Tag != "v1.2.3" || len(r.Assets) != 1 || r.Assets[0].URL != "https://x/a" {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := ParseRelease([]byte(`{"tag_name":"nightly"}`)); err == nil {
		t.Fatal("want an error for a non-semver tag")
	}
}
