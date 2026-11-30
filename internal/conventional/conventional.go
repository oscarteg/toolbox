// Package conventional parses Conventional Commit messages, computes the
// semantic-version bump they imply, and groups them into the qui-style
// changelog sections (New Features / Bug Fixes / Other Changes).
package conventional

import (
	"regexp"
	"strings"
)

// Bump is a semantic-version bump level. The zero value ([BumpNone]) means the
// commit does not warrant a release on its own.
type Bump int

const (
	// BumpNone means no release-worthy change.
	BumpNone Bump = iota
	// BumpPatch corresponds to fixes and most housekeeping.
	BumpPatch
	// BumpMinor corresponds to new, backwards-compatible features.
	BumpMinor
	// BumpMajor corresponds to breaking changes.
	BumpMajor
)

// String renders the bump as the keyword Changesets expects in frontmatter.
// [BumpNone] renders as "patch" so a changeset is never emitted with an empty
// bump; callers decide separately whether to emit anything at all.
func (b Bump) String() string {
	switch b {
	case BumpMajor:
		return "major"
	case BumpMinor:
		return "minor"
	default:
		return "patch"
	}
}

// Group is one of the qui changelog sections.
type Group int

const (
	// GroupFeatures collects feat commits.
	GroupFeatures Group = iota
	// GroupFixes collects fix commits.
	GroupFixes
	// GroupOther collects chore/docs/style/refactor/test/perf/security/build/ci.
	GroupOther
)

// Title is the section heading qui renders for the group.
func (g Group) Title() string {
	switch g {
	case GroupFeatures:
		return "New Features"
	case GroupFixes:
		return "Bug Fixes"
	default:
		return "Other Changes"
	}
}

// Commit is a single parsed conventional commit.
type Commit struct {
	// Type is the lowercased conventional type (feat, fix, chore, ...). Empty
	// when the subject is not a conventional commit.
	Type string
	// Scope is the optional scope inside parentheses, without the parentheses.
	Scope string
	// Breaking is true when the commit declares a breaking change via a "!"
	// after the type/scope or a "BREAKING CHANGE:" footer.
	Breaking bool
	// Description is the subject text after the "type(scope): " prefix. For a
	// non-conventional commit it is the whole subject.
	Description string
	// Subject is the original first line, untouched.
	Subject string
}

// headerRE captures: type, optional scope, optional breaking "!", description.
var headerRE = regexp.MustCompile(`^(?P<type>[a-zA-Z]+)(?:\((?P<scope>[^)]*)\))?(?P<bang>!)?:\s*(?P<desc>.+)$`)

// otherTypes are the conventional types that land in the "Other Changes" group.
var otherTypes = map[string]bool{
	"chore":    true,
	"docs":     true,
	"style":    true,
	"refactor": true,
	"test":     true,
	"perf":     true,
	"security": true,
	"build":    true,
	"ci":       true,
	"revert":   true,
}

// Parse turns a full commit message (subject plus optional body) into a
// [Commit]. A message that does not match the conventional header still returns
// a Commit with an empty Type so callers can decide how to treat it.
func Parse(message string) Commit {
	subject, body := splitSubjectBody(message)
	c := Commit{Subject: subject, Description: subject}

	if m := headerRE.FindStringSubmatch(subject); m != nil {
		c.Type = strings.ToLower(m[headerRE.SubexpIndex("type")])
		c.Scope = m[headerRE.SubexpIndex("scope")]
		c.Breaking = m[headerRE.SubexpIndex("bang")] == "!"
		c.Description = m[headerRE.SubexpIndex("desc")]
	}

	if breakingFooter(body) {
		c.Breaking = true
	}

	return c
}

// Bump reports the release bump a single commit implies.
func (c Commit) Bump() Bump {
	if c.Breaking {
		return BumpMajor
	}
	switch c.Type {
	case "feat":
		return BumpMinor
	case "fix":
		return BumpPatch
	case "":
		return BumpNone
	default:
		if otherTypes[c.Type] {
			return BumpPatch
		}
		return BumpNone
	}
}

// Group reports which qui section a commit belongs to, and whether it belongs
// in any section at all. Non-conventional commits and unknown types return
// ok=false and are skipped by the changelog renderer.
func (c Commit) Group() (Group, bool) {
	switch c.Type {
	case "feat":
		return GroupFeatures, true
	case "fix":
		return GroupFixes, true
	case "":
		return GroupOther, false
	default:
		if otherTypes[c.Type] {
			return GroupOther, true
		}
		return GroupOther, false
	}
}

// HighestBump returns the strongest bump across the commits. It returns
// [BumpNone] when no commit warrants a release.
func HighestBump(commits []Commit) Bump {
	highest := BumpNone
	for _, c := range commits {
		if b := c.Bump(); b > highest {
			highest = b
		}
	}
	return highest
}

// Line renders the commit as a single changelog bullet body (without the
// leading "- "). It preserves the conventional prefix as "type(scope): desc"
// (or "type: desc" without a scope), dropping only the breaking "!" marker. A
// non-conventional commit with no type falls back to its raw description.
func (c Commit) Line() string {
	if c.Type == "" {
		return c.Description
	}
	if c.Scope != "" {
		return c.Type + "(" + c.Scope + "): " + c.Description
	}
	return c.Type + ": " + c.Description
}

func splitSubjectBody(message string) (subject, body string) {
	message = strings.ReplaceAll(message, "\r\n", "\n")
	if i := strings.IndexByte(message, '\n'); i >= 0 {
		return strings.TrimSpace(message[:i]), message[i+1:]
	}
	return strings.TrimSpace(message), ""
}

func breakingFooter(body string) bool {
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "BREAKING CHANGE:") || strings.HasPrefix(trimmed, "BREAKING-CHANGE:") {
			return true
		}
	}
	return false
}
