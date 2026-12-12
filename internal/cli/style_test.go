package cli

import (
	"net/http"
	"strings"
	"testing"

	"github.com/laudro/cli/internal/exitcode"
)

func TestStyleDecides(t *testing.T) {
	tests := []struct {
		name      string
		tty       bool
		env       map[string]string
		goos      string
		noColor   bool
		asJSON    bool
		wantColor bool
		wantTrue  bool
	}{
		{name: "terminal", tty: true, wantColor: true},
		{name: "truecolor", tty: true, env: map[string]string{"COLORTERM": "truecolor"}, wantColor: true, wantTrue: true},
		{name: "pipe", tty: false},
		{name: "NO_COLOR", tty: true, env: map[string]string{"NO_COLOR": "1"}},
		{name: "--no-color", tty: true, noColor: true},
		{name: "--json", tty: true, asJSON: true},
		{name: "dumb", tty: true, env: map[string]string{"TERM": "dumb"}},
		{name: "FORCE_COLOR on a pipe", env: map[string]string{"FORCE_COLOR": "1"}, wantColor: true},
		{name: "FORCE_COLOR=0", tty: true, env: map[string]string{"FORCE_COLOR": "0"}},
		{name: "NO_COLOR beats FORCE_COLOR", env: map[string]string{"FORCE_COLOR": "1", "NO_COLOR": "1"}},
		{name: "--json beats FORCE_COLOR", asJSON: true, env: map[string]string{"FORCE_COLOR": "1"}},
		{name: "old Windows console", tty: true, goos: "windows"},
		{name: "Windows Terminal", tty: true, goos: "windows", env: map[string]string{"WT_SESSION": "x"}, wantColor: true},
	}
	for _, tt := range tests {
		getenv := func(k string) string { return tt.env[k] }
		goos := tt.goos
		if goos == "" {
			goos = "darwin"
		}
		s := newStyle(tt.tty, getenv, goos, tt.noColor, tt.asJSON)
		if s.color != tt.wantColor || s.truecolor != tt.wantTrue {
			t.Errorf("%s: color=%v truecolor=%v", tt.name, s.color, s.truecolor)
		}
	}
}

func TestStylePaints(t *testing.T) {
	off := style{}
	if off.brand("x") != "x" || off.cmd("x") != "x" || off.fail("x") != "x" || off.dim("x") != "x" {
		t.Fatal("no color must leave the text as it is")
	}
	on := style{color: true}
	if got := on.cmd("laudro doctor"); got != "\x1b[38;5;74mlaudro doctor\x1b[0m" {
		t.Errorf("256 cmd = %q", got)
	}
	tc := style{color: true, truecolor: true}
	if got := tc.brand("laudro"); got != "\x1b[1;38;2;227;163;59mlaudro\x1b[0m" {
		t.Errorf("truecolor brand = %q", got)
	}
}

func TestColorOnlyWhenAsked(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) { problem(w, 404, "not_found", "gone") }
	// Tests write to buffers, not terminals: no color.
	_, out, errs := e.run("resto", "lst")
	if strings.Contains(out+errs, "\x1b[") {
		t.Fatalf("escape codes on a pipe: %q", errs)
	}
	e.env["FORCE_COLOR"] = "1"
	_, _, errs = e.run("resto", "lst")
	if !strings.HasPrefix(errs, "\x1b[") || !strings.Contains(errs, "laudro resto --help") {
		t.Fatalf("no color with FORCE_COLOR: %q", errs)
	}
	_, out, errs = e.run("resto", "list", "--json")
	if strings.Contains(out+errs, "\x1b[") {
		t.Fatalf("escape codes in --json: %q %q", out, errs)
	}
	_, _, errs = e.run("resto", "lst", "--no-color")
	if strings.Contains(errs, "\x1b[") {
		t.Fatalf("escape codes with --no-color: %q", errs)
	}
}

func TestBannerOnLoginAndHelp(t *testing.T) {
	e := newEnv(t)
	e.handler = func(w http.ResponseWriter, r *http.Request, _ int) {
		if r.URL.Path == "/manage/v1/auth/device" {
			deviceStart(w)
			return
		}
		issued(w)
	}
	_, out, _ := e.run("auth", "login", "--no-browser")
	if strings.Contains(out, bannerArt[0]) {
		t.Fatalf("banner on a pipe: %q", out)
	}
	e.outTTY = true
	e.env["NO_COLOR"] = "1" // the banner is about a terminal, not about color
	code, out, _ := e.run("auth", "login", "--no-browser")
	if code != exitcode.OK || !strings.Contains(out, bannerArt[0]) || !strings.Contains(out, "Signed in.") || !strings.Contains(out, "Next: laudro status") {
		t.Fatalf("code=%d out=%q", code, out)
	}
	// The banner comes after the code prompt, as the welcome.
	if strings.Index(out, bannerArt[0]) < strings.Index(out, userCode) {
		t.Fatalf("banner before the code: %q", out)
	}
	_, out, _ = e.run("auth", "login", "--no-browser", "--json")
	if strings.Contains(out, bannerArt[0]) {
		t.Fatalf("banner in --json: %q", out)
	}
	_, out, _ = e.run("--help")
	if !strings.Contains(out, bannerArt[0]) || !strings.Contains(out, "Available Commands") {
		t.Fatalf("root help: %q", out)
	}
	_, out, _ = e.run("resto", "--help")
	if strings.Contains(out, bannerArt[0]) {
		t.Fatalf("banner on a sub help: %q", out)
	}
}
