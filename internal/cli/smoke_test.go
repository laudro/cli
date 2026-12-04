package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestInitSmoke runs `laudro init` against the fake API, then builds the new site for real:
// pnpm install with the template's lockfile, typecheck, unit tests and next build. It needs pnpm
// and the network, so it runs only with LAUDRO_SMOKE=1 (CI sets it).
func TestInitSmoke(t *testing.T) {
	if os.Getenv("LAUDRO_SMOKE") != "1" {
		t.Skip("set LAUDRO_SMOKE=1 to build a site with pnpm")
	}
	e := initEnv(t)
	dir := filepath.Join(t.TempDir(), "smoke-site")
	if code, out, errs := e.run("init", dir, "--resto", rid, "--no-install", "--no-git"); code != 0 {
		t.Fatalf("init: code=%d out=%q err=%q", code, out, errs)
	}
	env := append(os.Environ(),
		"CI=true",
		"LAUDRO_API_URL=https://api.example.com/v1",
		"LAUDRO_SITE_SECRET=smoke-only",
		"LAUDRO_SITE_ID=00000000-0000-4000-8000-000000000000",
		"LAUDRO_WEBHOOK_SECRET=smoke-only",
		"SITE_URL=https://example.com",
	)
	for _, args := range [][]string{
		{"pnpm", "install", "--frozen-lockfile"},
		{"pnpm", "typecheck"},
		{"pnpm", "test"},
		{"pnpm", "build"},
	} {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = dir
		cmd.Env = env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
	}
}
