package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/laudro/cli/internal/exitcode"
	"github.com/laudro/cli/internal/scaffold"
	"github.com/laudro/cli/internal/version"
)

const (
	statusOK   = "ok"
	statusWarn = "warn"
	statusFail = "fail"
)

// Site secrets start with one of these (rbs_ is the pre-rename prefix).
var secretPrefixes = []string{"lds_live_", "rbs_live_"}

type check struct {
	Check  string `json:"check"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

func (a *app) doctorCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "doctor",
		Short: "Check a site folder: env, site secret, API and SDK version",
		Args:  noArgs,
		RunE:  a.doctor,
	}
	c.Flags().String("dir", ".", "the site folder")
	c.Flags().Bool("production", false, "also check what production needs (the same as NODE_ENV=production)")
	return c
}

func (a *app) doctor(cmd *cobra.Command, _ []string) error {
	dirFlag, _ := cmd.Flags().GetString("dir")
	prod, _ := cmd.Flags().GetBool("production")
	dir, err := filepath.Abs(dirFlag)
	if err != nil {
		return err
	}
	if st, serr := os.Stat(dir); serr != nil || !st.IsDir() {
		return &cliError{exit: exitcode.Failed, code: "no_folder", msg: dir + " is not a folder"}
	}
	if !isSiteFolder(dir) {
		return &cliError{exit: exitcode.Failed, code: "not_a_site", msg: dir + " is not a site folder (no .env.local, .env or package.json). Run laudro doctor in the site folder, or pass --dir <path>."}
	}
	env := loadSiteEnv(dir, a.d.Getenv)
	prod = prod || env.get("NODE_ENV") == "production"

	checks := []check{a.checkEnv(env, prod)}
	if c, ok := checkShellOverride(env, dir); ok {
		checks = append(checks, c)
	}
	checks = append(checks, a.checkPublicEnv(env))
	api, key, site, restoStatus := a.checkRemote(cmd.Context(), env)
	checks = append(checks, api, key, site, checkSDK(dir), checkProduction(env, prod, restoStatus))
	if !prod {
		checks = append(checks, checkWebhookSecret(env))
	}

	failed := false
	for _, c := range checks {
		failed = failed || c.Status == statusFail
	}
	if a.asJSON(cmd) {
		if err := a.printJSON(checks); err != nil {
			return err
		}
	} else {
		for _, c := range checks {
			// Extra lines of a detail line up under the first one.
			detail := strings.ReplaceAll(c.Detail, "\n", "\n"+strings.Repeat(" ", 20))
			fmt.Fprintf(a.stdout, "%s  %-12s  %s\n", a.statusWord(c.Status), c.Check, detail)
		}
	}
	if failed {
		// The lines above are the report; the exit code says it failed.
		return &reportedError{}
	}
	return nil
}

// statusWord is a check status, padded to 4 and colored: ok green, warn yellow, fail red.
func (a *app) statusWord(st string) string {
	w := fmt.Sprintf("%-4s", st)
	switch st {
	case statusOK:
		return a.out.ok(w)
	case statusWarn:
		return a.out.warn(w)
	case statusFail:
		return a.out.fail(w)
	}
	return w
}

// isSiteFolder reports whether dir holds any of the files a site has.
func isSiteFolder(dir string) bool {
	for _, name := range []string{".env.local", ".env", "package.json"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return true
		}
	}
	return false
}

// siteEnv is the env of a site folder: process env, then .env.local, then .env.
type siteEnv struct {
	getenv func(string) string
	files  []map[string]string
	names  []string // the file name of each entry in files
}

func loadSiteEnv(dir string, getenv func(string) string) siteEnv {
	e := siteEnv{getenv: getenv}
	for _, name := range []string{".env.local", ".env"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		e.files = append(e.files, parseDotenv(string(b)))
		e.names = append(e.names, name)
	}
	return e
}

// get returns the value of name, or "" when it is missing or still a REPLACE_ME placeholder.
func (e siteEnv) get(name string) string {
	v := strings.TrimSpace(e.getenv(name))
	for _, f := range e.files {
		if v != "" {
			break
		}
		v = f[name]
	}
	if strings.HasPrefix(v, "REPLACE_ME") {
		return ""
	}
	return v
}

// source names where the value get returns for name comes from: "shell", ".env.local" or ".env".
// It returns "" when get returns "".
func (e siteEnv) source(name string) string {
	if e.get(name) == "" {
		return ""
	}
	if strings.TrimSpace(e.getenv(name)) != "" {
		return "shell"
	}
	for i, f := range e.files {
		if f[name] != "" {
			return e.names[i]
		}
	}
	return ""
}

// all lists every variable name with its value, process env first.
func (e siteEnv) all(environ []string) map[string]string {
	m := map[string]string{}
	for i := len(e.files) - 1; i >= 0; i-- {
		for k, v := range e.files[i] {
			m[k] = v
		}
	}
	for _, kv := range environ {
		if k, v, ok := strings.Cut(kv, "="); ok {
			m[k] = v
		}
	}
	return m
}

var dotenvLine = regexp.MustCompile(`^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*)$`)

func parseDotenv(s string) map[string]string {
	m := map[string]string{}
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		g := dotenvLine.FindStringSubmatch(line)
		if g == nil {
			continue
		}
		v := strings.TrimSpace(g[2])
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') {
			if end := strings.IndexByte(v[1:], v[0]); end >= 0 {
				m[g[1]] = v[1 : 1+end]
				continue
			}
		}
		if i := strings.Index(v, " #"); i >= 0 {
			v = strings.TrimSpace(v[:i])
		}
		m[g[1]] = v
	}
	return m
}

func (a *app) checkEnv(e siteEnv, prod bool) check {
	var missing []string
	for _, n := range []string{"LAUDRO_API_URL", "LAUDRO_SITE_SECRET"} {
		if e.get(n) == "" {
			missing = append(missing, n)
		}
	}
	siteURLMissing := e.get("SITE_URL") == ""
	switch {
	case len(missing) > 0 || (siteURLMissing && prod):
		if siteURLMissing {
			missing = append(missing, "SITE_URL")
		}
		return check{"env", statusFail, "missing or REPLACE_ME: " + strings.Join(missing, ", ")}
	case siteURLMissing:
		return check{"env", statusWarn, "SITE_URL is not set (canonical links and the sitemap need it)"}
	}
	return check{"env", statusOK, "LAUDRO_API_URL, LAUDRO_SITE_SECRET and SITE_URL are set"}
}

// checkPublicEnv fails when a NEXT_PUBLIC_ variable holds the site secret or something shaped like one.
func (a *app) checkPublicEnv(e siteEnv) check {
	secret := e.get("LAUDRO_SITE_SECRET")
	var bad []string
	for name, v := range e.all(a.d.Environ()) {
		if !strings.HasPrefix(name, "NEXT_PUBLIC_") {
			continue
		}
		v = strings.TrimSpace(v)
		hit := secret != "" && v == secret
		for _, p := range secretPrefixes {
			hit = hit || strings.Contains(v, p)
		}
		if hit {
			bad = append(bad, name)
		}
	}
	if len(bad) > 0 {
		sort.Strings(bad)
		return check{"public-env", statusFail, strings.Join(bad, ", ") + " holds a site secret: NEXT_PUBLIC_ values go to the browser. Rename it without NEXT_PUBLIC_ and rotate the secret"}
	}
	return check{"public-env", statusOK, "no NEXT_PUBLIC_ variable holds a site secret"}
}

// checkRemote runs the three checks that call the API: it answers, the site secret works, the site is open.
func (a *app) checkRemote(ctx context.Context, e siteEnv) (apiC, keyC, siteC check, restoStatus string) {
	apiC = check{"api", statusWarn, "not checked: LAUDRO_API_URL is not set"}
	keyC = check{"key", statusWarn, "not checked: LAUDRO_SITE_SECRET is not set"}
	siteC = check{"site", statusWarn, "not checked: the site secret was not checked"}
	base := strings.TrimRight(e.get("LAUDRO_API_URL"), "/")
	if base == "" {
		return
	}
	if u, err := url.Parse(base); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		apiC = check{"api", statusFail, "LAUDRO_API_URL is not an http(s) address"}
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	status, _, err := a.get(ctx, base+"/health", "")
	switch {
	case err != nil:
		apiC = check{"api", statusFail, "no answer from " + base + ": " + shortErr(err)}
		keyC = check{"key", statusWarn, "not checked: the API did not answer"}
		return
	case status < 200 || status > 299:
		apiC = check{"api", statusFail, fmt.Sprintf("%s/health answered %d", base, status)}
	default:
		apiC = check{"api", statusOK, base + " answers"}
	}

	secret := e.get("LAUDRO_SITE_SECRET")
	if secret == "" {
		return
	}
	status, body, err := a.get(ctx, base+"/site", secret)
	switch {
	case err != nil:
		keyC = check{"key", statusFail, "GET /site failed: " + shortErr(err)}
		return
	case status == 401 || status == 403:
		keyC = check{"key", statusFail, fmt.Sprintf("the API refused the site secret (%d): check LAUDRO_SITE_SECRET, do not use the secret of another site, or rotate the secret in the console", status)}
		return
	case status < 200 || status > 299:
		keyC = check{"key", statusFail, fmt.Sprintf("GET /site answered %d", status)}
		return
	}
	keyC = check{"key", statusOK, "the API accepts the site secret"}

	var s struct {
		Status   string  `json:"status"`
		ReopenOn *string `json:"reopen_on"`
	}
	if json.Unmarshal(body, &s) != nil || s.Status == "" {
		siteC = check{"site", statusWarn, "GET /site did not say the resto status"}
		return
	}
	restoStatus = s.Status
	switch s.Status {
	case "live", "demo":
		siteC = check{"site", statusOK, "the resto is " + s.Status}
	case "paused":
		d := "the resto is paused: the site shows a closed notice"
		if s.ReopenOn != nil {
			d += " until " + *s.ReopenOn
		}
		siteC = check{"site", statusWarn, d}
	default:
		siteC = check{"site", statusWarn, "the resto status is " + s.Status}
	}
	return
}

// get does one GET with the site secret as Bearer token, the way the SDK does.
func (a *app) get(ctx context.Context, u, secret string) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("User-Agent", "laudro-cli/"+version.Version)
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	res, err := a.d.HTTP.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	return res.StatusCode, b, nil
}

// shortErr drops the URL from a transport error, so a request URL never ends up in the report twice.
func shortErr(err error) string {
	if ue, ok := err.(*url.Error); ok {
		return ue.Err.Error()
	}
	return err.Error()
}

var semverRe = regexp.MustCompile(`(\d+)\.(\d+)\.(\d+)`)

// caretRange gives the range a new site pins for version v: ^X.0.0, or ^0.Y.0 while the major is 0.
func caretRange(v string) string {
	m := semverRe.FindStringSubmatch(v)
	if m == nil {
		return "^" + v
	}
	if m[1] == "0" {
		return "^0." + m[2] + ".0"
	}
	return "^" + m[1] + ".0.0"
}

// checkSDK compares the installed SDK with the SDK this CLI was built with. The supported line is the one embedded at build time: the same
// major, and the same minor while the major is 0 (0.x minors can break).
func checkSDK(dir string) check {
	want, err := scaffold.EmbeddedVersions()
	if err != nil {
		return check{"sdk-version", statusWarn, "this CLI has no embedded SDK version"}
	}
	have, from, pkgName := installedSDK(dir)
	if have == "" {
		return check{"sdk-version", statusWarn, "could not find " + sdkPackage + " in node_modules or package.json"}
	}
	if have == "workspace" {
		return check{"sdk-version", statusOK, "the SDK comes from local packages (workspace:), so there is no version to compare"}
	}
	kitName := siteKitPackage
	if pkgName != sdkPackage {
		kitName = legacyNames[siteKitPackage]
	}
	hv, wv := semverRe.FindStringSubmatch(have), semverRe.FindStringSubmatch(want.SDK)
	if hv == nil || wv == nil {
		return check{"sdk-version", statusWarn, fmt.Sprintf("cannot read the SDK version %q (%s)", have, from)}
	}
	same := hv[1] == wv[1] && (hv[1] != "0" || hv[2] == wv[2])
	if !same {
		hMaj, _ := strconv.Atoi(hv[1])
		hMin, _ := strconv.Atoi(hv[2])
		wMaj, _ := strconv.Atoi(wv[1])
		wMin, _ := strconv.Atoi(wv[2])
		if hMaj > wMaj || (hMaj == wMaj && hMin > wMin) {
			return check{"sdk-version", statusWarn, fmt.Sprintf("the SDK is %s (%s); this CLI knows %s. Run: laudro update", hv[0], from, lineOf(wv))}
		}
		return check{"sdk-version", statusWarn, fmt.Sprintf("the SDK is %s (%s); this CLI makes sites with %s. Run: pnpm up %s@%s %s@%s", hv[0], from, lineOf(wv), pkgName, caretRange(want.SDK), kitName, caretRange(want.SiteKit))}
	}
	return check{"sdk-version", statusOK, fmt.Sprintf("the SDK is %s (%s), in the %s line this CLI supports", hv[0], from, lineOf(wv))}
}

func lineOf(v []string) string {
	if v[1] == "0" {
		return "0." + v[2] + ".x"
	}
	return v[1] + ".x"
}

const sdkPackage = "@laudrohq/sdk"

// installedSDK returns the SDK version from node_modules, else the range in package.json, and the
// package name the site uses (the legacy name for a site made before the @laudrohq scope).
func installedSDK(dir string) (version, from, name string) {
	var p struct {
		Version      string            `json:"version"`
		Dependencies map[string]string `json:"dependencies"`
		DevDeps      map[string]string `json:"devDependencies"`
	}
	for _, pkg := range packageNames(sdkPackage) {
		p.Version = ""
		if b, err := os.ReadFile(filepath.Join(dir, "node_modules", filepath.FromSlash(pkg), "package.json")); err == nil && json.Unmarshal(b, &p) == nil && p.Version != "" {
			return p.Version, "installed", pkg
		}
	}
	p.Version = ""
	if b, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil && json.Unmarshal(b, &p) == nil {
		pkg := sitePackageName(sdkPackage, func(n string) bool { return p.Dependencies[n] != "" || p.DevDeps[n] != "" })
		r := p.Dependencies[pkg]
		if r == "" {
			r = p.DevDeps[pkg]
		}
		if strings.HasPrefix(r, "workspace:") {
			return "workspace", "package.json", pkg
		}
		return r, "package.json range", pkg
	}
	return "", "", sdkPackage
}

// checkProduction needs a webhook secret and a public https SITE_URL when the site runs in production.
// restoStatus is the status GET /site reported ("" when it was not read).
func checkProduction(e siteEnv, prod bool, restoStatus string) check {
	if !prod {
		return check{"production", statusOK, "not required: NODE_ENV is not production (use --production to check anyway)"}
	}
	var problems []string
	if e.get("LAUDRO_WEBHOOK_SECRET") == "" {
		problems = append(problems, "LAUDRO_WEBHOOK_SECRET is not set")
	} else if strings.HasPrefix(e.get("LAUDRO_WEBHOOK_SECRET"), "local-") {
		problems = append(problems, "LAUDRO_WEBHOOK_SECRET is the local test value; use the site's signing secret: in the developer site, open the restaurant, then Sites, then Create secret (Replace secret if one is set)")
	}
	if restoStatus == "demo" {
		problems = append(problems, "the resto is a demo; a production site needs a live resto")
	}
	u, err := url.Parse(e.get("SITE_URL"))
	switch {
	case e.get("SITE_URL") == "":
		problems = append(problems, "SITE_URL is not set")
	case err != nil || u.Scheme != "https":
		problems = append(problems, "SITE_URL must be https")
	case isLocalHost(u.Hostname()):
		problems = append(problems, "SITE_URL must not be localhost")
	}
	if len(problems) > 0 {
		return check{"production", statusFail, strings.Join(problems, "\n")}
	}
	return check{"production", statusOK, "webhook secret set, SITE_URL is a public https address"}
}

// checkWebhookSecret warns, never fails, when the secret is missing outside production.
// `laudro webhook send` and the site's webhook route need it; locally any value works.
func checkWebhookSecret(e siteEnv) check {
	if e.get("LAUDRO_WEBHOOK_SECRET") == "" {
		return check{"webhook", statusWarn, "Add LAUDRO_WEBHOOK_SECRET to .env.local. `laudro webhook send` and the webhook route need it. Locally any value works."}
	}
	return check{"webhook", statusOK, "LAUDRO_WEBHOOK_SECRET is set"}
}

func isLocalHost(h string) bool {
	h = strings.ToLower(h)
	return h == "localhost" || strings.HasSuffix(h, ".localhost") || h == "127.0.0.1" || h == "::1" || h == "0.0.0.0"
}

// checkShellOverride warns when the shell sets a site variable to a value other than .env.local's.
// Next.js lets the shell win, so the site runs with the shell value.
func checkShellOverride(e siteEnv, dir string) (check, bool) {
	b, err := os.ReadFile(filepath.Join(dir, ".env.local"))
	if err != nil {
		return check{}, false
	}
	local := parseDotenv(string(b))
	var names []string
	for _, n := range []string{"LAUDRO_API_URL", "LAUDRO_SITE_SECRET", "LAUDRO_WEBHOOK_SECRET", "SITE_URL"} {
		sh := strings.TrimSpace(e.getenv(n))
		if lv, ok := local[n]; ok && sh != "" && sh != lv {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return check{}, false
	}
	return check{"env-source", statusWarn, strings.Join(names, ", ") + ": the value in your shell differs from .env.local, and the shell value wins (the checks below use it)"}, true
}
