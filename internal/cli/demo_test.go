package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/laudro/cli/internal/exitcode"
)

const flipDishID = "66666666-6666-4666-8666-666666666666"

// flipAPI is a fake manage API whose toggle-sold-out call answers soldOut (until 2026-11-19 when sold out).
func flipAPI(e *testEnv, soldOut bool) {
	e.handler = func(w http.ResponseWriter, r *http.Request, _ int) {
		if r.Method != http.MethodPost || r.URL.Path != "/manage/v1/restaurants/"+rid+"/demo/toggle-sold-out" {
			problem(w, 404, "not_found", "no route "+r.Method+" "+r.URL.Path)
			return
		}
		var until any
		if soldOut {
			until = "2026-11-19"
		}
		writeJSON(w, 200, map[string]any{"restaurantId": rid, "item": map[string]any{"id": flipDishID, "name": "Mushroom soup"}, "soldOut": soldOut, "soldOutUntil": until})
	}
}

// flipSiteDir is a site folder with the webhook secret and the site id in .env.local.
func flipSiteDir(t *testing.T) string {
	return whDir(t, "LAUDRO_WEBHOOK_SECRET="+whSecret+"\nLAUDRO_SITE_ID="+siteID+"\n", "")
}

func TestDemoFlipTogglesDishAndSendsMenusWebhook(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	flipAPI(e, true)
	srv, hits := whServer(t, 200, `{"revalidated":["rb:menus"]}`)
	target := srv.URL + "/api/laudro-webhook"
	code, out, errs := e.run("demo", "flip", "--resto", rid, "--dir", flipSiteDir(t), "--url", target)
	if code != exitcode.OK {
		t.Fatalf("code=%d out=%q err=%q", code, out, errs)
	}
	want := "Dish \"Mushroom soup\" is now sold out until 2026-11-19.\n" +
		"Sent rb:menus to " + target + ": status 200. Reload the menu page to see the change.\n"
	if out != want {
		t.Fatalf("out = %q, want %q", out, want)
	}
	if len(e.reqs) != 1 || e.reqs[0].Method != http.MethodPost || e.reqs[0].Path != "/manage/v1/restaurants/"+rid+"/demo/toggle-sold-out" {
		t.Fatalf("api requests = %+v", e.reqs)
	}
	if e.reqs[0].Key == "" || e.reqs[0].Auth != "Bearer "+secretToken {
		t.Fatalf("no Idempotency-Key or token: %+v", e.reqs[0])
	}
	if len(*hits) != 1 {
		t.Fatalf("webhook hits = %d", len(*hits))
	}
	h := (*hits)[0]
	sig := h.header.Get("laudro-signature")
	if sig == "" || sig != h.header.Get("rb-signature") || !strings.HasPrefix(sig, "t=") || !verifyIndependent(whSecret, sig, h.body) {
		t.Fatalf("bad signature %q", sig)
	}
	if h.header.Get("content-type") != "application/json" {
		t.Fatalf("content-type = %q", h.header.Get("content-type"))
	}
	var m map[string]any
	if err := json.Unmarshal(h.body, &m); err != nil {
		t.Fatal(err)
	}
	if m["event"] != "content.updated" || m["site_id"] != siteID {
		t.Fatalf("body = %s", h.body)
	}
	if b, _ := json.Marshal(m["tags"]); string(b) != `["rb:menus"]` {
		t.Fatalf("tags = %s", b)
	}

	// A second run sends a new Idempotency-Key: it is a new flip, not a replay.
	if code, _, errs := e.run("demo", "flip", "--resto", rid, "--dir", flipSiteDir(t), "--url", target); code != exitcode.OK {
		t.Fatalf("second run: code=%d err=%q", code, errs)
	}
	if e.reqs[1].Key == "" || e.reqs[1].Key == e.reqs[0].Key {
		t.Fatalf("keys: %q then %q", e.reqs[0].Key, e.reqs[1].Key)
	}
}

func TestDemoFlipBackOnSaleAndJSON(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	flipAPI(e, false)
	srv, hits := whServer(t, 200, `{"revalidated":["rb:menus"]}`)
	target := srv.URL + "/api/laudro-webhook"
	dir := flipSiteDir(t)
	code, out, errs := e.run("demo", "flip", "--resto", rid, "--dir", dir, "--url", target)
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if !strings.HasPrefix(out, "Dish \"Mushroom soup\" is on sale again.\nSent rb:menus to "+target+": status 200.") {
		t.Fatalf("out = %q", out)
	}

	code, out, errs = e.run("demo", "flip", "--resto", rid, "--dir", dir, "--url", target, "--json")
	if code != exitcode.OK {
		t.Fatalf("json: code=%d err=%q", code, errs)
	}
	want := `{"item":{"id":"` + flipDishID + `","name":"Mushroom soup"},"restaurantId":"` + rid + `","soldOut":false,"soldOutUntil":null,"webhook":{"status":200,"url":"` + target + `"}}`
	if got, _ := json.Marshal(oneJSONValue(t, out)); string(got) != want {
		t.Fatalf("json = %s, want %s", got, want)
	}
	if len(*hits) != 2 {
		t.Fatalf("webhook hits = %d", len(*hits))
	}

	flipAPI(e, true)
	_, out, _ = e.run("demo", "flip", "--resto", rid, "--dir", dir, "--url", target, "--json")
	if m := jsonObj(t, out); m["soldOut"] != true || m["soldOutUntil"] != "2026-11-19" {
		t.Fatalf("sold out json = %s", out)
	}
}

func TestDemoFlipRefusesNonDemoAndSendsNoWebhook(t *testing.T) {
	for _, asJSON := range []bool{false, true} {
		e := newEnv(t)
		e.signIn()
		e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
			problem(w, 409, "not_demo", "The restaurant is not a demo.")
		}
		srv, hits := whServer(t, 200, `{}`)
		args := []string{"demo", "flip", "--resto", rid, "--dir", flipSiteDir(t), "--url", srv.URL}
		if asJSON {
			args = append(args, "--json")
		}
		code, out, errs := e.run(args...)
		if code != exitcode.Failed || out != "" {
			t.Fatalf("json=%v: code=%d out=%q err=%q", asJSON, code, out, errs)
		}
		const msg = "only a demo resto can be changed with laudro demo flip; a live or paused resto is never changed"
		if !strings.Contains(errs, msg) {
			t.Fatalf("json=%v: err = %q", asJSON, errs)
		}
		if asJSON && jsonObj(t, errs)["code"] != "not_demo" {
			t.Fatalf("error code: %q", errs)
		}
		if len(*hits) != 0 {
			t.Fatalf("json=%v: a webhook was sent for a resto that is not a demo", asJSON)
		}
	}

	// Other API errors are reported as they are, and send no webhook either.
	e := newEnv(t)
	e.signIn()
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
		problem(w, 404, "not_found", "This demo has no dish.")
	}
	srv, hits := whServer(t, 200, `{}`)
	if code, _, errs := e.run("demo", "flip", "--resto", rid, "--dir", flipSiteDir(t), "--url", srv.URL); code != exitcode.Failed || !strings.Contains(errs, "This demo has no dish.") || len(*hits) != 0 {
		t.Fatalf("404: code=%d err=%q hits=%d", code, errs, len(*hits))
	}
}

func TestDemoFlipWithoutSecretChangesNothing(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	flipAPI(e, true)
	srv, hits := whServer(t, 200, `{}`)

	site := whDir(t, "LAUDRO_SITE_ID="+siteID+"\n", "SITE_URL=http://localhost:3210\n")
	code, out, errs := e.run("demo", "flip", "--resto", rid, "--dir", site, "--url", srv.URL)
	if code != exitcode.Usage || out != "" || !strings.Contains(errs, "LAUDRO_WEBHOOK_SECRET is not set") {
		t.Fatalf("site folder: code=%d out=%q err=%q", code, out, errs)
	}
	code, _, errs = e.run("demo", "flip", "--resto", rid, "--dir", t.TempDir(), "--url", srv.URL)
	if code != exitcode.Usage || !strings.Contains(errs, "is not a site folder") {
		t.Fatalf("empty folder: code=%d err=%q", code, errs)
	}
	code, _, errs = e.run("demo", "flip", "--resto", rid, "--dir", flipSiteDir(t), "--url", "ftp://localhost/x")
	if code != exitcode.Usage || !strings.Contains(errs, "the webhook url must be an http or https url") {
		t.Fatalf("bad url: code=%d err=%q", code, errs)
	}
	if code, _, _ := e.run("demo", "flip", "--dir", flipSiteDir(t), "--url", srv.URL); code != exitcode.Usage {
		t.Fatalf("no --resto: code=%d", code)
	}
	if len(e.reqs) != 0 || len(*hits) != 0 {
		t.Fatalf("api requests=%d webhook hits=%d, want none", len(e.reqs), len(*hits))
	}

	// The secret in the shell environment is enough.
	e.env["LAUDRO_WEBHOOK_SECRET"] = whSecret
	if code, _, errs := e.run("demo", "flip", "--resto", rid, "--dir", site, "--url", srv.URL); code != exitcode.OK || len(e.reqs) != 1 || len(*hits) != 1 {
		t.Fatalf("shell secret: code=%d err=%q reqs=%d hits=%d", code, errs, len(e.reqs), len(*hits))
	}
}

func TestDemoFlipSiteDownSaysHowToRefresh(t *testing.T) {
	down := httptest.NewServer(http.NotFoundHandler())
	downURL := down.URL + "/api/laudro-webhook"
	down.Close()
	srv500, _ := whServer(t, 500, `{"error":"boom"}`)
	html, _ := whServer(t, 200, `<!doctype html><html></html>`)
	for _, c := range []struct {
		name, url, reason string
	}{
		{"down", downURL, "could not reach " + downURL},
		{"500", srv500.URL + "/api/laudro-webhook", "the site answered 500"},
		{"html", html.URL + "/api/laudro-webhook", "not the webhook route"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.signIn()
			flipAPI(e, true)
			code, out, errs := e.run("demo", "flip", "--resto", rid, "--dir", flipSiteDir(t), "--url", c.url)
			if code != exitcode.Failed {
				t.Fatalf("code=%d out=%q err=%q", code, out, errs)
			}
			if out != "Dish \"Mushroom soup\" is now sold out until 2026-11-19.\n" {
				t.Fatalf("out = %q", out)
			}
			if !strings.Contains(errs, "laudro: the dish changed, but the site was not refreshed (") || !strings.Contains(errs, c.reason) ||
				!strings.Contains(errs, "). Start the site, then run laudro webhook send --tags rb:menus") {
				t.Fatalf("err = %q", errs)
			}

			code, out, errs = e.run("demo", "flip", "--resto", rid, "--dir", flipSiteDir(t), "--url", c.url, "--json")
			if code != exitcode.Failed {
				t.Fatalf("json: code=%d err=%q", code, errs)
			}
			m := jsonObj(t, out)
			if m["soldOut"] != true || m["webhook"].(map[string]any)["url"] != c.url {
				t.Fatalf("json out = %q", out)
			}
			if jsonObj(t, errs)["code"] != "site_not_refreshed" {
				t.Fatalf("json err = %q", errs)
			}
		})
	}
}

func TestDemoFlipNeverPrintsSecrets(t *testing.T) {
	srv401, _ := whServer(t, 401, `{"error":"bad signature"}`)
	srv200, _ := whServer(t, 200, `{"revalidated":["rb:menus"]}`)
	for _, c := range []struct {
		name string
		url  string
		code int
	}{
		{"site 401", srv401.URL, exitcode.Failed},
		{"site 200", srv200.URL, exitcode.OK},
	} {
		for _, asJSON := range []bool{false, true} {
			for _, inShell := range []bool{false, true} {
				e := newEnv(t)
				e.signIn()
				flipAPI(e, true)
				dir := flipSiteDir(t)
				if inShell {
					dir = whDir(t, "", "SITE_URL=http://localhost:3210\n")
					e.env["LAUDRO_WEBHOOK_SECRET"] = whSecret
					e.env["LAUDRO_SITE_ID"] = siteID
				}
				args := []string{"demo", "flip", "--resto", rid, "--dir", dir, "--url", c.url}
				if asJSON {
					args = append(args, "--json")
				}
				code, out, errs := e.run(args...)
				if code != c.code {
					t.Fatalf("%s json=%v shell=%v: code=%d err=%q", c.name, asJSON, inShell, code, errs)
				}
				for _, bad := range []string{whSecret, secretToken, siteID} {
					if strings.Contains(out+errs, bad) {
						t.Fatalf("%s json=%v shell=%v: %q printed: out=%q err=%q", c.name, asJSON, inShell, bad, out, errs)
					}
				}
			}
		}
	}
}
