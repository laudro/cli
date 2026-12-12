// Package api is the generated client for /manage/v1. Do not edit client.gen.go or
// manage-openapi.json: run `go generate ./internal/api`. The spec comes from the npm package
// @laudrohq/contracts, pinned in deps.json.
//
// overlay.yaml (named in oapi-codegen.yaml) gives the deprecated snake_case aliases of the spec
// (default_lang, language_settings, draft_url) their own Go names (DefaultLangSnake, ...): they sit
// next to their camelCase twins, and both would get the same Go field name. The CLI reads the
// camelCase field first and the alias when an older API sends only that.
package api

//go:generate go run ../gen/deps/cmd -kind openapi -out manage-openapi.json
//go:generate go tool oapi-codegen -config oapi-codegen.yaml manage-openapi.json
