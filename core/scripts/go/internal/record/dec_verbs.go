package record

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// The four verbs of a timed decision.
const (
	DecProceedVerb = "decision proceed"
	DecVerifyVerb  = "decision verify"
	DecPreActVerb  = "decision pre-act"
	DecArmVerb     = "decision arm"
)

const decStale = 86400 // a decision due longer ago than this, in seconds, releases no act

// decArgs is a verb's command line, read.
type decArgs struct {
	id      string
	rel     []string
	hasRel  bool
	cmd     string
	closed  bool
	deploy  bool
	since   string
	sprint  string
	cflag   string
	cval    string
	pending []string
	also    []string
}

// decParse reads the arguments. bad is the message for a command line that cannot be taken.
func decParse(verb string, args []string) (a decArgs, bad string) {
	if verb != DecArmVerb {
		if len(args) == 0 || !decIDWholeRe.MatchString(args[0]) {
			got := ""
			if len(args) > 0 {
				got = args[0]
			}
			return a, "it takes DP-<sprint>-<n> directly after it (got '" + got + "')"
		}
		a.id, args = args[0], args[1:]
		a.sprint = a.id[3:strings.LastIndex(a.id, "-")]
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--":
			if verb != DecPreActVerb || len(args)-i != 2 || args[i+1] == "" {
				return a, "-- belongs to pre-act and takes the act as ONE quoted argument, exactly as **Irreversible act:** states it"
			}
			a.cmd = args[i+1]
			i++
		case "--closed":
			a.closed = true
		case "--before-deploy":
			a.deploy = true
		case "--release":
			for i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
				i++
				a.rel = append(a.rel, args[i])
			}
			if len(a.rel) == 0 {
				return a, "--release needs a kind"
			}
			a.hasRel = true
		case "--transcript", "--dir", "--pending", "--also", "--since-gate", "--sprint":
			if i+1 >= len(args) {
				return a, arg + " needs a value"
			}
			i++
			v := args[i]
			switch arg {
			case "--transcript", "--dir":
				if verb == DecPreActVerb {
					return a, "pre-act reads this session's own transcript and takes no " + arg
				}
				a.cflag, a.cval = arg, v
			case "--pending":
				a.pending = append(a.pending, v)
			case "--also":
				a.also = append(a.also, v)
			case "--since-gate":
				a.since = v
			case "--sprint":
				a.sprint = strings.TrimPrefix(strings.TrimPrefix(v, "S"), "s")
			}
		default:
			return a, "unknown argument: " + arg
		}
	}
	if a.deploy && a.sprint == "" {
		return a, "--before-deploy needs --sprint S<N>"
	}
	return a, ""
}

func decUsage(w base.World, verb, msg string) base.Result {
	fmt.Fprintln(w.Stderr, verb+": "+base.ShownName(msg))
	return base.Usage(w, verb)
}

// decStart reads the arguments and the escalation files. done is true when res is already the answer.
func decStart(w base.World, verb string, args []string) (r *decRun, a decArgs, res base.Result, done bool) {
	a, bad := decParse(verb, args)
	if bad != "" {
		return nil, a, decUsage(w, verb, bad), true
	}
	r = &decRun{w: w, id: a.id, closed: a.closed, pend: a.pending, also: a.also, rel: a.rel, cflag: a.cflag, cval: a.cval}
	if len(r.pend) == 0 {
		r.pend = DecPendingPaths(w)
	}
	entries, raw, err := decEntriesLoad(w, r.pend)
	if err != nil {
		return nil, a, r.unver(err.Error()).result(w), true
	}
	r.entries, r.raw = entries, raw
	if r.quoting, err = DecQuotingProjects(w, r.pend); err != nil {
		return nil, a, r.unver(err.Error()).result(w), true
	}
	return r, a, base.Result{}, false
}

// decSettled is why a write is not made: the entry, as another writer left it, no longer takes the line.
type decSettled struct{ line string }

func (d decSettled) Error() string { return d.line }

// decWriteFailed answers a write that was not made. A decision another writer settled is a refusal; any
// other failure is "could not run", with nothing written.
func decWriteFailed(r *decRun, err error, what, tail string) decAnswer {
	var settled decSettled
	if errors.As(err, &settled) {
		return decRefuse(settled.line)
	}
	return decAnswer{Outcome: DecUnverifiable, Exit: 2,
		Line: "TIMED-INCOMPLETE " + what + " could not be written to " + base.ShownName(r.e.File) + tail + ": " + base.ShownName(err.Error())}
}

func (r *decRun) spentLine(e DecEntry) string {
	return "TIMED-SPENT " + r.id + " already proceeded at " + e.Proceeded
}

// DecProceed is the verb the lead runs at the moment it proceeds. On a release it writes the Proceeded
// line into the entry; that call, as the transcript holds it, dates the act for every later verify. So it asks what
// verify will ask before it writes, and it may be run again when the call that wrote the line is known to have failed.
func DecProceed(w base.World, args []string) base.Result {
	r, a, res, done := decStart(w, DecProceedVerb, args)
	if done {
		return res
	}
	if ans, ok := r.load(); !ok {
		return ans.result(w)
	}
	if !r.undo && r.e.Performer != "operator" {
		return decRefuse("TIMED-WRONG-MODE " + r.id + " names an act that cannot be undone; run " + base.Command(DecPreActVerb, r.id)).result(w)
	}
	none := len(a.rel) == 1 && a.rel[0] == "NONE"
	again := r.e.Proceeded != ""
	if again && (!a.hasRel || none || r.e.Unbound != "") {
		return decRefuse(r.spentLine(r.e)).result(w)
	}
	if !a.hasRel {
		return decUsage(w, DecProceedVerb, "proceed needs --release <KIND> <target>..., the literal on the block's (Recommended) line, --release RESOLUTION <KIND> <pass file> for the resolution record of a review series, or --release NONE for a decision no program reads")
	}
	if !none {
		if ans, usage, ok := r.bind(a.rel, true); !ok {
			if usage != "" {
				return decUsage(w, DecProceedVerb, usage)
			}
			return ans.result(w)
		}
	} else if !r.undo || r.e.Ships != "" {
		return decRefuse("TIMED-UNBOUND the gate reads " + r.id + " (an act that cannot be undone, or a value that ships), so --release NONE is refused; name its literal").result(w)
	}
	if !r.undo {
		r.cannotUndoBinds()
	}
	// Verify's question first: an act already dated too early makes verify refuse whatever is written here.
	if !r.ask(decActedTexts("proceed", r.id), "dir", true) {
		return r.unver(r.why).result(w)
	}
	if !r.matched {
		return r.nomatch().result(w)
	}
	if again && !(decCallFailed(r.failed, r.e.Proceeded) && decActsAfter(r.blocks, r.e.Proceeded)) {
		return decRefuse(r.spentLine(r.e)).result(w)
	}
	// Then the stricter one, with no act: the operator's silence has to last until now.
	if !r.ask(nil, "dir", true) {
		return r.unver(r.why).result(w)
	}
	if !r.matched {
		return r.nomatch().result(w)
	}
	if ans, ok := r.before(""); ok {
		return ans.result(w)
	}
	lines := []string{"**Proceeded:** " + decNowISO(w)}
	if none {
		lines = append([]string{"**Unbound:** no program reads this decision"}, lines...)
	}
	may := func(e DecEntry) error {
		switch {
		case e.Reversed != "":
			return decSettled{"TIMED-REVERSED " + r.id + " was reversed and releases nothing again; only the operator's own words do"}
		case e.Proceeded != r.e.Proceeded:
			return decSettled{r.spentLine(e)}
		case e.Unbound != "":
			return decSettled{"TIMED-UNBOUND " + r.id + " was marked **Unbound:** while this call ran"}
		}
		return decMoved(r.asRead(), e)
	}
	if err := r.write(may, lines...); err != nil {
		return decWriteFailed(r, err, "**Proceeded:**", "").result(w)
	}
	return decAnswer{Outcome: DecReleased, Line: r.l1}.result(w)
}

// DecVerify is the verb a reader at a gate asks. It answers for one record and changes nothing. With no --release it
// releases nothing: it only says whether the operator replied, which needs no record and no literal.
func DecVerify(w base.World, args []string) base.Result {
	r, a, res, done := decStart(w, DecVerifyVerb, args)
	if done {
		return res
	}
	if ans, ok := r.load(); !ok {
		return ans.result(w)
	}
	if ans, ok := r.oneRecord(); !ok {
		return ans.result(w)
	}
	if !a.hasRel {
		if ans, ok := r.replied(); ok {
			return ans.result(w)
		}
		// Words that name no decision may answer this one: the lead reads them, as after a release.
		if n := decAdvise(r.hists, r.late); n != "" {
			fmt.Fprintln(w.Stdout, n)
		}
		return decUsage(w, DecVerifyVerb, "no reply tagged to "+r.id+" is recorded, and to release a record verify needs --release <KIND> <target>...")
	}
	if r.e.Unbound != "" {
		return decRefuse("TIMED-UNBOUND " + r.id + " proceeded with --release NONE and releases no record; put a new decision whose (Recommended) line carries: " + strings.Join(a.rel, " ")).result(w)
	}
	if ans, usage, ok := r.bind(a.rel, false); !ok {
		if usage != "" {
			return decUsage(w, DecVerifyVerb, usage)
		}
		return ans.result(w)
	}
	return r.verifyCore().result(w)
}

const decAnsweredHint = "The operator answered: act on those words, not on this decision."

// preActCheck is everything pre-act decides before it writes the Act check line.
func (r *decRun) preActCheck(a decArgs) (ans decAnswer, usage string, ok bool) {
	e := r.e
	refuse := func(line string) (decAnswer, string, bool) { return decRefuse(line), "", false }
	if e.Act == "" || e.Act == "-" {
		return refuse("TIMED-INCOMPLETE the entry of " + r.id + " names no **Irreversible act:**")
	}
	switch e.Performer {
	case "lead":
	case "operator":
		return refuse("TIMED-NOT-LEADS the operator performs this act; a MATCH authorizes staging and never firing")
	default:
		return refuse("TIMED-INCOMPLETE the entry of " + r.id + " names no **Act performer:** lead or operator")
	}
	if e.Unbound != "" {
		return refuse("TIMED-UNBOUND " + r.id + " carries **Unbound:** and releases no act; put a new decision")
	}
	if a.cmd != "" && a.cmd != e.Act {
		return refuse("TIMED-UNBOUND the command is not the act the block named. Named: " + e.Act)
	}
	if ans, ok := r.oneRecord(); !ok {
		return ans, "", false
	}
	if e.ActCheck != "" && !decMayRerun(a.cmd, e) {
		return refuse(r.actSpentLine(e))
	}
	due, okDue := decEpoch(e.ProceedsAt)
	if !okDue {
		return refuse("TIMED-INCOMPLETE the entry of " + r.id + " carries no readable **Proceeds at:**")
	}
	if r.w.Now().Unix()-due > decStale {
		return refuse("TIMED-STALE " + r.id + " was due more than 24 hours ago; show it again with a fresh **Proceeds at:** and wait its window, under the same id only when the operator sent no reply since its first block, else under a new DP id")
	}
	if a.hasRel {
		if ans, usage, ok := r.bind(a.rel, false); !ok {
			return ans, usage, false
		}
	}
	r.cannotUndoBinds()
	// What verify and arm will ask once the act is done, then the stricter question with no act.
	for _, q := range []struct {
		acted []string
		want  string
	}{{decActedTexts("pre-act", r.id), "dir"}, {nil, "file"}} {
		if !r.ask(q.acted, q.want, true) {
			return r.unver(r.why), "", false
		}
		if !r.matched {
			ans := r.nomatch()
			if ans.Outcome == DecAnswered {
				ans.More = append(ans.More, decAnsweredHint)
			}
			return ans, "", false
		}
	}
	if ans, found := r.before(""); found {
		if ans.Outcome == DecAnswered {
			ans.More = append(ans.More, decAnsweredHint)
		}
		return ans, "", false
	}
	return decAnswer{}, "", true
}

func (r *decRun) actSpentLine(e DecEntry) string {
	return "TIMED-SPENT " + r.id + " already released one act (**Act check:** " + e.ActCheck + "); a further act needs a new decision"
}

// DecPreAct is the check immediately before an act that cannot be undone. With the act given after "--",
// equal to the act the entry names, it checks, records the check, runs the act with bash and records its
// result. The act has no time limit. It writes to the caller's own streams as it goes, and has the terminal while it
// runs when standard output is one. Then an act that dies of INT, QUIT or HUP, and a quit key or a hangup whatever the
// act does with it, ends this verb with 128 plus the number once the act has ended: the entry has its check and no result.
// So does, on a terminal or not, a signal the act sends to its own process group; INT only when the act dies of it.
//
// With an admission probe declared, every act given after "--" runs with the box's suite lock held or not at all:
// one try at the lock and one run of the probe. Not admitted is exit 1 with nothing written.
func DecPreAct(w base.World, args []string) base.Result {
	r, a, res, done := decStart(w, DecPreActVerb, args)
	if done {
		return res
	}
	if res, ok := r.preActAsk(a); !ok {
		return res
	}
	if a.cmd == "" || SuiteProbeDeclared(w) == "" {
		return r.preActRun(a, nil)
	}
	// One try, with no wait: a background call reads as a performed act in the transcript scan, and a foreground
	// wait can miss a typed reply. Under the lock the whole check is made again, on the files as they then stand.
	ans := SuiteQueued(w, DecPreActVerb, false, func() {
		again, b, early, done := decStart(w, DecPreActVerb, args)
		if done {
			res = early
			return
		}
		if early, ok := again.preActAsk(b); !ok {
			res = early
			return
		}
		res = again.preActRun(b, []string{SuiteAdmittedEnv + "=1"})
	})
	switch ans.Outcome {
	case SuiteRan:
		return res
	case SuiteRefused:
		return decRefuse("TIMED-NOT-ADMITTED " + r.id + " was not run: " + ans.Reason + ". Nothing was recorded and the decision is not spent; run it again.").result(w)
	}
	return base.Refuse(w, "%s: the act was not run and nothing was recorded: %s", DecPreActVerb, base.ShownName(ans.Reason))
}

// preActAsk loads the entry and makes the whole check. ok is false when res is already the answer.
func (r *decRun) preActAsk(a decArgs) (res base.Result, ok bool) {
	r.closed = true
	if ans, ok := r.load(); !ok {
		return ans.result(r.w), false
	}
	if ans, usage, ok := r.preActCheck(a); !ok {
		if usage != "" {
			return decUsage(r.w, DecPreActVerb, usage), false
		}
		return ans.result(r.w), false
	}
	return base.Result{}, true
}

// preActRun records the check, runs the act and records its result. env marks an act that runs with the box's
// suite lock held.
func (r *decRun) preActRun(a decArgs, env []string) base.Result {
	w := r.w
	check := "**Act check:** " + decNowISO(w) + " MATCH"
	if a.cmd != "" {
		check += " " + a.cmd
	}
	may := func(e DecEntry) error {
		switch {
		case e.Reversed != "":
			return decSettled{"TIMED-REVERSED " + r.id + " was reversed and releases nothing again; only the operator's own words do"}
		case e.Unbound != "":
			return decSettled{"TIMED-UNBOUND " + r.id + " carries **Unbound:** and releases no act; put a new decision"}
		case e.ActCheck != "" && !decMayRerun(a.cmd, e):
			return decSettled{r.actSpentLine(e)}
		}
		return decMoved(r.asRead(), e)
	}
	if err := r.write(may, check); err != nil {
		return decWriteFailed(r, err, "**Act check:**", "; the act is not released").result(w)
	}
	ans := decAnswer{Outcome: DecReleased, Line: r.l1}
	ans.print(w)
	values := ans.values()
	values["result_recorded"] = "yes"
	if a.cmd == "" {
		return base.Result{Values: values}
	}
	// The streams themselves, not a copy: a process the act leaves running keeps them, and the call does not wait for it.
	out := w.Run(base.Cmd{Argv: []string{"bash", "-c", a.cmd}, Stdout: w.Stdout, Stderr: w.Stderr, Group: base.GroupShared,
		Env: env, Outlast: env != nil})
	rc := out.Exit
	if out.Err != nil {
		fmt.Fprintln(w.Stderr, DecPreActVerb+": the act could not be started: "+base.ShownName(out.Err.Error()))
		rc = 127
	}
	result := base.Result{Values: values}
	if err := r.write(nil, "**Act result:** "+decNowISO(w)+" rc="+strconv.Itoa(rc)); err != nil {
		values["result_recorded"] = "no"
		result.Findings = []base.Finding{{Rule: DecPreActVerb, Path: r.e.File, Line: r.e.Line,
			Text: fmt.Sprintf("the act ran, rc=%d; its result line was not recorded", rc)}}
	}
	fmt.Fprintf(w.Stdout, "TIMED-ACT rc=%d\n", rc)
	if rc != 0 {
		values["outcome"], values["act_rc"] = DecActFailed, strconv.Itoa(rc)
		result.Exit = 1
	}
	return result
}

// DecArm re-verifies every decision whose act cannot be undone and whose time has passed since the
// previous gate; before a deploy, every decision of the sprint that ships a value too. It writes nothing.
func DecArm(w base.World, args []string) base.Result {
	r, a, res, done := decStart(w, DecArmVerb, args)
	if done {
		return res
	}
	since := a.since
	if since == "" {
		last, err := GatelogMetricsLastTime(w)
		if err != nil {
			return base.Refuse(w, "%s: the gate metrics cannot be read: %v", DecArmVerb, err)
		}
		since = last
	}
	var sinceSec int64
	if since != "" {
		sec, ok := decEpoch(since)
		if !ok {
			return decUsage(w, DecArmVerb, "--since-gate takes an ISO UTC time (got "+since+")")
		}
		sinceSec = sec
	}
	now := w.Now().Unix()
	examined, bad, failed := 0, 0, 0
	var findings []base.Finding
	fail := func(e DecEntry, text string) {
		bad++
		findings = append(findings, base.Finding{Rule: DecArmVerb, Path: e.File, Line: e.Line, Text: text})
	}
	all := r.entries
	for _, e := range all {
		if e.ID == "" || decReversedPlainly(e) || e.NotTaken != "" {
			continue
		}
		ships := a.deploy && e.Ships != ""
		ofSprint := ships && e.ID[:strings.LastIndex(e.ID, "-")] == "DP-"+a.sprint
		if !DecEntryCannotUndo(e) && !ships {
			continue
		}
		due, ok := decEpoch(e.ProceedsAt)
		if !ok {
			examined++
			fail(e, e.ID+" has no readable **Proceeds at:** ("+e.Key+")")
			continue
		}
		if due > now {
			if ofSprint {
				examined++
				fail(e, e.ID+" decides a value that ships ("+e.Ships+") and its window is open until "+e.ProceedsAt+"; deploy after it")
			}
			continue
		}
		if due < sinceSec && !ofSprint {
			continue
		}
		examined++
		if e.Unbound != "" {
			fail(e, e.ID+" TIMED-UNBOUND it carries **Unbound:**, which a decision this gate reads cannot")
			continue
		}
		if decActFailed(e) {
			failed++
			what := "a further try needs a new decision"
			if strings.HasPrefix(strings.TrimPrefix(e.Act, "`"), "gh pr merge ") {
				what = "the merge may run again under this decision"
			}
			rc := e.ActResult[strings.LastIndexByte(e.ActResult, ' ')+1:]
			fmt.Fprintf(w.Stdout, "ACT-FAILED: %s was checked, ran and failed (%s): %s\n", e.ID, rc, what)
			continue
		}
		one := &decRun{w: w, id: e.ID, closed: true, pend: r.pend, quoting: r.quoting, entries: all, raw: r.raw, also: r.also,
			cflag: r.cflag, cval: r.cval, common: r.common, hists: r.hists, histsOK: r.histsOK}
		ans, ok := one.load()
		if ok {
			ans, ok = one.oneRecord()
		}
		if ok {
			if e.Ships != "" {
				one.lits = []string{e.Ships}
			}
			ans = one.verifyCore()
			r.hists, r.histsOK, r.common = one.hists, one.histsOK, one.common
		}
		if ans.Outcome != DecReleased {
			fail(e, e.ID+" "+ans.Line)
			continue
		}
		fmt.Fprintf(w.Stdout, "OK: %s %s\n", e.ID, ans.Line)
		for _, l := range ans.More {
			fmt.Fprintln(w.Stdout, l)
		}
	}
	values := map[string]string{"examined": strconv.Itoa(examined), "failed": strconv.Itoa(bad), "act_failed": strconv.Itoa(failed)}
	switch {
	case bad > 0:
		fmt.Fprintf(w.Stdout, "TIMED-ARM: FAIL -- %d of %d timed decision(s) in scope have no dated release. An act performed without its check is reported to the operator; one not performed is closed with **Not taken:** <reason>.\n", bad, examined)
		return base.Result{Exit: 1, Findings: findings, Values: values}
	case examined == 0:
		fmt.Fprintln(w.Stdout, "TIMED-ARM: EXAMINED NOTHING -- no irreversible timed decision came due since the previous gate.")
	default:
		tail := ""
		if failed > 0 {
			tail = fmt.Sprintf(" or, for %d, a failed act on record", failed)
		}
		fmt.Fprintf(w.Stdout, "TIMED-ARM: OK -- %d timed decision(s) in scope, each with a dated release%s.\n", examined, tail)
	}
	return base.Result{Values: values}
}

func init() {
	const corpus = "[--transcript <file> | --dir <dir>] [--pending <file>]..."
	base.Register(base.Verb{Name: DecProceedVerb, Run: DecProceed,
		Usage: "DP-<s>-<n> --release <KIND> <target>... | --release RESOLUTION <KIND> <pass file> | --release NONE " + corpus})
	base.Register(base.Verb{Name: DecVerifyVerb, Run: DecVerify,
		Usage: "DP-<s>-<n> [--release <KIND> <target>...] " + corpus + " [--also <literal>]... [--closed]; with no --release it says whether the operator replied, and releases nothing"})
	base.Register(base.Verb{Name: DecPreActVerb, Run: DecPreAct,
		Usage: "DP-<s>-<n> [--release <KIND> <target>...] [--pending <file>]... [-- '<command>']"})
	base.Register(base.Verb{Name: DecArmVerb, Run: DecArm,
		Usage: "[--since-gate <ISO>] [--before-deploy --sprint S<N>] " + corpus + " [--also <literal>]..."})
}
