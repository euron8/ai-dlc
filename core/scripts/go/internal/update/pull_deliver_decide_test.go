package update

import (
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

var (
	pullIDA = strings.Repeat("a", 40)
	pullIDB = strings.Repeat("b", 40)
	pullIDC = strings.Repeat("c", 40)
)

func pullChanged(paths ...string) (rows []pullStatusRow) {
	for _, p := range paths {
		rows = append(rows, pullStatusRow{Path: p, Pair: "-", Index: "-", Work: "x"})
	}
	return rows
}

func TestPullDeliverParse(t *testing.T) {
	for _, r := range []struct {
		args string
		want pullDeliverAsk
		ok   bool
	}{
		{"b|t", pullDeliverAsk{From: "b", Theirs: "t"}, true},
		{"--whole|a b|--whole|-x|b|t", pullDeliverAsk{Whole: []string{"a b", "-x"}, From: "b", Theirs: "t"}, true},
		{"b", pullDeliverAsk{}, false}, {"b|t|u", pullDeliverAsk{}, false}, {"--whole||b|t", pullDeliverAsk{}, false},
		{"--all|t", pullDeliverAsk{}, false}, {"b|t|--whole|x", pullDeliverAsk{}, false}, {"--whole|b|t", pullDeliverAsk{}, false},
	} {
		if a, ok := pullDeliverParse(strings.Split(r.args, "|")); ok != r.ok || ok && !reflect.DeepEqual(a, r.want) {
			t.Errorf("%s: %+v %v", r.args, a, ok)
		}
	}
	pair := pullPair{from: "b", theirs: "t"}
	if got, want := pullDeliverAgain(pair, []string{"a b"}, "c", "a b"), applyRun(PullDeliverVerb, "--whole", "a b", "--whole", "c", "b", "t"); got != want {
		t.Errorf("%s", got)
	}
}

func TestPullDeliverBranches(t *testing.T) {
	none, mine := pullKept{}, pullKept{Snapshot: pullSnapshot{Theirs: "t"}}
	for _, r := range []struct {
		branch string
		k      pullKept
		want   bool
	}{
		{"ai-dlc-update/untangle-1", none, true},
		{"ai-dlc-update/untangle-1", pullKept{Snapshot: pullSnapshot{Theirs: "other"}}, true},
		{"ai-dlc-update/untangle-1", mine, false},
		{"ai-dlc-update/untangle-1", pullKept{Writes: pullWrites{Theirs: "t"}}, false},
		{"ai-dlc-update/1.2.3-reconcile-x", none, false},
	} {
		if pullUntangled(r.branch, "t", r.k) != r.want {
			t.Errorf("%+v", r)
		}
	}
	for name, want := range map[string]bool{"ai-dlc-update/1.20.3-reconcile-a": true, "ai-dlc-update/self-update-1": true, "ai-dlc-update/untangle-": true,
		"main": false, "": false, "ai-dlc-update/mine": false, "x/ai-dlc-update/self-update-1": false, "ai-dlc-update/1.2-reconcile-a": false} {
		if pullSkillBranch(name) != want {
			t.Errorf("%q: %v", name, !want)
		}
	}
}

func TestPullPRList(t *testing.T) {
	id := strings.Repeat("a1", 20)
	for text, want := range map[string]int{"": 0, "7\thttps://a\n": 1, "7\thttps://a\r\n\n8\thttps://b": 2,
		"7 https://a\n": -1, "x\thttps://a\n": -1, "\thttps://a\n": -1, "7\t\n": -1, "7\thttps://a b\n": -1, "7\thttps://a\nwarning\n": -1,
		"6\thttps://a\t" + id + "\n7\thttps://b\n": 1, "6\thttps://a\tmain\n": -1, "6\thttps://a\t\n": -1} {
		got, merged, err := pullPRList([]byte(text))
		if (err != nil) != (want < 0) || err == nil && len(got) != want || err == nil && len(merged) != strings.Count(text, id) {
			t.Errorf("%q: %v %v", text, got, err)
		}
	}
}

func TestPullOperatorNew(t *testing.T) {
	snap := &pullSnapshot{Rows: pullChanged("new", "always", "tracked", "left", "link")}
	take := append(pullChanged("new", "always", "tracked", "pulls", "new"), pullStatusRow{Path: "link", Pair: "from", Index: "-"})
	head := map[string]pullEntry{"tracked": {Path: "tracked", Mode: "100644"}}
	if got := pullOperatorNew(snap, take, map[string]bool{"always": true}, head); !reflect.DeepEqual(got, []string{"new"}) {
		t.Error(got)
	}
	if got := pullOperatorNew(nil, take, nil, head); got != nil {
		t.Error(got)
	}
}

func TestPullOverlapWords(t *testing.T) {
	pair := pullPair{from: "b", theirs: "t"}
	record := applyRun(PullRecordVerb, "b", "t", "--", "u")
	both := pullOverlapWords(pair, []string{"w"}, []pullApartNot{{"o", "overlap"}, {"u", "unrecorded"}})
	if !strings.Contains(both, record) || !strings.Contains(both, applyRun(PullDeliverVerb, "--whole", "w", "--whole", "o", "--whole", "u", "b", "t")) {
		t.Error(both)
	}
	if one := pullOverlapWords(pair, nil, []pullApartNot{{"o", "overlap"}}); strings.Contains(one, PullRecordVerb) {
		t.Error(one)
	}
}

func TestPullCommitRecord(t *testing.T) {
	r := pullCommitRecord{Theirs: pullIDA, Head: pullIDB, Tree: pullIDC, Mine: []string{"a b", "t\tab", "n\nl", `"q"`, "é\xff"}}
	text := pullCommitFormat(r)
	if got, err := pullCommitParse(text); err != nil || !reflect.DeepEqual(got, r) {
		t.Errorf("%+v %v", got, err)
	}
	head := pullCommitWord + " 1 " + pullIDA + " " + pullIDB + " " + pullIDC + "\n"
	for _, bad := range []string{"", "junk\n", strings.Replace(head, " 1 ", " 2 ", 1), pullCommitWord + " 1 " + pullIDA + " " + pullIDB + "\n",
		strings.Replace(head, pullIDC, "c", 1), strings.TrimSuffix(head, "\n"), head + "a", head + "\n"} {
		if got, err := pullCommitParse([]byte(bad)); err == nil {
			t.Errorf("%q was read as %+v", bad, got)
		}
	}
}

func TestPullHookedOf(t *testing.T) {
	mine := pullMine([]pullEntry{{Path: "apart"}}, pullChanged("apart", "pulled", "left", "left"), pullChanged("apart", "pulled"))
	if !reflect.DeepEqual(mine, []string{"apart", "left"}) {
		t.Error(mine)
	}
	wanted := []string{"apart", "pulled"}
	for _, r := range []struct {
		what            string
		changed, differ []string
		commit          string
		paths           []string
	}{
		{"a hook added edits", []string{"apart", "pulled", "made", "left"}, []string{"apart", "made", "left"}, "c", []string{"apart", "left"}},
		{"a hook changed the pull's", []string{"apart", "pulled", "made"}, []string{"pulled", "made"}, "c", nil},
		{"a file of the operator's that the commit leaves alone", []string{"pulled"}, []string{"apart"}, "c", nil},
		{"the operator's own commit", []string{"left"}, []string{"apart", "pulled", "left"}, "", nil},
	} {
		if h, _ := pullHookedOf("c", wanted, r.changed, r.differ, mine); h.Commit != r.commit || !reflect.DeepEqual(h.Paths, r.paths) {
			t.Errorf("%s: %+v", r.what, h)
		}
	}
	// Every file the pull changed was taken apart, so no file tells whose commit it is: it is held, and the next one is read too.
	if h, whole := pullHookedOf("c", []string{"apart"}, []string{"left"}, []string{"apart", "left"}, mine); whole || !reflect.DeepEqual(h.Paths, []string{"left"}) {
		t.Error(h)
	}
}

func TestPullDeliverNotes(t *testing.T) {
	owed := []record.OwedRow{{Kind: record.OwedKindOwed, Key: "a:b:3", Range: "x.." + pullIDA[:7]}, {Kind: record.OwedKindOwed, Key: "taken:1", Range: pullIDA},
		{Kind: record.OwedKindOwed, Key: "short:1", Range: "x.." + pullIDA[:6]}, {Kind: record.OwedKindOwed, Key: "other:1", Range: pullIDB}, {Kind: "SHIFTED", Key: "shifted:1", Range: pullIDA}}
	if got := pullOwedLeft(owed, pullChanged("a:b", "a:b", "taken", "short", "other", "shifted"), pullChanged("taken"), pullIDA); !reflect.DeepEqual(got, []string{"a:b"}) {
		t.Error(got)
	}

	const d = ".claude/agents/"
	snap := pullSnapshot{Version: "2", Rows: pullChanged(d+"a.md", d+"taken.md", d+"x/b.md", d+".md", d+"new.md", "b.md")}
	now := pullChanged(d+"a.md", d+"taken.md", d+"x/b.md", d+".md", d+"later.md", "b.md")
	for i := range now {
		now[i].Index = "i"
	}
	now = append(now, pullChanged(d+"new.md")...)
	if got := pullAgentsLeft(snap, now, pullChanged(d+"taken.md")); len(got) != 1 || got[0].Path != d+"a.md" || got[0].Index != "-" {
		t.Errorf("%+v", got)
	}
	snap.Version = "1"
	if got := pullAgentsLeft(snap, now, nil); got != nil {
		t.Error(got)
	}

	many := make([]string, 400)
	for i := range many {
		many[i] = strings.Repeat("f", 30)
	}
	if n := pullIgnoredLeftNote(many, "l"); len(n) > pullPathsMax+300 || !strings.Contains(n, "NOTE deliver-ignored-untracked 400 ") || !strings.Contains(n, " more (full list: l)") {
		t.Error(n)
	}
	if n := pullIgnoredLeftNote([]string{"a", "b"}, "l"); !strings.Contains(n, "as yours: a, b (full") {
		t.Error(n)
	}

	in := pullRetakenIn{Same: pullSet([]string{"same"}), Take: pullSet([]string{"same", "in", "apart", "quiet", "step"}), Now: pullSet([]string{"left"}),
		Changed: pullSet([]string{"in", "step"}), Apart: []pullEntry{{Path: "apart"}}}
	notes := pullRetakenNotes([]pullRerecorded{{"same", ""}, {"left", ""}, {"gone", ""}, {"quiet", ""}, {"in", ""}, {"apart", ""}, {"step", "finish"}}, in)
	for i, end := range []string{"; nothing of it is in this commit", "; nothing of it is in this commit", "is in an earlier commit)", "is in an earlier commit)", "is in this commit", "is in this commit", "; that change is now in this commit"} {
		if !strings.HasSuffix(notes[i], end) {
			t.Errorf("%s: want %q", notes[i], end)
		}
	}
	if !strings.Contains(notes[6], " step absorbed by pull finish, ") || !strings.Contains(notes[4], " re-recorded by pull record at the operator's request") {
		t.Error(notes)
	}
}

// A staged text is not told of as replaced where HEAD has it under a name that the commit takes away, and the path is new.
func TestPullStagedRenamed(t *testing.T) {
	old := map[string]pullEntry{"was": {Path: "was", Blob: pullIDA}, "stays": {Path: "stays", Blob: pullIDB}}
	for _, c := range []struct {
		path, blob string
		want       bool
	}{
		{"new", pullIDA, true},
		{"new", pullIDB, false},   // HEAD's text of a name that the commit keeps
		{"new", pullIDC, false},   // a text that HEAD has nowhere
		{"stays", pullIDA, false}, // the path is in HEAD
	} {
		if got := pullStagedRenamed(c.path, c.blob, old, []string{"was"}); got != c.want {
			t.Errorf("%s %s: %v", c.path, c.blob, got)
		}
	}
}

func TestPullDeliverMessage(t *testing.T) {
	for text, want := range map[string]string{"1.2.3\n": "1.2.3", " 1.2.3 \r\n": "1.2.3", "": "c", "1 2": "c", "1\n2\n": "c", "1.2\u00a0": "c"} {
		if got := pullVersionSaid([]byte(text), "c"); got != want {
			t.Errorf("%q: %q", text, got)
		}
	}
	rows := []string{"RESOLVED\tx\ta\td", "RESOLVED\tx\ta\td", "RESOLVED\tx\tb\td", "WORKLIST\tx\tc\td"}
	decisions := ApplyDecisionHead + "\nconflict-hunk\ta\t-\tmodel\tours\te\nblend\tb\t-\tmodel\tblend\te\nk\tb\t-\tmodel\tkeep\te\n"
	got, err := pullDeliverMessage("s", rows, []byte(decisions), 3, []string{"NOTE\ta\tb"})
	if want := "s\n\nBuckets applied: 2. Conflicts settled without asking (each in " + KeyDecisionsRel + "): 2.\nOverrides resolved before the first apply: 3.\nLog: " + ReportRel + "\n\nNOTE rows:\nNOTE a b\n"; err != nil || string(got) != want {
		t.Errorf("%q %v", got, err)
	}
	if _, err := pullDeliverMessage("s", nil, nil, 0, []string{"a\x00b"}); err == nil {
		t.Error("a NUL byte went into a message")
	}
}

func TestPullDeliverDecisions(t *testing.T) {
	const register = `{"clause":"C","entry":"o.md","subject_digest":"d1","verdict":"keep","reason":"a\tb","read":{"entry_line":"e","core_line":"c"},"owed":{"id":"W-1"}}` + "\n \n" +
		`{"clause":"C","entry":"p.md","subject_digest":"d2","verdict":"keep","reason":"r","read":{"entry_line":"e","core_line":"c"}}` + "\n" +
		`{"clause":"C","entry":"q.md","verdict":"keep"}` + "\n"
	records, err := classifyLayerRegister(register)
	if err != nil {
		t.Fatal(err)
	}
	owed := pullOwedIDs(register)
	if len(owed) != 3 || len(records) != 3 || owed[0] != "W-1" || owed[1] != "" {
		t.Fatalf("%q", owed)
	}
	rendered := pullAdjudications([]ClassifySubject{{Digest: "d1"}, {Digest: ""}}, records, owed)
	want := ApplyDecision{pullAdjudication, "o.md", "d1", "model", "keep", "register C: a b [read entry_line: e | core_line: c] [owed W-1]"}
	if !reflect.DeepEqual(rendered, []ApplyDecision{want}) {
		t.Fatalf("%+v", rendered)
	}

	const other = "k\ta\t-\toperator\tkeep\te\n"
	byHand := pullAdjudication + "\to.md\td1\tmodel\tkeep\tby hand\n"
	unread := pullAdjudication + "\tz.md\td9\tmodel\tkeep\tby hand\n"
	operators := pullAdjudication + "\to.md\td1\toperator\tkeep\tasked\n"
	stale := pullApproved + "\t-\t-\tscript\tentry\told\n"
	fresh := &ApplyDecision{pullApproved, "-", "-", "script", "entry", "new"}
	line, err := ApplyDecisionLine(want)
	if err != nil {
		t.Fatal(err)
	}
	text := []byte(ApplyDecisionHead + "\n" + other + byHand + unread + operators + stale)
	got, err := pullDeliverDecisions(text, rendered, fresh)
	if want := ApplyDecisionHead + "\n" + other + unread + operators + line + "\n" + pullApproved + "\t-\t-\tscript\tentry\tnew\n"; err != nil || string(got) != want {
		t.Fatalf("%v\n%s", err, got)
	}
	if again, err := pullDeliverDecisions(got, rendered, fresh); err != nil || string(again) != string(got) {
		t.Errorf("another run: %v\n%s", err, again)
	}
	if none, err := pullDeliverDecisions(text, nil, nil); err != nil || string(none) != ApplyDecisionHead+"\n"+other+byHand+unread+operators {
		t.Errorf("%v\n%s", err, none)
	}
	if none, err := pullDeliverDecisions(nil, nil, nil); err != nil || len(none) != 0 {
		t.Errorf("%v %q", err, none)
	}
	if _, err := pullDeliverDecisions([]byte("junk\n"), nil, nil); err == nil {
		t.Error("a damaged file was read")
	}
}

func TestPullBmadDecide(t *testing.T) {
	for _, r := range []struct {
		rec, now string
		exit     int
		want     pullBmad
	}{
		{"m", "m", 0, pullBmad{Note: "NOTE bmad-probe unchanged"}},
		{"", "m", 0, pullBmad{Note: "NOTE bmad-probe no-baseline rc=0", Write: true}},
		{"", "m", 1, pullBmad{Note: "NOTE bmad-probe no-baseline rc=1", Tell: true, Write: true}},
		{"o", "m", 0, pullBmad{Note: "NOTE bmad-probe pass", Write: true}},
		{"o", "m", 1, pullBmad{Tell: true, Stop: true}},
		{"o", "m", 2, pullBmad{Note: "NOTE bmad-probe SKIP rc=2 a b"}},
		{"", "m", 2, pullBmad{Note: "NOTE bmad-probe SKIP rc=2 a b"}},
	} {
		if got := pullBmadDecide(r.rec, r.now, r.exit, "a\tb"); got != r.want {
			t.Errorf("%+v: %+v", r, got)
		}
	}
	for text, ok := range map[string]bool{pullBmadWord + " 1 " + pullIDA + "\n": true, pullBmadWord + " 2 " + pullIDA + "\n": false, pullBmadWord + " 1 x\n": false,
		pullBmadWord + " 1 " + pullIDA + "\nmore\n": false, "": false} {
		if id, err := pullBmadParse([]byte(text)); (err == nil) != ok || ok && id != pullIDA {
			t.Errorf("%q: %q %v", text, id, err)
		}
	}
}

func TestPullMovedWords(t *testing.T) {
	record, finish := applyRun(PullRecordVerb, "b", "t", "--", "a b", "c"), applyRun(PullFinishVerb, "b", "t")+applyCarriedHint
	d, a := pullMovedWords("deliver", "b", "t", "AGAIN", []string{"a b", "c"}), pullMovedWords("apply", "b", "t", "AGAIN", []string{"a b", "c"})
	if !strings.Contains(d, record+". Then run AGAIN.") || strings.Contains(d, finish) || !strings.HasPrefix(d, "2 file(s) ") {
		t.Error(d)
	}
	if !strings.Contains(a, "AGAIN, redo the edit") || !strings.Contains(a, finish+" only after") || strings.Contains(a, record) {
		t.Error(a)
	}
}

func TestPullAgainstRelease(t *testing.T) {
	at := func(mode, blob string) pullEntry { return pullEntry{Mode: mode, Blob: blob} }
	ships := map[string]applySide{"same": {Blob: "n", Mode: "644"}, "old": {Blob: "n", Mode: "644"}, "mode": {Blob: "n", Mode: "755"}, "none": {Blob: "n", Mode: "644"}, "new": {Blob: "n", Mode: "644"}, "runs": {Blob: "n", Mode: "755"}}
	head := map[string]pullEntry{"same": at("100644", "o"), "old": at("100644", "o"), "mode": at("100755", "o"), "runs": at("100644", "o"),
		"own": at("100644", "x"), "own.quiet": at("100755", "x"), "link": at("100644", "x")}
	tree := map[string]pullEntry{"same": at("100644", "n"), "old": at("100644", "o"), "mode": at("100644", "n"), "runs": at("100755", "n"),
		"own": at("100755", "x"), "own.quiet": at("100755", "y"), "own.new": at("100755", "x"), "new": at("100755", "n"), "link": at("120000", "x")}
	none, other, modes := pullAgainstRelease(ships, head, tree)
	if got := strings.Join(none, " ") + "|" + strings.Join(other, " ") + "|" + strings.Join(modes, " "); got != "none|mode new old|mode new own" {
		t.Error(got)
	}
}
