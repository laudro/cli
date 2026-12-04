package cli

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/laudro/cli/internal/exitcode"
	"github.com/laudro/cli/internal/packs"
)

const siteKitPackageJSON = `{"name":"my-site","dependencies":{"@laudrohq/site-kit":"^1.0.0","next":"16"}}`

// langServer answers the three language routes and the resto list. langs is the state.
func langServer(e *testEnv, langs []string, def string) {
	langServerPacks(e, langs, def, nil)
}

// langServerPacks is langServer with approved site packs (lang to nested words). The add route
// answers pack like the api: builtin for en and et, approved for a language in packs, else none.
func langServerPacks(e *testEnv, langs []string, def string, approved map[string]map[string]any) {
	e.handler = func(w http.ResponseWriter, r *http.Request, _ int) {
		switch {
		case r.Method == "GET" && r.URL.Path == "/manage/v1/restaurants":
			rj := restaurantJSON()
			rj["default_lang"], rj["languages"] = def, langs
			writeJSON(w, 200, map[string]any{"restaurants": []any{rj}})
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/languages"):
			var b map[string]string
			_ = json.Unmarshal([]byte(e.reqs[len(e.reqs)-1].Body), &b)
			res := map[string]any{"default_lang": def, "languages": append(append([]string{}, langs...), b["lang"])}
			switch _, ok := approved[b["lang"]]; {
			case strings.Split(b["lang"], "-")[0] == "en" || strings.Split(b["lang"], "-")[0] == "et":
				res["pack"] = "builtin"
			case ok:
				res["pack"] = "approved"
			default:
				res["pack"] = "none"
				res["draft_url"] = "https://developers.example.com/dashboard/restaurants/" + rid + "/languages?add=" + b["lang"]
			}
			writeJSON(w, 200, res)
		case r.Method == "GET" && strings.Contains(r.URL.Path, "/language-packs/") && strings.HasSuffix(r.URL.Path, "/site"):
			parts := strings.Split(r.URL.Path, "/")
			lang := parts[len(parts)-2]
			words, ok := approved[lang]
			if !ok {
				problem(w, 404, "not_found", "No approved site words for this language")
				return
			}
			writeJSON(w, 200, map[string]any{"lang": lang, "version": 1, "words": words})
		case r.Method == "DELETE" && strings.Contains(r.URL.Path, "/languages/"):
			writeJSON(w, 200, map[string]any{"default_lang": def, "languages": []string{def}})
		case r.Method == "PUT" && strings.HasSuffix(r.URL.Path, "/default-lang"):
			writeJSON(w, 200, map[string]any{"default_lang": "et", "languages": []string{"en", "et"}})
		default:
			problem(w, 404, "not_found", "no")
		}
	}
}

func tmpSite(t *testing.T, packageJSON string) string {
	t.Helper()
	dir := t.TempDir()
	if packageJSON != "" {
		if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(packageJSON), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	return dir
}

func fileText(t *testing.T, path string) (string, bool) {
	t.Helper()
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return "", false
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(b), true
}

func TestRestoCreateLang(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
		writeJSON(w, 201, map[string]any{"restaurant": restaurantJSON()})
	}
	if code, _, errs := e.run("resto", "create", "--demo", "--name", "Kohvik", "--lang", "et"); code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if !strings.Contains(e.reqs[0].Body, `"default_lang":"et"`) {
		t.Fatalf("body = %s", e.reqs[0].Body)
	}
	if code, _, _ := e.run("resto", "create", "--demo", "--name", "Cafe"); code != exitcode.OK {
		t.Fatal("create without --lang failed")
	}
	if strings.Contains(e.reqs[1].Body, "default_lang") {
		t.Fatalf("no --lang must send no default_lang: %s", e.reqs[1].Body)
	}
	n := len(e.reqs)
	for _, bad := range []string{"ET", "x", "xx-", "pt_BR", "english"} {
		if code, _, errs := e.run("resto", "create", "--demo", "--name", "X", "--lang", bad); code != exitcode.Usage || errs == "" {
			t.Errorf("--lang %q: code=%d err=%q", bad, code, errs)
		}
	}
	if len(e.reqs) != n {
		t.Fatal("a bad --lang reached the api")
	}
}

func TestLangRestoResolution(t *testing.T) {
	dir := tmpSite(t, "")
	e := newEnv(t)
	e.signIn()
	langServer(e, []string{"en"}, "en")

	// No resto anywhere: usage error, no request.
	if code, _, errs := e.run("lang", "list"); code != exitcode.Usage || !strings.Contains(errs, "--resto") || len(e.reqs) != 0 {
		t.Fatalf("code=%d err=%q reqs=%d", code, errs, len(e.reqs))
	}
	// .env.local in the current folder.
	if err := os.WriteFile(filepath.Join(dir, ".env.local"), []byte("LAUDRO_SITE_ID=x\nLAUDRO_RESTO_ID="+rid+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, errs := e.run("lang", "list"); code != exitcode.OK {
		t.Fatalf("env.local: code=%d err=%q", code, errs)
	}
	// The environment wins over the file; --resto wins over both.
	e.env["LAUDRO_RESTO_ID"] = "33333333-3333-4333-8333-333333333333"
	e.run("lang", "add", "ja")
	if got := e.reqs[len(e.reqs)-1].Path; !strings.Contains(got, "33333333-3333-4333-8333-333333333333") {
		t.Fatalf("env var not used: %s", got)
	}
	e.run("lang", "add", "ja", "--resto", oid)
	if got := e.reqs[len(e.reqs)-1].Path; !strings.Contains(got, oid) {
		t.Fatalf("--resto not used: %s", got)
	}
	if code, _, _ := e.run("lang", "add", "ja", "--resto", "nope"); code != exitcode.Usage {
		t.Fatal("bad --resto must be a usage error")
	}
}

func TestLangAddNoPackOutsideSiteKit(t *testing.T) {
	dir := tmpSite(t, `{"name":"php-site"}`)
	e := newEnv(t)
	e.signIn()
	langServer(e, []string{"en"}, "en")
	code, out, errs := e.run("lang", "add", "ja", "--resto", rid)
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	r := e.reqs[0]
	if r.Method != "POST" || r.Path != "/manage/v1/restaurants/"+rid+"/languages" || !strings.Contains(r.Body, `"lang":"ja"`) {
		t.Fatalf("req = %+v", r)
	}
	en, _ := packs.Get("en")
	got, ok := fileText(t, filepath.Join(dir, "laudro", "messages", "ja.json"))
	if !ok || got != string(en) {
		t.Fatalf("laudro/messages/ja.json must be en.json (exists=%v)", ok)
	}
	for _, want := range []string{"English", "not checked", "laudro/messages/ja.json"} {
		if !strings.Contains(out, want) {
			t.Errorf("out lacks %q:\n%s", want, out)
		}
	}
}

func TestLangAddPackOutsideSiteKit(t *testing.T) {
	dir := tmpSite(t, "")
	e := newEnv(t)
	e.signIn()
	langServer(e, []string{"en"}, "en")
	code, out, errs := e.run("lang", "add", "et", "--resto", rid)
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	et, _ := packs.Get("et")
	got, ok := fileText(t, filepath.Join(dir, "laudro", "messages", "et.json"))
	if !ok || got != string(et) {
		t.Fatalf("laudro/messages/et.json must be the et pack (exists=%v)", ok)
	}
	if strings.Contains(out, "not checked") {
		t.Errorf("a language with a pack must not get the warning:\n%s", out)
	}
}

func TestLangAddSiteKit(t *testing.T) {
	dir := tmpSite(t, siteKitPackageJSON)
	e := newEnv(t)
	e.signIn()
	langServer(e, []string{"en"}, "en")

	// A pack exists: no file at all.
	if code, out, errs := e.run("lang", "add", "et", "--resto", rid); code != exitcode.OK || strings.Contains(out, "not checked") {
		t.Fatalf("code=%d out=%q err=%q", code, out, errs)
	}
	if _, err := os.Stat(filepath.Join(dir, "src")); err == nil {
		t.Fatal("no file expected when a pack exists")
	}
	if _, err := os.Stat(filepath.Join(dir, "laudro")); err == nil {
		t.Fatal("a site-kit site gets no laudro/ folder")
	}

	// No pack: copy en.json to src/messages/ja.json and warn.
	code, out, errs := e.run("lang", "add", "ja", "--resto", rid)
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	en, _ := packs.Get("en")
	got, ok := fileText(t, filepath.Join(dir, "src", "messages", "ja.json"))
	if !ok || got != string(en) {
		t.Fatalf("src/messages/ja.json must be en.json (exists=%v)", ok)
	}
	for _, want := range []string{"English", "not checked", "src/messages/ja.json", "translate"} {
		if !strings.Contains(out, want) {
			t.Errorf("out lacks %q:\n%s", want, out)
		}
	}

	// An existing file is never overwritten.
	own := `{"book":"予約"}`
	if err := os.WriteFile(filepath.Join(dir, "src", "messages", "ja.json"), []byte(own), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out, _ := e.run("lang", "add", "ja", "--resto", rid); code != exitcode.OK || strings.Contains(out, "not checked") {
		t.Fatalf("second add: code=%d out=%q", code, out)
	}
	if got, _ := fileText(t, filepath.Join(dir, "src", "messages", "ja.json")); got != own {
		t.Fatalf("existing file was overwritten: %q", got)
	}
}

func TestLangAddJSONAndErrors(t *testing.T) {
	tmpSite(t, "")
	e := newEnv(t)
	e.signIn()
	langServer(e, []string{"en"}, "en")
	code, out, _ := e.run("lang", "add", "ja", "--resto", rid, "--json")
	m := jsonObj(t, out)
	if code != 0 || m["lang"] != "ja" || m["warning"] == nil {
		t.Fatalf("json = %q", out)
	}
	n := len(e.reqs)
	for _, bad := range []string{"FI", "f", "ja-", "fine-FI", "pt_BR"} {
		if code, _, errs := e.run("lang", "add", bad, "--resto", rid); code != exitcode.Usage || errs == "" {
			t.Errorf("%q: code=%d err=%q", bad, code, errs)
		}
	}
	if len(e.reqs) != n {
		t.Fatal("a bad code reached the api")
	}
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
		problem(w, 404, "not_found", "Unknown restaurant")
	}
	dir := tmpSite(t, "")
	if code, _, _ := e.run("lang", "add", "ja", "--resto", rid); code == exitcode.OK {
		t.Fatal("api error must fail")
	}
	if _, err := os.Stat(filepath.Join(dir, "laudro")); err == nil {
		t.Fatal("no file may be written when the api refuses")
	}
}

func TestLangRemove(t *testing.T) {
	tmpSite(t, "")
	e := newEnv(t)
	e.signIn()
	langServer(e, []string{"en", "ja"}, "en")
	code, out, errs := e.run("lang", "remove", "ja", "--resto", rid)
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if r := e.reqs[0]; r.Method != "DELETE" || r.Path != "/manage/v1/restaurants/"+rid+"/languages/ja" {
		t.Fatalf("req = %+v", r)
	}
	if !strings.Contains(out, "translations stay") {
		t.Errorf("out must say translations stay:\n%s", out)
	}
	// The api refuses the default: its message and a failing exit.
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
		problem(w, 409, "conflict", "This is the default language of the restaurant, so it cannot be removed.")
	}
	code, _, errs = e.run("lang", "remove", "en", "--resto", rid)
	if code == exitcode.OK || !strings.Contains(errs, "default language") {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if code, _, _ := e.run("lang", "remove", "EN", "--resto", rid); code != exitcode.Usage {
		t.Fatal("bad code must be a usage error")
	}
}

func TestLangList(t *testing.T) {
	dir := tmpSite(t, siteKitPackageJSON)
	if err := os.MkdirAll(filepath.Join(dir, "src", "messages"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "messages", "ja.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	e := newEnv(t)
	e.signIn()
	langServer(e, []string{"en", "et", "ja", "de"}, "en")
	code, out, errs := e.run("lang", "list", "--resto", rid)
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	rows := map[string]string{}
	for _, l := range strings.Split(out, "\n")[1:] {
		if f := strings.Fields(l); len(f) > 0 {
			rows[f[0]] = l
		}
	}
	if !strings.Contains(rows["en"], "default") || strings.Contains(rows["et"], "default") {
		t.Errorf("default marking wrong:\n%s", out)
	}
	if !strings.Contains(rows["et"], "pack") || !strings.Contains(rows["ja"], "site file") || strings.Contains(rows["de"], "pack") {
		t.Errorf("pack or site file marking wrong:\n%s", out)
	}
	code, out, _ = e.run("lang", "list", "--resto", rid, "--json")
	var arr []map[string]any
	if err := json.Unmarshal([]byte(out), &arr); err != nil || code != 0 || len(arr) != 4 {
		t.Fatalf("json = %q (%v)", out, err)
	}
	if arr[0]["lang"] != "en" || arr[0]["default"] != true || arr[1]["pack"] != true || arr[2]["siteFile"] != true {
		t.Fatalf("json rows = %v", arr)
	}
}

func TestLangListSettings(t *testing.T) {
	tmpSite(t, "")
	e := newEnv(t)
	e.signIn()
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
		rj := restaurantJSON()
		rj["default_lang"], rj["languages"] = "en", []string{"en", "et", "ja"}
		rj["language_settings"] = []map[string]any{
			{"lang": "en", "web": true, "console": true},
			{"lang": "et", "web": true, "console": false},
			{"lang": "ja", "web": false, "console": true},
		}
		writeJSON(w, 200, map[string]any{"restaurants": []any{rj}})
	}
	code, out, errs := e.run("lang", "list", "--resto", rid)
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if h := strings.Fields(lines[0]); len(h) < 4 || h[2] != "WEBSITE" || h[3] != "CONSOLE" {
		t.Fatalf("header = %q", lines[0])
	}
	rows := map[string][]string{}
	for _, l := range lines[1:] {
		f := strings.Fields(l)
		rows[f[0]] = f
	}
	// Columns: LANG DEFAULT WEBSITE CONSOLE ...
	if rows["en"][2] != "on" || rows["en"][3] != "on" || rows["et"][2] != "on" || rows["et"][3] != "off" || rows["ja"][2] != "off" || rows["ja"][3] != "on" {
		t.Errorf("website or console marking wrong:\n%s", out)
	}
	_, out, _ = e.run("lang", "list", "--resto", rid, "--json")
	var arr []map[string]any
	if err := json.Unmarshal([]byte(out), &arr); err != nil || len(arr) != 3 {
		t.Fatalf("json = %q (%v)", out, err)
	}
	if arr[2]["website"] != false || arr[2]["console"] != true || arr[1]["console"] != false {
		t.Fatalf("json rows = %v", arr)
	}
}

func TestLangListOlderServer(t *testing.T) {
	tmpSite(t, "")
	e := newEnv(t)
	e.signIn()
	langServer(e, []string{"en", "ja"}, "en") // no language_settings in the answer
	code, out, errs := e.run("lang", "list", "--resto", rid)
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if strings.Contains(out, "WEBSITE") || strings.Contains(out, "CONSOLE") || strings.Contains(out, " on") || strings.Contains(out, "off") {
		t.Errorf("no settings must show no Website or Console info:\n%s", out)
	}
	_, out, _ = e.run("lang", "list", "--resto", rid, "--json")
	var arr []map[string]any
	if err := json.Unmarshal([]byte(out), &arr); err != nil || len(arr) != 2 {
		t.Fatalf("json = %q (%v)", out, err)
	}
	if _, ok := arr[0]["website"]; ok {
		t.Fatalf("json must not invent website: %v", arr[0])
	}
}

func TestLangDefault(t *testing.T) {
	tmpSite(t, "")
	e := newEnv(t)
	e.signIn()
	langServer(e, []string{"en"}, "en")
	code, out, errs := e.run("lang", "default", "et", "--resto", rid)
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if r := e.reqs[0]; r.Method != "PUT" || r.Path != "/manage/v1/restaurants/"+rid+"/default-lang" || !strings.Contains(r.Body, `"lang":"et"`) {
		t.Fatalf("req = %+v", r)
	}
	if !strings.Contains(out, "stays as it is") {
		t.Errorf("out must say existing text stays:\n%s", out)
	}
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
		problem(w, 409, "not_demo", "The default language can only be changed while the restaurant is a demo.")
	}
	code, _, errs = e.run("lang", "default", "et", "--resto", rid)
	if code == exitcode.OK || !strings.Contains(errs, "only be changed while the restaurant is a demo") {
		t.Fatalf("code=%d err=%q", code, errs)
	}
}

func TestLangPull(t *testing.T) {
	dir := tmpSite(t, `{"name":"php"}`)
	e := newEnv(t)
	e.signIn()
	langServer(e, []string{"en", "et", "ja"}, "en")
	code, out, errs := e.run("lang", "pull", "--resto", rid)
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	for _, c := range []string{"en", "et"} {
		want, _ := packs.Get(c)
		if got, ok := fileText(t, filepath.Join(dir, "laudro", "messages", c+".json")); !ok || got != string(want) {
			t.Errorf("%s.json missing or wrong", c)
		}
	}
	if _, ok := fileText(t, filepath.Join(dir, "laudro", "messages", "ja.json")); ok {
		t.Error("ja has no pack: pull must not write it")
	}
	if !strings.Contains(out, "ja") {
		t.Errorf("out must mention the language without a pack:\n%s", out)
	}
	// Pull replaces a changed file.
	p := filepath.Join(dir, "laudro", "messages", "et.json")
	if err := os.WriteFile(p, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.run("lang", "pull", "--resto", rid)
	if want, _ := packs.Get("et"); func() string { g, _ := fileText(t, p); return g }() != string(want) {
		t.Error("pull must rewrite the file")
	}
}

func TestLangPullSiteKit(t *testing.T) {
	dir := tmpSite(t, siteKitPackageJSON)
	e := newEnv(t)
	e.signIn()
	langServer(e, []string{"en", "et"}, "en")
	code, out, _ := e.run("lang", "pull", "--resto", rid)
	if code != exitcode.OK || !strings.Contains(out, "not needed") {
		t.Fatalf("code=%d out=%q", code, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "laudro")); err == nil {
		t.Fatal("a site-kit site gets no laudro/ folder")
	}
}

var approvedJa = map[string]map[string]any{"ja": {"nav": map[string]any{"book": "予約"}, "title": "タイトル"}}

func TestLangAddApprovedPack(t *testing.T) {
	for _, tc := range []struct{ name, pkg, rel string }{
		{"site-kit", siteKitPackageJSON, "src/messages/ja.json"},
		{"other", `{"name":"php"}`, "laudro/messages/ja.json"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := tmpSite(t, tc.pkg)
			e := newEnv(t)
			e.signIn()
			langServerPacks(e, []string{"en"}, "en", approvedJa)
			code, out, errs := e.run("lang", "add", "ja", "--resto", rid)
			if code != exitcode.OK {
				t.Fatalf("code=%d err=%q", code, errs)
			}
			if len(e.reqs) != 2 || e.reqs[1].Method != "GET" || e.reqs[1].Path != "/manage/v1/restaurants/"+rid+"/language-packs/ja/site" {
				t.Fatalf("reqs = %+v", e.reqs)
			}
			got, ok := fileText(t, filepath.Join(dir, filepath.FromSlash(tc.rel)))
			if !ok {
				t.Fatalf("%s not written", tc.rel)
			}
			var words map[string]any
			if err := json.Unmarshal([]byte(got), &words); err != nil || words["title"] != "タイトル" || words["nav"].(map[string]any)["book"] != "予約" {
				t.Fatalf("file = %q (%v)", got, err)
			}
			if strings.Contains(out, "not checked") || strings.Contains(out, "Warning") || !strings.Contains(out, tc.rel) {
				t.Errorf("out:\n%s", out)
			}
		})
	}
}

func TestLangAddNoPackPrintsDraftURL(t *testing.T) {
	tmpSite(t, "")
	e := newEnv(t)
	e.signIn()
	langServerPacks(e, []string{"en"}, "en", approvedJa)
	code, out, errs := e.run("lang", "add", "de", "--resto", rid)
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	for _, want := range []string{"not checked", "https://developers.example.com/dashboard/restaurants/" + rid + "/languages?add=de"} {
		if !strings.Contains(out, want) {
			t.Errorf("out lacks %q:\n%s", want, out)
		}
	}
	if len(e.reqs) != 1 {
		t.Fatalf("no pack must not fetch a pack: %+v", e.reqs)
	}
	_, out, _ = e.run("lang", "add", "de", "--resto", rid, "--json")
	if !strings.Contains(out, `"draftUrl"`) || !strings.Contains(out, `"pack":"none"`) {
		t.Errorf("json lacks pack or draftUrl: %s", out)
	}
}

func TestLangAddBuiltinWritesNoPackFetch(t *testing.T) {
	tmpSite(t, siteKitPackageJSON)
	e := newEnv(t)
	e.signIn()
	langServerPacks(e, []string{"en"}, "en", approvedJa)
	if code, _, _ := e.run("lang", "add", "et", "--resto", rid); code != exitcode.OK {
		t.Fatal("add et failed")
	}
	if len(e.reqs) != 1 {
		t.Fatalf("builtin must not fetch a pack: %+v", e.reqs)
	}
}

func TestLangPullApprovedPack(t *testing.T) {
	dir := tmpSite(t, `{"name":"php"}`)
	e := newEnv(t)
	e.signIn()
	langServerPacks(e, []string{"en", "ja", "de"}, "en", approvedJa)
	p := filepath.Join(dir, "laudro", "messages", "ja.json")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errs := e.run("lang", "pull", "--resto", rid)
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	got, _ := fileText(t, p)
	if !strings.Contains(got, "タイトル") {
		t.Fatalf("ja.json not replaced: %q", got)
	}
	if !strings.Contains(out, "laudro/messages/ja.json") || !strings.Contains(out, "approved") {
		t.Errorf("out must say the approved pack replaced the file:\n%s", out)
	}
	// The 404 for de keeps the old behaviour: no file, listed as without a pack.
	if _, ok := fileText(t, filepath.Join(dir, "laudro", "messages", "de.json")); ok {
		t.Error("de has no approved pack: pull must not write it")
	}
	if !strings.Contains(out, "de") {
		t.Errorf("out must mention de:\n%s", out)
	}
	// Built-in languages never ask for a pack.
	for _, r := range e.reqs {
		if strings.Contains(r.Path, "/language-packs/en/") {
			t.Errorf("built-in en must not fetch a pack: %s", r.Path)
		}
	}
}

func TestLangPullApprovedPackSiteKit(t *testing.T) {
	dir := tmpSite(t, siteKitPackageJSON)
	e := newEnv(t)
	e.signIn()
	langServerPacks(e, []string{"en", "et", "ja"}, "en", approvedJa)
	code, out, errs := e.run("lang", "pull", "--resto", rid)
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if got, ok := fileText(t, filepath.Join(dir, "src", "messages", "ja.json")); !ok || !strings.Contains(got, "タイトル") {
		t.Fatalf("src/messages/ja.json = %q (%v)", got, ok)
	}
	if _, err := os.Stat(filepath.Join(dir, "laudro")); err == nil {
		t.Fatal("a site-kit site gets no laudro/ folder")
	}
	if !strings.Contains(out, "src/messages/ja.json") {
		t.Errorf("out:\n%s", out)
	}
}

func TestLangPullSkipsBadCodes(t *testing.T) {
	dir := tmpSite(t, `{"name":"php"}`)
	e := newEnv(t)
	e.signIn()
	langServerPacks(e, []string{"en", "../../x"}, "en", map[string]map[string]any{"../../x": {"a": "b"}})
	code, out, errs := e.run("lang", "pull", "--resto", rid)
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if _, ok := fileText(t, filepath.Join(dir, "x.json")); ok {
		t.Fatal("a bad code from the server escaped the messages folder")
	}
	for _, r := range e.reqs {
		if strings.Contains(r.Path, "language-packs") {
			t.Fatalf("a bad code must not reach the api: %s", r.Path)
		}
	}
	if !strings.Contains(out, "Skipped") {
		t.Errorf("out must say the code was skipped:\n%s", out)
	}
}

func TestLangAddNoPackExistingFilePrintsDraftURL(t *testing.T) {
	dir := tmpSite(t, "")
	if err := os.MkdirAll(filepath.Join(dir, "laudro", "messages"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "laudro", "messages", "de.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	e := newEnv(t)
	e.signIn()
	langServerPacks(e, []string{"en"}, "en", nil)
	_, out, _ := e.run("lang", "add", "de", "--resto", rid)
	if !strings.Contains(out, "?add=de") {
		t.Errorf("draft url must print even when the file exists:\n%s", out)
	}
}

func TestLangAddApprovedKeptFileJSON(t *testing.T) {
	dir := tmpSite(t, siteKitPackageJSON)
	if err := os.MkdirAll(filepath.Join(dir, "src", "messages"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "messages", "ja.json"), []byte("own"), 0o644); err != nil {
		t.Fatal(err)
	}
	e := newEnv(t)
	e.signIn()
	langServerPacks(e, []string{"en"}, "en", approvedJa)
	code, out, _ := e.run("lang", "add", "ja", "--resto", rid, "--json")
	if code != exitcode.OK {
		t.Fatalf("code=%d out=%q", code, out)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got["kept"] != "src/messages/ja.json" || got["file"] != nil || got["note"] == nil {
		t.Fatalf("json = %v", got)
	}
	if b, _ := fileText(t, filepath.Join(dir, "src", "messages", "ja.json")); b != "own" {
		t.Fatal("own file changed")
	}
}

func TestLangAddApprovedThen404FallsBack(t *testing.T) {
	dir := tmpSite(t, "")
	e := newEnv(t)
	e.signIn()
	langServerPacks(e, []string{"en"}, "en", approvedJa)
	h := e.handler
	e.handler = func(w http.ResponseWriter, r *http.Request, n int) {
		if r.Method == "GET" && strings.Contains(r.URL.Path, "/language-packs/") {
			problem(w, 404, "not_found", "gone")
			return
		}
		h(w, r, n)
	}
	code, out, errs := e.run("lang", "add", "ja", "--resto", rid)
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	en, _ := packs.Get("en")
	if got, ok := fileText(t, filepath.Join(dir, "laudro", "messages", "ja.json")); !ok || got != string(en) {
		t.Fatal("must fall back to the English copy")
	}
	if !strings.Contains(out, "not checked") {
		t.Errorf("out:\n%s", out)
	}
}

func TestLangPullSiteKitNothingWrittenShape(t *testing.T) {
	tmpSite(t, siteKitPackageJSON)
	e := newEnv(t)
	e.signIn()
	langServerPacks(e, []string{"en", "de"}, "en", nil)
	code, out, _ := e.run("lang", "pull", "--resto", rid, "--json")
	if code != exitcode.OK {
		t.Fatalf("code=%d", code)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"written", "replaced", "noPack"} {
		if _, ok := got[k]; !ok {
			t.Errorf("json lacks %q: %v", k, got)
		}
	}
	if np, _ := got["noPack"].([]any); len(np) != 1 || np[0] != "de" {
		t.Errorf("noPack = %v", got["noPack"])
	}
	_, out, _ = e.run("lang", "pull", "--resto", rid)
	if !strings.Contains(out, "not needed") || !strings.Contains(out, "de") {
		t.Errorf("out:\n%s", out)
	}
}

func TestLangPullFetchErrorReportsProgress(t *testing.T) {
	dir := tmpSite(t, `{"name":"php"}`)
	e := newEnv(t)
	e.signIn()
	langServerPacks(e, []string{"en", "et", "ja"}, "en", approvedJa)
	h := e.handler
	e.handler = func(w http.ResponseWriter, r *http.Request, n int) {
		if r.Method == "GET" && strings.Contains(r.URL.Path, "/language-packs/") {
			problem(w, 500, "internal", "boom")
			return
		}
		h(w, r, n)
	}
	code, out, _ := e.run("lang", "pull", "--resto", rid)
	if code == exitcode.OK {
		t.Fatal("a fetch error must fail")
	}
	if !strings.Contains(out, "Wrote laudro/messages/et.json") {
		t.Errorf("files written so far must be reported:\n%s", out)
	}
	if _, ok := fileText(t, filepath.Join(dir, "laudro", "messages", "et.json")); !ok {
		t.Error("et.json must stay written")
	}
}

func TestLangAddRegionalBuiltin(t *testing.T) {
	et, _ := packs.Get("et")
	for _, tc := range []struct{ pkg, rel string }{
		{siteKitPackageJSON, "src/messages/et-EE.json"},
		{`{"name":"php"}`, "laudro/messages/et-EE.json"},
	} {
		dir := tmpSite(t, tc.pkg)
		e := newEnv(t)
		e.signIn()
		langServerPacks(e, []string{"en"}, "en", nil)
		code, out, errs := e.run("lang", "add", "et-EE", "--resto", rid)
		if code != exitcode.OK {
			t.Fatalf("code=%d err=%q", code, errs)
		}
		if got, ok := fileText(t, filepath.Join(dir, filepath.FromSlash(tc.rel))); !ok || got != string(et) {
			t.Errorf("%s must hold the et words (exists=%v)", tc.rel, ok)
		}
		if strings.Contains(out, "not checked") {
			t.Errorf("no warning for a regional built-in:\n%s", out)
		}
	}
}

func TestLangPackJSONNotHTMLEscaped(t *testing.T) {
	tmpSite(t, "")
	e := newEnv(t)
	e.signIn()
	langServerPacks(e, []string{"en"}, "en", map[string]map[string]any{"ja": {"a": "Tom & <b>"}})
	dir, _ := os.Getwd()
	e.run("lang", "add", "ja", "--resto", rid)
	if got, _ := fileText(t, filepath.Join(dir, "laudro", "messages", "ja.json")); !strings.Contains(got, "Tom & <b>") {
		t.Errorf("file = %q", got)
	}
}
