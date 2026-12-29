package update

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// ledgerCounts counts the receipts whose verdict this pull did not move.
type ledgerCounts struct {
	Has, HasBoth              int // theirs_has receipts; those whose text is in both releases
	Live, LiveBoth            int // sh receipts run at base too: those that still reproduce; at base as well
	Closed, ClosedBoth        int // those that no longer do; nor did at base
	NotRun                    int // those whose run at base gave no answer
	ExTree, ExBase, ExNeither int // those that were not run at base
}

func (c *ledgerCounts) control(exit, atBase int) {
	if exit == 0 {
		c.Live++
	} else {
		c.Closed++
	}
	switch {
	case !ledgerShAnswers(atBase):
		c.NotRun++
	case exit == 0 && atBase == 0:
		c.LiveBoth++
	case exit != 0 && atBase != 0:
		c.ClosedBoth++
	}
}

func (c *ledgerCounts) excluded(why ledgerControlClass) {
	switch why {
	case ledgerControlTree:
		c.ExTree++
	case ledgerControlBase:
		c.ExBase++
	case ledgerControlNeither:
		c.ExNeither++
	}
}

// detail is the text of the RECEIPTS-UNDECIDED row, "" when every verdict is this pull's.
func (c ledgerCounts) detail() string {
	var out []string
	if c.HasBoth > 0 {
		out = append(out, fmt.Sprintf("%d of %d theirs_has receipts found their text in base as well as in theirs, so this pull moved neither side and their STILL-LIVE only repeats the last run. A text the fix keeps can never close its entry: look for one the fix must change.", c.HasBoth, c.Has))
	}
	if c.LiveBoth > 0 {
		out = append(out, fmt.Sprintf("%d of %d sh receipts that still reproduce do so at base too: the same holds for them.", c.LiveBoth, c.Live))
	}
	if c.ClosedBoth > 0 {
		out = append(out, fmt.Sprintf("%d of %d sh receipts that no longer reproduce did not at base either, so this pull did not absorb them: find the release that did before a version is written.", c.ClosedBoth, c.Closed))
	}
	if c.NotRun > 0 {
		out = append(out, fmt.Sprintf("%d sh receipts gave no answer at base (a missing command, git's own failure or a signal), so nothing says whether this pull moved them.", c.NotRun))
	}
	if len(out) > 0 && c.ExTree+c.ExBase+c.ExNeither > 0 {
		out = append(out, fmt.Sprintf("Not run at base: %d that read $THEIRS_TREE, %d that name $BASE, %d that name no release.", c.ExTree, c.ExBase, c.ExNeither))
	}
	return strings.Join(out, " ")
}

func (s ledgerSwallow) detail() string {
	above := s.Above
	if above == "" {
		above = "none"
	}
	switch s.Kind {
	case ledgerSwallowOpen:
		return "a code fence is still open at the end of the ledger, so every title without an id below it was read as code and gives no row. Close the fence and run this again."
	case ledgerSwallowFence:
		return "this entry's line stands inside a code fence that the entry above it (" + above + ") left open, and was taken as a new entry all the same; what follows it, receipts too, was read as this entry's. Close the fence, or indent the line if it is a quotation."
	}
	why := "its bold text ends in a colon and is no entry id"
	if s.Kind == ledgerSwallowCapture {
		why = "its bold text is no entry id, and it took the only receipt of the entry above it"
	}
	took := "No receipt follows it."
	if s.Captured {
		took = "A receipt below it was run under this name, not the entry's."
	}
	return "this bullet reads as a note, not as an entry: " + why + ". It cuts off the entry above it (" + above + "). " + took + " Indent the note or drop its bold."
}

// ledgerIsScript says whether a path is one the distribution keeps a script at. An installed copy's is not.
func ledgerIsScript(p string) bool {
	if !ledgerScriptName(p) {
		return false
	}
	installed, _ := base.MapToInstalled("core/scripts/")
	return strings.HasPrefix(p, "core/") || strings.HasPrefix(p, "scripts/") && !strings.HasPrefix(p, installed)
}

func ledgerGoneScript(gone []string, version string) string {
	return "it reads a script that is not at theirs (v" + version + "): " + strings.Join(gone, " ") + ". A script that is gone may have been replaced with its fault in place, so its absence closes nothing. Look for what does its work now, and point the receipt there."
}

// ledgerOwn are the files of this unit, and the script it replaces: they hold texts of receipts as examples.
var ledgerOwn = []string{
	"ledger.go", "ledger_blocks_decide.go", "ledger_blocks_decide_test.go", "ledger_digest.go", "ledger_drain.go", "ledger_drain_test.go",
	"ledger_history.go", "ledger_ids.go", "ledger_ids_decide.go", "ledger_ids_decide_test.go", "ledger_ids_test.go", "ledger_name_decide.go", "ledger_name_decide_test.go", "ledger_receipt_decide.go", "ledger_receipt_decide_test.go",
	"ledger_reverify.go", "ledger_reverify_test.go", "ledger_rotate.go", "ledger_rotate_decide.go", "ledger_rotate_decide_test.go",
	"ledger_rotate_test.go", "ledger_rows_decide.go", "ledger_sh_decide.go", "ledger_sh_decide_test.go", "ledger_shape_decide.go",
	"ledger_sibling_decide.go", "ledger_sibling_decide_test.go", "ledger_text_decide.go", "ledger_text_decide_test.go", "ledger_verbs.go", "ledger_verbs_test.go",
}

// ledgerNotSearched are the pathspecs that keep a search of the project off the directory the ledger is
// in and off ledgerOwn. ledger is from the project's root, "" for one outside it.
func ledgerNotSearched(ledger string) []string {
	if ledger == "" {
		ledger = LedgerFile
	}
	top, _, _ := strings.Cut(ledger, "/")
	out := []string{":(exclude,literal)" + top}
	for _, p := range append([]string{"core/skills/ai-dlc-update/reconcile/ledger-reverify.sh"}, ledgerOwnPaths()...) {
		if to, ok := base.MapToInstalled(p); ok {
			out = append(out, ":(exclude,literal)"+to)
		}
	}
	return out
}

func ledgerOwnPaths() []string {
	out := make([]string, len(ledgerOwn))
	for i, f := range ledgerOwn {
		out[i] = "core/scripts/go/internal/update/" + f
	}
	return out
}
