package checks

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

var heldTestPlace = record.StoriesPlace{Template: "out/s{n}/stories", Slot: "{n}"}

func heldTime() time.Time { return time.Unix(heldNow, 0) }

func TestHeldParse(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ line, id, action string }{
		{"- held: s-1 until the probe since 12", "s-1", "the probe"},
		{"- held: 1.3 until dev/sprint-7/story-1-1 since 0", "1.3", "dev/sprint-7/story-1-1"},
		{"- held: s-1 until a  since 12", "s-1", "a "},
		{"- held: s-1 until a\tb since 12", "s-1", "a\tb"},
		{"- held: s-1 until é, — since 12", "s-1", "é, —"},
	} {
		h, ok := HeldParse(c.line)
		if !ok || h.ID != c.id || h.Action != c.action {
			t.Errorf("%q reads as %+v %v", c.line, h, ok)
		}
		if ok && !strings.Contains(c.line, h.CloseText()) {
			t.Errorf("%q does not hold its close text %q", c.line, h.CloseText())
		}
	}
	for _, line := range []string{
		"", "held: s-1 until x since 12", "-held: s-1 until x since 12", "-  held: s-1 until x since 12", "-\theld: s-1 until x since 12",
		"- held:  s-1 until x since 12", "- held: s-1 until  since 12", "- held: s-1 until since 12", "- held: s-1 x since 12", "- held: s-1 until x",
		"- held: s-1 until x since", "- held: s-1 until x since 12s", "- held: s-1 until x since 12 ", "- held: s-1 until x since -1", "- held: s-1 until x since 2030-01-02",
		"- held: s-1 until x since 1 since 12", "- held: two words until x since 12", "- held: s-1\ty until x since 12", "- held: s-1 until \tx since 12",
		"- held: s\u00a01 until x since 12", "- held:\u00a0s-1 until x since 12", "- held: s-1 until x since\u00a012", "- held: s-1 until x since \u0661",
		"- held: s-1 until x\ny since 12", "- held: s-1 until x since 99999999999999999999", "- Held: s-1 until x since 12",
	} {
		if h, ok := HeldParse(line); ok {
			t.Errorf("%q reads as a hold: %+v", line, h)
		}
	}
}

func TestHeldContent(t *testing.T) {
	t.Parallel()
	a, b := "dev/sprint-7/story-1-1", "dev/sprint-7/story-2-1"
	for text, want := range map[string][]string{a: {a}, a + "," + b: {a, b}, a + " \t, " + b + " ": {a, b}, "dev/sprint-7/story-a_B-1": {"dev/sprint-7/story-a_B-1"}} {
		if got, ok := HeldContent(text); !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %q %v", text, got, ok)
		}
	}
	for _, text := range []string{"", ",", a + ",", a + ",," + b, a + " " + b, a + " lands", "Dev/sprint-7/story-1-1", "dev/sprint-/story-1-1", "dev/sprint-7/story-",
		"dev/sprint-7/story--1", "dev/sprint-7/story-1.1", "dev/sprint-7/story-1-1/x", a + "\u00a0", a + ",\u00a0" + b, "dev/sprint-7/story-1-é", "dev/sprint-\u0667/story-1-1", a + "\n"} {
		if got, ok := HeldContent(text); ok {
			t.Errorf("%q is taken for a content hold: %q", text, got)
		}
	}
}

func TestHeldNames(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		text, token string
		want        bool
	}{
		{"rules 1.3 out", "1.3", true}, {"1.3", "1.3", true}, {"(1.3).", "1.3", true}, {"1.3. Then", "1.3", true}, {"1.30 and 1.3", "1.3", true}, {"— 1.3 —", "1.3", true}, {"—1.3", "1.3", false}, {"1.3—", "1.3", false}, {"é1.3", "1.3", false},
		{"1.30", "1.3", false}, {"2.1.3", "1.3", false}, {"2.1.3", "2.1", false}, {"11.3", "1.3", false}, {"x1.3", "1.3", false}, {"1.3a", "1.3", false}, {"-1.3", "1.3", false}, {"_1.3", "1.3", false},
		{"", "1.3", false}, {"1.3", "", false}, {"1\u00a03 1\t3 1\x003", "1.3", false},
		{"file story-1-3-login" + ".md", "story-1-3", true}, {"story-1-30-login", "story-1-3", false}, {"AUTH", "auth", false},
	} {
		if got := HeldNames(c.text, c.token, nil); got != c.want {
			t.Errorf("%q names %q: %v", c.text, c.token, got)
		}
	}
	longer := []string{"auth-login", "pre-auth", "auth"}
	for text, want := range map[string]bool{"auth is out": true, "auth-login is out": false, "auth-login and auth": true, "auth-other": true} {
		if got := HeldNames(text, "auth", longer); got != want {
			t.Errorf("%q beside a story auth-login names auth: %v", text, got)
		}
	}
}

func heldTestStories() []heldStory {
	dir := "x/s7/stories/"
	return []heldStory{
		heldStoryOf(record.SprintStory{Key: "Login", Status: heldReady, File: dir + "story-1-3-login" + ".md"}, heldTestPlace),
		heldStoryOf(record.SprintStory{Key: "login-2", Status: heldReady, File: dir + "story-1-30-b" + ".md"}, heldTestPlace),
		heldStoryOf(record.SprintStory{Key: "third", Status: "done", File: "story-2-1" + ".md"}, heldTestPlace),
		heldStoryOf(record.SprintStory{Key: "fourth", Status: "draft", File: ""}, heldTestPlace),
	}
}

func TestHeldResolve(t *testing.T) {
	t.Parallel()
	st := heldTestStories()
	for id, want := range map[string]int{
		"Login": 0, "1.3": 0, "story-1-3": 0, "s7-1-3": 0, "login-2": 1, "1.30": 1, "s7-1-30": 1, "2.1": 2, "s9-2-1": 2, "fourth": 3,
		"login": -1, "1.4": -1, "s8-1-3": -1, "S7-1-3": -1, "s7-1-3-x": -1, "story-1-3-login": -1, "": -1, "s-1-3": -1, "s7-": -1, "-": -1, "1.3\x00": -1, "\xff": -1,
	} {
		if got := heldResolve(st, id); got != want {
			t.Errorf("%q names story %d, want %d", id, got, want)
		}
	}
	if got := heldResolve(append(st, heldStoryOf(record.SprintStory{Key: "again", File: "x/s7/stories/story-1-3-z" + ".md"}, heldTestPlace)), "1.3"); got != -1 {
		t.Errorf("an id two stories answer to names story %d", got)
	}
	if st[0].record() != "s7-1-3" || st[2].record() != "" || st[3].record() != "" || st[0].label() != "Login (1.3)" || st[3].label() != "fourth (-)" {
		t.Errorf("names: %+v", st)
	}
}

func TestHeldRowNames(t *testing.T) {
	t.Parallel()
	st := heldTestStories()
	for cell, want := range map[string]bool{
		"dev Login": true, "LOGIN": true, "dev story 1.3": true, "Story 1.3 dev": true, "out/story-1-3-login" + ".md": true, "story-1-3": true, "— story-1-3 —": true, "—story-1-3": false, "story-1-3é": false, "dev/login/": true,
		"login-2": false, "dev story 1.30": false, "story-1-30": false, "xstory-1-3": false, "1.3": false, "story\u00a01.3": false, "story\t1.3": false, "relogin": false, "loginpage": false, "login2": false, "LOG\u0130N": false, "": false,
	} {
		if got := heldRowNames([]string{"other", cell}, st, 0, false); got != want {
			t.Errorf("the cell %q names story 1.3: %v", cell, got)
		}
	}
}

func heldReadText(text string) (heldSnapshot, error) {
	lines, err := heldLines([]byte(text))
	if err != nil {
		return heldSnapshot{}, err
	}
	fenced, open := round.MergeReviewFenceLines(heldJoin(lines))
	return heldRead(lines, fenced, open)
}

func TestHeldReadSnapshot(t *testing.T) {
	t.Parallel()
	ok := "- held: a until x since 1"
	s, err := heldReadText("## Open Items\r\n" + ok + "\r\n```\n- held: b until x since 1\n## Other\n```\n- held: c until x since 1  \n## Open Items (old)\n- held: d until x since 1\n##  Open Items \t\n* held: e\n")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, it := range s.Items {
		got = append(got, it.Hold.ID+"|"+it.Text)
	}
	if want := []string{"a|" + ok, "c|- held: c until x since 1", "|* held: e"}; !reflect.DeepEqual(got, want) {
		t.Errorf("items %q, want %q", got, want)
	}
	for text, want := range map[string]error{
		"": errHeldNoItems, "## Open items\n": errHeldNoItems, "## Open Items (old)\n": errHeldNoItems, "```\n## Open Items\n```\n": errHeldNoItems, "##\u00a0Open Items\n": errHeldNoItems,
		"## Open Items\n## Open Items\u00a0\n": errHeldSpace, "## Open Items\n## Open Items\u00a0old\n": nil,
		"## Open Items\n## Open\u200b Items\n": errHeldSpace, "## Open Items\n## Open Items\u2014\n": errHeldSpace, "## Open Items\n## Open Items \u2014 old\n": nil,
		"## Open Items\n## Open Items \u2014\n": nil,
		"## Open Items\n```\n":                  errHeldFence, "## Open Items\n~~~~\n~~~\n": errHeldFence, "```\n": errHeldFence,
		"## Open Items\n\x00\n": errHeldText, "## Open Items\n\xff\n": errHeldText, "## Open Items\n": nil, "## Open Items": nil,
	} {
		if _, err := heldReadText(text); err != want {
			t.Errorf("%q: %v, want %v", text, err, want)
		}
	}
	if _, err := heldRead([]string{"## Open Items", ""}, []bool{false}, 0); err == nil {
		t.Error("a fence reading with another count of lines was taken")
	}
	for line, want := range map[string]bool{"- held: x": true, "-held:": true, "held: x": true, "  - held: x": true, "\t+ held:": true, "-\u00a0held: x": true, "\u00a0- held: x": true,
		"- not held: x": false, "- helds: x": false, "-- held: x": false, "- `held: x`": false, "": false, "-": false} {
		if _, is := heldItemOf(line); is != want {
			t.Errorf("%q opens as a hold: %v", line, is)
		}
	}
}

func TestHeldPhase(t *testing.T) {
	t.Parallel()
	k := heldKeyLine
	for _, c := range []struct {
		position   string
		impl, owed bool
	}{
		{"- " + k + ": " + heldImplStep, true, true},
		{"- " + k + ": steps/" + heldImplStep + "\t", true, true},
		{"- " + k + ": retro" + ".md", false, false},
		{"-\t" + k + ":\tsteps/retro" + ".md ", false, false},
		{"", false, true},
		{"- " + k + ":", false, true},
		{"- " + k + ": retro" + ".md (Story 2.1)", false, true},
		{"- " + k + ": `retro" + ".md`", false, true},
		{"- " + k + ": retro" + ".md\u00a0", false, true},
		{"- " + k + ": r\u00e9tro" + ".md", false, true},
		{"- " + k + ": retro", false, true},
		{"- **" + k + ":** retro" + ".md", false, true},
		{"  - " + k + ": retro" + ".md", false, true},
		{"- " + k + ": retro" + ".md\n- " + k + ": " + heldImplStep, false, true},
		{"- " + k + ": retro" + ".md\n- **" + k + "**: " + heldImplStep, false, true},
		{"- " + k + ": retro" + ".md\n- " + k + ": retro" + ".md", false, false},
		{"```\n- " + k + ": retro" + ".md\n```", false, true},
		{"```\n- " + k + ": retro" + ".md\n```\n- " + k + ": " + heldImplStep, true, true},
	} {
		s, err := heldReadText("## Pipeline Position\n" + c.position + "\n## Open Items\n")
		if err != nil || s.Impl != c.impl || s.Owed != c.owed {
			t.Errorf("%q: implementation %v owed %v (%v), want %v %v", c.position, s.Impl, s.Owed, err, c.impl, c.owed)
		}
	}
	for near, want := range map[string]error{
		heldImplStep + "\u00a0": errHeldStep, "\u200b" + heldImplStep: errHeldStep, "steps/" + heldImplStep + "\u00e9 ": errHeldStep, heldImplStep + " \u00e9": nil,
	} {
		if s, err := heldReadText("- " + k + ": " + near + "\n## Open Items\n"); err != nil || s.Step != want || s.Impl || !s.Owed {
			t.Errorf("%q: %v %+v", near, err, s)
		}
	}
	// The first line of the file counts, wherever it stands, and Pipeline Position must not name another.
	s, _ := heldReadText("- " + k + ": retro" + ".md\n## Pipeline Position\n- " + k + ": " + heldImplStep + "\n## Open Items\n")
	if !s.Owed {
		t.Error("a step named ahead of Pipeline Position settled the account against it")
	}
}

func TestHeldCells(t *testing.T) {
	t.Parallel()
	head := "## In-Flight Teammates\n"
	table := "| " + record.InflightHeader + " |\n|---|---|---|---|---|\n"
	for _, c := range []struct {
		label, text string
		want        []string
	}{
		{"the writer's table", head + table + "| a | r1 | d1 | - | in-flight |\n| b | r2 | d2 | - | whatever |\n", []string{"r1", "d1", "r2", "d2"}},
		{"columns by name", head + "| Deliverable | x | ROLE | dispatched-at |\n| d | x | r | - |\n", []string{"r", "d"}},
		{"no known column: the second and the third", head + "| p | q | s |\n| a | b | c |\n", []string{"b", "c"}},
		{"the first line is the header", head + "| a | first | row |\n" + table + "| a | r | d | - | x |\n", []string{"r", "d"}},
		{"prose with a bar ahead", head + "one | two\n" + table + "| a | r | d | - | x |\n", []string{"r", "d"}},
		{"prose with a bar ahead of a table in another order", head + "one | two\n| deliverable | role | x | dispatched-at |\n| d | r | x | - |\n", nil},
		{"a separator ahead of rows with no header", head + "|---|---|\n| a | r1 | d1 |\n| b | r2 | d2 |\n", []string{"r2", "d2"}},
		{"prose that names the role first", head + "role | whatever\n" + table + "| a | r | d | - | x |\n", nil},
		{"an old table in another order above", head + "| deliverable | role | status |\n| d0 | r0 | x |\n" + table + "| a | r | d | - | x |\n", nil},
		{"a column name beside a no-break space", head + "| Agent | x | Role\u00a0 | y |\n| a | b | c | d |\n", nil},
		{"a short row", head + table + "| a | r |\n", []string{"r"}},
		{"another section of a like name", "## In-Flight Teammates (old)\n" + table + "| a | r | d | - | x |\n", nil},
		{"a fenced row", head + table + "```\n| a | r | d | - | x |\n```\n", nil},
		{"two sections", head + table + "| a | r | d | - | x |\n" + head + "| deliverable | role | dispatched-at |\n| d2 | r2 | - |\n", []string{"r", "d", "r2", "d2"}},
	} {
		s, err := heldReadText(c.text + "## Open Items\n")
		if err != nil || !reflect.DeepEqual(s.Cells, c.want) {
			t.Errorf("%s: %q (%v), want %q", c.label, s.Cells, err, c.want)
		}
	}
}

func TestHeldDeliverable(t *testing.T) {
	t.Parallel()
	if rel, why := heldDeliverable("p", heldLead{Worktree: "/w/a", Deliverable: "/w/a/out/r 1" + ".md"}); rel != "out/r 1"+".md" || why != "" {
		t.Errorf("%q %q", rel, why)
	}
	if _, why := heldDeliverable("p", heldLead{Worktree: "/w/a"}); !strings.Contains(why, "carries no deliverable: line") {
		t.Errorf("no deliverable: %q", why)
	}
	for _, r := range []heldLead{{Deliverable: "/w/a/x"}, {Worktree: "/w/a", Deliverable: "/w/ab/x"}, {Worktree: "/w/a", Deliverable: "/w/a"}, {Worktree: "/w/a", Deliverable: "/w/a/"},
		{Worktree: "/w/a", Deliverable: "/W/a/x"}, {Worktree: "/w/a", Deliverable: "x"}, {Worktree: "/w/a", Deliverable: "/w/a/../b/x"}, {Worktree: "/w/a", Deliverable: "/w/a/./x"},
		{Worktree: "/w/a", Deliverable: "/w/a//x"}, {Worktree: "/w/a", Deliverable: "/w/a/x\x00"}, {Worktree: "/w/a", Deliverable: "/w/a/x\r"}, {Worktree: "/w/a", Deliverable: "/w/a/\xff"}} {
		if rel, why := heldDeliverable("p", r); rel != "" || !strings.Contains(why, "is not below its worktree: line") || !strings.Contains(why, HeldRemedy) {
			t.Errorf("%+v: %q %q", r, rel, why)
		}
	}
}

func TestHeldGitAnswers(t *testing.T) {
	t.Parallel()
	id := strings.Repeat("a1", 20)
	if o, err := heldObjectOf("HEAD:a b", id+" blob 12\n"); err != nil || !o.There || o.ID != id || o.Type != "blob" || o.Empty {
		t.Errorf("%+v %v", o, err)
	}
	if o, err := heldObjectOf("n", id+" blob 0\n"); err != nil || !o.Empty {
		t.Errorf("an empty one: %+v %v", o, err)
	}
	for _, a := range []string{"n missing\n", "n ambiguous\n"} {
		if o, err := heldObjectOf("n", a); err != nil || o.There {
			t.Errorf("%q: %+v %v", a, o, err)
		}
	}
	for _, a := range []string{"", "m missing\n", id + " blob\n", id + " blob x\n", id + " blob 1\nmore\n"} {
		if o, err := heldObjectOf("n", a); err == nil {
			t.Errorf("%q was read: %+v", a, o)
		}
	}
	all, err := heldWorktrees("worktree /a\x00HEAD x\x00branch refs/heads/main\x00\x00worktree /b\nc\x00HEAD x\x00detached\x00\x00worktree /d\x00branch refs/heads/Dev/x\x00\x00")
	if err != nil || !reflect.DeepEqual(all, []heldWorktree{{"/a", "main"}, {"/d", "Dev/x"}}) {
		t.Errorf("%+v %v", all, err)
	}
	if got := heldOn(all, "dev/x"); !reflect.DeepEqual(got, []string{"/d"}) {
		t.Errorf("a branch asked for in other letters: %q", got)
	}
	if _, err := heldWorktrees("branch refs/heads/x\x00"); err == nil {
		t.Error("a branch with no worktree was read")
	}
	for word, want := range map[string]string{"dev/sprint-7/story-1-1": "dev/sprint-7/story-1-1", "a;b": "'a;b'", "a'b": `'a'\''b'`, "$(x)": "'$(x)'", "é": "'é'", "": "''",
		"a'b\\c\nd\u2028": `$'a\047b\\c\012d\342\200\250'`} {
		if got := heldWord(word); got != want {
			t.Errorf("%q as one word: %s", word, got)
		}
	}
}

func TestHeldAge(t *testing.T) {
	t.Parallel()
	for set, want := range map[string]int64{"": 4, "0": 0, "4": 4, "48": 48} {
		if got, err := heldAge(set); err != nil || got != want {
			t.Errorf("%q: %d %v", set, got, err)
		}
	}
	for _, set := range []string{" ", "4h", "-1", "+4", "4.5", "010", "08", "4\n", "\u0664", "99999999999999999999", "9000000000000000000"} {
		if got, err := heldAge(set); err == nil {
			t.Errorf("%q was read as %d hours", set, got)
		}
	}
}

func TestHeldRuling(t *testing.T) {
	t.Parallel()
	st := heldTestStories()
	m := heldMember{ID: "s7-1-3", Story: 0}
	for line, want := range map[string]bool{
		"Operator authorization: \"1.3 is out\"": true, "- **Operator authorization:** Login": true, "\t> Operator authorization: story-1-3-login": true, "Operator authorization: s7-1-3\r": true,
		"Operator authorization: 1.30": false, "Operator authorization: 2.1.3": false, "Operator authorization: login-2": false, "Operator authorization: login": false, "Operator authorization:": false,
		"see Operator authorization: 1.3": false, "operator authorization: 1.3": false, "\u00a0Operator authorization: 1.3": false, "-- Operator authorization: 1.3": false, "* Operator authorization: 1.3": false, "Operator\u00a0authorization: 1.3": false,
	} {
		if got := heldAuthorizes(heldRulingOf(record.SuppressEntry{Body: []string{"", line}}), st, m); got != want {
			t.Errorf("%q rules 1.3: %v", line, got)
		}
	}
	if heldAuthorizes(heldRulingOf(record.SuppressEntry{Body: []string{"# Notes", "Operator authorization: 1.3"}}), st, m) {
		t.Error("a line under a first-level heading ruled a hold")
	}
	if !heldAuthorizes(heldRulingOf(record.SuppressEntry{Body: []string{"#### Notes", "Operator authorization: 1.3"}}), st, m) {
		t.Error("a line under a fourth-level heading of the entry did not rule the hold")
	}
	d := "**Timed decision:** "
	for _, c := range []struct {
		id   string
		body []string
		want string
	}{
		{"DP-7-1", []string{d + "DP-7-1 (released)"}, "DP-7-1"}, {"DP-7-1", []string{d + "DP-7-1", d + "DP-7-1"}, "DP-7-1"},
		{"DP-7-1", []string{d + "DP-7-1", d + "DP-7-2"}, ""}, {"DP-7-1", []string{"# Notes", d + "DP-7-1"}, ""}, {"", []string{d + "DP-7-1"}, ""}, {"DP-7-1", nil, ""},
	} {
		if got := heldRulingOf(record.SuppressEntry{TimedID: c.id, Body: c.body}).Timed; got != c.want {
			t.Errorf("%q %q: timed decision %q, want %q", c.id, c.body, got, c.want)
		}
	}
}

func TestHeldDecide(t *testing.T) {
	t.Parallel()
	st := heldTestStories()
	run := "  run: " + HeldProgram + " " + record.SnapshotUpdateVerb + " --close-item "
	b1, b2 := "dev/sprint-7/story-1-30", "dev/sprint-7/story-2-1"
	in := func(edges []record.SprintEdge, items ...string) heldAccount {
		var snap heldSnapshot
		snap.Impl, snap.Owed = true, true
		for _, l := range items {
			it, _ := heldItemOf(l)
			it.Line = 1 + len(snap.Items)
			snap.Items = append(snap.Items, it)
		}
		snap.Raw = []byte("## Open Items\n" + strings.Join(items, "\n") + "\n")
		return heldDecide(heldInput{Stories: st, Snap: snap, Edges: edges, Now: 100000, MaxHours: 4})
	}
	want := func(label string, got heldAccount, lines ...string) {
		t.Helper()
		if !reflect.DeepEqual(got.Lines, lines) {
			t.Errorf("%s:\n%q\nwant\n%q", label, got.Lines, lines)
		}
	}
	a := in(nil)
	want("nothing held", a, "UNACCOUNTED fourth (-)")
	if !reflect.DeepEqual(a.NoRow, []int{0, 1}) {
		t.Errorf("stories to look up: %v", a.NoRow)
	}
	a = in(nil, "- held: 1.3 until x since 85600", "- held: Login until x since 85599", "- held: third until x since 99999", "- held: nobody until x since 99999", "held: 1.30 until x since 1", "- held: fourth until y since 200000")
	want("free text holds", a, "MALFORMED-HOLD held: 1.30 until x since 1", "AGED-HOLD Login (1.3) 4h", "STALE-HOLD third (2.1)", run+"'held: third until x since '", "MALFORMED-HOLD - held: nobody until x since 99999")
	if len(a.Content) != 0 || !reflect.DeepEqual(a.NoRow, []int{1}) {
		t.Errorf("%+v", a)
	}
	// A line that would end the finding's own is quoted, outside the grammar and naming no story alike; a tab in one stays.
	want("malformed holds, shown", in(nil, "held: a\u2028b", "held: a\tb", "held: a b", "- held: no\u2028body until x since 99999", "- held: nobody until x\ty since 99999", "- held: nobody until x since 99999"),
		`MALFORMED-HOLD "held: a\u2028b"`, "MALFORMED-HOLD held: a\tb", "MALFORMED-HOLD held: a b",
		`MALFORMED-HOLD "- held: no\u2028body until x since 99999"`, "MALFORMED-HOLD - held: nobody until x\ty since 99999", "MALFORMED-HOLD - held: nobody until x since 99999", "UNACCOUNTED fourth (-)")

	e1, e2 := record.SprintEdge{Key: "Login", Pred: "login-2", Branch: b1}, record.SprintEdge{Key: "Login", Pred: "third", Branch: b2}
	a = in([]record.SprintEdge{e1, e2}, "- held: 1.3 until "+b2+" since 99999", "- held: 1.30 until x since 99999", "- held: fourth until "+b2+" , "+b1+" since 99999")
	want("edges", a, "UNDECLARED-HOLD fourth "+b2, run+"'held: fourth until "+b2+" , "+b1+" since '", "UNDECLARED-HOLD fourth "+b1)
	if !reflect.DeepEqual(a.Missing, []heldMissing{{0, e1}}) || !reflect.DeepEqual(a.Awaiting, map[string]bool{b1: true}) {
		t.Errorf("missing %+v awaiting %v", a.Missing, a.Awaiting)
	}
	if len(a.Content) != 2 || a.Content[0].Name != "s7-1-3" || a.Content[1].Name != "" || !reflect.DeepEqual(a.Content[1].Branches, []string{b2, b1}) {
		t.Errorf("content %+v", a.Content)
	}
	a = in(nil, "- held: 1.3 until "+b2+" since 99999", "- held: Login until the probe since 99999")
	if len(a.Content) != 0 {
		t.Errorf("a story with a free text hold beside its content hold is a candidate: %+v", a.Content)
	}
	mend := "  no command closes this hold: only the operator can mend the snapshot, by removing this line (line "
	one, two, copied := "held: Login until "+b2+" since 99998", "held: Login until "+b2+" since 99999", "held: 1.30 until "+b2+" since 99999"
	a = in(nil, "- "+one, "- "+two, "- "+copied, "- "+copied)
	if len(a.Content) != 2 || !reflect.DeepEqual(a.Content[0].Closes, []string{run + "'" + one + "'", run + "'" + two + "'"}) ||
		!reflect.DeepEqual(a.Content[1].Closes, []string{mend + "4 when this check ran): '- " + copied + "'", mend + "5 when this check ran): '- " + copied + "'"}) {
		t.Errorf("holds that differ in the epoch alone, and a line that stands twice: %+v", a.Content)
	}
	a = in([]record.SprintEdge{e1}, "- held: 1.30 until "+b2+","+b1+" since 99999")
	if len(a.Lines) < 3 || a.Lines[1] != run+"'held: 1.30 until "+b2+","+b1+" since '" || strings.Contains(a.Lines[2], "run:") || len(a.Content) != 1 || len(a.Content[0].Closes) != 0 {
		t.Errorf("a close is printed once: %q %+v", a.Lines, a.Content)
	}
	quoted, _ := heldItemOf("- held: it's until x since 1")
	quoted.Line = 1
	if got := heldCloseCommand(quoted, []byte("## Open Items\n"+quoted.Text+"\n"), ""); got != "  run: "+HeldProgram+" snapshot"+" update --close-item 'held: it'\\''s until x since '" {
		t.Errorf("close command: %s", got)
	}
}

// A file of one number gives `story-<M>` and `s<N>-<M>`; a bare number names nothing. Another story's longer stem
// is not this story's name.
func TestHeldOneNumber(t *testing.T) {
	t.Parallel()
	story := func(key, file string) heldStory {
		return heldStoryOf(record.SprintStory{Key: key, Status: heldReady, File: "plan/s7/stories/" + file}, heldTestPlace)
	}
	st := []heldStory{story("alpha", "story-1-greet.md"), story("fa", "story-2-2fa.md"), story("beta", "story-3-4.md"), story("gamma", "story-3-4-5-x.md")}
	for i, want := range []struct{ stem, label, record string }{
		{"story-1", "alpha (1)", "s7-1"}, {"story-2", "fa (2)", "s7-2"}, {"story-3-4", "beta (3.4)", "s7-3-4"}, {"story-3-4-5", "gamma (3.4.5)", "s7-3-4-5"},
	} {
		if st[i].Stem != want.stem || st[i].label() != want.label || st[i].record() != want.record {
			t.Errorf("story %d: %q %q %q, want %+v", i, st[i].Stem, st[i].label(), st[i].record(), want)
		}
	}
	for id, want := range map[string]int{"s7-1": 0, "story-1": 0, "1": -1, "s8-1": -1, "s7-3-4": 2, "3.4.5": 3, "s7-3-4-5": 3} {
		if got := heldResolve(st, id); got != want {
			t.Errorf("%q names %d, want %d", id, got, want)
		}
	}
	for _, c := range []struct {
		cell  string
		story int
		want  bool
	}{
		{"dev story-1", 0, true},
		{"out/story-1-greet" + ".md", 0, true},
		{"story-1-2fa", 0, true},
		{"story-1-4", 0, false}, // of no story of the sprint
		{"story-1-4.md", 0, false},
		{"story-3-4", 2, true},
		{"story-3-4-login", 2, true},
		{"story-3-4-5-x.md", 2, false},
		{"story-3-4-5-x.md", 3, true},
	} {
		if got := heldRowNames([]string{c.cell}, st, c.story, false); got != c.want {
			t.Errorf("the cell %q names story %d: %v", c.cell, c.story, got)
		}
	}
	// An authorization line is read the same way.
	for line, want := range map[string]bool{"story-3-4 is out": true, "story-3-4-5 is out": false} {
		if got := heldAuthorizes(heldRuling{Auth: []string{line}}, st, heldMember{Story: 2}); got != want {
			t.Errorf("%q authorizes 3.4: %v", line, got)
		}
	}
}
