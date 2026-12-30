package record

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// renameEdit makes a hand edit when a file is moved: between the look at everything and the writes.
type renameEdit struct {
	base.FS
	edit, with string
}

func (f *renameEdit) Rename(from, to string) error {
	if err := os.WriteFile(f.edit, []byte(f.with), 0o644); err != nil {
		return err
	}
	return f.FS.Rename(from, to)
}

func (x *tw) roll(exit int, args ...string) (out, errOut string) {
	x.t.Helper()
	r, out, errOut := x.run(SprintRollVerb, args...)
	wantExit(x.t, r, exit, out, errOut)
	return out, errOut
}

// holds compares files byte for byte; a file whose text is "" is not there.
func (x *tw) holds(want map[string]string) {
	x.t.Helper()
	for rel, text := range want {
		if text == "" {
			if x.exists(rel) {
				x.t.Fatalf("%s is there: %q", rel, x.get(rel))
			}
		} else if got := x.get(rel); got != text {
			x.t.Fatalf("%s:\n%q\nwant\n%q", rel, got, text)
		}
	}
}

func TestSprintRollKeep(t *testing.T) {
	const freeze, view = sprintKeepFreeze, sprintKeepView
	for _, tc := range []struct {
		vals map[string]string
		impl string
		plan string
		ok   bool
	}{
		{map[string]string{}, "", "", true},
		{map[string]string{freeze: "planning"}, "", freeze, true},
		{map[string]string{view: "planning,implementation"}, view, view, true},
		{map[string]string{freeze: "implementation", view: "planning"}, freeze, view, true},
		{map[string]string{freeze: "implementation", view: "implementation"}, "", "", false},
		{map[string]string{freeze: "planning,planning"}, "", "", false},
		{map[string]string{view: ""}, "", "", false},
		{map[string]string{view: "planning,"}, "", "", false},
		{map[string]string{view: "Planning"}, "", "", false},
	} {
		keep, ok := sprintRollKeep(tc.vals)
		if ok != tc.ok || ok && (keep[SprintImplementation] != tc.impl || keep[SprintPlanning] != tc.plan) {
			t.Errorf("%v: %v %v", tc.vals, keep, ok)
		}
	}
	x := newWorld(t)
	if _, errOut := x.roll(2, "--sprint", "4", "--keep-view", "planing"); !strings.Contains(errOut, "[--keep-freeze <view[,view]>]") || x.exists(implView) {
		t.Fatalf("a name that is no view: %s", errOut)
	}
}

// A roll over a sprint that is not closed prints the close whole: typed, and then the roll, it ends at the new sprint, and a
// close block that stood loses nothing it recorded.
func TestSprintRollNotClosedIsFollowed(t *testing.T) {
	const done = "sprint: 3\nstatus: done\nstories:\n"
	open := strings.Replace(done, "done", "in_progress", 1)
	block := func(evidence, more string) string {
		return "sprint_3_housekeeping:\n  envelope_status: done\n  closure_evidence: \"" + evidence + "\"\n" + more
	}
	full := block(`it's \"done\"`, "  closed_at: 2026-12-31\n  retro_doc: docs/retro 3.md\n")
	for _, tc := range []struct {
		name, impl, plan string
		closed           string // each view between the close and the roll
		says             string
	}{
		{name: "no block", impl: open, plan: open, closed: done + block("the merge", "")},
		{name: "a block in one view", impl: open + full, plan: open, closed: done + full, says: "repeats the close block"},
		{name: "a block in the view that is closed", impl: open, plan: done + full, closed: done + full, says: "repeats the close block"},
		{name: "two blocks that differ", impl: open + full, plan: open + block("other", ""), closed: done + full, says: "reads otherwise and is replaced too"},
		{name: "another sprint's block", impl: open + strings.Replace(full, "sprint_3", "sprint_2", 1), plan: open + strings.Replace(full, "sprint_3", "sprint_2", 1),
			closed: done + strings.Replace(full, "sprint_3", "sprint_2", 1) + block("the merge", "")},
		{name: "a block with no evidence", impl: open + block("", "  closed_at: 2026-12-31\n"), plan: open, closed: done + block("the merge", "  closed_at: 2026-12-31\n")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := newWorld(t)
			x.put(implView, tc.impl)
			x.put(planView, tc.plan)
			_, errOut := x.roll(1, "--sprint", "4", "--root", x.w.Root)
			x.holds(map[string]string{implView: tc.impl, planView: tc.plan})
			wantHas(t, "stderr", errOut, tc.says)
			cmd := typedOf(t, SprintCloseVerb, errOut, "<what proves the sprint closed>", "the merge")[0]
			if !strings.Contains(strings.Join(cmd, " "), "--root "+x.w.Root) {
				t.Fatalf("the tree is not named: %q", cmd)
			}
			r, out, closeErr := x.run(SprintCloseVerb, cmd...)
			wantExit(t, r, 0, out, closeErr)
			x.holds(map[string]string{implView: tc.closed, planView: tc.closed})
			x.roll(0, "--sprint", "4")
			next := sprintEnvelope(4, "", "", "")
			x.holds(map[string]string{implView: next, planView: next,
				sprintSlotRel(SprintImplementation, 3): tc.closed, sprintSlotRel(SprintPlanning, 3): tc.closed})
		})
	}
	// Where the close would refuse every call, no command is printed.
	for says, plan := range map[string]string{
		"the views stand on different sprints":  "sprint: 2\nstatus: done\n",
		"cannot close it: no `sprint:` line":    "status: done\n",
		"closes it once each view has a status": "sprint: 3\n",
	} {
		x := newWorld(t)
		x.put(implView, open)
		x.put(planView, plan)
		_, errOut := x.roll(1, "--sprint", "4")
		wantHas(t, "stderr", errOut, says)
		if strings.Contains(errOut, "sprint close --") {
			t.Fatalf("a close that is refused is printed: %s", errOut)
		}
		if r, _, _ := x.run(SprintCloseVerb, "--sprint", "3", "--evidence", "e"); r.Exit != 1 {
			t.Fatalf("%s: the close was taken", says)
		}
		x.holds(map[string]string{implView: open, planView: plan})
	}
}

// A freeze that differs: each command that the refusal prints is typed to the end.
func TestSprintRollFreezeThatDiffersIsFollowed(t *testing.T) {
	closed := viewText(3, "done")
	edited, other := closed+"# by hand\n", closed+"# other\n"
	implSlot, planSlot := sprintSlotRel(SprintImplementation, 3), sprintSlotRel(SprintPlanning, 3)
	implOld := sprintLegacyRel(SprintImplementation, 3)
	words := []string{"--sprint", "4", "--name", "it's four", "--variant", "full", "--intensity", "high"}
	next := sprintEnvelope(4, "it's four", "full", "high")
	const both = "Each view may stand under the other flag"
	for _, tc := range []struct {
		name string
		seed map[string]string
		args []string
		// The files after each printed command, beside the two views at the new sprint.
		want   []map[string]string
		says   string
		silent string
	}{
		{name: "the slot", seed: map[string]string{implSlot: edited}, silent: both, want: []map[string]string{
			{implSlot: edited, planSlot: closed, implOld: ""}, {implSlot: closed, planSlot: closed, implOld: ""}}},
		{name: "the old spelling", seed: map[string]string{implOld: edited}, want: []map[string]string{
			{implSlot: "", planSlot: closed, implOld: edited}, {implSlot: "", planSlot: closed, implOld: closed}}},
		{name: "two views", seed: map[string]string{implSlot: edited, planSlot: other}, says: both, want: []map[string]string{
			{implSlot: edited, planSlot: other}, {implSlot: closed, planSlot: closed}}},
		{name: "two views, one answered", seed: map[string]string{implSlot: edited, planSlot: other}, args: []string{"--keep-freeze", "implementation"}, silent: both, want: []map[string]string{
			{implSlot: edited, planSlot: other}, {implSlot: edited, planSlot: closed}}},
		{name: "a freeze that is not closed", seed: map[string]string{implSlot: viewText(3, "review")}, args: []string{"--keep-freeze", "implementation"}, says: "only --keep-view settles it",
			want: []map[string]string{{implSlot: closed, planSlot: closed}}},
		{name: "a freeze of another sprint", seed: map[string]string{implSlot: viewText(2, "done")}, says: "only --keep-view", want: []map[string]string{{implSlot: closed, planSlot: closed}}},
		{name: "a freeze whose number does not read", seed: map[string]string{implSlot: "sprint: 99999999999999999999\nstatus: done\n"}, says: "only --keep-view", want: []map[string]string{{implSlot: closed}}},
		{name: "one freeze may stay and one may not", seed: map[string]string{implSlot: "x", planSlot: other}, silent: both, want: []map[string]string{
			{implSlot: closed, planSlot: other}, {implSlot: closed, planSlot: closed}}},
		{name: "a flag for a view with no freeze", args: []string{"--keep-view", "planning"}, says: "sprint 3 has no freeze at", want: []map[string]string{{implSlot: closed, planSlot: closed}}},
		{name: "that beside one that differs", seed: map[string]string{implSlot: edited}, args: []string{"--keep-freeze", "planning"}, says: "has no freeze at", want: []map[string]string{
			{implSlot: edited, planSlot: closed}, {implSlot: closed, planSlot: closed}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for i, want := range tc.want {
				x := newWorld(t)
				before := map[string]string{implView: closed, planView: closed}
				for rel, text := range tc.seed {
					before[rel] = text
				}
				for rel, text := range before {
					x.put(rel, text)
				}
				_, errOut := x.roll(1, append(append(append([]string{}, words...), tc.args...), "--root", x.w.Root)...)
				x.holds(before)
				wantHas(t, "stderr", errOut, tc.says)
				if tc.silent != "" && strings.Contains(errOut, tc.silent) {
					t.Fatalf("stderr holds %q: %s", tc.silent, errOut)
				}
				cmds := typedOf(t, SprintRollVerb, errOut, "", "")
				if len(cmds) != len(tc.want) {
					t.Fatalf("%d commands, want %d: %q", len(cmds), len(tc.want), cmds)
				}
				out, _ := x.roll(0, cmds[i]...)
				want[implView], want[planView] = next, next
				x.holds(want)
				for rel, was := range tc.seed {
					if strings.Contains(out, x.abs(rel)+" (the freeze that differed is replaced)") != (x.get(rel) != was) {
						t.Fatalf("%s: %s", rel, out)
					}
				}
				// On the finished tree the same call is the no-op.
				out, _ = x.roll(0, cmds[i]...)
				wantHas(t, "the second run", out, "already at sprint 4 (no-op)")
				x.holds(want)
			}
		})
	}
	// Two views, two answers.
	x := newWorld(t)
	for rel, text := range map[string]string{implView: closed, planView: closed, implSlot: edited, planSlot: other} {
		x.put(rel, text)
	}
	x.roll(0, "--sprint", "4", "--keep-view", "implementation", "--keep-freeze", "planning")
	x.holds(map[string]string{implSlot: closed, planSlot: other, implView: sprintEnvelope(4, "", "", ""), planView: sprintEnvelope(4, "", "", "")})
}

func TestSprintRollKeepViewRerunAndLooks(t *testing.T) {
	closed := viewText(3, "done")
	edited, next := closed+"# by hand\n", sprintEnvelope(4, "", "", "")
	implSlot, planSlot := sprintSlotRel(SprintImplementation, 3), sprintSlotRel(SprintPlanning, 3)
	implOld := sprintLegacyRel(SprintImplementation, 3)
	args := []string{"--sprint", "4", "--keep-view", "implementation,planning"}
	seed := func(more map[string]string) *tw {
		x := newWorld(t)
		x.put(implView, closed)
		x.put(planView, closed)
		for rel, text := range more {
			x.put(rel, text)
		}
		return x
	}
	// A failure at each write; the same call then completes the roll.
	for _, fail := range []string{planSlot, implView, planView} {
		x := seed(map[string]string{implSlot: edited, planSlot: edited})
		real := x.w.FS
		x.w.FS = &failFS{FS: real, fail: fail}
		_, errOut := x.roll(2, args...)
		wantHas(t, "stderr", errOut, "(the freeze that differed is replaced)")
		x.w.FS = real
		x.roll(0, args...)
		x.holds(map[string]string{implView: next, planView: next, implSlot: closed, planSlot: closed})
	}
	// The old spelling beside a planner's file that is moved: the freeze is looked at before it is replaced.
	const bmad = "development_status:\n  epic-1: done\n"
	x := seed(map[string]string{implSlot: bmad, implOld: edited})
	x.w.FS = &renameEdit{FS: x.w.FS, edit: x.abs(implOld), with: edited + "# now\n"}
	_, errOut := x.roll(2, "--sprint", "4", "--keep-view", "implementation")
	wantHas(t, "stderr", errOut, x.abs(implOld)+" changed while this ran")
	x.holds(map[string]string{implView: closed, planView: closed, implOld: edited + "# now\n"})
	x = seed(map[string]string{implSlot: bmad, implOld: edited})
	x.roll(0, "--sprint", "4", "--keep-view", "implementation")
	x.holds(map[string]string{implView: next, implSlot: "", implOld: closed, sprintBmadRel(SprintImplementation, 3): bmad})
	// No view: a flag is not passed over by the creation.
	y := newWorld(t)
	_, errOut = y.roll(1, "--sprint", "4", "--keep-view", "implementation")
	wantHas(t, "stderr", errOut, "the tree has no such view")
	y.roll(0, typedOf(t, SprintRollVerb, errOut, "", "")[0]...)
	y.holds(map[string]string{implView: next, planView: ""})
}

// A list that close cannot read is replaced by the command that close prints, once for a story that has it in both views.
func TestSprintCloseUnreadableListIsFollowed(t *testing.T) {
	fixed := setHead + strings.Replace(setOne, "review\n", "review\n    deferred_acs: [AC5]\n", 1)
	inPlace := setHead + setOne + "    deferred_acs: [AC5]\n"
	for name, tc := range map[string]struct{ list, want string }{
		"no list":              {"    deferred_acs: AC7\n", inPlace},
		"a word that is no id": {"    deferred_acs: [AC7, a b]\n", inPlace},
		"over two lines":       {"    deferred_acs: [AC7,\n      AC8]\n", inPlace},
		"a block list":         {"    deferred_acs:\n      - AC7\n", inPlace},
		"no value":             {"    deferred_acs:\n", inPlace},
		"too deep":             {"      deferred_acs: [AC7]\n", fixed},
		"at a tab":             {"\tdeferred_acs: [AC7]\n", fixed},
	} {
		t.Run(name, func(t *testing.T) {
			x := setTree(t)
			was := setHead + setOne + tc.list
			x.put(implView, was)
			x.put(planView, was)
			r, out, errOut := x.run(SprintCloseVerb, "--evidence", "e")
			wantExit(t, r, 1, out, errOut)
			x.both(was)
			cmds := typedOf(t, SprintSetVerb, errOut, "<ids>", "AC5")
			if len(cmds) != 1 || sprintIn(cmds[0], "--root") || !strings.Contains(strings.Join(cmds[0], " "), "--sprint 3") {
				t.Fatalf("%q", cmds)
			}
			x.set(0, cmds[0]...)
			x.both(tc.want)
			// The list reads now: close names the id and prints no command.
			r, out, errOut = x.run(SprintCloseVerb, "--evidence", "e")
			wantExit(t, r, 1, out, errOut)
			wantHas(t, "stderr", errOut, "deferred_acs AC5")
			if strings.Contains(errOut, "sprint set") || strings.Contains(errOut, "nreadable") {
				t.Fatalf("no list is unreadable: %s", errOut)
			}
		})
	}
}

// The command names the tree that close was asked for, and two stories get two commands.
func TestSprintCloseUnreadableListKeepsItsTree(t *testing.T) {
	const other = "work tree's/"
	x := newWorld(t)
	was := setHead + setOne + "    deferred_acs: AC7\n" + setTwo + "    deferred_acs: [AC8,\n"
	lead := setHead + setOne
	for _, v := range []string{implView, planView} {
		x.put(v, lead)
		x.put(other+v, was)
	}
	x.put(other+x.storyRel(3, setFile), storyText("review"))
	x.put(other+x.storyRel(3, "story-2-b.md"), storyText("done"))
	r, out, errOut := x.run(SprintCloseVerb, "--evidence", "e", "--root", x.abs(strings.TrimSuffix(other, "/")))
	wantExit(t, r, 1, out, errOut)
	cmds := typedOf(t, SprintSetVerb, errOut, "<ids>", "none")
	if len(cmds) != 2 {
		t.Fatalf("%d commands: %s", len(cmds), errOut)
	}
	for _, c := range cmds {
		x.set(0, c...)
	}
	x.both(lead)
	want := setHead + setOne + "    deferred_acs: []\n" + setTwo + "    deferred_acs: []\n"
	x.holds(map[string]string{other + implView: want, other + planView: want})
}

// A view with no sprint number or no status: the printed line, put where the text says, lets the same call through.
func TestSprintMissingLineIsFollowed(t *testing.T) {
	const noSprint, noStatus = "status: done\nstories:\n", "sprint: 3\nstories:\n"
	closing := []string{SprintCloseVerb, "--evidence", "e"}
	planning := []string{SprintSetVerb, "--planned-close", setTime}
	for _, tc := range []struct {
		name, impl, plan string
		args             []string
		line             string
	}{
		{"close, the other view knows", viewText(3, "done", ""), noSprint, closing, "sprint: 3"},
		{"close, the call knows", noSprint, "", append(closing, "--sprint", "3"), "sprint: 3"},
		{"close, nothing knows", noSprint, "", closing, "sprint: <N>"},
		{"close, a number that is none", "sprint: x\n" + noSprint, "", closing, "sprint: <N>"},
		{"close, no status", noStatus, "", closing, "status: in_progress"},
		{"close, an empty status", "sprint: 3\nstatus:\nstories:\n", "", closing, "status: in_progress"},
		{"set, the other view knows", noSprint, viewText(3, "done", ""), planning, "sprint: 3"},
		{"set, the call knows", noSprint, "", append(planning, "--sprint", "3"), "sprint: 3"},
		{"set, nothing knows", noSprint, "", planning, "sprint: <N>"},
		{"set, no status", noStatus, "", planning, "status: in_progress"},
		{"roll, the other view knows", viewText(3, "done", ""), noSprint, []string{SprintRollVerb, "--sprint", "4"}, "sprint: 3"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := newWorld(t)
			before := map[string]string{implView: tc.impl, planView: tc.plan}
			for rel, text := range before {
				if text != "" {
					x.put(rel, text)
				}
			}
			r, out, errOut := x.run(tc.args[0], tc.args[1:]...)
			wantExit(t, r, 1, out, errOut)
			x.holds(before)
			_, after, ok := strings.Cut(errOut, ". Write this line there, above `stories:`, over any other `")
			field, _, _ := strings.Cut(after, "`")
			lines := strings.Split(after, "\n")
			if !ok || len(lines) < 3 || lines[1] != tc.line || !strings.HasSuffix(lines[2], "Then make the same call again.") {
				t.Fatalf("%s", errOut)
			}
			at := implView
			if strings.Contains(errOut, "margin of "+x.abs(planView)) {
				at = planView
			}
			var fixed []string
			for _, ln := range strings.Split(before[at], "\n") {
				if ln == "stories:" {
					fixed = append(fixed, strings.ReplaceAll(lines[1], "<N>", "3"))
				}
				if !strings.HasPrefix(ln, field) {
					fixed = append(fixed, ln)
				}
			}
			x.put(at, strings.Join(fixed, "\n"))
			r, out, errOut = x.run(tc.args[0], tc.args[1:]...)
			wantExit(t, r, 0, out, errOut)
		})
	}
}

// Only a value that reads back whole is repeated; for every other the reader is sent to its line, and what close has no
// place for is named.
func TestSprintClosedAt(t *testing.T) {
	const ev = "closure_evidence"
	for _, tc := range []struct {
		name, fields string
		whole        string // the evidence, or closed_at where the row has one
		torn         string // the fields that are not repeated
		lost         string
		status       string
	}{
		{name: "plain", fields: "  closure_evidence: PR 12 merged, it's #1\n", torn: ev},
		{name: "plain, a # inside a word", fields: "  closure_evidence: PR#12 merged\n", whole: "PR#12 merged"},
		{name: "plain, cut at a #", fields: "  closure_evidence: PRs #12 and #13 merged\n", torn: ev},
		{name: "double quotes over a #", fields: "  closure_evidence: \"PRs #12 \\\"x\\\" \\\\ y\"\n", whole: `PRs #12 "x" \ y`},
		{name: "double quotes, another escape", fields: "  closure_evidence: \"a\\nb\"\n", torn: ev},
		{name: "double quotes, a comment", fields: "  closure_evidence: \"a\" # b\n", torn: ev},
		{name: "double quotes never closed", fields: "  closure_evidence: \"a\n", torn: ev},
		{name: "single quotes", fields: "  closure_evidence: 'a #b'\n", whole: "a #b"},
		{name: "single quotes, one inside", fields: "  closure_evidence: 'it''s'\n", torn: ev},
		{name: "a lone quote", fields: "  closure_evidence: '\n", torn: ev},
		{name: "a literal block", fields: "  closure_evidence: |\n    a\n\n    b: c\n", torn: ev},
		{name: "a folded block", fields: "  closure_evidence: >-\n    a\n", torn: ev},
		{name: "over two lines", fields: "  closure_evidence: a\n    b\n", torn: ev},
		{name: "over two lines, the second like a field", fields: "  closure_evidence: a\n    b: c\n", torn: ev},
		{name: "a list under it", fields: "  closure_evidence:\n  - a\n", torn: ev},
		{name: "a control character", fields: "  closure_evidence: a\tb\n", torn: ev},
		{name: "twice", fields: "  closure_evidence: a\n  closure_evidence: b\n", torn: ev},
		{name: "a date with a comment", fields: "  closed_at: 2026-12-31 # x\n", torn: "closed_at"},
		{name: "a path that can only stand in quotes", fields: "  retro_doc: \"a #b\"\n", torn: "retro_doc"},
		{name: "a field that close does not know", fields: "  closure_evidence: a\n  pr: 12\n    # c\n", whole: "a", lost: "`pr:` on line 5, line 6, a comment,"},
		{name: "a comment beside the status", fields: "  envelope_status: done # x\n  closure_evidence: a\n", whole: "a", status: "`envelope_status: done # x` on line 4"},
		{name: "another status", fields: "  envelope_status: abandoned\n  closure_evidence: a\n", whole: "a", status: "`envelope_status: abandoned` on line 4"},
		{name: "done, in quotes", fields: "  envelope_status: \"done\"\n  closure_evidence: a\n", whole: "a"},
		{name: "a key with a dash", fields: "  closure_evidence: a\n  pr-url: x\n  closed_at: 2026-12-31 # x\n", whole: "a", torn: "closed_at", lost: "line 5, a field,"},
		{name: "a key in quotes", fields: "  closure_evidence: a\n  \"pr\": x\n", whole: "a", lost: "line 5, a field,"},
		{name: "a key that begins with a digit, and what it holds", fields: "  closure_evidence: a\n  2nd:\n    x: y\n", whole: "a", lost: "line 5, a field,, line 6"},
		{name: "such a key first", fields: "  pr-url: x\n  closure_evidence: a\n", whole: "a", lost: "line 4, a field,"},
		{name: "text that goes on at the field's indent", fields: "  closure_evidence: a\n  and b\n", torn: ev},
		{name: "text or a key", fields: "  closure_evidence: a\n  and this: b\n", torn: ev, lost: "line 5"},
	} {
		c := sprintClosedAt("p", "sprint: 3\nstatus: x\nsprint_3_housekeeping:\n"+tc.fields+"stories:\n", 3)
		if c.Whole[ev] != tc.whole || strings.Join(sprintSortedKeysOf(c.Torn), " ") != tc.torn || strings.Join(c.Lost, ", ") != tc.lost || strings.Join(c.Status, ", ") != tc.status {
			t.Errorf("%s: %+v", tc.name, c)
		}
	}
}

// The close that a refused roll prints over evidence it cannot repeat says where that stands, and loses nothing once the
// reader has filled it in.
func TestSprintRollTornCloseBlockIsFollowed(t *testing.T) {
	for name, tc := range map[string]struct{ field, says, blank, written string }{
		"cut at a #":        {"  envelope_status: done\n  closure_evidence: PRs #12 and #13 merged\n", "line 6, cannot be repeated as it stands", "<closure_evidence>", "PRs #12 and #13 merged"},
		"a block":           {"  envelope_status: done\n  closure_evidence: |\n    PRs #12\n    and #13\n", "line 6, cannot be repeated as it stands", "<closure_evidence>", "PRs #12 and #13"},
		"in quotes":         {"  envelope_status: done\n  closure_evidence: \"PRs #12\"\n", "The command repeats the close block", "<none>", "PRs #12"},
		"another status":    {"  envelope_status: abandoned\n  closure_evidence: \"PRs #12\"\n", "`envelope_status: abandoned` on line 5 of ", "<none>", "PRs #12"},
		"a key with a dash": {"  envelope_status: done\n  closure_evidence: \"PRs #12\"\n  pr-url: x\n", "The close drops line 7, a field, of ", "<none>", "PRs #12"},
		"a field more":      {"  envelope_status: done\n  closure_evidence: \"PRs #12\"\n  pr: 12\n", "The close drops `pr:` on line 7 of ", "<none>", "PRs #12"},
	} {
		t.Run(name, func(t *testing.T) {
			x := newWorld(t)
			const open = "sprint: 3\nstatus: review\nstories:\n"
			was := open + "sprint_3_housekeeping:\n" + tc.field
			x.put(implView, was)
			_, errOut := x.roll(1, "--sprint", "4")
			x.holds(map[string]string{implView: was})
			wantHas(t, "stderr", errOut, tc.says)
			if strings.Contains(errOut, "The command repeats the close block") != (name == "in quotes") {
				t.Fatalf("%s", errOut)
			}
			cmd := typedOf(t, SprintCloseVerb, errOut, tc.blank, tc.written)[0]
			if !sprintIn(cmd, tc.written) {
				t.Fatalf("%q", cmd)
			}
			r, out, closeErr := x.run(SprintCloseVerb, cmd...)
			wantExit(t, r, 0, out, closeErr)
			x.holds(map[string]string{implView: strings.Replace(open, "review", "done", 1) +
				"sprint_3_housekeeping:\n  envelope_status: done\n  closure_evidence: \"" + tc.written + "\"\n"})
			x.roll(0, "--sprint", "4")
		})
	}
}
