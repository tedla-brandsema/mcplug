package adminui

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/tedla-brandsema/mcplug/internal/clitools/definitions"
)

//go:embed cli_tools.html
var cliPageHTML string

var cliPage = template.Must(template.New("cli-tools").Parse(cliPageHTML))

type cliEditor struct {
	store       *definitions.Store
	groupsUsing func(string) []string
	form        Form
	logger      *slog.Logger
}

func CLITools(store *definitions.Store, groupsUsing func(string) []string, logger *slog.Logger) http.Handler {
	editor := cliEditor{store: store, groupsUsing: groupsUsing, form: NewForm(), logger: logger}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /cli-tools/{$}", editor.show)
	mux.HandleFunc("GET /cli-tools/{tool}", editor.show)
	mux.HandleFunc("POST /cli-tools/{$}", editor.save)
	mux.HandleFunc("POST /cli-tools/{tool}/draft", editor.save)
	mux.HandleFunc("POST /cli-tools/{tool}/publish", editor.publish)
	mux.HandleFunc("POST /cli-tools/{tool}/unpublish", editor.publish)
	return mux
}

type cliFields struct {
	Tool    definitions.Tool
	Args    string
	Inputs  string
	Timeout string
	Limit   string
}

func (e cliEditor) show(w http.ResponseWriter, req *http.Request) {
	name := req.PathValue("tool")
	e.render(w, name, nil, req.URL.Query().Get("saved"), "", http.StatusOK)
}

func (e cliEditor) save(w http.ResponseWriter, req *http.Request) {
	if !e.form.Parse(w, req) {
		return
	}
	name := req.PathValue("tool")
	toolName := name
	if name == "" {
		toolName = strings.TrimSpace(req.PostForm.Get("name"))
	}
	fields := cliFields{
		Tool: definitions.Tool{
			Name: toolName, Command: strings.TrimSpace(req.PostForm.Get("command")),
			Description: req.PostForm.Get("description"), Cwd: req.PostForm.Get("cwd"),
		},
		Args: req.PostForm.Get("args"), Inputs: req.PostForm.Get("inputs"),
		Timeout: req.PostForm.Get("timeout"), Limit: req.PostForm.Get("limit"),
	}
	if err := fields.decode(); err != nil {
		e.render(w, name, &fields, "", err.Error(), http.StatusUnprocessableEntity)
		return
	}
	if err := e.store.SaveDraft(fields.Tool, name == ""); err != nil {
		message, status := e.failure(err)
		e.render(w, name, &fields, "", message, status)
		return
	}
	http.Redirect(w, req, "/cli-tools/"+toolName+"?saved=draft", http.StatusSeeOther)
}

func (f *cliFields) decode() error {
	if strings.TrimSpace(f.Args) != "" {
		if err := json.Unmarshal([]byte(f.Args), &f.Tool.Args); err != nil {
			return errors.New("arguments must be a JSON array of strings")
		}
	}
	if strings.TrimSpace(f.Inputs) != "" {
		decoder := json.NewDecoder(strings.NewReader(f.Inputs))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&f.Tool.Inputs); err != nil {
			return fmt.Errorf("invalid input definitions: %w", err)
		}
		if err := decoder.Decode(new(any)); err != io.EOF {
			return errors.New("enter a single JSON array of input definitions")
		}
	}
	var err error
	if f.Timeout != "" {
		f.Tool.TimeoutSeconds, err = strconv.Atoi(f.Timeout)
		if err != nil {
			return errors.New("timeout must be a whole number")
		}
	}
	if f.Limit != "" {
		f.Tool.MaxOutputBytes, err = strconv.Atoi(f.Limit)
		if err != nil {
			return errors.New("output limit must be a whole number")
		}
	}
	return nil
}

func (e cliEditor) publish(w http.ResponseWriter, req *http.Request) {
	if !e.form.Parse(w, req) {
		return
	}
	name := req.PathValue("tool")
	action, change := "published", e.store.Publish
	if strings.HasSuffix(req.URL.Path, "/unpublish") {
		action, change = "unpublished", e.store.Unpublish
	}
	if err := change(name); err != nil {
		message, status := e.failure(err)
		e.render(w, name, nil, "", message, status)
		return
	}
	e.logger.Info("CLI tool publication changed", "tool", name, "to", action)
	http.Redirect(w, req, "/cli-tools/"+name+"?saved="+action, http.StatusSeeOther)
}

func (e cliEditor) failure(err error) (string, int) {
	var invalid definitions.ValidationError
	if errors.Is(err, definitions.ErrExists) || errors.Is(err, definitions.ErrNotFound) || errors.As(err, &invalid) {
		return err.Error(), http.StatusUnprocessableEntity
	}
	e.logger.Error("save CLI tool definitions", "error", err)
	return "Could not save the CLI tool definitions.", http.StatusInternalServerError
}

func (e cliEditor) render(w http.ResponseWriter, name string, fields *cliFields, saved, message string, status int) {
	state, err := e.store.Load()
	if err != nil {
		e.logger.Error("load CLI tool definitions", "error", err)
		http.Error(w, "Could not load the CLI tool definitions.", http.StatusInternalServerError)
		return
	}
	draft, hasDraft := state.Drafts[name]
	published, isPublished := state.Published[name]
	if name != "" && !hasDraft && !isPublished && fields == nil {
		http.Error(w, "tool not found", http.StatusNotFound)
		return
	}
	if !hasDraft && isPublished {
		draft = published
	}
	if fields == nil {
		fields = &cliFields{Tool: draft, Args: listJSON(draft.Args), Inputs: listJSON(draft.Inputs)}
		if draft.TimeoutSeconds != 0 {
			fields.Timeout = strconv.Itoa(draft.TimeoutSeconds)
		}
		if draft.MaxOutputBytes != 0 {
			fields.Limit = strconv.Itoa(draft.MaxOutputBytes)
		}
	}
	names := make(map[string]bool, len(state.Drafts)+len(state.Published))
	for key := range state.Drafts {
		names[key] = false
	}
	for key := range state.Published {
		names[key] = true
	}
	type item struct {
		Name      string
		Published bool
	}
	page := struct {
		Name, Token, Saved, Error      string
		Fields                         *cliFields
		Tools                          []item
		Groups                         []string
		HasDraft, IsPublished, Changed bool
	}{
		Name: name, Token: e.form.Token, Saved: saved, Error: message, Fields: fields,
		HasDraft: hasDraft, IsPublished: isPublished, Changed: hasDraft && !reflect.DeepEqual(draft, published),
	}
	if name != "" && e.groupsUsing != nil {
		page.Groups = e.groupsUsing(name)
	}
	for _, key := range slices.Sorted(maps.Keys(names)) {
		page.Tools = append(page.Tools, item{Name: key, Published: names[key]})
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := cliPage.Execute(w, page); err != nil {
		e.logger.Error("render CLI tool editor", "error", err)
	}
}

func listJSON[T any](items []T) string {
	if len(items) == 0 {
		return ""
	}
	data, _ := json.MarshalIndent(items, "", "  ")
	return string(data)
}
