package extract

import (
	"slices"
	"testing"

	"ai-dlc/internal/record"
)

func TestTheStepInForce(t *testing.T) {
	p := (&tape{}).
		run(0, engine+" snapshot update --init requirements.md 12", "2 op(s) written to x", false).
		run(10, engine+" gate arms --gate requirements --step requirements.md", "GATE-RUN requirements arms PASS nonce=requirements-20300102T000010Z", false).
		run(20, engine+" gate arms --gate requirements --step requirements.md", "GATE-RUN requirements arms PASS nonce=requirements-20300102T000020Z", false).
		run(30, engine+" gate close --gate requirements --nonce requirements-20300102T000010Z --step requirements.md", "", false).
		run(40, engine+" gate close --gate requirements --nonce requirements-20300102T000020Z --step requirements.md", "", false).
		run(50, engine+" snapshot update --set current_step_file architecture.md", "1 op(s) written to x", false).
		run(60, engine+" gate arms --gate architecture --step architecture.md", "GATE-RUN architecture arms PASS nonce=architecture-20300102T000060Z", false).
		run(70, engine+" snapshot update --set current_step_file test-strategy.md", "1 op(s) written to x", false)
	facts := p.lead("s").Facts
	l := buildTimeline(facts, nil)
	var got []string
	for _, sec := range []int{0, 1, 9, 10, 25, 35, 41, 51, 60, 71} {
		m := l.at(at(sec))
		got = append(got, itoa(sec)+m.Step+"/"+m.Gate)
	}
	same(t, "positions", got, []string{"0/", "1requirements/", "9requirements/", "10requirements/requirements", "25requirements/requirements", "35requirements/requirements",
		"41requirements/", "51architecture/", "60architecture/architecture", "71test-strategy/"})
	got = nil
	for _, g := range l.gates {
		got = append(got, g.Nonce[len(g.Nonce)-3:]+" "+g.How)
	}
	same(t, "gates", got, []string{"10Z closed", "20Z closed", "60Z left open"})
}

func TestHowAGateEnds(t *testing.T) {
	const a, b = "a-20300102T000001Z", "b-20300102T000002Z"
	step := func(sec int, name string) fact { return fact{T: at(sec), Kind: factStep, Step: name} }
	open := func(sec int, nonce, step string) fact {
		return fact{T: at(sec + 1), Began: at(sec), Kind: factOpen, Nonce: nonce, Step: step}
	}
	show := func(facts []fact, rows []stepRow) (out []string) {
		l := buildTimeline(facts, rows)
		for _, g := range l.gates {
			out = append(out, g.Step+" "+g.How+" "+itoa(int((g.End-g.Open)/1000)))
		}
		return append(out, l.at(at(100)).Step+"/"+l.at(at(100)).Gate)
	}
	same(t, "replaced", show([]fact{step(0, "x"), open(1, a, ""), open(5, b, ""), {T: at(9), Kind: factClose, Nonce: b}}, nil), []string{"x replaced 4", "x closed 4", "x/"})
	same(t, "given up", show([]fact{step(0, "x"), open(1, a, ""), {T: at(9), Kind: factDropGate, Nonce: a}}, nil), []string{"x given up 8", "x/"})
	same(t, "another gate given up", show([]fact{step(0, "x"), open(1, a, ""), {T: at(9), Kind: factDropGate, Nonce: b}}, nil)[1:], []string{"x/x"})
	same(t, "no step known", show([]fact{open(1, a, "")}, nil)[1:], []string{"/unknown"})
	same(t, "the close writes its step", show([]fact{step(0, "x"), {T: at(9), Kind: factClose, Nonce: a, Step: "y"}}, nil), []string{"y closed 0", "y/"})
	same(t, "the record does, once it has begun", show([]fact{step(0, "x"), {T: at(9), Kind: factClose, Nonce: a, Step: "y"}}, []stepRow{{T: at(5), To: "z"}}), []string{"y closed 0", "z/"})
}

func TestTheRowsOfTheRecord(t *testing.T) {
	rows, unread := stepRowsOf([]record.StepChange{{Time: "2030-01-02T00:00:20Z", Sprint: "12", From: "a.md", To: record.StepChangeNone},
		{Time: "soon", Sprint: "12", From: "a.md", To: "b.md"}, {Time: "2030-01-02T00:00:10Z", Sprint: record.StepChangeNone, From: record.StepChangeNone, To: "a.md"}})
	same(t, "rows", rows, []stepRow{{at(10), 0, "", "a"}, {at(20), 12, "a", ""}})
	same(t, "no time", unread, 1)
	same(t, "a row that names no step", gaps(rows, sprint{From: t0, To: at(100)}), 1)
	same(t, "its time", buildTimeline(nil, rows).at(at(30)).Step, "a")
}

// A sprint that begins under the old programs, goes on under the Go program and then has a step record: each time is
// read from what there was.
func TestTheRecordRulesFromItsFirstRow(t *testing.T) {
	p := (&tape{}).
		run(0, "bash scripts/ai-dlc/snapshot-update.sh --init requirements.md 12", "2 op(s) written to x", false).
		run(100, engine+" snapshot update --set current_step_file architecture.md", "1 op(s) written to x", false).
		run(2000, engine+" snapshot update --set current_step_file test-strategy.md", "1 op(s) written to x", false).
		run(3000, engine+" snapshot update --set current_step_file implementation.md", "1 op(s) written to x", false).
		run(4000, engine+" snapshot update --set current_step_file implementation.md", "1 op(s) written to x", false)
	facts := p.lead("s").Facts
	rows := []stepRow{{T: at(2000), Sprint: 12, From: "architecture", To: "test-strategy"}, {T: at(3000), Sprint: 12, From: "test-strategy", To: "implementation"}, {T: at(5000), Sprint: 12, From: "implementation", To: "retro"}}
	l := buildTimeline(facts, rows)
	var got []string
	for _, r := range l.steps {
		got = append(got, itoa(int((r.T-t0)/1000))+r.To)
	}
	missing := buildTimeline(facts, append(rows[:1:1], rows[2]))
	same(t, "a step the record does not hold is the call's", missing.at(at(3500)).Step, "implementation")
	same(t, "steps", got, []string{"1requirements", "101architecture", "2000test-strategy", "3000implementation", "5000retro"})
	same(t, "calls the record does not hold", l.unsaid, 0)
	same(t, "a call the record does not hold", buildTimeline(facts, append(rows[:1:1], rows[2])).unsaid, 2)
	sp := sprint{N: 12, From: t0, To: at(9000)}
	same(t, "rows in a chain, and one missing", []int{gaps(rows, sp), gaps(append(rows[:1:1], rows[2]), sp)}, []int{0, 1})
}

func TestWhereASprintEnds(t *testing.T) {
	finish := func(p *tape, sec, n int) *tape {
		return p.run(sec, engine+" retro finish "+itoa(n)+" 40", "FINISH: sprint "+itoa(n)+" closed and pushed", false)
	}
	one := finish((&tape{}).human(0, "go"), 1000, 11).human(1100, "thanks").human(1100+1801, "more")
	two := (&tape{}).human(5000, "go").run(5010, engine+" snapshot update --init requirements.md 12", "2 op(s) written to x", false).human(6000, "still")
	leads := []*transcript{one.lead("a"), two.lead("b")}
	facts := append(append([]fact(nil), leads[0].Facts...), leads[1].Facts...)
	ledger := map[int]ledgerSpan{11: {at(100), at(900)}, 12: {at(5500), at(5900)}}
	show := func(asked []int, facts []fact, leads []*transcript) (out []string) {
		all, wrong := edges(asked, facts, nil, ledger, leads, at(9000))
		for _, s := range all {
			out = append(out, itoa(s.N)+":"+itoa(int((s.From-t0+999)/1000))+"-"+itoa(int((s.To-t0+999)/1000))+" "+s.Rule)
		}
		return append(out, wrong...)
	}
	same(t, "a close, and the quiet after it", show([]int{12}, facts, leads), []string{"12:1100-9000 open"})
	same(t, "both", show([]int{11, 12}, facts, leads), []string{"11:0-1100 close", "12:1100-9000 open"})

	through := finish((&tape{}).human(0, "go"), 1000, 11).run(1200, engine+" snapshot update --init requirements.md 12", "2 op(s) written to x", false).human(2500, "on").human(4000, "on")
	long := (&tape{}).human(1, "other").human(1500, "x").human(3000, "x").human(4500, "x").lead("c")
	tl := through.lead("a")
	same(t, "both in one session", show([]int{11, 12}, tl.Facts, []*transcript{tl, long}), []string{"11:1-1200 close", "12:1200-9000 open"})
	same(t, "another session goes on", show([]int{12}, facts[:2], []*transcript{one.lead("a"), long}), []string{"12:1100-9000 open"})
	again := finish((&tape{}).human(0, "go").run(1200, engine+" snapshot update --init requirements.md 12", "2 op(s) written to x", false), 3000, 11).lead("a")
	same(t, "a close after the next sprint's start", show([]int{11}, again.Facts, []*transcript{again}), []string{"11:0-1200 " + ruleLate, "sprint 11: its close was found after the next sprint had begun: its end is the next one's start"})

	quietLead := []*transcript{(&tape{}).human(0, "go").human(9000, "x").lead("a")}
	ends := func(n int, facts []fact, rows []stepRow, leads []*transcript) string {
		to, rule := sprintEnd(n, facts, rows, ledger, leads, at(9000))
		return itoa(int((to-t0+999)/1000)) + " " + rule
	}
	same(t, "the next start is the record's", ends(12, nil, []stepRow{{T: at(7000), Sprint: 13}}, quietLead), "7000 next sprint's start")
	same(t, "the next start is the ledger's", ends(11, nil, nil, quietLead), "5500 next sprint's start")
	same(t, "the newest close counts", ends(12, []fact{{T: at(6000), Kind: factEnd, Sprint: 12}, {T: at(6500), Kind: factEnd, Sprint: 12}, {T: at(6200), Kind: factEnd, Sprint: 12}}, nil, nil), "6500 close")
	handed := []*transcript{finish((&tape{}).human(0, "go"), 1000, 11).human(1100, "x").human(1500, "y").lead("a"), (&tape{}).human(1200, "go").human(1700, "on").lead("b")}
	same(t, "the next session's start ends the quiet", ends(11, handed[0].Facts, nil, handed), "1200 close")
	_, wrong := edges([]int{11, 12}, []fact{{T: at(50), Kind: factEnd, Sprint: 10}, {T: at(40), Kind: factEnd, Sprint: 11}}, nil, ledger, nil, at(9000))
	same(t, "an end before the start, and the sprint after it", len(wrong), 2)
	apart, _ := edges([]int{11, 13}, []fact{{T: at(1000), Kind: factEnd, Sprint: 11}, {T: at(6000), Kind: factEnd, Sprint: 12}, {T: at(8000), Kind: factEnd, Sprint: 13}}, nil, ledger, nil, at(9000))
	same(t, "a sprint left out", len(apart) == 2 && apart[1].From == at(6000), true)

	some := map[int]ledgerSpan{11: {at(100), at(900)}, 14: {at(5000), at(5900)}}
	left := func(asked []int, facts ...fact) (out []string) {
		all, wrong := edges(asked, facts, nil, some, nil, at(9000))
		for _, s := range all {
			out = append(out, itoa(s.N)+":"+itoa(int((s.From-t0+999)/1000))+"-"+itoa(int((s.To-t0+999)/1000)))
		}
		return append(out, wrong...)
	}
	end := func(sec, n int) fact { return fact{T: at(sec), Kind: factEnd, Sprint: n} }
	unknown := "sprint 16: no dispatch in the spawn ledger, and the sprint before it has no close: its start is not known"
	same(t, "a start that nothing tells", left([]int{11, 16}, end(1000, 11), end(8000, 16)), []string{"11:100-1000", unknown})
	same(t, "a start that the ledger tells", left([]int{11, 14}, end(1000, 11), end(8000, 14)), []string{"11:100-1000", "14:5000-8000"})
	same(t, "the first start is not known, the next is", left([]int{16, 17}, end(7000, 16), end(8000, 17)), []string{"17:7000-8000", unknown})
	same(t, "after a sprint left out for want of a name", left([]int{11, 13, 14}, end(1000, 11), end(8000, 14)),
		[]string{"11:100-1000", "14:5000-8000", "sprint 13: nothing in the ledger, the step record or the calls names it"})
	same(t, "after a sprint that ends before its start", left([]int{11, 12, 13}, end(1000, 11), end(900, 12), end(3000, 13)),
		[]string{"11:100-1000", "13:1000-3000", "sprint 12: it ends at " + isoTime(at(900)) + ", not after its start at " + isoTime(at(1000)),
			"sprint 13: the sprint before it is left out and ends at " + isoTime(at(900)) + ": this one is counted from " + isoTime(at(1000)) + " and may hold time of that one"})

	same(t, "not closed, and no record of the next number", left([]int{11}), []string{"11:100-5000"})
	same(t, "not closed, and a later one asked for", left([]int{11, 14}, end(8000, 14)), []string{"11:100-5000", "14:5000-8000"})
	same(t, "the next number's own start, though a later one's is earlier", ends(12, nil, []stepRow{{T: at(6500), Sprint: 14}, {T: at(7000), Sprint: 13}}, quietLead), "7000 next sprint's start")
	same(t, "the earliest of two later ones", ends(12, nil, []stepRow{{T: at(6500), Sprint: 14}, {T: at(7000), Sprint: 16}}, quietLead), "6500 next sprint's start")
	never := "sprint 12: nothing in the ledger, the step record or the calls names it"
	same(t, "one that never ran, between two", left([]int{11, 12, 14}, end(1000, 11), end(8000, 14)), []string{"11:100-1000", "14:5000-8000", never})

	named := func(ledger map[int]ledgerSpan, facts []fact, rows []stepRow) (out []string) {
		all, wrong := edges([]int{11}, facts, rows, ledger, nil, at(9000))
		for _, s := range all {
			out = append(out, itoa(int((s.To-t0+999)/1000))+" "+s.Rule)
		}
		return append(out, wrong...)
	}
	early := func(n, sec, last int) string {
		return "sprint " + itoa(n) + " is named at " + isoTime(at(sec)) + ", before the last sign of sprint 11 at " + isoTime(at(last))
	}
	long11 := ledgerSpan{at(100), at(900)}
	stray := map[int]ledgerSpan{11: long11, 110: {at(500), at(500)}}
	same(t, "a stray number in the middle", named(stray, nil, nil), []string{"9000 open", early(110, 500, 900) + ": it does not end sprint 11"})
	same(t, "a stray number before a real one", named(map[int]ledgerSpan{11: long11, 110: {at(500), at(500)}, 14: {at(5000), at(5900)}}, nil, nil),
		[]string{"5000 next sprint's start", early(110, 500, 900) + ": it does not end sprint 11"})
	same(t, "a stray number and a close", named(stray, []fact{end(1000, 11)}, nil), []string{"1000 close", early(110, 500, 1000) + ": it does not end sprint 11"})
	same(t, "a stray number before the sprint", named(map[int]ledgerSpan{11: long11, 110: {at(50), at(50)}}, nil, nil), []string{"9000 open", early(110, 50, 900) + ": it does not end sprint 11"})
	same(t, "a stray number after the last dispatch, before a step", named(map[int]ledgerSpan{11: long11, 110: {at(1500), at(1500)}}, nil, []stepRow{{T: at(2000), Sprint: 11}}),
		[]string{"9000 open", early(110, 1500, 2000) + ": it does not end sprint 11"})
	same(t, "a stray number before a start", named(map[int]ledgerSpan{11: long11, 110: {at(1500), at(1500)}}, []fact{{T: at(2000), Began: at(1990), Kind: factStart, Sprint: 11}}, nil),
		[]string{"9000 open", early(110, 1500, 2000) + ": it does not end sprint 11"})
	same(t, "the next number too early", named(map[int]ledgerSpan{11: long11, 12: {at(500), at(500)}}, nil, nil),
		[]string{"500 next sprint's start", early(12, 500, 900) + ": what sprint 11 did after that is not in its time"})
	same(t, "a dispatch after a close and the next start", named(map[int]ledgerSpan{11: long11, 12: {at(500), at(500)}}, []fact{end(400, 11)}, nil), []string{"400 close"})

	before := func(ledger map[int]ledgerSpan) (out []string) {
		_, wrong := edges([]int{12}, nil, nil, ledger, nil, at(9000))
		return wrong
	}
	same(t, "the first asked begins while the one before ran", before(map[int]ledgerSpan{11: long11, 12: {at(500), at(5000)}}),
		[]string{early(12, 500, 900) + ": what sprint 11 did after that is not in its time"})
	beforeLate := func(asked ...int) []string {
		_, wrong := edges(asked, []fact{end(1000, 11), end(1200, 12)}, nil, map[int]ledgerSpan{11: long11, 12: {at(950), at(5000)}}, nil, at(9000))
		return wrong
	}
	late := "sprint 11: its close was found after the next sprint had begun: its end is the next one's start"
	same(t, "the one before closed after the first asked began", beforeLate(12), []string{late})
	same(t, "both asked: said once", beforeLate(11, 12), []string{late})
	_, wrong = edges([]int{11, 12}, []fact{end(90, 10), end(1000, 11), end(1200, 12)}, nil, map[int]ledgerSpan{11: long11, 12: {at(50), at(5000)}}, nil, at(9000))
	same(t, "said once for one that is left out", wrong[0] == late && !slices.Contains(wrong[1:], late), true)
	same(t, "the first asked begins after the one before", len(before(map[int]ledgerSpan{11: long11, 12: {at(901), at(5000)}})), 0)

	near := finish((&tape{}).human(0, "go"), 1000, 11).human(1100, "thanks").human(1100+1800, "more")
	same(t, "a shorter quiet is no end", show([]int{12}, near.lead("a").Facts, []*transcript{near.lead("a")}), []string{"12:2900-9000 open"})

	unclosed := []*transcript{(&tape{}).human(0, "go").human(1100, "x").lead("a"), leads[1]}
	same(t, "no close: the next sprint's start", show([]int{11, 12}, leads[1].Facts, unclosed), []string{"11:0-5000 next sprint's start", "12:5000-9000 open"})
	same(t, "a sprint nothing names", show([]int{12, 13}, facts, leads), []string{"12:1100-9000 open", "sprint 13: nothing in the ledger, the step record or the calls names it"})
}
