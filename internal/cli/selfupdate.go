package cli

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/laudro/cli/internal/exitcode"
	"github.com/laudro/cli/internal/update"
)

const (
	downloadTimeout = 5 * time.Minute
	maxDownload     = 100 << 20
)

func unavailable(format string, a ...any) error {
	return &cliError{exit: exitcode.Failed, code: "update_unavailable", msg: fmt.Sprintf(format, a...)}
}

func (a *app) updateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "update",
		Short: "Update laudro to the newest release",
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.runUpdate(cmd.Context(), a.asJSON(cmd))
		},
	}
}

var errRateLimited = errors.New("rate limited")

// releasesPage turns the GitHub API release URL into the release page; "" if it has another shape.
func releasesPage(apiURL string) string {
	u, err := url.Parse(apiURL)
	if err != nil || u.Scheme != "https" || u.Host != "api.github.com" {
		return ""
	}
	p := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(p) != 5 || p[0] != "repos" || p[1] == "" || p[2] == "" || p[3] != "releases" || p[4] != "latest" {
		return ""
	}
	return "https://github.com/" + p[1] + "/" + p[2] + "/releases/latest"
}

// redirectPolicy refuses a redirect to http unless the release list itself is on http.
func redirectPolicy(releasesURL string) func(*http.Request, []*http.Request) error {
	ru, _ := url.Parse(releasesURL)
	return func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		if req.URL.Scheme == "https" || (req.URL.Scheme == "http" && ru != nil && ru.Scheme == "http") {
			return nil
		}
		return errors.New("refused a redirect to a URL that is not https")
	}
}

func (a *app) installHint() string {
	if a.d.GOOS == "windows" {
		from := "the latest laudro-cli release on GitHub"
		if page := releasesPage(a.d.ReleasesURL); page != "" {
			from = page
		}
		return "Download laudro_windows_" + a.d.GOARCH + ".zip from " + from + " and replace laudro.exe."
	}
	if a.d.InstallURL == "" {
		return ""
	}
	return "curl -fsSL " + a.d.InstallURL + " | sh"
}

func (a *app) runUpdate(ctx context.Context, asJSON bool) error {
	if ctx == nil {
		ctx = context.Background()
	}
	cur := a.d.CurrentVersion
	if !update.IsPlainSemver(cur) || a.d.ReleasesURL == "" {
		msg := "This laudro is a source build (version " + cur + "). Build it again from source, or install a release"
		if h := a.installHint(); h != "" {
			msg += ": " + h
		} else {
			msg += "."
		}
		return unavailable("%s", msg)
	}
	body, err := a.download(ctx, a.d.ReleasesURL, 1<<20)
	if errors.Is(err, errRateLimited) {
		msg := "GitHub refused the request (rate limit). Try again in an hour"
		if h := a.installHint(); h != "" {
			msg += ", or " + h
		} else {
			msg += "."
		}
		return unavailable("%s", msg)
	}
	if err != nil {
		return unavailable("Could not read the release list: %v", err)
	}
	rel, err := update.ParseRelease(body)
	if err != nil {
		return unavailable("Could not read the release list: %v", err)
	}
	if !update.Newer(rel.Version, cur) {
		return a.reportUpdate(asJSON, false, cur, cur, "", fmt.Sprintf("laudro %s is the newest version.\n", cur))
	}
	goos, goarch := a.d.GOOS, a.d.GOARCH
	archive := "laudro_" + goos + "_" + goarch + ".tar.gz"
	binName := "laudro"
	if goos == "windows" {
		archive = "laudro_" + goos + "_" + goarch + ".zip"
		binName = "laudro.exe"
	}
	var archiveURL, sumsURL string
	for _, as := range rel.Assets {
		switch as.Name {
		case archive:
			archiveURL = as.URL
		case "checksums.txt":
			sumsURL = as.URL
		}
	}
	if archiveURL == "" {
		return unavailable("No laudro build for %s/%s in release %s.", goos, goarch, rel.Tag)
	}
	if sumsURL == "" {
		return unavailable("Release %s has no checksums.txt, so the download cannot be checked.", rel.Tag)
	}
	for _, u := range []string{archiveURL, sumsURL} {
		if err := a.checkAssetURL(u); err != nil {
			return err
		}
	}
	sums, err := a.download(ctx, sumsURL, 1<<20)
	if err != nil {
		return unavailable("Could not download checksums.txt: %v", err)
	}
	want := checksumFor(string(sums), archive)
	if want == "" {
		return unavailable("The checksum for %s is not in checksums.txt. Nothing was changed.", archive)
	}
	data, err := a.download(ctx, archiveURL, maxDownload)
	if err != nil {
		return unavailable("Could not download %s: %v", archive, err)
	}
	if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != want {
		return unavailable("The checksum of %s does not match. Nothing was changed.", archive)
	}
	bin, err := extract(data, goos == "windows", binName)
	if err != nil {
		return unavailable("Could not unpack %s: %v", archive, err)
	}
	exe, err := a.d.Executable()
	if err != nil {
		return unavailable("Cannot find the laudro file: %v", err)
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return unavailable("Cannot resolve the laudro file: %v", err)
	}
	if err := a.replace(exe, bin, goos == "windows"); err != nil {
		return err
	}
	return a.reportUpdate(asJSON, true, cur, rel.Version, exe, fmt.Sprintf("Updated laudro from %s to %s.\n", cur, rel.Version))
}

func (a *app) reportUpdate(asJSON, updated bool, from, to, path, text string) error {
	if asJSON {
		return a.printJSON(map[string]any{"updated": updated, "from": from, "to": to, "path": path})
	}
	_, err := io.WriteString(a.stdout, text)
	return err
}

func (a *app) checkAssetURL(u string) error {
	pu, err := url.Parse(u)
	if err != nil {
		return unavailable("The release has a bad download URL.")
	}
	ru, _ := url.Parse(a.d.ReleasesURL)
	if pu.Scheme == "https" || (pu.Scheme == "http" && ru != nil && ru.Scheme == "http") {
		return nil
	}
	return unavailable("The release has a download URL that is not https. Nothing was changed.")
}

func (a *app) download(ctx context.Context, u string, limit int64) ([]byte, error) {
	c := *a.d.HTTP
	c.Timeout = downloadTimeout
	c.CheckRedirect = redirectPolicy(a.d.ReleasesURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json, application/octet-stream")
	req.Header.Set("User-Agent", "laudro-cli/"+a.d.CurrentVersion)
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return nil, errRateLimited
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the server answered %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, errors.New("the file is too big")
	}
	return b, nil
}

func checksumFor(sums, name string) string {
	for _, line := range strings.Split(sums, "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			return strings.ToLower(f[0])
		}
	}
	return ""
}

// extract returns the entry `name` at the archive root.
func extract(data []byte, isZip bool, name string) ([]byte, error) {
	if isZip {
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return nil, err
		}
		for _, f := range zr.File {
			if f.Name != name || !f.Mode().IsRegular() {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return readLimited(rc)
		}
		return nil, fmt.Errorf("%s is not in the archive", name)
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%s is not in the archive", name)
		}
		if err != nil {
			return nil, err
		}
		if h.Typeflag == tar.TypeReg && strings.TrimPrefix(h.Name, "./") == name {
			return readLimited(tr)
		}
	}
}

func readLimited(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxDownload+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxDownload {
		return nil, errors.New("the file is too big")
	}
	return b, nil
}

// replace puts bin in place of exe. Every failure removes the temp file.
func (a *app) replace(exe string, bin []byte, windows bool) error {
	dir := filepath.Dir(exe)
	notWritable := func() error {
		if windows {
			return unavailable("laudro update could not replace laudro.exe (it may be in use or the folder is not writable). %s", a.installHint())
		}
		msg := "laudro update cannot write to " + dir + "."
		if h := a.installHint(); h != "" {
			msg += " Run the install command again: " + h
		}
		return unavailable("%s", msg)
	}
	tmp, err := os.CreateTemp(dir, ".laudro-update-*")
	if err != nil {
		return notWritable()
	}
	tmpName := tmp.Name()
	fail := func(e error) error {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return e
	}
	if _, err := tmp.Write(bin); err != nil {
		return fail(unavailable("Could not write the new file: %v", err))
	}
	if err := tmp.Sync(); err != nil {
		return fail(unavailable("Could not write the new file: %v", err))
	}
	if err := tmp.Close(); err != nil {
		return fail(unavailable("Could not write the new file: %v", err))
	}
	if err := os.Chmod(tmpName, 0o755); err != nil {
		return fail(unavailable("Could not write the new file: %v", err))
	}
	if windows {
		old := exe + ".old"
		_ = os.Remove(old)
		if err := os.Rename(exe, old); err != nil {
			return fail(notWritable())
		}
		if err := os.Rename(tmpName, exe); err != nil {
			_ = os.Rename(old, exe)
			return fail(notWritable())
		}
		return nil
	}
	if err := os.Rename(tmpName, exe); err != nil {
		return fail(notWritable())
	}
	return nil
}
