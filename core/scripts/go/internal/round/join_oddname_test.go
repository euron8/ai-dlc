package round

import (
	"bytes"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// A name with a line end in it writes no line of its own: no line of the answer starts with what follows the line end.
func TestJoinOddNames(t *testing.T) {
	basetest.Beside(t)
	const odd = "x\nJOINED: y"
	files := func(t *testing.T) *joinTestScene { return joinTestNew(t) }
	for _, c := range []struct {
		label string
		exit  int
		says  string // on Stderr
		run   func(t *testing.T) (base.Result, string, string)
	}{
		{"a part", 1, `x\nJOINED: y.md`, func(t *testing.T) (base.Result, string, string) {
			s := files(t)
			joinPartTestPut(t, s.w, s.dir+"/"+odd+".md", joinPartTestGood)
			return s.join()
		}},
		{"the project", 2, `x\nJOINED: y`, func(t *testing.T) (base.Result, string, string) {
			s := files(t)
			root := s.w.Root + "/" + odd
			if err := os.Mkdir(root, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(record.OutputDir(s.w), root+"/"+record.OutputName); err != nil {
				t.Fatal(err)
			}
			s.w.Root = root
			return s.join()
		}},
		{"the document", 1, `x\nJOINED: y.md`, func(t *testing.T) (base.Result, string, string) {
			s := joinDocTestNew(t)
			doc := s.slot + "/" + odd + ".md"
			joinPartTestPut(t, s.w, doc, joinDocTestText)
			return s.run("--document", doc, s.dir, "--since", s.one[0], "--until", s.one[1])
		}},
		{"a part checked alone", 1, `x\nJOINED: y.md`, func(t *testing.T) (base.Result, string, string) {
			s := files(t)
			at := s.dir + "/" + odd + ".md"
			joinPartTestPut(t, s.w, at, joinPartTestGood)
			return joinOddRun(s.w, func(w base.World) base.Result { return JoinPart(w, []string{at}) })
		}},
		{"a part in an odd directory checked alone", 2, `x\nJOINED: y`, func(t *testing.T) (base.Result, string, string) {
			s := files(t)
			at := s.dir + "/" + odd + "/1.md"
			joinPartTestPut(t, s.w, at, joinPartTestGood)
			return joinOddRun(s.w, func(w base.World) base.Result { return JoinPart(w, []string{at}) })
		}},
		{"a record", 2, `x\nJOINED: y.md`, func(t *testing.T) (base.Result, string, string) {
			s := files(t)
			at := s.slot + "/" + odd + ".md"
			joinPartTestPut(t, s.w, at, joinPartTestGood)
			return joinOddRun(s.w, func(w base.World) base.Result { return JoinRecordEscalations(w, []string{"--sprint", "7", at}) })
		}},
		{"a repair directory of the worklist", 1, "", func(t *testing.T) (base.Result, string, string) {
			w, _ := basetest.World(t)
			if err := os.Mkdir(w.Root+"/"+odd, 0o755); err != nil {
				t.Fatal(err)
			}
			return joinOddRun(w, func(w base.World) base.Result { return joinWlVerb(w, []string{odd}) })
		}},
		{"a repair directory that is not there", 2, `x\nJOINED: y`, func(t *testing.T) (base.Result, string, string) {
			w, _ := basetest.World(t)
			return joinOddRun(w, func(w base.World) base.Result { return joinWlVerb(w, []string{odd}) })
		}},
		{"a seat file", 2, `x\nJOINED: y.md`, func(t *testing.T) (base.Result, string, string) {
			s := joinUnlookedParty(t)
			joinPartTestPut(t, s.w, record.OutputPath(s.w, joinSeatParty+"/s7/p-tea.md"), "# seat\n\n## F-1 a finding\n")
			joinPartTestPut(t, s.w, record.OutputPath(s.w, joinSeatParty+"/s7/p-"+odd+".md"), "# seat\n\nseat-complete: 1\n")
			return joinOddRun(s.w, func(w base.World) base.Result {
				return JoinPart(w, []string{s.slot + "/shards/stories-party-repair-p1/1.md"})
			})
		}},
		{"a spec directory", 2, `x\nJOINED: y`, func(t *testing.T) (base.Result, string, string) {
			s := files(t)
			joinPartTestPut(t, s.w, record.OutputPath(s.w, "specs/s7/"+odd+"/.memlog.md"), "# log\n")
			joinPartTestPut(t, s.w, s.slot+"/r.md", strings.Replace(joinPartTestGood, "tree/a.md", record.OutputName+"/specs/s7/k/SPEC.md:1", 1))
			return joinOddRun(s.w, func(w base.World) base.Result {
				return JoinRecordEscalations(w, []string{"--sprint", "7", s.slot + "/r.md"})
			})
		}},
		{"a written path", 0, "", func(t *testing.T) (base.Result, string, string) {
			w, _ := basetest.World(t)
			joinPartTestPut(t, w, record.ArtifactLedgerPath(w), `{"kind":"artifact-write","agent_id":"a1","path":"x\nJOINED: y","ts":"2026-01-01T00:00:00Z"}`+"\n")
			return joinOddRun(w, func(w base.World) base.Result { return JoinWrites(w, []string{"a1"}) })
		}},
	} {
		t.Run(c.label, func(t *testing.T) {
			res, out, errs := c.run(t)
			if res.Exit != c.exit || !strings.Contains(errs, c.says) || !strings.Contains(out+errs, `x\nJOINED: y`) || strings.Contains("\n"+out+errs, "\nJOINED: ") {
				t.Errorf("exit %d, want %d\n%s\n%s", res.Exit, c.exit, out, errs)
			}
		})
	}
}

func joinOddRun(w base.World, run func(base.World) base.Result) (base.Result, string, string) {
	var out, errs bytes.Buffer
	w.Stdout, w.Stderr = &out, &errs
	return run(w), out.String(), errs.String()
}

// An assembler's refusal of several lines is printed line by line.
func TestJoinAssemblerLines(t *testing.T) {
	w, _ := basetest.World(t)
	res, _, errs := joinOddRun(w, func(w base.World) base.Result {
		r := &joinRound{w: w}
		return *r.assembled(errors.New("first line\nsecond line"), "the sections did not assemble")
	})
	if want := "first line\nsecond line\nREFUSED: the sections did not assemble; no repair record was written\n"; res.Exit != 2 || errs != want {
		t.Errorf("exit %d\n%s", res.Exit, errs)
	}
}

// An escalation whose heading holds a tab and bytes that are no UTF-8: the tail of its ESCALATED line, as printed and as
// filed, closes it.
func TestJoinEscalatedTailCopied(t *testing.T) {
	s := joinTestNew(t)
	joinPartTestPut(t, s.w, s.dir+"/1.md", "### F-2 caf\xe9 \u2028x\ty\n- disposition: escalated\n- edit: n/a\n\n"+joinPartTestGood)
	res, out, errs := s.join()
	at := strings.Index(out, "ESCALATED: ")
	if res.Exit != 0 || at < 0 {
		t.Fatalf("exit %d\n%s\n%s", res.Exit, out, errs)
	}
	plan, err := s.w.FS.ReadFile(record.JoinPlanPath(s.dir))
	if err != nil || !strings.HasPrefix(out, string(plan)) {
		t.Errorf("the plan is not what was printed: %v\n%q\n%q", err, plan, out)
	}
	tail, _, _ := strings.Cut(out[at+len("ESCALATED: "):], "\n")
	rep := joinContractTell(joinContractCheck([]joinFile{
		{Name: "a.md", Data: []byte("<!-- shard: 1.md -->\n### " + strings.TrimPrefix(tail, "1.md ") + "\n- disposition: escalated\n- edit: a.md:1\n")},
		{Name: "b.md", Data: []byte("### S-1 MAJOR x\n- disposition: repaired\n- edit: a.md:1\n- closes: " + tail + "\n")},
	}, true, JoinDispositionKey), true, func(string) string { return "" })
	if rep.EscN != 0 || rep.EscX != 1 {
		t.Errorf("%q does not close its escalation: %d open, %d closed\n%q", tail, rep.EscN, rep.EscX, rep.Refusals)
	}
}

// The word a line of Stderr opens with stays bare.
func TestJoinTold(t *testing.T) {
	for in, want := range map[string]string{
		"REFUSED: a b":       "REFUSED: a b",
		"REFUSED: a\nb":      `REFUSED: "a\nb"`,
		"REFUSED: a\tb":      "REFUSED: a\tb",
		"REFUSED: a\tb\n":    `REFUSED: "a\tb\n"`,
		"ERROR: a\rb":        `ERROR: "a\rb"`,
		"NOTE: a\x1bb":       `NOTE: "a\x1bb"`,
		"WARN: a\xffb":       `WARN: "a\xffb"`,
		"ROUND-COMMIT: a\nb": `"ROUND-COMMIT: a\nb"`,
	} {
		if got := joinTold(in); got != want {
			t.Errorf("%q: %s, want %s", in, got, want)
		}
	}
}

// A document whose name holds a control character is not joined, though it is the one that was split.
func TestJoinOddDocument(t *testing.T) {
	s := joinDocTestNew(t)
	s.repaired()
	odd := strings.TrimSuffix(s.doc, ".md") + "\x1b.md"
	joinPartTestPut(t, s.w, odd, joinDocTestText)
	manifest := s.dir + "/sections/.manifest"
	was := s.read(manifest)
	now := strings.Replace(was, s.docReal, strings.TrimSuffix(s.docReal, ".md")+"\x1b.md", 1)
	if now == was {
		t.Fatal("the manifest does not name the document")
	}
	joinPartTestPut(t, s.w, manifest, now)
	res, _, errs := s.run("--document", odd, s.dir, "--since", s.one[0], "--until", s.one[1], "--artifact", "prd")
	if res.Exit != 1 || !strings.Contains(errs, "is a path no line can hold") || s.there(s.record()) {
		t.Errorf("exit %d\n%s", res.Exit, errs)
	}
}

// A path or an id that comes from an argument or the ledger, and that no line of the record can hold, is refused with
// nothing written.
func TestJoinOddRecordLine(t *testing.T) {
	for _, path := range []string{"docs in\n- artifact: forged.md\n- artifact_sha_after: 11\nx", "docs\x1b", "docs\xff"} {
		s := joinTestNew(t)
		if err := s.w.FS.Remove(record.ArtifactLedgerPath(s.w)); err != nil {
			t.Fatal(err)
		}
		joinPartTestPut(t, s.w, s.dir+"/1.md", joinCovTestPart(nil))
		s.wrote("a1", "shards/stories-repair-p1/1.md", s.args[9])
		res, out, errs := s.join("--artifact-path", path)
		if _, err := s.w.FS.ReadFile(s.slot + "/stories-repair-p1.md"); res.Exit != 2 || out != "" || err == nil || strings.Contains(errs, "\n- artifact") {
			t.Errorf("--artifact-path %q: exit %d\n%s\n%s", path, res.Exit, out, errs)
		}
	}
	s := joinTestNew(t)
	s.wrote("a1", "tree/b\x1b.md", s.args[9])
	joinPartTestPut(t, s.w, s.dir+"/1.md", strings.Replace(joinPartTestGood, "- edit: tree/a.md", "- edit: tree/a.md, tree/b\x1b.md", 1))
	res, out, errs := s.join()
	if _, err := s.w.FS.ReadFile(s.slot + "/stories-repair-p1.md"); res.Exit != 1 || out != "" || err == nil || !strings.Contains(errs, `tree/b\x1b.md`) || !strings.Contains(errs, "no line can hold") {
		t.Errorf("a written file: exit %d\n%s\n%s", res.Exit, out, errs)
	}
	wr := joinWrOut{RerunLines: []string{"a\tb", "a\nb"}, AliasLines: []string{"c", "c\nd"}, NestLines: []string{"e\x1b"}, NoLane: "f\nd"}
	if got := joinOddLines(wr); len(got) != 4 {
		t.Errorf("%q", got)
	}
}

// A project directory no line can hold is refused, though every argument is a plain relative path.
func TestJoinOddProject(t *testing.T) {
	basetest.Beside(t)
	const odd = "x\nCHECK-PART: forged"
	const slot = record.OutputName + "/planning-artifacts/s7"
	for _, linked := range []bool{false, true} {
		for _, c := range []struct {
			label string
			gone  bool // no write ledger
			run   func(w base.World) base.Result
		}{
			{"a part, no ledger", true, func(w base.World) base.Result { return JoinPart(w, []string{slot + "/shards/stories-repair-p1/1.md"}) }},
			{"a part", false, func(w base.World) base.Result { return JoinPart(w, []string{slot + "/shards/stories-repair-p1/1.md"}) }},
			{"the escalations of a record", false, func(w base.World) base.Result { return JoinRecordEscalations(w, []string{slot + "/r.md"}) }},
			{"the sources of a record", false, func(w base.World) base.Result { return JoinRecordSources(w, []string{"--sprint", "7", slot + "/r.md"}) }},
		} {
			s := joinTestNew(t)
			joinPartTestPut(t, s.w, s.slot+"/r.md", joinPartTestGood)
			root, to := s.w.Root, s.w.Root+"/"+odd
			if err := os.Mkdir(to, 0o755); err != nil {
				t.Fatal(err)
			}
			state := to + "/" + record.OutputName
			if err := os.Rename(root+"/"+record.OutputName, state); err != nil {
				t.Fatal(err)
			}
			if c.gone {
				if err := os.Remove(state + "/planning-artifacts/.artifact-writes.jsonl"); err != nil {
					t.Fatal(err)
				}
			}
			if linked { // a plain project whose state directory leads there
				if err := os.Symlink(state, root+"/"+record.OutputName); err != nil {
					t.Fatal(err)
				}
			} else {
				s.w.Root, s.w.Cwd, s.w.FS = to, to, base.OSFS(to)
			}
			res, out, errs := joinOddRun(s.w, c.run)
			if res.Exit != 2 || out != "" || !strings.Contains(errs, `x\nCHECK-PART: forged`) || !strings.Contains(errs, "no line can hold") {
				t.Errorf("%s, linked %v: exit %d\n%s\n%s", c.label, linked, res.Exit, out, errs)
			}
		}
	}
}

// A gap fill that cites a split's section copy, gone, is placed in that split's document. The document's name ends a
// line, and is quoted in the line as printed and as filed.
func TestJoinOddGapDocument(t *testing.T) {
	s := joinTestNew(t)
	part, want := joinGapOddSplit(t, s)
	joinPartTestPut(t, s.w, s.dir+"/1.md", part)
	res, out, errs := s.join()
	plan, err := s.w.FS.ReadFile(record.JoinPlanPath(s.dir))
	if res.Exit != 0 || err != nil {
		t.Fatalf("exit %d, %v\n%s\n%s", res.Exit, err, out, errs)
	}
	for label, text := range map[string]string{"printed": out, "filed": string(plan)} {
		if !strings.Contains(text, "GAPFILL: ") || !strings.Contains(text, want) || strings.Contains(text, "\u2028") {
			t.Errorf("%s:\n%q", label, text)
		}
	}
}

// joinEscReadings is what the join's contract and a look answer for a record of these entries: the name of each open
// escalation, of each closed one, and the refusals. A look answers for closes: lines alone.
func joinEscReadings(t *testing.T, name, text string) joinContractReport {
	t.Helper()
	rep := joinContractTell(joinContractCheck([]joinFile{{Name: "r.md", Data: []byte(text)}}, true, JoinDispositionKey), true, func(string) string { return "" })
	var closed []string
	for _, e := range LookEntriesOf([]LookFile{{Name: "r.md", Data: []byte(text)}}, true).Entries {
		if e.ClosedBy > 0 {
			closed = append(closed, "ESCALATED-CLOSED: "+joinEntryName{e.Part, e.Heading}.shown())
		}
	}
	if !slices.Equal(closed, rep.Closed) {
		t.Errorf("%s: a look closes %q, the join %q", name, closed, rep.Closed)
	}
	return rep
}

// An escalation's heading is printed on one line, and the tail of that line closes and supersedes it and no other: also
// beside a heading that is, as written, the quoted form of another.
func TestJoinEscalatedShownAndLinked(t *testing.T) {
	const (
		esc     = "\n- disposition: escalated\n- edit: a.md:1\n"
		odd     = "F-1 caf\xe9 \u2028x\ty" // the join reads the tab as a blank
		oddTail = `r.md "F-1 caf\xe9 \u2028x y"`
		literal = `"F-1 caf\xe9 \u2028x y"` // the printed form of odd, written as a heading
		litTail = `r.md "\"F-1 caf\\xe9 \\u2028x y\""`
		twice   = `"\"F-1 caf\\xe9 \\u2028x y\""` // and the printed form of that
		twTail  = `r.md "\"\\\"F-1 caf\\\\xe9 \\\\u2028x y\\\"\""`
	)
	fix := func(link string) string {
		return "### S-1 MAJOR z\n- disposition: repaired\n- edit: a.md:1\n- closes: " + link + "\n"
	}
	next := func(link string) string { return "### N-1 z" + esc + "- supersedes: " + link + "\n" }
	head := func(hs ...string) (text string) {
		for _, h := range hs {
			text += "### " + h + esc
		}
		return text
	}
	for _, c := range []struct {
		name  string
		heads []string
		link  string
		hit   []string // the tails of the escalations the link names
		miss  []string // and of the others
	}{
		{"the original bytes, the printed tail", []string{odd}, oddTail, []string{oddTail}, nil},
		{"the original bytes, as they are read", []string{odd}, "r.md F-1 caf\xe9 \u2028x y", []string{oddTail}, nil},
		{"an ordinary heading", []string{"F-2 MAJOR a \"b\" c", "F-3"}, "r.md F-2 MAJOR a \"b\" c", []string{"r.md F-2 MAJOR a \"b\" c"}, []string{"r.md F-3"}},
		{"beside its literal", []string{odd, literal}, oddTail, []string{oddTail}, []string{litTail}},
		{"beside its literal, the literal first", []string{literal, odd}, oddTail, []string{oddTail}, []string{litTail}},
		{"the literal", []string{odd, literal}, litTail, []string{litTail}, []string{oddTail}},
		{"the literal, the literal first", []string{literal, odd}, litTail, []string{litTail}, []string{oddTail}},
		{"the literal alone, as it is read", []string{literal}, "r.md " + literal, []string{litTail}, nil},
		{"quoted twice", []string{twice, literal, odd}, twTail, []string{twTail}, []string{litTail, oddTail}},
		{"in quotes and nothing else", []string{`"F-4"`, "F-4"}, `r.md "F-4"`, []string{`r.md "F-4"`}, []string{"r.md F-4"}},
		{"the same without quotes", []string{`"F-4"`, "F-4"}, "r.md F-4", []string{"r.md F-4"}, []string{`r.md "F-4"`}},
		{"quoted, and no heading", []string{"F-1 x", "F-4"}, `r.md "F-1\u2028x"`, nil, []string{"r.md F-1 x", "r.md F-4"}},
		{"in quotes, and no heading", []string{"F-4"}, `r.md "F-4"`, nil, []string{"r.md F-4"}},
	} {
		lines := func(word string, tails []string) (out []string) {
			for _, s := range tails {
				out = append(out, word+s)
			}
			return out
		}
		same := func(what string, got, want []string) {
			t.Helper()
			got, want = slices.Clone(got), slices.Clone(want)
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("%s, %s:\n got %q\nwant %q", c.name, what, got, want)
			}
		}
		rep := joinEscReadings(t, c.name, head(c.heads...)+fix(c.link))
		same("closed", rep.Closed, lines("ESCALATED-CLOSED: ", c.hit))
		same("left open", rep.Escalated, lines("ESCALATED: ", c.miss))

		rep = joinEscReadings(t, c.name, head(c.heads...)+next(c.link))
		same("superseded", rep.Superseded, lines("ESCALATED-SUPERSEDED: ", c.hit))
		same("still counted", rep.Escalated, append(lines("ESCALATED: ", c.miss), "ESCALATED: r.md N-1 z"))
		same("the chain", rep.Chains, lines("CHAIN: r.md N-1 z supersedes ", c.hit))
		dangles := len(rep.Refusals) == 1 && strings.Contains(rep.Refusals[0], "'supersedes: "+c.link+"' names no earlier escalation")
		if dangles != (c.hit == nil) || len(rep.Refusals) > 1 {
			t.Errorf("%s: refusals %q", c.name, rep.Refusals)
		}
	}
	// A chain with a closed and an open member names both as printed.
	rep := joinEscReadings(t, "a chain left open", head(odd)+next(oddTail)+fix(oddTail))
	if want := []string{"CHAIN: r.md N-1 z supersedes " + oddTail, "CHAIN-OPEN: closes: named " + oddTail + " and left r.md N-1 z open; one closes: line per chain member (team-roles/remediator.md)"}; !slices.Equal(rep.Chains, want) {
		t.Errorf("chains:\n got %q\nwant %q", rep.Chains, want)
	}
	// A second closes: line for an entry closed before it closes no other: its name is still taken.
	rep = joinEscReadings(t, "closed twice", head(odd, literal)+fix(oddTail)+fix(oddTail))
	if !slices.Equal(rep.Closed, []string{"ESCALATED-CLOSED: " + oddTail}) {
		t.Errorf("closed twice: %q", rep.Closed)
	}
}

// The serial lanes find the files of an escalation by its heading as read, and print it as the ESCALATED: line does.
func TestJoinLaneEscalatedShown(t *testing.T) {
	for heading, want := range map[string]string{"F-1 \u2028x": `1.md "F-1 \u2028x"`, "F-1 x": "1.md F-1 x"} {
		in := joinLaneTestRound([]string{"a"}, []string{"b"})
		in.Escalations = []joinLaneEscalation{{"1.md " + heading, []string{joinLaneTestStory("a")}}}
		in.Escalated = joinContractTell(joinContractRows{Rows: []joinContractRow{{Kind: joinContractOpen, Part: "1.md", Entry: heading}}}, true, nil).Open
		if got := joinLaneReport(in).Lines; !slices.Contains(got, "LANE-ITEM: 1 ESCALATED: "+want) {
			t.Errorf("%q: %q", heading, got)
		}
	}
}
