package version

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestGoreleaserStampsExistingSymbols checks that every -X flag in .goreleaser.yaml names this
// package under the module path of go.mod, and a variable that exists here. A module rename that
// misses the yaml would otherwise build a CLI with no version, API URL or update notice.
func TestGoreleaserStampsExistingSymbols(t *testing.T) {
	mod, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^module\s+(\S+)`).FindSubmatch(mod)
	if m == nil {
		t.Fatal("no module line in go.mod")
	}
	prefix := string(m[1]) + "/internal/version."
	yaml, err := os.ReadFile("../../.goreleaser.yaml")
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile("version.go")
	if err != nil {
		t.Fatal(err)
	}
	flags := regexp.MustCompile(`(?m)^\s*-\s+-X\s+(\S+?)=`).FindAllSubmatch(yaml, -1)
	if len(flags) == 0 {
		t.Fatal("no -X flags found in .goreleaser.yaml")
	}
	for _, f := range flags {
		sym := string(f[1])
		name, ok := strings.CutPrefix(sym, prefix)
		if !ok {
			t.Errorf("-X %s does not start with %s (module path of go.mod)", sym, prefix)
			continue
		}
		if !regexp.MustCompile(`(?m)^\s+` + regexp.QuoteMeta(name) + `\s+=`).Match(src) {
			t.Errorf("-X %s: no variable %s in version.go", sym, name)
		}
	}
}
