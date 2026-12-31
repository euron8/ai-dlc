package update

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// oneLineHolds fails unless said holds want and no line of it begins with what follows the line end of the name.
func oneLineHolds(t *testing.T, kind, said, want string) {
	t.Helper()
	if !strings.Contains(said, want) {
		t.Errorf("%s: %q does not hold %q", kind, said, want)
	}
	for _, l := range strings.FieldsFunc(said, func(r rune) bool { return r == '\n' || r == '\r' }) {
		if strings.HasPrefix(l, "ZZ") {
			t.Errorf("%s: a line is begun by the name: %q", kind, said)
		}
	}
}

// No message of the update has a line that a file's name, or what git wrote, begins.
func TestMessagesHoldANameOnOneLine(t *testing.T) {
	basetest.Beside(t)
	const name = "a\nZZ b"

	w, _ := basetest.World(t)
	gitDir := w.Root + "/" + name
	at := pullRunsFile(gitDir, "dirty-snapshot")
	must(t, w.FS.Mkdir(pullRunsFile(gitDir, ""), 0o755))
	must(t, w.FS.WriteFile(at, []byte("no record\n"), 0o644))
	_, _, err := pullRunsSnapshot(w, gitDir)
	oneLineHolds(t, "a path in an error", fmt.Sprint(err), base.ShownName(at)+": ")

	oneLineHolds(t, "a list", applyShownList([]string{"c", name}), "c "+base.ShownName(name))

	said := func(base.Cmd) base.Out { return base.Out{Exit: 1, Stderr: []byte("error: " + name + "\n")} }
	_, err = selfupGit(said, base.Cmd{}, "read-tree")
	oneLineHolds(t, "git's words", fmt.Sprint(err), "git read-tree: exit 1: "+base.ShownName("error: "+name))
	oneLineHolds(t, "git's words cut at a line", pullGitFailed("cat-file", base.Out{Exit: 1, Stderr: []byte("x\rZZ\n")}).Error(), base.ShownName("x\rZZ"))
	_, why := reportHookSaid(base.Out{Exit: 2, Stderr: []byte(name + "\n")}, "/no/project", "")
	oneLineHolds(t, "a check's words", why, "(exit 2): "+base.ShownName(name))

	err = shownErr(fmt.Errorf("chdir %s: %w", name, base.ErrTimeout))
	oneLineHolds(t, "a start that failed", err.Error(), base.ShownName("chdir "+name+": "+base.ErrTimeout.Error()))
	if !errors.Is(err, base.ErrTimeout) {
		t.Errorf("the quoted error is no longer the one it wraps: %v", err)
	}

	remedy := ignoreRemedy(name, "rule")
	oneLineHolds(t, "a printed command", remedy, ignoreAdd(name))
	if strings.Contains(remedy, "ignore it by its exact path") {
		t.Errorf("no line of .gitignore can hold the name: %q", remedy)
	}
	if kept := ignoreRemedy("a b", "rule"); !strings.Contains(kept, "the line `a b`") {
		t.Errorf("an ordinary name: %q", kept)
	}

	for word, want := range map[string]string{"a/b": "a/b", "a b": "'a b'", "it's": `'it'\''s'`, "": "''", "\u00e9": "'\u00e9'"} {
		if got := nextQuote(word); got != want {
			t.Errorf("%q is quoted %s, want %s", word, got, want)
		}
	}
}

// A command with such a name in it is typed as it is printed, and the program is given the name's own bytes.
func TestCommandWithALineEndIsTyped(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	const name = "a\nZZ 'b'\\c\r\x01\x7f\u2028\xffd"
	line := NextStep(PullRecordVerb, "B", "T", "--", name)
	got, said := typedProject{t: t, w: w}.received(line)
	want := append(strings.Fields(PullRecordVerb), "B", "T", "--", name)
	if said != "" || !slices.Equal(got, want) || strings.ContainsAny(line, "\n\r") {
		t.Errorf("%q: the program is given %q, want %q. %s", line, got, want, said)
	}
	region := "<(git -C " + reportWord(name) + " show T:p)"
	if got := reportNormal(region, "T"); got != "<(git -C <dist> show T:p)" {
		t.Errorf("a clone's path with a line end is kept in %q", got)
	}
}

// The texts that are compared stay comparable when a path in them is quoted.
func TestQuotedTextsStillCompare(t *testing.T) {
	basetest.Beside(t)
	shown := base.ShownName("a\nZZ")
	refused := ClassifyAnswer[ClassifyFinding]{State: ClassifyRan, Refusals: []ClassifyRefusal{{Detector: "drift", Cause: "unreadable", Text: shown}}}
	if name, why := reportWhyNot(refused, "other"); name != "drift" || why != "unreadable: "+shown {
		t.Errorf("why a detector refused: %q, %q", name, why)
	}
	const gone = "the temporary directory did not take it"
	if got := ledgerNotLaid(shownErr(fmt.Errorf("a\nZZ: %w", errors.New("/tmp/x is full")))).Error(); got != gone {
		t.Errorf("a cause that names a path: %q", got)
	}
}
