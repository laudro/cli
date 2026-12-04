package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/laudro/cli/internal/exitcode"
	"github.com/laudro/cli/internal/tokenstore"
	"github.com/laudro/cli/internal/update"
	"github.com/laudro/cli/internal/version"
)

// Deps are the things a command talks to. Tests replace them.
type Deps struct {
	Store       tokenstore.Store
	HTTP        *http.Client
	Getenv      func(string) string
	Sleep       func(context.Context, time.Duration) error
	Now         func() time.Time
	OpenBrowser func(url string) error
	Hostname    func() (string, error)
	// LookPath finds a program on PATH (init looks for pnpm).
	LookPath func(name string) (string, error)
	// RunCmd runs a program in dir with the given output (init runs `pnpm install`).
	RunCmd func(ctx context.Context, dir string, stdout, stderr io.Writer, name string, args ...string) error
	// Environ lists the process environment as KEY=VALUE (doctor scans it for NEXT_PUBLIC_ variables).
	Environ func() []string
	// Update notice: the "latest release" URL, the install url, the running version, the cache dir and a terminal check for stderr.
	ReleasesURL    string
	InstallURL     string
	CurrentVersion string
	ConfigDir      string
	IsTerminal     func() bool
	// Stdin answers prompts (resto delete); StdinIsTerminal says whether a person is there to answer.
	Stdin           io.Reader
	StdinIsTerminal func() bool
	// Executable, GOOS and GOARCH tell `update` which file to replace and which build to fetch.
	Executable func() (string, error)
	GOOS       string
	GOARCH     string
}

func defaultDeps() Deps {
	dir, _ := tokenstore.DefaultDir()
	return Deps{Store: tokenstore.New(dir)}
}

func (d Deps) withDefaults() Deps {
	if d.Store == nil {
		d.Store = defaultDeps().Store
	}
	if d.HTTP == nil {
		d.HTTP = &http.Client{Timeout: 30 * time.Second}
	}
	if d.Getenv == nil {
		d.Getenv = os.Getenv
	}
	if d.Sleep == nil {
		d.Sleep = func(ctx context.Context, t time.Duration) error {
			select {
			case <-time.After(t):
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.OpenBrowser == nil {
		d.OpenBrowser = openBrowser
	}
	if d.Hostname == nil {
		d.Hostname = os.Hostname
	}
	if d.LookPath == nil {
		d.LookPath = exec.LookPath
	}
	if d.RunCmd == nil {
		d.RunCmd = runCmd
	}
	if d.Environ == nil {
		d.Environ = os.Environ
	}
	if d.ReleasesURL == "" {
		d.ReleasesURL = version.ReleasesURL
	}
	if d.InstallURL == "" {
		d.InstallURL = version.InstallURL
	}
	if d.CurrentVersion == "" {
		d.CurrentVersion = version.Version
	}
	if d.ConfigDir == "" {
		d.ConfigDir, _ = tokenstore.DefaultDir()
	}
	if d.IsTerminal == nil {
		d.IsTerminal = stderrIsTerminal
	}
	if d.Stdin == nil {
		d.Stdin = os.Stdin
	}
	if d.StdinIsTerminal == nil {
		d.StdinIsTerminal = func() bool {
			fi, err := os.Stdin.Stat()
			return err == nil && fi.Mode()&os.ModeCharDevice != 0
		}
	}
	if d.Executable == nil {
		d.Executable = os.Executable
	}
	if d.GOOS == "" {
		d.GOOS = runtime.GOOS
	}
	if d.GOARCH == "" {
		d.GOARCH = runtime.GOARCH
	}
	return d
}

func stderrIsTerminal() bool {
	fi, err := os.Stderr.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

func runCmd(ctx context.Context, dir string, stdout, stderr io.Writer, name string, args ...string) error {
	c := exec.CommandContext(ctx, name, args...)
	c.Dir = dir
	c.Stdout = stdout
	c.Stderr = stderr
	return c.Run()
}

type usageError struct{ err error }

func (e *usageError) Error() string { return e.err.Error() }
func (e *usageError) Unwrap() error { return e.err }

func usagef(format string, a ...any) error { return &usageError{fmt.Errorf(format, a...)} }

// reportedError is a failure whose report was already printed (doctor): only the exit code is left.
type reportedError struct{}

func (*reportedError) Error() string { return "" }

// cliError is a failure with an exit code and a machine-readable code.
type cliError struct {
	exit int
	code string
	msg  string
}

func (e *cliError) Error() string { return e.msg }

// noArgs is cobra.NoArgs with the error mapped to exit code 2.
func noArgs(cmd *cobra.Command, args []string) error {
	if err := cobra.NoArgs(cmd, args); err != nil {
		return &usageError{err}
	}
	return nil
}

// exactArgs is cobra.ExactArgs with the error mapped to exit code 2.
func exactArgs(n int) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if err := cobra.ExactArgs(n)(cmd, args); err != nil {
			return &usageError{err}
		}
		return nil
	}
}

// group is the RunE of a command that only holds subcommands: help, or a usage error for a typo.
func group(cmd *cobra.Command, args []string) error {
	if len(args) > 0 {
		return usagef("unknown command %q for %q", args[0], cmd.CommandPath())
	}
	return cmd.Help()
}

type app struct {
	d      Deps
	stdout io.Writer
	stderr io.Writer
	// apiBase is the api url of the last client built (error texts name it).
	apiBase string
}

func (a *app) asJSON(cmd *cobra.Command) bool {
	v, _ := cmd.Flags().GetBool("json")
	return v
}

func (a *app) printJSON(v any) error {
	return json.NewEncoder(a.stdout).Encode(v)
}

func (a *app) apiURL(cmd *cobra.Command) string {
	flag, _ := cmd.Flags().GetString("api-url")
	return resolveAPIURL(flag, a.d.Getenv)
}

// resolveAPIURL picks --api-url, then LAUDRO_CLI_API_URL, then the build default. A trailing `/` or `/v1` is dropped.
func resolveAPIURL(flag string, getenv func(string) string) string {
	u := strings.TrimSpace(flag)
	if u == "" {
		u = strings.TrimSpace(getenv("LAUDRO_CLI_API_URL"))
	}
	if u == "" {
		u = version.APIURL
	}
	u = strings.TrimRight(u, "/")
	u = strings.TrimSuffix(u, "/v1")
	return strings.TrimRight(u, "/")
}

func newRoot(a *app) *cobra.Command {
	root := &cobra.Command{
		Use:           "laudro",
		Short:         "Laudro command line",
		Version:       version.Version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetOut(a.stdout)
	root.SetErr(a.stderr)
	root.PersistentFlags().Bool("json", false, "print machine-readable JSON")
	root.PersistentFlags().String("api-url", "", "API base url (default $LAUDRO_CLI_API_URL, else the built-in default)")
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return &usageError{err}
	})
	// Old flag names from CLI v0.1.0 keep working; help shows only the new names.
	root.SetGlobalNormalizationFunc(func(_ *pflag.FlagSet, name string) pflag.NormalizedName {
		switch name {
		case "restaurant":
			name = "resto"
		case "organisation", "organization":
			name = "org"
		}
		return pflag.NormalizedName(name)
	})
	root.AddCommand(newVersionCmd(), a.authCmd(), a.orgCmd(), a.restoCmd(), a.siteCmd(), a.langGroup(), a.demoCmd(), a.requestsCmd(), a.initCmd(), a.doctorCmd(), a.updateCmd(),
		a.restaurantsCmd(), a.sitesCmd(), a.webhookCmd())
	return root
}

// Execute runs the CLI with the real keychain, network and browser and returns the exit code.
func Execute(args []string, stdout, stderr io.Writer) int {
	return ExecuteWith(defaultDeps(), args, stdout, stderr)
}

// ExecuteWith is Execute with injected dependencies.
func ExecuteWith(d Deps, args []string, stdout, stderr io.Writer) int {
	a := &app{d: d.withDefaults(), stdout: stdout, stderr: stderr}
	asJSON := false
	for _, x := range args {
		if x == "--json" || x == "--json=true" {
			asJSON = true
		}
	}
	var checker *update.Checker
	if !asJSON && !isUpdateCmd(args) && a.d.Getenv("CI") == "" && a.d.Getenv("LAUDRO_NO_UPDATE_CHECK") == "" && a.d.IsTerminal() {
		checker = update.Start(update.Config{ReleasesURL: a.d.ReleasesURL, Current: a.d.CurrentVersion, Dir: a.d.ConfigDir, HTTP: a.d.HTTP, Now: a.d.Now})
	}
	exit := a.execute(args, asJSON)
	if checker != nil {
		if latest := checker.Latest(updateWait); latest != "" {
			fmt.Fprintf(stderr, "A new laudro CLI is out: %s (you have %s).\n", latest, a.d.CurrentVersion)
			fmt.Fprint(stderr, "Update: laudro update\n")
		}
	}
	return exit
}

// isUpdateCmd says whether the first argument is `update` (the command prints its own result, so no notice).
func isUpdateCmd(args []string) bool {
	for i := 0; i < len(args); i++ {
		x := args[i]
		if x == "--api-url" {
			i++ // its value is the next argument
			continue
		}
		if strings.HasPrefix(x, "-") {
			continue
		}
		return x == "update"
	}
	return false
}

// updateWait is how long the update check may delay the exit after the command.
const updateWait = 500 * time.Millisecond

func (a *app) execute(args []string, asJSON bool) int {
	stderr := a.stderr
	root := newRoot(a)
	root.SetArgs(args)
	err := root.ExecuteContext(context.Background())
	if err == nil {
		return exitcode.OK
	}
	var re *reportedError
	if errors.As(err, &re) {
		return exitcode.Failed
	}
	code, exit, msg := classify(err)
	if asJSON {
		_ = json.NewEncoder(stderr).Encode(map[string]string{"code": code, "message": msg})
	} else {
		fmt.Fprintln(stderr, "laudro: "+msg)
	}
	return exit
}

func classify(err error) (code string, exit int, msg string) {
	var ce *cliError
	var ue *usageError
	switch {
	case errors.As(err, &ce):
		return ce.code, ce.exit, ce.msg
	case errors.As(err, &ue), strings.HasPrefix(err.Error(), "unknown command"):
		return "usage", exitcode.Usage, err.Error()
	default:
		return "failed", exitcode.Failed, err.Error()
	}
}
