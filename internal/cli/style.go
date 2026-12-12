package cli

import (
	"fmt"
	"io"
	"os"
	"strings"
)

// style colors text for one output stream. The zero style prints text as it is.
//
// Color is on only for a person: the stream is a terminal, the output is not --json, and neither
// --no-color nor NO_COLOR (https://no-color.org) is set. FORCE_COLOR turns it on for a pipe.
// The colors are the Laudro brand: amber for the name, teal for commands. The brand navy is too
// dark for a dark terminal, so it is not used.
type style struct {
	color     bool
	truecolor bool
	// tty says the stream is a terminal: a person reads it (the banner shows only then).
	tty bool
}

func newStyle(tty bool, getenv func(string) string, goos string, noColor, asJSON bool) style {
	s := style{tty: tty}
	force := getenv("FORCE_COLOR")
	switch {
	case asJSON, noColor, getenv("NO_COLOR") != "", force == "0":
		return s
	case force != "":
		s.color = true
	case !tty, getenv("TERM") == "dumb":
		return s
	case goos == "windows" && getenv("WT_SESSION") == "" && getenv("TERM") == "":
		// The old Windows console shows escape codes as text; Windows Terminal sets WT_SESSION.
		return s
	default:
		s.color = true
	}
	ct := strings.ToLower(getenv("COLORTERM"))
	s.truecolor = ct == "truecolor" || ct == "24bit"
	return s
}

// writerIsTerminal says whether w is a terminal.
func writerIsTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// tone is one color: its 24-bit value and the closest of the 256 terminal colors.
type tone struct {
	r, g, b uint8
	c256    int
}

var (
	toneBrand = tone{227, 163, 59, 179} // #E3A33B, the brand amber
	toneCmd   = tone{82, 184, 199, 74}  // #52B8C7, the brand teal
	toneOK    = tone{95, 175, 95, 71}
	toneWarn  = tone{215, 175, 0, 178}
	toneFail  = tone{215, 95, 95, 167}
)

func (s style) paint(t tone, bold bool, text string) string {
	if !s.color || text == "" {
		return text
	}
	b := ""
	if bold {
		b = "1;"
	}
	if s.truecolor {
		return fmt.Sprintf("\x1b[%s38;2;%d;%d;%dm%s\x1b[0m", b, t.r, t.g, t.b, text)
	}
	return fmt.Sprintf("\x1b[%s38;5;%dm%s\x1b[0m", b, t.c256, text)
}

func (s style) brand(t string) string { return s.paint(toneBrand, true, t) }
func (s style) cmd(t string) string   { return s.paint(toneCmd, false, t) }
func (s style) ok(t string) string    { return s.paint(toneOK, false, t) }
func (s style) warn(t string) string  { return s.paint(toneWarn, false, t) }
func (s style) fail(t string) string  { return s.paint(toneFail, true, t) }

func (s style) dim(t string) string {
	if !s.color || t == "" {
		return t
	}
	return "\x1b[2m" + t + "\x1b[0m"
}

func (s style) bold(t string) string {
	if !s.color || t == "" {
		return t
	}
	return "\x1b[1m" + t + "\x1b[0m"
}

// bannerArt is the laudro wordmark.
var bannerArt = []string{
	" _                 _           ",
	"| | __ _ _   _  __| |_ __ ___  ",
	"| |/ _` | | | |/ _` | '__/ _ \\ ",
	"| | (_| | |_| | (_| | | | (_) |",
	"|_|\\__,_|\\__,_|\\__,_|_|  \\___/ ",
}

// banner is the wordmark and the tagline, for a person at a terminal only.
func (a *app) banner() string {
	var b strings.Builder
	b.WriteString("\n")
	for _, l := range bannerArt {
		b.WriteString("  " + a.out.brand(l) + "\n")
	}
	v := a.d.CurrentVersion
	if v != "" && v[0] >= '0' && v[0] <= '9' {
		v = "v" + v
	}
	b.WriteString("  " + a.out.dim("The backend for restaurant websites · "+v) + "\n\n")
	return b.String()
}

// showBanner says whether stdout is a terminal and the output is text.
func (a *app) showBanner() bool { return a.out.tty && !a.jsonOut }

// next prints the "Next: <command>" line. Extra text after the command stays plain.
func (a *app) next(command, extra string) {
	fmt.Fprintf(a.stdout, "%s %s%s\n", a.out.bold("Next:"), a.out.cmd(command), extra)
}
