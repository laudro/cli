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

// The manage API sends defaultLang, languageSettings and draftUrl next to their deprecated
// snake_case aliases (Go fields ...Snake); an older API sends only the aliases. Read the camelCase
// key first and the alias when the camelCase one is missing.

// firstNonEmpty returns the first of vs that is not "".
func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}

// restoDefaultLang is the default language of a resto: defaultLang, else default_lang.
func restoDefaultLang(r api.ManageRestaurant) string {
	return firstNonEmpty(r.DefaultLang, r.DefaultLangSnake)
}

// restoLangSettings is the language settings of a resto: languageSettings, else language_settings.
func restoLangSettings(r api.ManageRestaurant) []api.LanguageSetting {
	if r.LanguageSettings != nil {
		return r.LanguageSettings
	}
	return r.LanguageSettingsSnake
}

func toRestoOut(r api.ManageRestaurant) restoOut {
	ls := restoLangSettings(r)
	settings := make([]langSettingOut, 0, len(ls))
	for _, s := range ls {
		settings = append(settings, langSettingOut{Lang: s.Lang, Web: s.Web, Console: s.Console})
	}
	return restoOut{
		ID:               r.Id,
		Name:             r.Name,
		Status:           string(r.Status),
		OrganisationID:   r.OrganisationId,
		SitesCount:       r.SitesCount,
		DemoEndsAt:       r.DemoEndsAt,
		DefaultLang:      restoDefaultLang(r),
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
	return langsOut{DefaultLang: firstNonEmpty(l.DefaultLang, l.DefaultLangSnake), Languages: l.Languages}
}
