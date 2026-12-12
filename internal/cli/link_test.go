package cli

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/laudro/cli/internal/exitcode"
)

const linkSiteID = "55555555-5555-4555-8555-555555555555"

// linkAPI answers the resto list with Demo Cafe and a site create with a new site.
func linkAPI(w http.ResponseWriter, r *http.Request, _ int) {
	if r.Method == http.MethodGet && r.URL.Path == "/manage/v1/restaurants" {
		writeJSON(w, 200, map[string]any{"restaurants": []any{restaurantJSON()}})
		return
	}
	writeJSON(w, 201, siteResponse(siteSecret, false))
}

func TestLinkWritesEnvLocal(t *testing.T) {
	dir := tmpSite(t, `{"dependencies":{"@laudrohq/site-kit":"^0.12.3"}}`)
	e := newEnv(t)
	e.signIn()
	e.handler = linkAPI
	code, out, errs := e.run("link", "--resto", rid)
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if len(e.reqs) != 2 || e.reqs[1].Method != "POST" || e.reqs[1].Path != "/manage/v1/restaurants/"+rid+"/sites" || e.reqs[1].Key == "" {
		t.Fatalf("reqs = %+v", e.reqs)
	}
	// A site-kit site has the guest booking page of the template.
	if !strings.Contains(e.reqs[1].Body, `"bookingManagePath":"/{lang}/booking/{token}"`) {
		t.Errorf("body = %s", e.reqs[1].Body)
	}
	envPath := filepath.Join(dir, ".env.local")
	st, err := os.Stat(envPath)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf(".env.local: %v %v", st, err)
	}
	env, _ := fileText(t, envPath)
	for _, want := range []string{
		"LAUDRO_API_URL=" + e.srv.URL + "/v1\n",
		"LAUDRO_SITE_SECRET=" + siteSecret + "\n",
		"LAUDRO_SITE_ID=" + linkSiteID + "\n",
		"LAUDRO_RESTO_ID=" + rid + "\n",
		"SITE_URL=http://localhost:3210\n",
		"LAUDRO_WEBHOOK_SECRET=local-",
	} {
		if !strings.Contains(env, want) {
			t.Errorf(".env.local lacks %q:\n%s", want, env)
		}
	}
	for _, want := range []string{"Linked " + dir + " to resto Demo Cafe (" + rid + ")", "site " + linkSiteID, "(not shown here)", "Next: laudro doctor"} {
		if !strings.Contains(out, want) {
			t.Errorf("out lacks %q: %q", want, out)
		}
	}
}

func TestLinkKeepsOtherLines(t *testing.T) {
	dir := tmpSite(t, "")
	writeEnvLocal(t, dir, "# mine\nFOO=bar\nLAUDRO_RESTO_ID="+rid2+"\nLAUDRO_SITE_ID=old-site\nLAUDRO_SITE_SECRET=lds_live_old\nSITE_URL=https://cafe.example.com\n")
	e := newEnv(t)
	e.signIn()
	e.handler = linkAPI
	if code, _, errs := e.run("link", "--resto", rid); code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	// No site-kit: no guest booking page path is set.
	if strings.Contains(e.reqs[1].Body, "bookingManagePath") {
		t.Errorf("body = %s", e.reqs[1].Body)
	}
	env, _ := fileText(t, filepath.Join(dir, ".env.local"))
	want := "# mine\nFOO=bar\nLAUDRO_RESTO_ID=" + rid + "\nLAUDRO_SITE_ID=" + linkSiteID + "\nLAUDRO_SITE_SECRET=" + siteSecret + "\nSITE_URL=https://cafe.example.com\n"
	if !strings.HasPrefix(env, want) {
		t.Fatalf(".env.local =\n%s\nwant prefix\n%s", env, want)
	}
	if strings.Contains(env, "old-site") || strings.Contains(env, "lds_live_old") {
		t.Fatalf("old values left:\n%s", env)
	}
}

func TestLinkAlreadyLinked(t *testing.T) {
	dir := tmpSite(t, "")
	writeEnvLocal(t, dir, "LAUDRO_RESTO_ID="+rid+"\nLAUDRO_SITE_ID="+linkSiteID+"\nLAUDRO_SITE_SECRET=lds_live_x\n")
	e := newEnv(t)
	e.signIn()
	e.handler = linkAPI
	code, out, _ := e.run("link", "--resto", rid, "--json")
	m := jsonObj(t, out)
	if code != exitcode.OK || m["created"] != false || m["restaurantId"] != rid || m["siteId"] != linkSiteID || m["dir"] != dir {
		t.Fatalf("code=%d out=%q", code, out)
	}
	if len(e.reqs) != 1 {
		t.Fatalf("a site was created: %+v", e.reqs)
	}
	_, out, _ = e.run("link", "--resto", rid)
	if !strings.Contains(out, "already linked") {
		t.Fatalf("out = %q", out)
	}
}

func TestLinkUnknownResto(t *testing.T) {
	tmpSite(t, "")
	e := newEnv(t)
	e.signIn()
	e.handler = linkAPI
	code, _, errs := e.run("link", "--resto", rid2)
	if code != exitcode.Failed || !strings.Contains(errs, "no resto "+rid2) || !strings.Contains(errs, "laudro resto list") {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if len(e.reqs) != 1 {
		t.Fatalf("reqs = %+v", e.reqs)
	}
}

func TestLinkPicksAtTerminal(t *testing.T) {
	dir := tmpSite(t, "")
	// The resto in .env.local is the one to change, so link does not take it from there.
	writeEnvLocal(t, dir, "LAUDRO_RESTO_ID="+rid2+"\n")
	e := newEnv(t)
	e.signIn()
	e.tty = true
	e.handler = linkAPI
	if code, _, errs := e.run("link"); code != exitcode.OK || !strings.Contains(errs, "your only resto") {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	e.tty = false
	if code, _, errs := e.run("link"); code != exitcode.Usage || !strings.Contains(errs, "--resto <id>") {
		t.Fatalf("no tty: code=%d err=%q", code, errs)
	}
}
