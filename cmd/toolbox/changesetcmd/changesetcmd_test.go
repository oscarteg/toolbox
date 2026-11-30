package changesetcmd

import (
	"testing"

	"github.com/oscarteg/toolbox/internal/changeset"
)

func TestParseSelection(t *testing.T) {
	packages := []changeset.Package{
		{Name: "@scope/a"}, {Name: "@scope/b"}, {Name: "@scope/c"},
	}
	tests := []struct {
		in      string
		want    []string
		wantErr bool
	}{
		{"1", []string{"@scope/a"}, false},
		{"1,3", []string{"@scope/a", "@scope/c"}, false},
		{"2 2 1", []string{"@scope/b", "@scope/a"}, false}, // dedup, preserve order
		{"0", nil, true},
		{"4", nil, true},
		{"x", nil, true},
	}
	for _, tt := range tests {
		got, err := parseSelection(tt.in, packages)
		if tt.wantErr {
			if err == nil {
				t.Errorf("parseSelection(%q) expected error", tt.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseSelection(%q) error: %v", tt.in, err)
			continue
		}
		if join(got) != join(tt.want) {
			t.Errorf("parseSelection(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func join(s []string) string {
	out := ""
	for i, v := range s {
		if i > 0 {
			out += "|"
		}
		out += v
	}
	return out
}
