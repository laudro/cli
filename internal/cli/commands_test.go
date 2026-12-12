package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/laudro/cli/internal/exitcode"
	"github.com/laudro/cli/internal/tokenstore"
	"github.com/laudro/cli/internal/version"
)

const (
	secretToken = "lcli_supersecrettoken"
	deviceCode  = "dev-code-secret"
	siteSecret  = "lds_live_initsecretXYZ"
	userCode    = "ABCD-EFGH"
	approveURL  = "https://developers.example.com/cli/approve"
	rid         = "11111111-1111-4111-8111-111111111111"
	oid         = "22222222-2222-4222-8222-222222222222"
)

type memStore struct {
	mu     sync.Mutex
	tokens map[string]tokenstore.Token
	saves  int
}

func (m *memStore) Load(u string) (tokenstore.Token, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if t, ok := m.tokens[u]; ok {
		return t, nil
	}
	return tokenstore.Token{}, tokenstore.ErrNotFound
}
func (m *memStore) Save(u string, t tokenstore.Token) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.saves++
	m.tokens[u] = t
	return nil
}
func (m *memStore) Delete(u string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.tokens, u)
	return nil
}

type rec struct {
	Method, Path, Auth, Key string
	Body, Query             string
}

type testEnv struct {
	t       *testing.T
	srv     *httptest.Server
	store   *memStore
	env     map[string]string
	handler func(w http.ResponseWriter, r *http.Request, n int)
	reqs    []rec
	sleeps  []time.Duration
	opened  []string
	now     time.Time
	// init and doctor
	noPnpm   bool
	runErr   error
	installs []string // "<dir> <name> <args>" of each non-git command the CLI ran
	noGit    bool
	inRepo   bool     // `git rev-parse --is-inside-work-tree` succeeds
	gitCmds  []string // "<dir> git <args>"
	environ  []string
	stdin    string // answer to the delete prompt
	tty      bool   // stdin is a terminal
	outTTY   bool   // stdout is a terminal (the banner shows)
}

func newEnv(t *testing.T) *testEnv {
	e := &testEnv{t: t, store: &memStore{tokens: map[string]tokenstore.Token{}}, env: map[string]string{}, now: time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)}
	e.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		e.reqs = append(e.reqs, rec{r.Method, r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("Idempotency-Key"), string(b), r.URL.RawQuery})
		e.handler(w, r, len(e.reqs))
	}))
	t.Cleanup(e.srv.Close)
	e.env["LAUDRO_CLI_API_URL"] = e.srv.URL
	return e
}

func (e *testEnv) signIn() {
	e.store.tokens[e.srv.URL] = tokenstore.Token{Token: secretToken, TokenID: "tid", ExpiresAt: e.now.Add(90 * 24 * time.Hour)}
}

func (e *testEnv) run(args ...string) (int, string, string) {
	d := Deps{
		Store:  e.store,
		HTTP:   e.srv.Client(),
		Getenv: func(k string) string { return e.env[k] },
		Sleep: func(_ context.Context, d time.Duration) error {
			e.sleeps = append(e.sleeps, d)
			e.now = e.now.Add(d)
			return nil
		},
		Now:         func() time.Time { return e.now },
		OpenBrowser: func(u string) error { e.opened = append(e.opened, u); return nil },
		Hostname:    func() (string, error) { return "testhost", nil },
		LookPath: func(name string) (string, error) {
			if (name == "pnpm" && e.noPnpm) || (name == "git" && e.noGit) {
				return "", errors.New("not found")
			}
			return "/usr/bin/" + name, nil
		},
		RunCmd: func(_ context.Context, dir string, _, _ io.Writer, name string, args ...string) error {
			if name == "git" {
				e.gitCmds = append(e.gitCmds, dir+" git "+strings.Join(args, " "))
				if len(args) > 0 && args[len(args)-1] == "--is-inside-work-tree" && !e.inRepo {
					return errors.New("not a git repository")
				}
				return nil
			}
			e.installs = append(e.installs, dir+" "+name+" "+strings.Join(args, " "))
			return e.runErr
		},
		Environ:          func() []string { return e.environ },
		Stdin:            strings.NewReader(e.stdin),
		StdinIsTerminal:  func() bool { return e.tty },
		StdoutIsTerminal: func() bool { return e.outTTY },
	}
	var out, errb bytes.Buffer
	code := ExecuteWith(d, args, &out, &errb)
	for _, s := range []string{out.String(), errb.String()} {
		for _, bad := range []string{secretToken, deviceCode, siteSecret} {
			if strings.Contains(s, bad) {
				e.t.Fatalf("secret %q leaked in output: %q", bad, s)
			}
		}
	}
	return code, out.String(), errb.String()
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func problem(w http.ResponseWriter, status int, code, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type": "https://api.example.com/problems/" + code, "title": code, "status": status, "detail": detail,
	})
}

func deviceStart(w http.ResponseWriter) {
	writeJSON(w, 200, map[string]any{"deviceCode": deviceCode, "userCode": userCode, "verificationUri": approveURL, "expiresIn": 600, "interval": 5})
}

func issued(w http.ResponseWriter) {
	writeJSON(w, 200, map[string]any{"status": "ok", "token": secretToken, "tokenId": "33333333-3333-4333-8333-333333333333", "expiresAt": "2027-02-17T12:00:00Z"})
}

func pending(w http.ResponseWriter) {
	writeJSON(w, 200, map[string]any{"status": "pending", "interval": 5})
}

func restaurantJSON() map[string]any {
	return map[string]any{"id": rid, "name": "Demo Cafe", "organisationId": oid, "status": "demo", "demoEndsAt": "2026-12-19T12:00:00Z", "sitesCount": 1}
}

func jsonObj(t *testing.T, s string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatalf("not one JSON object: %q: %v", s, err)
	}
	return m
}

// --- auth login -------------------------------------------------------------------------------

func TestLoginHappy(t *testing.T) {
	e := newEnv(t)
	e.handler = func(w http.ResponseWriter, r *http.Request, n int) {
		switch r.URL.Path {
		case "/manage/v1/auth/device":
			deviceStart(w)
		case "/manage/v1/auth/token":
			if n < 4 {
				pending(w)
			} else {
				issued(w)
			}
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	}
	code, out, errs := e.run("auth", "login")
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%s", code, errs)
	}
	if !strings.Contains(out, userCode) || !strings.Contains(out, approveURL) || !strings.Contains(out, "2027-02-17") {
		t.Fatalf("out = %q", out)
	}
	if len(e.opened) != 1 || e.opened[0] != approveURL {
		t.Fatalf("opened = %v", e.opened)
	}
	if strings.Contains(e.opened[0], "ABCD") || strings.Contains(e.opened[0], "?") {
		t.Fatal("device URL must not carry the code")
	}
	if !strings.Contains(e.reqs[0].Body, `"deviceName":"testhost"`) {
		t.Fatalf("device body = %s", e.reqs[0].Body)
	}
	if !strings.Contains(e.reqs[1].Body, deviceCode) {
		t.Fatalf("poll body = %s", e.reqs[1].Body)
	}
	tok, err := e.store.Load(e.srv.URL)
	if err != nil || tok.Token != secretToken || tok.TokenID == "" || tok.ExpiresAt.IsZero() {
		t.Fatalf("stored %+v %v", tok, err)
	}
	if len(e.sleeps) != 3 || e.sleeps[0] != 5*time.Second {
		t.Fatalf("sleeps = %v", e.sleeps)
	}
}

func TestLoginSaysSavingBeforeSignedIn(t *testing.T) {
	e := newEnv(t)
	e.handler = func(w http.ResponseWriter, r *http.Request, _ int) {
		if strings.HasSuffix(r.URL.Path, "/device") {
			deviceStart(w)
		} else {
			issued(w)
		}
	}
	code, out, errs := e.run("auth", "login")
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%s", code, errs)
	}
	i, j := strings.Index(out, "Saving the token…"), strings.Index(out, "Signed in")
	if i < 0 || j < 0 || i > j {
		t.Fatalf("out = %q", out)
	}
	if strings.Contains(out+errs, secretToken) {
		t.Fatal("token printed")
	}
}

func TestLoginNoBrowser(t *testing.T) {
	e := newEnv(t)
	e.handler = func(w http.ResponseWriter, r *http.Request, _ int) {
		if strings.HasSuffix(r.URL.Path, "/device") {
			deviceStart(w)
		} else {
			issued(w)
		}
	}
	code, out, _ := e.run("auth", "login", "--no-browser")
	if code != exitcode.OK || len(e.opened) != 0 || !strings.Contains(out, approveURL) {
		t.Fatalf("code=%d opened=%v out=%q", code, e.opened, out)
	}
}

func TestLoginJSON(t *testing.T) {
	e := newEnv(t)
	e.handler = func(w http.ResponseWriter, r *http.Request, _ int) {
		if strings.HasSuffix(r.URL.Path, "/device") {
			deviceStart(w)
		} else {
			issued(w)
		}
	}
	code, out, errs := e.run("auth", "login", "--json")
	if code != exitcode.OK {
		t.Fatalf("code=%d", code)
	}
	m := jsonObj(t, out)
	if m["signedIn"] != true || m["expiresAt"] != "2027-02-17T12:00:00Z" || m["tokenId"] == nil {
		t.Fatalf("out = %v", m)
	}
	if _, has := m["token"]; has {
		t.Fatal("token in json output")
	}
	if !strings.Contains(errs, userCode) {
		t.Fatalf("user code must be shown on stderr in json mode: %q", errs)
	}
}

func TestLoginTerminalStates(t *testing.T) {
	for _, c := range []struct{ code, want string }{
		{"device_denied", "denied"}, {"device_expired", "expired"}, {"device_invalid", "invalid"},
	} {
		t.Run(c.code, func(t *testing.T) {
			e := newEnv(t)
			e.handler = func(w http.ResponseWriter, r *http.Request, _ int) {
				if strings.HasSuffix(r.URL.Path, "/device") {
					deviceStart(w)
				} else {
					problem(w, 400, c.code, "login "+c.want)
				}
			}
			code, _, errs := e.run("auth", "login", "--no-browser")
			if code != exitcode.Failed || !strings.Contains(errs, c.want) {
				t.Fatalf("code=%d err=%q", code, errs)
			}
			if _, err := e.store.Load(e.srv.URL); err == nil {
				t.Fatal("token stored")
			}
		})
	}
}

func TestLoginSlowDownBacksOff(t *testing.T) {
	e := newEnv(t)
	e.handler = func(w http.ResponseWriter, r *http.Request, n int) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/device"):
			deviceStart(w)
		case n == 2:
			problem(w, 429, "rate_limited", "slow down")
		default:
			issued(w)
		}
	}
	code, out, errs := e.run("auth", "login", "--no-browser")
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%s", code, errs)
	}
	if len(e.sleeps) != 2 || e.sleeps[0] != 5*time.Second || e.sleeps[1] != 10*time.Second {
		t.Fatalf("sleeps = %v", e.sleeps)
	}
	if strings.Count(out, "The server asked the CLI to slow down. It now checks every 10 s.") != 1 {
		t.Fatalf("out = %q", out)
	}
}

func TestLoginSlowDownIsCapped(t *testing.T) {
	e := newEnv(t)
	e.handler = func(w http.ResponseWriter, r *http.Request, n int) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/device"):
			deviceStart(w)
		case n <= 7:
			problem(w, 429, "rate_limited", "slow down")
		default:
			issued(w)
		}
	}
	code, out, errs := e.run("auth", "login", "--no-browser")
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%s", code, errs)
	}
	for _, s := range e.sleeps {
		if s > 10*time.Second {
			t.Fatalf("sleeps = %v", e.sleeps)
		}
	}
	if strings.Count(out, "slow down") != 1 {
		t.Fatalf("the line must print only when the wait changes: %q", out)
	}
}

func TestLoginFollowsLongRetryAfter(t *testing.T) {
	e := newEnv(t)
	e.handler = func(w http.ResponseWriter, r *http.Request, n int) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/device"):
			deviceStart(w)
		case n == 2:
			w.Header().Set("Retry-After", "30")
			problem(w, 429, "rate_limited", "slow down")
		default:
			issued(w)
		}
	}
	code, out, errs := e.run("auth", "login", "--no-browser")
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%s", code, errs)
	}
	if len(e.sleeps) != 2 || e.sleeps[1] != 30*time.Second {
		t.Fatalf("sleeps = %v", e.sleeps)
	}
	if !strings.Contains(out, "It now checks every 30 s.") {
		t.Fatalf("out = %q", out)
	}
}

func TestLoginTimesOut(t *testing.T) {
	e := newEnv(t)
	e.handler = func(w http.ResponseWriter, r *http.Request, _ int) {
		if strings.HasSuffix(r.URL.Path, "/device") {
			deviceStart(w)
		} else {
			pending(w)
		}
	}
	code, _, errs := e.run("auth", "login", "--no-browser")
	if code != exitcode.Failed || !strings.Contains(errs, "expired") {
		t.Fatalf("code=%d err=%q", code, errs)
	}
}

func TestLoginRateLimitedAtStart(t *testing.T) {
	e := newEnv(t)
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) { problem(w, 429, "rate_limited", "too many") }
	code, _, _ := e.run("auth", "login", "--no-browser")
	if code != exitcode.Limit {
		t.Fatalf("code=%d", code)
	}
}

// --- logout / status ----------------------------------------------------------------------------

func TestLogout(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(http.ResponseWriter, *http.Request, int) { t.Error("no request expected") }
	code, out, _ := e.run("auth", "logout")
	if code != exitcode.OK || !strings.Contains(out, "CLI tokens") {
		t.Fatalf("code=%d out=%q", code, out)
	}
	if _, err := e.store.Load(e.srv.URL); err == nil {
		t.Fatal("token still stored")
	}
	code, out, _ = e.run("auth", "logout", "--json")
	if code != exitcode.OK || jsonObj(t, out)["signedOut"] != true {
		t.Fatalf("json: %d %q", code, out)
	}
}

func TestStatus(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(w http.ResponseWriter, r *http.Request, _ int) {
		writeJSON(w, 200, map[string]any{
			"userId": "44444444-4444-4444-8444-444444444444", "tokenId": "33333333-3333-4333-8333-333333333333", "scopes": []string{"restaurants:read"},
			"tokenExpiresAt": "2027-02-17T12:00:00Z", "developer": map[string]any{"approved": true, "demoLimit": 3},
			"organisations": []map[string]any{{"id": oid, "name": "Agency Ltd", "role": "agency"}},
		})
	}
	code, out, errs := e.run("auth", "status")
	if code != exitcode.OK || !strings.Contains(out, "2027-02-17") || !strings.Contains(out, "Agency Ltd") {
		t.Fatalf("code=%d out=%q err=%q", code, out, errs)
	}
	if !strings.Contains(out, "Demo limit: 3 demo restaurants per developer\n") {
		t.Fatalf("demo limit line: %q", out)
	}
	if e.reqs[0].Auth != "Bearer "+secretToken || e.reqs[0].Path != "/manage/v1/me" {
		t.Fatalf("req = %+v", e.reqs[0])
	}
	code, out, _ = e.run("auth", "status", "--json")
	m := jsonObj(t, out)
	if code != exitcode.OK || m["tokenExpiresAt"] != "2027-02-17T12:00:00Z" || m["userId"] == nil {
		t.Fatalf("json = %v", m)
	}
}

func TestWhoamiIsStatusAlias(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(w http.ResponseWriter, r *http.Request, _ int) {
		writeJSON(w, 200, map[string]any{
			"userId": "44444444-4444-4444-8444-444444444444", "tokenId": "33333333-3333-4333-8333-333333333333", "scopes": []string{"restaurants:read"},
			"tokenExpiresAt": "2027-02-17T12:00:00Z", "developer": map[string]any{"approved": true, "demoLimit": 3},
			"organisations": []map[string]any{{"id": oid, "name": "Agency Ltd", "role": "agency"}},
		})
	}
	_, want, _ := e.run("auth", "status")
	code, got, errs := e.run("auth", "whoami")
	if code != exitcode.OK || got != want {
		t.Fatalf("code=%d got=%q want=%q err=%q", code, got, want, errs)
	}
}

func statusWithOrgs(t *testing.T, n int) string {
	e := newEnv(t)
	e.signIn()
	e.handler = func(w http.ResponseWriter, r *http.Request, _ int) {
		orgs := []map[string]any{}
		for i := 0; i < n; i++ {
			orgs = append(orgs, map[string]any{"id": fmt.Sprintf("55555555-5555-4555-8555-%012d", i), "name": fmt.Sprintf("Org%02d Ltd", i), "role": "agency"})
		}
		writeJSON(w, 200, map[string]any{
			"userId": "44444444-4444-4444-8444-444444444444", "tokenId": "33333333-3333-4333-8333-333333333333", "scopes": []string{"restaurants:read"},
			"tokenExpiresAt": "2027-02-17T12:00:00Z", "developer": map[string]any{"approved": true, "demoLimit": 3},
			"organisations": orgs,
		})
	}
	code, out, errs := e.run("auth", "status")
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	return out
}

func TestStatusFewOrgsAllListed(t *testing.T) {
	out := statusWithOrgs(t, 3)
	if strings.Count(out, "Organisation:") != 3 || strings.Contains(out, " more") {
		t.Fatalf("out=%q", out)
	}
}

func TestStatusManyOrgsCounted(t *testing.T) {
	out := statusWithOrgs(t, 8)
	if strings.Contains(out, "Organisation:") || !strings.Contains(out, "Orgs: 8 (laudro org list shows them)\n") {
		t.Fatalf("out=%q", out)
	}
}

func TestStatusNotSignedIn(t *testing.T) {
	e := newEnv(t)
	e.handler = func(http.ResponseWriter, *http.Request, int) { t.Error("no request expected") }
	code, _, errs := e.run("auth", "status")
	if code != exitcode.Auth || !strings.Contains(errs, "auth login") {
		t.Fatalf("code=%d err=%q", code, errs)
	}
}

func TestEnvTokenOverridesStore(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.env["LAUDRO_TOKEN"] = "lcli_from_env"
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
		writeJSON(w, 200, map[string]any{"restaurants": []any{}})
	}
	if code, _, _ := e.run("restaurants", "list"); code != exitcode.OK {
		t.Fatal(code)
	}
	if e.reqs[0].Auth != "Bearer lcli_from_env" {
		t.Fatalf("auth = %q", e.reqs[0].Auth)
	}
	if e.store.saves != 0 {
		t.Fatal("env token was written to storage")
	}
	// Without a stored token, the env token alone is enough.
	delete(e.store.tokens, e.srv.URL)
	if code, _, _ := e.run("restaurants", "list"); code != exitcode.OK {
		t.Fatal(code)
	}
}

// --- restaurants ------------------------------------------------------------------------------------

func TestRestaurantsList(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
		writeJSON(w, 200, map[string]any{"restaurants": []any{restaurantJSON()}})
	}
	code, out, _ := e.run("restaurants", "list")
	if code != exitcode.OK || !strings.Contains(out, rid) || !strings.Contains(out, "Demo Cafe") {
		t.Fatalf("code=%d out=%q", code, out)
	}
	code, out, _ = e.run("restaurants", "list", "--json")
	var arr []map[string]any
	if err := json.Unmarshal([]byte(out), &arr); err != nil || code != 0 || len(arr) != 1 || arr[0]["id"] != rid {
		t.Fatalf("json out = %q (%v)", out, err)
	}
}

func TestRestaurantsListEmptyJSONIsArray(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
		writeJSON(w, 200, map[string]any{"restaurants": []any{}})
	}
	_, out, _ := e.run("restaurants", "list", "--json")
	if strings.TrimSpace(out) != "[]" {
		t.Fatalf("out = %q", out)
	}
}

func TestRestaurantsListEmptyText(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
		writeJSON(w, 200, map[string]any{"restaurants": []any{}})
	}
	_, out, _ := e.run("resto", "list")
	for _, want := range []string{"No restos yet in any of your orgs.", "Next: laudro resto create --org <id>", "laudro org list"} {
		if !strings.Contains(out, want) {
			t.Fatalf("out = %q, want %q", out, want)
		}
	}
}

func TestRestaurantsCreate(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
		writeJSON(w, 201, map[string]any{"restaurant": restaurantJSON()})
	}
	code, out, errs := e.run("restaurants", "create", "--demo", "--name", "Demo Cafe", "--org", oid)
	if code != exitcode.OK || !strings.Contains(out, rid) {
		t.Fatalf("code=%d out=%q err=%q", code, out, errs)
	}
	r := e.reqs[0]
	uuidRe := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	if r.Method != "POST" || r.Path != "/manage/v1/restaurants" || !uuidRe.MatchString(r.Key) {
		t.Fatalf("req = %+v", r)
	}
	var body map[string]any
	_ = json.Unmarshal([]byte(r.Body), &body)
	if body["name"] != "Demo Cafe" || body["demo"] != true || body["organisationId"] != oid {
		t.Fatalf("body = %s", r.Body)
	}
	code, out, _ = e.run("restaurants", "create", "--demo", "--name", "Demo Cafe", "--json")
	if m := jsonObj(t, out); code != 0 || m["id"] != rid {
		t.Fatalf("json = %q", out)
	}
	if e.reqs[0].Key == e.reqs[1].Key {
		t.Fatal("two command runs share an Idempotency-Key")
	}
}

func TestRestaurantsCreateUsage(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(http.ResponseWriter, *http.Request, int) { t.Error("no request expected") }
	for _, args := range [][]string{
		{"restaurants", "create", "--name", "X"},
		{"restaurants", "create", "--demo"},
		{"restaurants", "create", "--demo", "--name", "  "},
		{"restaurants", "create", "--demo", "--name", "X", "extra"},
		{"restaurants", "create", "--demo", "--name", "X", "--org", "nope"},
	} {
		if code, _, errs := e.run(args...); code != exitcode.Usage || errs == "" {
			t.Errorf("%v: code=%d err=%q", args, code, errs)
		}
	}
}

func TestCreateRetriesKeepTheKey(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(w http.ResponseWriter, _ *http.Request, n int) {
		if n == 1 {
			problem(w, 503, "unavailable", "try later")
			return
		}
		writeJSON(w, 201, map[string]any{"restaurant": restaurantJSON()})
	}
	code, _, errs := e.run("restaurants", "create", "--demo", "--name", "X")
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if len(e.reqs) != 2 || e.reqs[0].Key == "" || e.reqs[0].Key != e.reqs[1].Key {
		t.Fatalf("reqs = %+v", e.reqs)
	}
}

// --- sites ------------------------------------------------------------------------------------------

func siteResponse(secret any, replayed bool) map[string]any {
	return map[string]any{"site": map[string]any{"id": "55555555-5555-4555-8555-555555555555", "restaurantId": rid, "domain": "example.com"}, "secret": secret, "replayed": replayed}
}

func TestSitesCreate(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
		writeJSON(w, 201, siteResponse("lds_live_abc123", false))
	}
	code, out, errs := e.run("site", "create", "--resto", rid, "--origin", "https://Example.com:8443/path")
	if code != exitcode.OK || strings.Count(out, "lds_live_abc123") != 1 {
		t.Fatalf("code=%d out=%q err=%q", code, out, errs)
	}
	r := e.reqs[0]
	if r.Path != "/manage/v1/restaurants/"+rid+"/sites" || r.Key == "" || !strings.Contains(r.Body, `"domain":"example.com"`) {
		t.Fatalf("req = %+v", r)
	}
	code, out, _ = e.run("site", "create", "--resto", rid, "--json")
	m := jsonObj(t, out)
	if code != 0 || m["secret"] != "lds_live_abc123" || m["siteId"] == nil {
		t.Fatalf("json = %q", out)
	}
}

func TestSitesCreateReplayHasNoSecret(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) { writeJSON(w, 201, siteResponse(nil, true)) }
	code, out, errs := e.run("site", "create", "--resto", rid)
	if code != exitcode.Failed || !strings.Contains(errs, "shown before") {
		t.Fatalf("code=%d out=%q err=%q", code, out, errs)
	}
}

func TestSitesCreateUsage(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(http.ResponseWriter, *http.Request, int) { t.Error("no request expected") }
	for _, args := range [][]string{
		{"site", "create"},
		{"site", "create", "--resto", "not-a-uuid"},
		{"site", "create", "--resto", rid, "--origin", "::bad"},
	} {
		if code, _, _ := e.run(args...); code != exitcode.Usage {
			t.Errorf("%v: code=%d", args, code)
		}
	}
}

func TestSiteManagePathSetAndClear(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
		var in map[string]any
		_ = json.Unmarshal([]byte(e.reqs[len(e.reqs)-1].Body), &in)
		writeJSON(w, 200, map[string]any{"siteId": siteID, "restaurantId": rid, "bookingManagePath": in["bookingManagePath"]})
	}
	code, out, errs := e.run("site", "manage-path", "/{lang}/booking/{token}", "--resto", rid, "--site", siteID)
	if code != exitcode.OK || !strings.Contains(out, "/{lang}/booking/{token}") {
		t.Fatalf("code=%d out=%q err=%q", code, out, errs)
	}
	r := e.reqs[0]
	if r.Method != "PUT" || r.Path != "/manage/v1/restaurants/"+rid+"/sites/"+siteID+"/booking-manage-path" ||
		!strings.Contains(r.Body, `"bookingManagePath":"/{lang}/booking/{token}"`) {
		t.Fatalf("req = %+v", r)
	}
	code, out, errs = e.run("site", "manage-path", "--clear", "--resto", rid, "--site", siteID)
	if code != exitcode.OK || !strings.Contains(out, "cleared") {
		t.Fatalf("code=%d out=%q err=%q", code, out, errs)
	}
	if !strings.Contains(e.reqs[1].Body, `"bookingManagePath":null`) {
		t.Fatalf("clear body = %q", e.reqs[1].Body)
	}
}

func TestSiteManagePathUsage(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(http.ResponseWriter, *http.Request, int) { t.Error("no request expected") }
	for _, args := range [][]string{
		{"site", "manage-path", "--resto", rid, "--site", siteID},
		{"site", "manage-path", "/b/{token}", "--clear", "--resto", rid, "--site", siteID},
		{"site", "manage-path", "booking/{token}", "--resto", rid, "--site", siteID},
		{"site", "manage-path", "/booking", "--resto", rid, "--site", siteID},
		{"site", "manage-path", "//x.example/{token}", "--resto", rid, "--site", siteID},
		{"site", "manage-path", "/b/{token}/{token}", "--resto", rid, "--site", siteID},
		{"site", "manage-path", "/b/{token}/{x}", "--resto", rid, "--site", siteID},
		{"site", "manage-path", "/b/{token}", "--resto", rid, "--site", "nope"},
		{"site", "manage-path", "/b/{token}", "--site", siteID},
	} {
		if code, _, _ := e.run(args...); code != exitcode.Usage {
			t.Errorf("%v: code=%d", args, code)
		}
	}
}

func TestValidManagePath(t *testing.T) {
	for _, ok := range []string{"/b/{token}", "/{lang}/booking/{token}", "/{token}"} {
		if !validManagePath(ok) {
			t.Errorf("%q should be valid", ok)
		}
	}
	for _, bad := range []string{"", "/", "b/{token}", "/b/{token}{", "/a b/{token}", "/x?{token}", "/x#{token}", "/x%20/{token}", "/b/{token}{lang}{lang}x}", "/" + strings.Repeat("a", 200) + "{token}"} {
		if validManagePath(bad) {
			t.Errorf("%q should be invalid", bad)
		}
	}
}

// --- demo reset ------------------------------------------------------------------------------------

func TestDemoReset(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
		writeJSON(w, 200, map[string]any{"restaurantId": rid, "reset": true})
	}
	if code, _, _ := e.run("demo", "reset", "--resto", rid); code != exitcode.Usage {
		t.Fatalf("no --yes must be usage, got %d", code)
	}
	if len(e.reqs) != 0 {
		t.Fatal("request sent without --yes")
	}
	if code, out, _ := e.run("demo", "reset", "--resto", rid, "--yes"); code != exitcode.OK || !strings.Contains(out, "Reset demo resto "+rid) || !strings.Contains(out, "Run `laudro webhook send` in the site folder") {
		t.Fatalf("text reset: code=%d out=%s", code, out)
	}
	code, out, _ := e.run("demo", "reset", "--resto", rid, "--yes", "--json")
	if code != exitcode.OK || jsonObj(t, out)["reset"] != true {
		t.Fatalf("code=%d out=%q", code, out)
	}
	if e.reqs[0].Path != "/manage/v1/restaurants/"+rid+"/demo/reset" {
		t.Fatalf("path = %s", e.reqs[0].Path)
	}
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) { problem(w, 409, "conflict", "not a demo") }
	if code, _, errs := e.run("demo", "reset", "--resto", rid, "--yes"); code != exitcode.Failed || !strings.Contains(errs, "not a demo") {
		t.Fatalf("code=%d err=%q", code, errs)
	}
}

// --- resto delete ----------------------------------------------------------------------------------

func TestRestoDelete(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) { w.WriteHeader(204) }

	// No TTY and no --yes: usage error, no request.
	code, _, errs := e.run("resto", "delete", rid)
	if code != exitcode.Usage || !strings.Contains(errs, "--yes") || len(e.reqs) != 0 {
		t.Fatalf("code=%d err=%q reqs=%d", code, errs, len(e.reqs))
	}
	if code, _, _ := e.run("resto", "delete", "nope", "--yes"); code != exitcode.Usage {
		t.Fatalf("bad id must be usage, got %d", code)
	}

	// TTY, answer no: nothing sent.
	e.tty, e.stdin = true, "n\n"
	code, _, errs = e.run("resto", "delete", rid)
	if code != exitcode.Failed || !strings.Contains(errs, "Delete demo resto "+rid+"? This cannot be undone. [y/N]") || len(e.reqs) != 0 {
		t.Fatalf("code=%d err=%q reqs=%d", code, errs, len(e.reqs))
	}

	// TTY, answer yes.
	e.stdin = "y\n"
	code, out, errs := e.run("resto", "delete", rid)
	if code != exitcode.OK || !strings.Contains(out, rid) || len(e.reqs) != 1 {
		t.Fatalf("code=%d out=%q err=%q", code, out, errs)
	}
	if r := e.reqs[0]; r.Method != "DELETE" || r.Path != "/manage/v1/restaurants/"+rid || r.Auth == "" {
		t.Fatalf("req = %+v", r)
	}

	// --yes, --json, old group name.
	e.tty, e.stdin = false, ""
	code, out, _ = e.run("restaurants", "delete", rid, "--yes", "--json")
	if m := jsonObj(t, out); code != exitcode.OK || m["id"] != rid || m["deleted"] != true {
		t.Fatalf("code=%d out=%q", code, out)
	}

	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
		problem(w, 404, "not_found", "Unknown restaurant")
	}
	if code, _, errs := e.run("resto", "delete", rid, "--yes"); code != exitcode.Failed || !strings.Contains(errs, "no resto") || !strings.Contains(errs, "laudro resto list") {
		t.Fatalf("404: code=%d err=%q", code, errs)
	}
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
		problem(w, 409, "not_demo", "Only a demo resto can be deleted here.")
	}
	if code, _, errs := e.run("resto", "delete", rid, "--yes"); code != exitcode.Failed || !strings.Contains(errs, "cannot be deleted from the CLI") {
		t.Fatalf("not_demo: code=%d err=%q", code, errs)
	}
}

// --- requests list ---------------------------------------------------------------------------------

func TestRequestsList(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
		writeJSON(w, 200, map[string]any{"requests": []any{
			map[string]any{"id": oid, "kind": "booking", "createdAt": "2026-11-20T10:00:00Z", "status": "new", "spam": true, "guestName": "Bea", "date": "2026-11-25", "time": "18:30", "partySize": 4},
			map[string]any{"id": rid, "kind": "contact", "createdAt": "2026-11-19T10:00:00Z", "status": "read", "spam": false, "guestName": nil},
		}})
	}
	code, out, errs := e.run("requests", "list", "--resto", rid, "--kind", "booking")
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if e.reqs[0].Path != "/manage/v1/restaurants/"+rid+"/requests" || e.reqs[0].Query != "kind=booking" {
		t.Fatalf("request = %s ?%s", e.reqs[0].Path, e.reqs[0].Query)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 3 {
		t.Fatalf("out = %q", out)
	}
	for _, want := range []string{"KIND", "CREATED (UTC)", "STATUS", "NAME", "WHEN (LOCAL)", "SIZE", "SPAM"} {
		if !strings.Contains(lines[0], want) {
			t.Errorf("header lacks %q: %q", want, lines[0])
		}
	}
	if f := strings.Fields(lines[1]); strings.Join(f, " ") != "booking 2026-11-20T10:00:00Z new Bea 2026-11-25 18:30 4 yes" {
		t.Errorf("row = %q", lines[1])
	}
	code, out, _ = e.run("requests", "list", "--resto", rid, "--json")
	if code != exitcode.OK || !strings.Contains(out, `"guestName":"Bea"`) {
		t.Fatalf("json: code=%d out=%q", code, out)
	}
}

func TestRequestsListStripsControlChars(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
		writeJSON(w, 200, map[string]any{"requests": []any{
			map[string]any{"id": oid, "kind": "booking", "createdAt": "2026-11-20T10:00:00Z", "status": "new", "spam": false, "guestName": "x\x1b]52;c;AAAA\x07y"},
			map[string]any{"id": rid, "kind": "contact", "createdAt": "2026-11-19T10:00:00Z", "status": "new", "spam": false, "guestName": "a\tb\nc"},
		}})
	}
	code, out, errs := e.run("requests", "list", "--resto", rid)
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	for _, bad := range []string{"\x1b", "\x07", "\t"} {
		if strings.Contains(out, bad) {
			t.Errorf("output contains %q: %q", bad, out)
		}
	}
	if lines := strings.Split(strings.TrimRight(out, "\n"), "\n"); len(lines) != 3 {
		t.Fatalf("want 3 lines, got %d: %q", len(lines), out)
	}
	if !strings.Contains(out, "x?]52;c;AAAA?y") || !strings.Contains(out, "a?b?c") {
		t.Errorf("out = %q", out)
	}
}

func TestRequestsListUsage(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(http.ResponseWriter, *http.Request, int) { t.Error("no request expected") }
	for _, args := range [][]string{
		{"requests", "list"},
		{"requests", "list", "--resto", rid, "--kind", "sms"},
	} {
		if code, _, _ := e.run(args...); code != exitcode.Usage {
			t.Errorf("%v: code=%d", args, code)
		}
	}
}

func TestRequestsListNotDemo(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) { problem(w, 409, "not_demo", "only a demo") }
	if code, _, errs := e.run("requests", "list", "--resto", rid); code != exitcode.Failed || !strings.Contains(errs, "only a demo") {
		t.Fatalf("code=%d err=%q", code, errs)
	}
}

// --- errors and exit codes ----------------------------------------------------------------------

func TestExitCodesByProblem(t *testing.T) {
	for _, c := range []struct {
		name   string
		status int
		code   string
		want   int
	}{
		{"unauthorized", 401, "unauthorized", exitcode.Auth},
		{"insufficient_scope", 403, "insufficient_scope", exitcode.Auth},
		{"developer_inactive", 403, "developer_inactive", exitcode.Auth},
		{"plain forbidden", 403, "forbidden", exitcode.Failed},
		{"demo_limit", 409, "demo_limit", exitcode.Limit},
		{"rate limited", 429, "rate_limited", exitcode.Limit},
		{"not found", 404, "not_found", exitcode.Failed},
		{"validation", 422, "validation", exitcode.Failed},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.signIn()
			e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) { problem(w, c.status, c.code, "the detail text") }
			code, out, errs := e.run("restaurants", "list")
			if code != c.want {
				t.Fatalf("code=%d want %d", code, c.want)
			}
			if out != "" || !strings.Contains(errs, "the detail text") {
				t.Fatalf("out=%q err=%q", out, errs)
			}
			code, out, errs = e.run("restaurants", "list", "--json")
			if code != c.want || out != "" {
				t.Fatalf("json code=%d out=%q", code, out)
			}
			m := jsonObj(t, errs)
			if m["code"] != c.code || m["message"] != "the detail text" {
				t.Fatalf("err json = %v", m)
			}
		})
	}
}

func TestNotSignedInIsExit3(t *testing.T) {
	e := newEnv(t)
	e.handler = func(http.ResponseWriter, *http.Request, int) { t.Error("no request expected") }
	for _, args := range [][]string{
		{"restaurants", "list"},
		{"restaurants", "create", "--demo", "--name", "X"},
		{"site", "create", "--resto", rid},
		{"demo", "reset", "--resto", rid, "--yes"},
	} {
		if code, _, _ := e.run(args...); code != exitcode.Auth {
			t.Errorf("%v: code=%d", args, code)
		}
	}
}

func TestServerDown(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(http.ResponseWriter, *http.Request, int) {}
	e.srv.Close()
	code, _, errs := e.run("restaurants", "list")
	if code != exitcode.Failed || errs == "" {
		t.Fatalf("code=%d err=%q", code, errs)
	}
}

func TestUsageErrorsMapToTwo(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(http.ResponseWriter, *http.Request, int) { t.Error("no request expected") }
	for _, args := range [][]string{
		{"restaurants", "list", "extra"},
		{"auth", "status", "extra"},
		{"auth", "login", "extra"},
		{"auth", "nope"},
		{"restaurants", "create", "--nope"},
		{"demo", "reset", "--resto"},
	} {
		if code, _, _ := e.run(args...); code != exitcode.Usage {
			t.Errorf("%v: code=%d", args, code)
		}
	}
	code, _, errs := e.run("restaurants", "nope", "--json")
	if code != exitcode.Usage || jsonObj(t, errs)["code"] != "usage" {
		t.Fatalf("json usage: %d %q", code, errs)
	}
}

// --- config -----------------------------------------------------------------------------------------

func TestAPIURLFlagAndDefault(t *testing.T) {
	e := newEnv(t)
	other := e.srv.URL + "/"
	e.env["LAUDRO_CLI_API_URL"] = "http://127.0.0.1:1"
	e.store.tokens[e.srv.URL] = tokenstore.Token{Token: secretToken, TokenID: "t", ExpiresAt: e.now.Add(time.Hour)}
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
		writeJSON(w, 200, map[string]any{"restaurants": []any{}})
	}
	if code, _, errs := e.run("restaurants", "list", "--api-url", other); code != exitcode.OK {
		t.Fatalf("flag must beat env: %d %q", code, errs)
	}
	if got := resolveAPIURL("", func(string) string { return "" }); got != version.APIURL || got != "http://localhost:3100" {
		t.Fatalf("default = %q", got)
	}
}

func TestErrorsAreErrors(t *testing.T) {
	// Guard: the helper error type must unwrap to the sentinel used by callers.
	if !errors.Is(&usageError{io.EOF}, io.EOF) {
		t.Fatal("usageError must unwrap")
	}
}

// --- org, resto names and the hidden old names ------------------------------------------------------

func TestOrgListText(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
		writeJSON(w, 200, map[string]any{"organisations": []any{map[string]any{"id": oid, "name": "Agency Ltd", "role": "agency"}}})
	}
	code, out, errs := e.run("org", "list")
	if code != exitcode.OK || !strings.Contains(out, "ID") || !strings.Contains(out, "ROLE") || !strings.Contains(out, oid) || !strings.Contains(out, "Agency Ltd") || !strings.Contains(out, "agency") {
		t.Fatalf("code=%d out=%q err=%q", code, out, errs)
	}
	if e.reqs[0].Method != "GET" || e.reqs[0].Path != "/manage/v1/organisations" {
		t.Fatalf("req = %+v", e.reqs[0])
	}
}

func TestOrgListJSONAndEmpty(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
		writeJSON(w, 200, map[string]any{"organisations": []any{map[string]any{"id": oid, "name": "Agency Ltd", "role": "agency"}}})
	}
	code, out, _ := e.run("org", "list", "--json")
	var arr []map[string]any
	if err := json.Unmarshal([]byte(out), &arr); err != nil || code != 0 || len(arr) != 1 || arr[0]["id"] != oid || arr[0]["role"] != "agency" {
		t.Fatalf("json out = %q (%v)", out, err)
	}
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
		writeJSON(w, 200, map[string]any{"organisations": []any{}})
	}
	_, out, _ = e.run("org", "list", "--json")
	if strings.TrimSpace(out) != "[]" {
		t.Fatalf("empty json = %q", out)
	}
	_, out, _ = e.run("org", "list")
	if !strings.Contains(out, "No orgs yet") || !strings.Contains(out, "laudro org create --name") {
		t.Fatalf("empty text = %q", out)
	}
}

func orgCreated(w http.ResponseWriter, _ *http.Request, _ int) {
	writeJSON(w, 201, map[string]any{"organisation": map[string]any{"id": oid, "name": "Client Ltd", "role": "agency"}})
}

func TestOrgCreateText(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = orgCreated
	code, out, errs := e.run("org", "create", "--name", "  Client Ltd ")
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	for _, want := range []string{"Org Client Ltd made. ID " + oid + ".", `Next: laudro resto create --demo --name "Demo" --org ` + oid} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %q", want, out)
		}
	}
	r := e.reqs[len(e.reqs)-1]
	if r.Method != "POST" || r.Path != "/manage/v1/organisations" || r.Key == "" {
		t.Fatalf("req = %+v", r)
	}
	if m := jsonObj(t, r.Body); m["name"] != "Client Ltd" {
		t.Fatalf("body = %s", r.Body)
	}
}

func TestOrgCreateJSON(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = orgCreated
	code, out, _ := e.run("org", "create", "--name", "Client Ltd", "--json")
	m := jsonObj(t, out)
	if code != exitcode.OK || m["id"] != oid || m["name"] != "Client Ltd" || m["role"] != "agency" {
		t.Fatalf("code=%d out=%q", code, out)
	}
}

func orgListThenCreate(listStatus int) func(http.ResponseWriter, *http.Request, int) {
	return func(w http.ResponseWriter, r *http.Request, n int) {
		if r.Method == "GET" {
			if listStatus != 200 {
				problem(w, listStatus, "internal", "boom")
				return
			}
			writeJSON(w, 200, map[string]any{"organisations": []any{map[string]any{"id": "11111111-1111-4111-8111-111111111111", "name": "client ltd", "role": "agency"}}})
			return
		}
		orgCreated(w, r, n)
	}
}

func TestOrgCreateWarnsOnSameName(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = orgListThenCreate(200)
	code, out, errs := e.run("org", "create", "--name", "  Client Ltd ", "--json")
	want := "Note: you now have 2 orgs named \"Client Ltd\": 11111111-1111-4111-8111-111111111111 (old) and " + oid + " (new). laudro org list shows them. To use the old one instead: laudro resto create --demo --name \"Demo\" --org 11111111-1111-4111-8111-111111111111\n"
	if code != exitcode.OK || !strings.Contains(errs, want) {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	if strings.Contains(out, "Note:") || jsonObj(t, out)["id"] != oid {
		t.Fatalf("stdout changed: %q", out)
	}
	if last := e.reqs[len(e.reqs)-1]; last.Method != "POST" {
		t.Fatalf("no POST before the note: %+v", e.reqs)
	}
}

func TestOrgCreateWarnsOnManySameName(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(w http.ResponseWriter, r *http.Request, n int) {
		if r.Method == "GET" {
			orgs := []any{}
			for _, id := range []string{"1", "2", "3", "4"} {
				orgs = append(orgs, map[string]any{"id": strings.Repeat(id, 8) + "-1111-4111-8111-111111111111", "name": "Client Ltd", "role": "agency"})
			}
			writeJSON(w, 200, map[string]any{"organisations": orgs})
			return
		}
		orgCreated(w, r, n)
	}
	code, _, errs := e.run("org", "create", "--name", "Client Ltd", "--json")
	want := "Note: 4 other orgs are named \"Client Ltd\". laudro org list shows them.\n"
	if code != exitcode.OK || errs != want {
		t.Fatalf("code=%d err=%q", code, errs)
	}
}

func TestOrgCreateNoWarningWhenListFails(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = orgListThenCreate(500)
	code, out, errs := e.run("org", "create", "--name", "Client Ltd")
	if code != exitcode.OK || strings.Contains(errs, "Note:") || !strings.Contains(out, "Org Client Ltd made") {
		t.Fatalf("code=%d out=%q err=%q", code, out, errs)
	}
}

func TestOrgCreateNeedsName(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(http.ResponseWriter, *http.Request, int) { t.Error("no request expected") }
	for _, args := range [][]string{{"org", "create"}, {"org", "create", "--name", "   "}} {
		code, _, errs := e.run(args...)
		if code != exitcode.Usage || !strings.Contains(errs, `Give the org a name: laudro org create --name "Client name"`) {
			t.Errorf("%v: code=%d err=%q", args, code, errs)
		}
	}
}

func TestOrgCreateErrors(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
		problem(w, 403, "forbidden", "Only agency accounts can make orgs.")
	}
	code, _, errs := e.run("org", "create", "--name", "X")
	if code != exitcode.Failed || !strings.Contains(errs, "Only agency accounts can make orgs.") {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) { problem(w, 429, "rate_limited", "Too many orgs.") }
	if code, _, _ := e.run("org", "create", "--name", "X"); code != exitcode.Limit {
		t.Fatalf("429 code=%d", code)
	}
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
		problem(w, 422, "validation_failed", "name: Too long.")
	}
	code, _, errs = e.run("org", "create", "--name", "X")
	if code != exitcode.Failed || !strings.Contains(errs, "name: Too long.") {
		t.Fatalf("422 code=%d err=%q", code, errs)
	}
	// An older API mounts GET /organisations but answers 405 for POST.
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(405)
		_, _ = w.Write([]byte(`{"type":"about:blank","title":"Method not allowed","status":405}`))
	}
	code, _, errs = e.run("org", "create", "--name", "X")
	if code != exitcode.Failed || !strings.Contains(errs, "The API may still be updating") {
		t.Fatalf("405 code=%d err=%q", code, errs)
	}
}

func TestOrgHelpListsCreate(t *testing.T) {
	e := newEnv(t)
	_, out, errs := e.run("org", "--help")
	if !strings.Contains(out+errs, "create") || !strings.Contains(out+errs, "List and create your orgs") {
		t.Fatalf("help = %q %q", out, errs)
	}
}

func TestRestoCreateText(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) {
		writeJSON(w, 201, map[string]any{"restaurant": restaurantJSON()})
	}
	code, out, errs := e.run("resto", "create", "--demo", "--name", "Demo Cafe")
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	for _, want := range []string{`Created demo resto "Demo Cafe"`, "Resto ID: " + rid, "Org ID: " + oid, "laudro init my-site --resto " + rid} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %q", want, out)
		}
	}
	if strings.Contains(e.reqs[0].Body, "organisationId") {
		t.Errorf("body sends organisationId without --org: %s", e.reqs[0].Body)
	}
}

func TestOldNamesStillWork(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(w http.ResponseWriter, r *http.Request, _ int) {
		switch {
		case r.Method == "GET":
			writeJSON(w, 200, map[string]any{"restaurants": []any{restaurantJSON()}})
		case strings.HasSuffix(r.URL.Path, "/sites"):
			writeJSON(w, 201, siteResponse("lds_live_other", false))
		case strings.HasSuffix(r.URL.Path, "/demo/reset"):
			writeJSON(w, 200, map[string]any{"restaurantId": rid, "reset": true})
		default:
			writeJSON(w, 201, map[string]any{"restaurant": restaurantJSON()})
		}
	}
	if code, out, _ := e.run("restaurants", "list"); code != 0 || !strings.Contains(out, rid) {
		t.Fatalf("restaurants list: %d %q", code, out)
	}
	for _, spelling := range []string{"--organisation", "--organization", "--org"} {
		e.reqs = nil
		if code, _, errs := e.run("restaurants", "create", "--demo", "--name", "X", spelling, oid); code != 0 {
			t.Fatalf("%s: code=%d err=%q", spelling, code, errs)
		}
		if !strings.Contains(e.reqs[0].Body, `"organisationId":"`+oid+`"`) {
			t.Errorf("%s: body = %s", spelling, e.reqs[0].Body)
		}
	}
	if code, _, errs := e.run("resto", "create", "--demo", "--name", "X", "--organisation", oid); code != 0 {
		t.Fatalf("resto create --organisation: %d %q", code, errs)
	}
	if code, _, errs := e.run("sites", "create", "--restaurant", rid); code != 0 {
		t.Fatalf("sites create: %d %q", code, errs)
	}
	if code, _, errs := e.run("site", "create", "--restaurant", rid); code != 0 {
		t.Fatalf("site create --restaurant: %d %q", code, errs)
	}
	if code, _, errs := e.run("demo", "reset", "--restaurant", rid, "--yes"); code != 0 {
		t.Fatalf("demo reset: %d %q", code, errs)
	}
}

func TestHelpShowsOnlyNewNames(t *testing.T) {
	_, root, _ := run("--help")
	for _, bad := range []string{"restaurants", "sites "} {
		if strings.Contains(root, bad) {
			t.Errorf("root help shows %q:\n%s", bad, root)
		}
	}
	for _, want := range []string{"resto", "org", "site"} {
		if !strings.Contains(root, want) {
			t.Errorf("root help lacks %q:\n%s", want, root)
		}
	}
	_, create, _ := run("resto", "create", "--help")
	for _, bad := range []string{"--organisation", "--organization", "--restaurant"} {
		if strings.Contains(create, bad) {
			t.Errorf("resto create help shows %q:\n%s", bad, create)
		}
	}
	if !strings.Contains(create, "--org") {
		t.Errorf("resto create help lacks --org:\n%s", create)
	}
	for _, args := range [][]string{{"site", "create", "--help"}, {"demo", "reset", "--help"}, {"init", "--help"}} {
		_, h, _ := run(args...)
		if strings.Contains(h, "--restaurant") || !strings.Contains(h, "--resto") {
			t.Errorf("%v help:\n%s", args, h)
		}
	}
}

func TestMissingRestoSaysHowToFix(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	e.handler = func(http.ResponseWriter, *http.Request, int) { t.Error("no request expected") }
	for _, args := range [][]string{{"site", "create"}, {"demo", "reset", "--yes"}, {"init", t.TempDir() + "/x"}} {
		code, _, errs := e.run(args...)
		if code != exitcode.Usage || !strings.Contains(errs, "which resto? Pass --resto <id>") || !strings.Contains(errs, "`laudro resto list` shows your restos") {
			t.Errorf("%v: code=%d err=%q", args, code, errs)
		}
	}
	_, _, errs := e.run("resto", "create", "--name", "X")
	if !strings.Contains(errs, "--demo") || !strings.Contains(errs, "laudro resto create --demo") {
		t.Errorf("missing --demo: %q", errs)
	}
	_, _, errs = e.run("resto", "create", "--demo")
	if !strings.Contains(errs, "--name") {
		t.Errorf("missing --name: %q", errs)
	}
}

func TestOrgForbiddenDetailReachesUser(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	msg := "You cannot add a resto to this org: you need the agency role in it. Run `laudro org list` to see your orgs."
	e.handler = func(w http.ResponseWriter, _ *http.Request, _ int) { problem(w, 403, "forbidden", msg) }
	code, _, errs := e.run("resto", "create", "--demo", "--name", "X", "--org", oid)
	if code != exitcode.Failed || !strings.Contains(errs, msg) {
		t.Fatalf("code=%d err=%q", code, errs)
	}
}

func TestServerDownSaysWhatToCheck(t *testing.T) {
	e := newEnv(t)
	e.signIn()
	url := e.srv.URL
	e.srv.Close()
	code, _, errs := e.run("resto", "list")
	if code != exitcode.Failed || !strings.Contains(errs, "Check your connection and the API url "+url+" (--api-url or LAUDRO_CLI_API_URL).") {
		t.Fatalf("code=%d err=%q", code, errs)
	}
}
