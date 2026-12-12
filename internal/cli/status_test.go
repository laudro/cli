package cli

import (
	"net/http"
	"strings"
	"testing"

	"github.com/laudro/cli/internal/exitcode"
)

func meAPI(w http.ResponseWriter, r *http.Request, _ int) {
	if r.URL.Path != "/manage/v1/me" {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, 200, map[string]any{
		"userId": "66666666-6666-4666-8666-666666666666", "tokenId": "33333333-3333-4333-8333-333333333333", "scopes": []string{"restaurants:read"},
		"tokenExpiresAt": "2027-02-17T12:00:00Z", "developer": map[string]any{"approved": true, "demoLimit": 3}, "organisations": []any{},
	})
}

func TestStatusInLinkedFolder(t *testing.T) {
	dir := tmpSite(t, "")
	writeEnvLocal(t, dir, "LAUDRO_RESTO_ID="+rid+"\nLAUDRO_SITE_ID="+linkSiteID+"\nLAUDRO_SITE_SECRET="+siteSecret+"\n")
	e := newEnv(t)
	e.signIn()
	e.handler = meAPI
	code, out, errs := e.run("status")
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	for _, want := range []string{
		"API", e.srv.URL,
		"Signed in", "developer 66666666-6666-4666-8666-666666666666 (stored token)",
		"Folder", dir,
		"Resto", rid + " (.env.local)",
		"Site", linkSiteID + " (.env.local)",
		"Secret", "set (.env.local)",
		"Next: laudro doctor",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("out lacks %q:\n%s", want, out)
		}
	}
	code, out, _ = e.run("status", "--json")
	m := jsonObj(t, out)
	if code != exitcode.OK || m["auth"] != "signedIn" || m["restoId"] != rid || m["siteId"] != linkSiteID || m["siteSecretSet"] != true || m["dir"] != dir {
		t.Fatalf("json = %q", out)
	}
}

func TestStatusNotSignedInNotLinked(t *testing.T) {
	tmpSite(t, `{"name":"x"}`)
	e := newEnv(t)
	e.handler = func(http.ResponseWriter, *http.Request, int) { t.Error("no request expected") }
	code, out, _ := e.run("status")
	if code != exitcode.OK {
		t.Fatalf("code=%d", code)
	}
	for _, want := range []string{"no: run `laudro auth login`", "not linked", "Next: laudro auth login"} {
		if !strings.Contains(out, want) {
			t.Errorf("out lacks %q:\n%s", want, out)
		}
	}
	e.signIn()
	e.handler = meAPI
	_, out, _ = e.run("status")
	if !strings.Contains(out, "Next: laudro link") {
		t.Errorf("out:\n%s", out)
	}
}

func TestStatusOutsideASite(t *testing.T) {
	tmpSite(t, "")
	e := newEnv(t)
	e.signIn()
	e.handler = meAPI
	_, out, _ := e.run("status")
	if !strings.Contains(out, "not a site folder") || !strings.Contains(out, "Next: laudro init my-site") {
		t.Errorf("out:\n%s", out)
	}
}

func TestStatusTokenRefusedOrAPIDown(t *testing.T) {
	tmpSite(t, "")
	e := newEnv(t)
	e.signIn()
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) { problem(w, 401, "unauthorized", "token revoked") }
	code, out, _ := e.run("status", "--json")
	if code != exitcode.OK || jsonObj(t, out)["auth"] != "tokenRefused" {
		t.Fatalf("code=%d out=%q", code, out)
	}
	e.srv.Close()
	_, out, _ = e.run("status", "--json")
	if jsonObj(t, out)["auth"] != "apiUnreachable" {
		t.Fatalf("out=%q", out)
	}
}
