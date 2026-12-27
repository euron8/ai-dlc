package update

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
)

// StampField is one line of the stamp. Present with an empty Value is a line that names nothing, which is
// not the same answer as no line.
type StampField struct {
	Value   string
	Present bool
}

// Stamp says which release a project holds: the rulebook's pair, the update tool's pair, when it was
// installed and where it came from. Legacy is the one-line form, which holds only the rulebook's pair.
type Stamp struct {
	Version, Commit, SkillVersion, SkillCommit, InstalledAt, Upstream StampField
	Legacy                                                            bool
}

// StampPair is a version and the commit it was released as.
type StampPair struct{ Version, Commit string }

// StampRel is the stamp's place in a project.
const StampRel = ".claude/.ai-dlc-version"

// stampFields is the schema, in its order.
const stampFields = "version, commit, skill_version, skill_commit, installed_at, upstream"

// field is where s keeps the line of that name; nil for a name the schema does not have.
func (s *Stamp) field(name string) *StampField {
	switch name {
	case "version":
		return &s.Version
	case "commit":
		return &s.Commit
	case "skill_version":
		return &s.SkillVersion
	case "skill_commit":
		return &s.SkillCommit
	case "installed_at":
		return &s.InstalledAt
	case "upstream":
		return &s.Upstream
	}
	return nil
}

// stampLine is the field a line gives and its value; not ok for any other line.
func stampLine(line string) (name, value string, ok bool) {
	name, value, ok = strings.Cut(line, ":")
	if !ok || (&Stamp{}).field(name) == nil {
		return "", "", false
	}
	return name, base.TrimBlank(value), true
}

// stampWord says whether s can be a value: one word, with no blank and no control byte in it.
func stampWord(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7F || base.IsSpaceEither(r) {
			return false
		}
	}
	return true
}

// StampParse reads a stamp's text, from the project or from a commit. A stamp that names no commit is an error:
// nothing can be compared with it.
func StampParse(text []byte) (Stamp, error) {
	if !utf8.Valid(text) || strings.IndexByte(string(text), 0) >= 0 {
		return Stamp{}, errors.New("the stamp is not text")
	}
	var s Stamp
	lines := strings.Split(string(text), "\n")
	for i, line := range lines {
		name, value, ok := stampLine(line)
		if !ok {
			continue
		}
		if !stampWord(value) {
			return Stamp{}, fmt.Errorf("line %d of the stamp gives %s something other than one word", i+1, name)
		}
		f := s.field(name)
		if f.Present && f.Value != value {
			return Stamp{}, fmt.Errorf("the stamp gives %s twice, as %q and as %q", name, f.Value, value)
		}
		*f = StampField{Value: value, Present: true}
	}
	if s == (Stamp{}) {
		version, commit, ok := strings.Cut(lines[0], " @ ")
		if ok && stampVersion(version) && stampCommit(commit) {
			return Stamp{Version: StampField{version, true}, Commit: StampField{commit, true}, Legacy: true}, nil
		}
	}
	if s.Commit.Value == "" {
		return Stamp{}, errors.New("the stamp names no commit; it holds the lines " + stampFields)
	}
	return s, nil
}

// stampVersion says whether s is three numbers with dots between them.
func stampVersion(s string) bool {
	parts := strings.Split(s, ".")
	for _, p := range parts {
		if p == "" || strings.Trim(p, "0123456789") != "" {
			return false
		}
	}
	return len(parts) == 3
}

// stampCommit says whether s can be a commit id or the start of one.
func stampCommit(s string) bool {
	return len(s) >= 4 && len(s) <= 40 && strings.Trim(s, "0123456789abcdef") == ""
}

// Machinery is the commit the update tool is at: the rulebook's when the stamp has no line of its own for
// it, and an error when that line names nothing.
func (s Stamp) Machinery() (commit string, err error) {
	switch {
	case !s.SkillCommit.Present && s.Commit.Value != "":
		return s.Commit.Value, nil
	case s.SkillCommit.Value != "":
		return s.SkillCommit.Value, nil
	}
	return "", errors.New("the stamp does not say which commit the update tool is at")
}

// stampRewrite is text with the given pairs moved. Every other line stays as it is. A missing tool pair, given or not, is put
// after the commit line; a missing rulebook line, and the one-line form, are refused.
func stampRewrite(text []byte, rulebook, skill *StampPair) ([]byte, error) {
	s, err := StampParse(text)
	if err != nil {
		return nil, err
	}
	if s.Legacy || !s.Version.Present {
		return nil, errors.New("the stamp is not in the form this program writes: rewrite it with the lines " + stampFields)
	}
	set := map[string]string{}
	for _, p := range []struct {
		pair            *StampPair
		version, commit string
	}{{rulebook, "version", "commit"}, {skill, "skill_version", "skill_commit"}} {
		if p.pair == nil {
			continue
		}
		if !stampVersion(p.pair.Version) || !stampCommit(p.pair.Commit) {
			return nil, fmt.Errorf("%q at %q is not a version and a commit to stamp", p.pair.Version, p.pair.Commit)
		}
		set[p.version], set[p.commit] = p.pair.Version, p.pair.Commit
	}
	if rulebook != nil && skill == nil && !s.SkillCommit.Present {
		// With no line for its commit the tool is where the rulebook was. It has not moved: it gets lines that say so.
		skill = &StampPair{Version: s.Version.Value, Commit: s.Commit.Value}
		if s.SkillVersion.Present {
			skill.Version = s.SkillVersion.Value
		}
	}
	// With only one of its two lines there, the tool pair is taken out and put in whole.
	insert := skill != nil && !(s.SkillVersion.Present && s.SkillCommit.Present)
	inserted := false
	var out []string
	for _, line := range strings.Split(string(text), "\n") {
		name, _, ok := stampLine(line)
		if ok && insert && (name == "skill_version" || name == "skill_commit") {
			continue
		}
		if value, moved := set[name]; ok && moved {
			line = name + ": " + value
		}
		out = append(out, line)
		if ok && insert && !inserted && name == "commit" {
			out = append(out, "skill_version: "+skill.Version, "skill_commit: "+skill.Commit)
			inserted = true
		}
	}
	return []byte(strings.Join(out, "\n")), nil
}
