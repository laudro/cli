package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/tabwriter"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/laudro/cli/internal/api"
	"github.com/laudro/cli/internal/exitcode"
	"github.com/laudro/cli/internal/packs"
)

// langCodeRe is the language code format of the api: en, et, fi, pt-BR. The api checks it too.
var langCodeRe = regexp.MustCompile(`^[a-z]{2,3}(-[A-Z]{2})?$`)

func parseLang(code string) (string, error) {
	code = strings.TrimSpace(code)
	if !langCodeRe.MatchString(code) {
		return "", usagef("%q is not a language code: use two or three lowercase letters, with an optional region, for example en, et, fi or pt-BR", code)
	}
	return code, nil
}

const siteKitPackage = "@laudrohq/site-kit"

// isSiteKitSite reports whether the package.json in dir depends on site-kit. Such a site gets the
// packs from site-kit and keeps its own words in src/messages.
func isSiteKitSite(dir string) bool {
	b, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return false
	}
	var p struct {
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if json.Unmarshal(b, &p) != nil {
		return false
	}
	for _, n := range packageNames(siteKitPackage) {
		_, a := p.Dependencies[n]
		_, b2 := p.DevDependencies[n]
		if a || b2 {
			return true
		}
	}
	return false
}

// messagesDir is where the words of a site live, relative to the site folder.
func messagesDir(siteKit bool) string {
	if siteKit {
		return "src/messages"
	}
	return "laudro/messages"
}

// langResto is the resto of a lang command: --resto, else LAUDRO_RESTO_ID from the environment,
// else from .env.local (or .env) in the current folder. `laudro init` writes it there.
func (a *app) langResto(cmd *cobra.Command) (uuid.UUID, error) {
	if v, _ := cmd.Flags().GetString("resto"); strings.TrimSpace(v) != "" {
		return parseUUID("resto", v)
	}
	dir, err := os.Getwd()
	if err != nil {
		return uuid.Nil, err
	}
	if v := loadSiteEnv(dir, a.d.Getenv).get("LAUDRO_RESTO_ID"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			return uuid.Nil, usagef("LAUDRO_RESTO_ID is not a resto id: %q", v)
		}
		return id, nil
	}
	return uuid.Nil, usagef("which resto? Pass --resto <id>, or set LAUDRO_RESTO_ID (`laudro init` writes it to .env.local). `laudro resto list` shows your restos")
}

func (a *app) langGroup() *cobra.Command {
	c := &cobra.Command{Use: "lang", Short: "Add, remove and list the languages of a resto", RunE: group}
	add := &cobra.Command{
		Use:   "add <code>",
		Short: "Add a language to a resto and put its words in the site",
		Long: "Add a language (en, et, fi, pt-BR) to the resto. The api starts translating the content into it.\n" +
			"A site that uses site-kit gets the words of a language with a pack from site-kit and no file from here;\n" +
			"for a language with an approved pack on the developer site, the approved words are written to src/messages/<code>.json;\n" +
			"for a language without a pack, the English words are copied to src/messages/<code>.json, you get a link to draft them, and you translate them.\n" +
			"Any other site gets laudro/messages/<code>.json.",
		Args: exactArgs(1),
		RunE: a.langAdd,
	}
	remove := &cobra.Command{
		Use:   "remove <code>",
		Short: "Remove a language from a resto (translations stay)",
		Args:  exactArgs(1),
		RunE:  a.langRemove,
	}
	list := &cobra.Command{Use: "list", Short: "List the languages of a resto", Args: noArgs, RunE: a.langList}
	def := &cobra.Command{
		Use:   "default <code>",
		Short: "Change the default language (demo restos only)",
		Args:  exactArgs(1),
		RunE:  a.langDefault,
	}
	pull := &cobra.Command{
		Use:   "pull",
		Short: "Rewrite the messages files from the packs of this CLI and the approved packs of the resto",
		Args:  noArgs,
		RunE:  a.langPull,
	}
	for _, x := range []*cobra.Command{add, remove, list, def, pull} {
		x.Flags().String("resto", "", "resto id (default $LAUDRO_RESTO_ID, else .env.local)")
	}
	c.AddCommand(add, remove, list, def, pull)
	return c
}

func (a *app) langAdd(cmd *cobra.Command, args []string) error {
	code, err := parseLang(args[0])
	if err != nil {
		return err
	}
	rest, err := a.langResto(cmd)
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	c, err := a.authed(cmd)
	if err != nil {
		return err
	}
	res, err := c.AddLanguageWithResponse(cmd.Context(), rest, api.AddLanguageJSONRequestBody{Lang: code})
	if err != nil {
		return failed(err)
	}
	if res.JSON200 == nil {
		return a.apiError(res.StatusCode(), res.HTTPResponse.Header, res.Body)
	}
	pack := string(res.JSON200.Pack)
	draftURL := ""
	if res.JSON200.DraftUrl != nil {
		draftURL = *res.JSON200.DraftUrl
	} else if res.JSON200.DraftUrlSnake != nil {
		draftURL = *res.JSON200.DraftUrlSnake
	}
	var file, warning, note, kept string
	var werr error
	if pack == "approved" {
		file, kept, note, werr = a.writeApprovedPack(cmd, cwd, rest, code)
		if werr == nil && file == "" && kept == "" { // the pack is gone again: act as with no pack
			pack, file, warning, werr = "none", "", "", nil
			file, warning, werr = writeLangFile(cwd, code, pack)
		}
	} else {
		file, warning, werr = writeLangFile(cwd, code, pack)
	}
	if werr != nil {
		return &cliError{exit: exitcode.Failed, code: "write_failed", msg: fmt.Sprintf("%s was added to the resto, but its words could not be written: %v", code, werr)}
	}
	if a.asJSON(cmd) {
		return a.printJSON(map[string]any{
			"restaurantId": rest, "lang": code, "defaultLang": firstNonEmpty(res.JSON200.DefaultLang, res.JSON200.DefaultLangSnake),
			"languages": res.JSON200.Languages, "pack": pack, "file": nilIfEmpty(file),
			"warning": nilIfEmpty(warning), "draftUrl": nilIfEmpty(draftURL),
			"kept": nilIfEmpty(kept), "note": nilIfEmpty(note),
		})
	}
	fmt.Fprintf(a.stdout, "Added %s to the languages of resto %s: %s\n", code, rest, strings.Join(res.JSON200.Languages, ", "))
	fmt.Fprintf(a.stdout, "The content of the resto is being translated into %s.\n", code)
	switch {
	case file != "":
		fmt.Fprintf(a.stdout, "Wrote %s\n", file)
	case packs.Has(code) && isSiteKitSite(cwd):
		fmt.Fprintf(a.stdout, "site-kit has checked words for %s: no file to write.\n", code)
	}
	if note != "" {
		fmt.Fprintln(a.stdout, note)
	}
	if warning != "" {
		fmt.Fprintln(a.stdout, warning)
	}
	if pack == "none" && draftURL != "" {
		fmt.Fprintf(a.stdout, "Draft and approve the words on the developer site: %s\n", draftURL)
	}
	return nil
}

// sitePackFile is the messages file of a language, relative to the site folder.
func sitePackFile(dir, code string) string {
	return messagesDir(isSiteKitSite(dir)) + "/" + code + ".json"
}

// fetchSitePack asks the api for the approved site words of a language. found is false on a 404:
// there is no approved site part.
func (a *app) fetchSitePack(cmd *cobra.Command, rest uuid.UUID, code string) (words []byte, found bool, err error) {
	c, err := a.authed(cmd)
	if err != nil {
		return nil, false, err
	}
	res, err := c.GetSitePackWithResponse(cmd.Context(), rest, code)
	if err != nil {
		return nil, false, failed(err)
	}
	if res.StatusCode() == 404 {
		return nil, false, nil
	}
	if res.JSON200 == nil {
		return nil, false, a.apiError(res.StatusCode(), res.HTTPResponse.Header, res.Body)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(res.JSON200.Words); err != nil {
		return nil, false, err
	}
	return buf.Bytes(), true, nil
}

// writeApprovedPack writes the approved site words of a language that was just added. A file that
// exists stays (it may hold the developer's own words); note then says how to replace it. Both
// results are empty when the api has no approved site part after all.
func (a *app) writeApprovedPack(cmd *cobra.Command, dir string, rest uuid.UUID, code string) (file, kept, note string, err error) {
	rel := sitePackFile(dir, code)
	target := filepath.Join(dir, filepath.FromSlash(rel))
	b, found, ferr := a.fetchSitePack(cmd, rest, code)
	if ferr != nil {
		return "", "", "", ferr
	}
	if !found {
		return "", "", "", nil
	}
	if _, serr := os.Stat(target); serr == nil {
		return "", rel, fmt.Sprintf("%s has approved words, but %s exists and stays. Run `laudro lang pull` to replace it with the approved words.", code, rel), nil
	}
	return rel, "", "", writeFileMkdir(target, b)
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// writeLangFile writes the words of a new language into the site in dir. It returns the file it
// wrote (relative, with forward slashes; "" when none) and the warning to print. A file that
// exists is never overwritten, except a laudro/messages pack file, which is a copy of a pack.
func writeLangFile(dir, code, apiPack string) (file, warning string, err error) {
	siteKit := isSiteKitSite(dir)
	rel := messagesDir(siteKit) + "/" + code + ".json"
	target := filepath.Join(dir, filepath.FromSlash(rel))
	pack, hasPack := packs.Get(code)
	if !hasPack && apiPack == "builtin" {
		// A regional code of a built-in language (et-EE). Site-kit has no pack for the code
		// itself, so the site gets a file with the checked words of the base language.
		if base, ok := packs.Get(strings.SplitN(code, "-", 2)[0]); ok {
			if _, serr := os.Stat(target); serr == nil {
				return "", "", nil
			}
			return rel, "", writeFileMkdir(target, base)
		}
	}
	if hasPack {
		if siteKit {
			return "", "", nil // site-kit holds the pack
		}
		return rel, "", writeFileMkdir(target, pack)
	}
	if _, serr := os.Stat(target); serr == nil {
		return "", "", nil // the developer's own file stays
	}
	en, _ := packs.Get("en")
	if err := writeFileMkdir(target, en); err != nil {
		return "", "", err
	}
	return rel, fmt.Sprintf("Warning: there is no checked word list for %s yet. %s holds the English words, not checked: they are not %s.\nYou must translate them in that file before the site shows %s.", code, rel, code, code), nil
}

func writeFileMkdir(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

func (a *app) langRemove(cmd *cobra.Command, args []string) error {
	code, err := parseLang(args[0])
	if err != nil {
		return err
	}
	rest, err := a.langResto(cmd)
	if err != nil {
		return err
	}
	c, err := a.authed(cmd)
	if err != nil {
		return err
	}
	res, err := c.RemoveLanguageWithResponse(cmd.Context(), rest, code)
	if err != nil {
		return failed(err)
	}
	if res.JSON200 == nil {
		return a.apiError(res.StatusCode(), res.HTTPResponse.Header, res.Body)
	}
	if a.asJSON(cmd) {
		return a.printJSON(toLangsOut(*res.JSON200))
	}
	fmt.Fprintf(a.stdout, "Removed %s from the languages of resto %s: %s\n", code, rest, strings.Join(res.JSON200.Languages, ", "))
	fmt.Fprintf(a.stdout, "The translations stay in the database: add %s again and they are back.\n", code)
	return nil
}

func (a *app) langDefault(cmd *cobra.Command, args []string) error {
	code, err := parseLang(args[0])
	if err != nil {
		return err
	}
	rest, err := a.langResto(cmd)
	if err != nil {
		return err
	}
	c, err := a.authed(cmd)
	if err != nil {
		return err
	}
	res, err := c.SetDefaultLangWithResponse(cmd.Context(), rest, api.SetDefaultLangJSONRequestBody{Lang: code})
	if err != nil {
		return failed(err)
	}
	if res.JSON200 == nil {
		return a.apiError(res.StatusCode(), res.HTTPResponse.Header, res.Body)
	}
	if a.asJSON(cmd) {
		return a.printJSON(toLangsOut(*res.JSON200))
	}
	fmt.Fprintf(a.stdout, "The default language of resto %s is now %s.\n", rest, toLangsOut(*res.JSON200).DefaultLang)
	fmt.Fprintln(a.stdout, "Existing text stays as it is: it is not translated again. Write new text in the new default language.")
	return nil
}

// restoOf reads the resto from the list of the manage api.
func (a *app) restoOf(cmd *cobra.Command, rest uuid.UUID) (*api.ManageRestaurant, error) {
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
	for i := range res.JSON200.Restaurants {
		if res.JSON200.Restaurants[i].Id == rest {
			return &res.JSON200.Restaurants[i], nil
		}
	}
	return nil, &cliError{exit: exitcode.Failed, code: "not_found", msg: "no resto " + rest.String() + ": run `laudro resto list` to see your restos"}
}

// restoLanguages reads the default language and the languages of the resto from the list.
func (a *app) restoLanguages(cmd *cobra.Command, rest uuid.UUID) (string, []string, error) {
	r, err := a.restoOf(cmd, rest)
	if err != nil {
		return "", nil, err
	}
	return restoDefaultLang(*r), r.Languages, nil
}

func (a *app) langList(cmd *cobra.Command, _ []string) error {
	rest, err := a.langResto(cmd)
	if err != nil {
		return err
	}
	resto, err := a.restoOf(cmd, rest)
	if err != nil {
		return err
	}
	def, langs := restoDefaultLang(*resto), resto.Languages
	// An older server sends no language settings: then no Website or Console info is shown.
	settings := map[string]api.LanguageSetting{}
	for _, s := range restoLangSettings(*resto) {
		settings[s.Lang] = s
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	siteKit := isSiteKitSite(cwd)
	type row struct {
		Lang     string `json:"lang"`
		Default  bool   `json:"default"`
		Website  *bool  `json:"website,omitempty"`
		Console  *bool  `json:"console,omitempty"`
		Pack     bool   `json:"pack"`
		SiteFile bool   `json:"siteFile"`
	}
	rows := make([]row, 0, len(langs))
	for _, l := range langs {
		_, serr := os.Stat(filepath.Join(cwd, filepath.FromSlash(messagesDir(siteKit)), l+".json"))
		r := row{Lang: l, Default: l == def, Pack: packs.Has(l), SiteFile: serr == nil}
		if st, ok := settings[l]; ok {
			r.Website, r.Console = &st.Web, &st.Console
		}
		rows = append(rows, r)
	}
	if a.asJSON(cmd) {
		return a.printJSON(rows)
	}
	mark := func(b bool, s string) string {
		if b {
			return s
		}
		return "-"
	}
	tw := tabwriter.NewWriter(a.stdout, 0, 4, 2, ' ', 0)
	withSettings := len(settings) > 0
	onOff := func(b *bool) string {
		switch {
		case b == nil:
			return "-"
		case *b:
			return "on"
		}
		return "off"
	}
	if withSettings {
		fmt.Fprintln(tw, "LANG\tDEFAULT\tWEBSITE\tCONSOLE\tPACK\tSITE FILE")
	} else {
		fmt.Fprintln(tw, "LANG\tDEFAULT\tPACK\tSITE FILE")
	}
	for _, r := range rows {
		if withSettings {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", r.Lang, mark(r.Default, "default"), onOff(r.Website), onOff(r.Console), mark(r.Pack, "pack"), mark(r.SiteFile, "site file"))
		} else {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", r.Lang, mark(r.Default, "default"), mark(r.Pack, "pack"), mark(r.SiteFile, "site file"))
		}
	}
	return tw.Flush()
}

func (a *app) langPull(cmd *cobra.Command, _ []string) error {
	rest, err := a.langResto(cmd)
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	siteKit := isSiteKitSite(cwd)
	_, langs, err := a.restoLanguages(cmd, rest)
	if err != nil {
		return err
	}
	written, replaced, missing, skipped := []string{}, []string{}, []string{}, []string{}
	var pullErr error
	for _, l := range langs {
		if !langCodeRe.MatchString(l) {
			skipped = append(skipped, l)
			continue
		}
		b, ok := packs.Get(l)
		exact := ok
		if !ok && isBuiltinCode(l) {
			b, ok = packs.Get(strings.SplitN(l, "-", 2)[0])
		}
		if ok {
			if siteKit && exact {
				continue // site-kit holds the built-in packs
			}
			rel := messagesDir(false) + "/" + l + ".json"
			if err := writeFileMkdir(filepath.Join(cwd, filepath.FromSlash(rel)), b); err != nil {
				return &cliError{exit: exitcode.Failed, code: "write_failed", msg: fmt.Sprintf("could not write %s: %v", rel, err)}
			}
			written = append(written, rel)
			continue
		}
		b, found, err := a.fetchSitePack(cmd, rest, l)
		if err != nil {
			pullErr = err
			break
		}
		if !found {
			missing = append(missing, l)
			continue
		}
		rel := messagesDir(siteKit) + "/" + l + ".json"
		target := filepath.Join(cwd, filepath.FromSlash(rel))
		if _, serr := os.Stat(target); serr == nil {
			replaced = append(replaced, rel)
		}
		if err := writeFileMkdir(target, b); err != nil {
			return &cliError{exit: exitcode.Failed, code: "write_failed", msg: fmt.Sprintf("could not write %s: %v", rel, err)}
		}
		written = append(written, rel)
	}
	notNeeded := siteKit && len(written) == 0 && pullErr == nil
	if a.asJSON(cmd) {
		out := map[string]any{"written": written, "replaced": replaced, "noPack": missing, "skipped": skipped}
		if notNeeded {
			out["note"] = "not needed"
		}
		if err := a.printJSON(out); err != nil {
			return err
		}
		return pullErr
	}
	if notNeeded {
		fmt.Fprintln(a.stdout, "Pull is not needed: this site uses site-kit, which holds the words of every language with a pack. Update site-kit to get new ones.")
	}
	if len(skipped) > 0 {
		fmt.Fprintf(a.stdout, "Skipped %d language code(s) from the api that are not valid codes.\n", len(skipped))
	}
	isReplaced := map[string]bool{}
	for _, r := range replaced {
		isReplaced[r] = true
	}
	for _, w := range written {
		if isReplaced[w] {
			fmt.Fprintf(a.stdout, "Wrote %s (replaced the file with the approved words)\n", w)
		} else {
			fmt.Fprintf(a.stdout, "Wrote %s\n", w)
		}
	}
	if len(missing) > 0 && !siteKit {
		fmt.Fprintf(a.stdout, "No pack for %s: write laudro/messages/<code>.json yourself (`laudro lang add <code>` starts it from the English words).\n", strings.Join(missing, ", "))
	} else if len(missing) > 0 {
		fmt.Fprintf(a.stdout, "No pack for %s: write src/messages/<code>.json yourself (`laudro lang add <code>` starts it from the English words).\n", strings.Join(missing, ", "))
	}
	return pullErr
}

// isBuiltinCode reports whether the language part of a code is a built-in language (en, et).
func isBuiltinCode(code string) bool {
	return packs.Has(strings.SplitN(code, "-", 2)[0])
}
