package cli

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/laudro/cli/internal/exitcode"
)

const (
	webhookDefaultURL = "http://localhost:3210/api/laudro-webhook"
	webhookPath       = "/api/laudro-webhook"
	webhookTimeout    = 10 * time.Second
	webhookBodyMax    = 2048
)

// webhookTagRe is the CacheTag of @laudrohq/contracts (webhook payload).
var webhookTagRe = regexp.MustCompile(`^(?:laudro|rb):[a-z]+(:[a-z0-9-]+)?$`)

// isLoopbackHost reports whether a host (without port) is localhost or a loopback address.
func isLoopbackHost(h string) bool {
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// webhookDefaultTags is a full content change as the worker sends it: every site-wide tag in the
// legacy rb:* family (the payload carries only rb:* so older sites accept it).
var webhookDefaultTags = []string{"rb:booking", "rb:hours", "rb:lunch", "rb:menus", "rb:packages", "rb:pages", "rb:site"}

// webhookKnownTags are the names of CACHE_TAGS in @laudrohq/contracts; pages:<key> is any key.
var webhookKnownTags = map[string]bool{"booking": true, "hours": true, "lunch": true, "menus": true, "packages": true, "pages": true, "site": true}

// webhookSuggest returns the known tag name closest to the name after the prefix (distance <= 2), or "".
func webhookSuggest(t string) string {
	prefix, name, _ := strings.Cut(t, ":")
	best, bestD := "", 3
	for k := range webhookKnownTags {
		if d := editDistance(name, k); d < bestD || (d == bestD && best != "" && k < best) {
			best, bestD = k, d
		}
	}
	if best == "" {
		return ""
	}
	return prefix + ":" + best
}

func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			c := 1
			if a[i-1] == b[j-1] {
				c = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+c)
		}
		prev = cur
	}
	return prev[len(b)]
}

func webhookKnownTag(t string) bool {
	name := t[strings.Index(t, ":")+1:]
	return webhookKnownTags[name] || strings.HasPrefix(name, "pages:")
}

// looksLikeHTML reports whether the answer is a web page: a text/html content type or an HTML start.
func looksLikeHTML(ctype, text string) bool {
	if strings.Contains(strings.ToLower(ctype), "text/html") {
		return true
	}
	l := strings.ToLower(text)
	return strings.HasPrefix(l, "<!doctype") || strings.HasPrefix(l, "<html")
}

func (a *app) webhookCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "webhook",
		Short: "Test the webhook route of a site",
	}
	send := &cobra.Command{
		Use:   "send",
		Short: "Send a signed content.updated event to the site (no Laudro server call)",
		Args:  noArgs,
		RunE:  a.webhookSend,
	}
	send.Flags().String("url", "", "webhook url (default "+webhookDefaultURL+"; $SITE_URL"+webhookPath+" when SITE_URL is a local address)")
	send.Flags().String("dir", ".", "the site folder (reads .env.local, then .env)")
	send.Flags().String("tags", "", "comma-separated cache tags (default: "+strings.Join(webhookDefaultTags, ",")+"; the defaults refresh every page too; rb:pages:<page key> refreshes one page, for example rb:pages:meist)")
	c.AddCommand(send)
	return c
}

// signWebhook is the Laudro signature: t=<unix seconds>,v1=<hex HMAC-SHA256(secret, "<t>.<body>")>.
// The secret is the raw string, not decoded from its whsec_ form.
func signWebhook(secret, body string, t int64) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(strconv.FormatInt(t, 10) + "." + body))
	return fmt.Sprintf("t=%d,v1=%s", t, hex.EncodeToString(m.Sum(nil)))
}

// webhookBody is the body in the key order the worker sends: id, event, site_id, tags, at.
type webhookBody struct {
	ID     string   `json:"id"`
	Event  string   `json:"event"`
	SiteID string   `json:"site_id"`
	Tags   []string `json:"tags"`
	At     string   `json:"at"`
}

func (a *app) webhookSend(cmd *cobra.Command, _ []string) error {
	dirFlag, _ := cmd.Flags().GetString("dir")
	urlFlag, _ := cmd.Flags().GetString("url")
	tagsFlag, _ := cmd.Flags().GetString("tags")
	dir, err := filepath.Abs(dirFlag)
	if err != nil {
		return err
	}
	env := loadSiteEnv(dir, a.d.Getenv)
	secret := env.get("LAUDRO_WEBHOOK_SECRET")
	if secret == "" {
		if !isSiteFolder(dir) {
			return &cliError{exit: exitcode.Usage, code: "not_a_site", msg: "LAUDRO_WEBHOOK_SECRET is not set, and " + dir + " is not a site folder (no .env.local, .env or package.json). cd into the site folder, or pass --dir <path>."}
		}
		return usagef("LAUDRO_WEBHOOK_SECRET is not set (read .env.local, then .env in %s; the shell environment also works). Locally any value works (for example LAUDRO_WEBHOOK_SECRET=local-test). In production, use the site's signing secret: in the developer site, open the restaurant, then Sites, then Create secret (Replace secret if one is set).", dir)
	}
	target := strings.TrimSpace(urlFlag)
	if target == "" {
		target = webhookDefaultURL
		if s := strings.TrimRight(env.get("SITE_URL"), "/"); s != "" {
			if su, perr := url.Parse(s); perr == nil && (su.Scheme == "http" || su.Scheme == "https") && isLoopbackHost(su.Hostname()) {
				target = s + webhookPath
			}
		}
	}
	u, perr := url.Parse(target)
	if perr != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return usagef("the webhook url must be an http or https url")
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = webhookPath
		target = u.String()
	}
	if !isLoopbackHost(u.Hostname()) {
		fmt.Fprintf(a.stderr, "sending to a non-local site: %s\n", u.Hostname())
	}

	tags := append([]string(nil), webhookDefaultTags...)
	if strings.TrimSpace(tagsFlag) != "" {
		set := map[string]bool{}
		tags = tags[:0]
		for _, t := range strings.Split(tagsFlag, ",") {
			t = strings.TrimSpace(t)
			if t == "" {
				continue
			}
			if !webhookTagRe.MatchString(t) {
				return usagef("invalid cache tag %q: use rb:<name> or laudro:<name>, e.g. rb:menus or rb:pages:meist", t)
			}
			if !webhookKnownTag(t) {
				hint := ""
				if m := webhookSuggest(t); m != "" {
					hint = " (did you mean " + m + "?)"
				}
				fmt.Fprintf(a.stderr, "laudro: warning: %s is not a known cache tag (booking, hours, lunch, menus, packages, pages, site, pages:<key>); sending it anyway%s\n", t, hint)
			}
			t = "rb:" + t[strings.Index(t, ":")+1:]
			if !set[t] {
				set[t] = true
				tags = append(tags, t)
			}
		}
		sort.Strings(tags)
	}

	now := time.Now()
	if a.d.Now != nil {
		now = a.d.Now()
	}
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return err
	}
	siteID := env.get("LAUDRO_SITE_ID")
	if siteID == "" {
		siteID = "00000000-0000-4000-8000-000000000000" // a valid uuid; the site only checks it when its own site id is set
	}
	body, err := json.Marshal(webhookBody{
		ID:     "evt_" + hex.EncodeToString(raw[:]),
		Event:  "content.updated",
		SiteID: siteID,
		Tags:   tags,
		At:     now.UTC().Format("2006-01-02T15:04:05.000Z"),
	})
	if err != nil {
		return err
	}
	sig := signWebhook(secret, string(body), now.Unix())

	req, err := http.NewRequestWithContext(cmd.Context(), http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return usagef("the webhook url is not valid")
	}
	req.Header.Set("content-type", "application/json")
	req.Header.Set("user-agent", "laudro-webhook/1")
	req.Header.Set("laudro-signature", sig)
	req.Header.Set("rb-signature", sig)

	client := http.Client{Timeout: webhookTimeout}
	if a.d.HTTP != nil {
		client = *a.d.HTTP
		client.Timeout = webhookTimeout
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return &cliError{exit: exitcode.Failed, code: "request_failed", msg: "could not reach " + target + ": is the site running? (" + redactErr(err, secret) + ")"}
	}
	defer resp.Body.Close()
	rb, _ := io.ReadAll(io.LimitReader(resp.Body, webhookBodyMax+1))
	text := strings.TrimSpace(string(rb))
	complete := len(rb) <= webhookBodyMax
	isJSON := complete && json.Valid([]byte(text))
	if !complete {
		text = strings.TrimSpace(string(rb[:webhookBodyMax])) + "..."
	}
	var bodyOut any = text
	if isJSON {
		bodyOut = json.RawMessage(text)
	}
	ok := resp.StatusCode >= 200 && resp.StatusCode < 300
	isHTML := looksLikeHTML(resp.Header.Get("content-type"), text)
	isRedirect := resp.StatusCode >= 300 && resp.StatusCode < 400

	secretSource := env.source("LAUDRO_WEBHOOK_SECRET")
	if a.asJSON(cmd) {
		out := map[string]any{"url": target, "status": resp.StatusCode, "tags": tags, "body": bodyOut}
		if resp.StatusCode == http.StatusUnauthorized {
			out["secret_source"] = secretSource
		}
		if err := a.printJSON(out); err != nil {
			return err
		}
	} else {
		fmt.Fprintf(a.stdout, "POST %s\nstatus: %d\ntags: %s\n", target, resp.StatusCode, strings.Join(tags, ","))
		if isHTML {
			if ok {
				fmt.Fprintf(a.stderr, "laudro: the site answered %d with an HTML page, not the webhook route. Nothing was revalidated. Check the URL: the template route is %s.\n", resp.StatusCode, webhookPath)
			} else if !isRedirect {
				fmt.Fprintf(a.stderr, "laudro: the site answered %d with an HTML page, not the webhook route. Check the URL: the template route is %s.\n", resp.StatusCode, webhookPath)
			}
		} else if text != "" {
			fmt.Fprintf(a.stdout, "%s\n", text)
		}
	}
	if !ok || isHTML {
		if !a.asJSON(cmd) && !ok {
			if resp.StatusCode >= 300 && resp.StatusCode < 400 {
				fmt.Fprintf(a.stderr, "laudro: the site answered %d, a redirect (redirects are not followed, like the real worker). Use the final url with --url.\n", resp.StatusCode)
			} else if !isHTML {
				fmt.Fprintf(a.stderr, "laudro: the site answered %d\n", resp.StatusCode)
				if resp.StatusCode == http.StatusUnauthorized {
					note := ""
					if secretSource == "shell" {
						note = " (a value in your shell wins over .env.local)"
					}
					fmt.Fprintf(a.stderr, "laudro: signed with LAUDRO_WEBHOOK_SECRET from %s%s; the site uses a different secret, or the site server still uses the old one (restart it after you change .env.local)\n", secretSource, note)
				}
			}
		}
		return &reportedError{}
	}
	return nil
}

func redactErr(err error, secret string) string {
	return strings.ReplaceAll(err.Error(), secret, "***")
}
