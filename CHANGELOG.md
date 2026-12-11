# Changelog

## v0.3.0

Breaking: `--json` output now uses camelCase keys everywhere. If a script reads one of these keys,
change it to the new name:

- `default_lang` → `defaultLang`: `laudro resto list --json`, `laudro resto create --json`,
  `laudro lang remove --json` and `laudro lang default --json`.
- `language_settings` → `languageSettings`: `laudro resto list --json` and
  `laudro resto create --json`. It is now `[]`, not `null`, when the API sends no settings.
- `secret_source` → `secretSource`: `laudro webhook send --json` when the site answers 401.

The other keys stay the same. The error object on stderr is still `{"code": ..., "message": ...}`.
The webhook body that `laudro webhook send` signs and sends to the site does not change: it keeps
`site_id`.
