// Package packs holds the language packs of the site: one JSON file per language, the same files
// as @laudrohq/site-kit (dist/messages). `laudro lang add` and `laudro lang pull` write them into a
// site that does not use site-kit. The files are written here by `go generate` (inputs in deps.json); a test
// fails when they are out of date.
package packs

import (
	"embed"
	"io/fs"
	"sort"
	"strings"
)

//go:generate go run ../gen/deps/cmd -kind packs -out files

//go:embed files/*.json
var files embed.FS

// Get returns the pack of a language code, or false when there is none.
func Get(code string) ([]byte, bool) {
	if code == "" || strings.ContainsAny(code, "/\\.") {
		return nil, false
	}
	b, err := fs.ReadFile(files, "files/"+code+".json")
	return b, err == nil
}

// Has reports whether a pack exists for the code.
func Has(code string) bool {
	_, ok := Get(code)
	return ok
}

// Codes lists the language codes that have a pack, sorted.
func Codes() []string {
	es, _ := fs.ReadDir(files, "files")
	var out []string
	for _, e := range es {
		out = append(out, strings.TrimSuffix(e.Name(), ".json"))
	}
	sort.Strings(out)
	return out
}
