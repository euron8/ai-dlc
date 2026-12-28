package update

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const (
	beforeAct  = "2030-01-02T02:20:00Z"
	beforeNote = " (a call that proceeds on it came before this reply, at " + beforeAct + ")"
)

// The row of a typed reply says that the lead had acted on the decision before it, and still ends in the reply's verb,
// by which a Keep and a Delete are told apart. The pull request's table shows the row whole.
func TestApplyAnsweredAfterAnAct(t *testing.T) {
	before := ""
	basetest.Stub(t, record.DecVerifyVerb, func(w base.World, args []string) base.Result {
		return base.Result{Exit: 1, Values: map[string]string{"outcome": record.DecAnswered, "reply": "Keep", "before": before}}
	})
	w, _ := basetest.World(t, basetest.Installed())
	put(t, w.Root, strings.TrimPrefix(record.DecPendingPaths(w)[0], w.Root+"/"), answersOne+answersPull("Keep"))
	ask := ApplyAsk{Family: "fam", Path: "kept", Digest: answersDigest}
	for _, c := range []struct{ before, want string }{
		{"", "operator reply to DP-7-1: Keep"},
		{beforeAct, "operator reply to DP-7-1" + beforeNote + ": Keep"},
	} {
		before = c.before
		by, err := applyAnsweredBy(w, ask, ApplyAnyAnswer)
		if err != nil || by != c.want {
			t.Errorf("an act at %q: %q, %v", c.before, by, err)
		}
		if d := applyAnsweredDecision(ask, by); d.Decider != "operator" || d.Verdict != "answered" || d.Evidence != c.want {
			t.Errorf("an act at %q: the row is %+v", c.before, d)
		} else if line, err := ApplyDecisionLine(d); err != nil {
			t.Error(err)
		} else if table, err := pullTable([]byte(ApplyDecisionHead+"\n"+strings.TrimSuffix(line, "\n")+"\n"), pullTableMax); err != nil || table != "| fam | `kept` | operator | answered | "+c.want+" |\n" {
			t.Errorf("an act at %q: the pull request says %q, %v", c.before, table, err)
		}
		if kept, err := (&applyAnswers{w: w}).keeps(ask); err != nil || !kept {
			t.Errorf("an act at %q: it is kept: %v, %v", c.before, kept, err)
		}
	}
}

// The shell update engine's row and its table say the same. The timed decision's program is a stand-in.
func TestApplyShellEngineAnsweredAfterAnAct(t *testing.T) {
	basetest.Beside(t)
	engine := classifyReconcile(t)
	if _, err := os.Stat(engine + "/apply.sh"); base.NothingThere(err) {
		t.Skip("the shell update engine is not in this tree")
	}
	w, _ := basetest.World(t, basetest.Installed())
	put(t, w.Root, "docs/escalations/pending.md", "## one\n**Veto window:** open - DP-7-1\nask PULL Keep "+answersDigest+"\n")
	for _, c := range []struct{ after, want string }{
		{"", "operator reply to DP-7-1: Keep"},
		{"ACT-BEFORE-REPLY " + beforeAct + " a call that proceeds on DP-7-1 came before this reply: undo it\n", "operator reply to DP-7-1" + beforeNote + ": Keep"},
	} {
		put(t, w.Root, "scripts/ai-dlc/timed-decision.sh", "cat <<'E'\nTIMED-ANSWERED 2030-01-02T02:30:00Z -- (none)\nBODY Keep\n"+c.after+"E\nexit 4\n")
		out := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"bash", "-c", `lift() { eval "$(awk -v f="$1" 'index($0, f "() {") == 1 { on = 1 } on { print } on && /^}/ { exit }' "$2")"; }
lift ra_recorded "$1/apply.sh"; lift pr_answered "$1/apply.sh"; lift pr_decide "$1/apply.sh"; lift pl_pr_table "$1/pull.sh"
ra_recorded "$2/_bmad-output/operator-answers-history.md" "$3" "*" fam kept; echo "$? $RA_BY"
PR_RUN="$4" DECISIONS_REL=d; echo head > "$4/decisions.tsv"; pr_answered fam kept "$3"; pl_pr_table "$4/decisions.tsv"`, "x", engine, w.Root, answersDigest, t.TempDir()}})
		if got := string(out.Stdout); out.Err != nil || got != "0 "+c.want+"\n| fam | `kept` | operator | answered | "+c.want+" |\n" {
			t.Errorf("after the reply %q: %q, %v\n%s", c.after, got, out.Err, out.Stderr)
		}
	}
}
