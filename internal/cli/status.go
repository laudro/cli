package cli

import (
	"fmt"
	"os"
	"path/filepath"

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
	Version       string            `json:"version"`
	OS            string            `json:"os"`
	Arch          string            `json:"arch"`
	APIURL        string            `json:"apiUrl"`
	Auth          string            `json:"auth"`
	TokenSource   string            `json:"tokenSource"`
	UserID        string            `json:"userId"`
	Dir           string            `json:"dir"`
	SiteFolder    bool              `json:"siteFolder"`
	RestoID       string            `json:"restoId"`
	RestoSource   string            `json:"restoSource"`
	SiteID        string            `json:"siteId"`
	SiteSecretSet bool              `json:"siteSecretSet"`
	Booking       []locationBooking `json:"booking"`
	Next          string            `json:"next"`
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
	s.Booking = []locationBooking{}
	if s.SiteFolder && s.SiteSecretSet {
		// Best effort: status always exits 0, so a failed read just shows no booking row.
		if base, secret := a.siteBase(dir); base != "" {
			if m, merr := a.bookingModes(cmd.Context(), base, secret); merr == nil {
				s.Booking = m
			}
		}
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

	o := a.out
	row := func(label, value string) {
		// Pad before coloring: escape codes have no width on screen.
		fmt.Fprintf(a.stdout, "%s  %s\n", o.dim(fmt.Sprintf("%-9s", label)), value)
	}
	row("CLI", o.brand("laudro")+" "+s.Version+o.dim(" ("+s.OS+"/"+s.Arch+")"))
	row("API", s.APIURL)
	switch s.Auth {
	case "signedIn":
		row("Signed in", o.ok("yes")+", developer "+s.UserID+o.dim(" ("+s.TokenSource+")"))
	case "notSignedIn":
		row("Signed in", o.warn("no")+": run "+o.cmd("laudro auth login")+" (or set LAUDRO_TOKEN)")
	case "tokenRefused":
		row("Signed in", o.fail("no")+": the API refused the "+s.TokenSource+". Run "+o.cmd("laudro auth login"))
	default:
		row("Signed in", o.warn("unknown")+": the API was not reached")
	}
	row("Folder", s.Dir)
	if !s.SiteFolder {
		row("", o.warn("not a site folder")+o.dim(" (no .env.local, .env or package.json)"))
	} else {
		row("Resto", a.linked(s.RestoID, s.RestoSource))
		row("Site", a.linked(s.SiteID, env.source("LAUDRO_SITE_ID")))
		secret := o.fail("missing")
		if s.SiteSecretSet {
			secret = o.ok("set") + o.dim(" ("+env.source("LAUDRO_SITE_SECRET")+")")
		}
		row("Secret", secret)
	}
	for i, m := range s.Booking {
		label := ""
		if i == 0 {
			label = "Booking"
		}
		row(label, m.LocationID+o.dim(": ")+m.text())
	}
	fmt.Fprintln(a.stdout)
	a.next(s.Next, "")
	return nil
}

// linked is "<value> (<source>)", or a warning that the folder is not linked.
func (a *app) linked(v, src string) string {
	if v == "" {
		return a.out.warn("not linked") + ": run " + a.out.cmd("laudro link")
	}
	if src == "shell" {
		src = "shell environment"
	}
	return v + a.out.dim(" ("+src+")")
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
