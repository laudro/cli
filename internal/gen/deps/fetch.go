package deps

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
)

const (
	maxDownload = 256 << 20
	maxFile     = 64 << 20
)

// Caps on one archive; variables so tests can lower them.
var (
	maxTotal   int64 = 256 << 20
	maxEntries       = 20000
)

// fetchTree returns the files of a source, keyed by slash path relative to the source (and its Dir).
func fetchTree(s Source, base string, env Env) (map[string][]byte, error) {
	var files map[string][]byte
	var err error
	switch {
	case s.Path != "":
		files, err = pathTree(filepath.Join(base, filepath.FromSlash(s.Path)), s.Dir)
	case s.NPM != "":
		files, err = npmTree(s, env)
	default:
		files, err = githubTree(s, env)
	}
	return files, err
}

// pathTree copies the files git would track in dir: tracked or new, never git-ignored, so no
// node_modules, .next or next-env.d.ts.
func pathTree(dir, sub string) (map[string][]byte, error) {
	if sub != "" {
		dir = filepath.Join(dir, filepath.FromSlash(sub))
	}
	cmd := exec.Command("git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-files in %s: %w (path sources need git)", dir, err)
	}
	files := map[string][]byte{}
	for _, name := range strings.Split(string(out), "\x00") {
		if name == "" {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			if os.IsNotExist(err) {
				continue // deleted but not yet staged
			}
			return nil, err
		}
		files[name] = b
	}
	return files, nil
}

func npmTree(s Source, env Env) (map[string][]byte, error) {
	short := s.NPM[strings.LastIndex(s.NPM, "/")+1:]
	u := strings.TrimRight(env.NPMRegistry, "/") + "/" + s.NPM + "/-/" + short + "-" + s.Version + ".tgz"
	body, err := download(u, env)
	if err != nil {
		return nil, fmt.Errorf("npm %s@%s: %w", s.NPM, s.Version, err)
	}
	if err := checkIntegrity(body, s.Integrity); err != nil {
		return nil, fmt.Errorf("npm %s@%s: %w", s.NPM, s.Version, err)
	}
	files, err := untar(body, "package")
	if err != nil {
		return nil, fmt.Errorf("npm %s@%s: %w", s.NPM, s.Version, err)
	}
	return subDir(files, s.Dir)
}

func githubTree(s Source, env Env) (map[string][]byte, error) {
	u := strings.TrimRight(env.GitHubBase, "/") + "/" + s.GitHub + "/tar.gz/refs/tags/" + url.PathEscape(s.Ref)
	if s.Asset != "" {
		u = strings.TrimRight(env.GitHubReleases, "/") + "/" + s.GitHub + "/releases/download/" + url.PathEscape(s.Ref) + "/" + url.PathEscape(s.Asset)
	}
	body, err := download(u, env)
	if err != nil {
		return nil, fmt.Errorf("github %s@%s: %w", s.GitHub, s.Ref, err)
	}
	sum := sha256.Sum256(body)
	if got := hex.EncodeToString(sum[:]); !strings.EqualFold(got, s.SHA256) {
		return nil, fmt.Errorf("github %s@%s: sha256 mismatch (got %s, want %s)", s.GitHub, s.Ref, got, s.SHA256)
	}
	files, err := untar(body, "")
	if err != nil {
		return nil, fmt.Errorf("github %s@%s: %w", s.GitHub, s.Ref, err)
	}
	return subDir(files, s.Dir)
}

func download(u string, env Env) ([]byte, error) {
	client := env.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Get(u)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", u, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxDownload+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxDownload {
		return nil, fmt.Errorf("GET %s: larger than %d bytes", u, maxDownload)
	}
	return b, nil
}

// checkIntegrity checks an SSRI string (sha512 only; several space-separated hashes pass when one matches).
func checkIntegrity(b []byte, integrity string) error {
	sum := sha512.Sum512(b)
	got := base64.StdEncoding.EncodeToString(sum[:])
	for _, h := range strings.Fields(integrity) {
		if want, ok := strings.CutPrefix(h, "sha512-"); ok && want == got {
			return nil
		}
	}
	return fmt.Errorf("integrity mismatch (got sha512-%s, want %s)", got, integrity)
}

// untar reads a tar.gz that was already checked. With prefix set, every entry must sit under it
// (npm: "package"); otherwise the first path part (GitHub's top folder) is stripped. Only regular
// files and folders are accepted: a symlink, a hard link, a device or an unsafe path is an error.
func untar(b []byte, prefix string) (map[string][]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	files := map[string][]byte{}
	var total int64
	count := 0
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if count++; count > maxEntries {
			return nil, fmt.Errorf("more than %d entries", maxEntries)
		}
		switch h.Typeflag {
		case tar.TypeXGlobalHeader:
			continue
		case tar.TypeReg, tar.TypeDir:
		default:
			return nil, fmt.Errorf("entry %q: type %q is not allowed (no links or devices)", h.Name, h.Typeflag)
		}
		rel, err := safeRel(h.Name, prefix)
		if err != nil {
			return nil, err
		}
		if h.Typeflag == tar.TypeDir || rel == "" {
			continue
		}
		if h.Size > maxFile {
			return nil, fmt.Errorf("entry %q: too large", h.Name)
		}
		if _, dup := files[rel]; dup {
			return nil, fmt.Errorf("entry %q: duplicate name", h.Name)
		}
		data, err := io.ReadAll(io.LimitReader(tr, maxFile+1))
		if err != nil {
			return nil, err
		}
		if total += int64(len(data)); total > maxTotal {
			return nil, fmt.Errorf("total size of files is over %d bytes", maxTotal)
		}
		files[rel] = data
	}
	return files, nil
}

func safeRel(name, prefix string) (string, error) {
	if name == "" || strings.ContainsAny(name, "\\\x00") || strings.HasPrefix(name, "/") {
		return "", fmt.Errorf("entry %q: unsafe path", name)
	}
	for _, part := range strings.Split(name, "/") {
		if part == ".." {
			return "", fmt.Errorf("entry %q: unsafe path", name)
		}
	}
	clean := path.Clean(name)
	first, rest, _ := strings.Cut(clean, "/")
	if prefix != "" && first != prefix {
		return "", fmt.Errorf("entry %q: outside %s/", name, prefix)
	}
	if clean == "." || first == "." {
		return "", nil
	}
	return rest, nil
}

func subDir(files map[string][]byte, dir string) (map[string][]byte, error) {
	if dir == "" {
		return files, nil
	}
	dir = strings.Trim(path.Clean(dir), "/") + "/"
	out := map[string][]byte{}
	for k, v := range files {
		if rest, ok := strings.CutPrefix(k, dir); ok {
			out[rest] = v
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no files in %s", dir)
	}
	return out, nil
}
