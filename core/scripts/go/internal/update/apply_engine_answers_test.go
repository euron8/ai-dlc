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
// report's rows. Beside each stand rows that it refuses, so every run ends before the first write: a file edited since
// HEAD, one replaced by a link to nothing, and every dropped file under the three directories that an older layout kept
// elsewhere, though the file of that name at today's place is committed and unchanged. A path that is the project's own
// already is not mapped, and a file of the project's own under core's name does not answer for the installed one. The timed decision's program is a stand-in that releases each Delete.
func TestApplyShellEngineMapsBeforeItReadsAnswers(t *testing.T) {
	basetest.Beside(t)
	engine := classifyReconcile(t)
	if _, err := os.Stat(engine + "/apply.sh"); base.NothingThere(err) {
		t.Skip("the shell update engine is not in this tree")
	}
	w, _ := basetest.World(t, basetest.Installed())
	r := w.Root
	const conflict = "scripts/ai-dlc/tool.sh"
	// In the order in which the engine lists them.
	asked := []struct{ core, at, bucket string }{
		{"fixtures/x/old.sh", "tests/fixtures/x/old.sh", "ORPHANED-RELOCATED+consumer-modified->CLASSIFY -> now at tests/fixtures/x/old.sh"},
		{"ci-templates/c.yml", ".github/workflows/c.yml", "UPSTREAM-DELETED+consumer-modified->CLASSIFY"},
		{"fixtures/x/f.sh", "tests/fixtures/x/f.sh", "UPSTREAM-DELETED+consumer-modified->CLASSIFY"},
		{"git-hooks/g", ".githooks/g", "UPSTREAM-DELETED+consumer-modified->CLASSIFY"},
		{"scripts/earlier.sh", "scripts/ai-dlc/earlier.sh", "UPSTREAM-DELETED+consumer-modified->CLASSIFY"},
		{"scripts/edited.sh", "scripts/ai-dlc/edited.sh", "UPSTREAM-DELETED+consumer-modified->CLASSIFY"},
		{"scripts/gone.sh", "scripts/ai-dlc/gone.sh", "UPSTREAM-DELETED+consumer-modified->CLASSIFY"},
		{"scripts/kept.sh", "scripts/ai-dlc/kept.sh", "UPSTREAM-DELETED+consumer-modified->CLASSIFY"},
		{"scripts/link.sh", "scripts/ai-dlc/link.sh", "UPSTREAM-DELETED+consumer-modified->CLASSIFY"},
		{"fixtures/x/unknown.sh", "tests/fixtures/x/unknown.sh", "ORPHANED-UNKNOWN->CLASSIFY -> now at tests/fixtures/x/unknown.sh"},
	}
	for _, a := range asked {
		put(t, r, a.at, a.core+"\n")
	}
	put(t, r, "scripts/ai-dlc/timed-decision.sh", "[ \"$1 $3 $4 $5\" = \"verify --release PULL Delete\" ]\n")
	put(t, r, conflict, "tool\n")
	put(t, r, "scripts/own.sh", "the project's\n")
	put(t, r, "core/scripts/kept.sh", "the project's\n")
	put(t, r, "core/fixtures/x/unknown.sh", "the project's\n")
	put(t, r, "scripts/ai-dlc/own.sh", "own\n")
	git(t, w, r, "add", "-f", ".")
	git(t, w, r, "commit", "-qm", "a")
	git(t, w, r, "rm", "-q", "scripts/ai-dlc/earlier.sh", conflict)
	git(t, w, r, "commit", "-qm", "b")
	must(t, os.Remove(filepath.Join(r, "scripts/ai-dlc/gone.sh")))
	put(t, r, "scripts/ai-dlc/edited.sh", "more\n")
	put(t, r, "scripts/ai-dlc/kept.sh", "more\n")
	put(t, r, "scripts/ai-dlc/own.sh", "more\n")
	must(t, os.Remove(filepath.Join(r, "scripts/ai-dlc/link.sh")))
	must(t, os.Symlink("nowhere", filepath.Join(r, "scripts/ai-dlc/link.sh")))
	run := t.TempDir()
	bash := func(env []string, args ...string) base.Out {
		t.Helper()
		out := w.Run(base.Cmd{Dir: r, Argv: append([]string{"bash"}, args...), Env: env})
		must(t, out.Err)
		return out
	}

	region := ""
	for _, a := range asked {
		region += a.bucket + "  core/" + a.core + "\n"
	}
	put(t, run, "region", region)
	asks := bash(nil, "-c", `. "$1/pull-key.sh" && pk_region_asks "$2" "$1/ask-families.tsv" "$3" HEAD "$3"`, "x", engine, run+"/region", r)
	rows := strings.Split(strings.TrimSuffix(string(asks.Stdout), "\n"), "\n")
	if asks.Exit != 0 || len(rows) != len(asked) {
		t.Fatalf("the engine's questions: exit %d, %d rows, want %d\n%s%s", asks.Exit, len(rows), len(asked), asks.Stdout, asks.Stderr)
	}
	own := strings.Repeat("b", 64)
	pending, ledger := "# Pending\n", ""
	for i, row := range rows {
		cols := strings.Split(row, "\t")
		if len(cols) != 4 || cols[1] != "core/"+asked[i].core || len(cols[2]) != 64 {
			t.Fatalf("the engine's question for %s is %q", asked[i].core, row)
		}
		pending += "\n## " + asked[i].core + "\n**Veto window:** closed - DP-7-" + strconv.Itoa(i+1) + "\nask PULL Delete " + cols[2] + "\n"
		if strings.HasPrefix(asked[i].bucket, "UPSTREAM-DELETED") {
			ledger += "delete-consumer-modified\t" + asked[i].core + "\t" + cols[2] + "\tx\tHEAD\n"
		}
	}
	pending += "\n## conflict\n**Veto window:** closed - DP-8-1\nask PULL Delete " + answersDigest + "\n"
	ledger += "classify-conflict\t" + conflict + "\t" + answersDigest + "\tx\tHEAD\n"
	pending += "\n## own\n**Veto window:** closed - DP-8-2\nask PULL Delete " + own + "\n"
	ledger += "delete-consumer-modified\tscripts/own.sh\t" + own + "\tx\tHEAD\n"
	put(t, r, "docs/escalations/pending.md", pending)

	// pull.sh prints a question for each row that its copy of the same reader refuses, those of the three directories too.
	// It prints none for scripts/own.sh, where the project has a file of its own under core's name: apply.sh refuses that row.
	put(t, run, "ledger", ledger)
	printed := bash(nil, "-c", `R="$1" CONSUMER="$2" DIST="$2" THEIRS=HEAD RUN="$3" LEDGER="$3/ledger" TAB="$(printf '\t')" ASK_N=0
. "$R/pull-key.sh"; ASKS="$R/ask-families.tsv" HIST_REL=_bmad-output/operator-answers-history.md
lift() { eval "$(awk -v f="$1" 'index($0, f "() {") == 1 { on = 1 } on { print } on && /^}/ { exit }' "$R/$2")"; }
lift map_consumer preclassify.sh; lift ra_recorded apply.sh; lift pl_print_asks pull.sh
question_of() { :; }; pl_short_note() { :; }; refuse() { echo "refused $1"; exit 9; }
pl_print_asks`, "x", engine, r, run)
	var again []string
	for _, l := range strings.Split(string(printed.Stdout), "\n") {
		if f := strings.Fields(l); len(f) > 3 && f[0] == "ASK" {
			again = append(again, f[2])
		}
	}
	inLedger := []string{"ci-templates/c.yml", "fixtures/x/f.sh", "git-hooks/g", "scripts/edited.sh", "scripts/kept.sh", "scripts/link.sh"}
	inReport := []string{"core/fixtures/x/old.sh"}
	for _, p := range inLedger {
		inReport = append(inReport, "core/"+p)
	}
	inReport = append(inReport, "core/fixtures/x/unknown.sh")
	if want := slices.Concat(inReport, inLedger); printed.Exit != 0 || !slices.Equal(again, want) {
		t.Errorf("pull.sh: exit %d, asked %q, want exit 0 and %q\n%s", printed.Exit, again, want, printed.Stderr)
	}
	put(t, run, "region", "")

	for _, c := range []struct {
		name, file, text string
		env              []string
		exit             int
		refused          []string
	}{
		{"the ledger", ".git/ai-dlc-pull/asks.tsv", ledger, nil, 3, append(inLedger, "scripts/own.sh")},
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
