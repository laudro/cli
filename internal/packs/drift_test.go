package packs

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/laudro/cli/internal/gen/deps"
)

const hint = "run `go generate ./...` and commit the result"

// TestEmbeddedPacksMatchDeps regenerates the packs from deps.json into a temp folder and compares
// them with the embedded ones, byte for byte, in both directions. It downloads the inputs, so
// `go test -short` skips it.
func TestEmbeddedPacksMatchDeps(t *testing.T) {
	if testing.Short() {
		t.Skip("needs the network")
	}
	d, err := deps.Load("../../deps.json")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "files")
	if err := deps.GeneratePacks(d, "../..", deps.EnvFromOS(), dir); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	src := map[string][]byte{}
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		src[strings.TrimSuffix(e.Name(), ".json")] = b
	}
	var diffs []string
	for code, b := range src {
		got, ok := Get(code)
		switch {
		case !ok:
			diffs = append(diffs, "missing in embed: "+code)
		case !bytes.Equal(b, got):
			diffs = append(diffs, "differs: "+code)
		}
	}
	for _, code := range Codes() {
		if _, ok := src[code]; !ok {
			diffs = append(diffs, "not in deps.json inputs any more: "+code)
		}
	}
	if len(diffs) > 0 {
		sort.Strings(diffs)
		t.Fatalf("embedded packs are out of date (%d differences, first: %s). %s", len(diffs), diffs[0], hint)
	}
}

func TestHasAndGet(t *testing.T) {
	if !Has("en") || !Has("et") || !Has("fi") {
		t.Fatal("en, et and fi packs must exist")
	}
	if Has("ja") || Has("../en") || Has("") {
		t.Fatal("unexpected pack")
	}
	if b, ok := Get("en"); !ok || len(b) == 0 {
		t.Fatal("en pack is empty")
	}
	if got := Codes(); len(got) < 2 || !sort.StringsAreSorted(got) {
		t.Fatalf("codes = %v", got)
	}
}
