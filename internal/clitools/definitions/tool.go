package definitions

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

const (
	DefaultTimeoutSeconds = 30
	DefaultMaxOutputBytes = 64 * 1024
)

var (
	toolName  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,63}$`)
	inputName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)
)

type Tool struct {
	Name           string   `json:"name"`
	Description    string   `json:"description,omitempty"`
	Command        string   `json:"command"`
	Args           []string `json:"args,omitempty"`
	Cwd            string   `json:"cwd,omitempty"`
	Inputs         []Input  `json:"inputs,omitempty"`
	TimeoutSeconds int      `json:"timeoutSeconds,omitempty"`
	MaxOutputBytes int      `json:"maxOutputBytes,omitempty"`
}

type Input struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
}

func ValidateName(name string) error {
	if !toolName.MatchString(name) {
		return errors.New("tool name must start with a letter and contain up to 64 letters, digits, underscores, or hyphens")
	}
	return nil
}

// InputReference recognizes an argument composed entirely of a placeholder.
func InputReference(arg string) (string, bool) {
	prefix, found := strings.CutPrefix(arg, "${")
	name, closed := strings.CutSuffix(prefix, "}")
	return name, found && closed
}

func (t Tool) Validate() error {
	if err := ValidateName(t.Name); err != nil {
		return err
	}
	if strings.TrimSpace(t.Command) == "" || strings.ContainsRune(t.Command+t.Cwd, 0) {
		return errors.New("a command is required and command paths must not contain NUL")
	}
	if t.TimeoutSeconds < 0 || t.TimeoutSeconds > 300 {
		return errors.New("timeoutSeconds must be between 0 and 300")
	}
	if t.MaxOutputBytes < 0 || t.MaxOutputBytes > 1024*1024 {
		return errors.New("maxOutputBytes must be between 0 and 1048576")
	}

	inputs := make(map[string]bool, len(t.Inputs))
	for _, in := range t.Inputs {
		if !inputName.MatchString(in.Name) || inputs[in.Name] {
			return fmt.Errorf("invalid or repeated input name %q", in.Name)
		}
		switch in.Type {
		case "string", "integer", "number", "boolean":
		default:
			return fmt.Errorf("input %q must have type string, integer, number, or boolean", in.Name)
		}
		inputs[in.Name] = true
	}
	used := make(map[string]bool, len(inputs))
	for i, arg := range t.Args {
		if strings.ContainsRune(arg, 0) {
			return fmt.Errorf("argument %d contains NUL", i+1)
		}
		if name, ok := InputReference(arg); ok && inputs[name] {
			used[name] = true
		} else if strings.Contains(arg, "${") {
			return fmt.Errorf("argument %d must reference a declared input as a whole argument", i+1)
		}
	}
	for _, in := range t.Inputs {
		if !used[in.Name] {
			return fmt.Errorf("input %q has no argument placeholder", in.Name)
		}
	}
	return nil
}
