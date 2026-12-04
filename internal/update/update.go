// Package update checks once a day whether a newer laudro CLI is out.
package update

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	// Interval is the shortest time between two checks.
	Interval = 24 * time.Hour
	// CacheFile is the name of the cache file in the config dir.
	CacheFile = "update-check.json"
	fetchTime = 5 * time.Second
)

var semver = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)$`)

// IsPlainSemver says whether v is X.Y.Z (no `v` prefix, no suffix).
func IsPlainSemver(v string) bool { return semver.MatchString(v) }

// Newer says whether a is a higher plain semver than b. Anything else is false.
func Newer(a, b string) bool {
	pa, pb := semver.FindStringSubmatch(a), semver.FindStringSubmatch(b)
	if pa == nil || pb == nil {
		return false
	}
	for i := 1; i <= 3; i++ {
		x, _ := strconv.Atoi(pa[i])
		y, _ := strconv.Atoi(pb[i])
		if x != y {
			return x > y
		}
	}
	return false
}

// Config is what a check needs.
type Config struct {
	ReleasesURL string
	Current     string
	Dir         string
	HTTP        *http.Client
	Now         func() time.Time
}

type cache struct {
	CheckedAt time.Time `json:"checkedAt"`
	Latest    string    `json:"latest"`
}

// Checker is a running check.
type Checker struct {
	cfg    Config
	cached string
	done   chan string
}

// Start reads the cache and, when it is older than 24 h, starts one fetch in the background.
func Start(cfg Config) *Checker {
	c := &Checker{cfg: cfg, done: make(chan string, 1)}
	if cfg.ReleasesURL == "" || !IsPlainSemver(cfg.Current) || cfg.Dir == "" {
		c.done <- ""
		return c
	}
	cur, _ := load(cfg.Dir)
	c.cached = cur.Latest
	now := cfg.Now()
	if !cur.CheckedAt.IsZero() && now.Sub(cur.CheckedAt) < Interval && !cur.CheckedAt.After(now) {
		c.done <- cur.Latest
		return c
	}
	// Pre-mark: if the process exits before the fetch ends, the next check may run after 1 h.
	save(cfg.Dir, cache{CheckedAt: now.Add(-Interval + time.Hour), Latest: cur.Latest})
	go func() {
		latest := fetch(cfg)
		if latest == "" {
			// A finished but failed fetch blocks the next check for the full 24 h.
			save(cfg.Dir, cache{CheckedAt: now, Latest: cur.Latest})
			c.done <- cur.Latest
			return
		}
		save(cfg.Dir, cache{CheckedAt: now, Latest: latest})
		c.done <- latest
	}()
	return c
}

// Latest waits at most wait for the check and returns the newest version when it is newer than the current one, else "".
func (c *Checker) Latest(wait time.Duration) string {
	latest := c.cached
	select {
	case latest = <-c.done:
	case <-time.After(wait):
	}
	if Newer(latest, c.cfg.Current) {
		return latest
	}
	return ""
}

func fetch(cfg Config) string {
	ctx, cancel := context.WithTimeout(context.Background(), fetchTime)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.ReleasesURL, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "laudro-cli/"+cfg.Current)
	resp, err := cfg.HTTP.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return ""
	}
	rel, err := ParseRelease(b)
	if err != nil {
		return ""
	}
	return rel.Version
}

// Asset is one file of a release.
type Asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
}

// Release is the part of the release JSON the CLI reads.
type Release struct {
	// Tag is `tag_name` as published, Version the same without a `v` prefix.
	Tag     string
	Version string
	Assets  []Asset
}

// ParseRelease reads the release JSON. The tag must be a plain semver (with an optional `v`).
func ParseRelease(b []byte) (Release, error) {
	var body struct {
		TagName string  `json:"tag_name"`
		Assets  []Asset `json:"assets"`
	}
	if err := json.Unmarshal(b, &body); err != nil {
		return Release{}, err
	}
	v := strings.TrimPrefix(body.TagName, "v")
	if !IsPlainSemver(v) {
		return Release{}, errors.New("release tag is not a plain version")
	}
	return Release{Tag: body.TagName, Version: v, Assets: body.Assets}, nil
}

func load(dir string) (cache, error) {
	var c cache
	b, err := os.ReadFile(filepath.Join(dir, CacheFile))
	if err != nil {
		return c, err
	}
	err = json.Unmarshal(b, &c)
	return c, err
}

func save(dir string, c cache) {
	b, err := json.Marshal(c)
	if err != nil {
		return
	}
	_ = os.MkdirAll(dir, 0o700)
	_ = os.WriteFile(filepath.Join(dir, CacheFile), b, 0o600)
}
