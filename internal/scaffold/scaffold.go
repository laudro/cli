// Package scaffold holds the files `laudro init` writes: the unstyled site (laudro/site-base),
// the agent skill (@laudrohq/skill) and the versions of the packages the site depends on.
// The files are written here by `go generate` (inputs in deps.json); a test fails when they are out of date.
package scaffold

import (
	"embed"
	"encoding/json"
	"io/fs"
)

//go:generate go run ../gen/deps/cmd -kind scaffold -out files

//go:embed all:files
var files embed.FS

// Versions are the published versions the generated site depends on.
type Versions struct {
	SDK     string `json:"sdk"`
	SiteKit string `json:"siteKit"`
}

// Site is the site template, rooted at the site folder.
func Site() (fs.FS, error) { return fs.Sub(files, "files/site") }

// Skill is the Laudro agent skill, rooted at the skill folder (it holds SKILL.md).
func Skill() (fs.FS, error) { return fs.Sub(files, "files/skill") }

// EmbeddedVersions reads the versions file written by the generator.
func EmbeddedVersions() (Versions, error) {
	var v Versions
	b, err := files.ReadFile("files/versions.json")
	if err != nil {
		return v, err
	}
	err = json.Unmarshal(b, &v)
	return v, err
}
