package cli

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/laudro/cli/internal/exitcode"
)

const rid2 = "44444444-4444-4444-8444-444444444444"

// requestsOrRestos answers GET /restaurants with restos, and any other request with no requests.
func requestsOrRestos(restos ...map[string]any) func(http.ResponseWriter, *http.Request, int) {
	return func(w http.ResponseWriter, r *http.Request, _ int) {
		if r.URL.Path == "/manage/v1/restaurants" {
			list := make([]any, len(restos))
			for i, x := range restos {
				list[i] = x
			}
			writeJSON(w, 200, map[string]any{"restaurants": list})
			return
		}
		writeJSON(w, 200, map[string]any{"requests": []any{}})
	}
}

func secondResto() map[string]any {
	r := restaurantJSON()
	r["id"], r["name"] = rid2, "Second Bistro"
	return r
}

func writeEnvLocal(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, ".env.local"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRestoFromEnvLocalShowsTarget(t *testing.T) {
	dir := tmpSite(t, "")
	writeEnvLocal(t, dir, "LAUDRO_RESTO_ID="+rid+"\n")
	e := newEnv(t)
	e.signIn()
	e.handler = requestsOrRestos()
	code, _, errs := e.run("requests", "list")
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if e.reqs[0].Path != "/manage/v1/restaurants/"+rid+"/requests" {
		t.Fatalf("path = %s", e.reqs[0].Path)
	}
	if !strings.Contains(errs, "Resto "+rid+" (from .env.local)") {
		t.Fatalf("no target line: %q", errs)
	}
	// --json keeps stderr free for the JSON error object.
	_, _, errs = e.run("requests", "list", "--json")
	if errs != "" {
		t.Fatalf("--json stderr = %q", errs)
	}
	// An explicit --resto needs no target line.
	_, _, errs = e.run("requests", "list", "--resto", rid2)
	if errs != "" {
		t.Fatalf("explicit --resto stderr = %q", errs)
	}
}

func TestRestoFromShellEnv(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.env["LAUDRO_RESTO_ID"] = rid
	e.handler = requestsOrRestos()
	code, _, errs := e.run("requests", "list")
	if code != exitcode.OK || !strings.Contains(errs, "(from LAUDRO_RESTO_ID)") {
		t.Fatalf("code=%d err=%q", code, errs)
	}
}

func TestRestoPickerTakesTheOnlyResto(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.tty = true
	e.handler = requestsOrRestos(restaurantJSON())
	code, _, errs := e.run("requests", "list")
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if e.reqs[1].Path != "/manage/v1/restaurants/"+rid+"/requests" {
		t.Fatalf("path = %s", e.reqs[1].Path)
	}
	if !strings.Contains(errs, "Resto Demo Cafe ("+rid+"), your only resto") {
		t.Fatalf("err = %q", errs)
	}
}

func TestRestoPickerAsks(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.tty = true
	e.stdin = "2\n"
	e.handler = requestsOrRestos(restaurantJSON(), secondResto())
	code, _, errs := e.run("requests", "list")
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if e.reqs[1].Path != "/manage/v1/restaurants/"+rid2+"/requests" {
		t.Fatalf("path = %s", e.reqs[1].Path)
	}
	for _, want := range []string{"1) Demo Cafe", "2) Second Bistro", "Pick a resto [1-2]:", "Tip: laudro link"} {
		if !strings.Contains(errs, want) {
			t.Errorf("stderr lacks %q: %q", want, errs)
		}
	}
	for _, bad := range []string{"3\n", "x\n", ""} {
		e.stdin = bad
		if code, _, errs := e.run("requests", "list"); code != exitcode.Usage || !strings.Contains(errs, "pick a number from 1 to 2") {
			t.Errorf("answer %q: code=%d err=%q", bad, code, errs)
		}
	}
}

func TestRestoPickerNoRestos(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.tty = true
	e.handler = requestsOrRestos()
	code, _, errs := e.run("requests", "list")
	if code != exitcode.Failed || !strings.Contains(errs, "laudro resto create --demo") {
		t.Fatalf("code=%d err=%q", code, errs)
	}
}

func TestNoRestoWithoutTerminalSaysHowToFix(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(http.ResponseWriter, *http.Request, int) { t.Error("no request expected") }
	code, _, errs := e.run("requests", "list")
	if code != exitcode.Usage || !strings.Contains(errs, "laudro link") || !strings.Contains(errs, "--resto <id>") {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	// --json never prompts, even at a terminal.
	e.tty = true
	code, _, errs = e.run("requests", "list", "--json")
	if code != exitcode.Usage || jsonObj(t, errs)["code"] != "usage" {
		t.Fatalf("json: code=%d err=%q", code, errs)
	}
}

func TestBadRestoInEnvLocal(t *testing.T) {
	dir := tmpSite(t, "")
	writeEnvLocal(t, dir, "LAUDRO_RESTO_ID=nope\n")
	e := newEnv(t)
	e.signIn()
	e.handler = func(http.ResponseWriter, *http.Request, int) { t.Error("no request expected") }
	code, _, errs := e.run("requests", "list")
	if code != exitcode.Usage || !strings.Contains(errs, "LAUDRO_RESTO_ID in .env.local is not a resto id") {
		t.Fatalf("code=%d err=%q", code, errs)
	}
}

func TestDemoResetAsksForYesBeforePicking(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.tty = true
	e.handler = func(http.ResponseWriter, *http.Request, int) { t.Error("no request expected") }
	code, _, errs := e.run("demo", "reset")
	if code != exitcode.Usage || !strings.Contains(errs, "--yes") {
		t.Fatalf("code=%d err=%q", code, errs)
	}
}
