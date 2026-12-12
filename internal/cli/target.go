package cli

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/laudro/cli/internal/api"
	"github.com/laudro/cli/internal/exitcode"
)

// restoFlagHelp is the help of --resto on a command that runs in the site folder.
const restoFlagHelp = "resto id (default $LAUDRO_RESTO_ID, else .env.local, else asks at a terminal)"

// restoLookup says where a command may look for its resto when --resto is not given.
type restoLookup struct {
	// dir is the site folder whose .env.local (then .env) may name the resto. "" skips the
	// environment and the files: `laudro init` and `laudro link` must not take the resto of
	// another folder.
	dir string
}

// resto finds the resto of a command, in this order:
//  1. --resto;
//  2. LAUDRO_RESTO_ID in the shell, then in .env.local or .env of the site folder;
//  3. a pick from your restos, when a person is at the terminal and the output is not --json;
//  4. else a usage error that says how to name one.
//
// When the resto did not come from --resto, a line on stderr names it (text output only), so a
// command never changes a resto you did not mean.
func (a *app) resto(cmd *cobra.Command, look restoLookup) (uuid.UUID, error) {
	if v, _ := cmd.Flags().GetString("resto"); strings.TrimSpace(v) != "" {
		return parseUUID("resto", v)
	}
	if look.dir != "" {
		env := loadSiteEnv(look.dir, a.d.Getenv)
		if v := env.get("LAUDRO_RESTO_ID"); v != "" {
			src := env.source("LAUDRO_RESTO_ID")
			if src == "shell" {
				src = "LAUDRO_RESTO_ID"
			}
			id, err := uuid.Parse(v)
			if err != nil {
				where := "LAUDRO_RESTO_ID in " + src
				if src == "LAUDRO_RESTO_ID" {
					where = "LAUDRO_RESTO_ID in the shell"
				}
				return uuid.Nil, usagef("%s is not a resto id: %q. Fix it, or pass --resto <id>", where, v)
			}
			a.target(cmd, "Resto %s (from %s)", id, src)
			return id, nil
		}
	}
	if !a.asJSON(cmd) && a.d.StdinIsTerminal() {
		return a.pickResto(cmd)
	}
	if look.dir == "" {
		return uuid.Nil, usagef("which resto? Pass --resto <id>. `laudro resto list` shows your restos")
	}
	return uuid.Nil, usagef("which resto? Pass --resto <id>, set LAUDRO_RESTO_ID, or run `laudro link` in your site folder. `laudro resto list` shows your restos")
}

// cwdLookup is the lookup of a command that runs in the site folder.
func cwdLookup() restoLookup {
	dir, err := os.Getwd()
	if err != nil {
		return restoLookup{}
	}
	return restoLookup{dir: dir}
}

// target prints the line that names what a command acts on: stderr, text output only.
func (a *app) target(cmd *cobra.Command, format string, args ...any) {
	if a.asJSON(cmd) {
		return
	}
	fmt.Fprintln(a.stderr, a.errs.dim(fmt.Sprintf(format, args...)))
}

// listRestos returns the restos of the signed-in developer.
func (a *app) listRestos(cmd *cobra.Command) ([]api.ManageRestaurant, error) {
	c, err := a.authed(cmd)
	if err != nil {
		return nil, err
	}
	res, err := c.ListRestaurantsWithResponse(cmd.Context())
	if err != nil {
		return nil, failed(err)
	}
	if res.JSON200 == nil {
		return nil, a.apiError(res.StatusCode(), res.HTTPResponse.Header, res.Body)
	}
	return res.JSON200.Restaurants, nil
}

// pickResto asks the person at the terminal which resto to use. With one resto it takes it.
func (a *app) pickResto(cmd *cobra.Command) (uuid.UUID, error) {
	rs, err := a.listRestos(cmd)
	if err != nil {
		return uuid.Nil, err
	}
	switch len(rs) {
	case 0:
		return uuid.Nil, &cliError{exit: exitcode.Failed, code: "no_restos", msg: "you have no restos yet. Make one: laudro resto create --demo --name \"Demo\""}
	case 1:
		a.target(cmd, "Resto %s (%s), your only resto", safeCell(rs[0].Name), rs[0].Id)
		return rs[0].Id, nil
	}
	fmt.Fprintln(a.stderr, "Which resto?")
	for i, r := range rs {
		fmt.Fprintf(a.stderr, "  %s %s  %s  %s\n", a.errs.cmd(fmt.Sprintf("%d)", i+1)), a.errs.bold(safeCell(r.Name)), r.Status, a.errs.dim(r.Id.String()))
	}
	fmt.Fprintf(a.stderr, "Pick a resto [1-%d]: ", len(rs))
	line, _ := bufio.NewReader(a.d.Stdin).ReadString('\n')
	n, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil || n < 1 || n > len(rs) {
		fmt.Fprintln(a.stderr)
		return uuid.Nil, usagef("pick a number from 1 to %d, or pass --resto <id>", len(rs))
	}
	r := rs[n-1]
	a.target(cmd, "Resto %s (%s)", safeCell(r.Name), r.Id)
	fmt.Fprintf(a.stderr, "Tip: %s in your site folder, and you are not asked again.\n", a.errs.cmd("laudro link --resto "+r.Id.String()))
	return r.Id, nil
}
