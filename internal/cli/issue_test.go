package cli

import (
	"net/url"
	"strings"
	"testing"

	"github.com/laudro/cli/internal/exitcode"
)

func TestIssueOpensPrefilledReport(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	code, out, errs := e.run("issue", "--title", "init fails on Windows")
	if code != exitcode.OK || len(e.opened) != 1 || len(e.reqs) != 0 {
		t.Fatalf("code=%d err=%q opened=%v reqs=%d", code, errs, e.opened, len(e.reqs))
	}
	u, err := url.Parse(e.opened[0])
	if err != nil || u.Host != "github.com" || u.Path != "/laudro/cli/issues/new" {
		t.Fatalf("url = %q", e.opened[0])
	}
	q := u.Query()
	if q.Get("title") != "init fails on Windows" {
		t.Errorf("title = %q", q.Get("title"))
	}
	body := q.Get("body")
	for _, want := range []string{"What did you run?", "What happened?", "What did you expect?", "laudro dev", "/"} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %q: %q", want, body)
		}
	}
	// Nothing private: no API url, no token.
	if strings.Contains(body, e.srv.URL) || strings.Contains(body, secretToken) {
		t.Errorf("body leaks: %q", body)
	}
	if !strings.Contains(out, "github.com/laudro/cli/issues/new") {
		t.Errorf("out = %q", out)
	}
}

func TestIssueNoBrowser(t *testing.T) {
	e := newEnv(t)
	code, out, _ := e.run("issue", "--no-browser")
	if code != exitcode.OK || len(e.opened) != 0 || !strings.HasPrefix(strings.TrimSpace(out), "https://github.com/laudro/cli/issues/new?") {
		t.Fatalf("code=%d out=%q opened=%v", code, out, e.opened)
	}
	_, out, _ = e.run("issue", "--no-browser", "--json")
	if m := jsonObj(t, out); !strings.HasPrefix(m["url"].(string), "https://github.com/laudro/cli/issues/new?") {
		t.Fatalf("json = %q", out)
	}
}
