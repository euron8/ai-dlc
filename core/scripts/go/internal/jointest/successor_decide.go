package jointest

import (
	"regexp"
	"slices"
	"strings"

	"ai-dlc/internal/round"
)

var (
	nextStepRE   = regexp.MustCompile(`(?m)^nextStepFile: \./([a-z-]+)\.md$`)
	restatedRE   = regexp.MustCompile("`- deferred-to: ([a-z-]+)` is restated in `s<N>/([^`]+)`")
	seriesWordRE = regexp.MustCompile(`[a-z]+(-[a-z]+)*`)
	digestRE     = regexp.MustCompile("`([a-z-]+-context\\.md)`")
)

// SuccessorGaps says where the table of step successors and the step files differ. steps is the text of each step file by
// its name without `.md`, and procedures the text of the one that tells how a deferral is written. Each row's step
// names its successor as the next step, the successor's file has the deferred keys restated in the row's digest, and the
// procedures name both. A step file that has keys restated is the successor of some row, under that digest, and so is
// every digest the procedures name.
func SuccessorGaps(rows []round.ConvSuccession, steps map[string]string, procedures string) []string {
	var gaps []string
	add := func(s string) {
		if !slices.Contains(gaps, s) {
			gaps = append(gaps, s)
		}
	}
	oneLine := func(text string) string { return blankRunRE.ReplaceAllString(strings.ReplaceAll(text, "\n", " "), " ") }
	_, told, _ := strings.Cut(oneLine(procedures), "where the successor is ")
	told, _, closed := strings.Cut(told, " closes its MAJORs only by repair")
	if !closed {
		add("the procedures do not say what the successor is")
		told = ""
	}
	// The words of the text with the successors and digests taken out: a series is named beside them, not by them.
	series := digestRE.ReplaceAllString(told, "")
	for _, r := range rows {
		series = strings.ReplaceAll(series, "`"+r.Successor+"`", "")
	}
	stems := seriesWordRE.FindAllString(series, -1)
	held := map[string]bool{}
	for _, r := range rows {
		held[r.Successor+" "+r.Context] = true
		next := nextStepRE.FindAllStringSubmatch(steps[r.Step], -1)
		if len(next) != 1 || next[0][1] != r.Successor {
			add(r.Step + ".md does not name " + r.Successor + " as its next step")
		}
		found := false
		for _, m := range restatedRE.FindAllStringSubmatch(oneLine(steps[r.Successor]), -1) {
			found = found || m[1] == r.Successor && m[2] == r.Context
		}
		if !found {
			add(r.Successor + ".md does not have deferred keys restated in " + r.Context)
		}
		for _, word := range []string{"`" + r.Successor + "`", "`" + r.Context + "`"} {
			if closed && !strings.Contains(told, word) {
				add("the procedures do not name " + word)
			}
		}
		if closed && !slices.Contains(stems, r.Stem) {
			add("the procedures do not name the series " + r.Stem)
		}
	}
	names := make([]string, 0, len(steps))
	for name := range steps {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		for _, m := range restatedRE.FindAllStringSubmatch(oneLine(steps[name]), -1) {
			if m[1] != name || !held[m[1]+" "+m[2]] {
				add(name + ".md has keys deferred to " + m[1] + " restated in " + m[2] + ", which no row holds")
			}
		}
	}
	for _, m := range digestRE.FindAllStringSubmatch(told, -1) {
		if !slices.ContainsFunc(rows, func(r round.ConvSuccession) bool { return r.Context == m[1] }) {
			add("the procedures name " + m[1] + ", which no row holds")
		}
	}
	return gaps
}
