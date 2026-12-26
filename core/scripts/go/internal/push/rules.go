package push

import (
	"bytes"
	"fmt"
	"io"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/prov"
	"ai-dlc/internal/state"
)

// ruleCaller is callRule. A test puts its own function in its place.
var ruleCaller = callRule

// callRule runs the verb of a row: the function of the unit that owns it, in this process.
func callRule(w base.World, verb string, args []string) base.Result {
	switch verb {
	case checks.CloseAuditBackfillVerb:
		return checks.CloseAuditBackfill(w, args)
	case checks.WindowVerb:
		return checks.Window(w, args)
	case checks.ReattachVerb:
		return checks.Reattach(w, args)
	case checks.LayerVerb:
		return checks.LayerEntries(w, args)
	case checks.RulefileVerb:
		return checks.RuleFiles(w, args)
	case checks.ArtpathVerb:
		return checks.ArtifactPaths(w, args)
	case checks.WritefmtVerb:
		return checks.WriteFormat(w, args)
	case checks.HookregVerb:
		return checks.HookRegistration(w, args)
	case checks.DrivableVerb:
		return checks.Drivability(w, args)
	case state.SyncTaughtSchemaVerb:
		return state.SyncTaughtSchema(w, args)
	case state.SyncAgentsVerb:
		return state.SyncAgents(w, args)
	case prov.StraysVerb:
		return prov.Strays(w, args)
	}
	return base.Refuse(w, "%s: a push knows no such rule", verb)
}

// askRule runs a rule over a World of its own: what it writes is kept, in the order written, and in is all it
// can read on standard input. It stands in the root, wherever the push was started. A panic is an answer of exit 2, and the rules after it still run.
func askRule(w base.World, verb string, args []string, in []byte) (res base.Result, text []byte) {
	var out bytes.Buffer
	w.Cwd = w.Root
	w.Stdin, w.Stdout, w.Stderr = bytes.NewReader(in), &out, &out
	func() {
		defer func() {
			if p := recover(); p != nil {
				fmt.Fprintf(&out, "%s: panic: %v\n", verb, p)
				res = base.Result{Exit: 2}
			}
		}()
		res = ruleCaller(w, verb, args)
	}()
	return res, out.Bytes()
}

// header opens a step. The update engine reads this line and the FAIL line to say which step refused a push.
func header(w io.Writer, title string) { fmt.Fprintf(w, "\n── %s\n", title) }

// put prints a program's text, ending its last line when it did not.
func put(w io.Writer, text []byte) {
	w.Write(text)
	if n := len(text); n > 0 && text[n-1] != '\n' {
		fmt.Fprintln(w)
	}
}

// runRow runs one row and prints it. red says that it fails the push; the answer is returned for its counts.
func runRow(w base.World, r Row, in []byte, shipped map[string]bool) (red bool, res base.Result) {
	header(w.Stdout, r.Title)
	if r.Verb == state.SyncAgentsVerb && w.Layout == base.Installed {
		renderAgents(w)
	}
	res, text := askRule(w, r.Verb, r.Args, in)
	left := 0
	if r.When == WithTests {
		res, left = withoutLeft(res, shipped)
	}
	put(w.Stdout, text)
	for _, f := range res.Findings {
		fmt.Fprintln(w.Stdout, base.FindingLine(f))
	}
	if left > 0 {
		fmt.Fprintf(w.Stdout, "   %d of these left out: test directories AI/DLC once installed, named below\n", left)
	}
	end := judgeRule(res, r.Skips)
	switch {
	case end == rulePass:
		fmt.Fprintln(w.Stdout, "   PASS")
	case end == ruleSkip:
		fmt.Fprintf(w.Stdout, "   SKIP %s\n", res.Reason)
	case res.Status != "":
		fmt.Fprintf(w.Stdout, "   FAIL  (exit %d, %s %s: this step may not end so)\n", res.Exit, res.Status, res.Reason)
	default:
		fmt.Fprintf(w.Stdout, "   FAIL  (exit %d)\n", res.Exit)
	}
	return end == ruleFail, res
}

// renderAgents writes the agent definitions of a project that has no directory of them, before they are
// judged. How that ended is not asked: the judging says what is wrong.
func renderAgents(w base.World) {
	if st, err := w.FS.Stat(w.Root + "/.claude/agents"); err == nil && st.IsDir {
		return
	}
	res, text := askRule(w, state.SyncAgentsVerb, nil, nil)
	put(w.Stdout, text)
	for _, f := range res.Findings {
		fmt.Fprintln(w.Stdout, base.FindingLine(f))
	}
}
