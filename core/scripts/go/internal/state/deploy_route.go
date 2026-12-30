package state

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

// DeployRouteVerb leaves the deploy validation on a release: of a timed decision or by the operator's words.
const DeployRouteVerb = "deploy route"

func init() {
	base.Register(base.Verb{Name: DeployRouteVerb,
		Usage: "retro|next <N> (DP-<s>-<n> | --operator-reply <operator-requests-history heading>)", Run: DeployRoute})
}

// deployRoutingRead reads the archive first and the live file after it: the later entry governs, so a decision
// of the live file wins over an archived one.
func deployRoutingRead(w base.World) (deployRouting, error) {
	r := deployRouting{raw: map[string][]byte{}}
	paths := record.DecPendingPaths(w)
	for i := len(paths) - 1; i >= 0; i-- {
		data, found, err := retroReadText(w, paths[i])
		if err != nil {
			return r, err
		}
		if found {
			r.raw[paths[i]] = data
			r.entries = append(r.entries, record.DecEntriesParse(paths[i], data)...)
			r.parts = append(r.parts, deployParts(paths[i], data)...)
		}
	}
	return r, nil
}

// deployReply reads the operator's messages with a heading.
func deployReply(w base.World, heading string) ([]string, deployReplyState, error) {
	path := record.HistoryRequestsPath(w)
	if there, err := retroOnDisk(w, path); err != nil || !there {
		return nil, deployReplyAbsent, err
	}
	readings, err := record.RetroHistReadings(w, path)
	if err != nil {
		return nil, deployReplyAbsent, err
	}
	// The message counts as the operator's own words only when it does in every reading of the history.
	var lines []string
	state := deployReplyOwn
	for _, list := range readings {
		got, is := deployReplyRead(list.Entries, heading)
		if state == deployReplyOwn || is == deployReplyAbsent {
			lines, state = got, is
		}
	}
	return lines, state, nil
}

func deployCheckpointRel(n string) string {
	return retroStateRel(retroImpl, "s"+n, "production-validation-checkpoint"+".md")
}

// deployAsked is when a sprint's checkpoint was put to the operator, to the second; "" when nothing says. It is
// the later filing time of the two routing entries, else the first commit that added the checkpoint: neither
// moves when the file is written again. A checkpoint with neither is dated by its file.
func deployAsked(w base.World, r deployRouting, n string) (string, error) {
	asked := ""
	for _, to := range []string{"retro", "next"} {
		e, filed, _, err := deployRouteEntry(r, to, n)
		if err != nil {
			return "", err
		}
		for _, f := range filed {
			at, ok := deployAskedAt(f)
			// A fraction of a second is not how an entry is filed.
			if !ok && f != "" || strings.Contains(f, ".") {
				return "", fmt.Errorf("%s: %s is filed at %q, which is no time to compare a reply with", base.ShownName(e.File), e.ID, f)
			}
			asked = max(asked, at)
		}
	}
	if asked != "" {
		return asked, nil
	}
	rel := deployCheckpointRel(n)
	head, err := retroObjectType(w, "HEAD^{commit}")
	if err != nil {
		return "", err
	}
	if head != "" {
		out, err := retroGit(w, "log", "--diff-filter=A", "--format=%ct", "--", rel)
		if err != nil {
			return "", err
		}
		if out = strings.TrimSuffix(out, "\n"); out != "" {
			first := out[strings.LastIndexByte(out, '\n')+1:]
			if !retroDigits(first) || len(first) > 12 {
				return "", fmt.Errorf("git log dates %s by %q", rel, first)
			}
			var sec int64
			for _, c := range []byte(first) {
				sec = sec*10 + int64(c-'0')
			}
			return deployStampOf(time.Unix(sec, 0)), nil
		}
	}
	at, err := base.Mtime(w, retroAt(w, rel))
	if err != nil {
		if base.NothingThere(err) {
			return "", nil
		}
		return "", err
	}
	return deployStampOf(at), nil
}

func deployStampOf(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05") }

// deployPassOn keeps a called check's own could-not-run and gives every other refusal the outcome.
func deployPassOn(r base.Result, outcome string) base.Result {
	if r.Exit == 2 {
		return retroAnswer(2, outcome)
	}
	return retroAnswer(1, outcome)
}

// deployNextRead reads, with no write, what a route to the next sprint starts from. A state it cannot start from comes
// back as an outcome word and why; an error is something that could not be read.
func deployNextRead(w base.World, n string) (p deployNextPlan, outcome, why string, err error) {
	snap, _, err := retroReadText(w, record.SnapshotPath(w))
	if err != nil {
		return p, "", "", err
	}
	sprint, _ := record.SnapshotSprintID(record.SnapshotParse(snap))
	views, err := deployViews(w)
	var refused *record.SprintError
	if errors.As(err, &refused) && refused.Exit == 1 {
		return p, "sprint", refused.Msg, nil
	}
	if err != nil {
		return p, "", "", err
	}
	if p, why = deployNextDecide(n, sprint, views); why != "" || p.already {
		return p, "sprint", why, nil
	}
	if p.merge, why, err = deployMergeRead(w, n); why != "" || err != nil {
		return p, "merge", why, err
	}
	if have, err := retroIsCommit(w, p.merge.Squash); err != nil {
		return p, "", "", err
	} else if !have {
		return p, "merge", fmt.Sprintf("the squash %s of %s is not a commit here; fetch it, or run `ai-dlc %s` again", p.merge.Squash, deployMergeRel(n), DeployRecordMergeVerb), nil
	}
	schema, err := record.CloseAnchorsLoadSchema(w)
	if err != nil {
		return p, "", "", err
	}
	path := retroAt(w, retroAnchorsRel())
	doc, found, err := record.CloseAnchorsRead(w, path, schema.Label)
	if err != nil {
		return p, "", "", err
	}
	if !found {
		if link, err := retroOnDisk(w, path); err != nil {
			return p, "", "", err
		} else if link {
			return p, "", "", fmt.Errorf("%s is a link that leads to nothing", retroAnchorsRel())
		}
	}
	held := deployAnchorOf(doc.Entries, n)
	if held.phased() && !deploySameCommit(held.sha, p.merge.Squash) {
		return p, "anchor", fmt.Sprintf("the entry of sprint %s in %s is anchored at %q and the merge record names the squash %s; run `ai-dlc %s %s`, then the same command again",
			n, retroAnchorsRel(), held.sha, p.merge.Squash, DeployUnrouteVerb, n), nil
	}
	p.noAnchors, p.anchor = !found, !held.found
	return p, "", "", nil
}

// deployViews reads the status views that are there.
func deployViews(w base.World) ([]deployView, error) {
	tree, err := record.SprintTree(w, "")
	if err != nil {
		return nil, err
	}
	var views []deployView
	for _, name := range record.SprintViews {
		f, found, err := record.SprintRead(w, tree, name)
		if err != nil {
			return nil, err
		}
		if found {
			views = append(views, deployView{name, f})
		}
	}
	return views, nil
}

// deployNextRun closes the sprint, gives it its audit anchor and rolls the status views to the next one, each only when the
// plan says it is still to be done. A stop at any point leaves the snapshot at this sprint, and the same command goes on.
func deployNextRun(w base.World, n string, p deployNextPlan) *base.Result {
	stop := func(exit int, word, what string) *base.Result {
		fmt.Fprintf(w.Stdout, "ROUTE: HARD_BLOCK %s — %s; mend what is named above, then run the same command again\n", word, what)
		r := retroAnswer(exit, word)
		return &r
	}
	step := func(word, verb string, run func(base.World, []string) base.Result, args ...string) *base.Result {
		r := retroCall(w, run, args...)
		retroShow(w, r)
		if r.Exit == 0 {
			return nil
		}
		return stop(r.Exit, word, "`ai-dlc "+verb+"` ended with exit "+strconv.Itoa(r.Exit))
	}
	next := deployNextSprint(n)
	if p.close {
		if no := step("close", record.SprintCloseVerb, record.SprintClose, "--sprint", n, "--evidence", deployEvidence(p.merge, next)); no != nil {
			return no
		}
	}
	if p.noAnchors {
		r := retroCall(w, checks.CloseAuditRender)
		if r.Exit != 0 {
			retroShow(w, r)
			return stop(r.Exit, "anchor", "the header of "+retroAnchorsRel()+" could not be made")
		}
		if err := retroWrite(w, retroAt(w, retroAnchorsRel()), r.Printed); err != nil {
			fmt.Fprintf(w.Stderr, "%s: %s\n", DeployRouteVerb, retroSaid(err))
			return stop(2, "anchor", retroAnchorsRel()+" could not be written")
		}
	}
	if p.anchor {
		if no := step("anchor", checks.CloseAuditCloseVerb, checks.CloseAuditClose, retroAnchorsRel(), n, deployPhased, p.merge.Squash); no != nil {
			return no
		}
	}
	if p.roll {
		return step("roll", record.SprintRollVerb, record.SprintRoll, "--sprint", next)
	}
	return nil
}

// DeployRoute records where the pipeline goes after the checkpoint: to the retro, or to the next sprint. It
// needs a timed decision that releases exactly that route, or a later message of the operator's own. On the way to the
// next sprint it closes, anchors and rolls this one first, and the snapshot is written last.
func DeployRoute(w base.World, args []string) base.Result {
	if len(args) < 3 || !retroSprintOK(args[1]) {
		return base.Usage(w, DeployRouteVerb)
	}
	to, n, how, heading := args[0], args[1], args[2], ""
	step := map[string]string{"retro": "retro.md", "next": deployNextStep}[to]
	byReply := how == "--operator-reply"
	switch {
	case step == "", !byReply && (len(args) != 3 || !strings.HasPrefix(how, "DP-")), byReply && len(args) != 4:
		return base.Usage(w, DeployRouteVerb)
	case byReply:
		if heading = strings.TrimPrefix(args[3], "## "); base.TrimSpaceC(heading) == "" || !retroOneLine(heading) {
			return base.Usage(w, DeployRouteVerb)
		}
	}
	w, no := retroOwn(w, DeployRouteVerb)
	if no != nil {
		return *no
	}
	block := func(exit int, outcome, why string) base.Result {
		fmt.Fprintf(w.Stdout, "ROUTE: HARD_BLOCK %s — %s\n", outcome, why)
		return retroAnswer(exit, outcome)
	}
	if r := retroCall(w, record.DecArm, "--sprint", "S"+n); r.Exit != 0 {
		retroShow(w, r)
		return block(r.Exit, "arm", "a timed decision for an act that cannot be undone has no dated release")
	}
	wrote := false
	plan, at := deployNextPlan{}, w
	at.Cwd = w.Root // the verbs a route to the next sprint calls look for the project from where the caller stands
	// ready reads what such a route starts from, before anything is written; done is an answer that ends the call.
	ready := func() (done *base.Result) {
		if to != "next" {
			return nil
		}
		p, outcome, why, err := deployNextRead(at, n)
		var r base.Result
		switch {
		case err != nil:
			r = retroCannot(w, DeployRouteVerb, err)
		case why != "":
			r = block(1, outcome, why+"; nothing was written")
		case p.already:
			fmt.Fprintf(w.Stdout, "ROUTE: sprint %s is already routed: the snapshot and the status views hold sprint %s; nothing was written\n", n, deployNextSprint(n))
			r = retroAnswer(0, "already")
		default:
			plan = p
			return nil
		}
		return &r
	}
	if !byReply {
		r := retroCall(w, record.DecVerify, how, "--closed", "--release", "ROUTE", to, "S"+n)
		if r.Exit != 0 {
			retroShow(w, r)
			fmt.Fprintf(w.Stdout, "ROUTE: HARD_BLOCK not released — %s does not release ROUTE %s S%s; when the operator replied, use --operator-reply <that message's heading>\n", how, to, n)
			return deployPassOn(r, "not-released")
		}
		if done := ready(); done != nil {
			return *done
		}
		fmt.Fprintf(w.Stdout, "ROUTE: released by timed decision %s, shown to the operator and not answered\n%s", how, deployLateLines(string(r.Printed)))
	} else {
		lines, state, err := deployReply(w, heading)
		if err != nil {
			return block(2, "reader", retroSaid(err)+", so the reply was not read")
		}
		if state != deployReplyOwn {
			return block(1, "reply", deployReplyRefusal(state, heading))
		}
		routing, err := deployRoutingRead(w)
		if err != nil {
			return retroCannot(w, DeployRouteVerb, err)
		}
		cp := deployCheckpointRel(n)
		if _, found, err := retroRead(w, retroAt(w, cp)); err != nil {
			return retroCannot(w, DeployRouteVerb, err)
		} else if !found {
			return block(1, "checkpoint", cp+" is absent, so no reply to it exists")
		}
		asked, err := deployAsked(w, routing, n)
		if err != nil {
			return retroCannot(w, DeployRouteVerb, err)
		}
		if !deployAnswersLater(heading, asked) {
			at, _, _ := strings.Cut(heading, " ")
			return block(1, "reply", fmt.Sprintf("that message (%s) is not later than the checkpoint (%sZ)", at, asked))
		}
		e, _, found, err := deployRouteEntry(routing, to, n)
		if err != nil {
			return retroCannot(w, DeployRouteVerb, err)
		}
		if done := ready(); done != nil {
			return *done
		}
		if found && e.Reply == "" {
			may := func(now record.DecEntry) error {
				if now.Reply != "" || now.Reversed != "" {
					return errors.New("the entry was answered or reversed while the reply was being checked; run it again")
				}
				return nil
			}
			if _, err := record.DecEntryWrite(w, e.File, e.ID, routing.raw[e.File], may, "**Operator reply:** "+heading); err != nil {
				return base.Refuse(w, "%s: the reply could not be recorded in %s: %v; nothing was written", DeployRouteVerb, base.ShownName(e.File), retroSaid(err))
			}
			wrote = true
		}
		fmt.Fprintf(w.Stdout, "ROUTE: released by the operator's message %s:\n", heading)
		for _, l := range lines {
			fmt.Fprintf(w.Stdout, "  %s\n", l)
		}
	}
	fields := []deployField{{deployStepKey, step, deployPosition}, {deployLastKey, deployStep, deployPosition}}
	if to == "next" {
		if no := deployNextRun(at, n, plan); no != nil {
			return *no
		}
		fields = append([]deployField{deploySprintID(deployNextSprint(n))}, fields...)
	}
	if r := deploySet(w, fields...); r.Exit != 0 {
		retroShow(w, r)
		done := "nothing was written"
		switch {
		case to == "next":
			done = "sprint " + n + " is closed, anchored and rolled; run the same command again"
		case wrote:
			done = "the reply line is recorded; run the same command again"
		}
		fmt.Fprintf(w.Stdout, "ROUTE: HARD_BLOCK refused — the snapshot still stands where it was: %s\n", done)
		return retroAnswer(r.Exit, "refused")
	}
	return retroAnswer(0, "routed")
}

// RetroRouted says whether a sprint's checkpoint decision to go to its retro is settled: released, or answered
// by a later message. Values["outcome"] is none, answered or released with Exit 0, open with Exit 1, reader with
// Exit 2.
func RetroRouted(w base.World, n string) base.Result {
	w = retroWorld(w)
	routing, err := deployRoutingRead(w)
	if err != nil {
		fmt.Fprintf(w.Stdout, "ROUTED: HARD_BLOCK reader — %v\n", retroSaid(err))
		return retroAnswer(2, "reader")
	}
	e, _, found, err := deployRouteEntry(routing, "retro", n)
	if err != nil {
		fmt.Fprintf(w.Stdout, "ROUTED: HARD_BLOCK %v\n", retroSaid(err))
		return retroAnswer(1, "open")
	}
	if !found {
		fmt.Fprintf(w.Stdout, "ROUTED: no open checkpoint decision for S%s\n", n)
		return retroAnswer(0, "none")
	}
	if rep := strings.TrimPrefix(e.Reply, "## "); rep != "" {
		_, state, err := deployReply(w, rep)
		if err != nil {
			fmt.Fprintf(w.Stdout, "ROUTED: HARD_BLOCK reader — %v, so the reply %s names was not read\n", retroSaid(err), e.ID)
			return retroAnswer(2, "reader")
		}
		// A malformed message, or one that only quotes, still answers here: it exists, and a recorded reply line
		// is never replaced, so a refusal could not be cleared.
		if state != deployReplyAbsent {
			asked, err := deployAsked(w, routing, n)
			if err != nil {
				fmt.Fprintf(w.Stdout, "ROUTED: HARD_BLOCK reader — %v\n", retroSaid(err))
				return retroAnswer(2, "reader")
			}
			if deployAnswersLater(rep, asked) {
				fmt.Fprintf(w.Stdout, "ROUTED: %s, answered by the operator's message %s\n", e.ID, rep)
				return retroAnswer(0, "answered")
			}
			at, _, _ := strings.Cut(rep, " ")
			when := "undated"
			if asked != "" {
				when = asked + "Z"
			}
			fmt.Fprintf(w.Stdout, "ROUTED: the message %s names as its reply (%s) is not later than the checkpoint (%s)\n", e.ID, at, when)
		}
	}
	r := retroCall(w, record.DecVerify, e.ID, "--closed", "--release", "ROUTE", "retro", "S"+n)
	if r.Exit == 0 {
		fmt.Fprintf(w.Stdout, "ROUTED: %s, released\n", e.ID)
		return retroAnswer(0, "released")
	}
	retroShow(w, r)
	fmt.Fprintf(w.Stdout, "ROUTED: HARD_BLOCK %s, the checkpoint decision of S%s, is neither released nor answered\n", e.ID, n)
	return deployPassOn(r, "open")
}
