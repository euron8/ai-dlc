package update

import "ai-dlc/internal/base"

// The verdict `pull gate` draws from the gate's answer.

// The words of the gate's rows.
const (
	pullRowOK        = "SELF-UPDATE-OK"
	pullRowDefer     = "SELF-UPDATE-DEFER"
	pullRowUndecided = "SELF-UPDATE-UNDECIDED"
	pullRowSafeStop  = "SELF-UPDATE-SAFE-STOP"
	pullRowCarry     = "SELF-UPDATE-CARRY"
)

// pullGateAnswer is what `pull gate` prints first, its exit and its outcome word.
type pullGateAnswer struct {
	Word, Outcome string
	Exit          int
}

// pullGateVerdict takes the stricter of the gate's outcome and its rows. Any defer wins; OK needs the outcome, a
// row that says so and no row that says otherwise; all else is UNDECIDED.
func pullGateVerdict(a SelfupAnswer) pullGateAnswer {
	seen := map[string]bool{}
	for _, r := range a.Rows {
		seen[r.Word] = true
	}
	switch {
	case a.Outcome == SelfupDefer || seen[pullRowDefer]:
		return pullGateAnswer{"DEFER", SelfupDefer, 1}
	case a.Outcome == SelfupOK && seen[pullRowOK] && !seen[pullRowUndecided]:
		return pullGateAnswer{"OK", SelfupOK, 0}
	}
	return pullGateAnswer{"UNDECIDED", SelfupUndecided, 2}
}

// pullGateRows are the rows the session is shown, each as its three fields with a tab between them. A field that
// would break its line is printed quoted.
func pullGateRows(rows []SelfupRow) []string {
	var out []string
	for _, r := range rows {
		switch r.Word {
		case pullRowSafeStop, pullRowCarry, pullRowUndecided, pullRowDefer:
			out = append(out, r.Word+"\t"+base.ShownName(r.Subject)+"\t"+base.ShownName(r.Text))
		}
	}
	return out
}
