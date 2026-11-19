package editor

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/tedla-brandsema/mcplug/lib/cli/definitions"
	"github.com/tedla-brandsema/mcplug/lib/core/adminui"
)

func TestCLIImportFromHelpCreatesEditableDrafts(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the executable help fixture is a POSIX script")
	}
	dir := t.TempDir()
	executable := filepath.Join(dir, "fixture")
	const script = `#!/bin/sh
printf '%s\n' "$*" >> probes
case "$*" in
  --help) printf 'Usage: fixture COMMAND\n\nCommands:\n  print  Show <tag> values\n  list   List sources\n';;
  'print --help') printf 'Usage: fixture print <item>\n\nOptions:\n  --format=FORMAT  Output format\n  --verbose        Print extra detail\n';;
  'list --help') printf 'Usage: fixture list\n';;
  *) exit 1;;
esac
`
	if err := os.WriteFile(executable, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "tools.json")
	store := definitions.NewStore(path)
	handler := adminui.Protect("127.0.0.1:8080", CLITools(CLIToolsOptions{DefinitionsPath: path}, slog.New(slog.DiscardHandler)))
	request := func(method, path string, form url.Values, origin string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, "http://127.0.0.1:8080/api/cli-tools"+path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s %s status = %d, want %d. Body: %s", method, path, res.Code, want, res.Body.String())
		}
		return res.Body.String()
	}
	decode := func(page string) cliImportView {
		t.Helper()
		var view cliImportView
		if err := json.Unmarshal([]byte(page), &view); err != nil {
			t.Fatal(err)
		}
		return view
	}
	page := request(http.MethodGet, "/import/", nil, "", http.StatusOK)
	token := decode(page).Token
	if token == "" {
		t.Fatal("no CSRF token")
	}
	form := url.Values{"executable": {executable}, "cwd": {dir}}
	request(http.MethodPost, "/import/", form, "", http.StatusForbidden)
	form.Set("csrf", token)
	request(http.MethodPost, "/import/", form, "https://example.com", http.StatusForbidden)
	if _, err := os.Stat(filepath.Join(dir, "probes")); !os.IsNotExist(err) {
		t.Fatalf("unauthorized request probed the executable: %v", err)
	}
	page = request(http.MethodPost, "/import/", form, "", http.StatusOK)
	if !strings.Contains(page, `Show \u003ctag\u003e values`) || strings.Contains(page, "Show <tag> values") {
		t.Fatalf("discovery did not escape tool help: %s", page)
	}
	candidates := decode(page).Commands
	if len(candidates) != 2 {
		t.Fatalf("got %d discovered tool candidates: %s", len(candidates), page)
	}
	state, err := store.Load()
	if err != nil || len(state.Drafts) != 0 {
		t.Fatalf("inspection wrote drafts: %+v, %v", state, err)
	}
	saved := url.Values{"csrf": {token}}
	for _, candidate := range candidates {
		payload, err := json.Marshal(candidate.Tool)
		if err != nil {
			t.Fatal(err)
		}
		if candidate.Tool.Args[0] == "print" {
			saved.Set("name-"+candidate.Tool.Name, "print_values")
		}
		saved.Add("tool", string(payload))
	}
	page = request(http.MethodPost, "/import/drafts", saved, "", http.StatusOK)
	if !slices.Contains(decode(page).Saved, "print_values") {
		t.Fatalf("import result did not return edited tool name: %s", page)
	}
	state, err = store.Load()
	if err != nil || len(state.Drafts) != 2 || state.Revision != 0 || len(state.Published) != 0 {
		t.Fatalf("unexpected imported state: %+v, %v", state, err)
	}
	created := state.Drafts["print_values"]
	want := []string{"print", "--format=one value", "--verbose", "item"}
	argv, err := definitions.BindArguments(created, []byte(`{"format":"one value","verbose":true,"item":"item"}`))
	if err != nil || !slices.Equal(argv, want) {
		t.Fatalf("imported argument binding = %v, %v, want %v", argv, err, want)
	}

	edit := url.Values{
		"csrf": {token}, "command": {created.Command}, "description": {"Edited help"},
		"args": {listJSON(created.Args)}, "inputs": {listJSON(created.Inputs)},
	}
	request(http.MethodPost, "/print_values/draft", edit, "", http.StatusSeeOther)
	page = request(http.MethodPost, "/import/drafts", saved, "", http.StatusUnprocessableEntity)
	if !slices.ContainsFunc(decode(page).Commands, func(candidate cliCandidate) bool {
		return candidate.ProposedName == "print_values" && candidate.Selected
	}) {
		t.Fatal("draft collision discarded the selected command or edited name")
	}
	state, err = store.Load()
	if err != nil || state.Drafts["print_values"].Description != "Edited help" {
		t.Fatalf("repeated import replaced the edited draft: %+v, %v", state, err)
	}
}
