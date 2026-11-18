package clitools

import (
	"slices"
	"testing"

	"github.com/tedla-brandsema/mcplug/internal/clitools/definitions"
)

func TestBindArguments(t *testing.T) {
	tool := definitions.Tool{
		Args: []string{"--", "${text}", "${count}", "${ratio}", "${enabled}"},
		Inputs: []definitions.Input{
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
			got, err := bindArguments(tool, []byte(tt.raw))
			if tt.want == nil {
				if err == nil {
					t.Fatalf("accepted invalid input: %v", got)
				}
			} else if err != nil || !slices.Equal(got, tt.want) {
				t.Fatalf("bindArguments = %v, %v, want %v", got, err, tt.want)
			}
		})
	}
}
