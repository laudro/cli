package cli

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/spf13/cobra"

	"github.com/laudro/cli/internal/exitcode"
	"github.com/laudro/cli/internal/scaffold"
)

// defaultSiteURL is the address `pnpm dev` serves on (the template's port).
const defaultSiteURL = "http://localhost:3210"

func (a *app) initCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "init <dir>",
		Short: "Create a resto site in a new folder",
		Long: "Create a Laudro site secret for the resto, write the site template, the agent skill and\n" +
			".env.local (with the site secret, mode 0600) into <dir>, and run pnpm install.",
		Args: exactArgs(1),
		RunE: a.init,
	}
	c.Flags().String("resto", "", "resto id (asks at a terminal when not given)")
	c.Flags().String("origin", "", "the site's public address, for example https://example.com")
	c.Flags().Bool("no-install", false, "do not run pnpm install")
	c.Flags().Bool("no-git", false, "do not run git init")
	return c
}

func (a *app) init(cmd *cobra.Command, args []string) error {
	origin, _ := cmd.Flags().GetString("origin")
	origin = strings.TrimSpace(origin)
	domain, err := originDomain(origin)
	if err != nil {
		return err
	}
	noInstall, _ := cmd.Flags().GetBool("no-install")
	noGit, _ := cmd.Flags().GetBool("no-git")
	dir, err := filepath.Abs(args[0])
	if err != nil {
		return err
	}
	// Everything that can be checked without the API comes first, so a bad folder costs no site secret.
	if err := checkTargetDir(dir); err != nil {
		return err
	}
	rest, err := a.resto(cmd, restoLookup{})
	if err != nil {
		return err
	}
	siteFS, err := scaffold.Site()
	if err != nil {
		return err
	}
	skillFS, err := scaffold.Skill()
	if err != nil {
		return err
	}
	ver, err := scaffold.EmbeddedVersions()
	if err != nil {
		return err
	}
	// The site is created before any file is written: a failed API call leaves no folder at all.
	managePath := defaultManagePath
	site, err := a.createSite(cmd, rest, domain, &managePath)
	if err != nil {
		return err
	}
	siteURL := defaultSiteURL
	if origin != "" {
		siteURL = strings.TrimRight(origin, "/")
	}
	whSecret := make([]byte, 16)
	if _, err := rand.Read(whSecret); err != nil {
		return err
	}
	envLocal := fmt.Sprintf("# Written by `laudro init`. Never commit this file.\n"+
		"LAUDRO_API_URL=%s/v1\n"+
		"LAUDRO_SITE_SECRET=%s\n"+
		"LAUDRO_SITE_ID=%s\n"+
		"LAUDRO_RESTO_ID=%s\n"+
		"SITE_URL=%s\n"+
		"# Local only: `laudro webhook send` signs with this value, and any value works locally. In production, use the site's signing secret: in the developer site, open the restaurant, then Sites, then Create secret (Replace secret if one is set).\n"+
		"LAUDRO_WEBHOOK_SECRET=local-%s\n",
		a.apiURL(cmd), *site.Secret, site.Site.Id, rest, siteURL, hex.EncodeToString(whSecret))

	undo := prepareUndo(dir)
	werr := writeSite(dir, siteFS, skillFS, ver, envLocal)
	if werr != nil {
		undo()
		return &cliError{exit: exitcode.Failed, code: "write_failed", msg: fmt.Sprintf("could not write the site (site %s was created and its secret is lost; rotate or ignore it): %v", site.Site.Id, werr)}
	}

	installed := false
	var installErr error
	if !noInstall {
		if _, lerr := a.d.LookPath("pnpm"); lerr != nil {
			fmt.Fprintf(a.stderr, "pnpm was not found on PATH. The files are written; run `pnpm install` in %s yourself.\n", dir)
		} else if installErr = a.d.RunCmd(cmd.Context(), dir, a.stderr, a.stderr, "pnpm", "install"); installErr == nil {
			installed = true
		}
	}
	if installErr != nil {
		return &cliError{exit: exitcode.Failed, code: "install_failed", msg: fmt.Sprintf("the site is written to %s but `pnpm install` failed: %v. Fix it and run `pnpm install` there", dir, installErr)}
	}

	gitInited, gitSkipped := false, false
	if !noGit {
		gitInited, gitSkipped = a.gitInit(cmd, dir)
	}

	if a.asJSON(cmd) {
		return a.printJSON(map[string]any{"dir": dir, "restaurantId": rest, "siteId": site.Site.Id, "installed": installed})
	}
	if gitInited {
		fmt.Fprintln(a.stdout, "Initialised a git repository (no commit made).")
	} else if gitSkipped {
		fmt.Fprintln(a.stdout, "Skipped git init: this folder is already inside a git repository.")
	}
	fmt.Fprintf(a.stdout, "Created the site in %s\n", dir)
	fmt.Fprintf(a.stdout, "Site secret for site %s is saved in .env.local (not shown here).\n", site.Site.Id)
	steps := "laudro doctor && pnpm dev"
	if !installed {
		steps = "pnpm install && " + steps
	}
	fmt.Fprintf(a.stdout, "Next: cd %s && %s\n", dir, steps)
	return nil
}

// gitInit runs `git init` (branch main) in dir when git is on PATH and dir is not already inside a work tree.
// It never fails init: a missing git or a failing `git init` just means no repository.
// It returns (initialised, skipped because dir is already inside a work tree).
func (a *app) gitInit(cmd *cobra.Command, dir string) (bool, bool) {
	if _, err := a.d.LookPath("git"); err != nil {
		return false, false
	}
	if a.d.RunCmd(cmd.Context(), dir, io.Discard, io.Discard, "git", "-C", dir, "rev-parse", "--is-inside-work-tree") == nil {
		return false, true
	}
	return a.d.RunCmd(cmd.Context(), dir, io.Discard, a.stderr, "git", "-c", "init.defaultBranch=main", "init") == nil, false
}

// checkTargetDir accepts a missing folder or an empty one.
func checkTargetDir(dir string) error {
	st, err := os.Stat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return err
	case !st.IsDir():
		return &cliError{exit: exitcode.Failed, code: "not_a_directory", msg: dir + " is a file, not a folder"}
	}
	es, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(es) > 0 {
		return &cliError{exit: exitcode.Failed, code: "dir_not_empty", msg: dir + " is not empty: pick a new or empty folder"}
	}
	return nil
}

// prepareUndo returns a function that removes what init wrote: the folders it had to create, or the
// content of an existing empty folder.
func prepareUndo(dir string) func() {
	topNew := ""
	for p := dir; ; p = filepath.Dir(p) {
		if _, err := os.Stat(p); err == nil || filepath.Dir(p) == p {
			break
		}
		topNew = p
	}
	return func() {
		if topNew != "" {
			_ = os.RemoveAll(topNew)
			return
		}
		es, _ := os.ReadDir(dir)
		for _, e := range es {
			_ = os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
}

func writeSite(dir string, site, skill fs.FS, ver scaffold.Versions, envLocal string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := copyFS(site, dir, func(name string, b []byte) ([]byte, error) {
		if name != "package.json" {
			return b, nil
		}
		return rewritePackageJSON(b, npmName(filepath.Base(dir)), ver)
	}); err != nil {
		return err
	}
	if err := checkPnpmWorkspace(dir); err != nil {
		return err
	}
	// The skill is written once to .agents/skills/laudro; .claude/skills/laudro links to it
	// (a copy where symlinks are not allowed, for example on Windows).
	agents := filepath.Join(dir, ".agents", "skills", "laudro")
	if err := copyFS(skill, agents, nil); err != nil {
		return err
	}
	claude := filepath.Join(dir, ".claude", "skills", "laudro")
	if err := os.MkdirAll(filepath.Dir(claude), 0o755); err != nil {
		return err
	}
	if err := os.Symlink(filepath.FromSlash("../../.agents/skills/laudro"), claude); err != nil {
		_ = os.RemoveAll(claude)
		if err := copyFS(skill, claude, nil); err != nil {
			return err
		}
	}
	env := filepath.Join(dir, ".env.local")
	if err := os.WriteFile(env, []byte(envLocal), 0o600); err != nil {
		return err
	}
	return os.Chmod(env, 0o600)
}

func copyFS(src fs.FS, dst string, transform func(name string, b []byte) ([]byte, error)) error {
	return fs.WalkDir(src, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		target := filepath.Join(dst, filepath.FromSlash(p))
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := fs.ReadFile(src, p)
		if err != nil {
			return err
		}
		if transform != nil {
			if b, err = transform(p, b); err != nil {
				return err
			}
		}
		return os.WriteFile(target, b, 0o644)
	})
}

var (
	pkgNameRe    = regexp.MustCompile(`("name":\s*)"[^"]*"`)
	pkgVersionRe = regexp.MustCompile(`("version":\s*)"[^"]*"`)
	nameBadRe    = regexp.MustCompile(`[^a-z0-9._-]+`)
)

// checkPnpmWorkspace makes sure the site has its pnpm-workspace.yaml (it comes from the template:
// one package, and the Laudro packages install at once). Without it pnpm would use a parent workspace.
func checkPnpmWorkspace(dir string) error {
	if _, err := os.Stat(filepath.Join(dir, "pnpm-workspace.yaml")); err != nil {
		return fmt.Errorf("the template has no pnpm-workspace.yaml: %w", err)
	}
	return nil
}

// rewritePackageJSON makes the template's package.json the site's own: a name for this site,
// version 0.0.0 (the template's version is not the site's) and ^<version> ranges for the sdk and
// site-kit. It edits the text so the key order and layout stay.
func rewritePackageJSON(b []byte, name string, ver scaffold.Versions) ([]byte, error) {
	s := string(b)
	loc := pkgNameRe.FindStringSubmatchIndex(s)
	if loc == nil {
		return nil, errors.New("template package.json has no name")
	}
	s = s[:loc[3]] + `"` + name + `"` + s[loc[1]:] // the first "name" is the package's own
	if loc := pkgVersionRe.FindStringSubmatchIndex(s); loc != nil {
		s = s[:loc[3]] + `"0.0.0"` + s[loc[1]:] // the first "version" is the package's own
	}
	for pkg, v := range map[string]string{
		"@laudrohq/sdk":      ver.SDK,
		"@laudrohq/site-kit": ver.SiteKit,
	} {
		re := regexp.MustCompile(`("` + regexp.QuoteMeta(pkg) + `":\s*)"[^"]*"`)
		loc := re.FindStringSubmatchIndex(s)
		if loc == nil {
			return nil, fmt.Errorf("template package.json has no %s dependency", pkg)
		}
		s = s[:loc[3]] + `"^` + v + `"` + s[loc[1]:]
	}
	if strings.Contains(s, "workspace:") {
		return nil, errors.New("template package.json still has a local (workspace:) dependency")
	}
	return []byte(s), nil
}

// npmName turns a folder name into a valid npm package name.
func npmName(base string) string {
	n := nameBadRe.ReplaceAllString(strings.ToLower(base), "-")
	n = strings.Trim(n, "-._")
	if n == "" {
		return "laudro-site"
	}
	if len(n) > 214 {
		n = n[:214]
	}
	return n
}
