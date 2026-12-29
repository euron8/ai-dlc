package jointest

import (
	"sort"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// The classes of the name list, testdata/deleted-names.txt, whose head says what each holds.
const (
	classDelete = "delete"
	classTest   = "test"
)

// ParseNames reads the name list: class by path. trouble has one line for each line that is not a known
// class, a tab and a path, or that names a path twice.
func ParseNames(text string) (class map[string]string, trouble []string) {
	class = map[string]string{}
	for i, line := range strings.Split(text, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		at := "line " + strconv.Itoa(i+1) + ": "
		c, path, ok := strings.Cut(line, "\t")
		switch {
		case !ok || path == "" || strings.ContainsAny(path, " \t\r"):
			trouble = append(trouble, at+"not a class, a tab and a path")
		case c != classDelete && c != classTest:
			trouble = append(trouble, at+"no class "+strconv.Quote(c))
		case (c == classTest) != strings.HasSuffix(path, "/"):
			trouble = append(trouble, at+"a directory of the old tests, and nothing else, ends in a slash")
		case (c == classTest) != strings.HasPrefix(path, "core/fixtures/") || c == classTest && strings.Count(path, "/") != 3:
			trouble = append(trouble, at+"a test is one directory directly under core/fixtures/, and nothing else is there")
		case class[path] != "":
			trouble = append(trouble, at+path+" is listed twice")
		default:
			class[path] = c
		}
	}
	return class, trouble
}

// SplitTree divides the tracked paths: the ones the join judges, and a line for each thing the cutover deletes
// that is still tracked. The old tests are one line with their count.
func SplitTree(files []string, class map[string]string) (judge, still []string) {
	tests := 0
	for _, p := range files {
		switch {
		case strings.HasPrefix(p, "core/fixtures/"):
			tests++
		case class[p] == classDelete:
			still = append(still, p+": still tracked, and the cutover deletes it")
		case !mayNameOld(p, class):
			judge = append(judge, p)
		}
	}
	if tests > 0 {
		still = append(still, "core/fixtures/: "+strconv.Itoa(tests)+" files still tracked, and the cutover deletes them")
	}
	return judge, still
}

// mayNameOld reports whether a tracked path is outside the join: a listed file, an old test, or the Go tree, which
// holds the name list and the Replaced rows. The records that are left alone are leftAlone's.
func mayNameOld(path string, class map[string]string) bool {
	return class[path] != "" || strings.HasPrefix(path, "core/fixtures/") || strings.HasPrefix(path, "core/scripts/go/")
}

// keptLine reports whether a line has to go on naming what is gone. The rows of fixture-manifest.md say which old
// tests a project may still hold. The two header lines of audit-anchors.json are what a project's own file is compared
// with, byte for byte, to tell the header an older release wrote from one that somebody edited.
func keptLine(rel, line string) bool {
	switch rel {
	case "core/skills/ai-dlc-update/fixture-manifest.md":
		return strings.HasPrefix(line, "  - core/fixtures/")
	case "core/schemas/audit-anchors.json":
		const old = "`scripts/ai-dlc/validate-audit-anchors" + ".sh"
		return line == `    "RENDERED from it by `+old+" --render` and byte-checked by\"," ||
			line == `    "  Written by `+old+" --close-record`, never by hand.\","
	}
	return false
}

// OldNamesIn returns one line for each listed file the text of rel names, less those a keptLine names.
func OldNamesIn(rel, text string, f *base.OldFinder, class map[string]string) []string {
	what := map[string]string{
		classDelete: "which the cutover deletes",
		classTest:   "an old test, which the cutover deletes",
	}
	var out []string
	lines := strings.Split(text, "\n")
	for _, h := range f.Find(text) {
		if keptLine(rel, lines[h.Line-1]) {
			continue
		}
		out = append(out, rel+":"+strconv.Itoa(h.Line)+": names "+h.Old+", "+what[class[h.Old]])
	}
	return out
}

// openPlans are the plans still open at the cutover that name what it deletes, each with how many such names its
// text holds. Whether to close them or to reword them is the operator's to say. No other plan may name one.
var openPlans = map[string]int{
	"docs/plans/consumer-context-footprint.md":   13,
	"docs/plans/graph-ledger-full-drain.md":      66,
	"docs/plans/graph-pull-0195-to-0201.md":      39,
	"docs/plans/hermetic-fixtures-poc.md":        28,
	"docs/plans/pipeline-efficiency-analysis.md": 9,
	"docs/plans/pre-push-wall-clock.md":          68,
}

// LessOpenPlans takes the names found in the listed plans out of the join's problems. A plan with another count
// than its own is one problem: a name came in, or the plan is closed, reworded or gone and its line here is stale.
func LessOpenPlans(problems []string, plans map[string]int) (rest []string) {
	found := map[string]int{}
	for _, p := range problems {
		path, more, _ := strings.Cut(p, ":")
		if _, open := plans[path]; open && strings.Contains(more, ": names ") {
			found[path]++
			continue
		}
		rest = append(rest, p)
	}
	for path, want := range plans {
		if found[path] != want {
			rest = append(rest, path+": "+strconv.Itoa(found[path])+" names of what the cutover deletes, and openPlans says "+strconv.Itoa(want))
		}
	}
	sort.Strings(rest)
	return rest
}
