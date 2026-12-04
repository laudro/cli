package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/laudro/cli/internal/api"
	"github.com/laudro/cli/internal/exitcode"
	"github.com/laudro/cli/internal/tokenstore"
	"github.com/laudro/cli/internal/version"
)

const maxRetries = 2

// retryDoer retries a request that carries an Idempotency-Key after a network error or 502/503/504.
// The key was set before the first try, so every retry reuses it and the server replays at most once.
type retryDoer struct {
	app *app
}

func (r retryDoer) Do(req *http.Request) (*http.Response, error) {
	canRetry := req.Header.Get("Idempotency-Key") != ""
	for attempt := 0; ; attempt++ {
		cur := req
		if attempt > 0 && req.GetBody != nil {
			body, err := req.GetBody()
			if err != nil {
				return nil, err
			}
			cur = req.Clone(req.Context())
			cur.Body = body
		}
		resp, err := r.app.d.HTTP.Do(cur)
		retryable := err != nil || resp.StatusCode == 502 || resp.StatusCode == 503 || resp.StatusCode == 504
		if !retryable || !canRetry || attempt >= maxRetries || (req.Body != nil && req.GetBody == nil) {
			return resp, err
		}
		if resp != nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
		if serr := r.app.d.Sleep(req.Context(), time.Duration(attempt+1)*time.Second); serr != nil {
			return nil, serr
		}
	}
}

// client builds the generated client for <api-url>/manage/v1. token may be empty (login calls).
func (a *app) client(cmd *cobra.Command, token string) (*api.ClientWithResponses, error) {
	a.apiBase = a.apiURL(cmd)
	base := a.apiBase + "/manage/v1"
	return api.NewClientWithResponses(base,
		api.WithHTTPClient(retryDoer{app: a}),
		api.WithRequestEditorFn(func(_ context.Context, req *http.Request) error {
			req.Header.Set("User-Agent", "laudro-cli/"+version.Version)
			if token != "" {
				req.Header.Set("Authorization", "Bearer "+token)
			}
			return nil
		}))
}

var errNotSignedIn = &cliError{exit: exitcode.Auth, code: "not_signed_in", msg: "not signed in: run `laudro auth login` (or set LAUDRO_TOKEN)"}

// token returns LAUDRO_TOKEN, else the stored token. The bool says the token came from the env.
func (a *app) token(cmd *cobra.Command) (string, bool, error) {
	if t := strings.TrimSpace(a.d.Getenv("LAUDRO_TOKEN")); t != "" {
		return t, true, nil
	}
	st, err := a.d.Store.Load(a.apiURL(cmd))
	if errors.Is(err, tokenstore.ErrNotFound) {
		return "", false, errNotSignedIn
	}
	if err != nil {
		return "", false, fmt.Errorf("read stored token: %w", err)
	}
	return st.Token, false, nil
}

// authed returns a client with the developer's token.
func (a *app) authed(cmd *cobra.Command) (*api.ClientWithResponses, error) {
	tok, _, err := a.token(cmd)
	if err != nil {
		return nil, err
	}
	return a.client(cmd, tok)
}

// apiError turns a non-success response into a cliError with the problem's detail.
func (a *app) apiError(status int, header http.Header, body []byte) *cliError {
	return apiErrorFor(status, header, body, a.apiBase)
}

// apiErrorFor is apiError with the api url and install url the texts need.
func apiErrorFor(status int, header http.Header, body []byte, apiURL string) *cliError {
	var p api.Problem
	_ = json.Unmarshal(body, &p)
	code := ""
	if p.Type != "" {
		code = p.Type[strings.LastIndex(p.Type, "/")+1:]
	}
	if code == "" {
		code = "http_" + strconv.Itoa(status)
	}
	msg := ""
	if p.Detail != nil {
		msg = *p.Detail
	}
	if msg == "" {
		msg = p.Title
	}
	if msg == "" {
		msg = fmt.Sprintf("the API answered %d", status)
	}
	if status == http.StatusMethodNotAllowed {
		// The CLI only calls methods its own API defines, so 405 means an older API.
		code = "route_not_found"
	}
	switch code {
	case "cli_outdated":
		msg += "\nUpdate: laudro update"
	case "route_not_found":
		msg = "This command needs a newer Laudro API than " + apiURL + ". The API may still be updating: try again in a few minutes."
	}
	exit := exitcode.Failed
	switch {
	case status == 401, status == 403 && (code == "insufficient_scope" || code == "developer_inactive"):
		exit = exitcode.Auth
	case status == 429, status == 409 && code == "demo_limit":
		exit = exitcode.Limit
	}
	if ra := header.Get("Retry-After"); status == 429 && ra != "" {
		msg += " (retry after " + ra + "s)"
	}
	return &cliError{exit: exit, code: code, msg: msg}
}

// failed wraps a transport error.
func failed(err error) error {
	if err == nil {
		return nil
	}
	var ce *cliError
	if errors.As(err, &ce) {
		return err
	}
	return &cliError{exit: exitcode.Failed, code: "request_failed", msg: "request failed: " + err.Error()}
}

func retryAfter(h http.Header) time.Duration {
	n, err := strconv.Atoi(strings.TrimSpace(h.Get("Retry-After")))
	if err != nil || n < 0 {
		return 0
	}
	return time.Duration(n) * time.Second
}
