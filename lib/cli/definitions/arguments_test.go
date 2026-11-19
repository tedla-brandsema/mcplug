package definitions

import (
	"slices"
	"testing"
)

func TestBindArguments(t *testing.T) {
	tool := Tool{
		Args: []string{"--", "${text}", "${count}", "${ratio}", "${enabled}"},
		Inputs: []Input{
			{Name: "text", Type: "string"}, {Name: "count", Type: "integer"},
			{Name: "ratio", Type: "number"}, {Name: "enabled", Type: "boolean"},
		},
	}
	for _, tt := range []struct {
		name, raw string
		want      []string
	}{
		{"literal arguments", `{"text":"a b; c","count":9007199254740993,"ratio":0.50,"enabled":false}`, []string{"--", "a b; c", "9007199254740993", "0.50", "false"}},
		{"missing", `{"count":1,"ratio":2,"enabled":true}`, nil},
		{"extra", `{"text":"x","count":1,"ratio":2,"enabled":true,"override":"sh"}`, nil},
		{"wrong integer", `{"text":"x","count":1.5,"ratio":2,"enabled":true}`, nil},
		{"wrong boolean", `{"text":"x","count":1,"ratio":2,"enabled":"true"}`, nil},
		{"NUL", `{"text":"x\u0000","count":1,"ratio":2,"enabled":true}`, nil},
		{"array", `[]`, nil},
		{"null", `null`, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := BindArguments(tool, []byte(tt.raw))
			if tt.want == nil {
				if err == nil {
					t.Fatalf("accepted invalid input: %v", got)
				}
			} else if err != nil || !slices.Equal(got, tt.want) {
				t.Fatalf("BindArguments = %v, %v, want %v", got, err, tt.want)
			}
		})
	}
}

func TestBindOptionalAndFlagArguments(t *testing.T) {
	tool := Tool{
		Args: []string{"send", "${address}", "${format}", "${verbose}", "--", "${path}", "${label}"},
		Inputs: []Input{
			{Name: "address", Type: "string", Flag: "-a"},
			{Name: "format", Type: "string", Optional: true, Flag: "--format", FlagStyle: FlagEquals},
			{Name: "verbose", Type: "boolean", Optional: true, Flag: "--verbose", FlagStyle: FlagSwitch},
			{Name: "path", Type: "string"},
			{Name: "label", Type: "string", Optional: true},
		},
	}
	for _, tt := range []struct {
		name, raw string
		want      []string
	}{
		{"omits optional inputs", `{"address":"a b","path":"-x"}`, []string{"send", "-a", "a b", "--", "-x"}},
		{"binds a switch, an equals flag, and an explicitly empty input",
			`{"address":"a","format":"-x","verbose":true,"path":"b","label":""}`,
			[]string{"send", "-a", "a", "--format=-x", "--verbose", "--", "b", ""}},
		{"false omits switch", `{"address":"a","verbose":false,"path":"b"}`, []string{"send", "-a", "a", "--", "b"}},
		{"rejects non-boolean switch", `{"address":"a","verbose":"true","path":"b"}`, nil},
		{"rejects extra input with optional inputs absent", `{"address":"a","path":"b","extra":5}`, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := BindArguments(tool, []byte(tt.raw))
			if tt.want == nil {
				if err == nil {
					t.Fatalf("accepted invalid input: %v", got)
				}
			} else if err != nil || !slices.Equal(got, tt.want) {
				t.Fatalf("BindArguments = %v, %v, want %v", got, err, tt.want)
			}
		})
	}
}

func TestCannotSkipAnEarlierPositionalInput(t *testing.T) {
	tool := Tool{
		Args: []string{"${source}", "${verbose}", "${destination}"},
		Inputs: []Input{
			{Name: "source", Type: "string", Optional: true},
			{Name: "verbose", Type: "boolean", Optional: true, Flag: "--verbose", FlagStyle: FlagSwitch},
			{Name: "destination", Type: "string", Optional: true},
		},
	}
	if got, err := BindArguments(tool, []byte(`{"destination":"backup"}`)); err == nil {
		t.Fatalf("binding silently changed the meaning of the destination: %v", got)
	}
	got, err := BindArguments(tool, []byte(`{"verbose":true}`))
	if err != nil || !slices.Equal(got, []string{"--verbose"}) {
		t.Fatalf("optional positional omission affected a flag: %v, %v", got, err)
	}
}
