package record

import (
	"reflect"
	"strings"
	"testing"
)

func TestSprintSchemaPatterns(t *testing.T) {
	s := schemaOf(t)
	// The body header's value is cut at its first sentence break: the class holds an em dash and an arrow,
	// which Go cannot compile as the schema writes them.
	hdr := "**" + "Status" + ":** "
	for _, tc := range []struct{ line, want string }{
		{"done \u2014 after review", "done"},
		{"review \u2192 done next", "review"},
		{"done (see the gate log)", "done"},
		{"done. Merged.", "done"},
		{"in-progress, blocked; later", "in-progress"},
		{"`done`", "done"},
		{"ready-for-dev", "ready-for-dev"},
	} {
		got, how, ok := s.StoryFileStatus("# Title\n\n" + hdr + tc.line + "\n")
		if !ok || got != tc.want || !strings.Contains(how, "header") {
			t.Errorf("header %q: %q %q %v, want %q", tc.line, got, how, ok, tc.want)
		}
	}
	// Frontmatter first; the header only for a file with no frontmatter block.
	if got, how, ok := s.StoryFileStatus("---\nstatus: review # note\n---\n" + hdr + "done\n"); !ok || got != "review" || how != "frontmatter" {
		t.Errorf("frontmatter: %q %q %v", got, how, ok)
	}
	if _, how, ok := s.StoryFileStatus("---\ntitle: x\n---\n" + hdr + "done\n"); ok || !strings.Contains(how, "carries no `status:`") {
		t.Errorf("a frontmatter block with no status fell through to the header: %q %v", how, ok)
	}
	if got, _, ok := s.StoryFileStatus("---\r\nstatus: done\r\n---\r\n"); !ok || got != "done" {
		t.Errorf("a CRLF story file: %q %v", got, ok)
	}
	if _, _, ok := s.StoryFileStatus("# nothing\n"); ok {
		t.Error("a file with no status gave one")
	}

	// The rewrite: an escape Go lacks is rewritten, one whose meaning differs is refused.
	if got, err := sprintGoPattern(`[(\u2014\u2192.,;]`); err != nil || got != `[(\x{2014}\x{2192}.,;]` {
		t.Errorf("the escape rewrite: %q %v", got, err)
	}
	for _, bad := range []string{`^\d+$`, `\w`, `a\b`} {
		if _, err := sprintGoPattern(bad); err == nil {
			t.Errorf("%q was taken; its meaning in Go is not the schema's", bad)
		}
	}
	if _, err := sprintGoPattern(`^status:[ \t]*([^#\s]+)$`); err != nil {
		t.Errorf("the status pattern was refused: %v", err)
	}
	// A schema with a key missing is refused, never patched with a pattern of our own.
	broken := strings.Replace(string(realSchema(t)), `"sprint_re"`, `"sprint_re_gone"`, 1)
	if broken == string(realSchema(t)) {
		t.Fatal("the control did not change the schema")
	}
	if _, err := sprintParseSchema([]byte(broken)); err == nil {
		t.Error("a schema with no sprint pattern parsed")
	}
	if got := s.StoriesDir(12); !strings.Contains(got, "s12") || strings.Contains(got, "{") {
		t.Errorf("the stories directory of sprint 12: %q", got)
	}
	if !reflect.DeepEqual(s.StatusFloor, []string{"status"}) {
		t.Errorf("the required entry fields: %v", s.StatusFloor)
	}
}

func TestSprintTopLevelKeys(t *testing.T) {
	s := schemaOf(t)
	for _, tc := range []struct {
		name, text string
		sprint     int
		has        bool
		status     string
		hasStatus  bool
	}{
		{"plain", "sprint: 7\nstatus: done\n", 7, true, "done", true},
		{"comments after the values", "sprint: 7   # seven\nstatus: in_progress # live\n", 7, true, "in_progress", true},
		{"leading zeros", "sprint: 007\nstatus: x\n", 7, true, "x", true},
		{"a close block is not the sprint", "sprint_6_housekeeping:\n  envelope_status: done\n  status: done\n  sprint: 6\n", 0, false, "", false},
		{"indented keys are not top-level", "  sprint: 3\n  status: done\n", 0, false, "", false},
		{"the first top-level line wins", "status: a\nsprint: 2\nstatus: b\nsprint: 9\n", 2, true, "a", true},
		{"CRLF", "sprint: 4\r\nstatus: done\r\n", 4, true, "done", true},
		{"not a number", "sprint: four\nstatus: done\n", 0, false, "done", true},
	} {
		f := sprintParseFile(s, []byte(tc.text))
		if f.Sprint != tc.sprint || f.HasSprint != tc.has || f.Status != tc.status || f.HasStatus != tc.hasStatus {
			t.Errorf("%s: sprint %d %v status %q %v", tc.name, f.Sprint, f.HasSprint, f.Status, f.HasStatus)
		}
	}
	f := sprintParseFile(s, []byte("sprint: 5\nname: \"a \\\"b\\\" \\\\ c\"\nvariant: full # v\nstatus: done\nvalidation_intensity: high\nplanned_close: 2030-01-02\nsprint_4_housekeeping:\n  envelope_status: done\n  closure_evidence: \"e\"\nsprint_5_housekeeping:\n  envelope_status: done\nstories:\n"))
	if f.Name != `a "b" \ c` || f.Variant != "full" || f.Intensity != "high" || f.PlannedClose != "2030-01-02" {
		t.Errorf("the scalars: %+v", f)
	}
	if len(f.Housekeeping) != 2 || f.Housekeeping[0].Sprint != 4 || f.Housekeeping[0].Fields["closure_evidence"] != "e" || len(f.Housekeeping[1].Fields) != 1 {
		t.Errorf("the close blocks, each ending at the next top-level key: %+v", f.Housekeeping)
	}
}

func TestSprintEntryParser(t *testing.T) {
	s := schemaOf(t)
	for _, tc := range []struct {
		name, text, state string
		keys              []string
	}{
		{"no block", "sprint: 3\n", SprintNoBlock, nil},
		{"comment only", "stories:\n  # later\n", SprintEmpty, nil},
		{"two-space", "stories:\n  a:\n    status: x\n  b:\n    status: y\n", SprintOK, []string{"a", "b"}},
		{"four-space", "stories:\n    a:\n        status: x\n    b:\n        status: y\n", SprintOK, []string{"a", "b"}},
		{"the list form", "stories:\n  - id: a\n    status: x\n", SprintNoEntries, nil},
		{"ends at the next top-level key", "stories:\n  a:\n    status: x\nother:\n  b:\n    status: y\n", SprintOK, []string{"a"}},
		{"a block scalar's lines are not keys", "stories:\n  a:\n    status: x\n    notes: |\n      deeper:\n      more: text\n  b:\n    status: y\n", SprintOK, []string{"a", "b"}},
	} {
		state, entries := sprintParseEntries(s, tc.text)
		var keys []string
		for _, e := range entries {
			keys = append(keys, e.Key)
		}
		if state != tc.state || !reflect.DeepEqual(keys, tc.keys) {
			t.Errorf("%s: %s %v, want %s %v", tc.name, state, keys, tc.state, tc.keys)
		}
	}
	_, entries := sprintParseEntries(s, "stories:\n  a:\n    status: \"done\"   # c\n    file: 'x y.md'\n")
	if entries[0].Fields["status"] != "done" || entries[0].Fields["file"] != "x y.md" || entries[0].Line != 2 {
		t.Errorf("the fields: %+v", entries[0])
	}
	for _, tc := range []struct {
		name, lines, state string
		ids                []string
	}{
		{"absent", "", sprintDeferAbsent, nil},
		{"empty list", "    deferred_acs: []\n", sprintDeferOK, nil},
		{"ids", "    deferred_acs: [AC5, AC-6.b]   # owed\n", sprintDeferOK, []string{"AC5", "AC-6.b"}},
		{"a block list", "    deferred_acs:\n      - AC5\n", sprintDeferMalformed, nil},
		{"a bare null", "    deferred_acs: null\n", sprintDeferMalformed, nil},
		{"a wrapped list", "    deferred_acs: [AC5,\n      AC6]\n", sprintDeferMalformed, nil},
		{"a token that is no id", "    deferred_acs: [AC 5]\n", sprintDeferMalformed, nil},
		{"misindented", "      deferred_acs: [AC5]\n", sprintDeferMalformed, nil},
		{"tab-indented", "\tdeferred_acs: [AC5]\n", sprintDeferMalformed, nil},
	} {
		_, entries := sprintParseEntries(s, "stories:\n  a:\n    status: done\n"+tc.lines)
		if len(entries) != 1 {
			t.Errorf("%s: %d entries", tc.name, len(entries))
			continue
		}
		state, ids, why := sprintDeferred(s, entries[0])
		if state != tc.state || !reflect.DeepEqual(ids, tc.ids) || (state == sprintDeferMalformed) != (why != "") {
			t.Errorf("%s: %s %v %q, want %s %v", tc.name, state, ids, why, tc.state, tc.ids)
		}
	}
}

func TestSprintResolveAndSelect(t *testing.T) {
	s := schemaOf(t)
	dir := s.StoriesDir(3)
	files := map[string]bool{}
	names := []string{"story-1-a.md", "story-10-b.md", "story-2-a.md", "story-2-b.md", "story-4.md", "story-4-1-903b-w.md", "story-5-x.md"}
	for _, n := range names {
		files[dir+"/"+n] = true
	}
	files["docs/elsewhere.md"] = true
	exists := func(p string) bool { return files[p] }
	list := func(d string) []string {
		if d == dir {
			return names
		}
		return nil
	}
	view := sprintViewRel(SprintImplementation)
	for _, tc := range []struct {
		name, key, declared, one string
		many                     int
	}{
		{"story-1 is never story-10", "story-3-1", "", dir + "/story-1-a.md", 0},
		{"the exact stem", "story-3-4", "", dir + "/story-4.md", 0},
		{"several is an ambiguity", "story-3-2", "", "", 2},
		{"none", "story-3-9", "", "", 0},
		{"declared by bare name", "anything", "story-5-x.md", dir + "/story-5-x.md", 0},
		{"declared from the root", "anything", "docs/elsewhere.md", "docs/elsewhere.md", 0},
		{"declared with another directory, found by its name", "anything", "old/place/story-5-x.md", dir + "/story-5-x.md", 0},
		{"a declared file that is gone falls to the key", "story-3-1", "gone.md", dir + "/story-1-a.md", 0},
	} {
		one, many := sprintResolve(sprintCandidates(s, "/tree", view, tc.key, tc.declared, 3), exists, list)
		if one != tc.one || len(many) != tc.many {
			t.Errorf("%s: %q %v, want %q and %d candidates", tc.name, one, many, tc.one, tc.many)
		}
	}

	entries := []sprintEntryNames{
		{Key: "story-3-1", Names: []string{"story-1-a.md"}},
		{Key: "story-324-4", Names: []string{"story-1-4-z.md"}},
		{Key: "story-3-4", Names: []string{"story-4.md"}},
		{Key: "story-3-4-1", Names: []string{"story-4-1-903b-w.md"}},
		{Key: "story-3-7"},
		{Key: "story-3-7-2"},
	}
	all := append(append([]string(nil), names...), "story-1-4-z.md")
	for _, tc := range []struct {
		arg   string
		keys  []string
		usage bool
	}{
		{"story-3-1", []string{"story-3-1"}, false},
		{"some/dir/story-1-a.md", []string{"story-3-1"}, false},
		{"1-4", []string{"story-324-4"}, false},
		{"1.4", []string{"story-324-4"}, false},
		{"4", []string{"story-3-4"}, false},     // story-4.md; never story-324-4, never story-4-1-…
		{"4-1", []string{"story-3-4-1"}, false}, // the slug 903b-w does not open with a number
		{"7", []string{"story-3-7"}, false},     // no file: by the key's index stem, entries with no file
		{"7-2", []string{"story-3-7-2"}, false},
		{"2", nil, true}, // two files
		{"99", []string{}, false},
		{"not an index!", nil, true},
	} {
		keys, usage := sprintSelect(tc.arg, 3, entries, all, dir)
		if (usage != "") != tc.usage || (!tc.usage && !reflect.DeepEqual(keys, tc.keys)) {
			t.Errorf("--story %s: %v %q, want %v", tc.arg, keys, usage, tc.keys)
		}
	}
	if got := SprintStemNames(3, []string{"story-3-3", "story-3-1-3", "story-S3-3", "story-3", ""}, "3"); !reflect.DeepEqual(got, []string{"story-3-3", "story-S3-3"}) {
		t.Errorf("stem names for index 3: %v", got)
	}
	if got := SprintStemNames(3, []string{"story-3-1-3", "story-3-1"}, "1"); !reflect.DeepEqual(got, []string{"story-3-1"}) {
		t.Errorf("stem names for index 1: %v", got)
	}
}

func TestSprintRewriteAndDeclaration(t *testing.T) {
	s := schemaOf(t)
	for _, tc := range []struct{ line, value, want string }{
		{"    status: draft          # hand note", "review", "    status: review          # hand note"},
		{"    status:draft", "review", "    status: review"},
		{"    title: old", "Fix: the thing", `    title: "Fix: the thing"`},
		{"    title: 'old # not a comment'", "new", "    title: new"},
		{"    title: old", "", `    title: ""`},
		{"    title: old", "- starts like a list", `    title: "- starts like a list"`},
		{"    title: old", "fix # 3", `    title: "fix # 3"`},
		{"    title: old", "fix\t# 3", "    title: \"fix\t# 3\""},
		{"    title: old\t# hand note", "fix\t#3", "    title: \"fix\t#3\"\t# hand note"},
		{"not a field line", "x", "not a field line"},
	} {
		got := sprintRewriteValue(tc.line, tc.value)
		if got != tc.want {
			t.Errorf("rewrite %q with %q: %q, want %q", tc.line, tc.value, got, tc.want)
			continue
		}
		if m := s.StoryFieldRE.FindStringSubmatch(got); m != nil && sprintStripValue(m[3]) != tc.value {
			t.Errorf("%q reads back as %q, not %q", got, sprintStripValue(m[3]), tc.value)
		}
	}
	// A value holding a double quote does not read back through the line reader, which takes no escapes:
	// that is the case the derive's read-back refusal exists for.
	quoted := sprintRewriteValue("    title: old", `Fix: say "hi"`)
	if m := s.StoryFieldRE.FindStringSubmatch(quoted); m == nil || sprintStripValue(m[3]) == `Fix: say "hi"` {
		t.Errorf("%q read back as itself; the read-back refusal has no subject", quoted)
	}
	for _, tc := range []struct {
		name, text, state string
		names             []string
	}{
		{"no block", "prose only\n", sprintDeclNone, nil},
		{"none", "```\n# c\nnone\n```\n", sprintDeclLiteral, nil},
		{"fields", "```\nfield: title\nfield: points\nfield: title\n```\n", sprintDeclOK, []string{"title", "points"}},
		{"malformed", "```\nfield: title\ntitle\n```\n", sprintDeclMalformed, nil},
		{"a bad name", "```\nfield: 9lives\n```\n", sprintDeclMalformed, nil},
	} {
		state, names, bad := sprintDeclaredFields(tc.text)
		if state != tc.state || !reflect.DeepEqual(names, tc.names) || (state == sprintDeclMalformed) != (len(bad) > 0) {
			t.Errorf("%s: %s %v %v", tc.name, state, names, bad)
		}
	}
	// Line endings and the last-newline state survive a split and a join.
	for _, raw := range []string{"a\r\nb\r\n", "a\nb", "a\rb\n", "", "a\n\r\nb\r"} {
		lines, ends := sprintSplit(raw)
		if got := sprintJoin(lines, ends); got != raw {
			t.Errorf("split and join of %q gave %q", raw, got)
		}
		if n := len(strings.Split(sprintFold(raw), "\n")); raw != "" && n != len(lines) && n != len(lines)+1 {
			t.Errorf("%q: %d lines split, %d folded", raw, len(lines), n)
		}
	}
	if got := sprintRestoreEnds("a\r\nb\r\nc", "a\nB\nc\n"); got != "a\r\nB\r\nc" {
		t.Errorf("restoring line endings: %q", got)
	}
}

func TestSprintRollPlanDecisions(t *testing.T) {
	view := func(name string, sprint int, status string) sprintRollView {
		raw := viewText(sprint, status)
		return sprintRollView{View: name, Path: "/t/" + sprintViewRel(name), Raw: []byte(raw), Text: raw, HasSprint: true, Sprint: sprint, HasStatus: true, Status: status,
			SlotDir: "/t/slot", DirKind: sprintAbsent,
			Slot: sprintSeen{Path: "/t/slot/f", Kind: sprintAbsent}, Legacy: sprintSeen{Path: "/t/legacy", Kind: sprintAbsent}, Bmad: sprintSeen{Path: "/t/slot/bmad", Kind: sprintAbsent}}
	}
	s, to4 := schemaOf(t), sprintRollAsk{Sprint: 4}
	// Half-rolled: the view already at the target is left, the one behind is completed.
	steps, refusals := sprintRollPlan(s, to4, []sprintRollView{view(SprintImplementation, 4, "in_progress"), view(SprintPlanning, 3, "done")})
	if refusals != nil || len(steps) != 1 || steps[0].View != SprintPlanning || steps[0].FreezeTo == "" {
		t.Fatalf("half-rolled: %v %v", steps, refusals)
	}
	// Not half-rolled: one view at the target, the other two behind.
	if _, refusals = sprintRollPlan(s, to4, []sprintRollView{view(SprintImplementation, 4, "in_progress"), view(SprintPlanning, 2, "done")}); len(refusals) != 1 || !strings.Contains(refusals[0][0], "disagree") {
		t.Fatalf("a view two behind beside one at the target: %v", refusals)
	}
	// Every refusal is named, not only the first.
	_, refusals = sprintRollPlan(s, to4, []sprintRollView{view(SprintImplementation, 5, "in_progress"), view(SprintPlanning, 3, "review")})
	if len(refusals) != 2 || !strings.Contains(refusals[0][0], "AHEAD") || !strings.Contains(refusals[1][0], "not closed") {
		t.Fatalf("two refusals: %v", refusals)
	}
	// Each refusal names its command whole.
	for _, want := range []string{"then re-run `scripts/ai-dlc/go/ai-dlc sprint roll --sprint 4`.", "`scripts/ai-dlc/go/ai-dlc sprint close` cannot close it"} {
		if said := strings.Join(append(append([]string(nil), refusals[0]...), refusals[1]...), "\n"); !strings.Contains(said, want) {
			t.Errorf("%q is not said: %s", want, said)
		}
	}
	unsaid := view(SprintPlanning, 3, "")
	unsaid.HasStatus = false
	_, without := sprintRollPlan(s, to4, []sprintRollView{unsaid})
	if len(without) != 1 || !strings.Contains(strings.Join(without[0], "\n"), "`scripts/ai-dlc/go/ai-dlc sprint close` closes it") {
		t.Errorf("a view with no status: %v", without)
	}
	if _, refused := sprintClosePlan(s, nil, 4, true, "e", "", "", ""); !strings.Contains(strings.Join(refused, "\n"), "(`scripts/ai-dlc/go/ai-dlc sprint roll --sprint 4`)") {
		t.Errorf("a close with no status file: %v", refused)
	}
	// Both at the target: nothing to do.
	if steps, refusals = sprintRollPlan(s, to4, []sprintRollView{view(SprintImplementation, 4, "x"), view(SprintPlanning, 4, "x")}); steps != nil || refusals != nil {
		t.Fatalf("both rolled: %v %v", steps, refusals)
	}
	// A file with a sprint key in the slot is a freeze whatever else it carries; one with none and a
	// planner's key is the planner's.
	if sprintIsBmadCopy(s, []byte("sprint: 3\ndevelopment_status:\n  a: done\n")) || !sprintIsBmadCopy(s, []byte("# c\ndevelopment_status:\n  a: done\n")) || sprintIsBmadCopy(s, []byte("  development_status:\n")) {
		t.Fatal("telling a planner's file from a freeze")
	}
}

func TestSprintPickTree(t *testing.T) {
	for _, tc := range []struct {
		name  string
		steps []sprintWalkStep
		want  string
	}{
		{"the nearest view", []sprintWalkStep{{Dir: "/a/b"}, {Dir: "/a", HasView: true}}, "/a"},
		{"the walk ends at the repository", []sprintWalkStep{{Dir: "/a/b", HasGit: true}, {Dir: "/a", HasView: true}}, "/root"},
		{"a view in the repository's own directory", []sprintWalkStep{{Dir: "/a/b", HasGit: true, HasView: true}}, "/a/b"},
		{"nothing", nil, "/root"},
	} {
		if got := sprintPickTree(tc.steps, "/root"); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
}

func TestSprintBatchAndHistory(t *testing.T) {
	out := []byte("abc blob 5\nhello\nHEAD:x missing\ndef tree 3\n\x00\x01\x02\n")
	objs, err := sprintBatchParse(out, 3, true)
	if err != nil || len(objs) != 3 || string(objs[0].Data) != "hello" || objs[1].Kind != "" || objs[2].Kind != "tree" {
		t.Fatalf("batch with content: %v %+v", err, objs)
	}
	if _, err := sprintBatchParse(out, 4, true); err == nil {
		t.Fatal("a short answer was taken as complete")
	}
	if objs, err = sprintBatchParse([]byte("abc blob 5\nHEAD:a b missing\n"), 2, false); err != nil || objs[0].Kind != "blob" || objs[1].Kind != "" {
		t.Fatalf("headers only: %v %+v", err, objs)
	}
	if got := sprintTreeNames([]byte("100644 blob aaa\td/x.md\x00040000 tree bbb\td/sub\x00100644 blob ccc\td/sub/y.md\x00"), "d"); !reflect.DeepEqual(got, []string{"x.md"}) {
		t.Fatalf("one level of a listing: %v", got)
	}
	for _, p := range []string{"", "../x", "/abs", "a\nb"} {
		if sprintRefPathOK(p) {
			t.Errorf("%q was taken as a path to ask a commit for", p)
		}
	}

	set := func(pairs ...SprintPair) map[SprintPair]bool {
		m := map[SprintPair]bool{}
		for _, p := range pairs {
			m[p] = true
		}
		return m
	}
	a, b, c, old := SprintPair{"k1", "a.md"}, SprintPair{"k2", "b.md"}, SprintPair{"k1x", "a.md"}, SprintPair{"o", "old.md"}
	steps := []sprintHistoryStep{
		{Commit: "c3", Cur: set(c, b), Prev: set(a, b)}, // a key renamed over an unchanged value
		{Commit: "c2", Cur: set(a, b), Prev: set(a)},    // b added
		{Commit: "born", Cur: set(a), Prev: set(old)},   // the roll: old retired, a added
	}
	files, pairs := sprintHistoryDecide(steps, "born", map[string]bool{"old.md": true})
	if !reflect.DeepEqual(files, []string{"a.md", "b.md"}) {
		t.Fatalf("files: %v", files)
	}
	if !reflect.DeepEqual(pairs, []SprintPair{a, c, b}) {
		t.Fatalf("pairs: %v", pairs)
	}
	// Without the roll filter the retired value is named: the filter is what removes it.
	if files, _ = sprintHistoryDecide(steps, "born", nil); !reflect.DeepEqual(files, []string{"a.md", "b.md", "old.md"}) {
		t.Fatalf("files with nothing retired: %v", files)
	}
}

func TestSprintEdgesDecide(t *testing.T) {
	s := schemaOf(t)
	place, err := s.StoriesPlace()
	if err != nil {
		t.Fatal(err)
	}
	dir := s.StoriesDir(3)
	e := func(key, file, needs string) sprintEdgeEntry {
		text := "---\nstatus: x\n"
		if needs != "" {
			text += "needs_tip: " + needs + "\n"
		}
		return sprintEdgeEntry{Key: key, Declared: file, Resolved: dir + "/" + file, Text: text + "---\n"}
	}
	// The branch comes from the predecessor's FILE, never from its key.
	edges, refusal := sprintEdgesDecide([]sprintEdgeEntry{e("alpha", "story-7-1-a.md", ""), e("beta", "story-7-2-b.md", "[alpha, 7.1]")}, place)
	if refusal != "" || len(edges) != 1 || edges[0] != (SprintEdge{Key: "beta", Pred: "alpha", Branch: "dev/sprint-3/story-7-1"}) {
		t.Fatalf("edges: %v %q", edges, refusal)
	}
	// A name two stories answer to.
	if _, refusal = sprintEdgesDecide([]sprintEdgeEntry{e("a", "story-7-1-a.md", ""), e("b", "story-7-1-b.md", ""), e("c", "story-7-3-c.md", "[7.1]")}, place); !strings.Contains(refusal, "more than one story") {
		t.Fatalf("a doubly resolved name: %q", refusal)
	}
	// A predecessor whose file gives no branch.
	if _, refusal = sprintEdgesDecide([]sprintEdgeEntry{e("a", "notes.md", ""), e("b", "story-7-2-b.md", "[a]")}, place); !strings.Contains(refusal, "has no file shaped") {
		t.Fatalf("a predecessor with no branch: %q", refusal)
	}
	// Nor does one below a directory of its own among the stories.
	deep := e("a", "sub/story-7-1-a.md", "")
	if _, refusal = sprintEdgesDecide([]sprintEdgeEntry{deep, e("b", "story-7-2-b.md", "[a]")}, place); !strings.Contains(refusal, "has no file shaped") {
		t.Fatalf("a predecessor in a directory below: %q", refusal)
	}
	// An entry with no resolved file declares no edge and is still a name.
	un := sprintEdgeEntry{Key: "ghost", Declared: "story-7-9-g.md"}
	if _, refusal = sprintEdgesDecide([]sprintEdgeEntry{un, e("b", "story-7-2-b.md", "[ghost]")}, place); !strings.Contains(refusal, "has no file shaped") {
		t.Fatalf("an unresolved predecessor: %q", refusal)
	}
}

// A story file of one number answers to `story-<M>` and `s<N>-<M>`, never to the bare number.
func TestSprintEdgesOneNumber(t *testing.T) {
	t.Parallel()
	place := StoriesPlace{"plan/s{sprint}/stories", "{sprint}"}
	entry := func(key, file, needs string) sprintEdgeEntry {
		p := "plan/s7/stories/" + file
		text := ""
		if needs != "" {
			text = "---\nneeds_tip: " + needs + "\n---\n"
		}
		return sprintEdgeEntry{Key: key, Declared: file, Resolved: p, Text: text}
	}
	pred := entry("a", "story-1-greet.md", "")
	for _, name := range []string{"story-1", "s7-1"} {
		edges, refusal := sprintEdgesDecide([]sprintEdgeEntry{pred, entry("b", "story-2-b.md", "["+name+"]")}, place)
		if refusal != "" || len(edges) != 1 || edges[0].Branch != "dev/sprint-7/story-1" {
			t.Errorf("%s: %+v %q", name, edges, refusal)
		}
	}
	if _, refusal := sprintEdgesDecide([]sprintEdgeEntry{pred, entry("b", "story-2-b.md", "[1]")}, place); !strings.Contains(refusal, "resolves to no story") {
		t.Errorf("a bare number: %q", refusal)
	}
}
