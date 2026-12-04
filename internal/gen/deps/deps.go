// Package deps writes the files that the CLI embeds (internal/scaffold/files, internal/packs/files
// and internal/api/manage-openapi.json) from the inputs pinned in deps.json. Each input has exactly
// one source: a local folder (path), an npm package (checked against its integrity before it is
// opened) or a GitHub tag or release asset (checked against its sha256). Run it with
// `go generate ./...`.
package deps

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

// Source says where one input comes from. Exactly one of Path, NPM and GitHub is set.
type Source struct {
	// Path is a local folder, relative to the folder of deps.json (for local work on a template).
	Path string `json:"path,omitempty"`
	// NPM is a package name; Version and Integrity (the registry's SSRI sha512) go with it.
	NPM       string `json:"npm,omitempty"`
	Version   string `json:"version,omitempty"`
	Integrity string `json:"integrity,omitempty"`
	// GitHub is owner/repo; Ref is a tag and SHA256 the hex digest of the tar.gz. With Asset, the
	// tar.gz is that file of the tag's GitHub release; without it, the tag's source archive.
	GitHub string `json:"github,omitempty"`
	Ref    string `json:"ref,omitempty"`
	Asset  string `json:"asset,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
	// Dir is a folder inside the source (for example dist/messages in an npm package).
	Dir string `json:"dir,omitempty"`
}

// VersionSource gives a package version: read from a package folder, or fixed.
type VersionSource struct {
	Path    string `json:"path,omitempty"`
	Version string `json:"version,omitempty"`
}

// VersionSources are the versions that `laudro init` writes into a site.
type VersionSources struct {
	SDK     VersionSource `json:"sdk"`
	SiteKit VersionSource `json:"siteKit"`
}

// Deps is the content of deps.json.
type Deps struct {
	Site      Source `json:"site"`
	Skill     Source `json:"skill"`
	SitePacks Source `json:"sitePacks"`
	// ManageOpenAPI holds manage-openapi.json, the spec of the generated API client.
	ManageOpenAPI Source         `json:"manageOpenAPI"`
	Versions      VersionSources `json:"versions"`
}

// Env holds the download bases, so tests and CI can point them at a local server.
type Env struct {
	NPMRegistry    string
	GitHubBase     string
	GitHubReleases string
	Client         *http.Client
}

// EnvFromOS reads LAUDRO_NPM_REGISTRY, LAUDRO_GITHUB_CODELOAD and LAUDRO_GITHUB_RELEASES, with the
// public defaults.
func EnvFromOS() Env {
	e := Env{
		NPMRegistry:    "https://registry.npmjs.org",
		GitHubBase:     "https://codeload.github.com",
		GitHubReleases: "https://github.com",
		Client:         &http.Client{Timeout: 2 * time.Minute},
	}
	if v := os.Getenv("LAUDRO_GITHUB_RELEASES"); v != "" {
		e.GitHubReleases = v
	}
	if v := os.Getenv("LAUDRO_NPM_REGISTRY"); v != "" {
		e.NPMRegistry = v
	}
	if v := os.Getenv("LAUDRO_GITHUB_CODELOAD"); v != "" {
		e.GitHubBase = v
	}
	return e
}

// Load reads and checks deps.json.
func Load(file string) (Deps, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return Deps{}, err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var d Deps
	if err := dec.Decode(&d); err != nil {
		return Deps{}, fmt.Errorf("%s: %w", file, err)
	}
	for name, s := range map[string]Source{"site": d.Site, "skill": d.Skill, "sitePacks": d.SitePacks, "manageOpenAPI": d.ManageOpenAPI} {
		if err := s.validate(); err != nil {
			return Deps{}, fmt.Errorf("%s: %s: %w", file, name, err)
		}
	}
	for name, v := range map[string]VersionSource{"versions.sdk": d.Versions.SDK, "versions.siteKit": d.Versions.SiteKit} {
		if (v.Path == "") == (v.Version == "") {
			return Deps{}, fmt.Errorf("%s: %s: set exactly one of path and version", file, name)
		}
	}
	return d, nil
}

func (s Source) validate() error {
	kinds := 0
	for _, set := range []bool{s.Path != "", s.NPM != "", s.GitHub != ""} {
		if set {
			kinds++
		}
	}
	if kinds != 1 {
		return fmt.Errorf("set exactly one of path, npm and github")
	}
	switch {
	case s.NPM != "":
		if s.Version == "" || !strings.HasPrefix(s.Integrity, "sha512-") {
			return fmt.Errorf("npm needs version and a sha512 integrity")
		}
		if s.Ref != "" || s.SHA256 != "" || s.Asset != "" {
			return fmt.Errorf("ref, asset and sha256 belong to github")
		}
	case s.GitHub != "":
		if strings.Count(s.GitHub, "/") != 1 || s.Ref == "" || len(s.SHA256) != 64 {
			return fmt.Errorf("github needs owner/repo, ref and a 64-character sha256")
		}
		if s.Version != "" || s.Integrity != "" {
			return fmt.Errorf("version and integrity belong to npm")
		}
		if s.Asset != "" && (strings.ContainsAny(s.Asset, "/\\") || strings.HasPrefix(s.Asset, ".")) {
			return fmt.Errorf("asset must be a plain file name")
		}
	default:
		if s.Version != "" || s.Integrity != "" || s.Ref != "" || s.SHA256 != "" || s.Asset != "" {
			return fmt.Errorf("path takes no version, integrity, ref, asset or sha256")
		}
	}
	return nil
}
