# Changelog

All notable changes to the `laudro` CLI. The format follows
[Keep a Changelog 1.1.0](https://keepachangelog.com/en/1.1.0/), and versions follow
[Semantic Versioning](https://semver.org). Each release is the tag `vX.Y.Z`; its GitHub
release shows the same section as this file.

## [Unreleased]

## [0.4.0] - 2026-12-12

### Added

- `laudro demo flip --resto <id>` marks the first dish of a demo resto sold out (or on sale again)
  and sends the `rb:menus` webhook to your local site, so you can watch the menu page change. Run
  it in the site folder; `--dir` and `--url` work as in `laudro webhook send`. It only changes a
  demo resto.

## [0.3.0] - 2026-12-11

### Changed

- **Breaking:** `--json` output now uses camelCase keys everywhere. If a script reads one of these keys,
  change it to the new name:
  - `default_lang` → `defaultLang`: `laudro resto list --json`, `laudro resto create --json`,
    `laudro lang remove --json` and `laudro lang default --json`.
  - `language_settings` → `languageSettings`: `laudro resto list --json` and
    `laudro resto create --json`. It is now `[]`, not `null`, when the API sends no settings.
  - `secret_source` → `secretSource`: `laudro webhook send --json` when the site answers 401.

  The other keys stay the same. The error object on stderr is still `{"code": ..., "message": ...}`.
  The webhook body that `laudro webhook send` signs and sends to the site does not change: it keeps
  `site_id`.

## Older releases

Releases before 0.3.0 (v0.1.0 to v0.2.97) have no entries here. See their
[GitHub releases](https://github.com/laudro/cli/releases).
