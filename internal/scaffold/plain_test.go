package scaffold

import (
	"regexp"
	"sort"
	"strings"
	"testing"
)

var styleAttr = regexp.MustCompile(`\bclassName\s*=|\bstyle\s*=`)

// plainViolations lists the files under src/ that break the "plain template" rule:
// a CSS-like file, or a .tsx file with className= or style=.
func plainViolations(files map[string][]byte) []string {
	var bad []string
	for p, b := range files {
		if !strings.HasPrefix(p, "src/") {
			continue
		}
		switch {
		case strings.HasSuffix(p, ".css"), strings.HasSuffix(p, ".scss"), strings.HasSuffix(p, ".sass"), strings.HasSuffix(p, ".less"):
			bad = append(bad, p)
		case strings.HasSuffix(p, ".tsx") && styleAttr.Match(b):
			bad = append(bad, p)
		}
	}
	sort.Strings(bad)
	return bad
}

func TestPlainViolations(t *testing.T) {
	tests := []struct {
		name  string
		files map[string][]byte
		want  []string
	}{
		{"plain", map[string][]byte{"src/app/page.tsx": []byte("<main><h1>Hi</h1></main>")}, nil},
		{"css file", map[string][]byte{"src/app/globals.css": []byte("")}, []string{"src/app/globals.css"}},
		{"scss file", map[string][]byte{"src/a.scss": nil}, []string{"src/a.scss"}},
		{"className", map[string][]byte{"src/a.tsx": []byte(`<div className="x" />`)}, []string{"src/a.tsx"}},
		{"style", map[string][]byte{"src/a.tsx": []byte(`<div style = {{}} />`)}, []string{"src/a.tsx"}},
		{"outside src", map[string][]byte{"test/a.css": nil}, nil},
		{"ts file may say className", map[string][]byte{"src/a.ts": []byte("className=")}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := plainViolations(tt.files)
			if strings.Join(got, ",") != strings.Join(tt.want, ",") {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSiteTemplateStaysPlain(t *testing.T) {
	site, err := Site()
	if err != nil {
		t.Fatal(err)
	}
	if bad := plainViolations(embeddedFiles(t, site)); len(bad) > 0 {
		t.Fatalf("the site template must stay unstyled (no CSS file, no className=, no style=); offending files: %v", bad)
	}
}
