package cli

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/laudro/cli/internal/exitcode"
)

const whSecret = "whsec_TESTSECRETVALUE123"

type whHit struct {
	body   []byte
	header http.Header
}

func whServer(t *testing.T, status int, reply string) (*httptest.Server, *[]whHit) {
	t.Helper()
	var hits []whHit
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		hits = append(hits, whHit{b, r.Header.Clone()})
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply))
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func whRun(t *testing.T, dir string, env map[string]string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	d := Deps{Getenv: func(k string) string { return env[k] }, Now: func() time.Time { return time.Unix(1700000000, 0) }}
	code := ExecuteWith(d, append([]string{"webhook", "send", "--dir", dir}, args...), &out, &errb)
	return code, out.String(), errb.String()
}

func whDir(t *testing.T, local, dotenv string) string {
	t.Helper()
	dir := t.TempDir()
	if local != "" {
		if err := os.WriteFile(filepath.Join(dir, ".env.local"), []byte(local), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if dotenv != "" {
		if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(dotenv), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// verifyIndependent re-implements the check of the SDK's verifyWebhook.
func verifyIndependent(secret, header string, body []byte) bool {
	var t, v1 string
	for _, p := range strings.Split(header, ",") {
		k, v, _ := strings.Cut(p, "=")
		switch k {
		case "t":
			t = v
		case "v1":
			v1 = v
		}
	}
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(t + "." + string(body)))
	return hmac.Equal([]byte(v1), []byte(hex.EncodeToString(m.Sum(nil))))
}

func TestWebhookSignatureMatchesCore(t *testing.T) {
	// Produced by the Laudro backend's webhook signer:
	// signWebhook("whsec_testsecret", '{"id":"evt_abc","event":"content.updated"}', new Date(1700000000000))
	want := "t=1700000000,v1=d396d6af6bef9a568a30195c859217880a059c5c5c24bdc70a0877022ab33490"
	got := signWebhook("whsec_testsecret", `{"id":"evt_abc","event":"content.updated"}`, 1700000000)
	if got != want {
		t.Fatalf("signature = %s, want %s", got, want)
	}
}

func TestWebhookSend(t *testing.T) {
	srv, hits := whServer(t, 200, `{"revalidated":["rb:menus"]}`)
	dir := whDir(t, "LAUDRO_WEBHOOK_SECRET="+whSecret+"\nLAUDRO_SITE_ID=0b0f5f4e-2f8e-4c53-9a35-0d6a5c1b7e11\n", "")
	code, out, _ := whRun(t, dir, nil, "--url", srv.URL+"/api/laudro-webhook")
	if code != exitcode.OK {
		t.Fatalf("code = %d, out=%s", code, out)
	}
	if len(*hits) != 1 {
		t.Fatalf("hits = %d", len(*hits))
	}
	h := (*hits)[0]
	if h.header.Get("content-type") != "application/json" {
		t.Fatalf("content-type = %q", h.header.Get("content-type"))
	}
	sig := h.header.Get("laudro-signature")
	if sig == "" || sig != h.header.Get("rb-signature") {
		t.Fatalf("headers: laudro=%q rb=%q", sig, h.header.Get("rb-signature"))
	}
	if !strings.HasPrefix(sig, "t=1700000000,v1=") || !verifyIndependent(whSecret, sig, h.body) {
		t.Fatalf("bad signature %q", sig)
	}
	var m map[string]any
	if err := json.Unmarshal(h.body, &m); err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^evt_[0-9a-f]{32}$`).MatchString(m["id"].(string)) || m["event"] != "content.updated" ||
		m["site_id"] != "0b0f5f4e-2f8e-4c53-9a35-0d6a5c1b7e11" || m["at"] != "2023-11-14T22:13:20.000Z" {
		t.Fatalf("body = %s", h.body)
	}
	if !strings.HasPrefix(string(h.body), `{"id":"evt_`) || !strings.Contains(string(h.body), `","event":"content.updated","site_id":`) {
		t.Fatalf("key order: %s", h.body)
	}
	if len(m["tags"].([]any)) != len(webhookDefaultTags) {
		t.Fatalf("tags = %v", m["tags"])
	}
	if !strings.Contains(string(h.body), `"rb:pages"`) {
		t.Fatalf("default tags miss rb:pages: %s", h.body)
	}
	for _, s := range []string{"status: 200", "rb:menus", "revalidated"} {
		if !strings.Contains(out, s) {
			t.Fatalf("out missing %q: %s", s, out)
		}
	}
	if strings.Contains(out, whSecret) {
		t.Fatal("secret printed")
	}
}

func TestWebhookTagsOverrideAndJSON(t *testing.T) {
	srv, hits := whServer(t, 200, "ok")
	dir := whDir(t, "LAUDRO_WEBHOOK_SECRET="+whSecret+"\n", "")
	code, out, _ := whRun(t, dir, nil, "--url", srv.URL, "--tags", "rb:pages:meist, rb:menus", "--json")
	if code != exitcode.OK {
		t.Fatalf("code = %d", code)
	}
	var m struct {
		Tags []string `json:"tags"`
	}
	_ = json.Unmarshal((*hits)[0].body, &m)
	if strings.Join(m.Tags, ",") != "rb:menus,rb:pages:meist" {
		t.Fatalf("tags = %v", m.Tags)
	}
	var o struct {
		URL    string   `json:"url"`
		Status int      `json:"status"`
		Tags   []string `json:"tags"`
		Body   string   `json:"body"`
	}
	if err := json.Unmarshal([]byte(out), &o); err != nil || o.Status != 200 || o.Body != "ok" || o.URL != srv.URL+"/api/laudro-webhook" || len(o.Tags) != 2 {
		t.Fatalf("json = %q err=%v", out, err)
	}
	if strings.Contains(out, whSecret) {
		t.Fatal("secret printed")
	}
}

func TestWebhookNon2xxFails(t *testing.T) {
	srv, _ := whServer(t, 401, `{"error":"bad_signature"}`)
	dir := whDir(t, "LAUDRO_WEBHOOK_SECRET="+whSecret+"\n", "")
	code, out, _ := whRun(t, dir, nil, "--url", srv.URL)
	if code != exitcode.Failed || !strings.Contains(out, "status: 401") || !strings.Contains(out, "bad_signature") {
		t.Fatalf("code=%d out=%s", code, out)
	}
}

func TestWebhookMissingSecret(t *testing.T) {
	dir := whDir(t, "SITE_URL=http://localhost:1\n", "")
	code, out, errs := whRun(t, dir, nil)
	if code != exitcode.Usage || !strings.Contains(errs, "LAUDRO_WEBHOOK_SECRET is not set") ||
		!strings.Contains(errs, ".env.local") || !strings.Contains(errs, ".env") || !strings.Contains(errs, "shell") ||
		!strings.Contains(errs, "LAUDRO_WEBHOOK_SECRET=local-test") || !strings.Contains(errs, "developer site") {
		t.Fatalf("code=%d err=%s", code, errs)
	}
	if out != "" {
		t.Fatalf("out = %q", out)
	}
}

func TestWebhookMissingSecretNotASite(t *testing.T) {
	dir := whDir(t, "", "")
	code, _, errs := whRun(t, dir, nil)
	if code != exitcode.Usage || !strings.Contains(errs, "not_a_site") && !strings.Contains(errs, "is not a site folder") ||
		!strings.Contains(errs, "cd ") || !strings.Contains(errs, "--dir <path>") || strings.Contains(errs, "LAUDRO_WEBHOOK_SECRET=local-test") {
		t.Fatalf("code=%d err=%s", code, errs)
	}
}

func TestWebhookEnvLocalWinsOverEnv(t *testing.T) {
	srv, hits := whServer(t, 200, "ok")
	dir := whDir(t, "LAUDRO_WEBHOOK_SECRET=from_local\nSITE_URL="+srv.URL+"\n", "LAUDRO_WEBHOOK_SECRET=from_env\nLAUDRO_SITE_ID=0b0f5f4e-2f8e-4c53-9a35-0d6a5c1b7e11\n")
	code, _, _ := whRun(t, dir, nil)
	if code != exitcode.OK || len(*hits) != 1 {
		t.Fatalf("code=%d hits=%d", code, len(*hits))
	}
	h := (*hits)[0]
	if !verifyIndependent("from_local", h.header.Get("laudro-signature"), h.body) {
		t.Fatal("not signed with the .env.local secret")
	}
	if !strings.Contains(string(h.body), "0b0f5f4e-2f8e-4c53-9a35-0d6a5c1b7e11") {
		t.Fatalf("site id from .env not used: %s", h.body)
	}
}

func TestWebhookRejectsNonHTTPURL(t *testing.T) {
	dir := whDir(t, "LAUDRO_WEBHOOK_SECRET="+whSecret+"\n", "")
	code, _, errs := whRun(t, dir, nil, "--url", "file:///etc/passwd")
	if code != exitcode.Usage || strings.Contains(errs, whSecret) {
		t.Fatalf("code=%d err=%s", code, errs)
	}
}

type whRT func(*http.Request) (*http.Response, error)

func (f whRT) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// whRunRT runs the command with a fake transport that records the target urls and answers status.
func whRunRT(t *testing.T, dir string, status int, args ...string) (int, string, string, []string) {
	t.Helper()
	var urls []string
	rt := whRT(func(r *http.Request) (*http.Response, error) {
		urls = append(urls, r.URL.String())
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}, Request: r}, nil
	})
	var out, errb bytes.Buffer
	d := Deps{Getenv: func(string) string { return "" }, Now: func() time.Time { return time.Unix(1700000000, 0) }, HTTP: &http.Client{Transport: rt}}
	code := ExecuteWith(d, append([]string{"webhook", "send", "--dir", dir}, args...), &out, &errb)
	return code, out.String(), errb.String(), urls
}

func TestWebhookPublicSiteURLIsNotTheDefault(t *testing.T) {
	dir := whDir(t, "LAUDRO_WEBHOOK_SECRET="+whSecret+"\nSITE_URL=https://resto.ee\n", "")
	code, _, errs, urls := whRunRT(t, dir, 200)
	if code != exitcode.OK || len(urls) != 1 || urls[0] != "http://localhost:3210/api/laudro-webhook" {
		t.Fatalf("code=%d urls=%v err=%s", code, urls, errs)
	}
	if strings.Contains(errs, "non-local") {
		t.Fatalf("warned for a local target: %s", errs)
	}
}

func TestWebhookLoopbackSiteURLIsTheDefault(t *testing.T) {
	for _, base := range []string{"http://localhost:3300", "http://127.0.0.5:3300", "http://[::1]:3300"} {
		dir := whDir(t, "LAUDRO_WEBHOOK_SECRET="+whSecret+"\nSITE_URL="+base+"/\n", "")
		code, _, _, urls := whRunRT(t, dir, 200)
		if code != exitcode.OK || len(urls) != 1 || urls[0] != base+"/api/laudro-webhook" {
			t.Fatalf("%s: code=%d urls=%v", base, code, urls)
		}
	}
}

func TestWebhookNonLocalURLWarns(t *testing.T) {
	dir := whDir(t, "LAUDRO_WEBHOOK_SECRET="+whSecret+"\n", "")
	code, _, errs, urls := whRunRT(t, dir, 200, "--url", "https://resto.ee/api/laudro-webhook")
	if code != exitcode.OK || len(urls) != 1 {
		t.Fatalf("code=%d urls=%v", code, urls)
	}
	if !strings.Contains(errs, "sending to a non-local site: resto.ee\n") {
		t.Fatalf("stderr = %q", errs)
	}
}

func TestWebhookURLWithoutPathGetsWebhookPath(t *testing.T) {
	dir := whDir(t, "LAUDRO_WEBHOOK_SECRET="+whSecret+"\n", "")
	for _, in := range []string{"http://localhost:3210", "http://localhost:3210/"} {
		_, _, _, urls := whRunRT(t, dir, 200, "--url", in)
		if len(urls) != 1 || urls[0] != "http://localhost:3210/api/laudro-webhook" {
			t.Fatalf("%s: urls=%v", in, urls)
		}
	}
}

func TestWebhookRedirectNotFollowed(t *testing.T) {
	dir := whDir(t, "LAUDRO_WEBHOOK_SECRET="+whSecret+"\n", "")
	code, _, errs, _ := whRunRT(t, dir, 308, "--url", "http://localhost:3210")
	if code != exitcode.Failed || !strings.Contains(errs, "redirects are not followed") {
		t.Fatalf("code=%d err=%s", code, errs)
	}
}

func TestWebhookTagsMapAndValidate(t *testing.T) {
	srv, hits := whServer(t, 200, "ok")
	dir := whDir(t, "LAUDRO_WEBHOOK_SECRET="+whSecret+"\n", "")
	code, _, _ := whRun(t, dir, nil, "--url", srv.URL, "--tags", "laudro:menus,rb:menus,laudro:pages:meist")
	if code != exitcode.OK {
		t.Fatalf("code=%d", code)
	}
	var m struct {
		Tags []string `json:"tags"`
	}
	_ = json.Unmarshal((*hits)[0].body, &m)
	if strings.Join(m.Tags, ",") != "rb:menus,rb:pages:meist" {
		t.Fatalf("tags = %v", m.Tags)
	}
	for _, bad := range []string{"menus", "rb:Menus", "foo:menus", "rb:pages:a:b", "rb:"} {
		code, _, errs := whRun(t, dir, nil, "--url", srv.URL, "--tags", "rb:menus,"+bad)
		if code != exitcode.Usage || !strings.Contains(errs, bad) {
			t.Fatalf("%q: code=%d err=%s", bad, code, errs)
		}
		if !strings.Contains(errs, "rb:pages:meist") {
			t.Fatalf("%q: error lacks the page-key example: %s", bad, errs)
		}
	}
	if len(*hits) != 1 {
		t.Fatalf("invalid tags were sent: hits=%d", len(*hits))
	}
}

func TestWebhookJSONBodyParsed(t *testing.T) {
	srv, _ := whServer(t, 200, `{"ok":true}`)
	dir := whDir(t, "LAUDRO_WEBHOOK_SECRET="+whSecret+"\n", "")
	_, out, _ := whRun(t, dir, nil, "--url", srv.URL, "--json")
	var o struct {
		Body map[string]any `json:"body"`
	}
	if err := json.Unmarshal([]byte(out), &o); err != nil || o.Body["ok"] != true {
		t.Fatalf("body must be a JSON object: %q err=%v", out, err)
	}
	// Truncated JSON stays a string.
	srv2, _ := whServer(t, 200, `{"a":"`+strings.Repeat("x", 3000)+`"}`)
	_, out, _ = whRun(t, dir, nil, "--url", srv2.URL, "--json")
	var s struct {
		Body string `json:"body"`
	}
	if err := json.Unmarshal([]byte(out), &s); err != nil || !strings.HasSuffix(s.Body, "...") {
		t.Fatalf("truncated body must be a string: err=%v", err)
	}
}

func TestWebhook401NamesSecretSource(t *testing.T) {
	srv, _ := whServer(t, 401, `{"error":"bad_signature"}`)
	cases := []struct {
		name, local, dotenv string
		shell               map[string]string
		want, source        string
	}{
		{"local", "LAUDRO_WEBHOOK_SECRET=" + whSecret + "\n", "", nil, "from .env.local;", ".env.local"},
		{"dotenv", "", "LAUDRO_WEBHOOK_SECRET=" + whSecret + "\n", nil, "from .env;", ".env"},
		{"shell", "LAUDRO_WEBHOOK_SECRET=other\n", "", map[string]string{"LAUDRO_WEBHOOK_SECRET": whSecret}, "from shell (a value in your shell wins over .env.local);", "shell"},
	}
	for _, c := range cases {
		dir := whDir(t, c.local, c.dotenv)
		code, _, errs := whRun(t, dir, c.shell, "--url", srv.URL)
		if code != exitcode.Failed || !strings.Contains(errs, "laudro: signed with LAUDRO_WEBHOOK_SECRET "+c.want) || !strings.Contains(errs, "restart it after you change .env.local") || strings.Contains(errs, whSecret) {
			t.Fatalf("%s: code=%d err=%q", c.name, code, errs)
		}
		code, out, errs := whRun(t, dir, c.shell, "--url", srv.URL, "--json")
		var o struct {
			SecretSource string `json:"secretSource"`
		}
		if err := json.Unmarshal([]byte(out), &o); err != nil || o.SecretSource != c.source || strings.Contains(out+errs, whSecret) {
			t.Fatalf("%s: json=%q err=%v", c.name, out, err)
		}
	}
}

func whHTMLServer(t *testing.T, status int, ctype, reply string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ctype != "" {
			w.Header().Set("content-type", ctype)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestWebhookHTMLAnswerIsNotPrinted(t *testing.T) {
	dir := whDir(t, "LAUDRO_WEBHOOK_SECRET="+whSecret+"\n", "")
	for _, c := range []struct {
		status int
		ctype  string
		body   string
		code   int
	}{
		{404, "text/html; charset=utf-8", "<html><body>not found PAGEMARKER</body></html>", exitcode.Failed},
		{200, "text/html", "<html>PAGEMARKER</html>", exitcode.Failed},
		{404, "", "<!DOCTYPE html><p>PAGEMARKER</p>", exitcode.Failed},
	} {
		srv := whHTMLServer(t, c.status, c.ctype, c.body)
		code, out, errs := whRun(t, dir, nil, "--url", srv.URL+"/x")
		if code != c.code || strings.Contains(out, "PAGEMARKER") || !strings.Contains(out, "status:") {
			t.Fatalf("%d: code=%d out=%s", c.status, code, out)
		}
		if !strings.Contains(errs, "with an HTML page, not the webhook route") || !strings.Contains(errs, "/api/laudro-webhook") {
			t.Fatalf("%d: stderr=%s", c.status, errs)
		}
	}
	srv := whHTMLServer(t, 404, "text/html", "<html>PAGEMARKER</html>")
	_, out, _ := whRun(t, dir, nil, "--url", srv.URL+"/x", "--json")
	if !strings.Contains(out, "PAGEMARKER") {
		t.Fatalf("json should keep body: %s", out)
	}
	srv = whHTMLServer(t, 200, "text/html", "<html>PAGEMARKER</html>")
	code, out, errs := whRun(t, dir, nil, "--url", srv.URL+"/x", "--json")
	if code != exitcode.Failed || !strings.Contains(out, "PAGEMARKER") {
		t.Fatalf("json 200 html: code=%d out=%s", code, out)
	}
	_ = errs
	code, _, errs = whRun(t, dir, nil, "--url", srv.URL+"/x")
	if code != exitcode.Failed || !strings.Contains(errs, "answered 200 with an HTML page, not the webhook route. Nothing was revalidated.") {
		t.Fatalf("text 200 html: code=%d stderr=%s", code, errs)
	}
}

func TestWebhookUnknownTagSuggests(t *testing.T) {
	srv, hits := whServer(t, 200, `{}`)
	dir := whDir(t, "LAUDRO_WEBHOOK_SECRET="+whSecret+"\n", "")
	code, _, errs := whRun(t, dir, nil, "--url", srv.URL, "--tags", "rb:menu")
	if code != exitcode.OK || len(*hits) != 1 || !strings.Contains(errs, "did you mean rb:menus?") || !strings.Contains(errs, "sending it anyway") {
		t.Fatalf("code=%d err=%s", code, errs)
	}
	_, _, errs = whRun(t, dir, nil, "--url", srv.URL, "--tags", "laudro:hour")
	if !strings.Contains(errs, "did you mean laudro:hours?") {
		t.Fatalf("err=%s", errs)
	}
	_, _, errs = whRun(t, dir, nil, "--url", srv.URL, "--tags", "rb:nope")
	if strings.Contains(errs, "did you mean") {
		t.Fatalf("err=%s", errs)
	}
}

func TestWebhookUnknownTagWarns(t *testing.T) {
	srv, hits := whServer(t, 200, `{}`)
	dir := whDir(t, "LAUDRO_WEBHOOK_SECRET="+whSecret+"\n", "")
	code, out, errs := whRun(t, dir, nil, "--url", srv.URL, "--tags", "rb:nope,laudro:menus,rb:pages:meist")
	if code != exitcode.OK || len(*hits) != 1 || !strings.Contains(string((*hits)[0].body), "rb:nope") {
		t.Fatalf("code=%d hits=%d", code, len(*hits))
	}
	if !strings.Contains(errs, "laudro: warning: rb:nope is not a known cache tag (booking, hours, lunch, menus, packages, pages, site, pages:<key>); sending it anyway") {
		t.Fatalf("stderr=%s", errs)
	}
	if strings.Contains(errs, "menus is not") || strings.Contains(errs, "pages:meist is not") || strings.Contains(out, "warning") {
		t.Fatalf("false warning: %s / %s", errs, out)
	}
}

// The body the site checks keeps the worker's wire format (site_id, not siteId): the camelCase
// rule is for --json output only.
func TestWebhookBodyKeepsSiteID(t *testing.T) {
	const site = "0b0f5f4e-2f8e-4c53-9a35-0d6a5c1b7e11"
	for _, args := range [][]string{nil, {"--json"}} {
		srv, hits := whServer(t, 200, `{"ok":true}`)
		dir := whDir(t, "LAUDRO_WEBHOOK_SECRET="+whSecret+"\nLAUDRO_SITE_ID="+site+"\n", "")
		if code, out, errs := whRun(t, dir, nil, append([]string{"--url", srv.URL, "--tags", "rb:menus"}, args...)...); code != exitcode.OK {
			t.Fatalf("%v: code=%d out=%q err=%q", args, code, out, errs)
		}
		if len(*hits) != 1 {
			t.Fatalf("%v: hits = %d", args, len(*hits))
		}
		body := string((*hits)[0].body)
		re := regexp.MustCompile(`^\{"id":"evt_[0-9a-f]{32}","event":"content\.updated","site_id":"` + site + `","tags":\["rb:menus"\],"at":"2023-11-14T22:13:20\.000Z"\}$`)
		if !re.MatchString(body) {
			t.Fatalf("%v: body = %s", args, body)
		}
	}
}
