package update

import (
	"slices"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestLedgerShRead(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name, text string
		want       ledgerShPlan
	}{
		{"a file at theirs", `git -C "$DIST" show "${THEIRS}:core/scripts/a.sh" | grep -q x`,
			ledgerShPlan{Upstream: true, Scripts: []string{"core/scripts/a.sh"}, Subjects: []string{"core/scripts/a.sh"}}},
		{"a script outside core at theirs", `git -C "$DIST" show "$THEIRS":scripts/b.sh`,
			ledgerShPlan{Upstream: true, Scripts: []string{"scripts/b.sh"}, Subjects: []string{"scripts/b.sh"}}},
		{"a document at theirs is no file of the project", `git -C "$DIST" show "$THEIRS:docs/n.md"`,
			ledgerShPlan{Upstream: true, Subjects: []string{"docs/n.md"}}},
		{"the project's own files", `cd "$CONSUMER" && grep -q x docs/n.md $CONSUMER/scripts/c.sh`,
			ledgerShPlan{Control: ledgerControlNeither, Project: []string{"docs/n.md", "scripts/c.sh"}, Subjects: []string{"docs/n.md", "scripts/c.sh"}}},
		{"the checkout as a path", `grep -q x "$DIST/core/scripts/a.sh"`,
			ledgerShPlan{DistAsPath: true, Upstream: true, Scripts: []string{"core/scripts/a.sh"}}},
		{"git and the checkout", `git -C "$DIST" log -1; test -f "${DIST}/VERSION"`,
			ledgerShPlan{DistAsPath: true, Upstream: true}},
		{"the unpacked release", `[ -n "${THEIRS_TREE:-}" ] || exit 127; grep -q x "$THEIRS_TREE/core/hooks/h.sh"`,
			ledgerShPlan{Tree: true, Upstream: true, Control: ledgerControlTree, Scripts: []string{"core/hooks/h.sh"}}},
		{"base itself", `git -C "$DIST" diff --quiet "$BASE" "$THEIRS"`,
			ledgerShPlan{Upstream: true, Control: ledgerControlBase}},
		{"a line number is no revision", `grep -n x docs/a.md:12`,
			ledgerShPlan{Control: ledgerControlNeither, Project: []string{"docs/a.md"}, Subjects: []string{"docs/a.md"}}},
	} {
		got := ledgerShRead(c.text)
		if got.DistAsPath != c.want.DistAsPath || got.Tree != c.want.Tree || got.Upstream != c.want.Upstream ||
			got.Control != c.want.Control || !slices.Equal(got.Scripts, c.want.Scripts) ||
			!slices.Equal(got.Project, c.want.Project) || !slices.Equal(got.Subjects, c.want.Subjects) {
			t.Errorf("%s:\n got %+v\nwant %+v", c.name, got, c.want)
		}
	}
}

func TestLedgerJudgeSh(t *testing.T) {
	basetest.Beside(t)
	gone := []string{"docs/x.md"}
	for _, c := range []struct {
		name    string
		exit    int
		missing []string
		atBase  int
		ran     bool
		want    ledgerShVerdict
	}{
		{"still there", 0, nil, 0, true, ledgerShLive},
		{"still there, a file missing", 0, gone, 0, false, ledgerShLive},
		{"fixed by this release", 1, nil, 0, true, ledgerShClosed},
		{"no control", 1, nil, 0, false, ledgerShClosed},
		{"fixed before base", 1, nil, 1, true, ledgerShClosedOlder},
		{"the control did not run to its end", 1, nil, 127, true, ledgerShClosed},
		{"a file missing", 1, gone, 0, true, ledgerShMoved},
		{"the highest answer", 125, nil, 0, true, ledgerShClosed},
		{"not executable", 126, nil, 0, true, ledgerShNotRun},
		{"git failed", 128, nil, 0, true, ledgerShNotRun},
		{"stopped by a signal", 143, nil, 0, true, ledgerShNotRun},
		{"never started", -1, nil, 0, true, ledgerShNotRun},
	} {
		if got := ledgerJudgeSh(c.exit, c.missing, c.atBase, c.ran); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
}

func TestLedgerShipped(t *testing.T) {
	basetest.Beside(t)
	const installed = "scripts/" + "ai-dlc/a.sh"
	files := []string{"VERSION", "core/scripts/a.sh", "core/hooks/h.sh", "core/nowhere/x.sh"}
	shipped, unplaced := ledgerShipped([]string{installed, "scripts/own.sh"}, files)
	if len(shipped) != 1 || shipped[installed] != "core/scripts/a.sh" {
		t.Errorf("shipped %v", shipped)
	}
	if !slices.Equal(unplaced, []string{"core/nowhere/x.sh"}) {
		t.Errorf("unplaced %v", unplaced)
	}
}
