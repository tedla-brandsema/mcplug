package definitions

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDefinitionValidation(t *testing.T) {
	for _, tt := range []struct {
		name   string
		change func(*Tool)
		valid  bool
	}{
		{"configured operation", func(*Tool) {}, true},
		{"invalid name", func(tool *Tool) { tool.Name = "bad/name" }, false},
		{"missing executable", func(tool *Tool) { tool.Command = "" }, false},
		{"undeclared placeholder", func(tool *Tool) { tool.Args = []string{"${unknown}"} }, false},
		{"embedded placeholder", func(tool *Tool) { tool.Args = []string{"--value=${value}"} }, false},
		{"unused input", func(tool *Tool) { tool.Args = nil }, false},
		{"duplicate input", func(tool *Tool) { tool.Inputs = append(tool.Inputs, tool.Inputs[0]) }, false},
		{"invalid input type", func(tool *Tool) { tool.Inputs[0].Type = "array" }, false},
		{"too much output", func(tool *Tool) { tool.MaxOutputBytes = 1024*1024 + 1 }, false},
		{"invalid timeout", func(tool *Tool) { tool.TimeoutSeconds = -1 }, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tool := Tool{Name: "echo", Command: "echo", Args: []string{"${value}"}, Inputs: []Input{{Name: "value", Type: "string"}}}
			tt.change(&tool)
			if err := tool.Validate(); (err == nil) != tt.valid {
				t.Fatalf("Validate() = %v, valid = %v", err, tt.valid)
			}
		})
	}
}

func TestStoreDraftPublicationLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cli.json")
	editor := NewStore(path)
	read := func() State {
		t.Helper()
		state, err := NewStore(path).Load()
		if err != nil {
			t.Fatal(err)
		}
		return state
	}
	if state := read(); state.Revision != 0 || len(state.Published) != 0 {
		t.Fatalf("missing file state = %+v", state)
	}
	tool := Tool{Name: "hello", Command: "echo", Args: []string{"hi"}}
	if err := editor.SaveDraft(tool, true); err != nil {
		t.Fatal(err)
	}
	if state := read(); state.Revision != 0 || len(state.Published) != 0 || state.Drafts["hello"].Command != "echo" {
		t.Fatalf("draft state = %+v", state)
	}
	if err := editor.SaveDraft(tool, true); !errors.Is(err, ErrExists) {
		t.Fatalf("duplicate creation = %v", err)
	}
	if err := editor.Publish("hello"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("store mode = %o", info.Mode().Perm())
	}
	tool.Command = ""
	if err := editor.SaveDraft(tool, false); err != nil {
		t.Fatal(err)
	}
	var invalid ValidationError
	if err := editor.Publish("hello"); !errors.As(err, &invalid) {
		t.Fatalf("publishing invalid draft = %v", err)
	}
	if state := read(); state.Revision != 1 || state.Published["hello"].Command != "echo" {
		t.Fatalf("failed publication replaced the active tool: %+v", state)
	}
	if err := editor.Unpublish("hello"); err != nil {
		t.Fatal(err)
	}
	if state := read(); state.Revision != 2 || len(state.Published) != 0 || len(state.Drafts) != 1 {
		t.Fatalf("unpublished state = %+v", state)
	}
}
