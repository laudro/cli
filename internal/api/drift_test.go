package api

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/laudro/cli/internal/gen/deps"
)

// TestClientIsUpToDate regenerates the client from manage-openapi.json and fails on a diff with
// the committed client.gen.go. Fix it with `go generate ./internal/api`.
func TestClientIsUpToDate(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "client.gen.go")
	cfg, err := os.ReadFile("oapi-codegen.yaml")
	if err != nil {
		t.Fatal(err)
	}
	cfg = bytes.Replace(cfg, []byte("output: client.gen.go"), []byte("output: "+out), 1)
	cfgPath := filepath.Join(dir, "oapi-codegen.yaml")
	if err := os.WriteFile(cfgPath, cfg, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "tool", "oapi-codegen", "-config", cfgPath,
		"manage-openapi.json")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("oapi-codegen failed: %v\n%s", err, b)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("client.gen.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("internal/api/client.gen.go is stale: run `go generate ./internal/api` and commit the result")
	}
}

// TestSpecIsUpToDate fetches manage-openapi.json from the source in deps.json and fails on a diff
// with the committed file. It needs the network; `go test -short` skips it.
func TestSpecIsUpToDate(t *testing.T) {
	if testing.Short() {
		t.Skip("needs the network")
	}
	d, err := deps.Load("../../deps.json")
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "manage-openapi.json")
	if err := deps.GenerateOpenAPI(d, "../..", deps.EnvFromOS(), out); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("manage-openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("internal/api/manage-openapi.json is stale: run `go generate ./internal/api` and commit the result")
	}
}

// TestPinnedContractsHaveDemoToggle checks that deps.json pins the @laudrohq/contracts release with
// the demo toggle-sold-out call that `laudro demo flip` uses, and that the committed spec and the
// client have it.
func TestPinnedContractsHaveDemoToggle(t *testing.T) {
	d, err := deps.Load("../../deps.json")
	if err != nil {
		t.Fatal(err)
	}
	if d.ManageOpenAPI.NPM != "@laudrohq/contracts" || d.ManageOpenAPI.Version != "0.3.0" {
		t.Fatalf("manageOpenAPI pins %s %s, want @laudrohq/contracts 0.3.0", d.ManageOpenAPI.NPM, d.ManageOpenAPI.Version)
	}
	b, err := os.ReadFile("manage-openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths map[string]map[string]struct {
			OperationID string `json:"operationId"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(b, &spec); err != nil {
		t.Fatal(err)
	}
	if got := spec.Paths["/restaurants/{id}/demo/toggle-sold-out"]["post"].OperationID; got != "toggleDemoSoldOut" {
		t.Fatalf("POST /restaurants/{id}/demo/toggle-sold-out has operationId %q, want toggleDemoSoldOut", got)
	}
	var c ClientWithResponsesInterface = &ClientWithResponses{}
	_ = c.ToggleDemoSoldOutWithResponse
}
