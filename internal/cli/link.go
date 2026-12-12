package cli

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/laudro/cli/internal/api"
	"github.com/laudro/cli/internal/exitcode"
)

func (a *app) linkCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "link",
		Short: "Connect a site folder to a resto: make a site and write its secret to .env.local",
		Long: "Connect a site folder to a resto, for example a site you cloned on a new computer.\n" +
			"It makes a new site for the resto and writes LAUDRO_RESTO_ID, LAUDRO_SITE_ID and\n" +
			"LAUDRO_SITE_SECRET to .env.local (mode 0600). The secret is never printed.\n" +
			"Other lines of .env.local stay. LAUDRO_API_URL, SITE_URL and LAUDRO_WEBHOOK_SECRET are added when missing.\n" +
			"When the folder is already linked to the resto, nothing changes.\n" +
			"After it, commands that run in the folder (lang, requests, demo, site) use this resto.",
		Args: noArgs,
		RunE: a.link,
	}
	c.Flags().String("resto", "", "resto id (asks at a terminal when not given)")
	c.Flags().String("dir", ".", "the site folder")
	return c
}

// linkOut is `link --json`.
type linkOut struct {
	Dir          string    `json:"dir"`
	RestaurantID uuid.UUID `json:"restaurantId"`
	SiteID       string    `json:"siteId"`
	Created      bool      `json:"created"`
}

func (a *app) link(cmd *cobra.Command, _ []string) error {
	dirFlag, _ := cmd.Flags().GetString("dir")
	dir, err := filepath.Abs(dirFlag)
	if err != nil {
		return err
	}
	if st, serr := os.Stat(dir); serr != nil || !st.IsDir() {
		return &cliError{exit: exitcode.Failed, code: "no_folder", msg: dir + " is not a folder"}
	}
	// Not from .env.local: that is the link this command changes.
	rest, err := a.resto(cmd, restoLookup{})
	if err != nil {
		return err
	}
	restos, err := a.listRestos(cmd)
	if err != nil {
		return err
	}
	var r *api.ManageRestaurant
	for i := range restos {
		if restos[i].Id == rest {
			r = &restos[i]
		}
	}
	if r == nil {
		return &cliError{exit: exitcode.Failed, code: "not_found", msg: "no resto " + rest.String() + " in your orgs: run `laudro resto list` to see your restos"}
	}

	envPath := filepath.Join(dir, ".env.local")
	old, err := os.ReadFile(envPath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	cur := parseDotenv(string(old))
	if cur["LAUDRO_RESTO_ID"] == rest.String() && cur["LAUDRO_SITE_ID"] != "" && cur["LAUDRO_SITE_SECRET"] != "" && !strings.HasPrefix(cur["LAUDRO_SITE_SECRET"], "REPLACE_ME") {
		if a.asJSON(cmd) {
			return a.printJSON(linkOut{Dir: dir, RestaurantID: rest, SiteID: cur["LAUDRO_SITE_ID"], Created: false})
		}
		fmt.Fprintf(a.stdout, "%s is already linked to resto %s (%s), site %s. Nothing changed.\n", dir, safeCell(r.Name), rest, cur["LAUDRO_SITE_ID"])
		return nil
	}

	var managePath *string
	if isSiteKitSite(dir) {
		p := defaultManagePath
		managePath = &p
	}
	site, err := a.createSite(cmd, rest, nil, managePath)
	if err != nil {
		return err
	}
	whSecret := make([]byte, 16)
	if _, err := rand.Read(whSecret); err != nil {
		return err
	}
	text := string(old)
	if len(old) == 0 {
		text = "# Written by `laudro link`. Never commit this file.\n"
	}
	text = setEnv(text, "LAUDRO_RESTO_ID", rest.String(), true)
	text = setEnv(text, "LAUDRO_SITE_ID", site.Site.Id.String(), true)
	text = setEnv(text, "LAUDRO_SITE_SECRET", *site.Secret, true)
	text = setEnv(text, "LAUDRO_API_URL", a.apiURL(cmd)+"/v1", false)
	text = setEnv(text, "SITE_URL", defaultSiteURL, false)
	text = setEnv(text, "LAUDRO_WEBHOOK_SECRET", "local-"+hex.EncodeToString(whSecret), false)
	if err := os.WriteFile(envPath, []byte(text), 0o600); err != nil {
		return &cliError{exit: exitcode.Failed, code: "write_failed", msg: fmt.Sprintf("could not write %s (site %s was created and its secret is lost; run `laudro link` again): %v", envPath, site.Site.Id, err)}
	}
	if err := os.Chmod(envPath, 0o600); err != nil {
		return err
	}

	if a.asJSON(cmd) {
		return a.printJSON(linkOut{Dir: dir, RestaurantID: rest, SiteID: site.Site.Id.String(), Created: true})
	}
	fmt.Fprintf(a.stdout, "Linked %s to resto %s (%s).\n", dir, safeCell(r.Name), rest)
	fmt.Fprintf(a.stdout, "Made site %s. Its secret is saved in .env.local (not shown here).\n", site.Site.Id)
	if old := cur["LAUDRO_SITE_ID"]; old != "" && old != site.Site.Id.String() {
		fmt.Fprintf(a.stdout, "The old site %s still exists. Its secret no longer is in .env.local.\n", old)
	}
	fmt.Fprintln(a.stdout, "Next: laudro doctor")
	return nil
}

// setEnv sets name=value in the text of a dotenv file. A line that sets name is replaced in place;
// without one, the line is added at the end. With overwrite false, a name that already has a value
// (not a REPLACE_ME placeholder) is kept.
func setEnv(text, name, value string, overwrite bool) string {
	cur := parseDotenv(text)[name]
	if !overwrite && cur != "" && !strings.HasPrefix(cur, "REPLACE_ME") {
		return text
	}
	line := name + "=" + value
	re := regexp.MustCompile(`(?m)^[ \t]*(?:export[ \t]+)?` + regexp.QuoteMeta(name) + `[ \t]*=.*$`)
	if re.MatchString(text) {
		done := false
		return re.ReplaceAllStringFunc(text, func(string) string {
			if done {
				return "" // a second line for the same name would win in dotenv: drop it
			}
			done = true
			return line
		})
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return text + line + "\n"
}
