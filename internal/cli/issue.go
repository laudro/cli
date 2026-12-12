package cli

import (
	"fmt"
	"net/url"
	"runtime"
	"strings"

	"github.com/spf13/cobra"

	"github.com/laudro/cli/internal/version"
)

// issueURL is where a new issue about the CLI is opened.
const issueURL = "https://github.com/laudro/cli/issues/new"

func (a *app) issueCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "issue",
		Short: "Open a bug report for the CLI with your version and system filled in",
		Long: "Open a new GitHub issue for the laudro CLI in the browser. The CLI version, the OS and the\n" +
			"architecture are filled in. Nothing else is sent: no token, no API url, no site data.\n" +
			"The issue is public: do not paste a secret, an email or a phone number into it.",
		Args: noArgs,
		RunE: a.issue,
	}
	c.Flags().String("title", "", "the issue title")
	c.Flags().Bool("no-browser", false, "do not open the browser; print the address only")
	return c
}

func (a *app) issue(cmd *cobra.Command, _ []string) error {
	title, _ := cmd.Flags().GetString("title")
	noBrowser, _ := cmd.Flags().GetBool("no-browser")
	body := strings.Join([]string{
		"**What did you run?**", "", "```sh", "laudro ...", "```", "",
		"**What happened?**", "", "",
		"**What did you expect?**", "", "",
		"---",
		fmt.Sprintf("laudro %s (%s, %s), %s/%s, %s", a.d.CurrentVersion, version.Commit, version.Date, a.d.GOOS, a.d.GOARCH, runtime.Version()),
	}, "\n")
	q := url.Values{}
	q.Set("title", strings.TrimSpace(title))
	q.Set("body", body)
	u := issueURL + "?" + q.Encode()
	if a.asJSON(cmd) {
		if !noBrowser {
			_ = a.d.OpenBrowser(u)
		}
		return a.printJSON(map[string]string{"url": u})
	}
	if noBrowser {
		fmt.Fprintln(a.stdout, u)
		return nil
	}
	if err := a.d.OpenBrowser(u); err != nil {
		fmt.Fprintln(a.stdout, "Could not open the browser. Open this address:")
		fmt.Fprintln(a.stdout, u)
		return nil
	}
	fmt.Fprintf(a.stdout, "Opened a new issue in the browser: %s\n", issueURL)
	return nil
}
