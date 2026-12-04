package deps

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// A client site is the client's own code: it must not declare the template's license.
var licenseLine = regexp.MustCompile(`(?m)^ {2}"license": "[^"]*",\n`)

// repoOnly reports whether a top-level file of the template belongs to the template's repo, not to
// a client site: its license, readme, changelog, Renovate and git settings and GitHub workflows.
func repoOnly(name string) bool {
	switch name {
	case "LICENSE", "README.md", "CHANGELOG.md", "renovate.json", ".gitattributes":
		return true
	}
	return strings.HasPrefix(name, ".github/")
}

// checkRanges fails when the site's package.json depends on the sdk or site-kit with a range other
// than ^<version> from deps.json, so versions.json, package.json and pnpm-lock.yaml agree.
func checkRanges(pkg []byte, want map[string]string) error {
	var p struct {
		Dependencies map[string]string `json:"dependencies"`
	}
	if err := json.Unmarshal(pkg, &p); err != nil {
		return fmt.Errorf("site package.json: %w", err)
	}
	for name, v := range want {
		got, ok := p.Dependencies[name]
		if !ok || strings.HasPrefix(got, "workspace:") {
			continue
		}
		if got != "^"+v {
			return fmt.Errorf("site package.json has %s %q, deps.json versions say ^%s", name, got, v)
		}
	}
	return nil
}

// GenerateScaffold writes site/, skill/ and versions.json into out. It collects everything first,
// so a failed download or a failed check leaves out untouched.
func GenerateScaffold(d Deps, base string, env Env, out string) error {
	site, err := fetchTree(d.Site, base, env)
	if err != nil {
		return fmt.Errorf("site: %w", err)
	}
	skill, err := fetchTree(d.Skill, base, env)
	if err != nil {
		return fmt.Errorf("skill: %w", err)
	}
	sdk, err := resolveVersion(d.Versions.SDK, base)
	if err != nil {
		return fmt.Errorf("versions.sdk: %w", err)
	}
	kit, err := resolveVersion(d.Versions.SiteKit, base)
	if err != nil {
		return fmt.Errorf("versions.siteKit: %w", err)
	}
	all := map[string][]byte{}
	for name, b := range site {
		if repoOnly(name) {
			continue
		}
		if name == "package.json" {
			if err := checkRanges(b, map[string]string{"@laudrohq/sdk": sdk, "@laudrohq/site-kit": kit}); err != nil {
				return err
			}
			b = licenseLine.ReplaceAll(b, nil)
		}
		all["site/"+name] = b
	}
	for name, b := range skill {
		if name == "SKILL.md" || strings.HasPrefix(name, "references/") {
			all["skill/"+name] = b
		}
	}
	vb, err := json.MarshalIndent(map[string]string{"sdk": sdk, "siteKit": kit}, "", "  ")
	if err != nil {
		return err
	}
	// Same key order as the old script (sdk, siteKit): a map marshals sorted, which is the same here.
	all["versions.json"] = append(vb, '\n')
	return writeAll(out, all)
}

// GeneratePacks writes the *.json language packs into out.
func GeneratePacks(d Deps, base string, env Env, out string) error {
	src, err := fetchTree(d.SitePacks, base, env)
	if err != nil {
		return fmt.Errorf("sitePacks: %w", err)
	}
	all := map[string][]byte{}
	for name, b := range src {
		if !strings.Contains(name, "/") && strings.HasSuffix(name, ".json") {
			all[name] = b
		}
	}
	if len(all) == 0 {
		return fmt.Errorf("sitePacks: no *.json files")
	}
	return writeAll(out, all)
}

// GenerateOpenAPI writes manage-openapi.json from its source into the file out.
func GenerateOpenAPI(d Deps, base string, env Env, out string) error {
	src, err := fetchTree(d.ManageOpenAPI, base, env)
	if err != nil {
		return fmt.Errorf("manageOpenAPI: %w", err)
	}
	b, ok := src["manage-openapi.json"]
	if !ok {
		return fmt.Errorf("manageOpenAPI: no manage-openapi.json")
	}
	return os.WriteFile(out, b, 0o644)
}

func resolveVersion(v VersionSource, base string) (string, error) {
	if v.Version != "" {
		return v.Version, nil
	}
	b, err := os.ReadFile(filepath.Join(base, filepath.FromSlash(v.Path), "package.json"))
	if err != nil {
		return "", err
	}
	var p struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return "", err
	}
	if p.Version == "" {
		return "", fmt.Errorf("%s/package.json has no version", v.Path)
	}
	return p.Version, nil
}

func writeAll(out string, files map[string][]byte) error {
	if err := os.RemoveAll(out); err != nil {
		return err
	}
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		p := filepath.Join(out, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, files[n], 0o644); err != nil {
			return err
		}
	}
	return os.MkdirAll(out, 0o755)
}
