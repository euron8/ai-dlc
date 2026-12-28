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

// replyRelease commits the engine's own timed-decision.sh as a release's, in a clone that holds nothing else.
func replyRelease(t *testing.T, w base.World, engine string) (dist string) {
	t.Helper()
	dist = t.TempDir()
	text, err := os.ReadFile(filepath.Join(engine, "../../../scripts/timed-decision.sh"))
	must(t, err)
	git(t, w, dist, "init", "-q")
	put(t, dist, "core/scripts/timed-decision.sh", string(text))
	git(t, w, dist, "add", "-A")
	git(t, w, dist, "commit", "-qm", "release")
	return dist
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
		out := w.Run(base.Cmd{Dir: w.Root, Env: []string{"DIST=" + replyRelease(t, w, engine), "THEIRS=HEAD"}, Argv: []string{"bash", "-c", `lift() { eval "$(awk -v f="$1" 'index($0, f "() {") == 1 { on = 1 } on { print } on && /^}/ { exit }' "$2")"; }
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
	dist := replyRelease(t, w, engine)
	shell := func(locale string) (string, base.Out) {
		t.Helper()
		out := w.Run(base.Cmd{Dir: w.Root, Env: []string{"LC_ALL=" + locale, "DIST=" + dist, "THEIRS=HEAD", "REAL=" + filepath.Join(engine, "../../../scripts/timed-decision.sh")},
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
		row{count("Keep", "") + other, "Keep"},
		row{count("Keep", "- Bytes: 9\n") + other, "Keep"},
		row{earlier + count("Keep\n"+earlier+"\x00 no", "- Bytes: 4\n"), ""},
		row{whole + "```text\n\x00 no\n```\n\n", ""},
		row{whole + "```text\n\xff\n```\n\n" + other, ""},
		row{whole + strings.Repeat("\x00", 64), "Keep"})
	// A reply that repeats an earlier entry holding a damaged byte: the entry is known by its count, which a NUL breaks.
	bad := entry("2030-01-02T02:10:00Z -- typed", "DP-7-2", "caf\xe9")
	rows = append(rows, row{bad + entry(at, "DP-7-1", "Keep\n"+bad), "Keep"}, row{other + entry(at, "DP-7-1", "Keep\n"+other), ""})
	// Two replies of one prompt: the damage in one holds nothing back in the other.
	rows = append(rows, row{entry(at, "DP-7-2", "no \xe9") + whole, "Keep"}, row{whole + entry(at, "DP-7-2", "\x00"), "Keep"})
	// A reply that names two decisions stands under both tags.
	both := record.DecHistFormat(record.DecHistEntry{Heading: at, After: []string{"- Pending decision: DP-7-1", "- Pending decision: DP-7-2"}, Body: "Keep to both"})
	rows = append(rows, row{both, "Keep"}, row{strings.Replace(both, "Keep to", "Keep\x00to", 1), ""})
	// The entry read with its damage visible is not the one that was printed: a fence that holds a NUL opens no body there,
	// and an earlier entry cut at a NUL is no longer the one that the reply repeats.
	cut := strings.Replace(entry("2030-01-02T02:10:00Z -- typed", "DP-7-2", "a"), "a\n```", "a\x00b\n```", 1)
	rows = append(rows,
		row{strings.Replace(entry(at, "DP-7-1", "Keep\x00no"), "```text", "```text\x00", 1) + "```text\n\n```\n", ""},
		row{cut + count("Keep\n"+strings.Replace(cut, "\x00b", "", 1)+"\x00no", "- Bytes: 4\n"), ""})
	for _, c := range rows {
		put(t, w.Root, requests, c.history)
		var own []string
		for _, e := range record.DecHistParse([]byte(c.history), nil, false).Entries {
			for _, l := range e.Lines {
				if e.Heading == at && !l.Quoted && slices.Contains(e.Fields, "- Pending decision: DP-7-1") {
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
	// A release whose program knows no `entries` takes no reply and says so.
	put(t, w.Root, requests, whole)
	put(t, dist, "core/scripts/timed-decision.sh", "echo usage >&2; exit 1\n")
	git(t, w, dist, "commit", "-qam", "older")
	if got, out := shell("C"); out.Err != nil || got != "1 \n" || !strings.Contains(string(out.Stderr), "NOTE reply-not-read DP-7-1 ") {
		t.Errorf("a release older than entries: %q, %v\n%s", got, out.Err, out.Stderr)
	}
	git(t, w, dist, "reset", "-q", "--hard", "HEAD~1")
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
	// A clean answer under the same heading does not stand in for one whose heading and body are damaged.
	ask := func(heading, question, body string) string {
		return record.DecHistFormat(record.DecHistEntry{Heading: heading, Before: []string{"- Question 1: " + question}, Body: body})
	}
	const asked = "2030-01-02T02:30:00Z -- AskUserQuestion"
	put(t, w.Root, answers, ask(asked, "other?", "Blue")+ask(asked+"\x00", "DP-7-1?", "Keep\x00no"))
	if got, out := shell("C"); out.Err != nil || got != "1 \n" {
		t.Errorf("a damaged heading beside a clean one: %q, %v", got, out.Err)
	}
}

// A project whose timed-decision.sh is older than its `entries` takes a typed reply on the ask after it, and the update
// goes on through its apply and finish, up to the push: the question stands before the first write, so the newer program is
// not there to read the reply. The project's program is a stand-in for such an old one: it prints a reply by today's
// functions, checks no times, and knows no `entries`.
func TestPullShellEngineOldProjectTakesATypedReply(t *testing.T) {
	basetest.Beside(t)
	engine := oldPlaceEngine(t)
	k := newNewerKit(t)
	const gone = "core/scripts/gone.sh"
	program := func(more string) string {
		return `eval "$(awk '/^td_(entries|readable|scan|history)\(\) \{/ { on = 1 } on { print } on && /\}$/ && (/^\}/ || /^td_readable/) { on = 0 }' "$REAL")"
` + more + `[ "$1" = verify ] || exit 2
TD_ROOT=$AI_DLC_PROJECT_ROOT; a="$(td_history DP-7-1 "" "" newest)" || exit 2; printf 'TIMED-ANSWERED %s\n' "$a"; exit 4
`
	}
	const newer = "[ \"$1\" != entries ] || { td_entries \"$2\"; exit; }\n"
	files := k.typedRelease(classifyFiles{gone: "gone 1\n", "core/scripts/timed-decision.sh": program("")},
		classifyFiles{gone: "", "core/scripts/timed-decision.sh": program(newer)})
	k.at(files, k.b)
	put(t, k.w.Root, pullScripts+"gone.sh", "gone 1, edited\n")
	k.commit()
	step := func(name string, exit int) string {
		t.Helper()
		out := k.w.Run(base.Cmd{Dir: k.w.Root, Env: []string{"REAL=" + filepath.Join(engine, "../../../scripts/timed-decision.sh")},
			Argv: []string{"bash", engine + "/pull.sh", name, k.r.Dist.dir, k.b, k.w.Root, k.th}})
		said := string(out.Stdout) + string(out.Stderr)
		if out.Err != nil || out.Exit != exit {
			t.Fatalf("%s: exit %d, want %d: %v\n%s", name, out.Exit, exit, out.Err, said)
		}
		return said
	}
	// asks runs an apply that must ask about the file, and opens a timed decision on that question.
	asks := func() (digest string) {
		t.Helper()
		for _, l := range strings.Split(step("apply", 3), "\n") {
			if f := strings.Fields(l); len(f) > 3 && f[0] == "ASK" && f[1] == "delete-consumer-modified" {
				digest = f[3]
			}
		}
		if len(digest) != 64 {
			t.Fatalf("no question about %s: %q", gone, digest)
		}
		put(t, k.w.Root, "docs/escalations/pending.md", "## one\n**Veto window:** open - DP-7-1\nask PULL Keep "+digest+"\n")
		return digest
	}
	asks()
	put(t, k.w.Root, "_bmad-output/operator-requests-history.md", record.DecHistFormat(record.DecHistEntry{
		Heading: "2030-01-02T02:30:00Z -- typed", After: []string{"- Pending decision: DP-7-1"}, Body: "Keep"}))
	// A release without the program cannot have the reply looked through: the question stands, with the reason.
	th := k.th
	open := k.read(filepath.Join(k.w.Root, "docs/escalations/pending.md"))
	git(t, k.w, k.r.Dist.dir, "rm", "-q", "core/scripts/timed-decision.sh")
	git(t, k.w, k.r.Dist.dir, "commit", "-qm", "release")
	k.th = git(t, k.w, k.r.Dist.dir, "rev-parse", "HEAD")
	digest := asks()
	if said := step("apply", 3); !strings.Contains(said, digest) || !strings.Contains(said, "NOTE reply-not-read DP-7-1 ") {
		t.Errorf("a release without the program:\n%s", said)
	}
	k.th = th
	put(t, k.w.Root, "docs/escalations/pending.md", open)
	step("apply", 0)
	if got := k.read(filepath.Join(k.w.Root, pullScripts+"timed-decision.sh")); got != program(newer) {
		t.Errorf("the apply did not install the release's program: %q", got)
	}
	step("finish", 0)
	if got := k.read(filepath.Join(k.w.Root, pullScripts+"gone.sh")); got != "gone 1, edited\n" {
		t.Errorf("the kept file holds %q", got)
	}
	if said := step("deliver", 2); !strings.Contains(said, "REFUSED deliver-no-remote ") {
		t.Errorf("it did not go on to the push:\n%s", said)
	}
}
