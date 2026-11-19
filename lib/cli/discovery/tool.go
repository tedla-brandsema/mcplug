package discovery

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/tedla-brandsema/mcplug/lib/cli/definitions"
)

func compileTool(tool definitions.Tool, doc documentation, notices []string) (definitions.Tool, []string) {
	path := append([]string(nil), tool.Args...)
	usage, _ := subcommandUsage(doc, strings.TrimSuffix(filepath.Base(tool.Command), ".exe"), path)
	parts := strings.TrimSpace(usage)
	candidates := usagePart.FindAllString(parts, -1)
	positionals, delimiter, repeated := positionalInputs(candidates, doc.arguments)
	if repeated {
		notices = append(notices, "Repeatable positional arguments are represented by a single input. Review the usage before publishing.")
	}

	names := make(map[string]bool)
	options := append([]option(nil), doc.options...)
	for _, part := range candidates {
		clean := strings.TrimSuffix(strings.TrimPrefix(part, "["), "]")
		if entry, ok := parseOption(clean); ok {
			options = append(options, entry)
		}
	}
	flags := make(map[string]bool)
	optionalOperand := false
	for _, opt := range options {
		if flags[opt.flag] {
			continue
		}
		flags[opt.flag] = true
		for _, alias := range opt.aliases {
			flags[alias] = true
		}
		name := uniqueName(normalizeInputName(opt.flag), names)
		input := definitions.Input{
			Name: name, Type: operandType(opt.operand), Description: opt.description,
			Optional: !strings.Contains(strings.ToLower(opt.description), "[required]"),
			Flag:     opt.flag, FlagStyle: opt.style,
		}
		if opt.style == "switch" {
			input.Type = "boolean"
			input.Optional = true
		}
		optionalOperand = optionalOperand || opt.optionalOperand
		addInput(&tool, input)
	}
	if optionalOperand {
		notices = append(notices, "Flags with an optional operand were imported in their value-taking form. Review any bare flag usage in the help.")
	}
	if delimiter && len(positionals) > 0 {
		tool.Args = append(tool.Args, "--")
	}
	hasOptional := false
	warnedOptional := false
	for _, input := range positionals {
		if hasOptional && !input.Optional && !warnedOptional {
			notices = append(notices, "An optional positional input comes before a required one. Check the CLI's argument order before publishing.")
			warnedOptional = true
		}
		hasOptional = hasOptional || input.Optional
		input.Name = uniqueName(input.Name, names)
		addInput(&tool, input)
	}
	return tool, notices
}

func subcommandUsage(doc documentation, program string, path []string) (string, bool) {
	for _, usage := range append([]string{doc.usage}, doc.otherUsage...) {
		if args, matched := commandUsage(usage, program, path); matched {
			return args, true
		}
		if len(path) > 0 {
			if args, matched := commandUsage(usage, path[len(path)-1], nil); matched {
				return args, true
			}
		}
	}
	return "", false
}

func commandUsage(usage, program string, path []string) (string, bool) {
	target := append([]string{program}, path...)
	remaining := strings.TrimSpace(usage)
	for i, expected := range target {
		if program == "git" && i > 1 {
			remaining = strings.TrimPrefix(skipGitLeadingFlags(remaining), "[")
		}
		end := strings.IndexAny(remaining, " \t")
		word := remaining
		if end > 0 {
			word = remaining[:end]
			remaining = strings.TrimSpace(remaining[end+1:])
		} else {
			remaining = ""
		}
		if i == 0 {
			word = strings.TrimSuffix(filepath.Base(word), ".exe")
		}
		if !strings.EqualFold(word, expected) {
			return "", false
		}
	}
	return remaining, true
}

var inputSeparator = regexp.MustCompile(`[^A-Za-z0-9_]+`)

func normalizeInputName(value string) string {
	name := strings.Trim(inputSeparator.ReplaceAllString(strings.ToLower(value), "_"), "_")
	if name == "" {
		return "value"
	}
	if name[0] >= '0' && name[0] <= '9' {
		name = "arg_" + name
	}
	if len(name) > 55 {
		name = name[:55]
	}
	return name
}

func uniqueName(name string, used map[string]bool) string {
	base := name
	for i := 2; used[name]; i++ {
		name = base + "_" + strconv.Itoa(i)
	}
	used[name] = true
	return name
}

func positionalInputs(parts []string, descriptions map[string]string) ([]definitions.Input, bool, bool) {
	var inputs []definitions.Input
	delimiter := false
	repeated := false
	for _, part := range parts {
		outer := strings.TrimSuffix(part, "...")
		optional := strings.HasPrefix(outer, "[") && strings.HasSuffix(outer, "]")
		value := outer
		if optional {
			value = strings.TrimSpace(outer[1 : len(outer)-1])
		}
		if value == "--" {
			delimiter = true
			continue
		}
		if strings.HasPrefix(value, "-") || value == "..." {
			continue
		}
		token := strings.TrimSuffix(value, "...")
		variable := strings.Trim(token, "<>")
		if token == "" || !childName.MatchString(variable) {
			continue
		}
		key := strings.ToLower(variable)
		if key == "options" || key == "option" || key == "command" || key == "subcommand" || key == "args" || key == "arguments" || key == "flags" {
			continue
		}
		description, declared := descriptions[key]
		if token == variable && !declared && variable != strings.ToUpper(variable) && !optional {
			continue
		}
		name := normalizeInputName(variable)
		inputs = append(inputs, definitions.Input{Name: name, Type: "string", Optional: optional, Description: description})
		repeated = repeated || outer != part || value != token
	}
	return inputs, delimiter, repeated
}

func operandType(operand string) string {
	switch strings.ToLower(strings.Trim(operand, "<>[]")) {
	case "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "integer":
		return "integer"
	case "float", "float32", "float64", "number":
		return "number"
	case "bool", "boolean":
		return "boolean"
	}
	return "string"
}

func addInput(tool *definitions.Tool, input definitions.Input) {
	tool.Inputs = append(tool.Inputs, input)
	tool.Args = append(tool.Args, "${"+input.Name+"}")
}
