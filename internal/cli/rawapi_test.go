package cli

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/laudro/cli/internal/exitcode"
)

func echoAPI(w http.ResponseWriter, r *http.Request, _ int) {
	switch {
	case r.URL.Path == "/manage/v1/me":
		meAPI(w, r, 0)
	case r.URL.Path == "/manage/v1/missing":
		problem(w, 404, "not_found", "no such thing")
	case r.Method == http.MethodDelete:
		w.WriteHeader(204)
	default:
		writeJSON(w, 201, map[string]any{"ok": true})
	}
}

func TestAPIGet(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = echoAPI
	code, out, errs := e.run("api", "get", "/me")
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	r := e.reqs[0]
	if r.Method != "GET" || r.Path != "/manage/v1/me" || r.Auth != "Bearer "+secretToken || r.Key != "" {
		t.Fatalf("req = %+v", r)
	}
	if !strings.Contains(out, "\n  \"userId\": \"66666666-6666-4666-8666-666666666666\"") {
		t.Fatalf("text output is not indented JSON: %q", out)
	}
	// --json prints the answer as it came, one value.
	_, out, _ = e.run("api", "GET", "/manage/v1/me?x=1", "--json")
	if jsonObj(t, out)["userId"] == nil || e.reqs[1].Path != "/manage/v1/me" || e.reqs[1].Query != "x=1" {
		t.Fatalf("out=%q req=%+v", out, e.reqs[1])
	}
}

func TestAPIBadInput(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(http.ResponseWriter, *http.Request, int) { t.Error("no request expected") }
	for _, args := range [][]string{
		{"api", "GET", "https://evil.example.com/me"},
		{"api", "GET", "//evil.example.com/me"},
		{"api", "GET", "me"},
		{"api", "GET", "/restaurants/../../health"},
		{"api", "FETCH", "/me"},
		{"api", "GET"},
		{"api", "POST", "/organisations", "--data", "{nope", "--yes"},
		{"api", "GET", "/me", "--data", "{}"},
	} {
		if code, _, errs := e.run(args...); code != exitcode.Usage {
			t.Errorf("%v: code=%d err=%q", args, code, errs)
		}
	}
}

func TestAPIWriteNeedsConsent(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = echoAPI
	code, _, errs := e.run("api", "POST", "/organisations", "--data", `{"name":"X"}`)
	if code != exitcode.Usage || !strings.Contains(errs, "--yes") || len(e.reqs) != 0 {
		t.Fatalf("code=%d err=%q reqs=%d", code, errs, len(e.reqs))
	}
	e.tty, e.stdin = true, "n\n"
	code, _, errs = e.run("api", "POST", "/organisations", "--data", `{"name":"X"}`)
	if code != exitcode.Failed || !strings.Contains(errs, "Send POST /manage/v1/organisations to "+e.srv.URL+"?") || len(e.reqs) != 0 {
		t.Fatalf("no: code=%d err=%q", code, errs)
	}
	e.stdin = "y\n"
	if code, _, errs = e.run("api", "POST", "/organisations", "--data", `{"name":"X"}`); code != exitcode.OK {
		t.Fatalf("yes: code=%d err=%q", code, errs)
	}
	r := e.reqs[0]
	if r.Method != "POST" || r.Body != `{"name":"X"}` || r.Key == "" {
		t.Fatalf("req = %+v", r)
	}
}

func TestAPIDataFromFileAndStdin(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = echoAPI
	f := filepath.Join(t.TempDir(), "body.json")
	if err := os.WriteFile(f, []byte(`{"name":"From file"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, errs := e.run("api", "POST", "/organisations", "--data", "@"+f, "--yes"); code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	e.stdin = `{"name":"From stdin"}`
	if code, _, errs := e.run("api", "PATCH", "/organisations", "--data", "-", "--yes"); code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if e.reqs[0].Body != `{"name":"From file"}` || e.reqs[1].Body != `{"name":"From stdin"}` || e.reqs[1].Method != "PATCH" {
		t.Fatalf("reqs = %+v", e.reqs)
	}
}

func TestAPIErrorsAndEmptyAnswer(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = echoAPI
	code, _, errs := e.run("api", "GET", "/missing")
	if code != exitcode.Failed || !strings.Contains(errs, "no such thing") {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	code, out, _ := e.run("api", "DELETE", "/restaurants/"+rid, "--yes", "--json")
	if code != exitcode.OK || strings.TrimSpace(out) != "null" {
		t.Fatalf("code=%d out=%q", code, out)
	}
}

func TestAPINotSignedIn(t *testing.T) {
	e := newEnv(t)
	e.handler = func(http.ResponseWriter, *http.Request, int) { t.Error("no request expected") }
	if code, _, _ := e.run("api", "GET", "/me"); code != exitcode.Auth {
		t.Fatalf("code=%d", code)
	}
}
