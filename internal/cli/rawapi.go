package cli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/laudro/cli/internal/exitcode"
	"github.com/laudro/cli/internal/version"
)

func (a *app) apiCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "api <method> <path>",
		Short: "Call any route of the manage API with your token",
		Long: "Call a route of the Laudro manage API with your token and print the answer.\n" +
			"The path is relative to /manage/v1, for example /me or /restaurants/<id>/requests?kind=booking.\n" +
			"The method is GET, POST, PUT, PATCH or DELETE. Every method but GET changes data, so it asks first;\n" +
			"without a terminal (or with --json) it needs --yes. A write gets a new Idempotency-Key.\n" +
			"The answer is printed as the API sends it, so a secret in the answer (POST .../sites) is printed too.",
		Example: "  laudro api GET /me\n" +
			"  laudro api GET /restaurants\n" +
			"  laudro api POST /organisations --data '{\"name\":\"Client Ltd\"}' --yes\n" +
			"  laudro api PATCH /some/route --data @body.json",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 2 {
				return usagef("give a method and a path, for example `laudro api GET /me`")
			}
			return nil
		},
		RunE: a.rawAPI,
	}
	c.Flags().String("data", "", "JSON body: the JSON itself, @file to read a file, or - to read stdin")
	c.Flags().Bool("yes", false, "send a write without asking")
	return c
}

var rawAPIMethods = map[string]bool{"GET": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true}

// rawAPIPath checks a path given to `laudro api` and returns it under /manage/v1, with its query.
// It refuses anything that could send the token to another host or out of /manage/v1.
func rawAPIPath(p string) (path, query string, err error) {
	bad := usagef("the path must start with / and be a route of the manage API, for example /me")
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") || strings.Contains(p, "://") || strings.Contains(p, `\`) {
		return "", "", bad
	}
	u, perr := url.Parse(p)
	if perr != nil || u.Host != "" || u.Scheme != "" || u.Fragment != "" {
		return "", "", bad
	}
	for seg := range strings.SplitSeq(u.Path, "/") {
		if seg == ".." || seg == "." {
			return "", "", bad
		}
	}
	path = strings.TrimPrefix(u.EscapedPath(), "/manage/v1")
	if path == "" {
		path = "/"
	}
	return "/manage/v1" + path, u.RawQuery, nil
}

// rawAPIBody reads --data: JSON, @file or - (stdin). "" is no body.
func (a *app) rawAPIBody(data string) ([]byte, error) {
	var b []byte
	switch {
	case data == "":
		return nil, nil
	case data == "-":
		var err error
		if b, err = io.ReadAll(a.d.Stdin); err != nil {
			return nil, err
		}
	case strings.HasPrefix(data, "@"):
		var err error
		if b, err = os.ReadFile(data[1:]); err != nil {
			return nil, usagef("cannot read %s: %v", data[1:], err)
		}
	default:
		b = []byte(data)
	}
	b = bytes.TrimSpace(b)
	if !json.Valid(b) {
		return nil, usagef("--data is not valid JSON")
	}
	return b, nil
}

func (a *app) rawAPI(cmd *cobra.Command, args []string) error {
	method := strings.ToUpper(strings.TrimSpace(args[0]))
	if !rawAPIMethods[method] {
		return usagef("the method must be GET, POST, PUT, PATCH or DELETE, not %q", args[0])
	}
	path, query, err := rawAPIPath(strings.TrimSpace(args[1]))
	if err != nil {
		return err
	}
	data, _ := cmd.Flags().GetString("data")
	if method == "GET" && data != "" {
		return usagef("a GET has no body: drop --data")
	}
	body, err := a.rawAPIBody(data)
	if err != nil {
		return err
	}
	tok, _, err := a.token(cmd)
	if err != nil {
		return err
	}
	a.apiBase = a.apiURL(cmd)
	if yes, _ := cmd.Flags().GetBool("yes"); method != "GET" && !yes {
		if a.asJSON(cmd) || !a.d.StdinIsTerminal() || data == "-" {
			return usagef("%s changes data and cannot ask here: pass --yes to send it", method)
		}
		fmt.Fprintf(a.stderr, "Send %s %s to %s? [y/N] ", method, path, a.apiBase)
		line, _ := bufio.NewReader(a.d.Stdin).ReadString('\n')
		if ans := strings.ToLower(strings.TrimSpace(line)); ans != "y" && ans != "yes" {
			return &cliError{exit: exitcode.Failed, code: "cancelled", msg: "not sent"}
		}
	}

	target := a.apiBase + path
	if query != "" {
		target += "?" + query
	}
	var rdr io.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(cmd.Context(), method, target, rdr)
	if err != nil {
		return usagef("bad path: %v", err)
	}
	req.Header.Set("User-Agent", "laudro-cli/"+version.Version)
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if method != "GET" {
		req.Header.Set("Idempotency-Key", uuid.NewString())
	}
	res, err := retryDoer{app: a}.Do(req)
	if err != nil {
		return failed(err)
	}
	defer res.Body.Close()
	out, err := io.ReadAll(res.Body)
	if err != nil {
		return failed(err)
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return a.apiError(res.StatusCode, res.Header, out)
	}
	out = bytes.TrimSpace(out)
	switch {
	case len(out) == 0 && a.asJSON(cmd):
		_, err = fmt.Fprintln(a.stdout, "null")
	case len(out) == 0:
		_, err = fmt.Fprintf(a.stderr, "%d, no content\n", res.StatusCode)
	case !json.Valid(out):
		if a.asJSON(cmd) {
			return a.printJSON(string(out))
		}
		_, err = fmt.Fprintf(a.stdout, "%s\n", out)
	case a.asJSON(cmd):
		_, err = fmt.Fprintf(a.stdout, "%s\n", out)
	default:
		var buf bytes.Buffer
		if json.Indent(&buf, out, "", "  ") != nil {
			buf.Reset()
			buf.Write(out)
		}
		_, err = fmt.Fprintf(a.stdout, "%s\n", buf.Bytes())
	}
	return err
}
