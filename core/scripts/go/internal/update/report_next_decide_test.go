package update

import (
	"regexp"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

var reportPrinted = regexp.MustCompile("`(scripts/ai-dlc/go/)?ai-dlc-update ([^`]*)`")

// Every command the report or a verdict tells a session to run is whole: the program's path, a verb there is, and
// the refs of this pull.
func TestReportPrintsWholeCommands(t *testing.T) {
	refs := ReportRefs{Dist: "/a clone", Base: "aaa", Theirs: "bbb"}
	f := reportFacts{Refs: refs, LedgerErr: "no", HooksUnread: "no"}
	text := reportRendered(f).Text + reportCause(reportAsk{Refs: refs}, ReportVerdict{Outcome: ReportPreclassifyRefused})
	for o := range reportWhy {
		text += reportStopCause(refs, o, "x")
	}
	if got, want := reportRun(refs, LedgerReverifyVerb), "`"+NextProgram+" ledger reverify bbb --base aaa --dist '/a clone'`"; got != want {
		t.Errorf("%s, want %s", got, want)
	}
	if got := reportCause(reportAsk{Refs: refs}, ReportVerdict{Outcome: ReportPreclassifyRefused}); !strings.Contains(got, "classify --only buckets --base aaa --theirs bbb ") {
		t.Error(got)
	}
	if got := reportCause(reportAsk{Refs: refs, Report: reportTestRegion("X  y"), Fresh: reportTestRegion("Z  z")}, ReportVerdict{Outcome: ReportPreclassifyRefused}); strings.Count(got, "\n") != 1 {
		t.Errorf("files that were not classified were compared: %q", got)
	}
	verbs := map[string]bool{"pull dry-run": true} // U7's, not in this tree yet
	for _, v := range base.Verbs() {
		verbs[v.Name] = true
	}
	seen := map[string]bool{}
	for _, m := range reportPrinted.FindAllStringSubmatch(text, -1) {
		words := strings.Split(m[2], " ")
		verb := words[0]
		if !verbs[verb] && len(words) > 1 {
			verb += " " + words[1]
		}
		seen[verb] = true
		if m[1] == "" || !verbs[verb] || verb == "pull dry-run" && m[2] != "pull dry-run aaa bbb" || verb != "pull dry-run" && !(strings.Contains(m[2], "bbb") && strings.Contains(m[2], "--base aaa") && strings.HasSuffix(m[2], "--dist '/a clone'")) {
			t.Errorf("not whole: %s", m[0])
		}
	}
	if len(seen) != 3 {
		t.Errorf("named %v, want classify, ledger reverify and pull dry-run", seen)
	}
}
