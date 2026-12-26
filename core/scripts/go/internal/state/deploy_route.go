package state

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"ai-dlc/internal/base"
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

// DeployRoute records where the pipeline goes after the checkpoint: to the retro, or to the next sprint. It
// needs a timed decision that releases exactly that route, or a later message of the operator's own.
func DeployRoute(w base.World, args []string) base.Result {
	if len(args) < 3 || !retroSprintOK(args[1]) {
		return base.Usage(w, DeployRouteVerb)
	}
	to, n, how, heading := args[0], args[1], args[2], ""
	step := map[string]string{"retro": "retro.md", "next": "implementation.md"}[to]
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
	if !byReply {
		r := retroCall(w, record.DecVerify, how, "--closed", "--release", "ROUTE", to, "S"+n)
		if r.Exit != 0 {
			retroShow(w, r)
			fmt.Fprintf(w.Stdout, "ROUTE: HARD_BLOCK not released — %s does not release ROUTE %s S%s; when the operator replied, use --operator-reply <that message's heading>\n", how, to, n)
			return deployPassOn(r, "not-released")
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
	if r := deployPosit(w, deployStepKey, step, deployLastKey, deployStep); r.Exit != 0 {
		retroShow(w, r)
		done := "nothing was written"
		if wrote {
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
