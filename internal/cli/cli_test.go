package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/laudro/cli/internal/exitcode"
)

func run(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := Execute(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestVersionText(t *testing.T) {
	code, out, _ := run("version")
	if code != exitcode.OK {
		t.Fatalf("code = %d", code)
	}
	if !strings.HasPrefix(out, "laudro dev (none, unknown)") {
		t.Fatalf("out = %q", out)
	}
}

func TestRootVersionFlag(t *testing.T) {
	code, out, _ := run("--version")
	if code != exitcode.OK || !strings.Contains(out, "dev") {
		t.Fatalf("code=%d out=%q", code, out)
	}
}

func TestVersionJSON(t *testing.T) {
	code, out, _ := run("version", "--json")
	if code != exitcode.OK {
		t.Fatalf("code = %d", code)
	}
	if !strings.HasSuffix(out, "\n") {
		t.Fatalf("no trailing newline: %q", out)
	}
	var m map[string]string
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"version", "commit", "date", "go", "os", "arch"} {
		if m[k] == "" {
			t.Errorf("missing %s", k)
		}
	}
}

func TestUsageErrors(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"unknown command", []string{"nope"}},
		{"bad flag", []string{"version", "--nope"}},
		{"bad root flag", []string{"--nope"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, _, errs := run(tt.args...)
			if code != exitcode.Usage {
				t.Fatalf("code = %d", code)
			}
			if errs == "" {
				t.Fatal("expected message on stderr")
			}
		})
	}
}

func TestTyposGetASuggestion(t *testing.T) {
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"resto", "lst"}, `Did you mean "list"?`},
		{[]string{"lnag"}, `Did you mean "lang"?`},
		{[]string{"resto", "list", "--jsn"}, "Did you mean --json?"},
		{[]string{"resto", "create", "--nme", "x"}, "Did you mean --name?"},
	}
	for _, tt := range tests {
		code, _, errs := run(tt.args...)
		if code != exitcode.Usage || !strings.Contains(errs, tt.want) {
			t.Errorf("%v: code=%d err=%q", tt.args, code, errs)
		}
		if strings.Contains(errs, "\t") {
			t.Errorf("%v: tab in %q", tt.args, errs)
		}
	}
	// No suggestion when nothing is close.
	if _, _, errs := run("resto", "create", "--zzzzzz"); strings.Contains(errs, "Did you mean") {
		t.Errorf("far typo got a suggestion: %q", errs)
	}
}

func TestUsageErrorPointsToHelp(t *testing.T) {
	_, _, errs := run("resto", "create", "--nope")
	if !strings.Contains(errs, "See `laudro resto create --help`.") {
		t.Fatalf("err = %q", errs)
	}
	// --json: one JSON object on stderr, nothing else.
	_, _, errs = run("resto", "create", "--nope", "--json")
	var m map[string]string
	if err := json.Unmarshal([]byte(errs), &m); err != nil || m["code"] != "usage" || strings.Contains(m["message"], "--help") {
		t.Fatalf("json err = %q (%v)", errs, err)
	}
}
