// Command cmd is run by `go generate` in internal/scaffold, internal/packs and internal/api:
//
//	go run ../gen/deps/cmd -kind scaffold -out files
//
// It reads deps.json at the repo root (override with -deps) and writes the embed folder or file.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/laudro/cli/internal/gen/deps"
)

func main() {
	depsFile := flag.String("deps", "../../deps.json", "path of deps.json")
	kind := flag.String("kind", "", "scaffold, packs or openapi")
	out := flag.String("out", "files", "folder to write")
	flag.Parse()
	if err := run(*depsFile, *kind, *out); err != nil {
		fmt.Fprintln(os.Stderr, "gen deps:", err)
		os.Exit(1)
	}
}

func run(depsFile, kind, out string) error {
	d, err := deps.Load(depsFile)
	if err != nil {
		return err
	}
	base := filepath.Dir(depsFile)
	env := deps.EnvFromOS()
	switch kind {
	case "scaffold":
		return deps.GenerateScaffold(d, base, env, out)
	case "packs":
		return deps.GeneratePacks(d, base, env, out)
	case "openapi":
		return deps.GenerateOpenAPI(d, base, env, out)
	}
	return fmt.Errorf("-kind must be scaffold, packs or openapi")
}
