package conventional

import "testing"

func TestParse(t *testing.T) {
	tests := []struct {
		name     string
		message  string
		wantType string
		scope    string
		breaking bool
		desc     string
	}{
		{"feat with scope", "feat(api): add login endpoint", "feat", "api", false, "add login endpoint"},
		{"fix no scope", "fix: correct off-by-one", "fix", "", false, "correct off-by-one"},
		{"breaking bang", "feat(api)!: drop v1", "feat", "api", true, "drop v1"},
		{"breaking footer", "refactor: rework store\n\nBREAKING CHANGE: signature changed", "refactor", "", true, "rework store"},
		{"non-conventional", "just some words", "", "", false, "just some words"},
		{"uppercase type normalized", "FEAT: shout", "feat", "", false, "shout"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := Parse(tt.message)
			if c.Type != tt.wantType {
				t.Errorf("Type = %q, want %q", c.Type, tt.wantType)
			}
			if c.Scope != tt.scope {
				t.Errorf("Scope = %q, want %q", c.Scope, tt.scope)
			}
			if c.Breaking != tt.breaking {
				t.Errorf("Breaking = %v, want %v", c.Breaking, tt.breaking)
			}
			if c.Description != tt.desc {
				t.Errorf("Description = %q, want %q", c.Description, tt.desc)
			}
		})
	}
}

func TestBump(t *testing.T) {
	tests := []struct {
		message string
		want    Bump
	}{
		{"feat: x", BumpMinor},
		{"fix: x", BumpPatch},
		{"chore: x", BumpPatch},
		{"docs: x", BumpPatch},
		{"feat!: x", BumpMajor},
		{"random text", BumpNone},
		{"wip: unknown type", BumpNone},
	}
	for _, tt := range tests {
		if got := Parse(tt.message).Bump(); got != tt.want {
			t.Errorf("Parse(%q).Bump() = %v, want %v", tt.message, got, tt.want)
		}
	}
}

func TestHighestBump(t *testing.T) {
	commits := []Commit{
		Parse("fix: a"),
		Parse("feat: b"),
		Parse("chore: c"),
	}
	if got := HighestBump(commits); got != BumpMinor {
		t.Errorf("HighestBump = %v, want %v", got, BumpMinor)
	}

	withBreaking := append(commits, Parse("feat!: d"))
	if got := HighestBump(withBreaking); got != BumpMajor {
		t.Errorf("HighestBump with breaking = %v, want %v", got, BumpMajor)
	}

	if got := HighestBump([]Commit{Parse("noise")}); got != BumpNone {
		t.Errorf("HighestBump noise = %v, want %v", got, BumpNone)
	}
}

func TestGroup(t *testing.T) {
	tests := []struct {
		message string
		want    Group
		ok      bool
	}{
		{"feat: x", GroupFeatures, true},
		{"fix: x", GroupFixes, true},
		{"chore: x", GroupOther, true},
		{"ci: x", GroupOther, true},
		{"random", GroupOther, false},
		{"wip: x", GroupOther, false},
	}
	for _, tt := range tests {
		g, ok := Parse(tt.message).Group()
		if ok != tt.ok {
			t.Errorf("Parse(%q).Group() ok = %v, want %v", tt.message, ok, tt.ok)
		}
		if ok && g != tt.want {
			t.Errorf("Parse(%q).Group() = %v, want %v", tt.message, g, tt.want)
		}
	}
}

func TestLine(t *testing.T) {
	tests := []struct {
		message string
		want    string
	}{
		{"feat(api): add login", "feat(api): add login"},
		{"fix: correct rounding", "fix: correct rounding"},
		{"feat(api)!: drop v1", "feat(api): drop v1"},
		{"refactor!: rework", "refactor: rework"},
		{"just some words", "just some words"},
	}
	for _, tt := range tests {
		if got := Parse(tt.message).Line(); got != tt.want {
			t.Errorf("Parse(%q).Line() = %q, want %q", tt.message, got, tt.want)
		}
	}
}

func TestBumpString(t *testing.T) {
	tests := map[Bump]string{
		BumpMajor: "major",
		BumpMinor: "minor",
		BumpPatch: "patch",
		BumpNone:  "patch",
	}
	for b, want := range tests {
		if got := b.String(); got != want {
			t.Errorf("Bump(%d).String() = %q, want %q", b, got, want)
		}
	}
}
