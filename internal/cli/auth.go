package cli

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/laudro/cli/internal/api"
	"github.com/laudro/cli/internal/exitcode"
	"github.com/laudro/cli/internal/tokenstore"
)

func (a *app) authCmd() *cobra.Command {
	c := &cobra.Command{Use: "auth", Short: "Sign in and out", RunE: group}
	login := &cobra.Command{
		Use:   "login",
		Short: "Sign in with a device code",
		Args:  noArgs,
		RunE:  a.login,
	}
	login.Flags().Bool("no-browser", false, "do not open the browser; print the address only")
	logout := &cobra.Command{Use: "logout", Short: "Forget the stored token", Args: noArgs, RunE: a.logout}
	status := &cobra.Command{Use: "status", Short: "Show who is signed in (alias: whoami)", Aliases: []string{"whoami"}, Args: noArgs, RunE: a.status}
	c.AddCommand(login, logout, status)
	return c
}

// maxPollInterval caps the doubling of the poll wait; a longer Retry-After is still followed.
const maxPollInterval = 10 * time.Second

func fmtTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func (a *app) login(cmd *cobra.Command, _ []string) error {
	ctx := cmd.Context()
	asJSON := a.asJSON(cmd)
	noBrowser, _ := cmd.Flags().GetBool("no-browser")
	c, err := a.client(cmd, "")
	if err != nil {
		return failed(err)
	}
	host, herr := a.d.Hostname()
	if herr != nil || strings.TrimSpace(host) == "" {
		host = "laudro-cli"
	}
	res, err := c.StartDeviceLoginWithResponse(ctx, api.DeviceStartBody{DeviceName: host})
	if err != nil {
		return failed(err)
	}
	if res.JSON200 == nil {
		return a.apiError(res.StatusCode(), res.HTTPResponse.Header, res.Body)
	}
	dev := res.JSON200

	// The code goes to stdout in text mode; with --json stdout carries one object, so it goes to stderr.
	var prompt io.Writer = a.stdout
	if asJSON {
		prompt = a.stderr
	}
	st := a.out
	if asJSON {
		st = a.errs
	}
	fmt.Fprintf(prompt, "Your one-time code: %s\n", st.brand(dev.UserCode))
	fmt.Fprintf(prompt, "Open %s and type the code there.\n", st.cmd(dev.VerificationUri))
	if !noBrowser {
		// Only the bare address: the code is never put in a URL.
		if err := a.d.OpenBrowser(dev.VerificationUri); err != nil {
			fmt.Fprintln(prompt, "Could not open the browser; open the address yourself.")
		}
	}
	fmt.Fprintln(prompt, "Waiting for approval...")

	interval := time.Duration(max(dev.Interval, 1)) * time.Second
	deadline := a.d.Now().Add(time.Duration(dev.ExpiresIn) * time.Second)
	// slower raises the wait, and says so once per change. It never lowers it.
	slower := func(next time.Duration) {
		if next <= interval {
			return
		}
		interval = next
		fmt.Fprintf(prompt, "The server asked the CLI to slow down. It now checks every %d s.\n", int(interval/time.Second))
	}
	for {
		if err := a.d.Sleep(ctx, interval); err != nil {
			return failed(err)
		}
		if !a.d.Now().Before(deadline) {
			return &cliError{exit: exitcode.Failed, code: "device_expired", msg: "the login code expired; run `laudro auth login` again"}
		}
		ex, err := c.ExchangeDeviceCodeWithResponse(ctx, api.TokenExchangeBody{DeviceCode: dev.DeviceCode})
		if err != nil {
			return failed(err)
		}
		if ex.StatusCode() == 429 {
			// Slow down: wait longer than before, and at least as long as the server asks.
			slower(max(min(interval*2, maxPollInterval), retryAfter(ex.HTTPResponse.Header)))
			continue
		}
		if ex.JSON200 == nil {
			return a.apiError(ex.StatusCode(), ex.HTTPResponse.Header, ex.Body)
		}
		issued, err := ex.JSON200.AsTokenIssued()
		if err != nil || issued.Status != api.Ok {
			if p, perr := ex.JSON200.AsTokenPending(); perr == nil && p.Interval > 0 {
				slower(time.Duration(p.Interval) * time.Second)
			}
			continue
		}
		fmt.Fprintln(prompt, "Saving the token…")
		if err := a.d.Store.Save(a.apiURL(cmd), tokenstore.Token{Token: issued.Token, TokenID: issued.TokenId.String(), ExpiresAt: issued.ExpiresAt}); err != nil {
			return failed(fmt.Errorf("could not store the token: %w", err))
		}
		if asJSON {
			return a.printJSON(map[string]any{"signedIn": true, "tokenId": issued.TokenId.String(), "expiresAt": fmtTime(issued.ExpiresAt)})
		}
		if a.showBanner() {
			fmt.Fprint(a.stdout, a.banner())
		}
		fmt.Fprintf(a.stdout, "%s The token expires %s.\n", a.out.ok("Signed in."), fmtTime(issued.ExpiresAt))
		a.next("laudro status", "")
		return nil
	}
}

func (a *app) logout(cmd *cobra.Command, _ []string) error {
	if err := a.d.Store.Delete(a.apiURL(cmd)); err != nil {
		return failed(err)
	}
	envSet := strings.TrimSpace(a.d.Getenv("LAUDRO_TOKEN")) != ""
	if a.asJSON(cmd) {
		return a.printJSON(map[string]any{"signedOut": true, "tokenRevoked": false, "envTokenSet": envSet})
	}
	fmt.Fprintln(a.stdout, "Signed out. The stored token is deleted from this machine.")
	fmt.Fprintln(a.stdout, "It stays valid on the server until you revoke it on the developers site, on the CLI tokens page.")
	if envSet {
		fmt.Fprintln(a.stdout, "LAUDRO_TOKEN is still set in the environment and is not touched.")
	}
	return nil
}

func (a *app) status(cmd *cobra.Command, _ []string) error {
	tok, fromEnv, err := a.token(cmd)
	if err != nil {
		return err
	}
	c, err := a.client(cmd, tok)
	if err != nil {
		return failed(err)
	}
	res, err := c.GetMeWithResponse(cmd.Context())
	if err != nil {
		return failed(err)
	}
	if res.JSON200 == nil {
		return a.apiError(res.StatusCode(), res.HTTPResponse.Header, res.Body)
	}
	me := res.JSON200
	if a.asJSON(cmd) {
		return a.printJSON(me)
	}
	src := "stored token"
	if fromEnv {
		src = "LAUDRO_TOKEN"
	}
	fmt.Fprintf(a.stdout, "Signed in as developer %s (%s)\n", me.UserId, src)
	fmt.Fprintf(a.stdout, "Token expires: %s\n", fmtTime(me.TokenExpiresAt))
	scopes := make([]string, len(me.Scopes))
	for i, s := range me.Scopes {
		scopes[i] = string(s)
	}
	fmt.Fprintf(a.stdout, "Scopes: %s\n", strings.Join(scopes, ", "))
	fmt.Fprintf(a.stdout, "Demo limit: %d demo restaurants per developer\n", me.Developer.DemoLimit)
	const maxOrgs = 5
	if len(me.Organisations) > maxOrgs {
		fmt.Fprintf(a.stdout, "Orgs: %d (laudro org list shows them)\n", len(me.Organisations))
		return nil
	}
	for _, o := range me.Organisations {
		fmt.Fprintf(a.stdout, "Organisation: %s (%s, %s)\n", o.Name, o.Role, o.Id)
	}
	return nil
}
