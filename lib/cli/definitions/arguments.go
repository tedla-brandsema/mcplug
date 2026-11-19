package definitions

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// BindArguments converts typed MCP input into the configured argument vector.
func BindArguments(tool Tool, raw json.RawMessage) ([]string, error) {
	values := map[string]any{}
	if len(raw) > 0 {
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		if err := decoder.Decode(&values); err != nil || values == nil {
			return nil, fmt.Errorf("tool arguments must be an object")
		}
	}
	bound := make(map[string][]string, len(tool.Inputs))
	positional := make(map[string]bool, len(tool.Inputs))
	for _, input := range tool.Inputs {
		positional[input.Name] = input.Flag == ""
		value, exists := values[input.Name]
		if !exists {
			if input.Optional {
				continue
			}
			return nil, fmt.Errorf("required input %q is missing", input.Name)
		}
		arg, valid := scalarArgument(value, input.Type)
		if !valid || strings.ContainsRune(arg, 0) {
			return nil, fmt.Errorf("invalid %s input %q", input.Type, input.Name)
		}
		switch {
		case input.Flag == "":
			bound[input.Name] = []string{arg}
		case input.FlagStyle == FlagSwitch:
			bound[input.Name] = nil
			if arg == "true" {
				bound[input.Name] = []string{input.Flag}
			}
		case input.FlagStyle == FlagEquals:
			bound[input.Name] = []string{input.Flag + "=" + arg}
		default:
			bound[input.Name] = []string{input.Flag, arg}
		}
	}
	if len(values) != len(bound) {
		return nil, fmt.Errorf("tool arguments contain undeclared inputs")
	}
	args := make([]string, 0, len(tool.Args))
	var missingPosition string
	for _, arg := range tool.Args {
		if name, ok := InputReference(arg); ok {
			entries, supplied := bound[name]
			if positional[name] {
				if !supplied && missingPosition == "" {
					missingPosition = name
				}
				if supplied && missingPosition != "" {
					return nil, fmt.Errorf("supply positional input %q before %q", missingPosition, name)
				}
			}
			args = append(args, entries...)
		} else {
			args = append(args, arg)
		}
	}
	return args, nil
}

func scalarArgument(value any, kind string) (string, bool) {
	switch v := value.(type) {
	case string:
		return v, kind == "string"
	case bool:
		return fmt.Sprint(v), kind == "boolean"
	case json.Number:
		number := v.String()
		return number, kind == "number" || (kind == "integer" && !strings.ContainsAny(number, ".eE"))
	default:
		return "", false
	}
}
