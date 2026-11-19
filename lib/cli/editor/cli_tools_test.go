package editor

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tedla-brandsema/mcplug/lib/cli/definitions"
	"github.com/tedla-brandsema/mcplug/lib/core/adminui"
)

func TestPreviewArguments(t *testing.T) {
	for _, tt := range []struct {
		name   string
		change func(url.Values)
		want   []string
	}{
		{
			"keeps argument boundaries and scalar values", func(url.Values) {},
			[]string{"example", "--", "text with spaces", "9007199254740993", "false", "text with spaces"},
		},
		{"rejects missing values", func(form url.Values) { form.Del("sample-text") }, nil},
		{"rejects fractional integer", func(form url.Values) { form.Set("sample-count", "2.5") }, nil},
		{"rejects non-JSON number", func(form url.Values) { form.Set("sample-count", "NaN") }, nil},
		{"rejects string as boolean", func(form url.Values) { form.Set("sample-enabled", `"false"`) }, nil},
		{"rejects unknown reference", func(form url.Values) { form.Set("args", `["${unknown}"]`) }, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			form := previewForm()
			tt.change(form)
			argv, err := previewArguments(form)
			if tt.want == nil {
				if err == nil {
					t.Fatalf("preview accepted invalid input: %v", argv)
				}
			} else if err != nil || !slices.Equal(argv, tt.want) {
				t.Fatalf("previewArguments = %v, %v, want %v", argv, err, tt.want)
			}
		})
	}
}

func TestCLIPreviewUsesDraftFormAndPreservesStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tools.json")
	store := definitions.NewStore(path)
	tool := definitions.Tool{Name: "test_tool", Command: "stored"}
	if err := store.SaveDraft(tool, true); err != nil {
		t.Fatal(err)
	}
	if err := store.Publish(tool.Name); err != nil {
		t.Fatal(err)
	}
	handler := adminui.Protect("127.0.0.1:8080", CLITools(CLIToolsOptions{DefinitionsPath: path}, slog.New(slog.DiscardHandler)))
	const editor = "http://127.0.0.1:8080/api/cli-tools"
	page := httptest.NewRecorder()
	handler.ServeHTTP(page, httptest.NewRequest(http.MethodGet, editor+"/test_tool", nil))
	var view struct {
		CSRF string `json:"csrf"`
	}
	if err := json.Unmarshal(page.Body.Bytes(), &view); err != nil || page.Code != http.StatusOK || view.CSRF == "" {
		t.Fatal("failed to open draft editor")
	}

	form := previewForm()
	for _, tt := range []struct {
		name, csrf, origin string
		want               int
	}{
		{"missing token", "", "", http.StatusForbidden},
		{"different origin", view.CSRF, "https://example.com", http.StatusForbidden},
		{"local", view.CSRF, "", http.StatusOK},
	} {
		t.Run(tt.name, func(t *testing.T) {
			form.Set("csrf", tt.csrf)
			req := httptest.NewRequest(http.MethodPost, editor+"/preview", strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, req)
			if response.Code != tt.want {
				t.Fatalf("preview status = %d, want %d", response.Code, tt.want)
			}
			if response.Code == http.StatusOK {
				var result struct {
					Argv []string `json:"argv"`
				}
				if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || len(result.Argv) == 0 || result.Argv[0] != "example" {
					t.Fatalf("preview = %v, %v", result, err)
				}
			}
		})
	}
	state, err := store.Load()
	if err != nil || state.Revision != 1 || state.Drafts[tool.Name].Command != "stored" || state.Published[tool.Name].Command != "stored" {
		t.Fatalf("preview changed store: %+v, %v", state, err)
	}
}

func previewForm() url.Values {
	return url.Values{
		"name": {"test_tool"}, "command": {"example"},
		"args":           {`["--","${text}","${count}","${enabled}","${text}"]`},
		"inputs":         {`[{"name":"text","type":"string"},{"name":"count","type":"integer"},{"name":"enabled","type":"boolean"}]`},
		"sample-text":    {"text with spaces"},
		"sample-count":   {"9007199254740993"},
		"sample-enabled": {"false"},
	}
}
