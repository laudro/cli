package cli

import (
	"net/http"
	"strings"
	"testing"

	"github.com/laudro/cli/internal/exitcode"
)

const (
	locInstant = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	locRequest = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
)

func bookingBody() map[string]any {
	return map[string]any{
		"mode": "request",
		"locations": []any{
			map[string]any{"location_id": locInstant, "mode": "request", "reservations": map[string]any{"instant": true, "max_party": 6}},
			map[string]any{"location_id": locRequest, "mode": "request"},
		},
	}
}

// resEnv serves /v1/booking and /v1/reservations/availability and writes a site folder.
// avail answers the availability route. A POST to any route fails the test.
func resEnv(t *testing.T, booking map[string]any, avail func(w http.ResponseWriter, r *http.Request)) (*testEnv, string) {
	e := newEnv(t)
	dir := t.TempDir()
	e.handler = func(w http.ResponseWriter, r *http.Request, _ int) {
		if r.Method != http.MethodGet {
			t.Errorf("the CLI sent %s %s: reservations commands only read", r.Method, r.URL.Path)
			http.Error(w, "no", 405)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+siteSecret {
			problem(w, 401, "unauthorized", "bad secret")
			return
		}
		switch r.URL.Path {
		case "/v1/booking":
			writeJSON(w, 200, booking)
		case "/v1/reservations/availability":
			avail(w, r)
		default:
			http.NotFound(w, r)
		}
	}
	writeEnv(t, dir, ".env.local", "LAUDRO_API_URL="+e.srv.URL+"/v1\nLAUDRO_SITE_SECRET="+siteSecret+"\n")
	return e, dir
}

func okAvail(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]any{
		"date": "2026-11-20", "party_size": 2, "timezone": "Europe/Tallinn",
		"times": []any{
			map[string]any{"time": "18:00", "start": "2026-11-20T16:00:00Z"},
			map[string]any{"time": "18:30", "start": "2026-11-20T16:30:00Z"},
		},
		"policy": map[string]any{"duration_minutes": 90, "cancellation_text": nil}, "instant": true,
	})
}

func noPosts(t *testing.T, e *testEnv) {
	t.Helper()
	for _, r := range e.reqs {
		if r.Method != http.MethodGet {
			t.Errorf("sent %s %s", r.Method, r.Path)
		}
		if r.Path == "/v1/reservations" {
			t.Errorf("called /v1/reservations: a check never creates a booking")
		}
	}
}

func availQuery(e *testEnv) string {
	for _, r := range e.reqs {
		if r.Path == "/v1/reservations/availability" {
			return r.Query
		}
	}
	return ""
}

func TestStatusShowsBookingModePerLocation(t *testing.T) {
	e, dir := resEnv(t, bookingBody(), okAvail)
	writeEnv(t, dir, ".env.local", "LAUDRO_RESTO_ID="+rid+"\nLAUDRO_SITE_ID="+linkSiteID+"\nLAUDRO_SITE_SECRET="+siteSecret+"\nLAUDRO_API_URL="+e.srv.URL+"/v1\n")
	e.signIn()
	inner := e.handler
	e.handler = func(w http.ResponseWriter, r *http.Request, n int) {
		if r.URL.Path == "/manage/v1/me" {
			meAPI(w, r, n)
			return
		}
		inner(w, r, n)
	}
	code, out, errs := e.run("status", "--dir", dir)
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	for _, want := range []string{"Booking", locInstant, "instant (up to 6 guests)", locRequest, "request"} {
		if !strings.Contains(out, want) {
			t.Errorf("out lacks %q:\n%s", want, out)
		}
	}
	_, out, _ = e.run("status", "--dir", dir, "--json")
	b, _ := jsonObj(t, out)["booking"].([]any)
	if len(b) != 2 {
		t.Fatalf("booking = %v", b)
	}
	first, _ := b[0].(map[string]any)
	second, _ := b[1].(map[string]any)
	if first["locationId"] != locInstant || first["mode"] != "instant" || first["maxParty"] != float64(6) {
		t.Errorf("first = %v", first)
	}
	if second["locationId"] != locRequest || second["mode"] != "request" || second["maxParty"] != nil {
		t.Errorf("second = %v", second)
	}
	noPosts(t, e)
}

func TestCheckPrintsTimesWithDefaults(t *testing.T) {
	e, dir := resEnv(t, bookingBody(), okAvail)
	code, out, errs := e.run("reservations", "check", "--dir", dir)
	if code != exitcode.OK {
		t.Fatalf("code=%d err=%q", code, errs)
	}
	for _, want := range []string{"18:00", "18:30", "2026-11-20", "Europe/Tallinn", "nothing was booked"} {
		if !strings.Contains(out, want) {
			t.Errorf("out lacks %q:\n%s", want, out)
		}
	}
	q := availQuery(e)
	for _, want := range []string{"date=2026-11-20", "party_size=2"} {
		if !strings.Contains(q, want) {
			t.Errorf("query %q lacks %q", q, want)
		}
	}
	noPosts(t, e)
}

func TestCheckJSON(t *testing.T) {
	e, dir := resEnv(t, bookingBody(), okAvail)
	code, out, _ := e.run("reservations", "check", "--dir", dir, "--location", locInstant, "--date", "2026-12-01", "--party", "4", "--json")
	m := jsonObj(t, out)
	if code != exitcode.OK || m["bookable"] != true || m["mode"] != "instant" || m["locationId"] != locInstant || m["reason"] != "" {
		t.Fatalf("code=%d out=%q", code, out)
	}
	ts, _ := m["times"].([]any)
	if len(ts) != 2 {
		t.Fatalf("times = %v", m["times"])
	}
	q := availQuery(e)
	for _, want := range []string{"date=2026-12-01", "party_size=4", "location_id=" + locInstant} {
		if !strings.Contains(q, want) {
			t.Errorf("query %q lacks %q", q, want)
		}
	}
	noPosts(t, e)
}

func TestCheckRequestOnly(t *testing.T) {
	for name, args := range map[string][]string{
		"location is request": {"--location", locRequest},
		"no instant location": nil,
	} {
		t.Run(name, func(t *testing.T) {
			body := bookingBody()
			if args == nil {
				body["locations"] = []any{map[string]any{"location_id": locRequest, "mode": "request"}}
			}
			e, dir := resEnv(t, body, func(http.ResponseWriter, *http.Request) { t.Error("availability must not be called") })
			code, out, _ := e.run(append([]string{"reservations", "check", "--dir", dir, "--json"}, args...)...)
			m := jsonObj(t, out)
			if code != exitcode.OK || m["bookable"] != false || m["reason"] != "requestOnly" || m["mode"] != "request" {
				t.Fatalf("code=%d out=%q", code, out)
			}
			noPosts(t, e)
		})
	}
}

func TestCheckUnavailableAndTooLarge(t *testing.T) {
	tests := []struct {
		name   string
		status int
		code   string
		reason string
		text   string
	}{
		{"paused", 503, "instant_unavailable", "instantUnavailable", "not available now"},
		{"too large", 422, "too_large", "tooLarge", "too large"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e, dir := resEnv(t, bookingBody(), func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(`{"type":"https://api.example.com/problems/x","title":"x","status":` + string(rune('0'+tt.status/100)) + `,"detail":"d","code":"` + tt.code + `"}`))
			})
			code, out, _ := e.run("reservations", "check", "--dir", dir, "--party", "20", "--json")
			m := jsonObj(t, out)
			if code != exitcode.OK || m["bookable"] != false || m["reason"] != tt.reason {
				t.Fatalf("code=%d out=%q", code, out)
			}
			_, text, _ := e.run("reservations", "check", "--dir", dir, "--party", "20")
			if !strings.Contains(text, tt.text) {
				t.Errorf("text lacks %q:\n%s", tt.text, text)
			}
			noPosts(t, e)
		})
	}
}

func TestCheckNoFreeTimes(t *testing.T) {
	e, dir := resEnv(t, bookingBody(), func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]any{"date": "2026-11-20", "party_size": 2, "timezone": "Europe/Tallinn", "times": []any{}, "policy": map[string]any{"duration_minutes": 90}, "instant": true})
	})
	_, out, _ := e.run("reservations", "check", "--dir", dir, "--json")
	m := jsonObj(t, out)
	if m["bookable"] != false || m["reason"] != "noFreeTimes" {
		t.Fatalf("out=%q", out)
	}
}

func TestCheckBadInput(t *testing.T) {
	e, dir := resEnv(t, bookingBody(), okAvail)
	for _, args := range [][]string{
		{"--date", "tomorrow"}, {"--party", "0"}, {"--party", "501"}, {"--location", "nope"},
	} {
		code, _, errs := e.run(append([]string{"reservations", "check", "--dir", dir}, args...)...)
		if code != exitcode.Usage || errs == "" {
			t.Errorf("%v: code=%d err=%q", args, code, errs)
		}
	}
	// Not a site folder with a secret: say what to run.
	code, _, errs := e.run("reservations", "check", "--dir", t.TempDir())
	if code != exitcode.Usage || !strings.Contains(errs, "laudro link") {
		t.Errorf("code=%d err=%q", code, errs)
	}
	noPosts(t, e)
}

func TestCheckHelpSaysReadOnly(t *testing.T) {
	_, out, _ := run("reservations", "check", "--help")
	for _, want := range []string{"read-only", "never books", "guest"} {
		if !strings.Contains(out, want) {
			t.Errorf("help lacks %q:\n%s", want, out)
		}
	}
}
