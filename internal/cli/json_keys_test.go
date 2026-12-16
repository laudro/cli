package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/laudro/cli/internal/exitcode"
)

// camelKeyRe is the key style of every --json output (ENG-15): camelCase.
var camelKeyRe = regexp.MustCompile(`^[a-z][a-zA-Z0-9]*$`)

// oldSnakeKeys are the keys the CLI printed before v0.3.0. No --json output may hold them.
var oldSnakeKeys = []string{"default_lang", "language_settings", "secret_source"}

// bothKeysRestaurant is a resto as the manage API sends it after ENG-15 PR A: the snake keys and
// their camelCase twins side by side.
func bothKeysRestaurant() map[string]any {
	r := restaurantJSON()
	settings := []map[string]any{{"lang": "en", "web": true, "console": true}, {"lang": "et", "web": true, "console": false}}
	r["languages"] = []string{"en", "et"}
	r["default_lang"], r["defaultLang"] = "en", "en"
	r["language_settings"], r["languageSettings"] = settings, settings
	return r
}

// bothKeysLangs is a languages answer with the snake and the camel key.
func bothKeysLangs(def string, langs []string) map[string]any {
	return map[string]any{"default_lang": def, "defaultLang": def, "languages": langs}
}

// bothKeysAPI answers every manage route a --json command calls, plus /v1/health and /v1/site for doctor.
func bothKeysAPI(e *testEnv) {
	e.handler = func(w http.ResponseWriter, r *http.Request, _ int) {
		p := r.URL.Path
		switch {
		case p == "/manage/v1/auth/device":
			deviceStart(w)
		case p == "/manage/v1/auth/token":
			issued(w)
		case p == "/manage/v1/me":
			writeJSON(w, 200, map[string]any{
				"userId": "44444444-4444-4444-8444-444444444444", "tokenId": "33333333-3333-4333-8333-333333333333", "scopes": []string{"restaurants:read"},
				"tokenExpiresAt": "2027-02-17T12:00:00Z", "developer": map[string]any{"approved": true, "demoLimit": 3},
				"organisations": []map[string]any{{"id": oid, "name": "Agency Ltd", "role": "agency"}},
			})
		case p == "/manage/v1/organisations" && r.Method == "GET":
			writeJSON(w, 200, map[string]any{"organisations": []map[string]any{{"id": oid, "name": "Agency Ltd", "role": "agency"}}})
		case p == "/manage/v1/organisations" && r.Method == "POST":
			writeJSON(w, 201, map[string]any{"organisation": map[string]any{"id": oid, "name": "Client Ltd", "role": "agency"}})
		case p == "/manage/v1/restaurants" && r.Method == "GET":
			writeJSON(w, 200, map[string]any{"restaurants": []any{bothKeysRestaurant()}})
		case p == "/manage/v1/restaurants" && r.Method == "POST":
			writeJSON(w, 201, map[string]any{"restaurant": bothKeysRestaurant()})
		case p == "/manage/v1/restaurants/"+rid && r.Method == "DELETE":
			w.WriteHeader(204)
		case strings.HasSuffix(p, "/sites") && r.Method == "POST":
			writeJSON(w, 201, siteResponse("lds_live_abc123", false))
		case strings.HasSuffix(p, "/booking-manage-path"):
			writeJSON(w, 200, map[string]any{"siteId": siteID, "restaurantId": rid, "bookingManagePath": "/{lang}/booking/{token}"})
		case strings.HasSuffix(p, "/demo/reset"):
			writeJSON(w, 200, map[string]any{"restaurantId": rid, "reset": true})
		case strings.HasSuffix(p, "/demo/toggle-sold-out"):
			writeJSON(w, 200, map[string]any{"restaurantId": rid, "item": map[string]any{"id": oid, "name": "Mushroom soup"}, "soldOut": true, "soldOutUntil": "2026-11-19"})
		case strings.HasSuffix(p, "/requests"):
			writeJSON(w, 200, map[string]any{"requests": []any{
				map[string]any{"id": oid, "kind": "booking", "createdAt": "2026-11-20T10:00:00Z", "status": "new", "spam": false, "guestName": "Bea", "date": "2026-11-25", "time": "18:30", "partySize": 4},
			}})
		case strings.HasSuffix(p, "/languages") && r.Method == "POST":
			res := bothKeysLangs("en", []string{"en", "et", "ja"})
			res["pack"] = "none"
			res["draft_url"] = "https://developers.example.com/dashboard/restaurants/" + rid + "/languages?add=ja"
			res["draftUrl"] = res["draft_url"]
			writeJSON(w, 200, res)
		case strings.Contains(p, "/languages/") && r.Method == "DELETE":
			writeJSON(w, 200, bothKeysLangs("en", []string{"en"}))
		case strings.HasSuffix(p, "/default-lang"):
			writeJSON(w, 200, bothKeysLangs("et", []string{"en", "et"}))
		case p == "/v1/health":
			writeJSON(w, 200, map[string]any{"ok": true})
		case p == "/v1/site":
			writeJSON(w, 200, map[string]any{"id": rid, "status": "demo"})
		default:
			problem(w, 404, "not_found", "no route "+r.Method+" "+p)
		}
	}
}

// signedInEnv is a test env, signed in, whose fake API sends both key styles. The working
// directory is an empty folder, so lang commands write their files there.
func signedInEnv(t *testing.T) *testEnv {
	t.Helper()
	e := newEnv(t)
	e.signIn()
	bothKeysAPI(e)
	tmpSite(t, "")
	return e
}

func envRun(args ...string) func(t *testing.T) (int, string, string) {
	return func(t *testing.T) (int, string, string) {
		return signedInEnv(t).run(args...)
	}
}

// webhook401 runs webhook send against a site that answers 401 with a snake_case body (the site's
// own data, printed under body).
func webhook401(t *testing.T) (int, string, string) {
	srv, _ := whServer(t, 401, `{"error_code":"bad_signature"}`)
	dir := whDir(t, "LAUDRO_WEBHOOK_SECRET="+whSecret+"\n", "")
	return whRun(t, dir, nil, "--url", srv.URL, "--json")
}

// jsonCase is how one leaf command runs with --json. skip names the key paths whose values are
// user data passed through as is (their keys are not ours to name).
type jsonCase struct {
	run      func(t *testing.T) (int, string, string)
	wantCode int
	skip     []string
}

// jsonCases has one case per runnable leaf of the command tree, hidden old names included.
func jsonCases() map[string]jsonCase {
	cases := map[string]jsonCase{
		"version": {run: func(t *testing.T) (int, string, string) { return run("version", "--json") }},
		"auth login": {run: func(t *testing.T) (int, string, string) {
			e := newEnv(t)
			bothKeysAPI(e)
			return e.run("auth", "login", "--no-browser", "--json")
		}},
		"auth logout": {run: envRun("auth", "logout", "--json")},
		"auth status": {run: envRun("auth", "status", "--json")},
		"org list":    {run: envRun("org", "list", "--json")},
		"org create":  {run: envRun("org", "create", "--name", "Client Ltd", "--json")},
		"demo reset":  {run: envRun("demo", "reset", "--resto", rid, "--yes", "--json")},
		"demo flip": {run: func(t *testing.T) (int, string, string) {
			srv, _ := whServer(t, 200, `{"revalidated":["rb:menus"]}`)
			dir := whDir(t, "LAUDRO_WEBHOOK_SECRET="+whSecret+"\n", "")
			return signedInEnv(t).run("demo", "flip", "--resto", rid, "--dir", dir, "--url", srv.URL, "--json")
		}},
		"requests list": {
			run: envRun("requests", "list", "--resto", rid, "--json"),
		},
		"lang add":     {run: envRun("lang", "add", "ja", "--resto", rid, "--json")},
		"lang remove":  {run: envRun("lang", "remove", "et", "--resto", rid, "--json")},
		"lang list":    {run: envRun("lang", "list", "--resto", rid, "--json")},
		"lang default": {run: envRun("lang", "default", "et", "--resto", rid, "--json")},
		"lang pull":    {run: envRun("lang", "pull", "--resto", rid, "--json")},
		"init": {run: func(t *testing.T) (int, string, string) {
			return signedInEnv(t).run("init", filepath.Join(t.TempDir(), "site"), "--resto", rid, "--no-install", "--json")
		}},
		"doctor": {run: func(t *testing.T) (int, string, string) {
			e := signedInEnv(t)
			dir := t.TempDir()
			writeEnv(t, dir, ".env.local", "LAUDRO_API_URL="+e.srv.URL+"/v1\nLAUDRO_SITE_SECRET="+siteSecret+"\nSITE_URL=http://localhost:3210\nLAUDRO_WEBHOOK_SECRET=local-test\n")
			writePkg(t, dir, scaffoldSDK(t))
			return e.run("doctor", "--dir", dir, "--json")
		}},
		"update": {run: func(t *testing.T) (int, string, string) {
			return newSelf(t, "linux").run("update", "--json")
		}},
		"status": {run: func(t *testing.T) (int, string, string) {
			return signedInEnv(t).run("status", "--dir", t.TempDir(), "--json")
		}},
		// The answer of the API, passed through as it came.
		"reservations check": {run: func(t *testing.T) (int, string, string) {
			e, dir := resEnv(t, bookingBody(), okAvail)
			return e.run("reservations", "check", "--dir", dir, "--json")
		}},
		"api":   {run: envRun("api", "GET", "/me", "--json")},
		"issue": {run: envRun("issue", "--no-browser", "--json")},
		"link": {run: func(t *testing.T) (int, string, string) {
			return signedInEnv(t).run("link", "--resto", rid, "--dir", t.TempDir(), "--json")
		}},
		// On a 401 the output names where the secret came from; body is the site's answer as is.
		"webhook send": {run: webhook401, wantCode: exitcode.Failed, skip: []string{"body"}},
	}
	for _, g := range []string{"resto", "restaurants"} {
		cases[g+" list"] = jsonCase{run: envRun(g, "list", "--json")}
		cases[g+" create"] = jsonCase{run: envRun(g, "create", "--demo", "--name", "Demo Cafe", "--json")}
		cases[g+" delete"] = jsonCase{run: envRun(g, "delete", rid, "--yes", "--json")}
	}
	for _, g := range []string{"site", "sites"} {
		cases[g+" create"] = jsonCase{run: envRun(g, "create", "--resto", rid, "--json")}
		cases[g+" manage-path"] = jsonCase{run: envRun(g, "manage-path", "/{lang}/booking/{token}", "--resto", rid, "--site", siteID, "--json")}
	}
	return cases
}

// runnableLeaves walks the command tree (hidden commands too) and returns the path, without the
// root name, of every command that runs and has no subcommands.
func runnableLeaves() []string {
	root := newRoot(&app{d: Deps{}.withDefaults(), stdout: io.Discard, stderr: io.Discard})
	var out []string
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		if c.Runnable() && !c.HasSubCommands() {
			out = append(out, strings.TrimPrefix(c.CommandPath(), root.Name()+" "))
		}
		for _, s := range c.Commands() {
			walk(s)
		}
	}
	walk(root)
	sort.Strings(out)
	return out
}

// badKeys returns the path of every key in v that is not camelCase, except under the skipped paths.
func badKeys(v any, path string, skip map[string]bool) []string {
	var bad []string
	switch x := v.(type) {
	case map[string]any:
		for k, sub := range x {
			p := k
			if path != "" {
				p = path + "." + k
			}
			if !camelKeyRe.MatchString(k) {
				bad = append(bad, p)
			}
			if !skip[p] {
				bad = append(bad, badKeys(sub, p, skip)...)
			}
		}
	case []any:
		for _, sub := range x {
			bad = append(bad, badKeys(sub, path+"[]", skip)...)
		}
	}
	return bad
}

// oneJSONValue decodes s as exactly one JSON value.
func oneJSONValue(t *testing.T, s string) any {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(s))
	var v any
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("not JSON: %q: %v", s, err)
	}
	if _, err := dec.Token(); err != io.EOF {
		t.Fatalf("more than one JSON value: %q", s)
	}
	return v
}

func TestJSONOutputKeysAreCamelCase(t *testing.T) {
	cases := jsonCases()
	leaves := runnableLeaves()
	if len(leaves) == 0 {
		t.Fatal("no runnable commands found")
	}
	seen := map[string]bool{}
	for _, leaf := range leaves {
		seen[leaf] = true
		if _, ok := cases[leaf]; !ok {
			t.Errorf("command %q has no --json key test case: add one to jsonCases", leaf)
		}
	}
	for path := range cases {
		if !seen[path] {
			t.Errorf("jsonCases has %q, which is not a runnable command", path)
		}
	}
	for _, leaf := range leaves {
		c, ok := cases[leaf]
		if !ok {
			continue
		}
		t.Run(leaf, func(t *testing.T) {
			code, out, errs := c.run(t)
			if code != c.wantCode {
				t.Fatalf("code=%d, want %d; out=%q err=%q", code, c.wantCode, out, errs)
			}
			if strings.TrimSpace(out) == "" {
				t.Fatalf("no JSON on stdout; err=%q", errs)
			}
			for _, k := range oldSnakeKeys {
				if strings.Contains(out, `"`+k+`"`) {
					t.Errorf("stdout holds the old key %q: %s", k, out)
				}
			}
			skip := map[string]bool{}
			for _, s := range c.skip {
				skip[s] = true
			}
			if bad := badKeys(oneJSONValue(t, out), "", skip); len(bad) > 0 {
				sort.Strings(bad)
				t.Errorf("keys not camelCase: %v\nstdout: %s", bad, out)
			}
		})
	}

	t.Run("error object", func(t *testing.T) {
		for name, run := range map[string]func(t *testing.T) (int, string, string){
			"not signed in": func(t *testing.T) (int, string, string) {
				e := newEnv(t)
				bothKeysAPI(e)
				return e.run("resto", "list", "--json")
			},
			"usage": func(t *testing.T) (int, string, string) { return signedInEnv(t).run("resto", "nope", "--json") },
			"api error": func(t *testing.T) (int, string, string) {
				return signedInEnv(t).run("resto", "delete", "33333333-3333-4333-8333-333333333333", "--yes", "--json")
			},
		} {
			t.Run(name, func(t *testing.T) {
				code, out, errs := run(t)
				if code == exitcode.OK {
					t.Fatalf("command did not fail: out=%q", out)
				}
				m, ok := oneJSONValue(t, errs).(map[string]any)
				if !ok {
					t.Fatalf("stderr is not one JSON object: %q", errs)
				}
				keys := make([]string, 0, len(m))
				for k := range m {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				if strings.Join(keys, ",") != "code,message" {
					t.Fatalf("error object keys = %v, want code and message: %q", keys, errs)
				}
				if _, ok := m["code"].(string); !ok || m["message"] == "" {
					t.Fatalf("error object = %v", m)
				}
			})
		}
	})
}

func TestJSONRenamedKeysKeepTheirValues(t *testing.T) {
	wantSettings := `[{"console":true,"lang":"en","web":true},{"console":false,"lang":"et","web":true}]`
	checkResto := func(t *testing.T, r map[string]any) {
		t.Helper()
		if r["defaultLang"] != "en" || r["id"] != rid || r["organisationId"] != oid || r["name"] != "Demo Cafe" || r["status"] != "demo" ||
			r["sitesCount"] != float64(1) || r["demoEndsAt"] != "2026-12-19T12:00:00Z" {
			t.Fatalf("resto = %v", r)
		}
		if b, _ := json.Marshal(r["languages"]); string(b) != `["en","et"]` {
			t.Fatalf("languages = %s", b)
		}
		if b, _ := json.Marshal(r["languageSettings"]); string(b) != wantSettings {
			t.Fatalf("languageSettings = %s", b)
		}
	}

	t.Run("resto list", func(t *testing.T) {
		code, out, errs := signedInEnv(t).run("resto", "list", "--json")
		var rs []map[string]any
		if code != exitcode.OK || json.Unmarshal([]byte(out), &rs) != nil || len(rs) != 1 {
			t.Fatalf("code=%d out=%q err=%q", code, out, errs)
		}
		checkResto(t, rs[0])
	})
	t.Run("resto create", func(t *testing.T) {
		code, out, errs := signedInEnv(t).run("resto", "create", "--demo", "--name", "Demo Cafe", "--json")
		if code != exitcode.OK {
			t.Fatalf("code=%d err=%q", code, errs)
		}
		checkResto(t, jsonObj(t, out))
	})
	t.Run("resto list from a server without the camel keys", func(t *testing.T) {
		// The CLI still reads the snake keys (an API before ENG-15 PR A) and prints them camelCase.
		e := newEnv(t)
		e.signIn()
		e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
			r := restaurantJSON()
			r["default_lang"], r["languages"] = "fi", []string{"fi"}
			writeJSON(w, 200, map[string]any{"restaurants": []any{r}})
		}
		code, out, _ := e.run("resto", "list", "--json")
		var rs []map[string]any
		if code != exitcode.OK || json.Unmarshal([]byte(out), &rs) != nil || len(rs) != 1 {
			t.Fatalf("code=%d out=%q", code, out)
		}
		if rs[0]["defaultLang"] != "fi" {
			t.Fatalf("defaultLang = %v", rs[0]["defaultLang"])
		}
		if b, _ := json.Marshal(rs[0]["languageSettings"]); string(b) != `[]` {
			t.Fatalf("languageSettings without settings from the API = %s, want []", b)
		}
	})
	t.Run("resto list empty", func(t *testing.T) {
		e := newEnv(t)
		e.signIn()
		e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeJSON(w, 200, map[string]any{"restaurants": []any{}})
		}
		if code, out, _ := e.run("resto", "list", "--json"); code != exitcode.OK || out != "[]\n" {
			t.Fatalf("code=%d out=%q", code, out)
		}
	})
	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"lang remove", []string{"lang", "remove", "et", "--resto", rid, "--json"}, `{"defaultLang":"en","languages":["en"]}`},
		{"lang default", []string{"lang", "default", "et", "--resto", rid, "--json"}, `{"defaultLang":"et","languages":["en","et"]}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			code, out, errs := signedInEnv(t).run(c.args...)
			if code != exitcode.OK || strings.TrimSpace(out) != c.want {
				t.Fatalf("code=%d out=%q want %s err=%q", code, out, c.want, errs)
			}
		})
	}
	t.Run("webhook send 401", func(t *testing.T) {
		code, out, errs := webhook401(t)
		m := jsonObj(t, out)
		if code != exitcode.Failed || m["secretSource"] != ".env.local" || strings.Contains(out+errs, whSecret) {
			t.Fatalf("code=%d out=%q", code, out)
		}
		if _, has := m["secret_source"]; has {
			t.Fatalf("old key printed: %s", out)
		}
	})
}

// snakeAliases are the deprecated snake_case keys the manage API still sends next to their
// camelCase twins.
var snakeAliases = []string{"default_lang", "language_settings", "draft_url"}

// rewriteSnakeAliases runs the handler of e, then calls edit on every JSON object of its answer.
func rewriteSnakeAliases(e *testEnv, edit func(obj map[string]any)) {
	inner := e.handler
	e.handler = func(w http.ResponseWriter, r *http.Request, n int) {
		rec := httptest.NewRecorder()
		inner(rec, r, n)
		var v any
		if json.Unmarshal(rec.Body.Bytes(), &v) != nil {
			w.WriteHeader(rec.Code)
			_, _ = w.Write(rec.Body.Bytes())
			return
		}
		var walk func(v any)
		walk = func(v any) {
			switch x := v.(type) {
			case map[string]any:
				edit(x)
				for _, sub := range x {
					walk(sub)
				}
			case []any:
				for _, sub := range x {
					walk(sub)
				}
			}
		}
		walk(v)
		writeJSON(w, rec.Code, v)
	}
}

// AC9: the CLI reads the camelCase keys first, so it keeps working when the API drops the snake
// aliases, and a camelCase value wins over a different snake one.
func TestJSONReadsCamelKeysFirst(t *testing.T) {
	camelOnly := func(obj map[string]any) {
		for _, k := range snakeAliases {
			delete(obj, k)
		}
	}
	snakeDiffers := func(obj map[string]any) {
		if _, ok := obj["default_lang"]; ok {
			obj["default_lang"] = "fi"
		}
		if _, ok := obj["language_settings"]; ok {
			obj["language_settings"] = []any{map[string]any{"lang": "fi", "web": false, "console": false}}
		}
		if _, ok := obj["draft_url"]; ok {
			obj["draft_url"] = "https://wrong.example.com/"
		}
	}
	runWith := func(t *testing.T, edit func(map[string]any), args ...string) (int, string, string) {
		e := signedInEnv(t)
		if edit != nil {
			rewriteSnakeAliases(e, edit)
		}
		return e.run(args...)
	}
	// lang add prints the path of the file it wrote, which is in a new folder each run.
	dropFile := func(t *testing.T, out string) string {
		m := jsonObj(t, out)
		delete(m, "file")
		b, _ := json.Marshal(m)
		return string(b)
	}
	for _, c := range []struct {
		name string
		args []string
	}{
		{"resto list", []string{"resto", "list", "--json"}},
		{"resto list text", []string{"resto", "list"}},
		{"lang list", []string{"lang", "list", "--resto", rid, "--json"}},
		{"lang list text", []string{"lang", "list", "--resto", rid}},
		{"lang default", []string{"lang", "default", "et", "--resto", rid, "--json"}},
		{"lang default text", []string{"lang", "default", "et", "--resto", rid}},
		{"lang remove", []string{"lang", "remove", "et", "--resto", rid, "--json"}},
		{"lang add", []string{"lang", "add", "ja", "--resto", rid, "--json"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			code, want, errs := runWith(t, nil, c.args...)
			if code != exitcode.OK {
				t.Fatalf("both keys: code=%d err=%q", code, errs)
			}
			if c.name == "lang add" {
				want = dropFile(t, want)
				if m := jsonObj(t, want); m["defaultLang"] != "en" || !strings.HasSuffix(m["draftUrl"].(string), "/languages?add=ja") {
					t.Fatalf("both keys: lang add = %s", want)
				}
			}
			for name, edit := range map[string]func(map[string]any){"camel only": camelOnly, "snake differs": snakeDiffers} {
				code, got, errs := runWith(t, edit, c.args...)
				if code != exitcode.OK {
					t.Fatalf("%s: code=%d err=%q", name, code, errs)
				}
				if c.name == "lang add" {
					got = dropFile(t, got)
				}
				if got != want {
					t.Errorf("%s: out = %q, want %q", name, got, want)
				}
			}
		})
	}

	t.Run("resto create --lang sends both keys", func(t *testing.T) {
		e := signedInEnv(t)
		if code, _, errs := e.run("resto", "create", "--demo", "--name", "Kohvik", "--lang", "et"); code != exitcode.OK {
			t.Fatalf("code=%d err=%q", code, errs)
		}
		m := jsonObj(t, e.reqs[len(e.reqs)-1].Body)
		if m["defaultLang"] != "et" || m["default_lang"] != "et" {
			t.Fatalf("body = %s", e.reqs[len(e.reqs)-1].Body)
		}
	})
}

func TestReadmeAndChangelogSayCamelCase(t *testing.T) {
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join("..", "..", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if readme := read("README.md"); !strings.Contains(readme, "Every `--json` output uses camelCase keys") {
		t.Error("README.md does not say that every --json output uses camelCase keys")
	}
	changelog := read("CHANGELOG.md")
	const heading = "## [0.3.0] - " // Keep a Changelog 1.1.0
	i := strings.Index(changelog, heading)
	if i < 0 {
		t.Fatal("CHANGELOG.md has no 0.3.0 entry")
	}
	entry := changelog[i+len(heading):]
	if j := strings.Index(entry, "\n## "); j >= 0 {
		entry = entry[:j]
	}
	for _, s := range []string{"`default_lang` → `defaultLang`", "`language_settings` → `languageSettings`", "`secret_source` → `secretSource`"} {
		if !strings.Contains(entry, s) {
			t.Errorf("the v0.3.0 entry of CHANGELOG.md does not list %s", s)
		}
	}
}
