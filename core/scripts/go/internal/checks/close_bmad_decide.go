package checks

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

const closeBmadRule = "bmad-invocations"

// closeBmadFloor is the version every finding of this rule names.
const closeBmadFloor = "This rulebook requires BMAD Method 6.11.0 or later; on an older BMAD install, upgrade BMAD (npx bmad-method install)."

// The two skills whose directory alone does not show that they can do what the rulebook asks of them.
const (
	closeBmadPlanning = "bmad-sprint-planning"
	closeBmadReview   = "bmad-review"
	closeBmadGateFile = "references/readiness-gate.md"
	closeBmadLensFile = "customize.toml"
)

// closeBmadFlags reads the two flags. ok is false for a word that is neither, a flag with no value or an
// empty one, and a flag given twice.
func closeBmadFlags(args []string) (skills, rules string, ok bool) {
	for i := 0; i < len(args); i += 2 {
		var to *string
		switch args[i] {
		case "--skills-root":
			to = &skills
		case "--rules-root":
			to = &rules
		default:
			return "", "", false
		}
		if *to != "" || i+1 >= len(args) || args[i+1] == "" {
			return "", "", false
		}
		*to = args[i+1]
	}
	return skills, rules, true
}

// closeBmadCall is one place the rulebook invokes a skill.
type closeBmadCall struct {
	Name string // without the slash
	Path string
	Line int
}

var closeBmadName = regexp.MustCompile(`/bmad-[a-z0-9-]+`)

func closeBmadWord(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '_'
}

// closeBmadCalls is every call in a text. The slash of a call is a command sigil, so it does not follow a
// character a path is made of (an ASCII letter or digit, "_", "." or "-"). The name is not followed by
// another slash (it was a directory) or by a dot and a word character (it was a file name). A name that goes
// on in capitals or underscores is one longer name, and is reported whole.
func closeBmadCalls(p, text string) []closeBmadCall {
	var out []closeBmadCall
	for n, line := range strings.Split(text, "\n") {
		for _, at := range closeBmadName.FindAllStringIndex(line, -1) {
			start, end := at[0], at[1]
			if start > 0 && (closeBmadWord(line[start-1]) || line[start-1] == '.' || line[start-1] == '-') {
				continue
			}
			for end < len(line) && (closeBmadWord(line[end]) || line[end] == '-') {
				end++
			}
			if end < len(line) && line[end] == '/' {
				continue
			}
			if end+1 < len(line) && line[end] == '.' && closeBmadWord(line[end+1]) {
				continue
			}
			out = append(out, closeBmadCall{Name: strings.TrimSuffix(line[start+1:end], "-"), Path: p, Line: n + 1})
		}
	}
	return out
}

// closeBmadFirst is the first call of each name, in the order of the names' bytes.
func closeBmadFirst(calls []closeBmadCall) []closeBmadCall {
	seen := map[string]bool{}
	var out []closeBmadCall
	for _, c := range calls {
		if !seen[c.Name] {
			seen[c.Name] = true
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// closeBmadTarget is a file a skill's text says to load.
type closeBmadTarget struct {
	Path     string
	FromRoot bool // written under {project-root}; otherwise it may also be beside the skill's own file
}

var (
	closeBmadLoad = regexp.MustCompile("^(?:agent file from )?([@`\"']*)([^ ,]+)")
	closeBmadExt  = regexp.MustCompile(`^[A-Za-z_][^ ,]*\.[A-Za-z0-9]{2,}`)
	closeBmadDoc  = regexp.MustCompile(`^[A-Za-z_][^ ,]*\.(?:md|yaml|xml)`)
)

const (
	closeBmadLoadWords = "LOAD the FULL "
	closeBmadRootWord  = "{project-root}/"
)

// closeBmadTargets is every load target of a skill's text, in order, each once. A path written under
// {project-root} runs to the next space or comma; any other target is a word that ends in a file extension,
// and when an earlier part of that word ends as a document does (x.md of x.md.bak) both are targets.
// Marks opened before the path (an at sign, a backtick, a quote) are not part of it, nor is what follows
// the closing one.
func closeBmadTargets(text string) []closeBmadTarget {
	seen := map[closeBmadTarget]bool{}
	var out []closeBmadTarget
	add := func(t closeBmadTarget) {
		if t.Path != "" && !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	for _, line := range strings.Split(text, "\n") {
		for _, rest := range strings.Split(line, closeBmadLoadWords)[1:] {
			m := closeBmadLoad.FindStringSubmatch(rest)
			if m == nil {
				continue
			}
			word := m[2]
			if marks := strings.ReplaceAll(m[1], "@", ""); marks != "" {
				if i := strings.IndexAny(word, marks); i >= 0 {
					word = word[:i]
				}
			}
			if under, ok := strings.CutPrefix(word, closeBmadRootWord); ok {
				add(closeBmadTarget{Path: under, FromRoot: true})
				continue
			}
			add(closeBmadTarget{Path: closeBmadExt.FindString(word)})
			add(closeBmadTarget{Path: closeBmadDoc.FindString(word)})
		}
	}
	return out
}

var closeBmadLens = regexp.MustCompile(`(?m)^[ \t\v\f\r]*code[ \t\v\f\r]*=[ \t\v\f\r]*"adversarial"[ \t\v\f\r]*$`)

// closeBmadHasLens reports whether a customize file declares the adversarial lens on a line of its own that
// is no comment.
func closeBmadHasLens(toml string) bool { return closeBmadLens.MatchString(toml) }

// closeBmadDeprecated reports whether one of a skill's first five lines says DEPRECATED, with the start of
// its description.
func closeBmadDeprecated(text string) (note string, yes bool) {
	lines := strings.Split(text, "\n")
	if !strings.Contains(strings.Join(lines[:min(5, len(lines))], "\n"), "DEPRECATED") {
		return "", false
	}
	for _, l := range lines {
		if d, ok := strings.CutPrefix(l, "description:"); ok {
			return closeBmadCut(strings.TrimLeft(d, " \t\v\f\r"), 120), true
		}
	}
	return "", true
}

// closeBmadCut is the first n characters of s.
func closeBmadCut(s string, n int) string {
	i := 0
	for ; n > 0 && i < len(s); n-- {
		_, size := utf8.DecodeRuneInString(s[i:])
		i += size
	}
	return s[:i]
}

// closeBmadSkill is what the skills directory holds for one invoked name.
type closeBmadSkill struct {
	Dir     string // as shown to a reader
	Exists  bool   // the directory and its skill file
	Missing []closeBmadTarget
	Gate    bool // the readiness gate file is there; read for sprint planning alone
	Lens    bool // the adversarial lens is declared; read for the review skill alone
}

// closeBmadJudge is every finding on one invoked name.
func closeBmadJudge(c closeBmadCall, s closeBmadSkill) []base.Finding {
	var out []base.Finding
	find := func(format string, a ...any) {
		out = append(out, base.Finding{Rule: closeBmadRule, Path: c.Path, Line: c.Line,
			Text: fmt.Sprintf("the pipeline invokes '/%s' ", c.Name) + fmt.Sprintf(format, a...) + " " + closeBmadFloor})
	}
	if !s.Exists {
		find("and no such skill exists at %s, so nothing runs. Correct the name in the rulebook, or install the module that provides it.", s.Dir)
		return out
	}
	for _, t := range s.Missing {
		find("and the skill is a loader for '%s', which is absent, so the skill loads nothing. Repoint the rulebook at the live skill, or install the module that provides '%s'.", base.ShownName(t.Path), base.ShownName(t.Path))
	}
	if c.Name == closeBmadPlanning && !s.Gate {
		find("with the readiness intent, and %s/%s is absent: this BMAD install has no readiness gate.", s.Dir, closeBmadGateFile)
	}
	if c.Name == closeBmadReview && !s.Lens {
		find("with lenses=adversarial, and %s/%s declares no code = \"adversarial\" lens: this BMAD install has no adversarial lens.", s.Dir, closeBmadLensFile)
	}
	return out
}

// closeBmadUp is an absolute path with each ".." taken as text: the name before it goes, whatever it is.
func closeBmadUp(p string) string {
	var keep []string
	for _, n := range strings.Split(p, "/") {
		switch {
		case n == "" || n == ".":
		case n != "..":
			keep = append(keep, n)
		case len(keep) > 0:
			keep = keep[:len(keep)-1]
		}
	}
	return "/" + strings.Join(keep, "/")
}

// closeBmadPlain reports whether data is text: UTF-8 throughout, with no NUL in it.
func closeBmadPlain(data []byte) bool {
	return record.CloseTextValid(data) && !closeBmadNUL(data)
}

func closeBmadNUL(data []byte) bool { return bytes.IndexByte(data, 0) >= 0 }

// closeBmadShow is a path as a finding prints it: from the project root when it is under it.
func closeBmadShow(root, p string) string {
	if rest, ok := strings.CutPrefix(p, root+"/"); ok {
		p = rest
	}
	return base.ShownName(p)
}
