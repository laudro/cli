package deps

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type entry struct {
	name string
	body string
	typ  byte // 0 = regular file
	link string
}

func tgz(t *testing.T, entries []entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Mode: 0o644, Size: int64(len(e.body)), Typeflag: tar.TypeReg}
		if e.typ != 0 {
			h.Typeflag = e.typ
			h.Linkname = e.link
			h.Size = 0
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Size > 0 {
			if _, err := tw.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func sri(b []byte) string {
	h := sha512.Sum512(b)
	return "sha512-" + base64.StdEncoding.EncodeToString(h[:])
}

func hex256(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func serve(t *testing.T, routes map[string][]byte) Env {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, ok := routes[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(b)
	}))
	t.Cleanup(srv.Close)
	return Env{NPMRegistry: srv.URL, GitHubBase: srv.URL, GitHubReleases: srv.URL, Client: srv.Client()}
}

func TestNPMSource(t *testing.T) {
	tarball := tgz(t, []entry{
		{name: "package/package.json", body: `{"version":"1.2.3"}`},
		{name: "package/dist/messages/en.json", body: `{"a":1}`},
		{name: "package/dist/messages/et.json", body: `{"a":2}`},
		{name: "package/dist/other.js", body: "x"},
	})
	env := serve(t, map[string][]byte{"/@laudrohq/site-kit/-/site-kit-1.2.3.tgz": tarball})
	src := Source{NPM: "@laudrohq/site-kit", Version: "1.2.3", Integrity: sri(tarball), Dir: "dist/messages"}
	files, err := fetchTree(src, t.TempDir(), env)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || string(files["en.json"]) != `{"a":1}` {
		t.Fatalf("files = %v", files)
	}
}

func TestNPMIntegrityMismatchWritesNothing(t *testing.T) {
	tarball := tgz(t, []entry{{name: "package/SKILL.md", body: "hi"}})
	env := serve(t, map[string][]byte{"/@laudrohq/skill/-/skill-1.0.0.tgz": tarball, "/s/-/s-1.0.0.tgz": tarball})
	other := sri([]byte("not the tarball"))
	d := Deps{Site: Source{NPM: "s", Version: "1.0.0", Integrity: sri(tarball)}, Skill: Source{NPM: "@laudrohq/skill", Version: "1.0.0", Integrity: other}}
	out := filepath.Join(t.TempDir(), "files")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(out, "keep.txt")
	if err := os.WriteFile(keep, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := GenerateScaffold(d, t.TempDir(), env, out)
	if err == nil || !strings.Contains(err.Error(), "integrity") {
		t.Fatalf("want an integrity error, got %v", err)
	}
	if b, err := os.ReadFile(keep); err != nil || string(b) != "old" {
		t.Fatalf("existing output must stay untouched: %v", err)
	}
}

func TestGitHubSource(t *testing.T) {
	tarball := tgz(t, []entry{
		{name: "laudro-site-base-abc123/", typ: tar.TypeDir},
		{name: "laudro-site-base-abc123/package.json", body: "{}"},
		{name: "laudro-site-base-abc123/src/a.ts", body: "a"},
	})
	env := serve(t, map[string][]byte{"/laudro/site-base/tar.gz/refs/tags/v1.0.0": tarball})
	src := Source{GitHub: "laudro/site-base", Ref: "v1.0.0", SHA256: hex256(tarball)}
	files, err := fetchTree(src, t.TempDir(), env)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || string(files["src/a.ts"]) != "a" {
		t.Fatalf("files = %v", files)
	}
}

func TestGitHubReleaseAsset(t *testing.T) {
	tarball := tgz(t, []entry{
		{name: "site-base-0.1.0/", typ: tar.TypeDir},
		{name: "site-base-0.1.0/package.json", body: "{}"},
		{name: "site-base-0.1.0/src/a.ts", body: "a"},
	})
	env := serve(t, map[string][]byte{"/laudro/site-base/releases/download/v0.1.0/site-base-v0.1.0.tar.gz": tarball})
	src := Source{GitHub: "laudro/site-base", Ref: "v0.1.0", Asset: "site-base-v0.1.0.tar.gz", SHA256: hex256(tarball)}
	files, err := fetchTree(src, t.TempDir(), env)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || string(files["src/a.ts"]) != "a" {
		t.Fatalf("files = %v", files)
	}
	src.SHA256 = hex256([]byte("other"))
	if _, err := fetchTree(src, t.TempDir(), env); err == nil || !strings.Contains(err.Error(), "sha256") {
		t.Fatalf("want a sha256 error, got %v", err)
	}
}

func TestGitHubSHAMismatch(t *testing.T) {
	tarball := tgz(t, []entry{{name: "x-1/a", body: "a"}})
	env := serve(t, map[string][]byte{"/o/r/tar.gz/refs/tags/v1": tarball})
	src := Source{GitHub: "o/r", Ref: "v1", SHA256: hex256([]byte("other"))}
	if _, err := fetchTree(src, t.TempDir(), env); err == nil || !strings.Contains(err.Error(), "sha256") {
		t.Fatalf("want a sha256 error, got %v", err)
	}
}

func TestUnsafeEntriesRejected(t *testing.T) {
	cases := map[string][]entry{
		"traversal": {{name: "package/../evil.txt", body: "x"}},
		"deep":      {{name: "package/a/../../../evil.txt", body: "x"}},
		"absolute":  {{name: "/etc/evil", body: "x"}},
		"symlink":   {{name: "package/link", typ: tar.TypeSymlink, link: "/etc/passwd"}},
		"hardlink":  {{name: "package/link", typ: tar.TypeLink, link: "package/a"}},
		"outside":   {{name: "other/a.txt", body: "x"}},
	}
	for name, entries := range cases {
		t.Run(name, func(t *testing.T) {
			tarball := tgz(t, entries)
			env := serve(t, map[string][]byte{"/p/-/p-1.0.0.tgz": tarball})
			src := Source{NPM: "p", Version: "1.0.0", Integrity: sri(tarball)}
			if _, err := fetchTree(src, t.TempDir(), env); err == nil {
				t.Fatal("want an error")
			}
		})
	}
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func write(t *testing.T, root, name, body string) {
	t.Helper()
	p := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPathSourceCopiesGitFilesOnly(t *testing.T) {
	repo := t.TempDir()
	git(t, repo, "init", "-q")
	write(t, repo, "pkg/.gitignore", "node_modules\n")
	write(t, repo, "pkg/a.txt", "a")
	write(t, repo, "pkg/sub/b.txt", "b")
	write(t, repo, "pkg/node_modules/junk.js", "junk")
	write(t, repo, "pkg/new.txt", "new") // not yet added: still copied
	git(t, repo, "add", "pkg/.gitignore", "pkg/a.txt", "pkg/sub/b.txt")
	files, err := fetchTree(Source{Path: "pkg"}, repo, Env{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for k := range files {
		got = append(got, k)
	}
	if len(files) != 4 || files["sub/b.txt"] == nil || files["new.txt"] == nil || files["node_modules/junk.js"] != nil {
		t.Fatalf("files = %v", got)
	}
}

func TestScaffoldRules(t *testing.T) {
	repo := t.TempDir()
	git(t, repo, "init", "-q")
	write(t, repo, "site/LICENSE", "MIT-0")
	write(t, repo, "site/sub/LICENSE", "keep")
	for _, n := range []string{"README.md", "CHANGELOG.md", "renovate.json", ".gitattributes", ".github/workflows/ci.yml", ".github/CODEOWNERS"} {
		write(t, repo, "site/"+n, "repo only")
	}
	for _, n := range []string{".nvmrc", "pnpm-workspace.yaml", "pnpm-lock.yaml", "src/README.md"} {
		write(t, repo, "site/"+n, "keep")
	}
	write(t, repo, "site/package.json", "{\n  \"name\": \"s\",\n  \"license\": \"MIT-0\",\n  \"version\": \"0.0.0\"\n}\n")
	write(t, repo, "skill/SKILL.md", "skill")
	write(t, repo, "skill/references/a.md", "ref")
	for _, n := range []string{"LICENSE", "package.json", "README.md", "CHANGELOG.md"} {
		write(t, repo, "skill/"+n, "x")
	}
	write(t, repo, "sdk/package.json", `{"version":"0.1.0"}`)
	d := Deps{
		Site:  Source{Path: "site"},
		Skill: Source{Path: "skill"},
		Versions: VersionSources{
			SDK:     VersionSource{Path: "sdk"},
			SiteKit: VersionSource{Version: "2.0.0"},
		},
	}
	out := filepath.Join(t.TempDir(), "files")
	if err := GenerateScaffold(d, repo, Env{}, out); err != nil {
		t.Fatal(err)
	}
	read := func(n string) string {
		b, err := os.ReadFile(filepath.Join(out, n))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if got := read("site/package.json"); got != "{\n  \"name\": \"s\",\n  \"version\": \"0.0.0\"\n}\n" {
		t.Fatalf("site package.json = %q", got)
	}
	if read("site/sub/LICENSE") != "keep" || read("skill/SKILL.md") != "skill" || read("skill/references/a.md") != "ref" {
		t.Fatal("wrong content")
	}
	for _, n := range []string{".nvmrc", "pnpm-workspace.yaml", "pnpm-lock.yaml", "src/README.md"} {
		if read("site/"+n) != "keep" {
			t.Errorf("site/%s must be written", n)
		}
	}
	for _, n := range []string{"site/README.md", "site/CHANGELOG.md", "site/renovate.json", "site/.gitattributes", "site/.github/workflows/ci.yml", "site/.github/CODEOWNERS", "site/LICENSE", "skill/LICENSE", "skill/package.json", "skill/README.md", "skill/CHANGELOG.md"} {
		if _, err := os.Stat(filepath.Join(out, n)); err == nil {
			t.Errorf("%s must not be written", n)
		}
	}
	if got := read("versions.json"); got != "{\n  \"sdk\": \"0.1.0\",\n  \"siteKit\": \"2.0.0\"\n}\n" {
		t.Fatalf("versions.json = %q", got)
	}
}

func TestScaffoldVersionsMatchSiteRanges(t *testing.T) {
	repo := t.TempDir()
	git(t, repo, "init", "-q")
	write(t, repo, "skill/SKILL.md", "skill")
	write(t, repo, "site/package.json", `{"dependencies":{"@laudrohq/sdk":"^1.0.0","@laudrohq/site-kit":"^2.0.0"}}`)
	d := Deps{
		Site:     Source{Path: "site"},
		Skill:    Source{Path: "skill"},
		Versions: VersionSources{SDK: VersionSource{Version: "1.0.0"}, SiteKit: VersionSource{Version: "2.0.0"}},
	}
	if err := GenerateScaffold(d, repo, Env{}, filepath.Join(t.TempDir(), "files")); err != nil {
		t.Fatalf("matching ranges: %v", err)
	}
	d.Versions.SiteKit.Version = "2.1.0"
	out := filepath.Join(t.TempDir(), "files")
	err := GenerateScaffold(d, repo, Env{}, out)
	if err == nil || !strings.Contains(err.Error(), "@laudrohq/site-kit") {
		t.Fatalf("want a range error for site-kit, got %v", err)
	}
	if _, statErr := os.Stat(out); statErr == nil {
		t.Fatal("a failed check must write nothing")
	}
}

func TestOpenAPIFile(t *testing.T) {
	tarball := tgz(t, []entry{
		{name: "package/package.json", body: "{}"},
		{name: "package/manage-openapi.json", body: `{"openapi":"3.1.0"}`},
		{name: "package/openapi.json", body: "{}"},
	})
	env := serve(t, map[string][]byte{"/@laudrohq/contracts/-/contracts-0.1.0.tgz": tarball})
	d := Deps{ManageOpenAPI: Source{NPM: "@laudrohq/contracts", Version: "0.1.0", Integrity: sri(tarball)}}
	out := filepath.Join(t.TempDir(), "manage-openapi.json")
	if err := GenerateOpenAPI(d, t.TempDir(), env, out); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(out); err != nil || string(b) != `{"openapi":"3.1.0"}` {
		t.Fatalf("got %q, %v", b, err)
	}
}

func TestPacksOnlyJSON(t *testing.T) {
	repo := t.TempDir()
	git(t, repo, "init", "-q")
	write(t, repo, "m/en.json", "{}")
	write(t, repo, "m/index.gen.ts", "x")
	write(t, repo, "m/sub/fi.json", "{}")
	out := filepath.Join(t.TempDir(), "files")
	if err := GeneratePacks(Deps{SitePacks: Source{Path: "m"}}, repo, Env{}, out); err != nil {
		t.Fatal(err)
	}
	ents, err := os.ReadDir(out)
	if err != nil || len(ents) != 1 || ents[0].Name() != "en.json" {
		t.Fatalf("entries = %v, err %v", ents, err)
	}
}

func TestLoadRejectsBadSources(t *testing.T) {
	dir := t.TempDir()
	load := func(body string) error {
		p := filepath.Join(dir, "deps.json")
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := Load(p)
		return err
	}
	ok := `{"site":{"path":"a"},"skill":{"path":"b"},"sitePacks":{"path":"c"},"manageOpenAPI":{"path":"e"},"versions":{"sdk":{"version":"1.0.0"},"siteKit":{"path":"d"}}}`
	if err := load(ok); err != nil {
		t.Fatal(err)
	}
	bad := map[string]string{
		"two sources": `{"site":{"path":"a","npm":"x","version":"1.0.0","integrity":"sha512-AA=="},"skill":{"path":"b"},"sitePacks":{"path":"c"},"versions":{"sdk":{"version":"1.0.0"},"siteKit":{"path":"d"}}}`,
		"no source":   `{"site":{},"skill":{"path":"b"},"sitePacks":{"path":"c"},"versions":{"sdk":{"version":"1.0.0"},"siteKit":{"path":"d"}}}`,
		"npm no hash": `{"site":{"npm":"x","version":"1.0.0"},"skill":{"path":"b"},"sitePacks":{"path":"c"},"versions":{"sdk":{"version":"1.0.0"},"siteKit":{"path":"d"}}}`,
		"gh no sha":   `{"site":{"github":"o/r","ref":"v1"},"skill":{"path":"b"},"sitePacks":{"path":"c"},"versions":{"sdk":{"version":"1.0.0"},"siteKit":{"path":"d"}}}`,
		"asset alone": `{"site":{"path":"a","asset":"x.tar.gz"},"skill":{"path":"b"},"sitePacks":{"path":"c"},"manageOpenAPI":{"path":"e"},"versions":{"sdk":{"version":"1.0.0"},"siteKit":{"path":"d"}}}`,
		"asset path":  `{"site":{"github":"o/r","ref":"v1","asset":"../x.tar.gz","sha256":"0000000000000000000000000000000000000000000000000000000000000000"},"skill":{"path":"b"},"sitePacks":{"path":"c"},"manageOpenAPI":{"path":"e"},"versions":{"sdk":{"version":"1.0.0"},"siteKit":{"path":"d"}}}`,
		"no openapi":  `{"site":{"path":"a"},"skill":{"path":"b"},"sitePacks":{"path":"c"},"versions":{"sdk":{"version":"1.0.0"},"siteKit":{"path":"d"}}}`,
		"unknown key": `{"site":{"path":"a","extra":1},"skill":{"path":"b"},"sitePacks":{"path":"c"},"versions":{"sdk":{"version":"1.0.0"},"siteKit":{"path":"d"}}}`,
	}
	for name, body := range bad {
		if err := load(body); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestTarCaps(t *testing.T) {
	t.Run("duplicate", func(t *testing.T) {
		b := tgz(t, []entry{{name: "package/a", body: "1"}, {name: "package/a", body: "2"}})
		if _, err := untar(b, "package"); err == nil || !strings.Contains(err.Error(), "duplicate") {
			t.Fatalf("want a duplicate error, got %v", err)
		}
	})
	t.Run("entry count", func(t *testing.T) {
		old := maxEntries
		maxEntries = 3
		defer func() { maxEntries = old }()
		var es []entry
		for i := 0; i < 4; i++ {
			es = append(es, entry{name: "package/f" + string(rune('a'+i)), body: "x"})
		}
		if _, err := untar(tgz(t, es), "package"); err == nil || !strings.Contains(err.Error(), "entries") {
			t.Fatalf("want an entry-count error, got %v", err)
		}
	})
	t.Run("total bytes", func(t *testing.T) {
		old := maxTotal
		maxTotal = 10
		defer func() { maxTotal = old }()
		es := []entry{{name: "package/a", body: "123456"}, {name: "package/b", body: "123456"}}
		if _, err := untar(tgz(t, es), "package"); err == nil || !strings.Contains(err.Error(), "total") {
			t.Fatalf("want a total-size error, got %v", err)
		}
	})
}
