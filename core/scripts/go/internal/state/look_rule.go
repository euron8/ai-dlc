package state

import (
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

const lookHeadCut = 100

// LookRule is the verb: where a rule is, as a file and the lines to read. It never prints the rule.
func LookRule(w base.World, args []string) base.Result {
	l, res, stop := lookStart(w, LookRuleVerb, args, nil)
	if stop {
		return res
	}
	words := l.args.Words
	if len(words) == 0 || strings.Join(words, "") == "" {
		return base.Usage(w, LookRuleVerb)
	}
	skill := ""
	for _, rel := range []string{".claude/skills/ai-dlc", "core/skills/ai-dlc"} {
		steps := l.w.Root + "/" + rel + "/steps"
		i, err := l.w.FS.Stat(steps)
		if err != nil && lookAbsentErr(l.w, steps, err) {
			continue
		}
		if err != nil || !i.IsDir {
			// The skill that binds is there: the other copy is no answer in its place.
			l.rows.unresolved("%s/ (it is there and is no directory that can be read)", l.rel(steps))
			return l.end()
		}
		skill = l.w.Root + "/" + rel
		break
	}
	if skill == "" {
		l.rows.absent("steps/ of the ai-dlc skill under %s", base.ShownName(l.w.Root))
		return l.end()
	}
	switch {
	case words[0] == "gate" || words[0] == "check":
		if len(words) != 2 || words[1] == "" {
			return base.Usage(w, LookRuleVerb)
		}
		if words[0] == "gate" {
			l.ruleGate(skill, words[1])
		} else {
			l.ruleCheck(skill, words[1])
		}
	case len(words) == 1 && l.ruleStep(skill, words[0]):
	default:
		l.rulePhrase(skill, strings.Join(words, " "))
	}
	return l.end()
}

func (l *lookRun) ruleSpan(path string, s LookSection) {
	head := " (before the first heading)"
	if s.Level > 0 {
		head = " " + lookCut(s.Heading, lookHeadCut)
	}
	l.rows.add("%s:%d offset=%d limit=%d%s", l.rel(path), s.Line, s.Line, s.End-s.Line+1, head)
}

// ruleStep is the first- and second-level sections of a step file, when the word names one.
func (l *lookRun) ruleStep(skill, name string) bool {
	if !lookPlainName(name) {
		return false
	}
	for _, path := range []string{skill + "/steps/" + name + ".md", skill + "/steps/" + name} {
		i, err := l.w.FS.Stat(path)
		if err != nil && !lookAbsentErr(l.w, path, err) {
			l.rows.unresolved("%s (cannot be read: %v)", l.rel(path), err)
			return true
		}
		if err != nil || !i.IsRegular {
			continue
		}
		if lines, ok := l.lines(path); ok {
			found := false
			for _, s := range LookSections(lines) {
				if s.Level <= 2 {
					l.ruleSpan(path, s)
					found = true
				}
			}
			if !found {
				l.rows.absent("first- or second-level heading in %s", l.rel(path))
			}
		}
		return true
	}
	return false
}

func (l *lookRun) ruleGate(skill, gate string) {
	// The plan would go on to the other copy past one that cannot be read.
	if _, ok := l.lines(skill + "/steps/gate-validation.md"); !ok {
		return
	}
	plan, err := record.GateslicePlan(l.w, record.GatesliceRequest{Type: gate, Root: l.w.Root})
	if err != nil {
		l.rows.unresolved("read plan for gate %s (%v)", gate, err)
		return
	}
	for _, r := range plan.Reads {
		l.rows.add("%s:%d offset=%d limit=%d checks=%s", l.rel(plan.File), r.Offset, r.Offset, r.Limit, strings.Join(r.Checks, ","))
	}
	for _, e := range plan.ExtensionLoads {
		l.rows.add("%s", lookAlsoLoad(e.Entry, e.Checks))
	}
	for _, warning := range plan.Warnings {
		l.rows.unresolved("%s", warning)
	}
}

// lookAlsoLoad is the row of an extension file that a gate loads beside its own.
func lookAlsoLoad(entry string, checks []string) string {
	return "ALSO LOAD " + base.ShownName(entry) + " checks=" + strings.Join(checks, ",")
}

// ruleCheck is the section that holds a check's anchor: in the gate file, else in the extensions.
func (l *lookRun) ruleCheck(skill, id string) {
	anchor := "<!-- CHECK_LOADED: " + id + " -->"
	files := l.ruleFiles(skill+"/extensions", 1)
	for _, path := range append([]string{skill + "/steps/gate-validation.md"}, files...) {
		if l.ruleHits(path, func(line string) bool { return line == anchor }) {
			return
		}
	}
	l.rows.absent("anchor of check %s in %s/steps/gate-validation.md or extensions/", id, l.rel(skill))
}

// rulePhrase is the section round each line that holds the phrase, in any letter case.
func (l *lookRun) rulePhrase(skill, phrase string) {
	found, want := false, base.LowerASCII(phrase)
	for _, dir := range []string{"/steps", "/rule-bodies"} {
		for _, path := range l.ruleFiles(skill+dir, 0) {
			if l.ruleHits(path, func(line string) bool { return strings.Contains(base.LowerASCII(line), want) }) {
				found = true
			}
		}
	}
	if !found {
		l.rows.absent("%q in %s/steps/ or rule-bodies/", phrase, l.rel(skill))
	}
}

// ruleHits is a row for each section round a line that matches, each section once.
func (l *lookRun) ruleHits(path string, match func(string) bool) bool {
	lines, ok := l.lines(path)
	if !ok {
		return false
	}
	hits := lookHits(lines, match)
	if len(hits) == 0 {
		return false
	}
	sections := LookSections(lines)
	var seen []int
	for _, h := range hits {
		if s := lookEnclosing(sections, h.Line, len(lines)); !slices.Contains(seen, s.Line) {
			seen = append(seen, s.Line)
			l.ruleSpan(path, s)
		}
	}
	return true
}

// ruleFiles is the .md files of a directory and of so many levels below it, the directory's own first. A
// directory that is not there has none.
func (l *lookRun) ruleFiles(dir string, below int) (files []string) {
	names, _, err := lookNames(l.w, dir)
	if err != nil {
		l.rows.unresolved("%s (cannot be listed: %v)", l.rel(dir), err)
		return nil
	}
	var dirs []string
	for _, n := range names {
		if strings.HasPrefix(n, ".") {
			continue
		}
		path := dir + "/" + n
		i, err := l.w.FS.Stat(path)
		switch {
		case err == nil && i.IsDir:
			dirs = append(dirs, path)
		case strings.HasSuffix(n, ".md"):
			files = append(files, path)
		case err != nil && below > 0:
			l.rows.unresolved("%s (cannot be read: %v)", l.rel(path), err)
		}
	}
	if below > 0 {
		for _, d := range dirs {
			files = append(files, l.ruleFiles(d, below-1)...)
		}
	}
	return files
}
