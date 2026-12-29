package extract

import (
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

func TestWhatTellsOfAGateLater(t *testing.T) {
	const later = "requirements-20300102T000500Z" // no call was running then
	row := func(sec int) record.GatelogMetric {
		return record.GatelogMetric{Gate: "requirements", TS: isoTime(at(sec))}
	}
	named := func(p *tape, sec int, nonce string) *tape { return p.run(sec, "grep "+nonce+" x", "", false) }
	hidden := func(sec int, command string) *tape { return (&tape{}).run(sec, command+" | grep x", "", false) }
	again := hidden(70, shut)
	again.lines = append(again.lines, hidden(90, shut).lines...)
	seen := hidden(70, shut).run(90, shut, passed, false)
	beside := hidden(59, arms)
	beside.lines = append(beside.lines, (&tape{}).use(59, "z", "Bash", obj{"command": arms}).result(60, "z", armed, false).lines...)
	for _, c := range []struct {
		name    string
		tape    *tape
		rows    []record.GatelogMetric
		want    []string
		unclear int
	}{
		{"opened: its nonce is named later", named(hidden(59, arms), 80, gateNonce), nil, []string{"60:open:requirements:requirements:" + gateNonce}, 0},
		{"opened: its nonce is in a later output", hidden(59, arms).run(80, "ls", gateNonce, false), nil, []string{"60:open:requirements:requirements:" + gateNonce}, 0},
		{"opened: the metrics have it", hidden(59, arms), []record.GatelogMetric{row(60)}, []string{"60:open:requirements:requirements:" + gateNonce}, 0},
		{"not opened: no nonce of its time", named(hidden(59, arms), 80, later), nil, nil, 0},
		{"not opened: the nonce is from before", named(hidden(59, arms), 80, "requirements-20300102T000050Z"), nil, nil, 0},
		{"opened by the call beside it", beside, nil, []string{"60:open:requirements:requirements:" + gateNonce}, 0},
		{"a program that names no gate", hidden(59, "scripts/ai-dlc/gate-checkpoint.sh --nonce "+gateNonce+" open"), nil, nil, 1},
		{"a nonce of another gate", named(hidden(59, arms), 80, "retro-20300102T000100Z"), nil, nil, 0},
		{"two nonces of its time", named(named(hidden(59, arms), 80, gateNonce), 90, "requirements-20300102T000059Z"), nil, nil, 1},
		{"a call that never ended", (&tape{}).use(59, "c", "Bash", obj{"command": arms}), nil, nil, 1},
		{"a call that never ended, and another doubt", (&tape{}).use(59, "c", "Bash", obj{"command": arms}).run(70, setA+" | grep x", "", false).run(80, "ls", gateNonce, false), nil, []string{"59:open:requirements:requirements:" + gateNonce}, 1},
		{"closed: the metrics have it", hidden(70, shut), []record.GatelogMetric{row(60)}, []string{"71:close:requirements:" + gateNonce}, 0},
		{"not closed: the metrics lack it", hidden(70, shut), []record.GatelogMetric{row(10)}, nil, 0},
		{"a close from before the metrics", hidden(70, shut), []record.GatelogMetric{row(100)}, nil, 1},
		{"a close without metrics", hidden(70, shut), nil, nil, 1},
		{"closed at the second try", again, []record.GatelogMetric{row(60)}, []string{"91:close:requirements:" + gateNonce}, 0},
		{"seen to close at the second try", seen, nil, []string{"91:close:requirements:" + gateNonce}, 0},
		{"another doubt", hidden(70, setA), []record.GatelogMetric{row(60)}, nil, 1},
	} {
		l := c.tape.run(9000, "ls", "", false).lead("s")
		before := len(l.Unclear)
		notes := settleGates([]*transcript{l}, nil, c.rows)
		same(t, c.name, deeds(l.Facts), c.want)
		same(t, c.name+": unclear", len(l.Unclear), c.unclear)
		same(t, c.name+": named", len(notes), before-c.unclear)
	}
	a, b := hidden(59, arms).lead("a"), (&tape{}).run(59, arms+" | grep y", "", false).lead("b")
	b.Unclear[0].T += 1000
	b.Nonces[gateNonce] = true
	settleGates([]*transcript{a, b}, nil, nil)
	same(t, "two calls that may have opened it", []int{len(a.Unclear), len(b.Unclear)}, []int{1, 1})
	c, d := named(hidden(59, arms), 80, gateNonce).lead("c"), hidden(59, arms).lead("d")
	cut := (&tape{}).use(59, "b59", "Bash", obj{"command": arms + " | grep x"}).lead("cut")
	notes := settleGates([]*transcript{c, d, cut}, nil, nil)
	same(t, "a call that three files hold, one cut in it", []int{len(notes), len(cut.Facts), len(cut.Unclear)}, []int{1, 0, 0})
	same(t, "a copy in another session's file", []int{len(c.Facts), len(d.Facts), len(c.Unclear), len(d.Unclear)}, []int{1, 1, 0, 0})
}

func TestACloseInACopyThatWasCut(t *testing.T) {
	rows := []record.GatelogMetric{{Gate: "requirements", TS: isoTime(at(60))}, {Gate: "retro", TS: isoTime(at(61))}}
	const two = shut + " | grep x; " + engine + " gate close --gate retro --nonce retro-20300102T000101Z | grep x"
	whole, cut := (&tape{}).run(70, two, "", false).lead("a"), (&tape{}).use(70, "b70", "Bash", obj{"command": two}).lead("b")
	notes := settleGates([]*transcript{cut, whole}, nil, rows)
	same(t, "each close is named once", len(notes), 2)
	same(t, "closed when the whole call ended", deeds(whole.Facts), []string{"71:close:requirements:" + gateNonce, "71:close:retro:retro-20300102T000101Z"})
	same(t, "nothing from the cut copy", []int{len(cut.Facts), len(cut.Unclear)}, []int{0, 0})
}

func TestAGateWhoseCallsShowNothing(t *testing.T) {
	k := newCorpus(t)
	hidden := func(ends bool) *tape {
		p := (&tape{}).human(0, "go").run(10, engine+" snapshot update --init requirements.md 12", "2 op(s) written to x", false).
			use(20, "t1", "Agent", obj{"subagent_type": "analyst"}).result(50, "t1", "done", false).
			run(59, arms+" | grep x", "", false).run(80, shut+" --step requirements.md | grep x", "", false).
			use(95, "q", "Bash", obj{"command": setA + " | grep x"})
		if ends {
			p.result(96, "q", "", false)
		}
		return p.say(97, "m2", "claude-opus-5-6", obj{"output_tokens": 1000000})
	}
	k.lead(t, "s1", hidden(true).human(130, "on"))
	k.lead(t, "s2", hidden(false).human(140, "a copy that was cut"))
	k.agent(t, "s1", "fork", "", "", hidden(true).human(140, "sum up").say(150, "f1", "claude-sonnet-5-6", obj{"output_tokens": 10}))
	same(t, "exit", k.run(t), 1)
	checks := k.file(t, "checks.txt")
	for want, n := range map[string]int{"1 gates closed in the transcripts (1 of them known from the gate metrics alone), 1 in the gate metrics": 1, "they agree": 1, "cannot be told": 1, "moved the pipeline": 0, "did a gate's opening; it did: a call names its nonce": 1, "did a gate's close; it did: the gate metrics hold that gate": 1} {
		if got := strings.Count(checks, want); got != n {
			t.Errorf("%q stands %d times, not %d:\n%s", want, got, n, checks)
		}
	}
}

func TestAGateThatOnlyTheMetricsClose(t *testing.T) {
	open := func(sec int, nonce string) fact { return fact{T: at(sec), Kind: factOpen, Nonce: nonce} }
	shut := func(source string) fact { return fact{T: at(50), Kind: factClose, Nonce: gateNonce, Source: source} }
	for _, c := range []struct {
		name  string
		facts []fact
	}{
		{"its opening was seen", []fact{open(10, gateNonce)}},
		{"another opened since", []fact{open(10, gateNonce), open(20, "retro-20300102T000020Z")}},
		{"its opening was not seen", nil},
	} {
		for source, want := range map[string]bool{byMetrics: true, "call": false} {
			line := buildTimeline(append(append([]fact(nil), c.facts...), shut(source)), nil)
			same(t, c.name+", by "+source, []any{line.gates[0].How, line.gates[0].ByMetrics}, []any{"closed", want})
		}
	}
}

func TestAGateWhoseNonceIsNotReadYet(t *testing.T) {
	for last, want := range map[int][]int{600: {0, 1}, 9000: {0, 0}} {
		l := (&tape{}).run(0, arms+" | grep x", "", false).run(last, "ls", "", false).lead("s")
		notes := settleGates([]*transcript{l}, nil, nil)
		same(t, "opened or not", []int{len(l.Facts), len(l.Unclear)}, want)
		same(t, "named when it is decided", len(notes), 1-want[1])
	}
}

func TestAGateThatOnlyAnAgentNames(t *testing.T) {
	l := (&tape{}).run(0, arms+" | grep x", "", false).lead("s")
	const n = "requirements-20300102T000001Z"
	settleGates([]*transcript{l}, map[string]bool{n: true}, nil)
	same(t, "opened", deeds(l.Facts), []string{"1:open:requirements:requirements:" + n})
}

func TestADecidedCallBesideOneThatIsNot(t *testing.T) {
	const other = engine + " gate close --gate design --nonce $N | grep x"
	l := (&tape{}).run(70, shut+" | grep x; "+other, "", false).lead("s")
	notes := settleGates([]*transcript{l}, nil, []record.GatelogMetric{{Gate: "requirements", TS: isoTime(at(60))}})
	same(t, "one closed, one not told", []int{len(l.Facts), len(l.Unclear), len(notes)}, []int{1, 1, 1})
}
