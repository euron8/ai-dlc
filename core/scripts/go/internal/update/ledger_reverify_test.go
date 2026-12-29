package update

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/fstest"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const ledgerTestRec = "# digest, entry, reason\n"

// ledgerTestHistory is a history written out for one git fast-import.
type ledgerTestHistory struct{ in strings.Builder }

// commit adds a commit to a branch. from says where it stands: "" for the branch as it is in this history. files are
// a name, then its text; no text takes the file out.
func (h *ledgerTestHistory) commit(branch, from, merge, message string, files ...string) {
	fmt.Fprintf(&h.in, "commit refs/heads/%s\ncommitter t <t@example.invalid> 1000000000 +0000\ndata %d\n%s\n", branch, len(message), message)
	if from != "" {
		fmt.Fprintf(&h.in, "from %s\n", from)
	}
	if merge != "" {
		fmt.Fprintf(&h.in, "merge refs/heads/%s\n", merge)
	}
	for i := 0; i < len(files); i += 2 {
		if files[i+1] == "" {
			fmt.Fprintf(&h.in, "D %s\n", files[i])
		} else {
			fmt.Fprintf(&h.in, "M 100644 inline %s\ndata %d\n%s\n", files[i], len(files[i+1]), files[i+1])
		}
	}
}

func (h *ledgerTestHistory) write(t *testing.T, w base.World, dir string) {
	t.Helper()
	if out := w.Run(base.Cmd{Dir: dir, Argv: []string{"git", "fast-import", "--quiet"}, Stdin: []byte(h.in.String())}); out.Err != nil || out.Exit != 0 {
		t.Fatalf("fast-import: %d %v %s", out.Exit, out.Err, out.Stderr)
	}
}

// ledgerTestMade is a distribution as its files, with the commits of its two releases.
type ledgerTestMade struct {
	files        fstest.MapFS
	base, theirs string
}

// ledgerTestDist is a distribution of two releases, 1.0.0 (base) and 1.1.0 (theirs), with commits between them. Git
// makes it once for a test process; each test gets its own copy.
var ledgerTestDist = sync.OnceValues(func() (made ledgerTestMade, err error) {
	d, err := os.MkdirTemp("", "ledger-dist")
	if err != nil {
		return made, err
	}
	defer os.RemoveAll(d)
	var h ledgerTestHistory
	commit := func(message string, files ...string) { h.commit("main", "", "", message, files...) }
	commit("1.0.0", "VERSION", "1.0.0\n", ledgerRefusalRec, ledgerTestRec, "core/scripts/a.sh", "old text\nkept text\n",
		"core/scripts/gone.sh", "x\n", "scripts/tool.sh", "x\n", "core/raw.md", "a\x00b\n", "core/scripts/b.sh", "b\n", "core/scripts/one/twin.sh", "1\n", "core/scripts/two/twin.sh", "2\n",
		"docs/n.md", "n\n", "core/fixtures/own/.dist-only", "x\n", "core/fixtures/own/run.sh", "x\n")
	commit("fix a.sh for PC-S1-NAMED", "core/scripts/a.sh", "new text\nkept text\nskill-commit = 1\n")
	commit("notes on PC-S1-DOCS and PC-S7", "docs/n.md", "n2\n")
	commit("b\n\nNot-discharged: PC-S1-CITED", "core/scripts/b.sh", "b2\n")
	commit("other PC-S1-OFF", "core/scripts/b.sh", "b3\n")
	commit("raw PC-S1-RAW", "core/raw.md", "a\x00PC-S1-RAW\n")
	commit("1.1.0", "VERSION", "1.1.0\n", "core/scripts/gone.sh", "", "scripts/tool.sh", "")
	var ids []string
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"fast-import", "--quiet"}, {"reset", "-q", "--hard"}, {"rev-parse", "main~6", "main"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir, cmd.Env, cmd.Stdin = d, basetest.CleanEnv(), strings.NewReader(h.in.String())
		out, err := cmd.CombinedOutput()
		if err != nil {
			return made, fmt.Errorf("git %s: %v: %s", args[0], err, out)
		}
		ids = strings.Fields(string(out))
	}
	made = ledgerTestMade{files: fstest.MapFS{}, base: ids[0], theirs: ids[1]}
	err = fs.WalkDir(os.DirFS(d), ".", func(name string, e fs.DirEntry, err error) error {
		if err != nil || name == "." || strings.HasSuffix(name, ".sample") {
			return err
		}
		file := &fstest.MapFile{Mode: fs.ModeDir | 0o755}
		if !e.IsDir() {
			file.Mode = 0o644
			file.Data, err = os.ReadFile(filepath.Join(d, name))
		}
		made.files[name] = file
		return err
	})
	return made, err
})

// ledgerTestWorld is a project and its own copy of ledgerTestDist.
func ledgerTestWorld(t *testing.T) (w base.World, ctl *basetest.Control, refs LedgerRefs) {
	t.Helper()
	w, ctl = basetest.World(t, basetest.Installed())
	ctl.SetEnv("TMPDIR", t.TempDir())
	made, err := ledgerTestDist()
	must(t, err)
	d := t.TempDir()
	must(t, os.CopyFS(d, made.files))
	put(t, w.Root, "docs/mine.md", "local words\n")
	put(t, w.Root, "scripts/tool.sh", "own\n")
	put(t, w.Root, "scripts/mine.sh", "own\n")
	put(t, w.Root, "src/core/tool.py", "own\n")
	put(t, w.Root, "core/build.py", "own\n")
	put(t, w.Root, "scripts/ai-"+"dlc/a.sh", "old text\nkept text\n")
	return w, ctl, LedgerRefs{Dist: d, Base: made.base, Theirs: made.theirs}
}

// ledgerTestRows re-verifies a ledger and gives the rows as "STATUS ENTRY", and the details by those words.
func ledgerTestRows(t *testing.T, w base.World, refs LedgerRefs, ledger string) ([]string, map[string]string) {
	t.Helper()
	put(t, w.Root, LedgerFile, ledger)
	git(t, w, w.Root, "add", "-A")
	rows, err := LedgerReverify(w, refs, "")
	if err != nil {
		t.Fatalf("%v\n%s", err, ledger)
	}
	var got []string
	details := map[string]string{}
	for _, r := range rows {
		key := r.Status + " " + r.Entry
		got = append(got, key)
		details[key] = r.Detail
	}
	return got, details
}

func TestLedgerReverifyReceipts(t *testing.T) {
	basetest.Beside(t)
	w, _, refs := ledgerTestWorld(t)
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		if c.Argv[0] == "bash" && c.Argv[1] == "-c" && c.Group != base.GroupShared {
			t.Errorf("%q shares its group's signals as %d", c.Argv, c.Group)
		}
		return run(c)
	}
	const at = `git -C "$DIST" show "$THEIRS:` + `core/scripts/a.sh" | grep -q `
	const copyOf = "scripts/ai-" + "dlc/a.sh"
	cases := []struct{ name, receipt, want, detail string }{
		{"has, fixed", `theirs_has core/scripts/a.sh "old text"`, LedgerCloseCandidate, "ADOPTED UPSTREAM (v1.1.0"},
		{"has, live", `theirs_has core/scripts/a.sh "kept text"`, LedgerStillLive, "still has"},
		{"has, vacuous", `theirs_has core/scripts/a.sh "never"`, LedgerNeedsReview, "vacuous"},
		{"lacks, absorbed", `theirs_lacks core/scripts/a.sh "new text"`, LedgerCloseCandidate, "v1.1.0"},
		{"lacks, vacuous", `theirs_lacks core/scripts/a.sh "kept text"`, LedgerNeedsReview, "vacuous"},
		{"lacks, other spelling", `theirs_lacks core/scripts/a.sh "skill_commit"`, LedgerNeedsReview, "skill-commit"},
		{"lacks, the project has it", `theirs_lacks core/scripts/a.sh "local words"`, LedgerStillLive, "still lacks"},
		{"lacks, nobody has it", `theirs_lacks core/scripts/a.sh "nobody"`, LedgerNeedsReview, "unfalsifiable"},
		{"found by its name", `theirs_has ` + copyOf + ` "old text"`, LedgerCloseCandidate, "found by its name"},
		{"two files of the name", `theirs_has old/twin.sh "x"`, LedgerNeedsReview, "no single file"},
		{"a script that is gone", `theirs_has core/scripts/gone.sh "x"`, LedgerNeedsReview, "not at theirs"},
		{"a script gone, one of its name left", `theirs_has core/old/a.sh "old text"`, LedgerNeedsReview, "not at theirs"},
		{"sh, live", "sh " + at + `"kept"`, LedgerStillLive, "still reproduces"},
		{"sh, fixed", "sh " + at + `"old"`, LedgerCloseCandidate, "ADOPTED UPSTREAM (v1.1.0"},
		{"sh, fixed before base", "sh " + at + `"never"`, LedgerCloseCandidate, "already did not at base"},
		{"sh, base not asked", `sh [ -z "$BASE" ]`, LedgerCloseCandidate, "was not checked"},
		{"sh, no such command", `sh : "$THEIRS"; no-such-command-u6`, LedgerNeedsReview, "exited 127"},
		{"sh, git fails", `sh git -C "$DIST" show "$THEIRS:none"`, LedgerNeedsReview, "exited 128"},
		{"sh, a signal", `sh : "$THEIRS"; kill -TERM $$`, LedgerNeedsReview, "exited 143"},
		{"sh, a script that is gone", `sh git -C "$DIST" grep -q x "$THEIRS" -- core/scripts/gone.sh`, LedgerNeedsReview, "gone.sh"},
		{"sh, a file of the project is gone", `sh : "$THEIRS"; grep -q x docs/none.md || exit 1`, LedgerNeedsReview, "docs/none.md"},
		{"sh, a script gone, the tree entered", `sh cd "$THEIRS_TREE" && grep -q x scripts/tool.sh`, LedgerNeedsReview, "tool.sh"},
		{"sh, a script gone, the project has its own", `sh git -C "$DIST" grep -q x "$THEIRS" -- scripts/tool.sh`, LedgerNeedsReview, "tool.sh"},
		{"sh, a script of the project alone", `sh : "$THEIRS"; grep -q nothing scripts/mine.sh`, LedgerCloseCandidate, "already did not at base"},
		{"sh, a script gone, the tree in a variable", `sh T="$THEIRS_TREE"; grep -q x "$T"/core/scripts/gone.sh`, LedgerNeedsReview, "gone.sh"},
		{"sh, a script gone, the tree cut", `sh grep -q x "${THEIRS_TREE%/}/core/scripts/gone.sh"`, LedgerNeedsReview, "gone.sh"},
		{"sh, a script named by a variable", `sh f=a.sh; git -C "$DIST" show "$THEIRS:` + `core/scripts/$f" | grep -q "old text"`, LedgerNeedsReview, "through a variable"},
		{"sh, a script named by a variable, live", `sh f=a.sh; git -C "$DIST" show "$THEIRS:` + `core/scripts/$f" | grep -q kept`, LedgerStillLive, "still reproduces"},
		{"sh, a file of the project is gone, grep's own exit", `sh : "$THEIRS"; grep -q x docs/none.md`, LedgerNeedsReview, "exited 2, but files"},
		{"sh, a file gone, quoted in part", `sh : "$THEIRS"; grep -q x "$CONSUMER"/docs/none.md`, LedgerNeedsReview, "docs/none.md"},
		{"sh, a file gone, a brace", `sh : "$THEIRS"; grep -q x "${CONSUMER}/docs/none.md"`, LedgerNeedsReview, "docs/none.md"},
		{"sh, a file gone, a dot first", `sh : "$THEIRS"; grep -q x ./docs/none.md`, LedgerNeedsReview, "docs/none.md"},
		{"sh, a directory that is now a file", `sh : "$THEIRS"; grep -rq nothing docs/mine.md/`, LedgerNeedsReview, "docs/mine.md/"},
		{"sh, a directory", `sh : "$THEIRS"; grep -rq nothing docs/`, LedgerCloseCandidate, "already did not at base"},
		{"sh, the release only defaulted, on the installed copy", `sh test -n "${THEIRS:-}" && grep -q kept ` + copyOf, LedgerNeedsReview, "unfalsifiable"},
		{"sh, a script upstream gave up, the project's own by name", `sh : "$THEIRS"; grep -q nothing "$CONSUMER"/scripts/tool.sh`, LedgerCloseCandidate, "already did not at base"},
		{"sh, the checkout as a default", `sh grep -q nothing "${R:-$DIST}/core/raw.md"`, LedgerNeedsReview, "checkout"},
		{"sh, the tree as a default", `sh D="${R:-$THEIRS_TREE}"; grep -q nothing "$D/VERSION"`, LedgerCloseCandidate, "was not checked"},
		{"sh, a script gone, the tree as a default", `sh D="${R:-$THEIRS_TREE}"; grep -q x "$D/core/scripts/gone.sh"`, LedgerNeedsReview, "gone.sh"},
		{"sh, a script gone, no release named", `sh grep -q nothing core/scripts/gone.sh`, LedgerNeedsReview, "gone.sh"},
		{"sh, a core script of the project alone", `sh grep -q nothing core/build.py`, LedgerCloseCandidate, ""},
		{"sh, a core script of the project by name", `sh : "$THEIRS"; grep -q nothing "$CONSUMER/core/build.py"`, LedgerCloseCandidate, "already did not at base"},
		{"sh, a core directory of the project", `sh : "$THEIRS"; ! test -f src/core/tool.py`, LedgerCloseCandidate, "already did not at base"},
		{"sh, a document through a variable", `sh for f in raw.md; do git -C "$DIST" show "$THEIRS:` + `core/$f" | grep -q nothing && exit 0; done; exit 1`, LedgerCloseCandidate, "already did not at base"},
		{"sh, a guarded clone given to git", `sh git -C "${DIST:?}" show "$THEIRS:` + `core/scripts/a.sh" | grep -q kept`, LedgerStillLive, ""},
		{"sh, base only defaulted", `sh git -C "$DIST" show "$THEIRS:` + `core/scripts/a.sh" | grep -q nothing${BASE:+}`, LedgerCloseCandidate, "already did not at base"},
		{"sh, a script upstream gave up, in a receipt of the project alone", `sh grep -q nothing scripts/tool.sh`, LedgerCloseCandidate, ""},
		{"sh, a file gone, joined to its option", `sh : "$THEIRS"; grep -q -f"docs/none.md" docs/mine.md`, LedgerNeedsReview, "docs/none.md"},
		{"sh, a file gone, its root cut", `sh : "$THEIRS"; grep -q x "${CONSUMER%/}/docs/none.md"`, LedgerNeedsReview, "but files"},
		{"manual, a wide space at the end", "manual\u00a0", LedgerHandReview, "nothing to run"},
		{"sh, its output goes nowhere", `sh : "$THEIRS"; [ -c /dev/stdout ] && [ -c /dev/stderr ]`, LedgerStillLive, ""},
		{"sh, a wide space at the end", "sh " + at + "`old`\u00a0", LedgerNeedsReview, "some locales"},
		{"has, a wide space at the end", "theirs_has core/scripts/a.sh \"old text\"\u00a0", LedgerNeedsReview, "some locales"},
		{"has, a wide space before the text", "theirs_has core/scripts/a.sh \u00a0\"old text\"", LedgerNeedsReview, "some locales"},
		{"sh, the checkout, cut", `sh grep -q x "${DIST%/}/VERSION"`, LedgerNeedsReview, "checkout"},
		{"sh, the checkout", `sh grep -q x "$DIST/VERSION"`, LedgerNeedsReview, "checkout"},
		{"sh, does not parse", `sh echo "x`, LedgerNeedsReview, "does not parse"},
		{"sh, nothing", `sh`, LedgerNeedsReview, "names no command"},
		{"sh, the tree", `sh grep -q kept "$THEIRS_TREE/core/scripts/a.sh"`, LedgerStillLive, "still reproduces"},
		{"sh, only an installed copy", `sh grep -q old ` + copyOf, LedgerNeedsReview, "shipped as core/scripts/a.sh"},
		{"sh, only the project's own", `sh grep -q local docs/mine.md`, LedgerStillLive, "no release can settle"},
		{"sh, a child left behind", `sh while [ -e docs/mine.md ]; do sleep 0.1; done & : "$THEIRS"`, LedgerStillLive, "still reproduces"},
		{"sh, runs in the project", `sh [ "$PWD" = "$CONSUMER" ] && [ "${#THEIRS}" = 40 ]`, LedgerStillLive, "still reproduces"},
		{"manual", "manual", LedgerHandReview, "v1.1.0"},
		{"no verb", "", LedgerNeedsReview, "opens with none"},
		{"unknown verb", "shell x", LedgerNeedsReview, "opens with none"},
	}
	name := func(i int) string { return "PC-S9-T" + string(rune('A'+i/26)) + string(rune('A'+i%26)) }
	var ledger strings.Builder
	for i, c := range cases {
		ledger.WriteString("## " + name(i) + "\nverify: " + c.receipt + "\n\n")
	}
	got, details := ledgerTestRows(t, w, refs, ledger.String())
	must(t, os.Remove(filepath.Join(w.Root, "docs/mine.md"))) // which ends the child left behind
	if len(got) != len(cases)+1 || got[len(got)-1] != LedgerReceiptsUndecided+" (receipt base controls)" {
		t.Fatalf("%d rows for %d receipts:\n%s", len(got), len(cases), strings.Join(got, "\n"))
	}
	for i, c := range cases {
		key := c.want + " " + name(i)
		if got[i] != key || !strings.Contains(details[key], c.detail) {
			t.Errorf("%s: %s, want %s with %q\n%s", c.name, got[i], key, c.detail, details[got[i]])
		}
	}
}

func TestLedgerReverifyNaming(t *testing.T) {
	basetest.Beside(t)
	w, _, refs := ledgerTestWorld(t)
	const has = "\nverify: theirs_has core/scripts/a.sh \"kept text\"\n"
	got, details := ledgerTestRows(t, w, refs, "## PC-S1-NAMED"+has+"## PC-S1-DOCS"+has+"## PC-S1-CITED"+has+"## PC-S1-OFF"+has+
		"## PC-S7-ONE\n## PC-S7-TWO and more\n## PC-S7-THREE\n## PC-S1-NEVER"+has+"## PC-S1-NAMED\n**WITHDRAWN (x)**\n")
	want := []string{LedgerNamedUpstream + " PC-S1-NAMED", LedgerStillLive + " PC-S1-NAMED", LedgerNamedDocsOnly + " PC-S1-DOCS", LedgerStillLive + " PC-S1-DOCS",
		LedgerNamedCitedOnly + " PC-S1-CITED", LedgerStillLive + " PC-S1-CITED", LedgerNamedOffSubject + " PC-S1-OFF", LedgerStillLive + " PC-S1-OFF",
		LedgerNamedAmbiguous + " PC-S7", LedgerStillLive + " PC-S1-NEVER", LedgerReceiptsUndecided + " (receipt base controls)"}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if d := details[LedgerNamedAmbiguous+" PC-S7"]; !strings.Contains(d, "3 open entries") || !strings.Contains(d, "None of them changes") {
		t.Errorf("ambiguous: %s", d)
	}
}

// A change that belongs to another entry, a release that answers for what came before it, and a merge.
func TestLedgerReverifySibling(t *testing.T) {
	basetest.Beside(t)
	w, _, refs := ledgerTestWorld(t)
	d := refs.Dist
	step := func(message, file, text string) {
		put(t, d, file, text)
		git(t, w, d, "add", "-A")
		git(t, w, d, "commit", "-qm", message)
	}
	const f = "core/scripts/s.sh"
	step("s", f, "mine\n2\n3\n4\n5\n6\n7\nits\n")
	step("PC-S2-X and PC-S2-Y", f, "mine\n2\n3\n4\n5\n6\n7\nits now\n")
	step("change it for nobody", f, "mine too\n2\n3\n4\n5\n6\n7\nits now\n")
	step("PC-S3-REL", "VERSION", "1.2.0\n")
	git(t, w, d, "checkout", "-q", "-b", "side")
	step("side", f, "mine too\n2\n3\n4\n5\n6\n7\nits side\n")
	git(t, w, d, "checkout", "-q", "main")
	step("main", "docs/n.md", "n3\n")
	git(t, w, d, "merge", "-q", "--no-ff", "-m", "PC-S4-X with PC-S2-Y", "side")
	refs.Theirs = git(t, w, d, "rev-parse", "HEAD")
	has := func(text string) string { return "\nverify: theirs_lacks " + f + " \"" + text + "\"\n" }
	got, _ := ledgerTestRows(t, w, refs, "## PC-S2-X"+has("mine")+"## PC-S2-Y"+has("its")+"## PC-S3-REL"+has("mine")+"## PC-S4-X"+has("mine"))
	want := []string{LedgerNamedSiblingAttributed + " PC-S2-X", LedgerCloseCandidate + " PC-S2-X", LedgerNamedUpstream + " PC-S2-Y", LedgerCloseCandidate + " PC-S2-Y",
		LedgerNamedUpstream + " PC-S3-REL", LedgerCloseCandidate + " PC-S3-REL", LedgerNamedSiblingAttributed + " PC-S4-X", LedgerCloseCandidate + " PC-S4-X"}
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// The version of a close is the release that carries the change, not theirs.
func TestLedgerReverifyVersion(t *testing.T) {
	basetest.Beside(t)
	w, _, refs := ledgerTestWorld(t)
	put(t, refs.Dist, "VERSION", "1.2.0\n")
	git(t, w, refs.Dist, "commit", "-qam", "1.2.0")
	refs.Theirs = "main"
	_, details := ledgerTestRows(t, w, refs, "## PC-S1-A\nverify: theirs_has core/scripts/a.sh \"old text\"\n")
	if d := details[LedgerCloseCandidate+" PC-S1-A"]; !strings.Contains(d, "v1.1.0") || strings.Contains(d, "v1.2.0") {
		t.Errorf("%q", d)
	}
}

func TestLedgerReverifyInputs(t *testing.T) {
	basetest.Beside(t)
	const entry = "## PC-S1-A\nverify: manual\n"
	has := func(w base.World, text string) string { put(t, w.Root, LedgerFile, text); return "" }
	w, _, good := ledgerTestWorld(t)
	for _, c := range []struct {
		name string
		do   func(w base.World, refs *LedgerRefs) (ledger string)
		rows string
		fail bool
	}{
		{"no ledger, and nothing else asked", func(_ base.World, r *LedgerRefs) string { *r = LedgerRefs{Dist: "/none"}; return "" }, "", false},
		{"no entry", func(w base.World, r *LedgerRefs) string { r.Theirs = "none"; return has(w, "# Ledger\n") }, "", false},
		{"base is theirs", func(w base.World, r *LedgerRefs) string { r.Base = r.Theirs; return has(w, entry) }, LedgerHandReview, false},
		{"theirs does not resolve", func(w base.World, r *LedgerRefs) string { r.Theirs = "none"; return has(w, entry) }, LedgerInputUnresolved, true},
		{"base does not resolve", func(w base.World, r *LedgerRefs) string { r.Base = "none"; return has(w, entry) }, LedgerInputUnresolved, true},
		{"a named ledger is not there", func(base.World, *LedgerRefs) string { return "none.md" }, LedgerInputUnresolved, true},
		{"a named ledger with a dot-dot part", func(w base.World, _ *LedgerRefs) string {
			put(t, w.Root, "docs/other.md", entry)
			return "docs/../docs/other.md"
		}, LedgerInputUnresolved, true},
		{"a named ledger is a directory", func(base.World, *LedgerRefs) string { return "docs" }, LedgerInputUnresolved, true},
		{"the ledger is a directory", func(w base.World, _ *LedgerRefs) string { put(t, w.Root, LedgerFile+"/x", "x"); return "" }, "", true},
		{"the ledger is a link to nothing", func(w base.World, _ *LedgerRefs) string {
			must(t, os.MkdirAll(filepath.Join(w.Root, ledgerDir), 0o755))
			must(t, os.Symlink("none", filepath.Join(w.Root, LedgerFile)))
			return ""
		}, "", true},
		{"the ledger is not text", func(w base.World, _ *LedgerRefs) string { return has(w, entry+"\x00\n") }, "", true},
	} {
		must(t, os.RemoveAll(filepath.Join(w.Root, ledgerDir)))
		refs := good
		ledger := c.do(w, &refs)
		rows, err := LedgerReverify(w, refs, ledger)
		var got []string
		for _, r := range rows {
			got = append(got, r.Status)
		}
		if strings.Join(got, ",") != c.rows || (err != nil) != c.fail {
			t.Errorf("%s: %v, %v", c.name, rows, err)
		}
	}
}

// A release that ships a link cannot be laid down as it is, and a receipt that reads it is not run.
func TestLedgerReverifyNoTree(t *testing.T) {
	basetest.Beside(t)
	w, _, refs := ledgerTestWorld(t)
	must(t, os.Symlink("a.sh", filepath.Join(refs.Dist, "core/scripts/link.sh")))
	git(t, w, refs.Dist, "add", "-A")
	git(t, w, refs.Dist, "commit", "-qm", "link")
	refs.Theirs = "HEAD"
	got, details := ledgerTestRows(t, w, refs, "## PC-S1-A\nverify: sh touch ran; [ -e \"$THEIRS_TREE/none\" ]\n")
	if len(got) != 1 || !strings.Contains(details[LedgerNeedsReview+" PC-S1-A"], "link.sh") {
		t.Errorf("%v %v", got, details)
	}
	if _, err := os.Stat(filepath.Join(w.Root, "ran")); err == nil {
		t.Error("the receipt was run")
	}
}

// The search of the project leaves out the ledger's directory, the old script and this unit's files, and
// nothing whose name is only like theirs.
func TestLedgerNotSearched(t *testing.T) {
	basetest.Beside(t)
	files, err := filepath.Glob("ledger*.go")
	if err != nil || !slices.Equal(files, ledgerOwn) {
		t.Errorf("ledgerOwn is not this unit's files: %v\n%v\n%v", err, files, ledgerOwn)
	}
	w, _, refs := ledgerTestWorld(t)
	installed := func(p string) string {
		to, ok := base.MapToInstalled(p)
		if !ok {
			t.Fatal(p)
		}
		return to
	}
	const old, unit = "core/skills/ai-dlc-update/reconcile/ledger-reverify.sh", "core/scripts/go/internal/update/"
	var ledger strings.Builder
	cases := []struct {
		file string
		live bool
	}{
		{installed(old), false},
		{installed(unit + "ledger_reverify.go"), false},
		{ledgerDir + "notes.md", false},
		{installed(old) + ".md", true},
		{installed(unit + "ledger_mine.go"), true},
		{"tools/ledger-reverify.sh", true},
		{"tools/internal/update/ledger_reverify.go", true},
	}
	for i, c := range cases {
		text := "word" + string(rune('A'+i))
		put(t, w.Root, c.file, text+"\n")
		ledger.WriteString("## PC-S5-" + string(rune('A'+i)) + "\nverify: theirs_lacks core/scripts/a.sh \"" + text + "\"\n")
	}
	got, _ := ledgerTestRows(t, w, refs, ledger.String())
	for i, c := range cases {
		want := LedgerNeedsReview
		if c.live {
			want = LedgerStillLive
		}
		if want += " PC-S5-" + string(rune('A'+i)); len(got) != len(cases) || got[i] != want {
			t.Errorf("%s: want %s in %v", c.file, want, got)
		}
	}
}

// A release laid down by a process that was stopped goes with the next one; that of a living process stays.
func TestLedgerSweep(t *testing.T) {
	basetest.Beside(t)
	w, ctl, refs := ledgerTestWorld(t)
	tmp := w.Env("TMPDIR")
	ctl.SetAlive(4242, basetest.Start)
	for _, n := range []string{"4242", "4243", "x", ""} {
		put(t, tmp, ledgerTreeName+n+"/VERSION", "x")
	}
	got, details := ledgerTestRows(t, w, refs, "## PC-S1-A\nverify: sh grep -q 1 \"$THEIRS_TREE/VERSION\"\n")
	if len(got) != 1 || got[0] != LedgerStillLive+" PC-S1-A" {
		t.Fatalf("%v %v", got, details)
	}
	left, err := filepath.Glob(filepath.Join(tmp, ledgerTreeName+"*"))
	must(t, err)
	want := []string{"", "4242", strconv.Itoa(w.Pid), "x"}
	for i := range left {
		left[i] = strings.TrimPrefix(filepath.Base(left[i]), ledgerTreeName)
	}
	slices.Sort(left)
	slices.Sort(want)
	if !slices.Equal(left, want) {
		t.Errorf("left %q, want %q", left, want)
	}
}

// A temporary directory that does not take the release gives a row that names neither it nor the process.
func TestLedgerNotLaid(t *testing.T) {
	basetest.Beside(t)
	w, ctl, refs := ledgerTestWorld(t)
	shut, file := t.TempDir(), filepath.Join(t.TempDir(), "f")
	must(t, os.WriteFile(file, nil, 0o600))
	must(t, os.Chmod(shut, 0o500))
	if got := ledgerNotLaid(fmt.Errorf("%s: gone", shut)); strings.Contains(got.Error(), shut) {
		t.Errorf("an error with its path as text: %v", got)
	}
	for dir, why := range map[string]string{shut: ": permission denied", file: ": not a directory", file + "/x": "", file + "/..": ""} {
		ctl.SetEnv("TMPDIR", dir)
		got, details := ledgerTestRows(t, w, refs, "## PC-S1-A\nverify: sh grep -q 1 \"$THEIRS_TREE/VERSION\"\n")
		row := LedgerNeedsReview + " PC-S1-A"
		if len(got) != 1 || got[0] != row || !strings.Contains(details[row], "(the temporary directory did not take it"+why) || strings.Contains(details[row], "/f") || strings.Contains(details[row], ledgerTreeName) || strings.Contains(details[row], dir) {
			t.Errorf("TMPDIR=%s: %v %v", dir, got, details)
		}
	}
}

// A script that only the other side of a merge ever held is one the distribution gave up all the same.
func TestLedgerScriptGoneThroughAMerge(t *testing.T) {
	basetest.Beside(t)
	w, _, refs := ledgerTestWorld(t)
	var h ledgerTestHistory
	h.commit("release", "refs/heads/main", "", "1.2.0", "VERSION", "1.2.0\n")
	h.commit("base", "refs/heads/main", "", "side", "scripts/side.sh", "bad line\n")
	h.commit("gone", "refs/heads/base", "", "side is gone", "scripts/side.sh", "")
	h.commit("release", "", "gone", "merge")
	h.write(t, w, refs.Dist)
	refs.Base, refs.Theirs = "base", "release"
	put(t, w.Root, "scripts/side.sh", "own\n")
	rows, details := ledgerTestRows(t, w, refs, "## PC-S1-A\nverify: sh git -C \"$DIST\" grep -q 'bad line' \"$THEIRS\" -- scripts/side.sh\n")
	if len(rows) == 0 || rows[0] != LedgerNeedsReview+" PC-S1-A" {
		t.Errorf("%v %v", rows, details)
	}
}

// The version a close names is that of the first release from which on the file reads as closed: not of the first
// commit that touched the text, and not of a release the change was not in yet.
func TestLedgerAbsorbedAt(t *testing.T) {
	basetest.Beside(t)
	w, _, refs := ledgerTestWorld(t)
	var h ledgerTestHistory
	on := func(from, merge, message string, files ...string) { h.commit("main", from, merge, message, files...) }
	on("refs/heads/main^0", "", "1.2.0", "VERSION", "1.2.0\n", "core/twice.md", "twice\ntwice\n", "core/back.md", "back\n")
	h.commit("base", "refs/heads/main", "", "base")
	h.commit("side", "refs/heads/main", "", "on a branch", "core/branch.md", "from the branch\n")
	on("", "", "1.3.0", "VERSION", "1.3.0\n", "core/twice.md", "twice\n", "core/back.md", "gone\n")
	on("", "side", "merge", "core/branch.md", "from the branch\n")
	on("", "", "1.4.0", "VERSION", "1.4.0\n", "core/twice.md", "none\n", "core/back.md", "back\n")
	on("", "", "1.5.0", "VERSION", "1.5.0\n", "core/back.md", "gone\n")
	on("", "", "1.6.0", "VERSION", "1.6.0\n", "core/other.md", "x\n")
	h.commit("cut-aside", "refs/heads/main", "", "1.7.0", "VERSION", "1.7.0\n") // a release cut on a branch is one of main's from its merge on
	on("", "", "on main", "core/other.md", "on main\n")
	on("", "cut-aside", "merge", "VERSION", "1.7.0\n")
	on("", "", "1.8.0", "VERSION", "1.8.0\n")
	h.write(t, w, refs.Dist)
	refs.Base = "base"
	refs.Theirs = "main"
	_, details := ledgerTestRows(t, w, refs, "## PC-S1-TWICE\nverify: theirs_has core/twice.md \"twice\"\n"+
		"## PC-S1-BRANCH\nverify: theirs_lacks core/branch.md \"from the branch\"\n## PC-S1-BACK\nverify: theirs_has core/back.md \"back\"\n"+
		"## PC-S1-ASIDE\nverify: theirs_lacks core/other.md \"on main\"\n")
	for id, version := range map[string]string{"PC-S1-TWICE": "1.4.0", "PC-S1-BRANCH": "1.4.0", "PC-S1-BACK": "1.5.0", "PC-S1-ASIDE": "1.7.0"} {
		if got := details[LedgerCloseCandidate+" "+id]; !strings.Contains(got, "ADOPTED UPSTREAM (v"+version+",") {
			t.Errorf("%s: want v%s, got %q", id, version, got)
		}
	}
}

// A commit is judged by the lines it changes also in a file git takes for binary.
func TestLedgerNamedInBinary(t *testing.T) {
	basetest.Beside(t)
	w, _, refs := ledgerTestWorld(t)
	diff, err := (&ledgerHistory{d: DistOpen(w, refs.Dist), spans: map[string][]string{}}).diff(ledgerCommit{ID: git(t, w, refs.Dist, "rev-parse", "main~1")}, []string{"core/raw.md"})
	if err != nil || !strings.Contains(string(diff), "+a\x00PC-S1-RAW") {
		t.Errorf("%v %q", err, diff)
	}
}

// ledgerFullFS is a disk with no room for the last files of a release that is laid down.
type ledgerFullFS struct{ base.FS }

func (f ledgerFullFS) WriteFile(name string, data []byte, mode uint32) error {
	if strings.Contains(name, ledgerTreeName) && strings.HasSuffix(name, "/docs/n.md") {
		return &fs.PathError{Op: "write", Path: name, Err: syscall.ENOSPC}
	}
	return f.FS.WriteFile(name, data, mode)
}

// The release laid down for a receipt goes when the program ends, whole or not.
func TestLedgerTreeGoes(t *testing.T) {
	basetest.Beside(t)
	w, _, refs := ledgerTestWorld(t)
	var ends []func(base.World)
	w.AtExit = func(f func(base.World)) { ends = append(ends, f) }
	at := filepath.Join(w.Env("TMPDIR"), ledgerTreeName+strconv.Itoa(w.Pid))
	whole := w.FS
	for _, full := range []bool{false, true} {
		row := LedgerStillLive + " PC-S1-A"
		if w.FS = whole; full {
			w.FS, row = ledgerFullFS{whole}, LedgerNeedsReview+" PC-S1-A"
		}
		_, details := ledgerTestRows(t, w, refs, "## PC-S1-A\nverify: sh grep -q 1 \"$THEIRS_TREE/VERSION\"\n")
		if d, ok := details[row]; !ok || full && !strings.Contains(d, "did not take it: no space left on device)") {
			t.Errorf("full %v: %v", full, details)
		}
		if _, err := os.Stat(at + "/VERSION"); err != nil {
			t.Fatalf("full %v: nothing was laid down: %v", full, err)
		}
		for _, f := range ends {
			f(w)
		}
		ends = nil
		if _, err := os.Stat(at); !os.IsNotExist(err) {
			t.Errorf("full %v: the tree is still there: %v", full, err)
		}
	}
}

// A search of the project that fails ends the run: it is not taken for text that was found or not found.
func TestLedgerSearchFails(t *testing.T) {
	basetest.Beside(t)
	w, _, refs := ledgerTestWorld(t)
	put(t, w.Root, LedgerFile, "## PC-S1-A\nverify: theirs_lacks core/scripts/a.sh \"nobody\"\n")
	git(t, w, w.Root, "add", "-A")
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		if slices.Contains(c.Argv, "grep") {
			return base.Out{Exit: 128, Stderr: []byte("fatal: no")}
		}
		return run(c)
	}
	if rows, err := LedgerReverify(w, refs, ""); err == nil {
		t.Errorf("no error, rows %v", rows)
	}
}

// A release that could not be laid down for one receipt is tried again for the next.
func TestLedgerReverifyLaysDownAgain(t *testing.T) {
	basetest.Beside(t)
	w, _, refs := ledgerTestWorld(t)
	run, parsed, failed := w.Run, false, false
	w.Run = func(c base.Cmd) base.Out {
		parsed = parsed || c.Argv[0] == "bash" && c.Argv[1] == "-n"
		if parsed && !failed && slices.Contains(c.Argv, "--batch") {
			failed = true
			return base.Out{Exit: 9}
		}
		return run(c)
	}
	const receipt = "\n\n- verify: sh grep -q kept \"$THEIRS_TREE/core/scripts/a.sh\"\n"
	put(t, w.Root, LedgerFile, "## PC-S1-ONE"+receipt+"\n## PC-S1-TWO"+receipt)
	rows, err := LedgerReverify(w, refs, "")
	if err != nil || !failed || len(rows) != 2 || rows[0].Status != LedgerNeedsReview || !strings.Contains(rows[0].Detail, "laid down") || rows[1].Status != LedgerStillLive {
		t.Errorf("%v, failed %v: %+v", err, failed, rows)
	}
}
