package cli

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/laudro/cli/internal/api"
	"github.com/laudro/cli/internal/exitcode"
)

// demoFlipTags are the cache tags a sold-out change refreshes: the menus.
var demoFlipTags = []string{"rb:menus"}

func (a *app) demoFlipCmd() *cobra.Command {
	flip := &cobra.Command{
		Use:   "flip",
		Short: "Mark the first dish of a demo resto sold out (or on sale again) and refresh your local site",
		Long: "Mark the first dish of the main menu of a demo resto sold out until the end of today, or on sale again when it is sold out.\n" +
			"Then send a signed rb:menus webhook to your local site (as `laudro webhook send` does), so the menu page shows the change.\n" +
			"Only a demo resto can be changed. Run it in the site folder: it needs LAUDRO_WEBHOOK_SECRET.",
		Args: noArgs,
		RunE: a.demoFlip,
	}
	flip.Flags().String("resto", "", "resto id (default $LAUDRO_RESTO_ID, else .env.local in --dir, else asks)")
	flip.Flags().String("dir", ".", "the site folder (reads .env.local, then .env)")
	flip.Flags().String("url", "", "webhook url (default "+webhookDefaultURL+"; $SITE_URL"+webhookPath+" when SITE_URL is a local address)")
	return flip
}

// demoFlipOut is `demo flip --json`.
type demoFlipOut struct {
	RestaurantID uuid.UUID       `json:"restaurantId"`
	Item         demoFlipItem    `json:"item"`
	SoldOut      bool            `json:"soldOut"`
	SoldOutUntil *string         `json:"soldOutUntil"`
	Webhook      demoFlipWebhook `json:"webhook"`
}

type demoFlipItem struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// demoFlipWebhook is the webhook the command sent; status is null when the site was not reached.
type demoFlipWebhook struct {
	URL    string `json:"url"`
	Status *int   `json:"status"`
}

func (a *app) demoFlip(cmd *cobra.Command, _ []string) error {
	dirFlag, _ := cmd.Flags().GetString("dir")
	urlFlag, _ := cmd.Flags().GetString("url")
	// Check the site first: without a secret nothing is changed.
	site, err := a.webhookSiteFor(dirFlag, urlFlag)
	if err != nil {
		return err
	}
	dir, err := filepath.Abs(dirFlag)
	if err != nil {
		return err
	}
	rest, err := a.resto(cmd, restoLookup{dir: dir})
	if err != nil {
		return err
	}
	c, err := a.authed(cmd)
	if err != nil {
		return err
	}
	key := uuid.NewString()
	res, err := c.ToggleDemoSoldOutWithResponse(cmd.Context(), rest, &api.ToggleDemoSoldOutParams{IdempotencyKey: &key})
	if err != nil {
		return failed(err)
	}
	if res.JSON200 == nil {
		ce := a.apiError(res.StatusCode(), res.HTTPResponse.Header, res.Body)
		if res.StatusCode() == http.StatusConflict && ce.code == "not_demo" {
			ce.msg = "only a demo resto can be changed with laudro demo flip; a live or paused resto is never changed"
		}
		return ce
	}
	r := res.JSON200
	if !a.asJSON(cmd) {
		if r.SoldOut {
			until := "the end of today"
			if r.SoldOutUntil != nil && *r.SoldOutUntil != "" {
				until = *r.SoldOutUntil
			}
			fmt.Fprintf(a.stdout, "Dish %q is now sold out until %s.\n", r.Item.Name, until)
		} else {
			fmt.Fprintf(a.stdout, "Dish %q is on sale again.\n", r.Item.Name)
		}
	}

	status, reason, err := a.demoFlipRefresh(cmd, site)
	if err != nil {
		return err
	}
	if a.asJSON(cmd) {
		out := demoFlipOut{
			RestaurantID: r.RestaurantId,
			Item:         demoFlipItem{ID: r.Item.Id, Name: r.Item.Name},
			SoldOut:      r.SoldOut,
			SoldOutUntil: r.SoldOutUntil,
			Webhook:      demoFlipWebhook{URL: site.target, Status: status},
		}
		if err := a.printJSON(out); err != nil {
			return err
		}
	}
	if reason != "" {
		return &cliError{exit: exitcode.Failed, code: "site_not_refreshed", msg: "the dish changed, but the site was not refreshed (" + reason + "). Start the site, then run laudro webhook send --tags rb:menus"}
	}
	if !a.asJSON(cmd) {
		fmt.Fprintf(a.stdout, "Sent rb:menus to %s: status %d. Reload the menu page to see the change.\n", site.target, *status)
	}
	return nil
}

// demoFlipRefresh sends the rb:menus webhook. It returns the site's status (nil when the site was
// not reached) and, when the site was not refreshed, why.
func (a *app) demoFlipRefresh(cmd *cobra.Command, site *webhookSite) (*int, string, error) {
	resp, err := a.postWebhook(cmd.Context(), site, demoFlipTags)
	var unreachable *webhookUnreachable
	if errors.As(err, &unreachable) {
		return nil, "could not reach " + site.target + ": " + unreachable.reason, nil
	}
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	rb, _ := io.ReadAll(io.LimitReader(resp.Body, webhookBodyMax))
	status := resp.StatusCode
	switch {
	case status < 200 || status > 299:
		return &status, "the site answered " + strconv.Itoa(status), nil
	case looksLikeHTML(resp.Header.Get("content-type"), strings.TrimSpace(string(rb))):
		return &status, "the site answered " + strconv.Itoa(status) + " with an HTML page, not the webhook route " + webhookPath, nil
	}
	return &status, "", nil
}
