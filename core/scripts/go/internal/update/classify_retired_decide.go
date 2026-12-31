package update

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// The statuses of ClassifyFinding.
const (
	ClassifyRetiredName       = "RETIRED-PROGRAM"
	ClassifyRetiredTest       = "RETIRED-FIXTURE-ORPHAN"
	ClassifyRetiredShellTests = "RETIRED-FIXTURE-CHANGEOVER"
	ClassifyRetiredShape      = "RETIRED-LAYER-CONTRACT"
	ClassifyRetiredLine       = "RETIRED-LAYER-PASSAGE"

	ClassifyRetiredContractToken = "RETIRED-CONTRACT-TOKEN"
	ClassifyRetiredLayerToken    = "RETIRED-LAYER-TOKEN"
)

const (
	classifyRetiredContractLimit = "Not covered: a restatement in other words, and a retired path outside the rulebook list."
	classifyRetiredPassageLimit  = "Not covered: a retired passage put in other words."
)

// classifyRetiredText is one file of the project that was read.
type classifyRetiredText struct{ Path, Text string }

func classifyRetiredSort(rows []ClassifyFinding) []ClassifyFinding {
	slices.SortStableFunc(rows, func(a, b ClassifyFinding) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		return strings.Compare(a.Detail, b.Detail)
	})
	return rows
}

// classifyRetiredDedupe drops a row that repeats the one kept before it. A row names the core file and the token,
// not the project's copy, so two copies of one core file that hold the same retired path say it twice.
func classifyRetiredDedupe(rows []ClassifyFinding) []ClassifyFinding {
	out := make([]ClassifyFinding, 0, len(rows))
	for _, r := range rows {
		if n := len(out); n > 0 && out[n-1] == r {
			continue
		}
		out = append(out, r)
	}
	return out
}

// classifyRetiredSet is a set of strings; its list is in byte order.
type classifyRetiredSet map[string]bool

// classifyRetiredPair is one core file and the project's copy of it. A project can hold two copies of one core
// file, at an old place and at the place the release ships, and each is compared.
type classifyRetiredPair struct{ Core, Project string }

func (s classifyRetiredSet) list() []string {
	out := make([]string, 0, len(s))
	for v := range s {
		out = append(out, v)
	}
	slices.Sort(out)
	return out
}

// without is what is in s and not in t.
func (s classifyRetiredSet) without(t classifyRetiredSet) classifyRetiredSet {
	out := classifyRetiredSet{}
	for v := range s {
		if !t[v] {
			out[v] = true
		}
	}
	return out
}

var (
	classifyRetiredDirective = regexp.MustCompile("- ([A-Z][A-Za-z-]*): \\\\?`(/[a-z][a-z-]*)")
	classifyRetiredToken     = regexp.MustCompile(`\{[a-z][a-z_]*\}`)
)

// classifyRetiredShapes adds the contract shapes of a text to set: a labelled directive "- Label: `/word", as
// "Label:/word", and a setup token "{word}". A NUL byte is read as not there.
func classifyRetiredShapes(set classifyRetiredSet, text string) {
	text = strings.ReplaceAll(text, "\x00", "")
	for _, m := range classifyRetiredDirective.FindAllStringSubmatch(text, -1) {
		set[m[1]+":"+m[2]] = true
	}
	for _, m := range classifyRetiredToken.FindAllString(text, -1) {
		set[m] = true
	}
}

// classifyRetiredSpellings is the ways a layer entry names a rulebook file: from the distribution's root, from the
// project's, and from the skill's or .claude/. The last is left out for a file directly in the skill's directory:
// a bare file name stands in too many texts.
func classifyRetiredSpellings(path string) []string {
	inst, _ := base.MapToInstalled(path)
	out := []string{path, inst}
	short := strings.TrimPrefix(strings.TrimPrefix(path, "core/"), "skills/ai-dlc/")
	if strings.Contains(short, "/") {
		out = append(out, short)
	}
	return out
}

// classifyRetiredContractRows is what the layer files still say of the retired shapes and paths.
func classifyRetiredContractRows(shapes classifyRetiredSet, paths []string, files []classifyRetiredText) (rows []ClassifyFinding) {
	for _, f := range files {
		mine := classifyRetiredSet{}
		classifyRetiredShapes(mine, f.Text)
		for _, s := range mine.list() {
			if shapes[s] {
				rows = append(rows, ClassifyFinding{Status: ClassifyRetiredShape, Path: f.Path, Detail: s})
			}
		}
		text := strings.ReplaceAll(f.Text, "\x00", "")
		for _, p := range paths {
			if slices.ContainsFunc(classifyRetiredSpellings(p), func(s string) bool { return strings.Contains(text, s) }) {
				rows = append(rows, ClassifyFinding{Status: ClassifyRetiredShape, Path: f.Path, Detail: "path:" + p})
			}
		}
	}
	return classifyRetiredSort(rows)
}

// classifyRetiredKeep is the form a line that went from core is compared in, and whether it is compared at all. A
// blank line, a heading, a table row, a code fence and a rule of dashes stand in texts that have nothing to do
// with each other: a line of three dashes opens every layer entry.
func classifyRetiredKeep(line string) (plain string, ok bool) {
	plain = sectPlain(line)
	if plain == "" || plain[0] == '#' || plain[0] == '|' || classifyRetiredFence(line) {
		return "", false
	}
	if strings.HasPrefix(line, "--") && strings.Trim(line, "-"+base.SpacesC) == "" {
		return "", false
	}
	return plain, true
}

// classifyRetiredFence says whether a line opens or ends a code block, inside quotes and list items too.
func classifyRetiredFence(line string) bool {
	blanks := func(s string) string { return strings.TrimLeft(s, base.Blanks) }
	t := blanks(line)
	for {
		was := t
		if strings.HasPrefix(t, ">") {
			t = blanks(t[1:])
		}
		if len(t) > 1 && strings.IndexByte("-*+", t[0]) >= 0 && base.IsBlank(t[1]) {
			t = blanks(t[1:])
		}
		n := 0
		for n < len(t) && base.IsDigitC(t[n]) {
			n++
		}
		if n > 0 && n+1 < len(t) && (t[n] == '.' || t[n] == ')') && base.IsBlank(t[n+1]) {
			t = blanks(t[n+1:])
		}
		if t == was {
			break
		}
	}
	return strings.HasPrefix(t, "~~~") || strings.HasPrefix(t, "```") && !strings.Contains(strings.TrimLeft(t, "`"), "`")
}

func classifyRetiredPassageRows(gone classifyRetiredSet, files []classifyRetiredText) (rows []ClassifyFinding) {
	for _, f := range files {
		for i, line := range strings.Split(f.Text, "\n") {
			if plain := sectPlain(line); gone[plain] {
				rows = append(rows, ClassifyFinding{Status: ClassifyRetiredLine, Path: f.Path, Line: i + 1, Detail: plain})
			}
		}
	}
	return classifyRetiredSort(rows)
}

// classifyRetiredRenames reads `git diff --name-status -z` limited to renames: the old name to the new one.
func classifyRetiredRenames(out string) (map[string]string, error) {
	f := strings.Split(out, "\x00")
	if f[len(f)-1] != "" || len(f)%3 != 1 {
		return nil, fmt.Errorf("the list of renamed files is not in the form git prints")
	}
	to := map[string]string{}
	for i := 0; i+2 < len(f); i += 3 {
		if !strings.HasPrefix(f[i], "R") || f[i+1] == "" || f[i+2] == "" {
			return nil, fmt.Errorf("the list of renamed files is not in the form git prints")
		}
		to[f[i+1]] = f[i+2]
	}
	return to, nil
}

const classifyTestsCore = "core/fixtures/"

// classifyTestsOf is core's test directories in one tree: every one, and those marked as not shipped, a marked
// directory below another included.
func classifyTestsOf(paths []string) (all, marked classifyRetiredSet) {
	all, marked = classifyRetiredSet{}, classifyRetiredSet{}
	for _, p := range paths {
		rest, is := strings.CutPrefix(p, classifyTestsCore)
		if !is {
			continue
		}
		if name, _, below := strings.Cut(rest, "/"); below {
			all[name] = true
		}
		if dir, is := strings.CutSuffix(rest, "/.dist-only"); is && dir != "" {
			marked[dir] = true
		}
	}
	return all, marked
}

// classifyTestRetire takes a test away through git, which stops at an edit that is not committed.
func classifyTestRetire(at string) string {
	return "Core does not remove it, the file is yours, and whether you changed it is not looked at here. Retire it: `git --literal-pathspecs rm -r -- " + nextQuote(at) +
		"`, which stops when it holds an edit that is not committed. A file in it that git does not track stays, and so does this row until the directory is gone: look at each such file, then move or delete it yourself. " +
		"When git says that it did not match any files, git tracks none of it."
}

func classifyTestMarked(at string) ClassifyFinding {
	return ClassifyFinding{Status: ClassifyRetiredTest, Path: at, Detail: "core marked this test .dist-only: no install and no pull writes it any more, " +
		"and this copy came with a release that still did. " +
		classifyTestRetire(at) + " If you made it a test of your own, rename the directory, so that it does not carry a core test's name."}
}

func classifyTestDeleted(at, last, theirs string) ClassifyFinding {
	return ClassifyFinding{Status: ClassifyRetiredTest, Path: at, Detail: "core DELETED this test: the last commit that touched it is " + last +
		", and it is not in " + theirs + ". This copy is still here. " +
		classifyTestRetire(at) + " If you made it a test of your own, rename the directory, so that it does not carry a core test's name."}
}

func classifyTestsChangeover(root, commit string, names []string) (ClassifyFinding, string) {
	shown := make([]string, len(names))
	for i, n := range names {
		shown[i] = base.ShownName(n)
	}
	return ClassifyFinding{Status: ClassifyRetiredShellTests, Path: root, Detail: fmt.Sprintf("%d of core's shell tests are still here. The release that "+
			"moved core's programs to Go (%s) deleted all of core's shell tests, and nothing runs these any more. Remove the directories the note names; "+
			"keep one only if you made it a test of your own, under another name.", len(names), commit)},
		"the shell tests of core that are still in " + root + ": " + strings.Join(shown, ", ")
}
