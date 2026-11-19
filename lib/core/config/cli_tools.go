package config

import (
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// CLIToolsUpstream returns the CLI upstream and its definitions path for the editor.
// Prefer the conventional cli key when more than one is configured.
func (c Config) CLIToolsUpstream() (key, path string) {
	if path := c.MCPServers["cli"].cliToolsPath(); path != "" {
		return "cli", path
	}
	for name, server := range c.MCPServers {
		if candidate := server.cliToolsPath(); candidate != "" {
			if key != "" {
				return "", ""
			}
			key, path = name, candidate
		}
	}
	return key, path
}

func (s MCPServer) cliToolsPath() string {
	if s.Disabled {
		return ""
	}
	path := s.CLIToolsFile()
	if path != "" && s.Cwd != "" && !filepath.IsAbs(path) {
		// Preserve path traversal through symlinks as seen by the child.
		return s.Cwd + string(os.PathSeparator) + path
	}
	return path
}

// CLIToolsFile returns the worker's definitions path, relative to its working
// directory when applicable. Recognize the previous plug-cli executable
// configuration so existing gateways can start the bundled worker.
func (s MCPServer) CLIToolsFile() string {
	if s.IsHTTP() {
		return ""
	}
	if s.CLITools != "" {
		return s.CLITools
	}
	executable := filepath.Base(s.Command)
	if executable != "plug-cli" && !strings.EqualFold(executable, "plug-cli.exe") {
		return ""
	}
	flags := flag.NewFlagSet("plug-cli", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	path := flags.String("config", "", "")
	if err := flags.Parse(s.Args); err != nil || *path == "" {
		return ""
	}
	return *path
}
