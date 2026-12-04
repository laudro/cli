package cli

// legacyNames maps the npm package names of sites made before the 2026-11 move to the @laudrohq npm
// scope to the names `laudro init` uses now. Those sites keep their old names, so every read of a
// user site (package.json deps, node_modules) must try both. This is the only place that lists them.
var legacyNames = map[string]string{
	"@laudrohq/sdk":      "@cloudexp-io/laudro-sdk",
	"@laudrohq/site-kit": "@cloudexp-io/laudro-site-kit",
}

// packageNames returns the names to look for in a site: the current one, then the legacy one.
func packageNames(pkg string) []string {
	if old, ok := legacyNames[pkg]; ok {
		return []string{pkg, old}
	}
	return []string{pkg}
}

// sitePackageName returns the name the site uses for pkg: the legacy one when the site depends on
// it (or has it installed) and not on the current one, else the current one.
func sitePackageName(pkg string, has func(name string) bool) string {
	for _, n := range packageNames(pkg) {
		if has(n) {
			return n
		}
	}
	return pkg
}
