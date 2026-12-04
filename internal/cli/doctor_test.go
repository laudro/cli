package cli

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/laudro/cli/internal/exitcode"
	"github.com/laudro/cli/internal/scaffold"
)

type checkLine struct {
	Check  string `json:"check"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

// doctorEnv serves /v1/health and /v1/site like the API and writes a good .env.local.
func doctorEnv(t *testing.T) (*testEnv, string) {
	e := newEnv(t)
	dir := t.TempDir()
	e.handler = func(w http.ResponseWriter, r *http.Request, _ int) {
		switch r.URL.Path {
		case "/v1/health":
			writeJSON(w, 200, map[string]any{"ok": true})
		case "/v1/site":
			if r.Header.Get("Authorization") != "Bearer "+siteSecret {
				problem(w, 401, "unauthorized", "bad key")
				return
			}
			writeJSON(w, 200, map[string]any{"id": rid, "status": "live"})
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	}
	writeEnv(t, dir, ".env.local", "LAUDRO_API_URL="+e.srv.URL+"/v1\nLAUDRO_SITE_SECRET="+siteSecret+"\nSITE_URL=http://localhost:3210\n")
	writePkg(t, dir, scaffoldSDK(t))
	return e, dir
}

func scaffoldSDK(t *testing.T) string {
	v, err := scaffold.EmbeddedVersions()
	if err != nil {
		t.Fatal(err)
	}
	return v.SDK
}

func writeEnv(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func writePkg(t *testing.T, dir, sdk string) {
	t.Helper()
	writeEnv(t, dir, "package.json", `{"name":"x","dependencies":{"@laudrohq/sdk":"^`+sdk+`"}}`)
}

func runDoctor(t *testing.T, e *testEnv, dir string, extra ...string) (int, []checkLine, string, string) {
	t.Helper()
	args := append([]string{"doctor", "--dir", dir, "--json"}, extra...)
	code, out, errs := e.run(args...)
	var lines []checkLine
	if err := json.Unmarshal([]byte(out), &lines); err != nil {
		t.Fatalf("not a JSON array: %q (%v) err=%q", out, err, errs)
	}
	return code, lines, out, errs
}

func find(t *testing.T, lines []checkLine, name string) checkLine {
	t.Helper()
	for _, l := range lines {
		if l.Check == name {
			return l
		}
	}
	t.Fatalf("no check %q in %+v", name, lines)
	return checkLine{}
}

func TestDoctorAllGood(t *testing.T) {
	e, dir := doctorEnv(t)
	code, lines, out, _ := runDoctor(t, e, dir)
	if code != exitcode.OK {
		t.Fatalf("code=%d lines=%+v", code, lines)
	}
	for _, name := range []string{"env", "public-env", "api", "key", "site", "sdk-version", "production"} {
		if l := find(t, lines, name); l.Status != "ok" {
			t.Errorf("%s = %+v", name, l)
		}
	}
	if strings.Contains(out, siteSecret) {
		t.Fatal("secret in output")
	}
}

func TestDoctorTextOutput(t *testing.T) {
	e, dir := doctorEnv(t)
	code, out, errs := e.run("doctor", "--dir", dir)
	if code != 0 || errs != "" {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if !strings.Contains(out, "ok") || !strings.Contains(out, "key") || strings.Contains(out, siteSecret) {
		t.Fatalf("out = %q", out)
	}
}

func TestDoctorMissingEnv(t *testing.T) {
	e, dir := doctorEnv(t)
	writeEnv(t, dir, ".env.local", "SITE_URL=http://localhost:3210\nLAUDRO_SITE_SECRET=REPLACE_ME\n")
	code, lines, _, _ := runDoctor(t, e, dir)
	l := find(t, lines, "env")
	if code != exitcode.Failed || l.Status != "fail" || !strings.Contains(l.Detail, "LAUDRO_API_URL") || !strings.Contains(l.Detail, "LAUDRO_SITE_SECRET") {
		t.Fatalf("code=%d env=%+v", code, l)
	}
	if find(t, lines, "key").Status == "ok" {
		t.Error("key must not be ok without a secret")
	}
	if len(e.reqs) != 0 {
		t.Errorf("no request without an API url: %v", e.reqs)
	}
}

func TestDoctorShellValueWins(t *testing.T) {
	e, dir := doctorEnv(t)
	e.env["LAUDRO_API_URL"] = e.srv.URL + "/v1/" // differs from .env.local
	code, lines, _, _ := runDoctor(t, e, dir)
	l := find(t, lines, "env-source")
	if code != 0 || l.Status != "warn" || !strings.Contains(l.Detail, "LAUDRO_API_URL") || !strings.Contains(l.Detail, "shell") {
		t.Fatalf("code=%d %+v", code, l)
	}
	// Same value in the shell and the file: no warning line.
	e.env["LAUDRO_API_URL"] = e.srv.URL + "/v1"
	_, lines, _, _ = runDoctor(t, e, dir)
	for _, l := range lines {
		if l.Check == "env-source" {
			t.Fatalf("unexpected %+v", l)
		}
	}
}

func TestDoctorSiteURLMissingIsWarn(t *testing.T) {
	e, dir := doctorEnv(t)
	writeEnv(t, dir, ".env.local", "LAUDRO_API_URL="+e.srv.URL+"/v1\nLAUDRO_SITE_SECRET="+siteSecret+"\n")
	code, lines, _, _ := runDoctor(t, e, dir)
	if code != 0 || find(t, lines, "env").Status != "warn" {
		t.Fatalf("code=%d %+v", code, lines)
	}
}

func TestDoctorEnvPrecedenceAndDotEnv(t *testing.T) {
	e, dir := doctorEnv(t)
	// .env is the fallback; .env.local wins; the process env wins over both.
	writeEnv(t, dir, ".env", "SITE_URL=https://fallback.example.com\nLAUDRO_SITE_SECRET=\"lds_live_old\"\n")
	e.env["LAUDRO_SITE_SECRET"] = siteSecret
	writeEnv(t, dir, ".env.local", "LAUDRO_API_URL="+e.srv.URL+"/v1 # comment\nexport SITE_URL='http://localhost:3210'\n")
	code, lines, _, _ := runDoctor(t, e, dir)
	if code != 0 || find(t, lines, "key").Status != "ok" {
		t.Fatalf("code=%d %+v", code, lines)
	}
}

func TestDoctorSecretInPublicVar(t *testing.T) {
	for name, body := range map[string]string{
		"same value": "NEXT_PUBLIC_KEY=" + siteSecret + "\n",
		"prefix":     "NEXT_PUBLIC_OTHER=lds_live_somethingelse\n",
		"legacy":     "NEXT_PUBLIC_OTHER=rbs_live_old\n",
		"in process": "",
	} {
		e, dir := doctorEnv(t)
		cur := readFile(t, filepath.Join(dir, ".env.local"))
		writeEnv(t, dir, ".env.local", cur+body)
		if name == "in process" {
			e.environ = []string{"NEXT_PUBLIC_X=" + siteSecret}
		}
		code, lines, out, _ := runDoctor(t, e, dir)
		l := find(t, lines, "public-env")
		if code != exitcode.Failed || l.Status != "fail" || !strings.Contains(l.Detail, "NEXT_PUBLIC_") {
			t.Errorf("%s: code=%d %+v", name, code, l)
		}
		if strings.Contains(out, siteSecret) || strings.Contains(out, "somethingelse") {
			t.Errorf("%s: value leaked: %s", name, out)
		}
	}
}

func TestDoctorAPIDown(t *testing.T) {
	e, dir := doctorEnv(t)
	writeEnv(t, dir, ".env.local", "LAUDRO_API_URL=http://127.0.0.1:1/v1\nLAUDRO_SITE_SECRET="+siteSecret+"\nSITE_URL=http://localhost:3210\n")
	code, lines, _, _ := runDoctor(t, e, dir)
	if code != exitcode.Failed || find(t, lines, "api").Status != "fail" {
		t.Fatalf("code=%d %+v", code, lines)
	}
}

func TestDoctorAPIUnhealthy(t *testing.T) {
	e, dir := doctorEnv(t)
	e.handler = func(w http.ResponseWriter, r *http.Request, _ int) {
		if r.URL.Path == "/v1/health" {
			writeJSON(w, 503, map[string]any{"ok": false})
			return
		}
		writeJSON(w, 200, map[string]any{"status": "live"})
	}
	code, lines, _, _ := runDoctor(t, e, dir)
	if code != 1 || find(t, lines, "api").Status != "fail" || !strings.Contains(find(t, lines, "api").Detail, "503") {
		t.Fatalf("code=%d %+v", code, lines)
	}
}

func TestDoctorKeyRefused(t *testing.T) {
	e, dir := doctorEnv(t)
	writeEnv(t, dir, ".env.local", "LAUDRO_API_URL="+e.srv.URL+"/v1\nLAUDRO_SITE_SECRET=lds_live_wrong\nSITE_URL=http://localhost:3210\n")
	code, lines, out, _ := runDoctor(t, e, dir)
	l := find(t, lines, "key")
	if code != 1 || l.Status != "fail" || !strings.Contains(l.Detail, "401") {
		t.Fatalf("code=%d %+v", code, l)
	}
	if strings.Contains(out, "lds_live_wrong") {
		t.Fatal("secret in output")
	}
	if find(t, lines, "site").Status == "ok" {
		t.Error("site check must not pass when the key failed")
	}
}

func TestDoctorSiteStatus(t *testing.T) {
	for status, want := range map[string]string{"live": "ok", "demo": "ok", "paused": "warn"} {
		e, dir := doctorEnv(t)
		e.handler = func(w http.ResponseWriter, r *http.Request, _ int) {
			if r.URL.Path == "/v1/health" {
				writeJSON(w, 200, map[string]any{"ok": true})
				return
			}
			writeJSON(w, 200, map[string]any{"status": status, "reopen_on": "2026-12-01"})
		}
		code, lines, _, _ := runDoctor(t, e, dir)
		if got := find(t, lines, "site").Status; got != want || code != 0 {
			t.Errorf("%s: site=%s code=%d", status, got, code)
		}
	}
}

func TestDoctorSDKVersion(t *testing.T) {
	e, dir := doctorEnv(t)
	// Newer than the CLI's line: tell the user to update the CLI.
	writePkg(t, dir, "99.1.0")
	code, lines, _, _ := runDoctor(t, e, dir)
	l := find(t, lines, "sdk-version")
	if code != 0 || l.Status != "warn" || !strings.Contains(l.Detail, "99.1.0 (") || !strings.Contains(l.Detail, "Run: laudro update") || strings.Contains(l.Detail, "does not report") {
		t.Fatalf("newer: code=%d %+v", code, l)
	}
	// Older: tell the user which pnpm command to run, with both packages.
	writePkg(t, dir, "0.0.1")
	code, lines, _, _ = runDoctor(t, e, dir)
	l = find(t, lines, "sdk-version")
	if code != 0 || l.Status != "warn" || !strings.Contains(l.Detail, "0.0.1 (") || !strings.Contains(l.Detail, "Run: pnpm up @laudrohq/sdk@^") || !strings.Contains(l.Detail, "@laudrohq/site-kit@^") {
		t.Fatalf("older: code=%d %+v", code, l)
	}
	// Same line: ok.
	writePkg(t, dir, scaffoldSDK(t))
	if _, lines, _, _ = runDoctor(t, e, dir); find(t, lines, "sdk-version").Status != "ok" {
		t.Fatalf("same: %+v", lines)
	}
	// An installed copy wins over the range in package.json.
	nm := filepath.Join(dir, "node_modules", "@laudrohq", "sdk")
	if err := os.MkdirAll(nm, 0o755); err != nil {
		t.Fatal(err)
	}
	writeEnv(t, nm, "package.json", `{"version":"`+scaffoldSDK(t)+`"}`)
	_, lines, _, _ = runDoctor(t, e, dir)
	if l := find(t, lines, "sdk-version"); l.Status != "ok" {
		t.Fatalf("%+v", l)
	}
	// No package.json: warn, not fail.
	_ = os.Remove(filepath.Join(dir, "package.json"))
	_ = os.RemoveAll(filepath.Join(dir, "node_modules"))
	code, lines, _, _ = runDoctor(t, e, dir)
	if code != 0 || find(t, lines, "sdk-version").Status != "warn" {
		t.Fatalf("code=%d %+v", code, lines)
	}
}

func TestDoctorProduction(t *testing.T) {
	e, dir := doctorEnv(t)
	// Not production: not required.
	if _, lines, _, _ := runDoctor(t, e, dir); find(t, lines, "production").Status != "ok" {
		t.Fatalf("%+v", lines)
	}
	// --production with localhost and no webhook secret fails on both.
	code, lines, _, _ := runDoctor(t, e, dir, "--production")
	l := find(t, lines, "production")
	if code != 1 || l.Status != "fail" || !strings.Contains(l.Detail, "LAUDRO_WEBHOOK_SECRET") || !strings.Contains(l.Detail, "SITE_URL") {
		t.Fatalf("code=%d %+v", code, l)
	}
	// NODE_ENV=production does the same.
	e.env["NODE_ENV"] = "production"
	if code, _, _, _ := runDoctor(t, e, dir); code != 1 {
		t.Fatalf("NODE_ENV=production: code=%d", code)
	}
	// All set.
	writeEnv(t, dir, ".env.local", "LAUDRO_API_URL="+e.srv.URL+"/v1\nLAUDRO_SITE_SECRET="+siteSecret+"\nSITE_URL=https://cafe.example.com\nLAUDRO_WEBHOOK_SECRET=whsec_abc\n")
	code, lines, out, _ := runDoctor(t, e, dir, "--production")
	if code != 0 || find(t, lines, "production").Status != "ok" {
		t.Fatalf("code=%d %+v", code, lines)
	}
	if strings.Contains(out, "whsec_abc") {
		t.Fatal("webhook secret in output")
	}
	// A commented-out webhook secret (what init writes) counts as missing.
	writeEnv(t, dir, ".env.local", "LAUDRO_API_URL="+e.srv.URL+"/v1\nLAUDRO_SITE_SECRET="+siteSecret+"\nSITE_URL=https://cafe.example.com\n# LAUDRO_WEBHOOK_SECRET=whsec_abc\n")
	if code, _, _, _ := runDoctor(t, e, dir, "--production"); code != 1 {
		t.Fatalf("commented webhook secret: code=%d", code)
	}
}

func TestDoctorWebhookSecretLocal(t *testing.T) {
	e, dir := doctorEnv(t)
	// No secret, not production: warn, exit 0.
	code, lines, _, _ := runDoctor(t, e, dir)
	l := find(t, lines, "webhook")
	if code != 0 || l.Status != "warn" || !strings.Contains(l.Detail, "LAUDRO_WEBHOOK_SECRET") || !strings.Contains(l.Detail, "laudro webhook send") || !strings.Contains(l.Detail, "Locally any value works") {
		t.Fatalf("code=%d %+v", code, l)
	}
	// Secret set: ok, value never printed.
	writeEnv(t, dir, ".env.local", "LAUDRO_API_URL="+e.srv.URL+"/v1\nLAUDRO_SITE_SECRET="+siteSecret+"\nSITE_URL=http://localhost:3210\nLAUDRO_WEBHOOK_SECRET=local-abc\n")
	code, lines, out, _ := runDoctor(t, e, dir)
	if code != 0 || find(t, lines, "webhook").Status != "ok" || strings.Contains(out, "local-abc") {
		t.Fatalf("code=%d %+v", code, lines)
	}
}

func TestDoctorDefaultsToCurrentDir(t *testing.T) {
	e, dir := doctorEnv(t)
	t.Chdir(dir)
	code, out, errs := e.run("doctor", "--json")
	if code != 0 {
		t.Fatalf("code=%d out=%q err=%q", code, out, errs)
	}
}

func TestDoctorUsage(t *testing.T) {
	e, _ := doctorEnv(t)
	if code, _, _ := e.run("doctor", "extra"); code != exitcode.Usage {
		t.Fatalf("code=%d", code)
	}
	if code, _, errs := e.run("doctor", "--dir", filepath.Join(t.TempDir(), "missing")); code != exitcode.Failed || !strings.Contains(errs, "folder") {
		t.Fatalf("code=%d err=%q", code, errs)
	}
}

func TestDoctorProductionRefusesLocalWebhookSecret(t *testing.T) {
	e, dir := doctorEnv(t)
	writeEnv(t, dir, ".env.local", "LAUDRO_API_URL="+e.srv.URL+"/v1\nLAUDRO_SITE_SECRET="+siteSecret+"\nSITE_URL=https://cafe.example.com\nLAUDRO_WEBHOOK_SECRET=local-abc\n")
	if code, lines, _, _ := runDoctor(t, e, dir); code != 0 || find(t, lines, "production").Status != "ok" {
		t.Fatalf("not production: code=%d %+v", code, lines)
	}
	code, lines, _, _ := runDoctor(t, e, dir, "--production")
	l := find(t, lines, "production")
	if code != 1 || l.Status != "fail" || !strings.Contains(l.Detail, "LAUDRO_WEBHOOK_SECRET is the local test value; use the site's signing secret: in the developer site, open the restaurant, then Sites, then Create secret (Replace secret if one is set)") {
		t.Fatalf("code=%d %+v", code, l)
	}
}

func TestDoctorProductionRefusesDemoResto(t *testing.T) {
	for status, wantFail := range map[string]bool{"demo": true, "live": false} {
		e, dir := doctorEnv(t)
		writeEnv(t, dir, ".env.local", "LAUDRO_API_URL="+e.srv.URL+"/v1\nLAUDRO_SITE_SECRET="+siteSecret+"\nSITE_URL=https://cafe.example.com\nLAUDRO_WEBHOOK_SECRET=whsec_abc\n")
		e.handler = func(w http.ResponseWriter, r *http.Request, _ int) {
			if r.URL.Path == "/v1/health" {
				writeJSON(w, 200, map[string]any{"ok": true})
				return
			}
			writeJSON(w, 200, map[string]any{"status": status})
		}
		if code, lines, _, _ := runDoctor(t, e, dir); code != 0 || find(t, lines, "production").Status != "ok" {
			t.Fatalf("%s without --production: code=%d %+v", status, code, lines)
		}
		code, lines, _, _ := runDoctor(t, e, dir, "--production")
		l := find(t, lines, "production")
		if wantFail {
			if code != 1 || l.Status != "fail" || !strings.Contains(l.Detail, "the resto is a demo; a production site needs a live resto") {
				t.Errorf("%s: code=%d %+v", status, code, l)
			}
		} else if code != 0 || l.Status != "ok" {
			t.Errorf("%s: code=%d %+v", status, code, l)
		}
	}
}

func TestDoctorShellOverrideWebhookSecret(t *testing.T) {
	e, dir := doctorEnv(t)
	writeEnv(t, dir, ".env.local", "LAUDRO_API_URL="+e.srv.URL+"/v1\nLAUDRO_SITE_SECRET="+siteSecret+"\nSITE_URL=http://localhost:3210\nLAUDRO_WEBHOOK_SECRET=from_file_value\n")
	e.env["LAUDRO_WEBHOOK_SECRET"] = "from_shell_value"
	_, lines, out, _ := runDoctor(t, e, dir)
	l := find(t, lines, "env-source")
	if l.Status != "warn" || !strings.Contains(l.Detail, "LAUDRO_WEBHOOK_SECRET") || strings.Contains(l.Detail, "from_shell_value") || strings.Contains(l.Detail, "from_file_value") || strings.Contains(out, "from_shell_value") {
		t.Fatalf("%+v", l)
	}
}

func TestDoctorNotASiteFolder(t *testing.T) {
	e := newEnv(t)
	dir := t.TempDir()
	code, out, errs := e.run("doctor", "--dir", dir)
	if code != exitcode.Failed || out != "" || !strings.Contains(errs, "is not a site folder (no .env.local, .env or package.json)") || !strings.Contains(errs, "--dir <path>") {
		t.Fatalf("code=%d out=%q err=%q", code, out, errs)
	}
	code, out, errs = e.run("doctor", "--dir", dir, "--json")
	if code != exitcode.Failed || !strings.Contains(out+errs, `"not_a_site"`) {
		t.Fatalf("code=%d out=%q err=%q", code, out, errs)
	}
}

func TestDoctorProductionReasonsOnOwnLines(t *testing.T) {
	e, dir := doctorEnv(t)
	code, out, _ := e.run("doctor", "--dir", dir, "--production")
	if code != 1 {
		t.Fatalf("code=%d", code)
	}
	indent := "\n" + strings.Repeat(" ", 20)
	if strings.Contains(out, "; SITE_URL") || !strings.Contains(out, indent+"SITE_URL") {
		t.Fatalf("reasons not on own lines: %q", out)
	}
}
