package state

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/checks"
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
	head          string // of the merged pull request, for a route to the next sprint
	rev, said     string // for a route to the next sprint: the squash commit, and evidence other than the route's own
}

func routeNew(t *testing.T) *routeKit {
	t.Helper()
	return routeOn(t, retroNew(t))
}

func routeOn(t *testing.T, k *retroKit) *routeKit {
	t.Helper()
	x := routeBare(t, k)
	basetest.Stub(t, record.DecSteeringVerb, func(_ base.World, args []string) base.Result {
		// The check finds a release only for what the decision's own text names.
		for i, a := range args {
			if a == "--binds-badged" && x.binds != "" && args[i+1] != x.binds {
				return base.Result{Exit: 1, Values: map[string]string{"answer": "NOMATCH-UNBOUND x"}}
			}
		}
		return base.Result{Exit: x.exit, Values: map[string]string{"answer": x.answer}}
	})
	return x
}

// routeBare is routeOn with the program's own steering check, so its test can run beside others.
func routeBare(t *testing.T, k *retroKit) *routeKit {
	t.Helper()
	x := routeWith(t, k)
	x.put(deployCheckpointRel("7"), "# Checkpoint\n")
	retroSnapshot(x.retroKit, deployStep, "7")
	return x
}

func routeWith(t *testing.T, k *retroKit) *routeKit {
	t.Helper()
	x := &routeKit{retroKit: k, answer: routeMatch, binds: "ROUTE retro S7"}
	rel := func(p string) string { return strings.TrimPrefix(p, x.w.Root+"/") }
	paths := record.DecPendingPaths(x.w)
	x.live, x.archive = rel(paths[0]), rel(paths[1])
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

// With no routing entry a checkpoint is dated by the commit that added it, by when that was written and not by when it was carried,
// and with no commit by its file.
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
		c.Env = append(c.Env, "GIT_AUTHOR_DATE=2029-05-06T07:08:09+02:00", "GIT_COMMITTER_DATE=2031-01-01T00:00:00Z")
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

// nextMade is a project of a plan of two sprints, with the two schemas a route to the next sprint reads. Sprint 7 was merged from the branch `sprint`, which
// HEAD is and which holds the merge record; its stories are done and the sprint is still open. The trunk has two commits past
// the base, each of which can be the squash. Several tests begin from it.
var nextMade = retroPrepare(nextBuild)

func nextBuild(x *retroMaking) {
	x.schema("sprint-status.json")
	x.schema("audit-anchors.json")
	x.put(nextView("implementation"), nextOpen)
	x.put(nextView("planning"), nextOpen)
	x.put("docs/escalations/pending.md", "# Pending\n")
	x.commit("base")
	x.git("checkout", "-q", "-b", "sprint")
	x.put("work", "1\n")
	x.put(retroStateRel("specs", "s7", "one", "SPEC.md"), "the spec\n")
	x.put(retroStateRel("specs", "s7", "one", ".memlog.md"), "the log\n")
	x.put(retroStateRel(retroPlanning, "s7", "architecture-spine", "ARCHITECTURE-SPINE.md"), "the spine\n")
	x.put(retroStateRel(retroPlanning, "s7", "architecture-spine-lint.json"), "{}\n")
	x.put(retroStateRel(retroPlanning, "s7", "locked-requirements.md"), "- R1\n- R2\n")
	x.put(nextLocked, "- R2\n")
	x.commit("work")
	x.git("checkout", "-q", "main")
	x.git("merge", "-q", "--squash", "sprint")
	x.git("commit", "-q", "-m", "squash")
	x.put("trunk", "1\n")
	x.commit("trunk")
	x.remote()
	x.git("checkout", "-q", "sprint")
	sha := func(rev string) string {
		return strings.TrimSpace(string(base.Git(x.w, x.w.Root, "rev-parse", rev).Stdout))
	}
	if x.err == nil {
		x.verb("recorded", DeployRecordMerge, "7", "12", sha("sprint"), sha("main~1"))
	}
}

// nextReady is nextBuild with what routeBare and nextBeside add to it, so that a route by the reply can follow.
func nextReady(x *retroMaking) {
	nextBuild(x)
	x.put(deployCheckpointRel("7"), "# Checkpoint\n")
	x.put(retroStateRel(record.HistoryRequestsName), routeHistory(record.DecHistEntry{Heading: nextLater, Body: "go"}))
	x.verb("", record.SnapshotUpdate, "--init", deployStep, "7")
}

// nextStopped is a route that could not write the snapshot: the branch is cut, and the sprint branch has nothing left to commit.
var nextStopped = retroPrepare(func(x *retroMaking) {
	nextReady(x)
	at := deployCandidate(x.w)
	x.put(at+"/x", "")
	if x.err == nil {
		if r := DeployRoute(x.w, nextReply); r.Exit != 2 || r.Values["outcome"] != "refused" {
			x.err = fmt.Errorf("the route: exit %d %s", r.Exit, r.Values["outcome"])
		}
	}
	x.err = errors.Join(x.err, os.RemoveAll(filepath.Join(x.w.Root, at)))
})

// nextMoved is a finished route over a trunk that has moved since the merge.
var nextMoved = retroPrepare(func(x *retroMaking) {
	nextReady(x)
	x.git("checkout", "-q", "--detach", "origin/main")
	x.put(retroStateRel("log"), "trunk\n")
	x.commitOnly(retroStateRel("log"))
	x.git("push", "-q", "origin", "HEAD:main")
	x.git("checkout", "-q", "sprint")
	x.verb("routed", DeployRoute, nextReply...)
})

func (x *retroMaking) commitOnly(rel string) {
	x.git("add", rel)
	x.git("commit", "-q", "-m", "more trunk")
}

// nextAt is a copy of a state that nextReady is under; squash and head are where the merge's two commits stand in it.
func nextAt(t *testing.T, made *basetest.Prepared, squash, head string, why ...basetest.WhyChange) *routeKit {
	t.Helper()
	x := routeWith(t, retroFrom(t, made, why))
	x.rev = squash
	x.rev, x.head = x.squash(), x.git("rev-parse", head)
	return x
}

func deployCandidate(w base.World) string {
	return retroStateRel(".pipeline-snapshot.md.candidate.") + strconv.Itoa(w.Pid)
}

const (
	nextLocked = "_bmad-output/planning-artifacts/s8/locked-requirements.md"
	nextBranch = "ai-dlc/sprint-8"
)

const nextOpen = "sprint: 7\nname: seven\nstatus: in_progress\nstories:\n  story-7-1:\n    status: done\n    deferred_acs: []\n"

func nextView(view string) string { return retroStateRel(view+"-artifacts", "sprint-status.yaml") }
func nextFreeze(view string) string {
	return retroStateRel(view+"-artifacts", "s7", "sprint-status.yaml")
}

var nextArgs = []string{"next", "7", "DP-7-2"}

// nextLater is the heading of a reply that is later than any clock: a checkpoint with no routing decision is dated by its file.
const nextLater = "9999-01-01T00:00:00Z -- text"

var nextReply = []string{"next", "7", "--operator-reply", nextLater}

// nextNew is a copy of nextMade at its deploy validation, with a released decision that routes sprint 7
// to the next one. The squash is the first of the two commits, until a test says rev. A test that changes it with git says why.
func nextNew(t *testing.T, why ...basetest.WhyChange) *routeKit {
	t.Helper()
	x := routeOn(t, retroFrom(t, nextMade, why))
	x.binds, x.rev, x.head = "ROUTE next S7", "origin/main~1", x.git("rev-parse", "sprint~1")
	x.put(x.live, routeEntry("DP-7-2", "next", "7"))
	return x
}

// nextBeside is the project of nextNew, released by the operator's reply and not by a decision: nothing in it is the whole
// process's own, so its test can run beside others. The commands are those of nextReply.
func nextBeside(t *testing.T, why ...basetest.WhyChange) *routeKit {
	t.Helper()
	x := routeBare(t, retroFrom(t, nextMade, why))
	x.rev, x.head = "origin/main~1", x.git("rev-parse", "sprint~1")
	x.put(x.live, "# Pending\n")
	x.history(record.DecHistEntry{Heading: nextLater, Body: "go"})
	return x
}

func (x *routeKit) squash() string { x.t.Helper(); return x.git("rev-parse", x.rev) }
func (x *routeKit) record() string {
	x.t.Helper()
	return "12 " + x.head + " " + x.squash() + "\n"
}
func (x *routeKit) evidence() string {
	x.t.Helper()
	if x.said != "" {
		return x.said
	}
	return "PR #12, squash " + x.squash() + "; routed to sprint 8"
}

// must runs a verb that has to pass, to bring the project into a state.
func (x *routeKit) must(run func(base.World, []string) base.Result, args ...string) {
	x.t.Helper()
	w := retroWorld(x.w)
	w.Cwd = w.Root
	if r := retroCall(w, run, args...); r.Exit != 0 {
		x.t.Fatalf("%q: exit %d %s%s", args, r.Exit, r.Printed, r.PrintedErr)
	}
}

func (x *routeKit) closeSeven() {
	x.t.Helper()
	x.must(record.SprintClose, "--sprint", "7", "--evidence", x.evidence())
}

func (x *routeKit) anchorSeven() {
	x.t.Helper()
	x.put(retroAnchorsRel(), string(retroCall(x.w, checks.CloseAuditRender).Printed))
	x.must(checks.CloseAuditClose, retroAnchorsRel(), "7", "phased", x.squash())
}

// files is every file of the project outside .git, with its bytes.
func (x *routeKit) files() map[string]string {
	x.t.Helper()
	all := map[string]string{}
	err := filepath.WalkDir(x.w.Root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() && d.Name() == ".git" {
			if err == nil {
				err = filepath.SkipDir
			}
			return err
		}
		if d.IsDir() {
			return nil
		}
		data, err := os.ReadFile(p)
		all[strings.TrimPrefix(p, x.w.Root+"/")] = string(data)
		return err
	})
	if err != nil {
		x.t.Fatal(err)
	}
	return all
}

func (x *routeKit) same(label string, was map[string]string) {
	x.t.Helper()
	now := x.files()
	for name := range was {
		if now[name] != was[name] {
			x.t.Errorf("%s: %s changed or went away", label, name)
		}
	}
	for name := range now {
		if _, ok := was[name]; !ok {
			x.t.Errorf("%s: %s is new", label, name)
		}
	}
}

func (x *routeKit) stands(label, sprint, step string) {
	x.t.Helper()
	got, _ := record.SnapshotSprintID(record.SnapshotParse([]byte(x.get(retroStateRel(record.SnapshotName)))))
	if got != sprint || x.step() != step {
		x.t.Errorf("%s: the snapshot stands at sprint %s, %s; want sprint %s, %s", label, got, x.step(), sprint, step)
	}
}

// routed fails unless sprint 7 is closed, frozen and anchored, and the views and the snapshot hold sprint 8.
func (x *routeKit) routed(label string) {
	x.t.Helper()
	x.stands(label, "8", "stories-test-strategy.md")
	if at := x.git("symbolic-ref", "--short", "HEAD"); at != nextBranch {
		x.t.Errorf("%s: HEAD is %s", label, at)
	}
	for _, view := range record.SprintViews {
		f, found, err := record.SprintRead(x.w, x.w.Root, view)
		if err != nil || !found || f.Sprint != 8 || f.Status != "in_progress" || f.StoriesState != record.SprintEmpty {
			x.t.Errorf("%s: the %s view: found %v, %v\n%s", label, view, found, err, f.Text)
		}
		froze := x.get(nextFreeze(view))
		if froze != nextClosed(x.evidence()) {
			x.t.Errorf("%s: the freeze of the %s view is\n%s", label, view, froze)
		}
	}
	anchors := x.get(retroAnchorsRel())
	if strings.Count(anchors, "close_reason: phased") != 1+strings.Count(string(retroCall(x.w, checks.CloseAuditRender).Printed), "close_reason: phased") || strings.Count(anchors, x.squash()) != 1 {
		x.t.Errorf("%s: the anchors file is\n%s", label, anchors)
	}
	x.must(checks.CloseAuditAnchors, retroAnchorsRel())
}

// nextClosed is nextOpen after its close.
func nextClosed(evidence string) string {
	return strings.Replace(nextOpen, "status: in_progress", "status: done", 1) + "sprint_7_housekeeping:\n  envelope_status: done\n  closure_evidence: \"" + evidence + "\"\n"
}

func TestDeployRouteNext(t *testing.T) {
	x := nextNew(t)
	x.want("routed", 0, "routed", DeployRoute, nextArgs, "RECORD: sprint_id: 8\n", "RECORD: branch: "+nextBranch+"\n", "RECORD: current_step_file: stories-test-strategy.md\n", "RECORD: last_completed_step_file: "+deployStep)
	x.routed("whole")
	was := x.files()
	x.want("again", 0, "already", DeployRoute, nextArgs, "ROUTE: sprint 7 is already routed")
	x.same("again", was)
	// A late rerun does not take the position back.
	x.must(record.SnapshotUpdate, "--set", deployStepKey, "sprint-review.md", deployPosition)
	was = x.files()
	x.want("late", 0, "already", DeployRoute, nextArgs)
	x.same("late", was)
}

// From every state a stop leaves, the same command comes to the same end.
func TestDeployRouteNextGoesOn(t *testing.T) {
	envelope := "sprint: 8\nstatus: in_progress\nstories:\n  # populated at stories-test-strategy. A MAPPING keyed by story id\n  # (story-8-<M>:), never a list: a list form matches no reader.\n"
	for name, state := range map[string]func(x *routeKit){
		"closed":          func(x *routeKit) { x.closeSeven() },
		"one view closed": func(x *routeKit) { x.closeSeven(); x.put(nextView("planning"), nextOpen) },
		"done, no close block": func(x *routeKit) {
			x.put(nextView("implementation"), strings.Replace(nextOpen, "in_progress", "done", 1))
		},
		"a header, no entry": func(x *routeKit) {
			x.closeSeven()
			x.put(retroAnchorsRel(), string(retroCall(x.w, checks.CloseAuditRender).Printed))
		},
		"closed and anchored": func(x *routeKit) { x.closeSeven(); x.anchorSeven() },
		"the older list, after its close": func(x *routeKit) {
			x.must(record.SnapshotUpdate, "--set", deployStepKey, "implementation.md", deployPosition)
			x.must(record.SprintClose, "--sprint", "7", "--evidence", "by hand")
		},
		"the older list, after its anchor": func(x *routeKit) {
			x.must(record.SnapshotUpdate, "--set", deployStepKey, "implementation.md", deployPosition)
			x.must(record.SprintClose, "--sprint", "7", "--evidence", "by hand")
			x.anchorSeven()
		},
		"the older list, after its roll": func(x *routeKit) {
			x.must(record.SnapshotUpdate, "--set", deployStepKey, "implementation.md", deployPosition)
			x.said = "by hand" // frozen, so it stays
			x.closeSeven()
			x.anchorSeven()
			x.must(record.SprintRoll, "--sprint", "8")
		},
		"one view rolled": func(x *routeKit) {
			x.closeSeven()
			x.anchorSeven()
			closed := x.get(nextView("planning"))
			x.must(record.SprintRoll, "--sprint", "8")
			x.put(nextView("planning"), closed)
		},
		"both views rolled": func(x *routeKit) { x.closeSeven(); x.anchorSeven(); x.must(record.SprintRoll, "--sprint", "8") },
		"a view frozen and none rolled": func(x *routeKit) {
			x.closeSeven()
			x.anchorSeven()
			x.put(nextFreeze("planning"), x.get(nextView("planning")))
		},
		"the step written before the sprint": func(x *routeKit) {
			x.must(record.SnapshotUpdate, "--set", deployStepKey, "implementation.md", deployPosition)
		},
	} {
		t.Run(name, func(t *testing.T) {
			basetest.Beside(t)
			x := nextBeside(t)
			state(x)
			x.want(name, 0, "routed", DeployRoute, nextReply)
			x.routed(name)
			if x.get(nextView("implementation")) != envelope || x.get(nextView("planning")) != envelope {
				t.Errorf("%s: a view is not the new sprint's envelope", name)
			}
		})
	}
}

// A project with one view gets no second one, and an entry of the sprint with no reason is gone past.
func TestDeployRouteNextOneView(t *testing.T) {
	x := nextNew(t)
	if err := os.Remove(filepath.Join(x.w.Root, nextView("planning"))); err != nil {
		t.Fatal(err)
	}
	x.must(RetroAnchor, "7")
	anchors := x.get(retroAnchorsRel())
	x.want("routed", 0, "routed", DeployRoute, nextArgs)
	x.stands("routed", "8", "stories-test-strategy.md")
	if x.get(nextFreeze("implementation")) != nextClosed(x.evidence()) || x.there(nextView("planning")) || x.get(retroAnchorsRel()) != anchors {
		t.Errorf("the freeze is\n%s\nthe anchors file is\n%s", x.get(nextFreeze("implementation")), x.get(retroAnchorsRel()))
	}
}

// A criterion deferred after the close is refused, by a decision and by a reply, and the same command goes on once it is cleared.
func TestDeployRouteNextDeferredLate(t *testing.T) {
	x := nextNew(t)
	x.history(record.DecHistEntry{Heading: routeReply, Body: "go"})
	x.closeSeven()
	closed := x.get(nextView("planning"))
	x.put(nextView("planning"), strings.Replace(closed, "[]", "[AC2]", 1))
	was := x.files()
	x.want("by the decision", 1, "close", DeployRoute, nextArgs, "AC2", "ROUTE: HARD_BLOCK close \u2014 ")
	x.same("by the decision", was)
	args := []string{"next", "7", "--operator-reply", routeReply}
	x.want("by the reply", 1, "close", DeployRoute, args, "AC2", "ROUTE: HARD_BLOCK close \u2014 ")
	// The reply is recorded before the close is asked, and nothing else is written.
	if now := x.get(x.live); now != was[x.live] && strings.Contains(now, "**Operator reply:** "+routeReply) {
		was[x.live] = now
	} else {
		t.Errorf("the reply is not recorded:\n%s", now)
	}
	x.same("by the reply", was)
	x.put(nextView("planning"), closed)
	x.want("cleared", 0, "routed", DeployRoute, args)
	x.routed("cleared")
}

// A stop at each write leaves the snapshot where it was, says which part refused, and is gone past by the same command.
func TestDeployRouteNextStops(t *testing.T) {
	inUse := retroStateRel(".pipeline-snapshot.md.candidate.")
	for _, c := range []struct {
		name        string
		exit        int
		word        string
		spoil, mend func(x *routeKit)
	}{
		{"the close", 1, "close",
			func(x *routeKit) { x.put(nextView("planning"), strings.Replace(nextOpen, "[]", "[AC2]", 1)) },
			func(x *routeKit) { x.put(nextView("planning"), nextOpen) }},
		{"the anchor", 2, "anchor",
			func(x *routeKit) {
				x.put(retroAnchorsRel(), string(retroCall(x.w, checks.CloseAuditRender).Printed))
				syncTestChmod(t, x.w, retroAnchorsRel(), 0o444)
			},
			func(x *routeKit) { syncTestChmod(t, x.w, retroAnchorsRel(), 0o644) }},
		{"the roll", 1, "roll",
			func(x *routeKit) { x.put(nextFreeze("planning"), "sprint: 7\nstatus: done\n") },
			func(x *routeKit) {
				if err := os.Remove(filepath.Join(x.w.Root, nextFreeze("planning"))); err != nil {
					t.Fatal(err)
				}
			}},
		{"the second view", 2, "roll",
			func(x *routeKit) {
				x.closeSeven()
				x.put(retroStateRel(retroPlanning, "s7", "keep"), "")
				syncTestChmod(t, x.w, retroStateRel(retroPlanning), 0o555)
			},
			func(x *routeKit) {
				if got := x.get(nextView("implementation")); !strings.HasPrefix(got, "sprint: 8\n") {
					t.Errorf("the first view is not rolled:\n%s", got)
				}
				syncTestChmod(t, x.w, retroStateRel(retroPlanning), 0o755)
			}},
		{"the snapshot", 2, "refused",
			func(x *routeKit) { x.put(inUse+strconv.Itoa(x.w.Pid)+"/x", "") },
			func(x *routeKit) {
				if err := os.RemoveAll(filepath.Join(x.w.Root, inUse+strconv.Itoa(x.w.Pid))); err != nil {
					t.Fatal(err)
				}
			}},
	} {
		x := nextNew(t)
		c.spoil(x)
		was := x.files()
		x.want(c.name, c.exit, c.word, DeployRoute, nextArgs, "ROUTE: HARD_BLOCK "+c.word+" \u2014 ", "run the same command again")
		if c.word == "close" { // the first write, refused
			x.same(c.name, was)
		}
		x.stands(c.name, "7", deployStep)
		c.mend(x)
		x.want(c.name+", again", 0, "routed", DeployRoute, nextArgs)
		x.routed(c.name)
	}
}

// What can be refused before the first write is, and nothing is written then, the reply line of the decision included.
func TestDeployRouteNextRefuses(t *testing.T) {
	x := nextNew(t)
	x.history(record.DecHistEntry{Heading: routeReply, Body: "go"})
	snap, merge := retroStateRel(record.SnapshotName), deployMergeRel("7")
	seven, eight := x.get(snap), strings.Replace(nextOpen, "sprint: 7", "sprint: 8", 1)
	at := func(n string) string { return strings.Replace(seven, "sprint_id: 7", "sprint_id: "+n, 1) }
	phased := func(sha string) string { return "- sprint: 7\n  sha: " + sha + "\n  close_reason: phased\n" }
	other := x.git("rev-parse", "HEAD")
	if at("9") == seven {
		t.Fatalf("no sprint_id in\n%s", seven)
	}
	for _, c := range []struct {
		name string
		exit int
		word string
		put  map[string]string // "" takes the file away
		says string
	}{
		{"no merge record", 1, "merge", map[string]string{merge: ""}, "`scripts/ai-dlc/go/ai-dlc deploy record-merge 7 <pr-number> <pr-head> <squash>`"},
		{"a merge record of two fields", 1, "merge", map[string]string{merge: "12 " + x.squash() + "\n"}, "`scripts/ai-dlc/go/ai-dlc deploy record-merge 7 <pr-number> <pr-head> <squash>`"},
		{"a merge record of two lines", 1, "merge", map[string]string{merge: x.record() + x.record()}, ""},
		{"a merge record with no number", 1, "merge", map[string]string{merge: "x" + x.record()}, ""},
		{"a squash that is no commit here", 1, "merge", map[string]string{merge: strings.Replace(x.record(), x.squash(), strings.Repeat("b", 40), 1)}, strings.Repeat("b", 40)},
		{"anchored at another commit", 1, "anchor", map[string]string{retroAnchorsRel(): phased(other)}, "`scripts/ai-dlc/go/ai-dlc deploy unroute 7`"},
		{"anchored at no commit", 1, "anchor", map[string]string{retroAnchorsRel(): phased("")}, "is anchored at \"\""},
		{"a merge record that is no text", 2, "", map[string]string{merge: "\x00" + x.record()}, ""},
		{"a view at another sprint", 1, "sprint", map[string]string{nextView("planning"): strings.Replace(nextOpen, "sprint: 7", "sprint: 9", 1)}, "the planning view holds sprint 9"},
		{"a view with no sprint", 1, "sprint", map[string]string{nextView("planning"): "status: done\n"}, "the planning view carries no sprint"},
		{"no view", 1, "sprint", map[string]string{nextView("planning"): "", nextView("implementation"): ""}, "no status view"},
		{"the snapshot at another sprint", 1, "sprint", map[string]string{snap: at("9")}, "\"9\""},
		{"the snapshot names none", 1, "sprint", map[string]string{snap: at("x")}, "\"\""},
		{"the snapshot ahead of a view", 1, "sprint", map[string]string{snap: at("8"), nextView("implementation"): eight}, "still holds sprint 7"},
		{"an anchors file that is no text", 2, "", map[string]string{retroAnchorsRel(): "\xff\n"}, ""},
	} {
		kept := x.files()
		for rel, text := range c.put {
			if text != "" {
				x.put(rel, text)
			} else if err := os.Remove(filepath.Join(x.w.Root, rel)); err != nil {
				t.Fatal(err)
			}
		}
		was := x.files()
		for how, args := range map[string][]string{"by the decision": nextArgs, "by a reply": {"next", "7", "--operator-reply", routeReply}} {
			x.want(c.name+", "+how, c.exit, c.word, DeployRoute, args, c.says)
			x.same(c.name+", "+how, was)
		}
		for rel := range was {
			if _, ok := kept[rel]; !ok {
				os.Remove(filepath.Join(x.w.Root, rel))
			}
		}
		for rel, text := range kept {
			if was[rel] != text {
				x.put(rel, text)
			}
		}
	}
	// The control: the same project, with nothing taken away, is routed by the reply.
	x.want("the reply", 0, "routed", DeployRoute, []string{"next", "7", "--operator-reply", routeReply})
	x.stands("the reply", "8", "stories-test-strategy.md")
	if !strings.Contains(x.get(x.live), "**Operator reply:** "+routeReply) || x.get(nextFreeze("planning")) != nextClosed(x.evidence()) {
		t.Error("the reply is not recorded")
	}
}

func TestDeployNextDecide(t *testing.T) {
	basetest.Beside(t)
	view := func(n int, status string) deployView {
		return deployView{"a", record.SprintFile{HasSprint: true, Sprint: n, Status: status}}
	}
	for _, c := range []struct {
		name, sprint string
		views        []deployView
		want         deployNextPlan
		refused      bool
	}{
		{"open", "7", []deployView{view(7, "in_progress")}, deployNextPlan{close: true, roll: true}, false},
		{"closed", "7", []deployView{view(7, "done"), view(7, "done")}, deployNextPlan{close: true, roll: true}, false},
		{"one rolled", "7", []deployView{view(8, "in_progress"), view(7, "done")}, deployNextPlan{roll: true}, false},
		{"the other rolled", "7", []deployView{view(7, "done"), view(8, "in_progress")}, deployNextPlan{roll: true}, false},
		{"both rolled", "7", []deployView{view(8, "in_progress"), view(8, "in_progress")}, deployNextPlan{}, false},
		{"routed", "8", []deployView{view(8, "in_progress")}, deployNextPlan{already: true}, false},
		{"the snapshot with a leading zero", "07", []deployView{view(7, "done")}, deployNextPlan{}, true},
		{"one further", "8", []deployView{view(9, "in_progress")}, deployNextPlan{}, true},
	} {
		got, why := deployNextDecide("7", c.sprint, c.views)
		if (why != "") != c.refused || !c.refused && got != c.want {
			t.Errorf("%s: %+v %q", c.name, got, why)
		}
	}
	entry := func(v string) []record.CloseAnchorsEntry {
		return []record.CloseAnchorsEntry{{Fields: map[string]string{"sprint": "6"}}, {Fields: map[string]string{"sprint": v}}}
	}
	for v, want := range map[string]bool{"7": true, "007": true, "70": false, "17": false, "": false, "7x": false} {
		if got := deployAnchorOf(entry(v), "7").found; got != want {
			t.Errorf("an entry of sprint %q: %v", v, got)
		}
	}
	full := strings.Repeat("ab", 20)
	for sha, want := range map[string]bool{full: true, full[:7]: true, strings.ToUpper(full): true, full + "ab": true, "": false, "b" + full[1:]: false, "PENDING": false} {
		if got := deploySameCommit(sha, full); got != want {
			t.Errorf("%q: %v", sha, got)
		}
	}
}

// A copy of a later message's heading over another body, listed out of a damaged entry, never joins the real words.
// Two messages of one second with no damaged entry before the later one are both read.
func TestDeployReplyCopyAfterDamaged(t *testing.T) {
	message := func(heading, body string, malformed bool) record.DecHistEntry {
		return record.DecHistEntry{Heading: heading, Lines: []record.DecHistLine{{Text: body}}, Malformed: malformed}
	}
	damaged := message("other", "cut", true)
	for _, c := range []struct {
		name    string
		entries []record.DecHistEntry
		want    deployReplyState
		lines   string
	}{
		{"a copy after a damaged entry", []record.DecHistEntry{damaged, message("a", "yes", false), message("a", "no", false)}, deployReplyMalformed, ""},
		{"a damaged entry between the two", []record.DecHistEntry{message("a", "yes", false), damaged, message("a", "no", false)}, deployReplyMalformed, ""},
		{"two of one second, nothing damaged", []record.DecHistEntry{message("a", "yes", false), message("a", "no", false), damaged}, deployReplyOwn, "yes\nno"},
		{"the same body twice after a damaged entry", []record.DecHistEntry{damaged, message("a", "yes", false), message("a", "yes", false)}, deployReplyOwn, "yes\nyes"},
		{"one message after a damaged entry", []record.DecHistEntry{damaged, message("a", "yes", false)}, deployReplyOwn, "yes"},
	} {
		lines, state := deployReplyRead(c.entries, "a")
		if state != c.want || strings.Join(lines, "\n") != c.lines {
			t.Errorf("%s: %v %q", c.name, state, lines)
		}
	}
}
