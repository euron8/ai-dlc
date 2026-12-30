package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const (
	routeFiled = "2030-01-02T02:00:00Z"
	routeReply = "2030-01-02T02:30:00Z -- text"
	routeMatch = "MATCH 2030-01-02T02:00:00Z 2030-01-02T03:00:00Z 2030-01-02T03:01:00Z"
)

// routeEntry is a timed decision to route a sprint, as an escalation file holds it.
func routeEntry(id, to, sprint string, extra ...string) string {
	return "## E-" + id + " " + routeFiled + " where to\n" + strings.Join(append([]string{
		"**Status:** DECIDED_AUTONOMOUSLY",
		"**Decision/Question:** source: recommendation; ROUTE " + to + " S" + sprint,
		"**Veto window:** open \u2014 " + id,
		"**Filed at step:** requirements.md",
		"**Proceeds at:** 2030-01-02T03:00:00Z",
		"**Proceeded:** 2030-01-02T03:01:00Z",
	}, extra...), "\n") + "\n\n"
}

func routeHistory(entries ...record.DecHistEntry) string {
	var b strings.Builder
	b.WriteString("# Operator requests\n\n")
	for _, e := range entries {
		b.WriteString(record.DecHistFormat(e))
	}
	return b.String()
}

// routeKit is a project standing at the deploy validation of sprint 7, its checkpoint written, with a session's
// transcript directory and a stand-in for the steering check, whose answer the test sets.
type routeKit struct {
	*retroKit
	live, archive string
	exit          int
	answer        string
	binds         string // the literal the decision's own text names; "" for any
}

func routeNew(t *testing.T) *routeKit {
	t.Helper()
	return routeOn(t, retroNew(t))
}

func routeOn(t *testing.T, k *retroKit) *routeKit {
	t.Helper()
	x := &routeKit{retroKit: k, answer: routeMatch, binds: "ROUTE retro S7"}
	rel := func(p string) string { return strings.TrimPrefix(p, x.w.Root+"/") }
	paths := record.DecPendingPaths(x.w)
	x.live, x.archive = rel(paths[0]), rel(paths[1])
	basetest.Stub(t, record.DecSteeringVerb, func(_ base.World, args []string) base.Result {
		// The check finds a release only for what the decision's own text names.
		for i, a := range args {
			if a == "--binds-badged" && x.binds != "" && args[i+1] != x.binds {
				return base.Result{Exit: 1, Values: map[string]string{"answer": "NOMATCH-UNBOUND x"}}
			}
		}
		return base.Result{Exit: x.exit, Values: map[string]string{"answer": x.answer}}
	})
	home := t.TempDir()
	dir := filepath.Join(home, ".claude", "projects", record.TranscriptSlug(x.w.Root))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "s-1.jsonl"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	x.c.SetEnv("HOME", home)
	x.c.SetEnv("CLAUDE_CODE_SESSION_ID", "s-1")
	x.put(deployCheckpointRel("7"), "# Checkpoint\n")
	retroSnapshot(x.retroKit, deployStep, "7")
	return x
}

func (x *routeKit) step() string {
	x.t.Helper()
	return record.SnapshotPosition(record.SnapshotParse([]byte(x.get(retroStateRel(record.SnapshotName))))).StepFile
}

func (x *routeKit) history(entries ...record.DecHistEntry) {
	x.put(retroStateRel(record.HistoryRequestsName), routeHistory(entries...))
}

func TestDeployAnswersLater(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		heading, asked string
		want           bool
	}{
		{"2030-01-02T02:00:01Z -- text", "2030-01-02T02:00:00Z", true},
		{"2030-01-02T02:00:00Z -- text", "2030-01-02T02:00:00Z", false},
		{"2030-01-02T02:00:00.900Z -- text", "2030-01-02T02:00:00Z", false},
		{"2030-01-02T02:00:30Z -- text", "2030-01-02T02:00Z", false},
		{"2030-01-02T02:01:00Z -- text", "2030-01-02T02:00Z", true},
		{"yes, go", "2030-01-02T02:00:00Z", false},
		{"zzzz", "2030-01-02T02:00:00Z", false},
		{"2030-01-02T02:00:01Z", "2030-01-02T02:00:00Z", true},
		{"2030-01-02T02:00:01Z -- text", "", false},
		{"", "2030-01-02T02:00:00Z", false},
		{"\u0662030-01-02T02:00:01Z -- text", "2030-01-02T02:00:00Z", false},
	} {
		asked, _ := deployAskedAt(c.asked)
		if got := deployAnswersLater(c.heading, asked); got != c.want {
			t.Errorf("%q after %q: %v", c.heading, c.asked, got)
		}
	}
}

func TestDeployReplyRead(t *testing.T) {
	basetest.Beside(t)
	own := func(h, text string, quoted bool) record.DecHistEntry {
		return record.DecHistEntry{Heading: h, Lines: []record.DecHistLine{{Text: text, Quoted: quoted}}}
	}
	cut := own("a", "yes", false)
	cut.Malformed = true
	for _, c := range []struct {
		name    string
		entries []record.DecHistEntry
		want    deployReplyState
		lines   string
	}{
		{"own words", []record.DecHistEntry{own("b", "no", false), own("a", "yes", false)}, deployReplyOwn, "yes"},
		{"no such heading", []record.DecHistEntry{own("ab", "yes", false)}, deployReplyAbsent, ""},
		{"no entry", nil, deployReplyAbsent, ""},
		{"cut", []record.DecHistEntry{cut}, deployReplyMalformed, ""},
		{"one of two is cut", []record.DecHistEntry{own("a", "yes", false), cut}, deployReplyMalformed, ""},
		{"another entry is cut", []record.DecHistEntry{own("a", "yes", false), {Heading: "b", Malformed: true}}, deployReplyOwn, "yes"},
		{"only quotes", []record.DecHistEntry{own("a", "yes", true)}, deployReplyQuotes, ""},
		{"a NUL in it", []record.DecHistEntry{own("a", "go\x00now", false)}, deployReplyMalformed, ""},
		{"only wide blanks", []record.DecHistEntry{own("a", "\u00a0\u3000", false)}, deployReplyQuotes, ""},
		{"only blanks", []record.DecHistEntry{own("a", " \t", false)}, deployReplyQuotes, ""},
	} {
		lines, state := deployReplyRead(c.entries, "a")
		if state != c.want || strings.Join(lines, "\n") != c.lines || (deployReplyRefusal(state, "a") == "") != (state == deployReplyOwn) {
			t.Errorf("%s: %v %q", c.name, state, lines)
		}
	}
}

// A NUL in another entry of a history does not turn a quoted entry into the operator's own words, nor text inside
// that entry's message into a message, and it does not hold back a message that has words of its own.
func TestDeployReplyBesideNUL(t *testing.T) {
	basetest.Beside(t)
	k := retroNew(t)
	first := record.DecHistEntry{Heading: "2030-01-02T01:00:00Z -- text", Body: "go now"}
	answer := record.DecHistEntry{Heading: "2030-01-02T01:00:00Z -- AskUserQuestion", Body: "yes"}
	run := func(e record.DecHistEntry) string { return strings.TrimSuffix(record.DecHistFormat(e), "\n\n") }
	message := func(body string) string {
		return record.DecHistFormat(record.DecHistEntry{Heading: routeReply, Body: body})
	}
	mark := func(e record.DecHistEntry, at string) string {
		return strings.Replace(record.DecHistFormat(e), at, at+"\x00x", 1)
	}
	within := record.DecHistFormat(record.DecHistEntry{Heading: first.Heading, Body: "a\x00b\n```\n\n" + message("go")})
	for _, c := range []struct {
		name, requests, answers string
		want                    deployReplyState
		lines                   string
	}{
		{"no NUL, only quotes", record.DecHistFormat(first) + message(run(first)), "", deployReplyQuotes, ""},
		{"in the heading", mark(first, first.Heading) + message(run(first)), "", deployReplyQuotes, ""},
		{"in the body", mark(first, "go now") + message(run(first)), "", deployReplyQuotes, ""},
		{"on the opening fence", mark(first, "```text") + message(run(first)), "", deployReplyQuotes, ""},
		{"in the other history", message(run(answer)), mark(answer, "yes"), deployReplyQuotes, ""},
		{"a second message of that name, malformed, after it", message("go") + "## " + routeReply + "\x00x\n", "", deployReplyMalformed, ""},
		{"a second message of that name, malformed, before it", "## " + routeReply + "\x00x\n" + message("go"), "", deployReplyMalformed, ""},
		{"own words below the quote", mark(first, "go now") + message(run(first)+"\nagreed"), "", deployReplyOwn, "agreed"},
		{"own words, no quote", mark(first, "go now") + message("go"), "", deployReplyOwn, "go"},
		{"the message stands inside another", within, "", deployReplyAbsent, ""},
		{"inside another as the shell counts it", mark(record.DecHistEntry{Heading: first.Heading, Body: "a\n```\n\n" + message(run(answer))}, "\na"), record.DecHistFormat(answer), deployReplyAbsent, ""},
	} {
		k.put(retroStateRel(record.HistoryRequestsName), c.requests)
		k.put(retroStateRel(record.HistoryAnswersName), c.answers)
		lines, state, err := deployReply(retroWorld(k.w), routeReply)
		if state != c.want || strings.Join(lines, "\n") != c.lines || err != nil {
			t.Errorf("%s: %v %q %v", c.name, state, lines, err)
		}
	}
}

func routeRead(text string) deployRouting {
	return deployRouting{record.DecEntriesParse("f", []byte(text)), deployParts("f", []byte(text)), map[string][]byte{"f": []byte(text)}}
}

// routeSplit is an open decision whose lines do not stand under one heading of their own.
func routeSplit() map[string]string {
	e := routeEntry("DP-7-1", "retro", "7")
	head, body, _ := strings.Cut(e, "\n")
	veto := "**Veto window:** open \u2014 DP-7-1\n"
	return map[string]string{
		"a heading between the window and the route": head + "\n" + veto + "### Detail\n" + strings.Replace(body, veto, "", 1),
		"no heading":               body,
		"a heading of level one":   "# E-DP-7-1\n" + body,
		"two windows in one entry": e + "**Veto window:** open \u2014 DP-7-2\n",
		"a reply under a heading":  e + "### More\n**Operator reply:** x\n",
	}
}

func TestDeployRouteEntry(t *testing.T) {
	basetest.Beside(t)
	for name, text := range routeSplit() {
		if _, _, _, err := deployRouteEntry(routeRead("# Pending\n"+text), "retro", "7"); err == nil {
			t.Errorf("%s: no error", name)
		}
		if _, _, found, err := deployRouteEntry(routeRead(text), "retro", "8"); found || err != nil {
			t.Errorf("%s: another sprint: %v %v", name, found, err)
		}
	}
	plain := routeEntry("DP-7-1", "retro", "7")
	for name, text := range map[string]string{
		"plain": plain, "after a title": "# Pending\n\n" + plain, "with a heading below it": plain + "### Note\nx\n",
		"with a heading above its lines": strings.Replace(plain, "\n", "\n### Detail\n", 1),
		"under a heading of level three": "#" + plain, "a newer one": routeEntry("DP-6-1", "retro", "7") + plain,
	} {
		if e, filed, found, err := deployRouteEntry(routeRead(text), "retro", "7"); e.ID != "DP-7-1" || !found || err != nil || !strings.Contains(strings.Join(filed, " "), routeFiled) {
			t.Errorf("%s: %s %q %v %v", name, e.ID, filed, found, err)
		}
	}
}

func TestRetroMergeGuard(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name, text, sprint string
		want               retroMergeHold
	}{
		{"this sprint", routeEntry("DP-3-1", "retro", "3"), "3", retroMergeAsk},
		{"sprint 30", routeEntry("DP-30-1", "retro", "30"), "3", retroMergeFree},
		{"the other route", routeEntry("DP-3-1", "next", "3"), "3", retroMergeFree},
		{"reversed", routeEntry("DP-3-1", "retro", "3", "**Reversed:** by the operator"), "3", retroMergeFree},
		{"no entry", "# Pending\n", "3", retroMergeFree},
		{"no sprint named", routeEntry("DP-3-1", "retro", "3"), "", retroMergeNoName},
		{"no sprint named, quoted outside an entry", "# Pending\nROUTE retro S7\n", "", retroMergeNoName},
		{"no sprint named and none quoted", routeEntry("DP-3-1", "next", "3"), "", retroMergeFree},
	} {
		if got := retroMergeGuard(routeRead(c.text), c.sprint); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	for _, c := range []struct {
		state  string
		exit   int
		merged bool
	}{{"MERGED", 0, true}, {"MERGED", 1, true}, {"OPEN", 0, false}, {"", 0, false}, {"merged", 0, false}} {
		line, merged := retroMergeSays(c.state, c.exit)
		if merged != c.merged || strings.HasPrefix(line, "MERGE: merged") != merged || strings.Contains(line, "gh's local cleanup failed") != (merged && c.exit != 0) {
			t.Errorf("%q exit %d: %q %v", c.state, c.exit, line, merged)
		}
	}
}

func TestDeployRouteByDecision(t *testing.T) {
	x := routeNew(t)
	x.put(x.live, routeEntry("DP-7-1", "retro", "7"))
	args := []string{"retro", "7", "DP-7-1"}
	x.exit, x.answer = 1, "NOMATCH-NO-HEADING x"
	x.want("not released", 1, "not-released", DeployRoute, args, "ROUTE: HARD_BLOCK not released — DP-7-1 does not release ROUTE retro S7", "NOMATCH-NO-HEADING")
	if x.step() != deployStep {
		t.Fatalf("a refusal moved the snapshot to %s", x.step())
	}
	x.exit, x.answer = 0, routeMatch
	x.want("another route", 1, "not-released", DeployRoute, []string{"next", "7", "DP-7-1"})
	x.want("another sprint", 1, "not-released", DeployRoute, []string{"retro", "70", "DP-7-1"})
	before := x.get(x.live)
	x.want("released", 0, "routed", DeployRoute, args, "ROUTE: released by timed decision DP-7-1, shown", "RECORD: current_step_file: retro.md", "RECORD: last_completed_step_file: "+deployStep)
	if x.step() != "retro.md" || x.get(x.live) != before {
		t.Errorf("the snapshot stands at %s", x.step())
	}
	x.want("again", 0, "routed", DeployRoute, args)
	for name, args := range map[string][]string{
		"another place": {"deploy", "7", "DP-7-1"}, "no sprint": {"retro", "S7", "DP-7-1"}, "no release": {"retro", "7"},
		"no decision": {"retro", "7", "yes"}, "too many": {"retro", "7", "DP-7-1", "x"}, "a reply with no heading": {"retro", "7", "--operator-reply"},
		"a blank heading": {"retro", "7", "--operator-reply", "## "}, "a heading of two lines": {"retro", "7", "--operator-reply", "a\nb"},
	} {
		x.want(name, 2, "", DeployRoute, args, "--operator-reply <")
	}
}

func TestDeployRouteUnarmed(t *testing.T) {
	x := routeNew(t)
	x.put(x.live, routeEntry("DP-7-1", "retro", "7")+
		strings.Replace(routeEntry("DP-7-2", "next", "7", "**Irreversible act:** `gh pr merge 5`", "**Act performer:** lead"), "T03:00:00Z", "", 1))
	x.want("a decision for an act has no date", 1, "arm", DeployRoute, []string{"retro", "7", "DP-7-1"}, "ROUTE: HARD_BLOCK arm — ", "DP-7-2")
}

func TestDeployRouteByReply(t *testing.T) {
	x := routeNew(t)
	reply := func(h string) []string { return []string{"retro", "7", "--operator-reply", h} }
	x.put(x.live, "# Pending\n\n"+routeEntry("DP-7-1", "retro", "7")+routeEntry("DP-7-2", "next", "7"))
	x.want("no history", 1, "reply", DeployRoute, reply(routeReply), "holds no message headed: "+routeReply)
	early := "2030-01-02T01:00:00Z -- text"
	x.history(record.DecHistEntry{Heading: early, Body: "early"}, record.DecHistEntry{Heading: routeReply, Body: "go to the retro\nROUTE: HARD_BLOCK"})
	x.want("before the checkpoint", 1, "reply", DeployRoute, reply(early), "(2030-01-02T01:00:00Z) is not later than the checkpoint (2030-01-02T02:00:00Z)")
	if strings.Contains(x.get(x.live), "Operator reply") {
		t.Fatal("a refusal wrote the reply line")
	}
	x.want("answered", 0, "routed", DeployRoute, reply("## "+routeReply), "ROUTE: released by the operator's message "+routeReply+":\n  go to the retro\n  ROUTE: HARD_BLOCK\n")
	want := "**Operator reply:** " + routeReply
	got := x.get(x.live)
	entry := got[strings.Index(got, "## E-DP-7-1"):strings.Index(got, "## E-DP-7-2")]
	if strings.Count(got, want) != 1 || strings.Count(entry, want) != 1 || strings.Replace(got, want+"\n", "", 1) != "# Pending\n\n"+routeEntry("DP-7-1", "retro", "7")+routeEntry("DP-7-2", "next", "7") {
		t.Errorf("the file is\n%s", got)
	}
	x.want("again", 0, "routed", DeployRoute, reply(routeReply))
	if x.get(x.live) != got {
		t.Error("a second reply line")
	}
	if r := RetroRouted(x.w, "7"); r.Exit != 0 || r.Values["outcome"] != "answered" {
		t.Errorf("routed: %+v", r)
	}
	if err := os.Remove(filepath.Join(x.w.Root, deployCheckpointRel("7"))); err != nil {
		t.Fatal(err)
	}
	x.want("no checkpoint", 1, "checkpoint", DeployRoute, reply(routeReply), "is absent, so no reply to it exists")
	x.put(deployCheckpointRel("7"), "x\n")
	hist := retroStateRel(record.HistoryRequestsName)
	syncTestChmod(t, x.w, hist, 0)
	x.want("a history that cannot be read", 2, "reader", DeployRoute, reply(routeReply), "ROUTE: HARD_BLOCK reader — ")
	syncTestChmod(t, x.w, hist, 0o644)
}

// A decision whose filing time cannot be compared is not dated by an older file.
func TestDeployRouteFiled(t *testing.T) {
	x := routeOn(t, retroNewToChange(t, basetest.OnlyThisTest))
	x.history(record.DecHistEntry{Heading: routeReply, Body: "go"})
	x.commit("the checkpoint, long before")
	args := []string{"retro", "7", "--operator-reply", routeReply}
	entry := routeEntry("DP-7-1", "retro", "7")
	refused := func(label, text string, exit int, outcome string) {
		t.Helper()
		x.put(x.live, text)
		x.want(label, exit, outcome, DeployRoute, args)
		if x.step() != deployStep || x.get(x.live) != text {
			t.Errorf("%s: something was written", label)
		}
	}
	refused("a cut time", strings.Replace(entry, routeFiled, "2030-01-02T02:45:0Z", 1), 2, "")
	refused("a fraction of a second", strings.Replace(entry, routeFiled, "2030-01-02T02:00:00.500Z", 1), 2, "")
	refused("later than the reply, a heading below", strings.Replace(entry, routeFiled+" where to\n", "2030-01-02T02:45:00Z\n### Detail\n", 1), 1, "reply")
	for label, text := range routeSplit() {
		refused(label, text, 2, "")
	}
	x.put(x.live, entry)
	x.want("a readable time", 0, "routed", DeployRoute, args)
}

// The reply line is written and the snapshot is not: the answer says so, and the same command then finishes.
func TestDeployRoutePartial(t *testing.T) {
	x := routeNew(t)
	x.put(x.live, routeEntry("DP-7-1", "retro", "7"))
	x.history(record.DecHistEntry{Heading: routeReply, Body: "go"})
	args := []string{"retro", "7", "--operator-reply", routeReply}
	snap := retroStateRel(record.SnapshotName)
	was := x.get(snap)
	if err := os.Remove(filepath.Join(x.w.Root, snap)); err != nil {
		t.Fatal(err)
	}
	r, out := x.run(DeployRoute, args...)
	if r.Exit == 0 || r.Values["outcome"] != "refused" || !strings.Contains(out, "the reply line is recorded; run the same command again") {
		t.Fatalf("exit %d %v\n%s", r.Exit, r.Values, out)
	}
	x.put(snap, was)
	x.want("again", 0, "routed", DeployRoute, args)
	if n := strings.Count(x.get(x.live), "**Operator reply:**"); n != 1 || x.step() != "retro.md" {
		t.Errorf("%d reply lines, snapshot at %s", n, x.step())
	}
}

// With no routing entry a checkpoint is dated by the commit that added it, and with no commit by its file.
func TestDeployAsked(t *testing.T) {
	basetest.Beside(t)
	k := retroNewToChange(t, basetest.OnlyThisTest)
	cp := deployCheckpointRel("7")
	at := func(want string) {
		t.Helper()
		if got, err := deployAsked(retroWorld(k.w), deployRouting{}, "7"); got != want || err != nil {
			t.Errorf("asked %q %v, want %q", got, err, want)
		}
	}
	at("")
	k.put(cp, "one\n")
	abs := filepath.Join(k.w.Root, cp)
	if err := os.Chtimes(abs, basetest.Start, basetest.Start); err != nil {
		t.Fatal(err)
	}
	at("2030-01-02T03:04:05")
	run := k.w.Run
	k.w.Run = func(c base.Cmd) base.Out {
		c.Env = append(c.Env, "GIT_COMMITTER_DATE=2029-05-06T07:08:09+02:00")
		return run(c)
	}
	k.commit("add")
	k.put(cp, "two\n")
	k.w.Run = run
	k.commit("edit")
	at("2029-05-06T05:08:09")
}

func TestRetroRouted(t *testing.T) {
	x := routeNew(t)
	routed := func(label string, exit int, outcome string) {
		t.Helper()
		x.want(label, exit, outcome, func(w base.World, _ []string) base.Result { return RetroRouted(w, "7") }, nil)
	}
	routed("nothing filed", 0, "none")
	x.put(x.archive, routeEntry("DP-7-1", "retro", "7"))
	routed("released", 0, "released")
	x.exit, x.answer = 1, "NOMATCH-EARLY x"
	routed("open", 1, "open")
	x.put(x.live, routeEntry("DP-7-9", "retro", "7", "**Reversed:** by the operator"))
	routed("the live entry is reversed, the archived one open", 1, "open")
	reply := "**Operator reply:** ## " + routeReply
	x.put(x.archive, routeEntry("DP-7-1", "retro", "7", reply))
	routed("a reply the history does not hold", 1, "open")
	x.history(record.DecHistEntry{Heading: routeReply, Body: "go"})
	routed("answered", 0, "answered")
	for label, text := range map[string]string{
		"a blank after the reply": routeEntry("DP-7-1", "retro", "7", reply+" "),
		"a tab after the reply":   routeEntry("DP-7-1", "retro", "7", reply+"\t"),
		"a tab before the reply":  routeEntry("DP-7-1", "retro", "7", "**Operator reply:**\t"+routeReply),
		"line ends of two bytes":  strings.ReplaceAll(routeEntry("DP-7-1", "retro", "7", reply), "\n", "\r\n"),
		"a second reply, unknown": routeEntry("DP-7-1", "retro", "7", reply, reply+"x"),
	} {
		x.put(x.archive, text)
		routed(label, 1, "open")
	}
	x.put(x.archive, routeEntry("DP-7-1", "retro", "7", "**Operator reply:**   "+routeReply))
	routed("blanks before the reply", 0, "answered")
	x.put(x.archive, routeEntry("DP-7-1", "retro", "7", reply))
	x.put(retroStateRel(record.HistoryRequestsName), "## "+routeReply+"\nno body\n")
	routed("a reply that now reads malformed", 0, "answered")
	x.put(x.archive, strings.Replace(routeEntry("DP-7-1", "retro", "7", reply), routeFiled, "2030-01-02T02:45:00Z", 1))
	routed("a reply to an earlier checkpoint", 1, "open")
	hist := retroStateRel(record.HistoryRequestsName)
	syncTestChmod(t, x.w, hist, 0)
	routed("a history that cannot be read", 2, "reader")
	syncTestChmod(t, x.w, hist, 0o644)
	file := x.archive
	syncTestChmod(t, x.w, file, 0)
	routed("an archive that cannot be read", 2, "reader")
	syncTestChmod(t, x.w, file, 0o644)
}

func TestRetroMerge(t *testing.T) {
	x := routeNew(t)
	run, state, exit, calls := x.w.Run, "MERGED\n", 0, 0
	x.w.Run = func(c base.Cmd) base.Out {
		if c.Argv[0] != "gh" {
			return run(c)
		}
		switch got := strings.Join(c.Argv, " "); got {
		case "gh pr merge 12 --squash --delete-branch":
			calls++
			return base.Out{Exit: exit, Stdout: []byte("gh said\n")}
		case "gh pr view 12 --json state --jq .state":
			return base.Out{Stdout: []byte(state)}
		default:
			t.Errorf("ran %q", got)
			return base.Out{Exit: 1}
		}
	}
	args := []string{"12"}
	x.want("merged", 0, "merged", RetroMerge, args, "gh said\nMERGE: merged\n")
	exit = 1
	x.want("cleanup failed", 0, "merged", RetroMerge, args, "MERGE: merged — gh's local cleanup failed")
	state = "OPEN\n"
	x.want("not merged", 1, "failed", RetroMerge, args, "MERGE: HARD_BLOCK failed — OPEN")
	state = ""
	x.want("state unknown", 2, "failed", RetroMerge, args, "MERGE: HARD_BLOCK failed — state unreadable")
	state, exit, calls = "MERGED\n", 0, 0

	x.exit, x.answer = 1, "NOMATCH-EARLY x"
	held := func(label string, exit int, outcome string) {
		t.Helper()
		x.want(label, exit, outcome, RetroMerge, args, "MERGE: HARD_BLOCK "+outcome+" — ", "; nothing was merged")
		if calls != 0 {
			t.Fatalf("%s: merged", label)
		}
	}
	x.put(x.live, routeEntry("DP-7-1", "retro", "7"))
	held("open in the live file", 1, "checkpoint")
	for label, text := range routeSplit() {
		x.put(x.live, text)
		held(label, 1, "checkpoint")
	}
	snap := retroStateRel(record.SnapshotName)
	was := x.get(snap)
	x.put(snap, "# no sprint\n")
	held("no sprint named", 1, "sprint")
	x.put(snap, was+"\x00\n")
	held("a snapshot that is no text", 2, "sprint")
	x.put(snap, was)
	x.put(x.live, "# Pending\n")
	x.put(x.archive, routeEntry("DP-7-1", "retro", "7"))
	held("open in the archive", 1, "checkpoint")
	file := x.archive
	syncTestChmod(t, x.w, file, 0)
	held("the archive cannot be read", 2, "checkpoint")
	syncTestChmod(t, x.w, file, 0o644)
	x.put(x.archive, routeEntry("DP-70-1", "retro", "70"))
	x.want("another sprint's", 0, "merged", RetroMerge, args)
	x.exit, x.answer = 0, routeMatch
	x.put(x.archive, routeEntry("DP-7-1", "retro", "7"))
	x.want("released", 0, "merged", RetroMerge, args, "ROUTED: DP-7-1, released")
	x.want("no number", 2, "", RetroMerge, []string{"--admin"})
	x.want("none", 2, "", RetroMerge, nil)
}
