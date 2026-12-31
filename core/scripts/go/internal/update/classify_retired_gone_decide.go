package update

import (
	"regexp"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

const classifyRetiredWordLimit = "Not covered: a word core never had, a word its rulebook still holds, a plain word no program of core " +
	"showed to be a status, and a retired word put in other words."

// classifyRetiredLetGo stands in the one note that names the words let go, by which the pull's report picks it out.
const classifyRetiredLetGo = " plain word(s) left the rulebook with no program witness and are read as emphasis, not status: "

// classifyRetiredDeletionSkipped says whether a program that was deleted and not renamed shows nothing about the
// words it held. A program that another took over lost its words with its text, not because core stopped saying them.
// Only one that a replaced row names is skipped.
func classifyRetiredDeletionSkipped(path string, replaced []base.Replacement) bool {
	return slices.ContainsFunc(replaced, func(r base.Replacement) bool { return r.Old == path })
}

// Two names a release can drop that no table holds, because which of them are dropped is a matter of the two
// releases a pull goes between: a place under a variable, and a status word.

var (
	classifyRetiredVarPath = regexp.MustCompile(`\$[A-Za-z_][A-Za-z0-9_]*/[A-Za-z0-9._/-]+`)
	classifyRetiredWord    = regexp.MustCompile(`^[A-Z][A-Z0-9_]{3,}(-[A-Z0-9_]+)*$`)
)

// classifyRetiredPrograms is where core's programs stood before they were Go. The Go tree is asked for beside it.
var classifyRetiredPrograms = []string{"core/scripts/*.sh", "core/hooks/*.sh", "core/git-hooks/*", "core/skills/ai-dlc-update/reconcile/*.sh"}

// classifyRetiredProgram says whether a core file is a program that can show a plain word was a status.
func classifyRetiredProgram(path string) bool {
	if strings.HasPrefix(path, "core/scripts/go/") {
		return strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go")
	}
	return classifyRulebookHas(classifyRetiredPrograms, path)
}

// classifyRetiredVarPaths is every "$VAR/path" on a line of a text that is no comment. A NUL byte is read as not
// there; a byte that is not ASCII ends a path.
func classifyRetiredVarPaths(text string) classifyRetiredSet {
	set := classifyRetiredSet{}
	for _, line := range strings.Split(strings.ReplaceAll(text, "\x00", ""), "\n") {
		if strings.HasPrefix(base.TrimLeftSpaceC(line), "#") {
			continue
		}
		for _, m := range classifyRetiredVarPath.FindAllString(line, -1) {
			set[m] = true
		}
	}
	return set
}

// classifyRetiredPathRows is what a project's copy of a core file still says of the places the release stopped
// using in that file. The row names the core file.
func classifyRetiredPathRows(core, was, is, ours string) (rows []ClassifyFinding) {
	retired := classifyRetiredVarPaths(was).without(classifyRetiredVarPaths(is))
	if len(retired) == 0 {
		return nil
	}
	held := classifyRetiredVarPaths(ours)
	for _, token := range retired.list() {
		if held[token] {
			rows = append(rows, ClassifyFinding{Status: ClassifyRetiredContractToken, Path: core, Detail: token})
		}
	}
	return rows
}

func classifyRetiredWordByte(c byte) bool { return base.IsAlnumC(c) || c == '_' || c == '-' }

// classifyRetiredSplit cuts a text at every byte a word cannot hold.
func classifyRetiredSplit(text string) []string {
	var words []string
	at := -1
	for i := 0; i <= len(text); i++ {
		switch in := i < len(text) && classifyRetiredWordByte(text[i]); {
		case in && at < 0:
			at = i
		case !in && at >= 0:
			words, at = append(words, text[at:i]), -1
		}
	}
	return words
}

// classifyRetiredWords adds a text's status words to set: four capitals or more, read bare. In a rulebook a NUL
// ends a word.
func classifyRetiredWords(set classifyRetiredSet, text string) {
	for _, w := range classifyRetiredSplit(text) {
		if classifyRetiredWord.MatchString(w) {
			set[w] = true
		}
	}
}

// classifyRetiredCodeWords is the status words a program holds outside its comment lines. A NUL byte is read as not
// there.
func classifyRetiredCodeWords(text string) classifyRetiredSet {
	set := classifyRetiredSet{}
	for _, line := range strings.Split(strings.ReplaceAll(text, "\x00", ""), "\n") {
		if t := base.TrimLeftSpaceC(line); !strings.HasPrefix(t, "#") && !strings.HasPrefix(t, "//") {
			classifyRetiredWords(set, line)
		}
	}
	return set
}

// classifyRetiredJoined cuts words into those with a "-" or "_", which are statuses by their form, and the rest,
// which a program has to show to have been one.
func classifyRetiredJoined(words classifyRetiredSet) (joined, plain classifyRetiredSet) {
	joined, plain = classifyRetiredSet{}, classifyRetiredSet{}
	for w := range words {
		if strings.ContainsAny(w, "-_") {
			joined[w] = true
		} else {
			plain[w] = true
		}
	}
	return joined, plain
}

// classifyRetiredWordRows is a row for each line of a layer file and each retired word on it.
func classifyRetiredWordRows(retired classifyRetiredSet, files []classifyRetiredText) (rows []ClassifyFinding) {
	for _, f := range files {
		for i, line := range strings.Split(f.Text, "\n") {
			seen := classifyRetiredSet{}
			for _, w := range classifyRetiredSplit(line) {
				if retired[w] && !seen[w] {
					seen[w] = true
					rows = append(rows, ClassifyFinding{Status: ClassifyRetiredLayerToken, Path: f.Path, Line: i + 1, Detail: w})
				}
			}
		}
	}
	return rows
}
