package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
)

var (
	groupNamePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,47}$`)
	toolAliasPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
)

type ToolGroup struct {
	Name     string      `json:"name"`
	Disabled bool        `json:"disabled,omitempty"`
	Tools    []GroupTool `json:"tools"`
}

type ToolSource struct {
	Upstream string `json:"upstream"`
	Tool     string `json:"tool"`
}

func (s ToolSource) AggregateName() (string, error) {
	prefix, err := SanitizeServerName(s.Upstream)
	if err != nil {
		return "", err
	}
	if s.Tool == "" {
		return "", errors.New("a source tool name is required")
	}
	return prefix + "_" + s.Tool, nil
}

type GroupTool struct {
	ToolSource
	Alias string `json:"alias,omitempty"`
}

func (t GroupTool) ExposedName(group, aggregateName string) string {
	if t.Alias == "" {
		return aggregateName
	}
	return group + "_" + t.Alias
}

func (g ToolGroup) Validate() error {
	if !groupNamePattern.MatchString(g.Name) {
		return errors.New("group name must start with a lowercase letter and contain up to 48 lowercase letters, digits, or hyphens")
	}
	if len(g.Tools) == 0 {
		return errors.New("select at least one tool")
	}

	sources := make(map[ToolSource]bool, len(g.Tools))
	names := make(map[string]bool, len(g.Tools))
	for _, tool := range g.Tools {
		aggregateName, err := tool.AggregateName()
		if err != nil {
			return fmt.Errorf("invalid source tool: %w", err)
		}
		if sources[tool.ToolSource] {
			return fmt.Errorf("tool %q is selected more than once", aggregateName)
		}
		sources[tool.ToolSource] = true

		name := tool.ExposedName(g.Name, aggregateName)
		if tool.Alias != "" && (!toolAliasPattern.MatchString(tool.Alias) || len(name) > 128) {
			return fmt.Errorf("alias for %q must use letters, digits, dots, underscores, or hyphens and fit in 128 characters with the group prefix", aggregateName)
		}
		if names[name] {
			return fmt.Errorf("tools would share the exposed name %q", name)
		}
		names[name] = true
	}
	return nil
}

func LoadToolGroups(path string) ([]ToolGroup, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var groups []ToolGroup
	if err := decoder.Decode(&groups); err != nil {
		return nil, err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, errors.New("expected a single array of tool groups")
	}
	if err := validateToolGroups(groups); err != nil {
		return nil, err
	}
	return groups, nil
}

func SaveToolGroups(path string, groups []ToolGroup) error {
	if err := validateToolGroups(groups); err != nil {
		return err
	}
	data, err := json.MarshalIndent(groups, "", "  ")
	if err != nil {
		return err
	}

	// Rename within the same directory so readers see a complete 0600 file.
	file, err := os.CreateTemp(filepath.Dir(path), ".mcplug-groups-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(append(data, '\n')); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func validateToolGroups(groups []ToolGroup) error {
	names := make(map[string]bool, len(groups))
	for i, group := range groups {
		if err := group.Validate(); err != nil {
			return fmt.Errorf("tool group %d: %w", i+1, err)
		}
		if names[group.Name] {
			return fmt.Errorf("tool group %q is defined more than once", group.Name)
		}
		names[group.Name] = true
	}
	return nil
}
