package cli

import (
	"time"

	"github.com/google/uuid"

	"github.com/laudro/cli/internal/api"
)

// The --json output of the CLI uses camelCase keys (ENG-15). The generated api types carry the
// wire names of the manage API, some of them snake_case, so a command never prints one of them
// as it is: it prints one of the types here.

// restoOut is a resto in `resto list --json` and `resto create --json`.
type restoOut struct {
	ID               uuid.UUID        `json:"id"`
	Name             string           `json:"name"`
	Status           string           `json:"status"`
	OrganisationID   uuid.UUID        `json:"organisationId"`
	SitesCount       int              `json:"sitesCount"`
	DemoEndsAt       *time.Time       `json:"demoEndsAt"`
	DefaultLang      string           `json:"defaultLang"`
	Languages        []string         `json:"languages"`
	LanguageSettings []langSettingOut `json:"languageSettings"`
}

// langSettingOut is one entry of restoOut.LanguageSettings.
type langSettingOut struct {
	Lang    string `json:"lang"`
	Web     bool   `json:"web"`
	Console bool   `json:"console"`
}

// langsOut is the languages of a resto in `lang remove --json` and `lang default --json`.
type langsOut struct {
	DefaultLang string   `json:"defaultLang"`
	Languages   []string `json:"languages"`
}

func toRestoOut(r api.ManageRestaurant) restoOut {
	settings := make([]langSettingOut, 0, len(r.LanguageSettings))
	for _, s := range r.LanguageSettings {
		settings = append(settings, langSettingOut{Lang: s.Lang, Web: s.Web, Console: s.Console})
	}
	return restoOut{
		ID:               r.Id,
		Name:             r.Name,
		Status:           string(r.Status),
		OrganisationID:   r.OrganisationId,
		SitesCount:       r.SitesCount,
		DemoEndsAt:       r.DemoEndsAt,
		DefaultLang:      r.DefaultLang,
		Languages:        r.Languages,
		LanguageSettings: settings,
	}
}

func toRestosOut(rs []api.ManageRestaurant) []restoOut {
	out := make([]restoOut, 0, len(rs))
	for _, r := range rs {
		out = append(out, toRestoOut(r))
	}
	return out
}

func toLangsOut(l api.LanguagesResponse) langsOut {
	return langsOut{DefaultLang: l.DefaultLang, Languages: l.Languages}
}
