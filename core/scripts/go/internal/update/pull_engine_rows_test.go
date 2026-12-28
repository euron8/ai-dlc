package update

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// engineLift runs shell text over functions taken from the shell update engine's own files.
func engineLift(t *testing.T, w base.World, engine, run, text string, args ...string) string {
	t.Helper()
	const lift = `R="$1" CONSUMER="$2" DIST="$2" THEIRS=HEAD RUN="$3" LEDGER="$3/ledger" TAB="$(printf '\t')"; shift 3
REPORT_REL=report.md HIST_REL=_bmad-output/operator-answers-history.md
. "$R/pull-key.sh"
lift() { eval "$(awk -v f="$1" 'index($0, f "() {") == 1 { on = 1 } on { print } on && (/^}/ || index($0, f "() {") == 1 && /}$/) { exit }' "$R/$2")"; command -v "$1" > /dev/null || { echo "no $1 in $2"; exit 9; }; }
lift map_consumer preclassify.sh; lift ra_recorded apply.sh
for f in pl_consumer_of pl_classify_ledger pl_work_classify pl_ask_deletions; do lift "$f" pull.sh; done
question_of() { echo "about $2"; }; pl_short_note() { :; }; pl_theirs_sha() { echo HEAD; }; refuse() { echo "refused $1"; exit 9; }
`
	out := w.Run(base.Cmd{Dir: w.Root, Argv: append([]string{"bash", "-c", lift + text, "x", engine, w.Root, run}, args...)})
	if out.Err != nil || out.Exit != 0 {
		t.Fatalf("exit %d, %v\n%s%s", out.Exit, out.Err, out.Stdout, out.Stderr)
	}
	return string(out.Stdout)
}

func engineWorld(t *testing.T) (w base.World, engine string) {
	basetest.Beside(t)
	engine = classifyReconcile(t)
	if _, err := os.Stat(engine + "/pull.sh"); base.NothingThere(err) {
		t.Skip("the shell update engine is not in this tree")
	}
	w, _ = basetest.World(t, basetest.Installed())
	return w, engine
}

// The shell engine asks about a held-back deletion by the file's place: an older layout's copy is not judged by the file
// of that name at today's place, nor the other way round.
func TestPullShellEngineAsksAtThePlace(t *testing.T) {
	w, engine := engineWorld(t)
	r := w.Root
	files := []struct{ core, at string }{
		{"fixtures/x/a.sh", ".claude/fixtures/x/a.sh"}, // edited, and today's is not
		{"fixtures/x/b.sh", ".claude/fixtures/x/b.sh"}, // as committed, and today's is edited
		{"fixtures/x/b.sh", "tests/fixtures/x/b.sh"},   // that one, with the same committed content
		{"scripts/c.sh", "scripts/ai-dlc/c.sh"},        // as committed
		{"scripts/d.sh", "scripts/ai-dlc/d.sh"},        // edited
		{"fixtures/x/e.sh", ".claude/fixtures/x/e.sh"}, // never committed, and today's is
	}
	for _, n := range []string{".claude/fixtures/x/a.sh", "tests/fixtures/x/a.sh", ".claude/fixtures/x/b.sh", "tests/fixtures/x/b.sh", "tests/fixtures/x/e.sh", "scripts/ai-dlc/c.sh", "scripts/ai-dlc/d.sh"} {
		put(t, r, n, filepath.Base(n)+"\n")
	}
	put(t, r, "scripts/ai-dlc/timed-decision.sh", "[ \"$1 $3 $4 $5\" = \"verify --release PULL Delete\" ]\n")
	git(t, w, r, "add", "-f", ".")
	git(t, w, r, "commit", "-qm", "a")
	for _, n := range []string{".claude/fixtures/x/a.sh", "tests/fixtures/x/b.sh", "scripts/ai-dlc/d.sh", ".claude/fixtures/x/e.sh"} {
		put(t, r, n, "more\n")
	}
	run := t.TempDir()
	rows := ""
	for _, f := range files {
		rows += "DECISION\tdeletion\t" + f.core + "\tgated\t" + f.at + "\n"
	}
	put(t, run, "apply.out", rows)
	const ask = `pl_ask_deletions "$RUN/apply.out" HEAD; echo "left $DEL_N"`

	first := strings.Split(strings.TrimSpace(engineLift(t, w, engine, run, ask)), "\n")
	if len(first) != len(files)+1 || first[len(files)] != "left 6" {
		t.Fatalf("with no answer: %q", first)
	}
	pending, digests := "# Pending\n", map[string]string{}
	for i, f := range files {
		cols := strings.Fields(first[i])
		about := f.core
		if strings.HasPrefix(f.at, ".claude/") {
			about = f.at
		}
		if len(cols) != 6 || cols[2] != about || cols[5] != about || digests[cols[3]] != "" {
			t.Fatalf("the question of %s is %q", f.at, first[i])
		}
		digests[cols[3]] = f.at
		pending += "\n## " + f.at + "\n**Veto window:** closed - DP-7-" + string(rune('1'+i)) + "\nask PULL Delete " + cols[3] + "\n"
	}
	ledger, err := os.ReadFile(run + "/ledger")
	must(t, err)
	for i, l := range strings.Split(strings.TrimSpace(string(ledger)), "\n") {
		cols, state := strings.Split(l, "\t"), "MISSING"
		if files[i].at != ".claude/fixtures/x/e.sh" {
			state = git(t, w, r, "rev-parse", "HEAD:"+files[i].at)
		}
		// The row holds the place where core's name could mean two; the question keeps the name.
		row := strings.Fields(first[i])[2]
		if strings.HasPrefix(files[i].at, "tests/fixtures/") {
			row = files[i].at
		}
		if len(cols) != 5 || cols[1] != row || digests[cols[2]] != files[i].at || cols[3] != state {
			t.Errorf("the ledger's row of %s is %q", files[i].at, l)
		}
	}

	put(t, r, "docs/escalations/pending.md", pending)
	var open []string
	for _, l := range strings.Split(engineLift(t, w, engine, run, ask), "\n") {
		if cols := strings.Fields(l); len(cols) > 3 {
			open = append(open, digests[cols[3]])
		}
	}
	if want := []string{".claude/fixtures/x/a.sh", "tests/fixtures/x/b.sh", "scripts/ai-dlc/d.sh", ".claude/fixtures/x/e.sh"}; !slices.Equal(open, want) {
		t.Errorf("released, and still asked: %q, want %q", open, want)
	}
	if again, err := os.ReadFile(run + "/ledger"); err != nil || string(again) != string(ledger) {
		t.Errorf("the ledger grew: %q, %v", again, err)
	}
}

// A WORK row names the file as a block's FILE line does, so the question it leads to is kept with the committed content of
// the project's own file.
func TestPullShellEngineClassifyRow(t *testing.T) {
	w, engine := engineWorld(t)
	r := w.Root
	put(t, r, "scripts/ai-dlc/c.sh", "c\n")
	git(t, w, r, "add", "-f", ".")
	git(t, w, r, "commit", "-qm", "a")
	run := t.TempDir()
	row := engineLift(t, w, engine, run, `echo scripts/c.sh | pl_work_classify`)
	file, ok := strings.CutPrefix(row, "WORK classify ")
	if !ok || file != "core/scripts/c.sh\n" {
		t.Fatalf("the row is %q", row)
	}
	put(t, r, "report.md", "FILE: "+file+"  - id: b1\n    bucket: conflict\n")
	engineLift(t, w, engine, run, `pl_classify_ledger`)
	ledger, err := os.ReadFile(run + "/ledger")
	must(t, err)
	if cols := strings.Split(strings.TrimSpace(string(ledger)), "\t"); len(cols) != 5 || cols[0] != "classify-conflict" || cols[1] != "scripts/ai-dlc/c.sh" || cols[3] != git(t, w, r, "rev-parse", "HEAD:scripts/ai-dlc/c.sh") {
		t.Errorf("the ledger is %q", ledger)
	}

	// The Go's row, through its own reader.
	line := pullChecked([]ApplyCheck{{Core: "core/scripts/c.sh"}})[0]
	blocks, err := pullBlocks([]byte("FILE: " + strings.TrimPrefix(line, "WORK classify ") + "\n- id: b1\nbucket: conflict\n"))
	if err != nil || len(blocks) != 1 || blocks[0].at() != "scripts/ai-dlc/c.sh" {
		t.Errorf("%q leads to %+v, %v", line, blocks, err)
	}
}

// A pull that an older shell engine began holds a question about a copy at an older place that was made of the file at
// today's place. Its answer is not taken for the copy: this engine asks once more, and that answer ends it. The question of
// a file at today's place is the one the older engine asked, so its answer stands.
func TestPullShellEngineAsksOnceMore(t *testing.T) {
	w, engine := engineWorld(t)
	r := w.Root
	const old, now, fixture = ".claude/fixtures/x/a.sh", "scripts/ai-dlc/c.sh", "tests/fixtures/x/n.sh"
	put(t, r, old, "a\n")
	put(t, r, "tests/fixtures/x/a.sh", "a of today\n")
	put(t, r, now, "c\n")
	put(t, r, fixture, "n\n")
	put(t, r, "scripts/ai-dlc/timed-decision.sh", "[ \"$1 $3 $4 $5\" = \"verify --release PULL Delete\" ]\n")
	git(t, w, r, "add", "-f", ".")
	git(t, w, r, "commit", "-qm", "a")
	run := t.TempDir()
	put(t, run, "apply.out", "DECISION\tdeletion\tfixtures/x/a.sh\tgated\t"+old+"\nDECISION\tdeletion\tscripts/c.sh\tgated\t"+now+"\nDECISION\tdeletion\tfixtures/x/n.sh\tgated\t"+fixture+"\n")
	before := strings.Fields(engineLift(t, w, engine, run, `for p in fixtures/x/a.sh scripts/c.sh fixtures/x/n.sh; do
  d="$( { printf 'delete-consumer-modified\t%s\n' "$p"; pk_ask_ctx "$DIST" "$THEIRS" "$CONSUMER" "$(map_consumer "core/$p")"; } | pk_sha256)"
  printf 'delete-consumer-modified\t%s\t%s\tx\tHEAD\n' "$p" "$d" >> "$LEDGER"; echo "$d"
done`))
	if len(before) != 3 {
		t.Fatalf("the older engine's questions: %q", before)
	}
	answer := func(n, digest string) string {
		return "\n## " + n + "\n**Veto window:** closed - DP-7-" + n + "\nask PULL Delete " + digest + "\n"
	}
	pending := "# Pending\n" + answer("1", before[0]) + answer("2", before[1]) + answer("4", before[2])
	put(t, r, "docs/escalations/pending.md", pending)
	const ask = `pl_ask_deletions "$RUN/apply.out" HEAD; echo "left $DEL_N"`

	cols := strings.Fields(engineLift(t, w, engine, run, ask))
	if len(cols) != 8 || cols[2] != old || cols[3] == before[0] || cols[5] != old || cols[7] != "1" {
		t.Fatalf("both answered under the older engine: %q", cols)
	}
	put(t, r, "docs/escalations/pending.md", pending+answer("3", cols[3]))
	if got := engineLift(t, w, engine, run, ask); got != "left 0\n" {
		t.Errorf("the second answer: %q", got)
	}
}

// The shipped pull.sh and apply.sh, whole: a copy at an older place that git cannot remove, since it was never committed,
// is asked about by that place. The Go updater, which can take the pull over, reads the same row as that file and names no
// other: the project's file of that name at today's place stays.
func TestPullShellEngineAsksWhole(t *testing.T) {
	basetest.Beside(t)
	const now, old = "tests/fixtures/fx/run.sh", ".claude/fixtures/fx/run.sh"
	k := newNewerKit(t)
	k.at(k.typedRelease(classifyFiles{"core/fixtures/fx/run.sh": "fx\n"}, classifyFiles{"core/scripts/two.sh": "two\n"}), k.b)
	put(t, k.w.Root, now, "fx mine\n")
	k.commit()
	put(t, k.w.Root, old, "fx\n")
	pull := func(form string) (string, int) {
		out := k.w.Run(base.Cmd{Dir: k.w.Root, Argv: []string{"bash", filepath.Join(classifyReconcile(t), "pull.sh"), form, k.r.Dist.dir, k.b, k.w.Root, k.th}})
		must(t, out.Err)
		return string(out.Stdout) + string(out.Stderr), out.Exit
	}
	said, exit := pull("apply")
	if exit != 3 || !strings.Contains(said, "ASK delete-consumer-modified "+old+" ") {
		t.Fatalf("exit %d\n%s", exit, said)
	}
	rows, err := KeyLedgerRead(k.r.Proj)
	must(t, err)
	if len(rows) != 1 || rows[0].Path != old || (ApplyAsk{Family: rows[0].Family, Path: rows[0].Path}).place() != old {
		t.Fatalf("the ledger: %+v", rows)
	}
	if k.read(filepath.Join(k.w.Root, now)) != "fx mine\n" || k.read(filepath.Join(k.w.Root, old)) != "fx\n" {
		t.Error("a file is gone")
	}
}

// deliver says which files a pull asked about and leaves out of its commit. It names each by its place in the project,
// whichever way the ledger's row holds it.
func TestPullShellEngineNotesTheAsked(t *testing.T) {
	w, engine := engineWorld(t)
	run := t.TempDir()
	rows, dirty, want := "", "", ""
	for _, f := range []struct{ row, at string }{
		{"fixtures/x/a.sh", "tests/fixtures/x/a.sh"},
		{"tests/fixtures/x/b.sh", "tests/fixtures/x/b.sh"},
		{".github/workflows/c.yml", ".github/workflows/c.yml"},
		{".githooks/d", ".githooks/d"},
		{".claude/fixtures/x/e.sh", ".claude/fixtures/x/e.sh"},
		{"scripts/f.sh", "scripts/ai-dlc/f.sh"},
	} {
		rows += "delete-consumer-modified\t" + f.row + "\t" + strings.Repeat("a", 64) + "\tx\tHEAD\n"
		dirty += f.at + "\n"
		want += "NOTE deliver-asked-uncommitted " + f.at + "\n"
	}
	put(t, run, "ledger", rows)
	put(t, run, "deliver.dmsame", dirty)
	got := engineLift(t, w, engine, run, `lift ra_row_at apply.sh; lift pl_note_asked pull.sh
pl_dnote() { set -- $1; echo "$1 $2 $3"; }
pl_note_asked`)
	if got != want {
		t.Errorf("noted %q, want %q", got, want)
	}
}

// The Go updater can take over a pull that the shell engine began. A row of the ledger that names a file by its place in
// the project is judged at that place.
func TestLedgerRowOfAPlaceIsJudgedThere(t *testing.T) {
	w, _ := basetest.World(t, basetest.Installed())
	r := w.Root
	places := []string{"tests/fixtures/x/f.sh", ".github/workflows/c.yml", ".githooks/g", ".claude/fixtures/x/o.sh"}
	rows := ""
	for i, p := range places {
		put(t, r, p, "x\n")
		rows += "delete-consumer-modified\t" + p + "\t" + strings.Repeat(string(rune('a'+i)), 64) + "\tx\tHEAD\n"
	}
	git(t, w, r, "add", "-f", ".")
	git(t, w, r, "commit", "-qm", "a")
	put(t, r, ".git/ai-dlc-pull/asks.tsv", rows)
	p, err := ProjOpen(w, r)
	must(t, err)
	asks, err := applyLedgerAsks(p)
	must(t, err)
	var judged []string
	for _, a := range asks {
		judged = append(judged, a.place())
		if back, err := applyGivenBack(w, a.place()); err != nil || !back {
			t.Errorf("%s: given back %v, %v", a.Path, back, err)
		}
	}
	if !slices.Equal(judged, places) {
		t.Errorf("judged at %q, want %q", judged, places)
	}
}
