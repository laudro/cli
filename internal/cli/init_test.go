package cli

import (
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/laudro/cli/internal/exitcode"
	"github.com/laudro/cli/internal/scaffold"
	"github.com/laudro/cli/internal/tokenstore"
)

const siteID = "55555555-5555-4555-8555-555555555555"

func initEnv(t *testing.T) *testEnv {
	e := newEnv(t)
	e.signIn()
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
		writeJSON(w, 201, siteResponse(siteSecret, false))
	}
	return e
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestInitHappyPath(t *testing.T) {
	e := initEnv(t)
	dir := filepath.Join(t.TempDir(), "My Cafe_Site")
	code, out, errs := e.run("init", dir, "--resto", rid, "--origin", "https://cafe.example.com")
	if code != exitcode.OK {
		t.Fatalf("code=%d out=%q err=%q", code, out, errs)
	}
	v, err := scaffold.EmbeddedVersions()
	if err != nil {
		t.Fatal(err)
	}
	pkg := readFile(t, filepath.Join(dir, "package.json"))
	for _, want := range []string{
		`"name": "my-cafe_site"`,
		`"@laudrohq/sdk": "^` + v.SDK + `"`,
		`"@laudrohq/site-kit": "^` + v.SiteKit + `"`,
	} {
		if !strings.Contains(pkg, want) {
			t.Errorf("package.json lacks %s:\n%s", want, pkg)
		}
	}
	if strings.Contains(pkg, "workspace:") || strings.Contains(pkg, "@laudro/site-base") {
		t.Errorf("package.json still has template parts:\n%s", pkg)
	}
	// Files from the template, and none of the template repo's own ones.
	for _, f := range []string{"AGENTS.md", ".gitignore", ".env.example", "next.config.ts", "tsconfig.json", "src/lib/laudro.ts", ".env.local"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("missing %s", f)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ".npmrc")); err == nil {
		t.Error(".npmrc must not be written: the packages are on public npm")
	}
	if strings.Contains(readFile(t, filepath.Join(dir, "tsconfig.json")), "../../") {
		t.Error("tsconfig points outside the folder")
	}
	// Skill in both places: written once, the second path is a symlink to it.
	for _, p := range []string{".claude/skills/laudro/SKILL.md", ".agents/skills/laudro/SKILL.md"} {
		if !strings.Contains(readFile(t, filepath.Join(dir, p)), "name: laudro") {
			t.Errorf("skill missing at %s", p)
		}
	}
	if lt, err := os.Readlink(filepath.Join(dir, ".claude/skills/laudro")); err != nil || lt != filepath.FromSlash("../../.agents/skills/laudro") {
		t.Errorf("claude skill should be a relative symlink, got %q err=%v", lt, err)
	}
	if st, err := os.Lstat(filepath.Join(dir, ".agents/skills/laudro")); err != nil || st.Mode()&os.ModeSymlink != 0 {
		t.Errorf(".agents skill must be the real folder")
	}
	// .env.local
	envPath := filepath.Join(dir, ".env.local")
	st, err := os.Stat(envPath)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Errorf(".env.local mode = %v", st.Mode().Perm())
	}
	env := readFile(t, envPath)
	for _, want := range []string{
		"LAUDRO_API_URL=" + e.srv.URL + "/v1\n",
		"LAUDRO_SITE_SECRET=" + siteSecret + "\n",
		"LAUDRO_SITE_ID=" + siteID + "\n",
		"LAUDRO_RESTO_ID=" + rid + "\n",
		"SITE_URL=https://cafe.example.com\n",
		"Local only: `laudro webhook send` signs with this value, and any value works locally. In production, use the site's signing secret: in the developer site, open the restaurant, then Sites, then Create secret (Replace secret if one is set).\nLAUDRO_WEBHOOK_SECRET=local-",
	} {
		if !strings.Contains(env, want) {
			t.Errorf(".env.local lacks %q:\n%s", want, env)
		}
	}
	// The site was created with an idempotency key and the domain from --origin.
	r := e.reqs[0]
	if r.Path != "/manage/v1/restaurants/"+rid+"/sites" || r.Key == "" || !strings.Contains(r.Body, `"domain":"cafe.example.com"`) {
		t.Fatalf("req = %+v", r)
	}
	if !strings.Contains(r.Body, `"bookingManagePath":"/{lang}/booking/{token}"`) {
		t.Fatalf("init must set the guest booking page path: %q", r.Body)
	}
	if len(e.installs) != 1 || !strings.HasSuffix(e.installs[0], " pnpm install") || !strings.HasPrefix(e.installs[0], dir+" ") {
		t.Fatalf("installs = %v", e.installs)
	}
	if !strings.Contains(out, "pnpm dev") {
		t.Errorf("out should say what next: %q", out)
	}
}

func TestInitNoInstallNextStep(t *testing.T) {
	e := initEnv(t)
	dir := filepath.Join(t.TempDir(), "site")
	code, out, errs := e.run("init", dir, "--resto", rid, "--no-install")
	if code != 0 {
		t.Fatalf("err=%s", errs)
	}
	if !strings.Contains(out, "Next: cd "+dir+" && pnpm install && laudro doctor && pnpm dev") {
		t.Errorf("--no-install next step: %q", out)
	}
}

func TestInitDefaultSiteURL(t *testing.T) {
	e := initEnv(t)
	dir := filepath.Join(t.TempDir(), "site")
	if code, _, errs := e.run("init", dir, "--resto", rid, "--no-install"); code != 0 {
		t.Fatalf("err=%s", errs)
	}
	if !strings.Contains(readFile(t, filepath.Join(dir, ".env.local")), "SITE_URL=http://localhost:3210\n") {
		t.Error("default SITE_URL")
	}
	if strings.Contains(e.reqs[0].Body, "domain") {
		t.Errorf("no --origin must not send a domain: %s", e.reqs[0].Body)
	}
}

func TestInitJSONHasNoSecret(t *testing.T) {
	e := initEnv(t)
	dir := filepath.Join(t.TempDir(), "site")
	code, out, errs := e.run("init", dir, "--resto", rid, "--json", "--no-install")
	if code != 0 {
		t.Fatalf("err=%s", errs)
	}
	m := jsonObj(t, out)
	if m["restaurantId"] != rid || m["siteId"] != siteID || m["installed"] != false || m["dir"] != dir || len(m) != 4 {
		t.Fatalf("json = %v", m)
	}
	if len(e.installs) != 0 {
		t.Fatalf("--no-install ran %v", e.installs)
	}
}

func TestInitCreatesMissingParents(t *testing.T) {
	e := initEnv(t)
	dir := filepath.Join(t.TempDir(), "a", "b")
	if code, _, errs := e.run("init", dir, "--resto", rid, "--no-install"); code != 0 {
		t.Fatalf("err=%s", errs)
	}
}

func TestInitAcceptsEmptyDir(t *testing.T) {
	e := initEnv(t)
	dir := t.TempDir()
	if code, _, errs := e.run("init", dir, "--resto", rid, "--no-install"); code != 0 {
		t.Fatalf("err=%s", errs)
	}
	if _, err := os.Stat(filepath.Join(dir, "package.json")); err != nil {
		t.Fatal(err)
	}
}

func TestInitRefusesNonEmptyDir(t *testing.T) {
	e := initEnv(t)
	dir := t.TempDir()
	keep := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(keep, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errs := e.run("init", dir, "--resto", rid)
	if code != exitcode.Failed || !strings.Contains(errs, "not empty") {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if len(e.reqs) != 0 {
		t.Fatal("no site must be created for a folder that is refused")
	}
	if readFile(t, keep) != "mine" {
		t.Fatal("existing file changed")
	}
}

func TestInitRefusesFileAsDir(t *testing.T) {
	e := initEnv(t)
	f := filepath.Join(t.TempDir(), "file")
	_ = os.WriteFile(f, nil, 0o644)
	if code, _, _ := e.run("init", f, "--resto", rid); code != exitcode.Failed || len(e.reqs) != 0 {
		t.Fatalf("code=%d reqs=%d", code, len(e.reqs))
	}
}

func TestInitSecretNull(t *testing.T) {
	e := initEnv(t)
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) { writeJSON(w, 201, siteResponse(nil, true)) }
	dir := filepath.Join(t.TempDir(), "site")
	code, _, errs := e.run("init", dir, "--resto", rid)
	if code != exitcode.Failed || !strings.Contains(errs, "secret") {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("folder must not exist")
	}
}

func TestInitAPIFailureLeavesNothing(t *testing.T) {
	e := initEnv(t)
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
		problem(w, 403, "restaurant_not_found", "no such restaurant")
	}
	base := t.TempDir()
	dir := filepath.Join(base, "x", "site")
	code, _, errs := e.run("init", dir, "--resto", rid)
	if code != exitcode.Failed || !strings.Contains(errs, "no such restaurant") {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if es, _ := os.ReadDir(base); len(es) != 0 {
		t.Fatalf("left behind: %v", es)
	}
	// An existing empty folder stays empty.
	empty := t.TempDir()
	e.run("init", empty, "--resto", rid)
	if es, _ := os.ReadDir(empty); len(es) != 0 {
		t.Fatalf("left behind: %v", es)
	}
}

func TestInitNotSignedIn(t *testing.T) {
	e := initEnv(t)
	e.store.tokens = map[string]tokenstore.Token{}
	dir := filepath.Join(t.TempDir(), "site")
	if code, _, _ := e.run("init", dir, "--resto", rid); code != exitcode.Auth {
		t.Fatalf("code=%d", code)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("folder must not exist")
	}
}

func TestInitUsage(t *testing.T) {
	e := initEnv(t)
	e.handler = func(http.ResponseWriter, *http.Request, int) { t.Error("no request expected") }
	d := t.TempDir()
	for _, args := range [][]string{
		{"init"},
		{"init", d},
		{"init", d, "--resto", "nope"},
		{"init", d, "--resto", rid, "--origin", "::bad"},
		{"init", d, "extra", "--resto", rid},
	} {
		if code, _, _ := e.run(args...); code != exitcode.Usage {
			t.Errorf("%v: code=%d", args, code)
		}
	}
}

func TestInitNoPnpmStillSucceeds(t *testing.T) {
	e := initEnv(t)
	e.noPnpm = true
	dir := filepath.Join(t.TempDir(), "site")
	code, out, errs := e.run("init", dir, "--resto", rid, "--json")
	if code != 0 {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if jsonObj(t, out)["installed"] != false {
		t.Fatalf("json = %s", out)
	}
	if !strings.Contains(errs, "pnpm install") || len(e.installs) != 0 {
		t.Fatalf("hint missing: %q", errs)
	}
}

func TestInitInstallFailureKeepsFiles(t *testing.T) {
	e := initEnv(t)
	e.runErr = os.ErrPermission
	dir := filepath.Join(t.TempDir(), "site")
	code, _, errs := e.run("init", dir, "--resto", rid)
	if code != exitcode.Failed || !strings.Contains(errs, "pnpm install") {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if _, err := os.Stat(filepath.Join(dir, ".env.local")); err != nil {
		t.Fatal("files must stay")
	}
}

func TestNPMName(t *testing.T) {
	for in, want := range map[string]string{
		"My Cafe":      "my-cafe",
		"cafe_1.0":     "cafe_1.0",
		"---":          "laudro-site",
		".hidden":      "hidden",
		"Ä-bar":        "bar",
		"a/b":          "a-b",
		"UPPER-case99": "upper-case99",
	} {
		if got := npmName(in); got != want {
			t.Errorf("npmName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAPIURLTolerance(t *testing.T) {
	get := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	for in, want := range map[string]string{
		"https://api.example.com":      "https://api.example.com",
		"https://api.example.com/":     "https://api.example.com",
		"https://api.example.com/v1":   "https://api.example.com",
		"https://api.example.com/v1/":  "https://api.example.com",
		" https://api.example.com/v1 ": "https://api.example.com",
	} {
		if got := resolveAPIURL(in, get(nil)); got != want {
			t.Errorf("flag %q = %q, want %q", in, got, want)
		}
		if got := resolveAPIURL("", get(map[string]string{"LAUDRO_CLI_API_URL": in})); got != want {
			t.Errorf("env %q = %q, want %q", in, got, want)
		}
	}
	if got := resolveAPIURL("", get(map[string]string{"LAUDRO_API_URL": "https://site.example.com/v1"})); got == "https://site.example.com" {
		t.Error("the site's LAUDRO_API_URL must not be read by the CLI")
	}
}

func TestInitOldRestaurantFlagStillWorks(t *testing.T) {
	e := initEnv(t)
	dir := filepath.Join(t.TempDir(), "site")
	if code, _, errs := e.run("init", dir, "--restaurant", rid, "--no-install"); code != 0 {
		t.Fatalf("code=%d err=%q", code, errs)
	}
}

func TestInitGitInitWhenNotInRepo(t *testing.T) {
	e := initEnv(t)
	dir := filepath.Join(t.TempDir(), "site")
	code, out, errs := e.run("init", dir, "--resto", rid)
	if code != 0 {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if len(e.gitCmds) != 2 || !strings.HasSuffix(e.gitCmds[0], "rev-parse --is-inside-work-tree") || !strings.HasSuffix(e.gitCmds[1], " git -c init.defaultBranch=main init") {
		t.Fatalf("gitCmds = %v", e.gitCmds)
	}
	if !strings.Contains(out, "git repository") {
		t.Errorf("out should say git was initialised: %q", out)
	}
}

func TestInitGitSkippedInsideRepo(t *testing.T) {
	e := initEnv(t)
	e.inRepo = true
	code, out, _ := e.run("init", filepath.Join(t.TempDir(), "site"), "--resto", rid)
	if code != 0 {
		t.Fatalf("code=%d", code)
	}
	for _, c := range e.gitCmds {
		if strings.HasSuffix(c, " init") && strings.Contains(c, "defaultBranch") {
			t.Fatalf("git init ran inside a repo: %v", e.gitCmds)
		}
	}
	if strings.Contains(out, "Initialised a git repository") {
		t.Errorf("out = %q", out)
	}
	if !strings.Contains(out, "Skipped git init: this folder is already inside a git repository.\n") {
		t.Errorf("out should say git init was skipped: %q", out)
	}
}

func TestInitWebhookSecretIsLocalHex(t *testing.T) {
	e := initEnv(t)
	dir := filepath.Join(t.TempDir(), "site")
	if code, _, errs := e.run("init", dir, "--resto", rid); code != 0 {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if !regexp.MustCompile(`(?m)^LAUDRO_WEBHOOK_SECRET=local-[0-9a-f]{32}$`).MatchString(readFile(t, filepath.Join(dir, ".env.local"))) {
		t.Fatal("no local-<32 hex> webhook secret")
	}
}

func TestInitNoGitFlag(t *testing.T) {
	e := initEnv(t)
	code, _, _ := e.run("init", filepath.Join(t.TempDir(), "site"), "--resto", rid, "--no-git")
	if code != 0 || len(e.gitCmds) != 0 {
		t.Fatalf("code=%d gitCmds=%v", code, e.gitCmds)
	}
}

func TestInitGitMissing(t *testing.T) {
	e := initEnv(t)
	e.noGit = true
	code, _, errs := e.run("init", filepath.Join(t.TempDir(), "site"), "--resto", rid)
	if code != 0 || len(e.gitCmds) != 0 {
		t.Fatalf("code=%d gitCmds=%v err=%q", code, e.gitCmds, errs)
	}
}

func TestInitWritesPnpmWorkspace(t *testing.T) {
	e := initEnv(t)
	dir := filepath.Join(t.TempDir(), "site")
	if code, _, errs := e.run("init", dir, "--restaurant", rid, "--no-install"); code != 0 {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	site, err := scaffold.Site()
	if err != nil {
		t.Fatal(err)
	}
	want, err := fs.ReadFile(site, "pnpm-workspace.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(dir, "pnpm-workspace.yaml")); got != string(want) {
		t.Fatalf("pnpm-workspace.yaml = %q, want the template's", got)
	}
}

func TestRewritePackageJSON(t *testing.T) {
	ver := scaffold.Versions{SDK: "1.2.3", SiteKit: "4.5.6"}
	for name, in := range map[string]string{
		"released ranges": "{\n  \"name\": \"@laudro/site-base\",\n  \"version\": \"0.1.0\",\n  \"dependencies\": {\n    \"@laudrohq/sdk\": \"^0.10.2\",\n    \"@laudrohq/site-kit\": \"~0.12.2\",\n    \"next\": \"16.4.6\"\n  }\n}\n",
		"workspace":       "{\n  \"name\": \"@laudro/site-base\",\n  \"version\": \"0.1.0\",\n  \"dependencies\": {\n    \"@laudrohq/sdk\": \"workspace:*\",\n    \"@laudrohq/site-kit\": \"workspace:*\",\n    \"next\": \"16.4.6\"\n  }\n}\n",
	} {
		got, err := rewritePackageJSON([]byte(in), "my-site", ver)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		want := "{\n  \"name\": \"my-site\",\n  \"version\": \"0.0.0\",\n  \"dependencies\": {\n    \"@laudrohq/sdk\": \"^1.2.3\",\n    \"@laudrohq/site-kit\": \"^4.5.6\",\n    \"next\": \"16.4.6\"\n  }\n}\n"
		if string(got) != want {
			t.Errorf("%s:\n%s", name, got)
		}
	}
	if _, err := rewritePackageJSON([]byte(`{"name":"x","dependencies":{"@laudrohq/sdk":"^1.0.0"}}`), "s", ver); err == nil {
		t.Error("want an error when site-kit is missing")
	}
	if _, err := rewritePackageJSON([]byte(`{"name":"x","dependencies":{"@laudrohq/sdk":"^1.0.0","@laudrohq/site-kit":"^1.0.0","a":"workspace:*"}}`), "s", ver); err == nil {
		t.Error("want an error for another workspace: dependency")
	}
}

func TestInitPicksTheRestoAtATerminal(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.tty = true
	e.handler = linkAPI
	dir := filepath.Join(t.TempDir(), "site")
	code, _, errs := e.run("init", dir, "--no-install", "--no-git")
	if code != exitcode.OK || !strings.Contains(errs, "Resto Demo Cafe ("+rid+"), your only resto") {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if e.reqs[1].Path != "/manage/v1/restaurants/"+rid+"/sites" {
		t.Fatalf("reqs = %+v", e.reqs)
	}
}
