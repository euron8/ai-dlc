package update

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// The shell update engine's apply takes a released Delete of a file that is gone, by its place in the project, at both
// places where it reads the pull's answers before it writes: the ledger of questions, and the guard on the approved
// report's rows. Beside each stand rows that it refuses, so every run ends before the first write.
//
// Under fixtures/, ci-templates/ and git-hooks/, which an older layout kept elsewhere, the report's row decides:
// UPSTREAM-DELETED is of a file at today's place, ORPHANED- of one at the older place, and it is refused though the file
// of that name at today's place is committed and unchanged. A row of the ledger says it by its path: one that holds the
// file's place in the project is judged there, and one that holds core's name, as an older engine wrote it, is refused.
//
// A path that is the project's own already is not mapped, and a file of the project's own under core's name does not
// answer for the installed one. The timed decision's program is a stand-in that releases each Delete.
func TestApplyShellEngineMapsBeforeItReadsAnswers(t *testing.T) {
	basetest.Beside(t)
	engine := classifyReconcile(t)
	if _, err := os.Stat(engine + "/apply.sh"); base.NothingThere(err) {
		t.Skip("the shell update engine is not in this tree")
	}
	w, _ := basetest.World(t, basetest.Installed())
	r := w.Root
	const conflict = "scripts/ai-dlc/tool.sh"
	const dropped, relocated = "UPSTREAM-DELETED+consumer-modified->CLASSIFY", "ORPHANED-RELOCATED+consumer-modified->CLASSIFY -> now at "
	// In the order in which the engine lists them. state is what became of the file at today's place.
	asked := []struct {
		core, at, bucket, state string
		taken                   bool
	}{
		{"git-hooks/old", ".githooks/old", relocated, "unchanged", false},
		{"ci-templates/old.yml", ".github/workflows/old.yml", relocated, "unchanged", false},
		{"fixtures/x/old.sh", "tests/fixtures/x/old.sh", relocated, "unchanged", false},
		{"ci-templates/earlier.yml", ".github/workflows/earlier.yml", dropped, "gone, committed", true},
		{"ci-templates/edited.yml", ".github/workflows/edited.yml", dropped, "edited", false},
		{"ci-templates/gone.yml", ".github/workflows/gone.yml", dropped, "gone", true},
		{"ci-templates/link.yml", ".github/workflows/link.yml", dropped, "link", false},
		{"ci-templates/never.yml", ".github/workflows/never.yml", dropped, "never held", false},
		{"fixtures/x/earlier.sh", "tests/fixtures/x/earlier.sh", dropped, "gone, committed", true},
		{"fixtures/x/edited.sh", "tests/fixtures/x/edited.sh", dropped, "edited", false},
		{"fixtures/x/gone.sh", "tests/fixtures/x/gone.sh", dropped, "gone", true},
		{"fixtures/x/link.sh", "tests/fixtures/x/link.sh", dropped, "link", false},
		{"fixtures/x/never.sh", "tests/fixtures/x/never.sh", dropped, "never held", false},
		{"fixtures/x/same.sh", "tests/fixtures/x/same.sh", dropped, "unchanged", true},
		{"git-hooks/earlier", ".githooks/earlier", dropped, "gone, committed", true},
		{"git-hooks/edited", ".githooks/edited", dropped, "edited", false},
		{"git-hooks/gone", ".githooks/gone", dropped, "gone", true},
		{"git-hooks/link", ".githooks/link", dropped, "link", false},
		{"git-hooks/never", ".githooks/never", dropped, "never held", false},
		{"scripts/earlier.sh", "scripts/ai-dlc/earlier.sh", dropped, "gone, committed", true},
		{"scripts/edited.sh", "scripts/ai-dlc/edited.sh", dropped, "edited", false},
		{"scripts/gone.sh", "scripts/ai-dlc/gone.sh", dropped, "gone", true},
		{"scripts/kept.sh", "scripts/ai-dlc/kept.sh", dropped, "edited", false},
		{"scripts/link.sh", "scripts/ai-dlc/link.sh", dropped, "link", false},
		{"scripts/same.sh", "scripts/ai-dlc/same.sh", dropped, "unchanged", true},
		{"fixtures/x/unknown.sh", "tests/fixtures/x/unknown.sh", "ORPHANED-UNKNOWN->CLASSIFY -> now at ", "unchanged", false},
	}
	for _, a := range asked {
		if a.state != "never held" {
			put(t, r, a.at, a.core+"\n")
		}
	}
	put(t, r, "scripts/ai-dlc/timed-decision.sh", "[ \"$1 $3 $4 $5\" = \"verify --release PULL Delete\" ]\n")
	put(t, r, conflict, "tool\n")
	put(t, r, "scripts/own.sh", "the project's\n")
	put(t, r, "core/scripts/kept.sh", "the project's\n")
	put(t, r, "core/fixtures/x/unknown.sh", "the project's\n")
	put(t, r, "scripts/ai-dlc/own.sh", "own\n")
	// A row named by an older layout's place is about the file there, whatever stands at today's place.
	older := []struct{ at, digest string }{
		{".claude/fixtures/y/edited.sh", strings.Repeat("c", 64)},
		{".claude/fixtures/y/kept.sh", strings.Repeat("d", 64)},
		{".claude/git-hooks/earlier", strings.Repeat("e", 64)},
		{".claude/fixtures/y/never.sh", strings.Repeat("f", 64)},
	}
	for _, o := range older[:3] {
		put(t, r, o.at, "older\n")
	}
	put(t, r, "tests/fixtures/y/never.sh", "today's\n")
	git(t, w, r, "add", "-f", ".")
	git(t, w, r, "commit", "-qm", "a")
	git(t, w, r, "rm", "-q", "scripts/ai-dlc/earlier.sh", "tests/fixtures/x/earlier.sh", ".github/workflows/earlier.yml", ".githooks/earlier", conflict, older[2].at)
	git(t, w, r, "commit", "-qm", "b")
	put(t, r, older[0].at, "more\n")
	for _, a := range asked {
		switch a.state {
		case "edited":
			put(t, r, a.at, "more\n")
		case "gone", "link":
			must(t, os.Remove(filepath.Join(r, a.at)))
		}
		if a.state == "link" {
			must(t, os.Symlink("nowhere", filepath.Join(r, a.at)))
		}
	}
	put(t, r, "scripts/ai-dlc/own.sh", "more\n")
	run := t.TempDir()
	bash := func(env []string, args ...string) base.Out {
		t.Helper()
		out := w.Run(base.Cmd{Dir: r, Argv: append([]string{"bash"}, args...), Env: env})
		must(t, out.Err)
		return out
	}

	region := ""
	for _, a := range asked {
		at := ""
		if strings.HasSuffix(a.bucket, " now at ") {
			at = a.at
		}
		region += a.bucket + at + "  core/" + a.core + "\n"
	}
	put(t, run, "region", region)
	asks := bash(nil, "-c", `. "$1/pull-key.sh" && pk_region_asks "$2" "$1/ask-families.tsv" "$3" HEAD "$3"`, "x", engine, run+"/region", r)
	rows := strings.Split(strings.TrimSuffix(string(asks.Stdout), "\n"), "\n")
	if asks.Exit != 0 || len(rows) != len(asked) {
		t.Fatalf("the engine's questions: exit %d, %d rows, want %d\n%s%s", asks.Exit, len(rows), len(asked), asks.Stdout, asks.Stderr)
	}
	own := strings.Repeat("b", 64)
	pending, ledger := "# Pending\n", ""
	digest := map[string]string{}
	for i, row := range rows {
		cols := strings.Split(row, "\t")
		if len(cols) != 4 || cols[1] != "core/"+asked[i].core || len(cols[2]) != 64 {
			t.Fatalf("the engine's question for %s is %q", asked[i].core, row)
		}
		pending += "\n## " + asked[i].core + "\n**Veto window:** closed - DP-7-" + strconv.Itoa(i+1) + "\nask PULL Delete " + cols[2] + "\n"
		digest[asked[i].core] = cols[2]
		if asked[i].bucket == dropped {
			ledger += "delete-consumer-modified\t" + asked[i].core + "\t" + cols[2] + "\tx\tHEAD\n"
		}
	}
	pending += "\n## conflict\n**Veto window:** closed - DP-8-1\nask PULL Delete " + answersDigest + "\n"
	ledger += "classify-conflict\t" + conflict + "\t" + answersDigest + "\tx\tHEAD\n"
	pending += "\n## own\n**Veto window:** closed - DP-8-2\nask PULL Delete " + own + "\n"
	ledger += "delete-consumer-modified\tscripts/own.sh\t" + own + "\tx\tHEAD\n"
	for i, o := range older {
		pending += "\n## " + o.at + "\n**Veto window:** closed - DP-9-" + strconv.Itoa(i+1) + "\nask PULL Delete " + o.digest + "\n"
		ledger += "delete-consumer-modified\t" + o.at + "\t" + o.digest + "\tx\tHEAD\n"
	}
	// The rows that pull.sh writes now for a file at today's place, where an older layout had another one.
	var placedOpen, placedNames []string
	for i, a := range asked {
		if a.bucket != dropped || strings.HasPrefix(a.core, "scripts/") {
			continue
		}
		d := strings.Repeat("a", 62) + strconv.Itoa(10+i)
		pending += "\n## at " + a.at + "\n**Veto window:** closed - DP-6-" + strconv.Itoa(i+1) + "\nask PULL Delete " + d + "\n"
		ledger += "delete-consumer-modified\t" + a.at + "\t" + d + "\tx\tHEAD\n"
		if !a.taken {
			placedOpen, placedNames = append(placedOpen, a.at), append(placedNames, a.core)
		}
	}
	put(t, r, "docs/escalations/pending.md", pending)

	// pull.sh prints a question for each row that its copy of the same reader refuses, those of the three directories too.
	// It names the file as core does, whichever way the row holds it. At a move to another release it cuts the rows that it
	// takes and keeps every other one as it is.
	put(t, run, "ledger", ledger)
	printed := bash(nil, "-c", `R="$1" CONSUMER="$2" DIST="$2" THEIRS=HEAD RUN="$3" LEDGER="$3/ledger" TAB="$(printf '\t')" ASK_N=0
. "$R/pull-key.sh"; ASKS="$R/ask-families.tsv" HIST_REL=_bmad-output/operator-answers-history.md
lift() { eval "$(awk -v f="$1" 'index($0, f "() {") == 1 { on = 1 } on { print } on && /^}/ { exit }' "$R/$2")"; }
lift map_consumer preclassify.sh; lift ra_recorded apply.sh; lift ra_row_at apply.sh
for f in pl_ask_name pl_print_asks pl_ledger_epoch; do lift "$f" pull.sh; done
question_of() { :; }; pl_short_note() { :; }; refuse() { echo "refused $1"; exit 9; }
pl_print_asks
for row in "UPSTREAM-DELETED+consumer-modified" "" "UPSTREAM-DELETED" "KEPT UPSTREAM-DELETED+consumer-modified"; do
	ra_recorded "$CONSUMER/$HIST_REL" "$4" "*" delete-consumer-modified core/fixtures/x/gone.sh "$row" && echo "TAKEN [$row]"
done
# As an older pull.sh passes a row's path, and as this one passes the place. scripts/own.sh is also a file of the project's own.
for at in scripts/earlier.sh scripts/ai-dlc/earlier.sh scripts/own.sh; do
	ra_recorded "$CONSUMER/$HIST_REL" "$5" "*" delete-consumer-modified "$at" && echo "TAKEN $at"
done
pl_ledger_epoch other || echo "no epoch"
awk -F'\t' '{ print "KEPT " $2 }' "$LEDGER"`, "x", engine, r, run, digest["fixtures/x/gone.sh"], digest["scripts/earlier.sh"])
	var again, taken, kept []string
	for _, l := range strings.Split(string(printed.Stdout), "\n") {
		if f := strings.Fields(l); len(f) > 3 && f[0] == "ASK" {
			again = append(again, f[2])
		}
		if row, ok := strings.CutPrefix(l, "TAKEN "); ok {
			taken = append(taken, row)
		}
		if path, ok := strings.CutPrefix(l, "KEPT "); ok {
			kept = append(kept, path)
		}
	}
	var inLedger, inReport []string
	for _, a := range asked {
		if !a.taken {
			inReport = append(inReport, "core/"+a.core)
		}
		if a.bucket == dropped && (!a.taken || !strings.HasPrefix(a.core, "scripts/")) {
			inLedger = append(inLedger, a.core)
		}
	}
	inLedger = append(inLedger, "scripts/own.sh", older[0].at, older[3].at)
	if want := slices.Concat(inReport, inLedger, placedNames); printed.Exit != 0 || !slices.Equal(again, want) {
		t.Errorf("pull.sh: exit %d, asked %q, want exit 0 and %q\n%s", printed.Exit, again, want, printed.Stderr)
	}
	open := slices.Concat(inLedger, placedOpen)
	if !slices.Equal(kept, open) {
		t.Errorf("at a move to another release the ledger keeps %q, want %q", kept, open)
	}
	// A row whose text says neither place, or none at all, releases nothing under the three directories.
	if want := []string{"[UPSTREAM-DELETED+consumer-modified]", "scripts/earlier.sh", "scripts/ai-dlc/earlier.sh"}; !slices.Equal(taken, want) {
		t.Errorf("by the row's text: taken %q, want %q", taken, want)
	}
	put(t, run, "region", "")

	for _, c := range []struct {
		name, file, text string
		env              []string
		exit             int
		refused          []string
	}{
		{"the ledger", ".git/ai-dlc-pull/asks.tsv", ledger, nil, 3, open},
		{"the guard", ".git/ai-dlc-approved-region", "ai-dlc-approved-region 1\nkey k\n" + region, []string{"AI_DLC_PULL_RUN=" + run}, 1, inReport},
	} {
		put(t, r, c.file, c.text)
		out := bash(c.env, engine+"/apply.sh", r, "HEAD", r, "HEAD")
		var refused []string
		for _, l := range strings.Split(string(out.Stderr), "\n") {
			if f := strings.Split(l, "\t"); f[0] == "ASK-UNANSWERED" && len(f) == 4 {
				refused = append(refused, f[2])
			}
		}
		if out.Exit != c.exit || !slices.Equal(refused, c.refused) {
			t.Errorf("%s: exit %d, refused %q, want exit %d and %q\n%s", c.name, out.Exit, refused, c.exit, c.refused, out.Stderr)
		}
		must(t, os.Remove(filepath.Join(r, c.file)))
	}
}
