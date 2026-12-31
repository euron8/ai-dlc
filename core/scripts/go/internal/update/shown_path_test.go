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

// Text of a document that would end a line, or act on a terminal, is quoted where it is printed; other text, a tab
// included, is printed as it is.
func TestDocumentTextIsShownOnOneLine(t *testing.T) {
	texts := []string{"a\u2028b", "a\x1bb", "a\tb", "a \"b\" c", "a\xffb"}
	bars := "    | \"a\\u2028b\"\n    | \"a\\x1bb\"\n    | a\tb\n    | a \"b\" c\n    | \"a\\xffb\"\n"
	o := applyReadopt{Name: "o.md", Rel: "o.md", Short: "abc", Override: applyOverride{BaseSHA: "x\u2028y"}}
	stale, unadopted := o, o
	stale.Stale, unadopted.Unadopted = texts, texts
	_, checked := applyReadoptVerdict(stale)
	_, taken := applyReadoptVerdict(unadopted)
	inBody, inCore := []byte("## O\u2028ne\ntext\n### T\two\nmore\n"), []byte("was\n")
	nested := applyReadopt{Override: applyOverride{Body: inBody}, Shadow: applyShadow{Anchors: []string{"O\u2028ne", "T\two"}},
		AtBase: [][]byte{inCore, inCore}, AtTheirs: [][]byte{[]byte("now\n"), []byte("then\n")}}
	_, _, shares := applyMergePlan(nested)
	twin := nested
	twin.Override.Body, twin.Shadow.Anchors = []byte("## One\ntext\n### T\u2028wo\nmore\n"), []string{"One", "T\u2028wo"}
	_, _, sharesInner := applyMergePlan(twin)
	none := nested
	none.Override.Body = []byte("text\n")
	_, _, absent := applyMergePlan(none)
	broken := func(anchor string) string {
		_, _, err := applyMergeBody([]byte("a\n"), []applyMergePart{{First: 1, Last: 1, Anchor: anchor}}, func(_, _, _ []byte) ([]byte, bool, error) {
			return nil, false, errors.New("no merge")
		})
		return fmt.Sprint(err)
	}
	var moved strings.Builder
	ledgerMovePrint(&moved, "v", "l", "a", LedgerMove{Outcome: LedgerMoved, Moved: []string{"PC-1 a\u2028b", "PC-2 a\tb"}, Stuck: []string{"PC-3 a\x1bb", "PC-4 a b"}})
	for _, c := range []struct{ name, said, want string }{
		{"lines core dropped", strings.Join(checked, "\n"), bars},
		{"the base of lines core dropped", strings.Join(checked, "\n"), `copied from core@"x\u2028y" that core@abc no longer has`},
		{"lines not taken", strings.Join(taken, "\n"), bars},
		{"lines a stamp is refused for", strings.Join(applyStampRefusal(stale, "readopt", ""), "\n"), bars},
		{"lines of the dossier", strings.Join(applyDossierList(texts, "why"), "\n"), bars},
		{"no heading in the body", absent, "holds none of them, so no text can be placed: #\"O\\u2028ne\", #T\two"},
		{"headings that share lines", shares, "#\"O\\u2028ne\" and #T\two share lines"},
		{"the inner heading", sharesInner, `#One and #"T\u2028wo" share lines`},
		{"a merge that failed", broken("O\u2028ne"), `#"O\u2028ne": no merge`},
		{"a merge that failed, a tab", broken("O\tne"), "#O\tne: no merge"},
		{"the titles that moved", moved.String(), "stay).\n  \"PC-1 a\\u2028b\"\n  PC-2 a\tb\n"},
		{"the titles that cannot move", moved.String(), "\n  \"PC-3 a\\x1bb\"\n  PC-4 a b\n"},
	} {
		if !strings.Contains(c.said, c.want) {
			t.Errorf("%s: %q does not hold %q", c.name, c.said, c.want)
		}
	}
}

// The rows of three ledger verbs quote a heading that would end the line; the reader of the blocks has made a tab in one a blank.
func TestLedgerRowsShowAHeadingOnOneLine(t *testing.T) {
	basetest.Beside(t)
	w, ctl, refs := ledgerTestWorld(t)
	put(t, w.Root, "blocks.md", "## O\u2028ne\nbody\n### T\two\nbody\n### Three\nbody\n")
	put(t, w.Root, ledgerExtDir+"/x.md", "---\npush_candidate: true\n---\n## O\u2028ne\nbody\n### T\two\nbody\n### Three\nbody\n")
	put(t, w.Root, LedgerFile, "## PC-S1-A\nverify: theirs_has core/none\u2028.sh \"x\"\n\n## O\u2028dd\nverify: manual\n\n## Plain one\nverify: manual\n")
	for _, c := range []struct {
		name string
		run  func() base.Result
		ends []string // of the lines printed
	}{
		{"the digests", func() base.Result { return ledgerDigestRun(w, []string{"blocks.md"}) }, []string{"\t\"## O\\u2028ne\"", "\t### T wo", "\t### Three"}},
		{"the drain", func() base.Result { return ledgerDrainRun(w, []string{refs.Theirs, "--dist", refs.Dist}) }, []string{"\t\"## O\\u2028ne\"", "\t### T wo", "\t### Three"}},
	} {
		was := len(ctl.Stdout())
		res := c.run()
		lines := strings.Split(strings.TrimSuffix(ctl.Stdout()[was:], "\n"), "\n")
		if res.Exit != 0 || len(lines) != len(c.ends) {
			t.Errorf("%s: %+v %q %s", c.name, res, lines, ctl.Stderr())
			continue
		}
		for i, end := range c.ends {
			if !strings.HasSuffix(lines[i], end) {
				t.Errorf("%s: %q does not end in %q", c.name, lines[i], end)
			}
		}
	}
	was := len(ctl.Stdout())
	res := ledgerReverifyRun(w, []string{refs.Theirs, "--base", refs.Base, "--dist", refs.Dist})
	said := ctl.Stdout()[was:]
	if res.Exit != 0 || strings.Contains(said, "\u2028") || !strings.Contains(said, "\t\"O\\u2028dd\"\t") || !strings.Contains(said, "\tPlain one\t") || !strings.Contains(said, "\tPC-S1-A\t\"") {
		t.Errorf("the re-verification: %+v %q %s", res, said, ctl.Stderr())
	}
}
