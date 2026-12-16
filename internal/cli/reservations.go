package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// locationBooking is how a location takes bookings: "instant" (with maxParty), "request", or the
// API mode as is (provider, phone_only).
type locationBooking struct {
	LocationID string `json:"locationId"`
	Mode       string `json:"mode"`
	MaxParty   *int   `json:"maxParty"`
}

// siteBase returns the API url and site secret of a site folder, or "" when one is missing.
func (a *app) siteBase(dir string) (base, secret string) {
	e := loadSiteEnv(dir, a.d.Getenv)
	return strings.TrimRight(e.get("LAUDRO_API_URL"), "/"), e.get("LAUDRO_SITE_SECRET")
}

// bookingModes reads GET /booking with the site secret and gives the mode of every location.
// A location without a reservations object is not offered instant booking.
func (a *app) bookingModes(ctx context.Context, base, secret string) ([]locationBooking, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	status, body, err := a.get(ctx, base+"/booking", secret)
	if err != nil {
		return nil, failed(err)
	}
	if status < 200 || status > 299 {
		return nil, apiErrorFor(status, nil, body, base)
	}
	var b struct {
		Locations []struct {
			LocationID   string `json:"location_id"`
			Mode         string `json:"mode"`
			Reservations *struct {
				Instant  bool `json:"instant"`
				MaxParty *int `json:"max_party"`
			} `json:"reservations"`
		} `json:"locations"`
	}
	if err := json.Unmarshal(body, &b); err != nil {
		return nil, &cliError{exit: 1, code: "bad_answer", msg: "GET /booking did not answer JSON: run `laudro doctor`"}
	}
	out := []locationBooking{}
	for _, l := range b.Locations {
		m := locationBooking{LocationID: l.LocationID, Mode: l.Mode}
		switch {
		case l.Reservations != nil && l.Reservations.Instant:
			m.Mode, m.MaxParty = "instant", l.Reservations.MaxParty
		case l.Mode == "request" || l.Mode == "both":
			m.Mode = "request"
		}
		out = append(out, m)
	}
	return out, nil
}

func (m locationBooking) text() string {
	if m.Mode == "instant" && m.MaxParty != nil {
		return fmt.Sprintf("instant (up to %d guests)", *m.MaxParty)
	}
	return m.Mode
}

func (a *app) reservationsCmd() *cobra.Command {
	c := &cobra.Command{Use: "reservations", Short: "Inspect instant reservations", RunE: group}
	check := &cobra.Command{
		Use:   "check",
		Short: "Check which times an instant booking could use (read-only)",
		Long: "Ask the site API which times a guest could book instantly, for a location, a date and a party size.\n" +
			"It is read-only: it only calls GET /reservations/availability and never books a table.\n" +
			"It sends nothing to guests and never creates a reservation.\n" +
			"It tells you when the location takes requests only, when instant booking is paused or not available now,\n" +
			"and when the party is too large. It reads LAUDRO_API_URL and LAUDRO_SITE_SECRET of the site folder.\n" +
			"Defaults: tomorrow, 2 guests, the main location that books instantly.",
		Example: "  laudro reservations check\n  laudro reservations check --date 2026-12-01 --party 6 --json",
		Args:    noArgs,
		RunE:    a.reservationsCheck,
	}
	check.Flags().String("location", "", "location id (default: the main location that books instantly)")
	check.Flags().String("date", "", "date, YYYY-MM-DD (default: tomorrow)")
	check.Flags().Int("party", 2, "number of guests")
	check.Flags().String("dir", ".", "the site folder")
	c.AddCommand(check)
	return c
}

type reservationTime struct {
	Time  string `json:"time"`
	Start string `json:"start"`
}

// checkOut is `reservations check --json`. reason is empty, requestOnly, instantUnavailable,
// tooLarge or noFreeTimes.
type checkOut struct {
	Bookable        bool              `json:"bookable"`
	Mode            string            `json:"mode"`
	LocationID      string            `json:"locationId"`
	Date            string            `json:"date"`
	PartySize       int               `json:"partySize"`
	Timezone        string            `json:"timezone"`
	Times           []reservationTime `json:"times"`
	DurationMinutes int               `json:"durationMinutes"`
	Reason          string            `json:"reason"`
	Message         string            `json:"message"`
}

var isoDateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func (a *app) reservationsCheck(cmd *cobra.Command, _ []string) error {
	dirFlag, _ := cmd.Flags().GetString("dir")
	dir, err := filepath.Abs(dirFlag)
	if err != nil {
		return err
	}
	loc, _ := cmd.Flags().GetString("location")
	date, _ := cmd.Flags().GetString("date")
	party, _ := cmd.Flags().GetInt("party")
	if date == "" {
		date = a.d.Now().AddDate(0, 0, 1).Format("2006-01-02")
	}
	if _, perr := time.Parse("2006-01-02", date); perr != nil || !isoDateRe.MatchString(date) {
		return usagef("--date must be a day like 2026-12-01")
	}
	if party < 1 || party > 500 {
		return usagef("--party must be 1 to 500")
	}
	base, secret := a.siteBase(dir)
	if base == "" || secret == "" {
		return usagef("no LAUDRO_API_URL and LAUDRO_SITE_SECRET in %s: run this in a site folder (--dir), or run `laudro link` there first", dir)
	}
	modes, err := a.bookingModes(cmd.Context(), base, secret)
	if err != nil {
		return err
	}
	out := checkOut{Mode: "request", LocationID: loc, Date: date, PartySize: party, Times: []reservationTime{}}
	var picked *locationBooking
	for i, m := range modes {
		if (loc != "" && m.LocationID == loc) || (loc == "" && m.Mode == "instant" && picked == nil) {
			picked = &modes[i]
		}
	}
	if loc != "" && picked == nil {
		ids := []string{}
		for _, m := range modes {
			ids = append(ids, m.LocationID)
		}
		return usagef("unknown location %q: the locations are %s", loc, strings.Join(ids, ", "))
	}
	if picked == nil || picked.Mode != "instant" {
		if picked != nil {
			out.LocationID = picked.LocationID
		}
		out.Reason = "requestOnly"
		out.Message = "this location takes booking requests only: staff confirm later"
		return a.printCheck(cmd, out)
	}
	out.Mode, out.LocationID = "instant", picked.LocationID

	q := url.Values{"date": {date}, "party_size": {strconv.Itoa(party)}, "location_id": {picked.LocationID}}
	ctx, cancel := context.WithTimeout(cmd.Context(), 10*time.Second)
	defer cancel()
	status, body, err := a.get(ctx, base+"/reservations/availability?"+q.Encode(), secret)
	if err != nil {
		return failed(err)
	}
	var p struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(body, &p)
	switch {
	case status == 503 && p.Code == "instant_unavailable":
		out.Reason = "instantUnavailable"
		out.Message = "instant booking is not available now (paused, or tables cannot be checked): guests are sent to a booking request or the phone"
		return a.printCheck(cmd, out)
	case status == 422 && p.Code == "too_large":
		out.Reason = "tooLarge"
		out.Message = fmt.Sprintf("a party of %d is too large for instant booking", party)
		if picked.MaxParty != nil {
			out.Message += fmt.Sprintf(" (up to %d)", *picked.MaxParty)
		}
		out.Message += ": guests send a booking request"
		return a.printCheck(cmd, out)
	case status < 200 || status > 299:
		return apiErrorFor(status, nil, body, base)
	}
	var av struct {
		Timezone string            `json:"timezone"`
		Times    []reservationTime `json:"times"`
		Policy   struct {
			Duration int `json:"duration_minutes"`
		} `json:"policy"`
		Instant bool `json:"instant"`
	}
	if json.Unmarshal(body, &av) != nil {
		return &cliError{exit: 1, code: "bad_answer", msg: "the availability answer was not JSON: run `laudro doctor`"}
	}
	out.Timezone, out.DurationMinutes = av.Timezone, av.Policy.Duration
	if av.Times != nil {
		out.Times = av.Times
	}
	switch {
	case !av.Instant:
		out.Mode, out.Reason = "request", "requestOnly"
		out.Message = "this location takes booking requests only: staff confirm later"
	case len(out.Times) == 0:
		out.Reason = "noFreeTimes"
		out.Message = "no free times for this date and party"
	default:
		out.Bookable = true
	}
	return a.printCheck(cmd, out)
}

func (a *app) printCheck(cmd *cobra.Command, o checkOut) error {
	if a.asJSON(cmd) {
		return a.printJSON(o)
	}
	w := a.stdout
	fmt.Fprintf(w, "%s  %s, %d guests\n", a.out.dim(fmt.Sprintf("%-9s", "Check")), o.Date, o.PartySize)
	if o.LocationID != "" {
		fmt.Fprintf(w, "%s  %s\n", a.out.dim(fmt.Sprintf("%-9s", "Location")), o.LocationID)
	}
	fmt.Fprintf(w, "%s  %s\n", a.out.dim(fmt.Sprintf("%-9s", "Mode")), o.Mode)
	if o.Bookable {
		times := make([]string, 0, len(o.Times))
		for _, t := range o.Times {
			times = append(times, t.Time)
		}
		fmt.Fprintf(w, "%s  %s\n", a.out.dim(fmt.Sprintf("%-9s", "Times")), strings.Join(times, " "))
		fmt.Fprintf(w, "%s  %s, table kept %d minutes\n", a.out.dim(fmt.Sprintf("%-9s", "Zone")), o.Timezone, o.DurationMinutes)
	} else {
		fmt.Fprintf(w, "%s  %s\n", a.out.dim(fmt.Sprintf("%-9s", "Result")), a.out.warn(o.Message))
	}
	fmt.Fprintln(w, a.out.dim("Read-only: nothing was booked and nothing was sent to a guest."))
	return nil
}
