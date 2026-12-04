package scaffold

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/laudro/cli/internal/gen/deps"
)

const hint = "run `go generate ./...` and commit the result"

// generated runs the generator into a temp folder, the way `go generate` does, and returns the
// files it wrote. It downloads the inputs, so `go test -short` skips it.
func generated(t *testing.T) fs.FS {
	t.Helper()
	if testing.Short() {
		t.Skip("needs the network")
	}
	d, err := deps.Load("../../deps.json")
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "files")
	if err := deps.GenerateScaffold(d, "../..", deps.EnvFromOS(), out); err != nil {
		t.Fatal(err)
	}
	return os.DirFS(out)
}

func embeddedFiles(t *testing.T, fsys fs.FS) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(fsys, p)
		files[p] = b
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func compare(t *testing.T, what string, want, emb map[string][]byte) {
	t.Helper()
	var diffs []string
	for p, b := range want {
		e, ok := emb[p]
		switch {
		case !ok:
			diffs = append(diffs, "missing in embed: "+p)
		case !bytes.Equal(b, e):
			diffs = append(diffs, "differs: "+p)
		}
	}
	for p := range emb {
		if _, ok := want[p]; !ok {
			diffs = append(diffs, "not in deps.json inputs any more: "+p)
		}
	}
	if len(diffs) > 0 {
		sort.Strings(diffs)
		t.Fatalf("%s: embedded files are out of date (%d differences, first: %s). %s", what, len(diffs), diffs[0], hint)
	}
}

// TestEmbeddedFilesMatchDeps regenerates the embed from deps.json into a temp folder and compares
// it with the files in the binary, byte for byte, in both directions.
func TestEmbeddedFilesMatchDeps(t *testing.T) {
	want := embeddedFiles(t, generated(t))
	site, err := Site()
	if err != nil {
		t.Fatal(err)
	}
	skill, err := Skill()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]byte{}
	for p, b := range embeddedFiles(t, site) {
		got["site/"+p] = b
	}
	for p, b := range embeddedFiles(t, skill) {
		got["skill/"+p] = b
	}
	v, err := fs.ReadFile(files, "files/versions.json")
	if err != nil {
		t.Fatal(err)
	}
	got["versions.json"] = v
	compare(t, "deps.json inputs", want, got)
}

func TestEmbeddedVersionsMatchDeps(t *testing.T) {
	gen := generated(t)
	b, err := fs.ReadFile(gen, "versions.json")
	if err != nil {
		t.Fatal(err)
	}
	var want Versions
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	v, err := EmbeddedVersions()
	if err != nil {
		t.Fatal(err)
	}
	if v != want {
		t.Fatalf("embedded versions %+v, deps.json gives %+v. %s", v, want, hint)
	}
}

func TestSiteHasNoLocalPaths(t *testing.T) {
	site, err := Site()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"package.json", "tsconfig.json", "vitest.config.ts", "next.config.ts", ".gitignore"} {
		b, err := fs.ReadFile(site, name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if bytes.Contains(b, []byte("workspace:")) || bytes.Contains(b, []byte("link:")) || bytes.Contains(b, []byte("file:")) {
			t.Errorf("%s has a local package link: a generated site would break", name)
		}
		if bytes.Contains(b, []byte("../../")) {
			t.Errorf("%s points outside the folder (../../): a generated site would break", name)
		}
	}
}

func TestScaffoldHasNoRepoFiles(t *testing.T) {
	site, err := Site()
	if err != nil {
		t.Fatal(err)
	}
	skill, err := Skill()
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := fs.ReadFile(site, "package.json")
	if err != nil {
		t.Fatal(err)
	}
	var meta map[string]any
	if err := json.Unmarshal(pkg, &meta); err != nil {
		t.Fatal(err)
	}
	if _, ok := meta["license"]; ok {
		t.Errorf("site/package.json has a license field: a client site is the client's own code. %s", hint)
	}
	for what, fsys := range map[string]fs.FS{"site": site, "skill": skill} {
		for _, name := range []string{"LICENSE", "README.md", "CHANGELOG.md", "renovate.json", ".gitattributes", ".github"} {
			if _, err := fs.Stat(fsys, name); err == nil {
				t.Errorf("%s: %s must not be in the scaffold: `laudro init` would write it into a client site. %s", what, name, hint)
			}
		}
	}
}

// The site's pnpm-workspace.yaml comes from the template; `laudro init` writes it as it is.
func TestSiteHasPnpmWorkspace(t *testing.T) {
	site, err := Site()
	if err != nil {
		t.Fatal(err)
	}
	b, err := fs.ReadFile(site, "pnpm-workspace.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"packages:", "minimumReleaseAgeExclude:", `"@laudrohq/sdk"`, `"@laudrohq/site-kit"`, "peerDependencyRules:", `eslint: "10"`} {
		if !bytes.Contains(b, []byte(want)) {
			t.Errorf("site/pnpm-workspace.yaml lacks %s:\n%s", want, b)
		}
	}
}
