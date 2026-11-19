package discovery

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/tedla-brandsema/mcplug/lib/cli/definitions"
	"github.com/tedla-brandsema/mcplug/lib/cli/process"
	"github.com/tedla-brandsema/mcplug/lib/core/config"
)

const (
	scanTimeout  = 11 * time.Second
	probeTimeout = 1500 * time.Millisecond
	probeLimit   = 64 * 1024
	commandLimit = 400
	depthLimit   = 8
	probeWorkers = 4
)

type Report struct {
	Commands []Command
	Notices  []string
	Manual   string
}

type Command struct {
	Path    []string
	Tool    definitions.Tool
	Help    string
	Notices []string
}

type candidate struct {
	path        []string
	description string
	synopsis    string
}

type examined struct {
	doc       documentation
	raw       string
	manual    string
	truncated bool
}

type scan struct {
	command string
	program string
	cwd     string
	man     string
	run     func(context.Context, string, []string, string, time.Duration, int) (process.Result, error)
}

func Inspect(ctx context.Context, command, cwd string) (Report, error) {
	if command == "" || strings.ContainsRune(command+cwd, 0) {
		return Report{}, errors.New("enter an executable path or name")
	}
	if cwd != "" {
		dir, err := filepath.Abs(cwd)
		if err != nil {
			return Report{}, errors.New("could not resolve the working directory")
		}
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			return Report{}, errors.New("the working directory must exist")
		}
		cwd = dir
	}
	program := strings.TrimSuffix(filepath.Base(command), ".exe")
	if cwd != "" && !filepath.IsAbs(command) && filepath.Base(command) != command {
		command = filepath.Join(cwd, command)
	}
	resolved, err := exec.LookPath(command)
	if err != nil {
		return Report{}, errors.New("could not find an executable for that path or name")
	}
	resolved, err = filepath.Abs(resolved)
	if err != nil {
		return Report{}, errors.New("could not resolve the executable's location")
	}

	man, _ := exec.LookPath("man")
	ctx, cancel := context.WithTimeout(ctx, scanTimeout)
	defer cancel()
	s := scan{command: resolved, program: program, cwd: cwd, man: man, run: process.Run}
	return s.inspect(ctx)
}

func (s scan) inspect(ctx context.Context) (Report, error) {
	report := Report{}
	queue := []candidate{{}}
	names := make(map[string]bool)
	goHelp := false
	limited := false
	var batch []examined
	batchStart := 0
	for i := 0; i < len(queue); i++ {
		if ctx.Err() != nil {
			limited = true
		}
		if i == batchStart+len(batch) {
			batchStart = i
			end := min(i+probeWorkers, len(queue))
			batch = s.examineBatch(ctx, queue[i:end], goHelp)
		}
		entry := queue[i]
		result := batch[i-batchStart]
		doc, raw := result.doc, result.raw
		if i == 0 {
			goHelp = s.program == "go" && strings.Contains(raw, "Go is a tool for managing Go source code.")
			report.Manual = result.manual
			if raw == "" {
				return Report{}, errors.New("no recognizable help output or matching manual page was found")
			}
		}
		if i == 0 && s.program == "git" && strings.Contains(raw, "These are common Git commands") {
			more, _ := s.probe(ctx, s.command, []string{"help", "-a"}, s.cwd)
			if strings.Contains(more, "Main Porcelain Commands") {
				doc.children = mergeChildren(doc.children, gitCommands(more))
			}
		}

		for _, child := range doc.children {
			if len(queue) >= commandLimit || len(entry.path) >= depthLimit {
				limited = true
				break
			}
			path := append(append([]string(nil), entry.path...), child.name)
			next := candidate{path: path, description: child.description}
			if s.program == "git" {
				if usage, ok := subcommandUsage(doc, s.program, path); ok {
					next.synopsis = strings.TrimSpace("git " + strings.Join(path, " ") + " " + usage)
				}
			}
			queue = append(queue, next)
		}
		if i == 0 && len(doc.children) > 0 {
			continue
		}
		tool := definitions.Tool{
			Name: uniqueToolName(s.program, entry.path, names), Command: s.command, Cwd: s.cwd,
			Args:        append([]string(nil), entry.path...),
			Description: firstNonempty(entry.description, doc.description),
		}
		cmd := Command{Path: entry.path, Tool: tool, Help: raw}
		if raw == "" {
			if entry.synopsis != "" {
				doc.usage = entry.synopsis
				cmd.Help = "Usage: " + entry.synopsis
				cmd.Notices = append(cmd.Notices, "Arguments were inferred from the parent command’s synopsis. Review them before publishing.")
			} else {
				cmd.Notices = append(cmd.Notices, "This command was listed, but its own help could not be read. Review its arguments before publishing.")
			}
		}
		if result.truncated {
			cmd.Notices = append(cmd.Notices, "The help output exceeded the inspection limit.")
		}
		if len(doc.children) > 0 {
			cmd.Notices = append(cmd.Notices, "This command has subcommands. Review whether it can also be called on its own.")
		}
		cmd.Tool, cmd.Notices = compileTool(cmd.Tool, doc, cmd.Notices)
		report.Commands = append(report.Commands, cmd)
	}
	if limited || ctx.Err() != nil {
		report.Notices = append(report.Notices, "Discovery reached its time, depth, or command limit. Some commands may be missing.")
	}
	return report, nil
}

func (s scan) examineBatch(ctx context.Context, entries []candidate, goHelp bool) []examined {
	results := make([]examined, len(entries))
	if ctx.Err() != nil {
		return results
	}
	var workers sync.WaitGroup
	for i, entry := range entries {
		workers.Go(func() {
			results[i] = s.examine(ctx, entry.path, goHelp)
		})
	}
	workers.Wait()
	return results
}

func (s scan) examine(ctx context.Context, path []string, goHelp bool) examined {
	doc, raw, truncated := s.help(ctx, path, goHelp)
	result := examined{doc: doc, raw: raw, truncated: truncated}
	root := len(path) == 0
	if root || raw == "" {
		if doc.manual {
			result.manual = raw
		} else {
			result.manual = s.manual(ctx, path)
		}
	}
	if result.manual != "" && !doc.manual {
		manualDoc := parseDocumentation(result.manual, s.program, path)
		if raw == "" {
			result.raw = result.manual
			result.doc = manualDoc
		} else if root && len(doc.children) == 0 {
			result.doc.options = append(doc.options, manualDoc.options...)
			result.doc.description = firstNonempty(doc.description, manualDoc.description)
		}
	}
	return result
}

func (s scan) help(ctx context.Context, path []string, goHelp bool) (documentation, string, bool) {
	flags := []string{"--help", "-h"}
	if len(path) > 0 && s.program == "git" {
		flags = []string{"-h"}
	}
	var fallback documentation
	var fallbackRaw string
	var fallbackTruncated bool
	for _, flag := range flags {
		args := append(append([]string(nil), path...), flag)
		raw, truncated := s.probe(ctx, s.command, args, s.cwd)
		doc := parseDocumentation(raw, s.program, path)
		if doc.recognized() && matchesCommand(doc, s.program, path) {
			fallback, fallbackRaw, fallbackTruncated = doc, raw, truncated
			break
		}
	}
	if goHelp && (fallbackRaw == "" || strings.Contains(fallbackRaw, "Run 'go help")) {
		raw, truncated := s.probe(ctx, s.command, append([]string{"help"}, path...), s.cwd)
		doc := parseDocumentation(raw, s.program, path)
		if doc.recognized() && matchesCommand(doc, s.program, path) {
			return doc, raw, truncated
		}
	}
	return fallback, fallbackRaw, fallbackTruncated
}

func matchesCommand(doc documentation, program string, path []string) bool {
	if len(path) == 0 || doc.usage == "" {
		return true
	}
	_, matched := subcommandUsage(doc, program, path)
	return matched
}

func (s scan) manual(ctx context.Context, path []string) string {
	if s.man == "" || !manualName.MatchString(s.program) {
		return ""
	}
	name := strings.Join(append([]string{s.program}, path...), "-")
	raw, _ := s.probe(ctx, s.man, []string{"-P", "cat", "--", name}, "")
	if doc := parseDocumentation(raw, s.program, path); doc.manual {
		return raw
	}
	return ""
}

func (s scan) probe(ctx context.Context, command string, args []string, cwd string) (string, bool) {
	if ctx.Err() != nil {
		return "", false
	}
	result, _ := s.run(ctx, command, args, cwd, probeTimeout, probeLimit)
	if result.TimedOut || result.ExitCode < 0 {
		return "", result.Truncated
	}
	return plainText(result.Stdout + "\n" + result.Stderr), result.Truncated
}

var (
	terminalSequence = regexp.MustCompile(`\x1b(?:\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\))`)
	manualName       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$`)
)

func plainText(s string) string {
	s = terminalSequence.ReplaceAllString(strings.ToValidUTF8(s, ""), "")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	var text []rune
	for _, r := range s {
		switch {
		case r == '\b':
			if len(text) > 0 && text[len(text)-1] != '\n' {
				text = text[:len(text)-1]
			}
		case !unicode.IsControl(r) || r == '\n' || r == '\t':
			text = append(text, r)
		}
	}
	return strings.TrimSpace(string(text))
}

func uniqueToolName(program string, path []string, used map[string]bool) string {
	name, err := config.SanitizeServerName(strings.Join(append([]string{program}, path...), "_"))
	if err != nil {
		name = "cli"
	}
	if len(name) > 55 {
		name = name[:55]
	}
	name = uniqueName(name, used)
	return name
}
