package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestToolGroupValidate(t *testing.T) {
	member := func(upstream, tool, alias string) GroupTool {
		return GroupTool{ToolSource: ToolSource{Upstream: upstream, Tool: tool}, Alias: alias}
	}
	for _, tt := range []struct {
		name  string
		group ToolGroup
		want  string
	}{
		{"valid", ToolGroup{Name: "work-tools", Tools: []GroupTool{member("one", "echo", "say.hi"), member("two", "echo", "")}}, ""},
		{"invalid name", ToolGroup{Name: "Work/tools", Tools: []GroupTool{member("one", "echo", "")}}, "group name"},
		{"no tools", ToolGroup{Name: "work"}, "select at least one"},
		{"missing upstream", ToolGroup{Name: "work", Tools: []GroupTool{member("", "echo", "")}}, "invalid source tool"},
		{"missing tool name", ToolGroup{Name: "work", Tools: []GroupTool{member("one", "", "")}}, "source tool name is required"},
		{"duplicate source", ToolGroup{Name: "work", Tools: []GroupTool{member("one", "echo", ""), member("one", "echo", "other")}}, "selected more than once"},
		{"invalid alias", ToolGroup{Name: "work", Tools: []GroupTool{member("one", "echo", "contains spaces")}}, "alias for"},
		{"alias exceeds exposed name limit", ToolGroup{Name: "work", Tools: []GroupTool{member("one", "echo", strings.Repeat("a", 124))}}, "128 characters"},
		{"duplicate alias", ToolGroup{Name: "work", Tools: []GroupTool{member("one", "echo", "echo"), member("two", "echo", "echo")}}, "work_echo"},
		{"alias matches original", ToolGroup{Name: "work", Tools: []GroupTool{member("one", "echo", "echo"), member("work", "echo", "")}}, "work_echo"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.group.Validate()
			if tt.want == "" {
				if err != nil {
					t.Fatalf("Validate: %v", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Validate: %v, want %q", err, tt.want)
			}
		})
	}
}

func TestToolGroupFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mcplug.cfg.json.groups.json")
	if groups, err := LoadToolGroups(path); err != nil || len(groups) != 0 {
		t.Fatalf("load missing file = %v, %v", groups, err)
	}
	want := []ToolGroup{{Name: "work", Disabled: true, Tools: []GroupTool{{
		ToolSource: ToolSource{Upstream: "example", Tool: "echo"}, Alias: "repeat",
	}}}}
	if err := SaveToolGroups(path, want); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("group file mode = %o, want 600", info.Mode().Perm())
	}
	if err := SaveToolGroups(path, append(want, want[0])); err == nil {
		t.Fatal("saved duplicate groups")
	}
	if got, err := LoadToolGroups(path); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("LoadToolGroups = %v, %v, want %v", got, err, want)
	}
}

func TestLoadToolGroupsRejectsInvalidFile(t *testing.T) {
	for _, tt := range []struct {
		name string
		data string
	}{
		{"malformed", `[{]`},
		{"trailing document", `[] []`},
		{"unknown field", `[{"name":"work","tools":[{"upstream":"up","tool":"echo","alis":"repeat"}]}]`},
		{"duplicate group", `[{"name":"work","tools":[{"upstream":"up","tool":"echo"}]},{"name":"work","tools":[{"upstream":"up","tool":"echo"}]}]`},
		{"invalid definition", `[{"name":"work","tools":[]}]`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "groups.json")
			if err := os.WriteFile(path, []byte(tt.data), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := LoadToolGroups(path); err == nil {
				t.Fatal("loaded invalid group file")
			}
		})
	}
}
