package jointest

import (
	"sort"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// The classes of the name list, testdata/deleted-names.txt, whose head says what each holds.
const (
	classDelete     = "delete"
	classTransition = "transition"
	classTest       = "test"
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
		case c != classDelete && c != classTransition && c != classTest:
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

// keptData is what the installed shell engine and the transition scripts read, kept byte for byte while
// they stay. An entry that ends in a slash is a directory.
var keptData = []string{
	"core/schemas/",
	"core/skills/ai-dlc-update/reconcile/",
	"core/skills/ai-dlc-update/fixture-manifest.md",
	"core/skills/ai-dlc/layer-contract.yaml",
	"core/skills/ai-dlc/enforcement-map.yaml",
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

// mayNameOld reports whether a tracked path is outside the join: a listed file, an old test, the data kept
// for the transition scripts, or the Go tree, which holds the name list and the Replaced rows. The records
// that are left alone are leftAlone's.
func mayNameOld(path string, class map[string]string) bool {
	if class[path] != "" || strings.HasPrefix(path, "core/fixtures/") || strings.HasPrefix(path, "core/scripts/go/") {
		return true
	}
	for _, k := range keptData {
		if path == k || strings.HasSuffix(k, "/") && strings.HasPrefix(path, k) {
			return true
		}
	}
	return false
}

// OldNamesIn returns one line for each listed file the text of rel names, less the lines fromKeptSchema gives. source
// is fromKeptSchema's.
func OldNamesIn(rel, text string, f *base.OldFinder, class map[string]string, source func(path string) bool) []string {
	what := map[string]string{
		classDelete:     "which the cutover deletes",
		classTransition: "a transition script nobody is to be told to run",
		classTest:       "an old test, which the cutover deletes",
	}
	var out []string
	kept := fromKeptSchema(text, source)
	for _, h := range f.Find(text) {
		if kept[h.Line] {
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
	"docs/plans/graph-ledger-full-drain.md":      67,
	"docs/plans/graph-pull-0195-to-0201.md":      40,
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
