package discovery

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tedla-brandsema/mcplug/lib/cli/definitions"
	"github.com/tedla-brandsema/mcplug/lib/cli/process"
)

func TestCLIHelpFormats(t *testing.T) {
	tests := []struct {
		name     string
		program  string
		path     []string
		help     string
		children []childCommand
		args     []string
		inputs   []definitions.Input
	}{
		{
			name:    "cobra command and flags",
			program: "example",
			path:    []string{"get"},
			help: `Get a resource.

Usage:
  example get [flags] NAME

Flags:
  -n, --namespace string   Namespace to read
      --limit int          Maximum results
      --color[=WHEN]       Control when to colorize output
  -q, --quiet              Silence output
  -h, --help               Show help
`,
			args: []string{"get", "${namespace}", "${limit}", "${color}", "${quiet}", "${name}"},
			inputs: []definitions.Input{
				{Name: "namespace", Type: "string", Optional: true, Flag: "--namespace", Description: "Namespace to read"},
				{Name: "limit", Type: "integer", Optional: true, Flag: "--limit", Description: "Maximum results"},
				{Name: "color", Type: "string", Optional: true, Flag: "--color", FlagStyle: definitions.FlagEquals, Description: "Control when to colorize output"},
				{Name: "quiet", Type: "boolean", Optional: true, Flag: "--quiet", FlagStyle: definitions.FlagSwitch, Description: "Silence output"},
				{Name: "name", Type: "string"},
			},
		},
		{
			name:    "argparse subparsers",
			program: "example",
			help: `usage: example [-h] {first,second} ...

positional arguments:
  {first,second}
    first         Open an issue
    second        Close an issue

options:
  -h, --help      Show help
`,
			children: []childCommand{{"first", "Open an issue"}, {"second", "Close an issue"}},
		},
		{
			name:    "argparse scalar choices can't become commands",
			program: "example",
			help: `usage: example [-h] {first,second}

positional arguments:
  {first,second}  Output format
`,
		},
		{
			name:    "git man page",
			program: "git",
			path:    []string{"status"},
			help: `GIT-STATUS(1)                 Git Manual                  GIT-STATUS(1)

NAME
       git-status - Show the working tree status

SYNOPSIS
       git status [<options>] [--] [<pathspec>...]

DESCRIPTION
       Report the working tree state.

OPTIONS
       -s, --short
           Show status concisely.

       --porcelain[=<version>]
           Give output for scripts.
`,
			args: []string{"status", "${short}", "${porcelain}", "--", "${pathspec}"},
			inputs: []definitions.Input{
				{Name: "short", Type: "boolean", Optional: true, Flag: "--short", FlagStyle: definitions.FlagSwitch, Description: "Show status concisely."},
				{Name: "porcelain", Type: "string", Optional: true, Flag: "--porcelain", FlagStyle: definitions.FlagEquals, Description: "Give output for scripts."},
				{Name: "pathspec", Type: "string", Optional: true},
			},
		},
		{
			name:    "go nested command list",
			program: "go",
			path:    []string{"mod"},
			help: `Go mod provides access to operations on modules.

Usage:

	go mod <command> [arguments]

The commands are:

	download    download modules to local cache
	edit        edit go.mod from tools or scripts

Use "go help mod <command>" for more information about a command.
`,
			children: []childCommand{{"download", "download modules to local cache"}, {"edit", "edit go.mod from tools or scripts"}},
		},
		{
			name:    "click listed commands",
			program: "example",
			help: `Usage: example [OPTIONS] COMMAND [ARGS]...

  Operate on files.

Options:
  --help  Show this message and exit.

Commands:
  open   Open a file.
  watch  Observe changes.
`,
			children: []childCommand{{"open", "Open a file."}, {"watch", "Observe changes."}},
		},
		{
			name:    "github cli grouped commands",
			program: "gh",
			help: `Work seamlessly with GitHub.

USAGE
  gh <command> <subcommand> [flags]

CORE COMMANDS
  auth:        Authenticate with GitHub
  browse:      Open resources in the browser

ALIAS COMMANDS
  custom:      Alias for a local action

ADDITIONAL COMMANDS
  completion:  Generate shell completions
  project:     Manage projects

HELP TOPICS
  environment: Variables used by gh
`,
			children: []childCommand{{"auth", "Authenticate with GitHub"}, {"browse", "Open resources in the browser"}, {"project", "Manage projects"}},
		},
		{
			name:    "npm command list",
			program: "npm",
			help: `npm <command>

Usage:
  npm install        Install all dependencies

All commands:
    access, audit, completion,
    help, install, test,
    view

Specify configs in the ini-formatted file:
    /home/fictional/.npmrc
`,
			children: []childCommand{{name: "access"}, {name: "audit"}, {name: "install"}, {name: "test"}, {name: "view"}},
		},
		{
			name:    "git alternate usages",
			program: "git",
			path:    []string{"remote"},
			help: `usage: git remote [-v | --verbose]
   or: git remote add [-t <branch>] <name> <url>
   or: git remote set-url [--push] <name> <url>
   or: git remote set-url --add <name> <url>
   or: git remote [-v | --verbose] show [-n] <name>
   or: git remote [prune [-n] <name>]
   or: other --fake-flag
`,
			children: []childCommand{{name: "add"}, {name: "set-url"}, {name: "show"}, {name: "prune"}},
		},
		{
			name:    "argparse alias appears once",
			program: "example",
			help: `usage: example [-f FILE]

options:
  -f FILE, --file FILE  File to use
`,
			args:   []string{"${file}"},
			inputs: []definitions.Input{{Name: "file", Type: "string", Optional: true, Flag: "--file", Description: "File to use"}},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			doc := parseDocumentation(test.help, test.program, test.path)
			if !doc.recognized() || !reflect.DeepEqual(doc.children, test.children) {
				t.Fatalf("help recognized=%v, commands=%#v, want %#v", doc.recognized(), doc.children, test.children)
			}
			if len(test.children) > 0 {
				return
			}
			tool, _ := compileTool(definitions.Tool{
				Command: test.program, Name: "example", Args: append([]string(nil), test.path...),
			}, doc, nil)
			if !reflect.DeepEqual(tool.Args, test.args) || !reflect.DeepEqual(tool.Inputs, test.inputs) {
				t.Fatalf("args=%#v, inputs=%#v, want %#v and %#v", tool.Args, tool.Inputs, test.args, test.inputs)
			}
			if err := tool.Validate(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestInspectManualFallback(t *testing.T) {
	calls := []string{}
	probe := scan{
		program: "fixture",
		command: "/fixture",
		man:     "/man",
		run: func(_ context.Context, command string, args []string, cwd string, timeout time.Duration, limit int) (process.Result, error) {
			calls = append(calls, command+" "+strings.Join(args, " "))
			if command == "/man" {
				return process.Result{Stdout: "FIXTURE(1)\n\nNAME\n     fixture - process an input\n\nSYNOPSIS\n     fixture FILE\n\nOPTIONS\n     --dry-run\n          Show planned work.\n"}, nil
			}
			return process.Result{Stderr: "unsupported flag", ExitCode: 2}, errors.New("exit status 2")
		},
	}
	report, err := probe.inspect(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	wantCalls := []string{"/fixture --help", "/fixture -h", "/man -P cat -- fixture"}
	if !slices.Equal(calls, wantCalls) || len(report.Commands) != 1 || report.Manual == "" {
		t.Fatalf("calls=%v, report=%#v", calls, report)
	}
	tool := report.Commands[0].Tool
	if tool.Description != "process an input" || len(tool.Inputs) != 2 || tool.Inputs[1].Name != "file" {
		t.Fatalf("wrong tool: %#v", tool)
	}
}

func TestInspectManualSupplementsCLIHelp(t *testing.T) {
	probe := scan{
		program: "fixture",
		command: "/fixture",
		man:     "/man",
		run: func(_ context.Context, command string, args []string, cwd string, timeout time.Duration, limit int) (process.Result, error) {
			if command == "/man" {
				return process.Result{Stdout: "FIXTURE(1)\n\nSYNOPSIS\n     fixture FILE\n\nOPTIONS\n     --quiet\n          Quieter.\n     --force\n          Force a run.\n"}, nil
			}
			return process.Result{Stdout: "usage: fixture [OPTIONS] FILE\n\nOptions:\n     --quiet    Less output\n"}, nil
		},
	}
	report, err := probe.inspect(t.Context())
	if err != nil || len(report.Commands) != 1 {
		t.Fatalf("report=%#v, err=%v", report, err)
	}
	inputs := report.Commands[0].Tool.Inputs
	if len(inputs) != 3 || inputs[0].Flag != "--quiet" || inputs[0].Description != "Less output" || inputs[1].Flag != "--force" {
		t.Fatalf("unexpected merged inputs: %#v", inputs)
	}
}

func TestInspectRetainsListedCommandsWhenProbeBudgetEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	probe := scan{
		program: "fixture",
		command: "/fixture",
		run: func(_ context.Context, _ string, args []string, _ string, _ time.Duration, _ int) (process.Result, error) {
			if !slices.Equal(args, []string{"--help"}) {
				t.Errorf("unexpected probe after cancellation: %v", args)
			}
			cancel()
			return process.Result{Stdout: "Usage: fixture COMMAND\n\nCommands:\n  list  List sources\n  show  Show a source\n"}, nil
		},
	}
	report, err := probe.inspect(ctx)
	if err != nil || len(report.Commands) != 2 || len(report.Notices) == 0 {
		t.Fatalf("partial scan: %#v, %v", report, err)
	}
	for _, command := range report.Commands {
		if len(command.Path) != 1 || len(command.Notices) == 0 {
			t.Fatalf("command missing partial-help notice: %#v", command)
		}
	}
}

func TestInspectGitChildUsesParentSynopsisWhenHelpFails(t *testing.T) {
	probe := scan{
		program: "git",
		command: "/git",
		run: func(_ context.Context, _ string, args []string, _ string, _ time.Duration, _ int) (process.Result, error) {
			switch strings.Join(args, " ") {
			case "--help":
				return process.Result{Stdout: "Usage: git COMMAND\n\nCommands:\n  remote  Manage remotes\n"}, nil
			case "remote -h":
				return process.Result{Stderr: "usage: git remote [-v]\n   or: git remote add <name> <url>\n", ExitCode: 129}, errors.New("exit status 129")
			default:
				return process.Result{Stderr: "fatal: not a git repository", ExitCode: 128}, errors.New("exit status 128")
			}
		},
	}
	report, err := probe.inspect(t.Context())
	if err != nil || len(report.Commands) != 2 {
		t.Fatalf("Git scan: %#v, %v", report, err)
	}
	child := report.Commands[1]
	got, err := definitions.BindArguments(child.Tool, []byte(`{"name":"upstream","url":"local/path"}`))
	if err != nil || !slices.Equal(got, []string{"remote", "add", "upstream", "local/path"}) ||
		!strings.Contains(child.Help, "git remote add") || len(child.Notices) == 0 {
		t.Fatalf("nested Git synopsis: %#v, args=%v, err=%v", child, got, err)
	}
}

func TestInspectDiscoveredChildProcesses(t *testing.T) {
	t.Setenv("MCPLUG_DISCOVERY_TEST_CHILD", "1")
	cwd := t.TempDir()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	report, err := Inspect(t.Context(), executable, cwd)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Commands) != 3 {
		t.Fatalf("got %d commands, want 3: %#v", len(report.Commands), report)
	}
	for i, path := range [][]string{{"plain"}, {"group"}, {"group", "get"}} {
		item := report.Commands[i]
		if !slices.Equal(item.Path, path) || item.Tool.Cwd != cwd || item.Tool.Command != executable {
			t.Fatalf("command %d: %#v", i, item)
		}
		if !strings.Contains(item.Help, "usage:") {
			t.Fatalf("command %d lacks help: %#v", i, item)
		}
		if err := item.Tool.Validate(); err != nil {
			t.Fatal(err)
		}
	}
	argv, err := definitions.BindArguments(report.Commands[2].Tool, []byte(`{"limit": 3, "verbose": true, "file": "two words"}`))
	if err != nil || !slices.Equal(argv, []string{"group", "get", "--limit=3", "--verbose", "two words"}) {
		t.Fatalf("argv=%v, err=%v", argv, err)
	}
}

func TestGitCatalogSkipsManualTopicsAndExternalCommands(t *testing.T) {
	input := `See 'git help <command>' to read about a specific subcommand

Main Porcelain Commands
   add          Add file contents to the index

Interacting with Others
   svn          Bidirectional operation between Subversion and Git

User-facing repository, command and file interfaces
   ignore       Ignore paths

Developer-facing file formats, protocols and other interfaces
   format-patch Document another format

External commands
   external     Do not launch external helpers
`
	want := []childCommand{{"add", "Add file contents to the index"}, {"svn", "Bidirectional operation between Subversion and Git"}}
	if got := gitCommands(input); !slices.Equal(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func TestMain(m *testing.M) {
	if os.Getenv("MCPLUG_DISCOVERY_TEST_CHILD") == "1" {
		name := filepath.Base(os.Args[0])
		switch strings.Join(os.Args[1:], " ") {
		case "--help":
			fmt.Printf("usage: %s [COMMAND]\n\nCommands:\n  plain  Run directly\n  group  Group of commands\n", name)
		case "plain --help":
			fmt.Fprintf(os.Stderr, "usage: %s plain\n", name)
			os.Exit(2)
		case "group --help":
			fmt.Fprintln(os.Stderr, "unknown option --help")
			os.Exit(2)
		case "group -h":
			fmt.Printf("usage: %s group [COMMAND]\n\nCommands:\n  get  Get files\n", name)
		case "group get --help":
			fmt.Printf("usage: %s group get [OPTIONS] FILE\n\nOptions:\n  --limit=int  Number of files\n  --verbose    Show details\n", name)
		default:
			fmt.Fprintln(os.Stderr, "unexpected inspection command")
			os.Exit(2)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}
