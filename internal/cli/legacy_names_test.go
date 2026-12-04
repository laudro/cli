package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsSiteKitSiteLegacyName(t *testing.T) {
	for _, pj := range []string{
		`{"dependencies":{"@cloudexp-io/laudro-site-kit":"^1.0.0"}}`,
		`{"devDependencies":{"@cloudexp-io/laudro-site-kit":"^1.0.0"}}`,
		`{"dependencies":{"@laudrohq/site-kit":"^1.0.0"}}`,
	} {
		if !isSiteKitSite(tmpSite(t, pj)) {
			t.Errorf("not detected: %s", pj)
		}
	}
	if isSiteKitSite(tmpSite(t, `{"dependencies":{"next":"16"}}`)) {
		t.Error("false positive")
	}
}

func TestDoctorSDKLegacySite(t *testing.T) {
	e, dir := doctorEnv(t)
	// Legacy range in package.json: the hint names the legacy packages.
	writeEnv(t, dir, "package.json", `{"name":"x","dependencies":{"@cloudexp-io/laudro-sdk":"^0.0.1"}}`)
	_, lines, _, _ := runDoctor(t, e, dir)
	l := find(t, lines, "sdk-version")
	if l.Status != "warn" || !strings.Contains(l.Detail, "0.0.1 (") || !strings.Contains(l.Detail, "pnpm up @cloudexp-io/laudro-sdk@^") || !strings.Contains(l.Detail, "@cloudexp-io/laudro-site-kit@^") || strings.Contains(l.Detail, "@laudrohq/") {
		t.Fatalf("range: %+v", l)
	}
	// Legacy installed copy wins when the new one is absent.
	nm := filepath.Join(dir, "node_modules", "@cloudexp-io", "laudro-sdk")
	if err := os.MkdirAll(nm, 0o755); err != nil {
		t.Fatal(err)
	}
	writeEnv(t, nm, "package.json", `{"version":"`+scaffoldSDK(t)+`"}`)
	_, lines, _, _ = runDoctor(t, e, dir)
	if l := find(t, lines, "sdk-version"); l.Status != "ok" {
		t.Fatalf("installed: %+v", l)
	}
}
