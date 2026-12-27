package release

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

const (
	repoClaude    = "CLAUDE" + repoMD
	repoRulesDir  = ".claude/rules"
	repoAgentsDir = ".claude/agents"

	// repoDurableMax is the most bytes that CLAUDE.md and the rule files loaded in every session may hold
	// together. The variable sets another ceiling.
	repoDurableMax = 50159
	repoDurableEnv = "AI_DLC_DURABLE_BYTES"
)

var (
	repoClaudePath = regexp.MustCompile(`^\.claude/(rules/[A-Za-z0-9._/-]*|agents/[A-Za-z0-9._-]+)\.md$`)
	repoPointer    = regexp.MustCompile(`\.claude/rules/[A-Za-z0-9._/-]+\.md`)
	repoInvariant  = regexp.MustCompile(`^I[0-9]+[a-z]?$`)
	repoCitation   = regexp.MustCompile(`\*\*I[0-9]+[a-z]?\*\*`)
)

// repoAgentNames are the definitions a plan names, which must be there.
var repoAgentNames = []string{"ai-dlc-hand-writer", "ai-dlc-hand-reader"}

// repoAgentSentences is what every hand's definition says, word for word.
var repoAgentSentences = []string{
	"Time matters here: do not spend time that can be avoided, and the earlier a correct result is obtained, the better.",
	"Never run `rm -rf` on a variable path; make one scratch root in its own command, `mktemp -d <scratchpad>/<your task>.XXXXXX`, " +
		"and build every scratch copy inside it; before your final reply, save the scripts, logs, patches, commits and failing output " +
		"you cite outside it, run `git worktree remove` without `--force` on each worktree inside it, then delete the root with `rm -rf` " +
		"on the printed absolute path typed out, alone in its command; a root that holds a dirty worktree, or that your brief says " +
		"another agent needs, stays, and you report its path and size.",
	"Put any loop, redirect or `bash -c` logic in a script written with Write under the scratchpad, and run it as `bash <script>`; " +
		"never `cd <path> && bash -c '…'`.",
}

// repoTrackedClaude finds each tracked path under .claude/ that is neither a rule file nor a hand's definition.
// A name is letters, digits, dot, dash and underscore, which is what a pointer to it can spell.
func repoTrackedClaude(tracked []string) (out []base.Finding, err error) {
	if len(tracked) == 0 {
		return nil, errors.New("A1: git names no tracked file")
	}
	for _, p := range tracked {
		if top, _, _ := strings.Cut(p, "/"); base.EqualFoldASCII(top, ".claude") && !repoClaudePath.MatchString(p) {
			out = append(out, repoFind("A1", p, 0, "is tracked and is neither %s/**/*.md nor %s/<name>.md", repoRulesDir, repoAgentsDir))
		}
	}
	return out, nil
}

// repoAgentFiles is the tracked definitions of hands.
func repoAgentFiles(tracked []string) (out []string) {
	for _, p := range tracked {
		n, ok := strings.CutPrefix(p, repoAgentsDir+"/")
		if ok && strings.HasSuffix(n, repoMD) && !strings.Contains(n, "/") {
			out = append(out, p)
		}
	}
	return out
}

// repoAgentRule judges the hands' definitions: the ones a plan names are tracked, and each is named for its
// file and holds every sentence. A definition that could not be read is in paths and not in defs.
func repoAgentRule(paths []string, defs []repoFile) (out []base.Finding) {
	have := map[string]bool{}
	for _, p := range paths {
		have[p] = true
	}
	for _, n := range repoAgentNames {
		if p := repoAgentsDir + "/" + n + repoMD; !have[p] {
			out = append(out, repoFind("A8", p, 0, "is not tracked, and plans name it"))
		}
	}
	for _, f := range defs {
		want := strings.TrimSuffix(strings.TrimPrefix(f.Path, repoAgentsDir+"/"), repoMD)
		if n, ok := repoAgentName(f.Text); !ok || n != want {
			out = append(out, repoFind("A8", f.Path, 1, "its front matter does not say `name: %s` exactly once", want))
		}
		for _, s := range repoAgentSentences {
			if !strings.Contains(f.Text, s) {
				out = append(out, repoFind("A8", f.Path, 0, "lacks the sentence %q", s))
			}
		}
	}
	return out
}

// repoAgentName is the one name a definition's closed front matter gives.
func repoAgentName(text string) (name string, ok bool) {
	lines := repoLines(text)
	if len(lines) == 0 || lines[0] != "---" {
		return "", false
	}
	n := 0
	for _, l := range lines[1:] {
		if l == "---" {
			return name, n == 1
		}
		if v, is := strings.CutPrefix(l, "name: "); is {
			name = repoUnquote(base.TrimSpaceC(v))
			n++
		}
	}
	return "", false
}

// repoUnquote drops one quote mark at each end.
func repoUnquote(s string) string {
	if s != "" && (s[0] == '"' || s[0] == '\'') {
		s = s[1:]
	}
	if s != "" && (s[len(s)-1] == '"' || s[len(s)-1] == '\'') {
		s = s[:len(s)-1]
	}
	return s
}

// repoScope is a rule file and what its front matter says about when it loads.
type repoScope struct {
	File  repoFile
	Paths int // how many `paths:` keys it has
	Globs []repoGlob
	Bad   []base.Finding
}

type repoGlob struct {
	Line int
	Glob string
}

// scoped says whether the file loads by its globs alone. A file whose front matter is wrong counts as loaded
// in every session.
func (s repoScope) scoped() bool { return s.Paths > 0 && len(s.Bad) == 0 }

// repoScopeOf reads a rule file's front matter: `paths:` and its list of globs, blank lines and comments, and
// nothing else. Only `paths:` is read when the file is loaded, so any other key says something untrue.
func repoScopeOf(f repoFile) repoScope {
	s := repoScope{File: f}
	bad := func(line int, format string, a ...any) {
		s.Bad = append(s.Bad, repoFind("A3", f.Path, line, format, a...))
	}
	lines := repoLines(f.Text)
	if len(lines) == 0 || base.TrimRightSpaceC(lines[0]) != "---" {
		return s
	}
	if lines[0] != "---" {
		bad(1, "the line that opens the front matter holds more than ---")
	}
	for i, l := range lines[1:] {
		at := i + 2
		words := base.TrimLeftSpaceC(l)
		glob, item := strings.CutPrefix(words, "- ")
		switch {
		case l == "---":
			if s.Paths > 0 && len(s.Globs) == 0 {
				bad(at, "`paths:` lists no glob")
			}
			return s
		case words == "" || words[0] == '#':
		case base.TrimRightSpaceC(l) == "paths:":
			if s.Paths++; s.Paths > 1 {
				bad(at, "`paths:` stands twice; the last one alone is read")
			}
		case item && s.Paths > 0:
			g := repoUnquote(base.TrimLeftSpaceC(glob))
			if g == "" {
				bad(at, "an empty glob")
				continue
			}
			s.Globs = append(s.Globs, repoGlob{Line: at, Glob: g})
		default:
			bad(at, "%q is neither `paths:` alone on its line nor a glob in its list; no other key is read", l)
		}
	}
	bad(1, "the front matter is not closed")
	return s
}

// repoMarker is the line of the first `<!-- word: ` comment, 0 for none, and whether a reason follows the
// colon on that line. The reason may go on over more lines.
func repoMarker(text, word string) (line int, reasoned bool) {
	for i, l := range repoLines(text) {
		for _, c := range strings.Split(l, "<!--")[1:] {
			if why, ok := strings.CutPrefix(strings.TrimLeft(c, " "), word+":"); ok {
				why = base.TrimLeftSpaceC(why)
				return i + 1, why != "" && base.IsGraphC(why[0]) && why[0] != '-' && why[0] != '>'
			}
		}
	}
	return 0, false
}

// repoScopeRule judges that each rule file says once when it loads: by `paths:`, or by a reasoned
// `unconditional` marker.
func repoScopeRule(rules []repoScope) (out []base.Finding) {
	for _, s := range rules {
		out = append(out, s.Bad...)
		line, reasoned := repoMarker(s.File.Text, "unconditional")
		switch p := s.File.Path; {
		case s.Paths > 0 && line > 0:
			out = append(out, repoFind("A3", p, line, "has both `paths:` and an `unconditional` marker, which is then untrue"))
		case s.Paths == 0 && line == 0:
			out = append(out, repoFind("A3", p, 1, "does not say when it loads: give it `paths:` or `<!-- unconditional: <reason> -->`"))
		case line > 0 && !reasoned:
			out = append(out, repoFind("A3", p, line, "the `unconditional` marker gives no reason"))
		}
	}
	return out
}

// repoGlobRule finds each glob that matches no tracked file: its rule never loads by it.
func repoGlobRule(rules []repoScope, matched map[string]bool) (out []base.Finding) {
	for _, s := range rules {
		for _, g := range s.Globs {
			if !matched[g.Glob] {
				out = append(out, repoFind("A2", s.File.Path, g.Line, "the glob %q matches no tracked file", g.Glob))
			}
		}
	}
	return out
}

// repoPointerRule judges that each pointer in CLAUDE.md names a rule file, and that each rule file has a
// pointer or a reasoned `no-stub` marker.
func repoPointerRule(claude string, rules []repoScope) (out []base.Finding) {
	have, named := map[string]bool{}, map[string]bool{}
	for _, s := range rules {
		have[s.File.Path] = true
	}
	for i, l := range repoLines(claude) {
		for _, p := range repoPointer.FindAllString(l, -1) {
			named[p] = true
			if !have[p] {
				out = append(out, repoFind("A4", repoClaude, i+1, "points at %s, which is no rule file", p))
			}
		}
	}
	for _, s := range rules {
		if named[s.File.Path] {
			continue
		}
		if line, reasoned := repoMarker(s.File.Text, "no-stub"); line == 0 {
			out = append(out, repoFind("A4", s.File.Path, 1, "%s does not point at it, and it has no `<!-- no-stub: <reason> -->`", repoClaude))
		} else if !reasoned {
			out = append(out, repoFind("A4", s.File.Path, line, "the `no-stub` marker gives no reason"))
		}
	}
	return out
}

// repoCitationRule finds each invariant named in bold that has no row in the invariant index.
func repoCitationRule(index string, files []repoFile) (out []base.Finding, err error) {
	live := map[string]bool{}
	for _, l := range repoLines(index) {
		if c := strings.Split(l, "|"); len(c) > 2 && c[0] == "" {
			if id := base.TrimBlank(c[1]); repoInvariant.MatchString(id) {
				live[id] = true
			}
		}
	}
	if len(live) == 0 {
		return nil, fmt.Errorf("A5: %s names no invariant", renderInvariantPath)
	}
	for _, f := range files {
		for i, l := range repoLines(f.Text) {
			for _, c := range repoCitation.FindAllString(l, -1) {
				if !live[strings.Trim(c, "*")] {
					out = append(out, repoFind("A5", f.Path, i+1, "%s is not in %s; an id that is only talked about goes in backticks", c, renderInvariantPath))
				}
			}
		}
	}
	return out, nil
}

// repoDurableRule holds what every session loads, CLAUDE.md and the rule files with no scope of their own, to
// one number of bytes. A ceiling that is no plain number is an error, never no ceiling.
func repoDurableRule(ceiling, claude string, rules []repoScope) (out []base.Finding, err error) {
	most := repoDurableMax
	if ceiling != "" {
		if most, err = strconv.Atoi(ceiling); err != nil || !base.IsDigitC(ceiling[0]) {
			return nil, fmt.Errorf("A6: %s is %q, which is no number of bytes", repoDurableEnv, ceiling)
		}
	}
	if claude == "" {
		return nil, fmt.Errorf("A6: %s is empty", repoClaude)
	}
	total, each := len(claude), fmt.Sprintf("%s %d", repoClaude, len(claude))
	for _, s := range rules {
		if !s.scoped() {
			total += len(s.File.Text)
			each += fmt.Sprintf(", %s %d", s.File.Path, len(s.File.Text))
		}
	}
	if total > most {
		out = append(out, repoFind("A6", repoClaude, 0, "every session loads %d bytes, and the most is %d (%s)", total, most, each))
	}
	return out, nil
}
