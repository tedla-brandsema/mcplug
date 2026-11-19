package editor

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
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/tedla-brandsema/mcplug/lib/cli/definitions"
	"github.com/tedla-brandsema/mcplug/lib/core/adminui"
)

//go:embed cli_tools.html
var cliPageHTML string

//go:embed cli_builder.js
var cliBuilderJS []byte

var cliPage = template.Must(template.New("cli-tools").Funcs(template.FuncMap{
	"inputTypes": definitions.InputTypes,
}).Parse(cliPageHTML))

type cliEditor struct {
	store       *definitions.Store
	groupsUsing func(string) []string
	form        adminui.Form
	logger      *slog.Logger
	setupPath   string
}

type CLIToolsOptions struct {
	DefinitionsPath string
	GroupsUsing     func(string) []string
	Standalone      bool
}

func CLITools(opts CLIToolsOptions, logger *slog.Logger) http.Handler {
	editor := cliEditor{
		store: definitions.NewStore(opts.DefinitionsPath), groupsUsing: opts.GroupsUsing,
		form: adminui.NewForm(), logger: logger,
	}
	if opts.Standalone {
		editor.setupPath = opts.DefinitionsPath
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /cli-tools/{$}", editor.show)
	mux.HandleFunc("GET /cli-tools/{tool}", editor.show)
	mux.HandleFunc("GET /cli-tools/builder.js", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = w.Write(cliBuilderJS)
	})
	mux.HandleFunc("POST /cli-tools/{$}", editor.save)
	mux.HandleFunc("POST /cli-tools/preview", editor.preview)
	mux.HandleFunc("POST /cli-tools/{tool}/draft", editor.save)
	mux.HandleFunc("POST /cli-tools/{tool}/publish", editor.publish)
	mux.HandleFunc("POST /cli-tools/{tool}/unpublish", editor.publish)
	editor.registerImport(mux)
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
	fields := cliFieldsFromForm(req.PostForm, toolName)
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

func cliFieldsFromForm(form url.Values, name string) cliFields {
	return cliFields{
		Tool: definitions.Tool{
			Name: name, Command: strings.TrimSpace(form.Get("command")),
			Description: form.Get("description"), Cwd: form.Get("cwd"),
		},
		Args: form.Get("args"), Inputs: form.Get("inputs"),
		Timeout: form.Get("timeout"), Limit: form.Get("limit"),
	}
}

func (e cliEditor) preview(w http.ResponseWriter, req *http.Request) {
	if !e.form.Parse(w, req) {
		return
	}
	result := struct {
		Argv  []string `json:"argv,omitempty"`
		Error string   `json:"error,omitempty"`
	}{}
	argv, err := previewArguments(req.PostForm)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err != nil {
		result.Error = err.Error()
		w.WriteHeader(http.StatusUnprocessableEntity)
	} else {
		result.Argv = argv
	}
	_ = json.NewEncoder(w).Encode(result)
}

func previewArguments(form url.Values) ([]string, error) {
	fields := cliFieldsFromForm(form, strings.TrimSpace(form.Get("name")))
	if err := fields.decode(); err != nil {
		return nil, err
	}
	if err := fields.Tool.Validate(); err != nil {
		return nil, err
	}
	values := make(map[string]json.RawMessage, len(fields.Tool.Inputs))
	for _, input := range fields.Tool.Inputs {
		name := "sample-" + input.Name
		if !form.Has(name) {
			continue
		}
		value := form.Get(name)
		if input.Type == "string" {
			text, _ := json.Marshal(value)
			values[input.Name] = text
		} else if json.Valid([]byte(value)) {
			values[input.Name] = json.RawMessage(value)
		} else {
			return nil, fmt.Errorf("enter a valid %s for %q", input.Type, input.Name)
		}
	}
	raw, err := json.Marshal(values)
	if err != nil {
		return nil, err
	}
	args, err := definitions.BindArguments(fields.Tool, raw)
	if err != nil {
		return nil, err
	}
	return append([]string{fields.Tool.Command}, args...), nil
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
		SetupPath                      string
		Fields                         *cliFields
		Tools                          []item
		Groups                         []string
		HasDraft, IsPublished, Changed bool
	}{
		Name: name, Token: e.form.Token, Saved: saved, Error: message, Fields: fields, SetupPath: e.setupPath,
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
