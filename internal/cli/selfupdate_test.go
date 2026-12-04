package cli

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type selfEnv struct {
	t        *testing.T
	srv      *httptest.Server
	dir      string
	exe      string
	tag      string
	goos     string
	goarch   string
	files    map[string][]byte // served at /dl/<name>
	assets   []string          // asset names listed in the release JSON
	checksum string            // checksums.txt body; empty = computed from files
	current  string
	relURL   string
	tty      bool
	status   int // release list status; 0 = 200
}

func tarGz(t *testing.T, name string, body []byte) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body))}); err != nil {
		t.Fatal(err)
	}
	_, _ = tw.Write(body)
	_ = tw.Close()
	_ = gz.Close()
	return buf.Bytes()
}

func zipOf(t *testing.T, name string, body []byte) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write(body)
	_ = zw.Close()
	return buf.Bytes()
}

func newSelf(t *testing.T, goos string) *selfEnv {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &selfEnv{t: t, dir: dir, tag: "v0.3.0", goos: goos, goarch: "amd64", files: map[string][]byte{}, current: "0.2.0"}
	s.exe = filepath.Join(s.dir, "laudro")
	if goos == "windows" {
		s.exe += ".exe"
	}
	if err := os.WriteFile(s.exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	asset := "laudro_" + goos + "_amd64.tar.gz"
	bin := "laudro"
	data := tarGz(t, bin, []byte("NEW"))
	if goos == "windows" {
		asset = "laudro_windows_amd64.zip"
		bin = "laudro.exe"
		data = zipOf(t, bin, []byte("NEW"))
	}
	s.files[asset] = data
	s.assets = []string{asset, "checksums.txt"}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/dl/") {
			name := strings.TrimPrefix(r.URL.Path, "/dl/")
			if name == "checksums.txt" {
				_, _ = w.Write([]byte(s.sums()))
				return
			}
			if b, ok := s.files[name]; ok {
				_, _ = w.Write(b)
				return
			}
			http.NotFound(w, r)
			return
		}
		if s.status != 0 {
			w.WriteHeader(s.status)
			return
		}
		type a struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		}
		var as []a
		for _, n := range s.assets {
			as = append(as, a{n, s.srv.URL + "/dl/" + n})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": s.tag, "assets": as})
	}))
	t.Cleanup(s.srv.Close)
	return s
}

func (s *selfEnv) sums() string {
	if s.checksum != "" {
		return s.checksum
	}
	var b strings.Builder
	for n, d := range s.files {
		h := sha256.Sum256(d)
		fmt.Fprintf(&b, "%s  %s\n", hex.EncodeToString(h[:]), n)
	}
	return b.String()
}

func (s *selfEnv) run(args ...string) (int, string, string) {
	rel := s.srv.URL
	if s.relURL != "" {
		rel = s.relURL
	}
	if s.relURL == "none" {
		rel = ""
	}
	d := Deps{
		Getenv:         func(string) string { return "" },
		HTTP:           s.srv.Client(),
		ReleasesURL:    rel,
		InstallURL:     "https://dev.example.com/install.sh",
		CurrentVersion: s.current,
		ConfigDir:      s.dir,
		IsTerminal:     func() bool { return s.tty },
		Executable:     func() (string, error) { return s.exe, nil },
		GOOS:           s.goos,
		GOARCH:         s.goarch,
	}
	var out, errb bytes.Buffer
	code := ExecuteWith(d, args, &out, &errb)
	return code, out.String(), errb.String()
}

func (s *selfEnv) exeContent() string {
	b, err := os.ReadFile(s.exe)
	if err != nil {
		s.t.Fatal(err)
	}
	return string(b)
}

func (s *selfEnv) noTemps() {
	ents, _ := os.ReadDir(s.dir)
	for _, e := range ents {
		if strings.Contains(e.Name(), ".tmp") || strings.Contains(e.Name(), "laudro-update") {
			s.t.Fatalf("temp file left: %s", e.Name())
		}
	}
}

func TestSelfUpdateReplacesBinary(t *testing.T) {
	s := newSelf(t, "linux")
	code, out, errb := s.run("update")
	if code != 0 || out != "Updated laudro from 0.2.0 to 0.3.0.\n" || errb != "" {
		t.Fatalf("code=%d out=%q err=%q", code, out, errb)
	}
	if s.exeContent() != "NEW" {
		t.Fatal("binary not replaced")
	}
	fi, _ := os.Stat(s.exe)
	if fi.Mode().Perm() != 0o755 {
		t.Fatalf("mode %v", fi.Mode())
	}
	s.noTemps()
}

func TestSelfUpdateJSON(t *testing.T) {
	s := newSelf(t, "linux")
	code, out, _ := s.run("update", "--json")
	var got map[string]any
	if code != 0 || json.Unmarshal([]byte(out), &got) != nil {
		t.Fatalf("code=%d out=%q", code, out)
	}
	if got["updated"] != true || got["from"] != "0.2.0" || got["to"] != "0.3.0" || got["path"] != s.exe {
		t.Fatalf("%v", got)
	}
}

func TestSelfUpdateSameVersion(t *testing.T) {
	s := newSelf(t, "linux")
	s.tag = "v0.2.0"
	code, out, _ := s.run("update")
	if code != 0 || out != "laudro 0.2.0 is the newest version.\n" || s.exeContent() != "old" {
		t.Fatalf("code=%d out=%q", code, out)
	}
	s.tag = "v0.1.0"
	code, out, _ = s.run("update", "--json")
	if code != 0 || !strings.Contains(out, `"updated":false`) || s.exeContent() != "old" {
		t.Fatalf("downgrade: code=%d out=%q", code, out)
	}
}

func TestSelfUpdateRefusals(t *testing.T) {
	t.Run("dev build", func(t *testing.T) {
		s := newSelf(t, "linux")
		s.current = "dev"
		code, _, errb := s.run("update")
		if code != 1 || !strings.Contains(errb, "source build (version dev)") || !strings.Contains(errb, "curl -fsSL https://dev.example.com/install.sh | sh") || s.exeContent() != "old" {
			t.Fatalf("code=%d err=%q", code, errb)
		}
		_, _, errb = s.run("update", "--json")
		if !strings.Contains(errb, `"code":"update_unavailable"`) {
			t.Fatalf("err=%q", errb)
		}
	})
	t.Run("no releases url", func(t *testing.T) {
		s := newSelf(t, "linux")
		s.relURL = "none"
		// withDefaults fills an empty URL from the build; the test build has none.
		code, _, errb := s.run("update")
		if code != 1 || !strings.Contains(errb, "source build") {
			t.Fatalf("code=%d err=%q", code, errb)
		}
	})
}

func TestSelfUpdateChecksum(t *testing.T) {
	t.Run("mismatch", func(t *testing.T) {
		s := newSelf(t, "linux")
		s.checksum = strings.Repeat("0", 64) + "  laudro_linux_amd64.tar.gz\n"
		code, _, errb := s.run("update")
		if code != 1 || !strings.Contains(errb, "checksum") || s.exeContent() != "old" {
			t.Fatalf("code=%d err=%q", code, errb)
		}
		s.noTemps()
	})
	t.Run("no line", func(t *testing.T) {
		s := newSelf(t, "linux")
		s.checksum = strings.Repeat("0", 64) + "  other.tar.gz\n"
		code, _, errb := s.run("update")
		if code != 1 || !strings.Contains(errb, "checksum") || s.exeContent() != "old" {
			t.Fatalf("code=%d err=%q", code, errb)
		}
	})
}

func TestSelfUpdateMissingAsset(t *testing.T) {
	s := newSelf(t, "linux")
	s.goarch = "arm64"
	code, _, errb := s.run("update")
	if code != 1 || !strings.Contains(errb, "No laudro build for linux/arm64 in release v0.3.0.") || s.exeContent() != "old" {
		t.Fatalf("code=%d err=%q", code, errb)
	}
}

func TestSelfUpdateWindowsZip(t *testing.T) {
	s := newSelf(t, "windows")
	if err := os.WriteFile(s.exe+".old", []byte("older"), 0o755); err != nil {
		t.Fatal(err)
	}
	code, out, errb := s.run("update")
	if code != 0 || out != "Updated laudro from 0.2.0 to 0.3.0.\n" {
		t.Fatalf("code=%d out=%q err=%q", code, out, errb)
	}
	if s.exeContent() != "NEW" {
		t.Fatal("binary not replaced")
	}
	b, err := os.ReadFile(s.exe + ".old")
	if err != nil || string(b) != "old" {
		t.Fatalf("old=%q err=%v", b, err)
	}
	s.noTemps()
}

func TestSelfUpdateNotWritable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write anywhere")
	}
	s := newSelf(t, "linux")
	if err := os.Chmod(s.dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(s.dir, 0o700) })
	code, _, errb := s.run("update")
	want := "laudro update cannot write to " + s.dir + ". Run the install command again: curl -fsSL https://dev.example.com/install.sh | sh"
	if code != 1 || !strings.Contains(errb, want) || s.exeContent() != "old" {
		t.Fatalf("code=%d err=%q", code, errb)
	}
}

func TestSelfUpdateRejectsInsecureAssetURL(t *testing.T) {
	rel := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"tag_name":"v0.3.0","assets":[{"name":"laudro_linux_amd64.tar.gz","browser_download_url":"http://example.com/a"},{"name":"checksums.txt","browser_download_url":"http://example.com/c"}]}`))
	}))
	defer rel.Close()
	s := newSelf(t, "linux")
	s.relURL = rel.URL
	d := Deps{Getenv: func(string) string { return "" }, HTTP: rel.Client(), ReleasesURL: rel.URL, InstallURL: "https://dev.example.com/install.sh",
		CurrentVersion: "0.2.0", ConfigDir: s.dir, IsTerminal: func() bool { return false },
		Executable: func() (string, error) { return s.exe, nil }, GOOS: "linux", GOARCH: "amd64"}
	var out, errb bytes.Buffer
	code := ExecuteWith(d, []string{"update"}, &out, &errb)
	if code != 1 || !strings.Contains(errb.String(), "https") || s.exeContent() != "old" {
		t.Fatalf("code=%d err=%q", code, errb.String())
	}
}

func TestNoNoticeDuringUpdate(t *testing.T) {
	s := newSelf(t, "linux")
	s.tty = true
	_, _, errb := s.run("update")
	if errb != "" {
		t.Fatalf("err=%q", errb)
	}
	s2 := newSelf(t, "linux")
	s2.tty = true
	s2.tag = "v0.2.0"
	_, _, errb = s2.run("update")
	if errb != "" {
		t.Fatalf("err=%q", errb)
	}
}

func TestRedirectPolicy(t *testing.T) {
	mk := func(u string) *http.Request {
		r, _ := http.NewRequest(http.MethodGet, u, nil)
		return r
	}
	httpsPol := redirectPolicy("https://api.github.com/repos/o/r/releases/latest")
	if err := httpsPol(mk("http://example.com/a"), nil); err == nil {
		t.Fatal("http redirect allowed")
	}
	if err := httpsPol(mk("https://example.com/a"), nil); err != nil {
		t.Fatal(err)
	}
	httpPol := redirectPolicy("http://127.0.0.1:1")
	if err := httpPol(mk("http://127.0.0.1:2/a"), nil); err != nil {
		t.Fatal(err)
	}
	if err := httpsPol(mk("https://example.com/a"), make([]*http.Request, 10)); err == nil {
		t.Fatal("too many redirects allowed")
	}
}

func TestSelfUpdateZipOnlyRegularFile(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	h := &zip.FileHeader{Name: "laudro.exe"}
	h.SetMode(os.ModeSymlink | 0o777)
	w, _ := zw.CreateHeader(h)
	_, _ = w.Write([]byte("/etc/passwd"))
	_ = zw.Close()
	if _, err := extract(buf.Bytes(), true, "laudro.exe"); err == nil {
		t.Fatal("symlink entry accepted")
	}
	if b, err := extract(zipOf(t, "laudro.exe", []byte("X")), true, "laudro.exe"); err != nil || string(b) != "X" {
		t.Fatalf("%q %v", b, err)
	}
}

func TestSelfUpdateUnresolvablePath(t *testing.T) {
	s := newSelf(t, "linux")
	s.exe = filepath.Join(s.dir, "missing", "laudro")
	code, _, errb := s.run("update")
	if code != 1 || !strings.Contains(errb, "Cannot resolve the laudro file") {
		t.Fatalf("code=%d err=%q", code, errb)
	}
}

func TestReleasesPage(t *testing.T) {
	if got := releasesPage("https://api.github.com/repos/o/r/releases/latest"); got != "https://github.com/o/r/releases/latest" {
		t.Fatal(got)
	}
	for _, u := range []string{"http://127.0.0.1:5/x", "", "https://api.github.com/repos/o/r/releases"} {
		if got := releasesPage(u); got != "" {
			t.Fatalf("%q -> %q", u, got)
		}
	}
}

func TestSelfUpdateWindowsHints(t *testing.T) {
	a := &app{d: Deps{GOOS: "windows", GOARCH: "amd64", ReleasesURL: "https://api.github.com/repos/o/r/releases/latest", InstallURL: "https://dev.example.com/install.sh"}}
	want := "Download laudro_windows_amd64.zip from https://github.com/o/r/releases/latest and replace laudro.exe."
	if got := a.installHint(); got != want {
		t.Fatal(got)
	}
	a.d.ReleasesURL = "http://127.0.0.1:5/x"
	want = "Download laudro_windows_amd64.zip from the latest laudro-cli release on GitHub and replace laudro.exe."
	if got := a.installHint(); got != want {
		t.Fatal(got)
	}
	if err := a.replace(filepath.Join(t.TempDir(), "missing", "laudro.exe"), []byte("x"), true); err == nil ||
		!strings.Contains(err.Error(), "could not replace laudro.exe (it may be in use or the folder is not writable)") ||
		!strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "curl") {
		t.Fatalf("%v", err)
	}
}

func TestSelfUpdateRateLimit(t *testing.T) {
	for _, st := range []int{403, 429} {
		s := newSelf(t, "linux")
		s.status = st
		code, _, errb := s.run("update")
		if code != 1 || !strings.Contains(errb, "GitHub refused the request (rate limit). Try again in an hour, or curl -fsSL https://dev.example.com/install.sh | sh") || s.exeContent() != "old" {
			t.Fatalf("%d: code=%d err=%q", st, code, errb)
		}
	}
}

func TestSelfUpdateChecksumsTooBig(t *testing.T) {
	s := newSelf(t, "linux")
	s.checksum = strings.Repeat("a", 2<<20)
	code, _, errb := s.run("update")
	if code != 1 || !strings.Contains(errb, "too big") || s.exeContent() != "old" {
		t.Fatalf("code=%d err=%q", code, errb)
	}
}

func TestIsUpdateCmdSkipsFlagValue(t *testing.T) {
	if !isUpdateCmd([]string{"--api-url", "http://x", "update"}) || !isUpdateCmd([]string{"--api-url=http://x", "update"}) {
		t.Fatal("update not detected")
	}
	if isUpdateCmd([]string{"--api-url", "update", "whoami"}) {
		t.Fatal("flag value taken as command")
	}
	s := newSelf(t, "linux")
	s.tty = true
	_, _, errb := s.run("--api-url", "http://x", "update")
	if errb != "" {
		t.Fatalf("err=%q", errb)
	}
}
