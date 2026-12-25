package release

import (
	"fmt"
	"regexp"
	"strings"

	"ai-dlc/internal/base"
)

const (
	planReportDir  = "docs" + "/analysis"
	planReportHead = "pipeline-efficiency-"
	planStepsDir   = "core/skills/ai-dlc" + "/steps"
	planUpdateStep = "ai-dlc-update/SKILL.md"
	planDeclLink   = "(../plans/pipeline-efficiency-analysis.md)"
)

// planOldReports are the reports written before the runbook asked for step declarations.
var planOldReports = map[string]bool{
	planReportHead + "s317-s318.md":             true,
	planReportHead + "s317-s322.md":             true,
	planReportHead + "s317-s322-b259.md":        true,
	planReportHead + "s323-provisional-b259.md": true,
	planReportHead + "s323-complete-b261.md":    true,
}

// planDeclares: one of a report's first five lines links the runbook.
func planDeclares(doc []byte) bool {
	for i, l := range planLines(doc) {
		if i < 5 && strings.Contains(l, planDeclLink) {
			return true
		}
	}
	return false
}

var (
	planFenceRE   = regexp.MustCompile("^" + planBlank + "*```")
	planFenceOdd  = regexp.MustCompile("^" + planWide + "*```")
	planSectionRE = regexp.MustCompile(`^##+ `)
	planTokenRE   = regexp.MustCompile("`[^`]*`")
	planStepRE    = regexp.MustCompile(`^[A-Za-z0-9_-]+\.md$`)
	planAndRE     = regexp.MustCompile(`(^| )and( |$)`)
)

const planDecl = "Step files: "

// planStepsNamed returns the steps a report covers: each declared on a "Step files: " line of a "### " section
// and named, as a whole name, on another line of that section; and a finding for each line that declares badly.
func planStepsNamed(path string, doc []byte) (covered map[string]bool, out []base.Finding) {
	covered = map[string]bool{}
	bad := func(line int, format string, a ...any) {
		out = append(out, base.Finding{Rule: "PE1", Path: path, Line: line, Text: fmt.Sprintf(format, a...)})
	}
	if !planIsText(doc) {
		bad(1, "is not UTF-8 text, or holds a NUL byte, so what it covers cannot be told")
		return covered, out
	}
	var insec, fence bool
	var declared, text []string
	var textAt []int
	flush := func() {
		for _, d := range declared {
			for k, l := range text {
				found, unclear := planNamedWhole(l, d)
				if unclear {
					bad(textAt[k], "names %s right after a character outside ASCII: put a space before it", d)
				}
				if found {
					covered[d] = true
					break
				}
			}
		}
		declared, text, textAt = nil, nil, nil
	}
	for i, l := range planLines(doc) {
		switch {
		case planFenceRE.MatchString(l):
			fence = !fence
			if insec {
				text, textAt = append(text, l), append(textAt, i+1)
			}
		case planFenceOdd.MatchString(l):
			bad(i+1, "has a fence after an unusual space, so what is fenced cannot be told")
		case !fence && planSectionRE.MatchString(l):
			flush()
			insec = strings.HasPrefix(l, "### ")
		case !fence && strings.HasPrefix(l, planDecl):
			if !insec {
				bad(i+1, "declares step files outside every '### ' section")
				continue
			}
			rest := l[len(planDecl):]
			tokens := planTokenRE.FindAllString(rest, -1)
			wrong := false
			for _, t := range tokens {
				if t = strings.Trim(t, "`"); t == planUpdateStep || planStepRE.MatchString(t) {
					declared = append(declared, t)
					continue
				}
				bad(i+1, "declares `%s`, which is no step file's bare name", t)
				wrong = true
			}
			rest = planAndRE.ReplaceAllString(planTokenRE.ReplaceAllString(rest, " "), " ")
			if len(tokens) == 0 {
				bad(i+1, "declares step files and names none in backticks")
			} else if !wrong && strings.Trim(rest, " ,") != "" {
				bad(i+1, "has words beside the step files it declares")
			}
		case insec:
			text, textAt = append(text, l), append(textAt, i+1)
		}
	}
	flush()
	return covered, out
}

// planNamedWhole: the line holds the name as a whole name. unclear: before such a place it holds the name
// where its start cannot be told.
func planNamedWhole(line, name string) (found, unclear bool) {
	edge := func(c byte) bool { return !planWordByte(c) && c != '-' }
	for from := 0; ; {
		i := strings.Index(line[from:], name)
		if i < 0 {
			return false, false
		}
		i += from
		end := i + len(name)
		if i > 0 && line[i-1] >= 0x80 {
			return false, true
		}
		if (i == 0 || edge(line[i-1])) && (end == len(line) || edge(line[end])) {
			return true, false
		}
		from = i + 1
	}
}

// planUncovered is a finding for each expected step a report does not cover.
func planUncovered(path, where string, steps []string, covered map[string]bool) []base.Finding {
	var out []base.Finding
	for _, s := range append(append([]string{}, steps...), planUpdateStep) {
		if !covered[s] {
			out = append(out, base.Finding{Rule: "PE1", Path: path, Line: 1,
				Text: fmt.Sprintf("covers no step file %s: no '### ' section declares it and names it elsewhere (steps as of %s)", s, where)})
		}
	}
	return out
}

func planStepFiles(names []string) []string {
	var out []string
	for _, n := range names {
		if strings.HasSuffix(n, ".md") {
			out = append(out, n)
		}
	}
	return out
}

var planShaRE = regexp.MustCompile(`^[0-9a-f]{40,64}$`)
