// Package version holds the build information, set with -ldflags -X at release time.
package version

var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
	// APIURL is the default api url. Releases set it with -ldflags -X; the source default is local.
	APIURL = "http://localhost:3100"
	// ReleasesURL is the GitHub "latest release" API URL for the update notice. Empty in source builds: no check runs.
	ReleasesURL = ""
	// InstallURL is the install.sh URL the update notice and the cli_outdated error point to.
	InstallURL = ""
)
