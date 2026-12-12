package cli

import (
	"bufio"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"unicode"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/laudro/cli/internal/api"
	"github.com/laudro/cli/internal/exitcode"
)

func parseUUID(flag, v string) (uuid.UUID, error) {
	id, err := uuid.Parse(strings.TrimSpace(v))
	if err != nil {
		return uuid.Nil, usagef("--%s must be an id like 3f2b8c1e-0000-4000-8000-000000000000", flag)
	}
	return id, nil
}

func requireResto(cmd *cobra.Command) (uuid.UUID, error) {
	v, _ := cmd.Flags().GetString("resto")
	if strings.TrimSpace(v) == "" {
		return uuid.Nil, usagef("--resto is required: run `laudro resto list` to see your restos")
	}
	return parseUUID("resto", v)
}

func (a *app) orgCmd() *cobra.Command {
	c := &cobra.Command{Use: "org", Short: "List and create your orgs", RunE: group}
	list := &cobra.Command{Use: "list", Short: "List the orgs you have a role in", Args: noArgs, RunE: a.orgList}
	create := &cobra.Command{Use: "create", Short: "Create an org", Args: noArgs, RunE: a.orgCreate}
	create.Flags().String("name", "", "org name")
	c.AddCommand(list, create)
	return c
}

func (a *app) orgCreate(cmd *cobra.Command, _ []string) error {
	name, _ := cmd.Flags().GetString("name")
	name = strings.TrimSpace(name)
	if name == "" {
		return usagef("Give the org a name: laudro org create --name \"Client name\"")
	}
	c, err := a.authed(cmd)
	if err != nil {
		return err
	}
	// Only the slug is unique, so note afterwards when an org with this name already existed. A failed list skips the note.
	var same []string
	if lr, lerr := c.ListOrganisationsWithResponse(cmd.Context()); lerr == nil && lr.JSON200 != nil {
		for _, o := range lr.JSON200.Organisations {
			if strings.EqualFold(strings.TrimSpace(o.Name), name) {
				same = append(same, o.Id.String())
			}
		}
	}
	key := uuid.NewString()
	res, err := c.CreateOrganisationWithResponse(cmd.Context(), &api.CreateOrganisationParams{IdempotencyKey: key}, api.CreateOrganisationJSONRequestBody{Name: name})
	if err != nil {
		return failed(err)
	}
	if res.JSON201 == nil {
		return a.apiError(res.StatusCode(), res.HTTPResponse.Header, res.Body)
	}
	o := res.JSON201.Organisation
	if len(same) > 3 {
		fmt.Fprintf(a.stderr, "Note: %d other orgs are named \"%s\". laudro org list shows them.\n", len(same), name)
	} else if len(same) > 0 {
		fmt.Fprintf(a.stderr, "Note: you now have %d orgs named \"%s\": %s (old) and %s (new). laudro org list shows them. To use the old one instead: laudro resto create --demo --name \"Demo\" --org %s\n", len(same)+1, name, strings.Join(same, ", "), o.Id, same[0])
	}
	if a.asJSON(cmd) {
		return a.printJSON(o)
	}
	fmt.Fprintf(a.stdout, "Org %s made. ID %s.\nNext: laudro resto create --demo --name \"Demo\" --org %s\n", o.Name, o.Id, o.Id)
	return nil
}

func (a *app) orgList(cmd *cobra.Command, _ []string) error {
	c, err := a.authed(cmd)
	if err != nil {
		return err
	}
	res, err := c.ListOrganisationsWithResponse(cmd.Context())
	if err != nil {
		return failed(err)
	}
	if res.JSON200 == nil {
		return a.apiError(res.StatusCode(), res.HTTPResponse.Header, res.Body)
	}
	os := res.JSON200.Organisations
	if os == nil {
		os = []api.ManageOrganisation{}
	}
	if a.asJSON(cmd) {
		return a.printJSON(os)
	}
	if len(os) == 0 {
		fmt.Fprintln(a.stdout, "No orgs yet. `laudro org create --name \"Client name\"` makes one.")
		return nil
	}
	w := tabwriter.NewWriter(a.stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tNAME\tROLE")
	for _, o := range os {
		fmt.Fprintf(w, "%s\t%s\t%s\n", o.Id, o.Name, o.Role)
	}
	return w.Flush()
}

// restoCmd is the resto group. restaurantsCmd is the same group under its old name, hidden, so
// scripts written for CLI v0.1.0 keep working.
func (a *app) restoCmd() *cobra.Command { return a.restoGroup("resto", false) }

func (a *app) restaurantsCmd() *cobra.Command { return a.restoGroup("restaurants", true) }

func (a *app) restoGroup(use string, hidden bool) *cobra.Command {
	c := &cobra.Command{Use: use, Short: "List and create restos", RunE: group, Hidden: hidden}
	list := &cobra.Command{Use: "list", Short: "List your restos", Args: noArgs, RunE: a.restaurantsList}
	create := &cobra.Command{Use: "create", Short: "Create a demo resto", Args: noArgs, RunE: a.restaurantsCreate}
	create.Flags().Bool("demo", false, "make a demo resto (required)")
	create.Flags().String("name", "", "resto name")
	create.Flags().String("lang", "", "language of the content you write, for example en, et or fi (default en)")
	create.Flags().String("org", "", "add the resto to this org (id: see \"laudro org list\"); without it a new org is made")
	del := &cobra.Command{
		Use:   "delete <id>",
		Short: "Delete a demo resto",
		Long:  "Delete a demo resto and everything in it. Only a demo resto can be deleted. A live or paused resto cannot be deleted from the CLI or the developer site.\nWithout --yes it asks first; without a terminal it needs --yes.",
		Args:  cobra.ExactArgs(1),
		RunE:  a.restaurantsDelete,
	}
	del.Flags().Bool("yes", false, "do not ask for confirmation")
	c.AddCommand(list, create, del)
	return c
}

func (a *app) restaurantsDelete(cmd *cobra.Command, args []string) error {
	id, err := uuid.Parse(strings.TrimSpace(args[0]))
	if err != nil {
		return usagef("the resto id must look like 3f2b8c1e-0000-4000-8000-000000000000: run `laudro resto list` to see your restos")
	}
	if yes, _ := cmd.Flags().GetBool("yes"); !yes {
		if !a.d.StdinIsTerminal() {
			return usagef("resto delete asks for confirmation and there is no terminal: pass --yes to delete %s", id)
		}
		fmt.Fprintf(a.stderr, "Delete demo resto %s? This cannot be undone. [y/N] ", id)
		line, _ := bufio.NewReader(a.d.Stdin).ReadString('\n')
		if ans := strings.ToLower(strings.TrimSpace(line)); ans != "y" && ans != "yes" {
			return &cliError{exit: exitcode.Failed, code: "cancelled", msg: "not deleted"}
		}
	}
	c, err := a.authed(cmd)
	if err != nil {
		return err
	}
	res, err := c.DeleteRestaurantWithResponse(cmd.Context(), id)
	if err != nil {
		return failed(err)
	}
	if res.StatusCode() != 204 {
		ce := a.apiError(res.StatusCode(), res.HTTPResponse.Header, res.Body)
		switch ce.code {
		case "not_found":
			ce.msg = "no resto " + id.String() + " to delete: run `laudro resto list` to see your restos"
		case "not_demo":
			ce.msg = "only a demo resto can be deleted; a live or paused resto cannot be deleted from the CLI or the developer site"
		}
		return ce
	}
	if a.asJSON(cmd) {
		return a.printJSON(map[string]any{"id": id, "deleted": true})
	}
	fmt.Fprintf(a.stdout, "Deleted demo resto %s\n", id)
	return nil
}

func (a *app) restaurantsList(cmd *cobra.Command, _ []string) error {
	c, err := a.authed(cmd)
	if err != nil {
		return err
	}
	res, err := c.ListRestaurantsWithResponse(cmd.Context())
	if err != nil {
		return failed(err)
	}
	if res.JSON200 == nil {
		return a.apiError(res.StatusCode(), res.HTTPResponse.Header, res.Body)
	}
	rs := res.JSON200.Restaurants
	if rs == nil {
		rs = []api.ManageRestaurant{}
	}
	if a.asJSON(cmd) {
		return a.printJSON(toRestosOut(rs))
	}
	if len(rs) == 0 {
		fmt.Fprintln(a.stdout, "No restos yet in any of your orgs.\nNext: laudro resto create --org <id> --demo --name \"Demo\" (`laudro org list` shows the ids)")
		return nil
	}
	w := tabwriter.NewWriter(a.stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tNAME\tSTATUS\tDEMO ENDS (UTC)\tSITES")
	for _, r := range rs {
		ends := "-"
		if r.DemoEndsAt != nil {
			ends = fmtTime(*r.DemoEndsAt)
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%d\n", r.Id, r.Name, r.Status, ends, r.SitesCount)
	}
	return w.Flush()
}

func (a *app) restaurantsCreate(cmd *cobra.Command, _ []string) error {
	demo, _ := cmd.Flags().GetBool("demo")
	name, _ := cmd.Flags().GetString("name")
	orgFlag, _ := cmd.Flags().GetString("org")
	if !demo {
		return usagef("add --demo: the CLI can only make demo restos, for example `laudro resto create --demo --name \"Demo\"`")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return usagef("--name is required: add --name \"My resto\"")
	}
	body := api.CreateRestaurantBody{Name: name, Demo: true}
	if v, _ := cmd.Flags().GetString("lang"); strings.TrimSpace(v) != "" {
		l, err := parseLang(v)
		if err != nil {
			return err
		}
		// Both keys, same value: an API before @laudrohq/contracts 0.3.0 reads only default_lang.
		body.DefaultLang, body.DefaultLangSnake = &l, &l
	}
	if strings.TrimSpace(orgFlag) != "" {
		org, err := parseUUID("org", orgFlag)
		if err != nil {
			return err
		}
		body.OrganisationId = &org
	}
	c, err := a.authed(cmd)
	if err != nil {
		return err
	}
	key := uuid.NewString()
	res, err := c.CreateRestaurantWithResponse(cmd.Context(), &api.CreateRestaurantParams{IdempotencyKey: key}, body)
	if err != nil {
		return failed(err)
	}
	if res.JSON201 == nil {
		return a.apiError(res.StatusCode(), res.HTTPResponse.Header, res.Body)
	}
	r := res.JSON201.Restaurant
	if a.asJSON(cmd) {
		return a.printJSON(toRestoOut(r))
	}
	fmt.Fprintf(a.stdout, "Created demo resto %q\nResto ID: %s\nOrg ID: %s\n", r.Name, r.Id, r.OrganisationId)
	if r.DemoEndsAt != nil {
		fmt.Fprintf(a.stdout, "Demo ends: %s\n", fmtTime(*r.DemoEndsAt))
	}
	fmt.Fprintf(a.stdout, "Next: laudro init my-site --resto %s\n", r.Id)
	return nil
}

func (a *app) siteCmd() *cobra.Command { return a.siteGroup("site", false) }

// sitesCmd is the old name of the site group, hidden (CLI v0.1.0 scripts).
func (a *app) sitesCmd() *cobra.Command { return a.siteGroup("sites", true) }

func (a *app) siteGroup(use string, hidden bool) *cobra.Command {
	c := &cobra.Command{Use: use, Short: "Create sites", RunE: group, Hidden: hidden}
	create := &cobra.Command{Use: "create", Short: "Create a site and print its secret once", Args: noArgs, RunE: a.sitesCreate}
	create.Flags().String("resto", "", "resto id (required)")
	create.Flags().String("origin", "", "the site's address, for example https://example.com")
	managePath := &cobra.Command{
		Use:   "manage-path [path]",
		Short: "Set the path of the guest booking page on the site (or --clear it)",
		Long: "Set where your site shows a guest their booking, for example /{lang}/booking/{token}.\n" +
			"Guest messages link to your domain plus this path. {token} is required once; {lang} is optional.\n" +
			"Without a path (or without a domain on the site) guests get the Laudro page.\n" +
			"The site is --site, else LAUDRO_SITE_ID from .env.local.",
		Args: cobra.MaximumNArgs(1),
		RunE: a.siteManagePath,
	}
	managePath.Flags().String("resto", "", "resto id (default $LAUDRO_RESTO_ID, else .env.local)")
	managePath.Flags().String("site", "", "site id (default $LAUDRO_SITE_ID, else .env.local)")
	managePath.Flags().Bool("clear", false, "remove the path")
	c.AddCommand(create, managePath)
	return c
}

// defaultManagePath is the guest page of the site templates. `laudro init` sets it.
const defaultManagePath = "/{lang}/booking/{token}"

// validManagePath is the rule of the API and the DB check: a path with {token} once, {lang}
// optional, no other braces, only URL-safe characters, at most 200 characters.
func validManagePath(p string) bool {
	if len(p) > 200 || !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") {
		return false
	}
	for _, r := range p {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case strings.ContainsRune("._~/{}-", r):
		default:
			return false
		}
	}
	if strings.Count(p, "{token}") != 1 {
		return false
	}
	rest := strings.ReplaceAll(strings.ReplaceAll(p, "{token}", ""), "{lang}", "")
	return !strings.ContainsAny(rest, "{}")
}

func (a *app) siteManagePath(cmd *cobra.Command, args []string) error {
	doClear, _ := cmd.Flags().GetBool("clear")
	if doClear == (len(args) == 1) {
		return usagef("Give a path like %s, or --clear to remove it", defaultManagePath)
	}
	var path *string
	if !doClear {
		p := strings.TrimSpace(args[0])
		if !validManagePath(p) {
			return usagef("the path must start with /, have {token} once, may have {lang}, and use only letters, digits and ._~/-. Example: %s", defaultManagePath)
		}
		path = &p
	}
	rest, err := a.langResto(cmd)
	if err != nil {
		return err
	}
	siteRaw, _ := cmd.Flags().GetString("site")
	if strings.TrimSpace(siteRaw) == "" {
		dir, err := os.Getwd()
		if err != nil {
			return err
		}
		siteRaw = loadSiteEnv(dir, a.d.Getenv).get("LAUDRO_SITE_ID")
	}
	if strings.TrimSpace(siteRaw) == "" {
		return usagef("which site? Pass --site <id>, or set LAUDRO_SITE_ID (`laudro init` writes it to .env.local)")
	}
	site, err := parseUUID("site", siteRaw)
	if err != nil {
		return err
	}
	c, err := a.authed(cmd)
	if err != nil {
		return err
	}
	res, err := c.SetBookingManagePathWithResponse(cmd.Context(), rest, site, api.SetBookingManagePathJSONRequestBody{BookingManagePath: path})
	if err != nil {
		return failed(err)
	}
	if res.JSON200 == nil {
		return a.apiError(res.StatusCode(), res.HTTPResponse.Header, res.Body)
	}
	if a.asJSON(cmd) {
		return a.printJSON(res.JSON200)
	}
	if res.JSON200.BookingManagePath == nil {
		fmt.Fprintf(a.stdout, "Guest booking page path of site %s cleared. Guests get the Laudro page.\n", site)
	} else {
		fmt.Fprintf(a.stdout, "Guest booking page path of site %s is now %s\n", site, *res.JSON200.BookingManagePath)
	}
	return nil
}

func (a *app) sitesCreate(cmd *cobra.Command, _ []string) error {
	rest, err := requireResto(cmd)
	if err != nil {
		return err
	}
	origin, _ := cmd.Flags().GetString("origin")
	domain, err := originDomain(origin)
	if err != nil {
		return err
	}
	out, err := a.createSite(cmd, rest, domain, nil)
	if err != nil {
		return err
	}
	if a.asJSON(cmd) {
		return a.printJSON(map[string]any{
			"siteId": out.Site.Id, "restaurantId": out.Site.RestaurantId, "domain": out.Site.Domain,
			"secret": *out.Secret, "replayed": out.Replayed,
		})
	}
	fmt.Fprintf(a.stdout, "Created site %s\n", out.Site.Id)
	fmt.Fprintf(a.stdout, "Secret (shown once, store it now): %s\n", *out.Secret)
	return nil
}

// originDomain turns --origin into the host the API stores. Empty gives nil.
func originDomain(origin string) (*string, error) {
	if strings.TrimSpace(origin) == "" {
		return nil, nil
	}
	u, err := url.Parse(strings.TrimSpace(origin))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return nil, usagef("--origin must be an address like https://example.com")
	}
	domain := strings.ToLower(u.Hostname())
	return &domain, nil
}

// createSite creates a site with a fresh Idempotency-Key and returns it with its secret set.
// A response without the secret (a replay) is an error: the secret cannot be shown again.
func (a *app) createSite(cmd *cobra.Command, rest uuid.UUID, domain, managePath *string) (*api.CreateSiteResponse, error) {
	c, err := a.authed(cmd)
	if err != nil {
		return nil, err
	}
	key := uuid.NewString()
	res, err := c.CreateSiteWithResponse(cmd.Context(), rest, &api.CreateSiteParams{IdempotencyKey: key}, api.CreateSiteBody{Domain: domain, BookingManagePath: managePath})
	if err != nil {
		return nil, failed(err)
	}
	if res.JSON201 == nil {
		return nil, a.apiError(res.StatusCode(), res.HTTPResponse.Header, res.Body)
	}
	if res.JSON201.Secret == nil {
		return nil, &cliError{exit: exitcode.Failed, code: "secret_unavailable", msg: "this site was already created and its secret was shown before; it cannot be shown again. Run the command again to make a new site"}
	}
	return res.JSON201, nil
}

func (a *app) demoCmd() *cobra.Command {
	c := &cobra.Command{Use: "demo", Short: "Demo resto tools", RunE: group}
	reset := &cobra.Command{Use: "reset", Short: "Delete a demo resto's content and fill it again",
		Long: "Delete the content of a demo resto and fill it again.\n" +
			"It deletes the booking requests, event requests and contact messages (with their messages), menus, lunch offers, opening hours, special days, event packages and pages. It resets the booking settings.\n" +
			"It keeps the restaurant, locations, members, sites and site secrets.\n" +
			"Then it fills the demo content again.\n" +
			"It does not refresh your site's cache.",
		Args: noArgs, RunE: a.demoReset}
	reset.Flags().String("resto", "", "resto id (required)")
	reset.Flags().Bool("yes", false, "confirm: there is no prompt")
	c.AddCommand(reset, a.demoFlipCmd())
	return c
}

func (a *app) demoReset(cmd *cobra.Command, _ []string) error {
	rest, err := requireResto(cmd)
	if err != nil {
		return err
	}
	if yes, _ := cmd.Flags().GetBool("yes"); !yes {
		return usagef("demo reset deletes the content of the resto: pass --yes to confirm")
	}
	c, err := a.authed(cmd)
	if err != nil {
		return err
	}
	key := uuid.NewString()
	res, err := c.ResetDemoWithResponse(cmd.Context(), rest, &api.ResetDemoParams{IdempotencyKey: &key})
	if err != nil {
		return failed(err)
	}
	if res.JSON200 == nil {
		return a.apiError(res.StatusCode(), res.HTTPResponse.Header, res.Body)
	}
	if a.asJSON(cmd) {
		return a.printJSON(map[string]any{"restaurantId": res.JSON200.RestaurantId, "reset": true})
	}
	fmt.Fprintf(a.stdout, "Reset demo resto %s\n", res.JSON200.RestaurantId)
	fmt.Fprintln(a.stdout, "Your site may still show the old data. Run `laudro webhook send` in the site folder to refresh it.")
	return nil
}

func (a *app) requestsCmd() *cobra.Command {
	c := &cobra.Command{Use: "requests", Short: "See what a demo site sent", RunE: group}
	list := &cobra.Command{
		Use:   "list",
		Short: "List the newest bookings, event inquiries and contact messages of a demo resto",
		Long: "List the newest 20 bookings, event inquiries and contact messages of a demo resto.\n" +
			"It shows the guest name and the date, time and size, never a phone number, an email or a message.\n" +
			"CREATED is in UTC. WHEN is the date and time the guest asked for, in the restaurant's local time.",
		Args: noArgs,
		RunE: a.requestsList,
	}
	list.Flags().String("resto", "", "resto id (required)")
	list.Flags().String("kind", "", "only this kind: booking, event or contact")
	c.AddCommand(list)
	return c
}

func (a *app) requestsList(cmd *cobra.Command, _ []string) error {
	rest, err := requireResto(cmd)
	if err != nil {
		return err
	}
	params := &api.ListRequestsParams{}
	if k, _ := cmd.Flags().GetString("kind"); k != "" {
		switch k {
		case "booking", "event", "contact":
			kind := api.ListRequestsParamsKind(k)
			params.Kind = &kind
		default:
			return usagef("--kind must be booking, event or contact")
		}
	}
	c, err := a.authed(cmd)
	if err != nil {
		return err
	}
	res, err := c.ListRequestsWithResponse(cmd.Context(), rest, params)
	if err != nil {
		return failed(err)
	}
	if res.JSON200 == nil {
		return a.apiError(res.StatusCode(), res.HTTPResponse.Header, res.Body)
	}
	rs := res.JSON200.Requests
	if rs == nil {
		rs = []api.ManageRequest{}
	}
	if a.asJSON(cmd) {
		return a.printJSON(rs)
	}
	if len(rs) == 0 {
		fmt.Fprintln(a.stdout, "No requests yet.")
		return nil
	}
	w := tabwriter.NewWriter(a.stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "KIND\tCREATED (UTC)\tSTATUS\tNAME\tWHEN (LOCAL)\tSIZE\tSPAM")
	for _, r := range rs {
		name, when, size, spam := "-", "-", "-", ""
		if r.GuestName != nil && *r.GuestName != "" {
			name = safeCell(*r.GuestName)
		}
		if r.Date != nil {
			when = *r.Date
			if r.Time != nil {
				when += " " + *r.Time
			}
		}
		if r.PartySize != nil {
			size = strconv.Itoa(*r.PartySize)
		}
		if r.Spam {
			spam = "yes"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", safeCell(string(r.Kind)), safeCell(fmtTime(r.CreatedAt)), safeCell(string(r.Status)), name, safeCell(when), size, spam)
	}
	return w.Flush()
}

// safeCell makes free text safe for a terminal table: every control rune (ESC, BEL, tab,
// newline, ...) becomes '?', so a guest name cannot inject escapes or break the rows.
func safeCell(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return '?'
		}
		return r
	}, s)
}
