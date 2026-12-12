package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

func (a *app) statusCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "status",
		Short: "Show the CLI, the API, who is signed in and what this folder is linked to",
		Long: "Show the CLI version, the API url, who is signed in and the resto and site of the folder.\n" +
			"It never prints a secret: only whether one is set. It always exits 0; `laudro doctor` checks a site in depth.",
		Args: noArgs,
		RunE: a.overview,
	}
	c.Flags().String("dir", ".", "the site folder")
	return c
}

// statusOut is `status --json`. auth is signedIn, notSignedIn, tokenRefused or apiUnreachable.
type statusOut struct {
	Version       string `json:"version"`
	OS            string `json:"os"`
	Arch          string `json:"arch"`
	APIURL        string `json:"apiUrl"`
	Auth          string `json:"auth"`
	TokenSource   string `json:"tokenSource"`
	UserID        string `json:"userId"`
	Dir           string `json:"dir"`
	SiteFolder    bool   `json:"siteFolder"`
	RestoID       string `json:"restoId"`
	RestoSource   string `json:"restoSource"`
	SiteID        string `json:"siteId"`
	SiteSecretSet bool   `json:"siteSecretSet"`
	Next          string `json:"next"`
}

func (a *app) overview(cmd *cobra.Command, _ []string) error {
	dirFlag, _ := cmd.Flags().GetString("dir")
	dir, err := filepath.Abs(dirFlag)
	if err != nil {
		return err
	}
	s := statusOut{Version: a.d.CurrentVersion, OS: a.d.GOOS, Arch: a.d.GOARCH, APIURL: a.apiURL(cmd), Dir: dir}
	s.Auth, s.TokenSource, s.UserID = a.whoAmI(cmd)
	var env siteEnv
	if st, serr := os.Stat(dir); serr == nil && st.IsDir() && isSiteFolder(dir) {
		s.SiteFolder = true
		env = loadSiteEnv(dir, a.d.Getenv)
		s.RestoID, s.RestoSource = env.get("LAUDRO_RESTO_ID"), env.source("LAUDRO_RESTO_ID")
		s.SiteID = env.get("LAUDRO_SITE_ID")
		s.SiteSecretSet = env.get("LAUDRO_SITE_SECRET") != ""
	}
	switch {
	case s.Auth == "notSignedIn" || s.Auth == "tokenRefused":
		s.Next = "laudro auth login"
	case !s.SiteFolder:
		s.Next = "laudro init my-site"
	case s.RestoID == "" || s.SiteID == "" || !s.SiteSecretSet:
		s.Next = "laudro link"
	default:
		s.Next = "laudro doctor"
	}
	if a.asJSON(cmd) {
		return a.printJSON(s)
	}

	w := tabwriter.NewWriter(a.stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintf(w, "CLI\tlaudro %s (%s/%s)\n", s.Version, s.OS, s.Arch)
	fmt.Fprintf(w, "API\t%s\n", s.APIURL)
	switch s.Auth {
	case "signedIn":
		fmt.Fprintf(w, "Signed in\tdeveloper %s (%s)\n", s.UserID, s.TokenSource)
	case "notSignedIn":
		fmt.Fprintln(w, "Signed in\tno: run `laudro auth login` (or set LAUDRO_TOKEN)")
	case "tokenRefused":
		fmt.Fprintf(w, "Signed in\tno: the API refused the %s. Run `laudro auth login`\n", s.TokenSource)
	default:
		fmt.Fprintln(w, "Signed in\tunknown: the API was not reached")
	}
	fmt.Fprintf(w, "Folder\t%s\n", s.Dir)
	if !s.SiteFolder {
		fmt.Fprintln(w, "\tnot a site folder (no .env.local, .env or package.json)")
	} else {
		fmt.Fprintf(w, "Resto\t%s\n", orNotLinked(s.RestoID, s.RestoSource))
		fmt.Fprintf(w, "Site\t%s\n", orNotLinked(s.SiteID, env.source("LAUDRO_SITE_ID")))
		secret := "missing"
		if s.SiteSecretSet {
			secret = "set (" + env.source("LAUDRO_SITE_SECRET") + ")"
		}
		fmt.Fprintf(w, "Secret\t%s\n", secret)
	}
	if err := w.Flush(); err != nil {
		return err
	}
	fmt.Fprintf(a.stdout, "Next: %s\n", s.Next)
	return nil
}

// orNotLinked is "<value> (<source>)", or "not linked" when value is "".
func orNotLinked(v, src string) string {
	if v == "" {
		return "not linked: run `laudro link`"
	}
	if src == "shell" {
		src = "shell environment"
	}
	return v + " (" + src + ")"
}

// whoAmI asks the API who the token belongs to. It returns the auth state, where the token came
// from ("stored token" or "LAUDRO_TOKEN") and the developer id.
func (a *app) whoAmI(cmd *cobra.Command) (state, source, userID string) {
	tok, fromEnv, err := a.token(cmd)
	if err != nil {
		return "notSignedIn", "", ""
	}
	source = "stored token"
	if fromEnv {
		source = "LAUDRO_TOKEN"
	}
	c, err := a.client(cmd, tok)
	if err != nil {
		return "apiUnreachable", source, ""
	}
	res, err := c.GetMeWithResponse(cmd.Context())
	if err != nil {
		return "apiUnreachable", source, ""
	}
	switch {
	case res.JSON200 != nil:
		return "signedIn", source, res.JSON200.UserId.String()
	case res.StatusCode() == 401 || res.StatusCode() == 403:
		return "tokenRefused", source, ""
	default:
		return "apiUnreachable", source, ""
	}
}
