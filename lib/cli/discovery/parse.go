package discovery

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

type documentation struct {
	description string
	usage       string
	otherUsage  []string
	arguments   map[string]string
	children    []childCommand
	options     []option
	manual      bool
}

type childCommand struct {
	name        string
	description string
}

type option struct {
	flag            string
	aliases         []string
	style           string
	operand         string
	description     string
	optionalOperand bool
}

func (d documentation) recognized() bool {
	return d.usage != "" || len(d.children) > 0 || len(d.options) > 0 || d.manual
}

var (
	childName   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	columnBreak = regexp.MustCompile(`\t+| {2,}| +: +`)
	choiceList  = regexp.MustCompile(`^\{([A-Za-z0-9._-]+(?:,[A-Za-z0-9._-]+)+)\}$`)
	flagToken   = regexp.MustCompile(`(?:^|[ ,\t]+)(--(?:\[no-\])?[A-Za-z0-9][A-Za-z0-9_-]*|-[A-Za-z0-9][A-Za-z0-9_-]*)`)
	usagePart   = regexp.MustCompile(`\[(?:[^\[\]]|\[[^\]]*\])*\](?:\.\.\.)?|<[^>]+>(?:\.\.\.)?|\S+`)
)

func parseDocumentation(raw, program string, path []string) documentation {
	doc := documentation{arguments: make(map[string]string)}
	section := ""
	usageLine := false
	gitList := false
	lastOption := -1
	lastIndent := 0
	var choices []childCommand
	choiceArgument := ""
	for _, line := range strings.Split(raw, "\n") {
		value := strings.TrimSpace(line)
		if value == "" {
			continue
		}
		lower := strings.ToLower(value)
		if usage, inline := strings.CutPrefix(lower, "usage:"); inline || value == "USAGE" {
			if !inline {
				usage = ""
			}
			if doc.usage == "" {
				doc.usage = strings.TrimSpace(value[len(value)-len(usage):])
				usageLine = doc.usage == ""
			} else if usage != "" {
				doc.otherUsage = append(doc.otherUsage, strings.TrimSpace(value[len(value)-len(usage):]))
			}
			section = ""
			continue
		}
		if value == "SYNOPSIS" {
			doc.manual = true
			usageLine = doc.usage == ""
			section = ""
			continue
		}
		if usageLine {
			doc.usage = value
			usageLine = false
			continue
		}
		if program == "git" && doc.usage != "" && strings.HasPrefix(lower, "or:") {
			doc.otherUsage = append(doc.otherUsage, strings.TrimSpace(value[3:]))
			continue
		}
		if strings.HasPrefix(value, "These are common Git commands") {
			gitList = true
			continue
		}
		if gitList && (strings.HasPrefix(value, "'git ") || strings.HasPrefix(value, "See 'git")) {
			gitList = false
		}
		if doc.manual && upperHeading(value) {
			switch lower {
			case "name":
				section = "name"
			case "description":
				section = "description"
			case "commands", "subcommands":
				section = "commands"
			case "options", "all options":
				section = "options"
			default:
				section = ""
			}
			lastOption = -1
			continue
		}
		if value == "NAME" {
			section = "name"
			continue
		}
		if line == value && upperHeading(value) && strings.HasSuffix(value, " COMMANDS") && value != "ALIAS COMMANDS" {
			section = "commands"
			lastOption = -1
			continue
		}
		if next, ok := sectionName(lower); ok {
			section = next
			lastOption = -1
			continue
		}
		if line == value && ((strings.HasSuffix(value, ":") && !strings.HasPrefix(value, "-")) || upperHeading(value)) {
			section = ""
			lastOption = -1
		}
		if section == "name" {
			if _, desc, ok := strings.Cut(value, " - "); ok {
				doc.description = summary(desc)
			}
			section = ""
			continue
		}

		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		if section == "command-list" {
			if indent > 0 {
				doc.children = mergeChildren(doc.children, commandList(value))
				continue
			}
			section = ""
		}
		if section == "commands" || gitList {
			if child, ok := commandColumn(value); indent > 0 && ok {
				doc.children = mergeChildren(doc.children, []childCommand{child})
				continue
			}
			if section != "commands" || indent > 0 {
				continue
			}
			section = ""
		}
		if section == "arguments" {
			label, desc := columns(value)
			if choiceList.MatchString(label) {
				choiceArgument = label
				continue
			}
			if command, ok := commandColumn(value); indent > 0 && ok {
				choices = append(choices, command)
			}
			if name := strings.Trim(label, "<>[]"); childName.MatchString(name) {
				doc.arguments[strings.ToLower(name)] = summary(desc)
			}
			continue
		}

		if entry, ok := parseOption(value); ok && (indent > 0 || section == "options") &&
			(!doc.manual || section == "options" || section == "description") {
			doc.options = append(doc.options, entry)
			lastOption = len(doc.options) - 1
			lastIndent = indent
			continue
		}
		if lastOption >= 0 && doc.options[lastOption].description == "" && indent > lastIndent {
			doc.options[lastOption].description = summary(value)
			lastOption = -1
			continue
		}
		lastOption = -1
		if doc.description == "" && indent == 0 && len(value) > 0 && !strings.ContainsAny(value[:1], "-[") &&
			!strings.HasSuffix(value, ":") && !strings.HasPrefix(lower, "run '") &&
			!strings.HasPrefix(lower, "flag provided but not defined") && !strings.Contains(lower, "unknown command") {
			doc.description = summary(value)
		}
	}
	if len(doc.children) == 0 && choiceArgument != "" {
		doc.children = usageChoices(doc.usage, program, path, choiceArgument, choices)
	}
	if len(doc.children) == 0 && program == "git" && len(doc.otherUsage) > 0 {
		doc.children = gitUsageCommands(doc, path)
	}
	return doc
}

func upperHeading(s string) bool {
	return strings.ContainsFunc(s, unicode.IsLetter) && s == strings.ToUpper(s) && !strings.ContainsAny(s, ".:-=")
}

func sectionName(value string) (string, bool) {
	label := strings.TrimSuffix(value, ":")
	switch label {
	case "commands", "available commands", "subcommands", "available subcommands", "the commands are":
		return "commands", true
	case "all commands":
		return "command-list", true
	case "arguments", "positional arguments", "args":
		return "arguments", true
	case "options", "flags", "global options", "global flags", "inherited flags", "optional arguments", "switches":
		return "options", true
	}
	if strings.HasPrefix(label, "options (") {
		return "options", true
	}
	return "", false
}

func columns(value string) (string, string) {
	if loc := columnBreak.FindStringIndex(value); loc != nil {
		return strings.TrimSpace(value[:loc[0]]), strings.TrimSpace(value[loc[1]:])
	}
	return value, ""
}

func commandColumn(value string) (childCommand, bool) {
	label, desc := columns(value)
	short, _, _ := strings.Cut(label, " ")
	short = strings.TrimRight(short, ",:")
	return childCommand{name: short, description: summary(desc)},
		childName.MatchString(short) && (desc != "" || short == label) && !reservedCommand(short)
}

func commandList(value string) []childCommand {
	var results []childCommand
	for name := range strings.SplitSeq(strings.TrimSuffix(value, ","), ",") {
		name = strings.TrimSpace(name)
		if !childName.MatchString(name) {
			return nil
		}
		if !reservedCommand(name) {
			results = append(results, childCommand{name: name})
		}
	}
	return results
}

func reservedCommand(name string) bool {
	return slices.Contains([]string{"help", "completion", "shell-completion", "__complete"}, name)
}

func gitUsageCommands(doc documentation, path []string) []childCommand {
	var results []childCommand
	for _, usage := range append([]string{doc.usage}, doc.otherUsage...) {
		rest, matched := commandUsage(usage, "git", path)
		if !matched {
			continue
		}
		rest = skipGitLeadingFlags(rest)
		fields := strings.Fields(strings.TrimPrefix(rest, "["))
		if len(fields) == 0 {
			continue
		}
		name := strings.TrimSuffix(fields[0], "]")
		if gitSubcommand.MatchString(name) && !reservedCommand(name) {
			results = mergeChildren(results, []childCommand{{name: name}})
		}
	}
	return results
}

var gitSubcommand = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

func skipGitLeadingFlags(value string) string {
	for strings.HasPrefix(value, "[-") {
		_, after, found := strings.Cut(value, "]")
		if !found {
			break
		}
		value = strings.TrimSpace(after)
	}
	return value
}

func gitCommands(raw string) []childCommand {
	var results []childCommand
	inCommands := false
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if line == trimmed {
			inCommands = strings.Contains(line, "Commands") || line == "Interacting with Others"
			continue
		}
		if !inCommands {
			continue
		}
		child, ok := commandColumn(trimmed)
		if ok && child.description != "" {
			results = mergeChildren(results, []childCommand{child})
		}
	}
	return results
}

func mergeChildren(current, more []childCommand) []childCommand {
	for _, item := range more {
		if !slices.ContainsFunc(current, func(child childCommand) bool { return child.name == item.name }) {
			current = append(current, item)
		}
	}
	return current
}

func usageChoices(usage, program string, path []string, argument string, choices []childCommand) []childCommand {
	rest, matched := commandUsage(usage, program, path)
	if !matched {
		return nil
	}
	parts := usagePart.FindAllString(rest, -1)
	// Argparse gives subparsers a remainder, unlike a scalar with allowed values.
	if len(parts) < 2 || parts[len(parts)-2] != argument || parts[len(parts)-1] != "..." {
		return nil
	}
	matches := choiceList.FindStringSubmatch(argument)
	var results []childCommand
	for _, name := range strings.Split(matches[1], ",") {
		if reservedCommand(name) {
			continue
		}
		child := childCommand{name: name}
		if i := slices.IndexFunc(choices, func(entry childCommand) bool { return entry.name == name }); i >= 0 {
			child.description = choices[i].description
		}
		results = append(results, child)
	}
	return results
}

func parseOption(value string) (option, bool) {
	if !strings.HasPrefix(value, "-") {
		return option{}, false
	}
	syntax, desc := columns(value)
	matches := flagToken.FindAllStringSubmatchIndex(syntax, -1)
	if len(matches) == 0 {
		return option{}, false
	}
	selected := matches[0]
	for _, match := range matches[1:] {
		if strings.HasPrefix(syntax[match[2]:match[3]], "--") {
			selected = match
		}
	}
	flag := strings.Replace(syntax[selected[2]:selected[3]], "[no-]", "", 1)
	switch {
	case reservedFlag(flag):
		return option{}, false
	case selected[0] > 0 && strings.ContainsAny(syntax[:selected[0]], "/|"):
		return option{}, false
	}
	operand := strings.TrimSpace(syntax[selected[3]:])
	if idx := strings.Index(operand, " ("); idx >= 0 {
		operand = operand[:idx]
	}
	if strings.HasPrefix(operand, ".") {
		return option{}, false
	}
	entry := option{flag: flag, description: summary(desc)}
	for _, match := range matches {
		alias := strings.Replace(syntax[match[2]:match[3]], "[no-]", "", 1)
		if alias != flag {
			entry.aliases = append(entry.aliases, alias)
		}
	}
	switch {
	case operand == "":
		entry.style = "switch"
	case strings.HasPrefix(operand, "[="):
		entry.operand = strings.TrimSuffix(operand[2:], "]")
		entry.style = "equals"
		entry.optionalOperand = true
	case strings.HasPrefix(operand, "="):
		entry.operand = operand[1:]
		entry.style = "equals"
	default:
		entry.operand = operand
		entry.optionalOperand = strings.HasPrefix(operand, "[") && strings.HasSuffix(operand, "]")
	}
	if entry.style != "switch" && (entry.operand == "" || len(strings.Fields(entry.operand)) != 1 || strings.Contains(entry.operand, "...")) {
		return option{}, false
	}
	return entry, true
}

func reservedFlag(flag string) bool {
	return slices.Contains([]string{"-h", "--help", "--help-all", "-?", "--version"}, flag) || strings.HasPrefix(flag, "--help-")
}

func summary(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 512 {
		runes := []rune(value)
		value = string(runes[:min(512, len(runes))])
	}
	return value
}

func firstNonempty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
