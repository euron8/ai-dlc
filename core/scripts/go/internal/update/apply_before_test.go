package update

import (
	"os"
	"path/filepath"
	"strconv"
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
	put(t, w.Root, "_bmad-output/operator-requests-history.md", "## 2030-01-02T02:30:00Z -- (none)\n- Bytes: 4\n```text\nKeep\n```\n")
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

// Both update engines take the same typed replies from one recorded history, and one with a NUL or with a byte that is
// not UTF-8 releases nothing, under either locale. The shell engine is given what the project's timed-decision.sh reads
// from the history, by that program's own functions; only the decision's times are left out.
func TestApplyEnginesTakeTheSameReply(t *testing.T) {
	basetest.Beside(t)
	engine := classifyReconcile(t)
	if _, err := os.Stat(engine + "/apply.sh"); base.NothingThere(err) {
		t.Skip("the shell update engine is not in this tree")
	}
	w, _ := basetest.World(t, basetest.Installed())
	requests, answers := "_bmad-output/operator-requests-history.md", "_bmad-output/operator-answers-history.md"
	put(t, w.Root, "docs/escalations/pending.md", "## one\n**Veto window:** open - DP-7-1\nask PULL Keep "+answersDigest+"\n")
	put(t, w.Root, "scripts/ai-dlc/timed-decision.sh", `eval "$(awk '/^td_(entries|readable|scan|history)\(\) \{/ { on = 1 } on { print } on && /\}$/ && (/^\}/ || /^td_readable/) { on = 0 }' "$REAL")"
TD_ROOT=$AI_DLC_PROJECT_ROOT; a="$(td_history DP-7-1 "" "" newest)" || exit 2; printf 'TIMED-ANSWERED %s\n' "$a"; exit 4
`)
	shell := func(locale string) (string, base.Out) {
		t.Helper()
		out := w.Run(base.Cmd{Dir: w.Root, Env: []string{"LC_ALL=" + locale, "REAL=" + filepath.Join(engine, "../../../scripts/timed-decision.sh")},
			Argv: []string{"bash", "-c", `eval "$(awk '/^ra_recorded\(\) \{/,/^\}/' "$1/apply.sh")"
ra_recorded "$2/_bmad-output/operator-answers-history.md" "$3" "*" fam kept; echo "$? $RA_BY"`, "x", engine, w.Root, answersDigest}})
		return string(out.Stdout), out
	}
	const at = "2030-01-02T02:30:00Z -- typed"
	entry := func(heading, id, body string) string {
		return record.DecHistFormat(record.DecHistEntry{Heading: heading, After: []string{"- Pending decision: " + id}, Body: body})
	}
	other := entry("2030-01-02T02:10:00Z -- typed", "DP-7-2", "caf\xe9 \x00") // damage in another entry holds nothing back
	type row struct{ history, verb string }
	var rows []row
	for _, c := range []struct{ reply, verb string }{
		{"Keep", "Keep"}, {"PULL Theirs", "Theirs"}, {"Keep it, as before", "Keep"}, {"\nKeep\n", "Keep"},
		{"Keep caf\u00e9 \u0e01 \u20ac \ud7ff \ue000 \U0001f600 \U00040000 \U0010ffff", "Keep"},
		{"no", ""}, {"Keep\nno", ""},
		{"Keep \xff x", ""}, {"Keep\xff", ""}, {"Keep \xc3", ""}, {"Keep \xc0\x80", ""}, {"Keep \xe0\x80\x80", ""},
		{"Keep \xed\xa0\x80", ""}, {"Keep \xf0\x80\x80\x80", ""}, {"Keep \xf4\x90\x80\x80", ""},
		{"Keep \xf0\x90\u00e9\x80\x80", ""}, // the byte pairs that a character taken out would join
		{"Keep\x00", ""}, {"Keep\x00 not, delete it", ""}, {"Keep \x00 x", ""}, {"Keep\n\x00no", ""},
	} {
		rows = append(rows, row{other + entry(at, "DP-7-1", c.reply) + other, c.verb})
	}
	// A reply that repeats an earlier entry whole goes on after that entry's own closing fence.
	earlier := entry("2030-01-02T02:10:00Z -- typed", "DP-7-2", "no")
	rows = append(rows, row{earlier + entry(at, "DP-7-1", "Keep\n"+earlier), "Keep"}, row{earlier + entry(at, "DP-7-1", "Keep\n"+earlier+"\x00no"), ""})
	// Entries whose shape is damaged: the text that is read runs on to the next closing fence, and so does the check.
	whole := entry(at, "DP-7-1", "Keep")
	count := func(body, says string) string {
		return strings.Replace(entry(at, "DP-7-1", body), "- Bytes: "+strconv.Itoa(len(body))+"\n", says, 1)
	}
	rows = append(rows,
		row{strings.TrimSuffix(whole, "```\n\n") + strings.Repeat("\x00", 64), ""},
		row{strings.TrimSuffix(whole, "```\n\n") + "\x00``\n\n", ""},
		row{count("Keep\n\x00", "- Bytes: 4\n"), ""},
		row{count("\nKeep\x00 not, delete it", "- Bytes: 0\n"), ""},
		row{count("\nKeep \xe9 x", "- Bytes: 0\n"), ""},
		row{count("Keep", "- Bytes: 9\n") + earlier, "Keep"},
		row{count("Keep", "") + other, "Keep"})
	for _, c := range rows {
		put(t, w.Root, requests, c.history)
		var own []string
		for _, e := range record.DecHistParse([]byte(c.history), nil, false).Entries {
			for _, l := range e.Lines {
				if e.Heading == at && !l.Quoted {
					own = append(own, l.Text)
				}
			}
		}
		if verb, ok := applyTimedReply(strings.Join(own, "\n")); ok != (c.verb != "") || ok && verb != c.verb {
			t.Errorf("Go, %q: %q, %v", c.history, verb, ok)
		}
		want := "1 \n"
		if c.verb != "" {
			want = "0 operator reply to DP-7-1: " + c.verb + "\n"
		}
		for _, locale := range []string{"C", "en_US.UTF-8"} {
			if got, out := shell(locale); out.Err != nil || got != want {
				t.Errorf("the shell under %s, %q: %q, want %q, %v\n%s", locale, c.history, got, want, out.Err, out.Stderr)
			}
		}
	}
	// A heading that holds a NUL is found nowhere under the name that the program prints.
	put(t, w.Root, requests, entry(at+"\x00", "DP-7-1", "Keep"))
	if got, out := shell("C"); out.Err != nil || got != "1 \n" {
		t.Errorf("a NUL in the heading: %q, %v", got, out.Err)
	}
	// A captured answer that names the decision stands in the other history.
	must(t, os.Remove(filepath.Join(w.Root, requests)))
	for body, want := range map[string]string{"Keep": "0 operator reply to DP-7-1: Keep\n", "Keep\x00 not": "1 \n"} {
		put(t, w.Root, answers, record.DecHistFormat(record.DecHistEntry{Heading: "2030-01-02T02:30:00Z -- AskUserQuestion", Before: []string{"- Question 1: DP-7-1?"}, Body: body}))
		if got, out := shell("C"); out.Err != nil || got != want {
			t.Errorf("a captured answer %q: %q, %v\n%s", body, got, out.Err, out.Stderr)
		}
	}
}
