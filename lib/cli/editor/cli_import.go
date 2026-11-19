package editor

import (
	_ "embed"
	"encoding/json"
	"html/template"
	"net/http"
	"strings"
	"time"

	"github.com/tedla-brandsema/mcplug/lib/cli/definitions"
	"github.com/tedla-brandsema/mcplug/lib/cli/discovery"
)

//go:embed cli_import.html
var cliImportHTML string

//go:embed cli_import.js
var cliImportJS []byte

var cliImportPage = template.Must(template.New("cli-import").Parse(cliImportHTML))

type cliCandidate struct {
	discovery.Command
	Label, Payload, ProposedName string
	Exists, Selected             bool
}

type cliImportView struct {
	Token, Executable, Cwd, Error, Manual string
	Commands                              []cliCandidate
	Notices, Saved                        []string
}

func candidateView(command discovery.Command) cliCandidate {
	label := command.Tool.Command
	if len(command.Path) > 0 {
		label += " " + strings.Join(command.Path, " ")
	}
	payload, _ := json.Marshal(command.Tool)
	return cliCandidate{Command: command, Label: label, Payload: string(payload), ProposedName: command.Tool.Name}
}

func (e cliEditor) registerImport(mux *http.ServeMux) {
	mux.HandleFunc("GET /cli-tools/import/{$}", func(w http.ResponseWriter, _ *http.Request) {
		e.renderImport(w, cliImportView{}, http.StatusOK)
	})
	mux.HandleFunc("POST /cli-tools/import/{$}", e.discoverCommands)
	mux.HandleFunc("POST /cli-tools/import/drafts", e.importDrafts)
	mux.HandleFunc("GET /cli-tools/import.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = w.Write(cliImportJS)
	})
}

func (e cliEditor) discoverCommands(w http.ResponseWriter, req *http.Request) {
	if !e.form.Parse(w, req) {
		return
	}
	view := cliImportView{
		Executable: strings.TrimSpace(req.PostForm.Get("executable")),
		Cwd:        strings.TrimSpace(req.PostForm.Get("cwd")),
	}
	started := time.Now()
	report, err := discovery.Inspect(req.Context(), view.Executable, view.Cwd)
	if err != nil {
		e.logger.Info("CLI discovery finished", "category", "inspection_failed", "duration_ms", time.Since(started).Milliseconds())
		view.Error = err.Error()
		e.renderImport(w, view, http.StatusUnprocessableEntity)
		return
	}
	e.logger.Info("CLI discovery finished", "category", "ok", "commands", len(report.Commands), "duration_ms", time.Since(started).Milliseconds())
	view.Notices, view.Manual = report.Notices, report.Manual
	state, err := e.store.Load()
	if err != nil {
		message, status := e.failure(err)
		view.Error = message
		e.renderImport(w, view, status)
		return
	}
	for _, command := range report.Commands {
		candidate := candidateView(command)
		_, draft := state.Drafts[command.Tool.Name]
		_, published := state.Published[command.Tool.Name]
		candidate.Exists = draft || published
		view.Commands = append(view.Commands, candidate)
	}
	e.renderImport(w, view, http.StatusOK)
}

func (e cliEditor) importDrafts(w http.ResponseWriter, req *http.Request) {
	// One request can contain the generated definitions for an entire catalog.
	if !e.form.ParseLimit(w, req, 8<<20) {
		return
	}
	view := cliImportView{
		Executable: req.PostForm.Get("executable"),
		Cwd:        req.PostForm.Get("cwd"),
	}
	var tools []definitions.Tool
	for _, payload := range req.PostForm["tool"] {
		var tool definitions.Tool
		if err := json.Unmarshal([]byte(payload), &tool); err != nil || definitions.ValidateName(tool.Name) != nil {
			view.Error = "Could not read a selected command. Discover commands again."
			e.renderImport(w, view, http.StatusUnprocessableEntity)
			return
		}
		var path []string
		for _, arg := range tool.Args {
			if _, input := definitions.InputReference(arg); input || arg == "--" {
				break
			}
			path = append(path, arg)
		}
		candidate := candidateView(discovery.Command{Tool: tool, Path: path})
		candidate.Selected = true
		if key := "name-" + tool.Name; req.PostForm.Has(key) {
			tool.Name = strings.TrimSpace(req.PostForm.Get(key))
		}
		candidate.ProposedName = tool.Name
		view.Commands = append(view.Commands, candidate)
		tools = append(tools, tool)
	}
	if err := e.store.ImportDrafts(tools); err != nil {
		message, status := e.failure(err)
		view.Error = message
		e.renderImport(w, view, status)
		return
	}
	e.logger.Info("CLI command drafts imported", "commands", len(tools), "from", "discovered", "to", "draft")
	view.Commands = nil
	for _, tool := range tools {
		view.Saved = append(view.Saved, tool.Name)
	}
	e.renderImport(w, view, http.StatusOK)
}

func (e cliEditor) renderImport(w http.ResponseWriter, view cliImportView, status int) {
	view.Token = e.form.Token
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := cliImportPage.Execute(w, view); err != nil {
		e.logger.Error("render CLI import", "error", err)
	}
}
