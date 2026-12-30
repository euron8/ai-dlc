package gate

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// typed runs the one command of a verb that a refusal prints on a line of its own, by the words a shell makes of it,
// from the project's root.
func (b *transitionBed) typed(said, verb string) {
	b.t.Helper()
	ran := 0
	for _, l := range strings.Split(said, "\n") {
		line, is := strings.CutPrefix(l, "    "+Command(verb)+" ")
		if !is {
			continue
		}
		ran++
		cut := b.w.Run(base.Cmd{Argv: []string{"bash", "-c", `printf '%s\0' ` + line}})
		words := strings.Split(strings.TrimSuffix(string(cut.Stdout), "\x00"), "\x00")
		if r := base.Call(b.w, verb, words...); r.Exit != 0 || r.Status != "" {
			b.t.Fatalf("%s: %+v\n%s%s", l, r, r.Printed, r.PrintedErr)
		}
	}
	if ran != 1 {
		b.t.Fatalf("%d commands of %s in\n%s", ran, verb, said)
	}
}

// What gate 3 says of a story's entry in the two views of its worktree, and what mends it: the commands of the refusal, taken
// in their order to the end, make both views right, touch nothing on the lead checkout, and at the commit of them the gate
// passes. The derive alone does it only for a wrong status.
func TestTransitionThreeStatusMended(t *testing.T) {
	b := newTransitionBed(t)
	derive := transitionRules[record.SprintDeriveVerb]
	b.ready()
	transitionRules[record.SprintDeriveVerb] = derive
	dir, err := record.SprintStoriesDir(b.w, 7)
	if err != nil {
		t.Fatal(err)
	}
	story := dir + "/story-1-1-a.md"
	const key = "status: " // of the head and of an entry
	views := []string{strings.TrimPrefix(record.SprintViewPath("", record.SprintImplementation), "/"), strings.TrimPrefix(record.SprintViewPath("", record.SprintPlanning), "/")}
	view := func(entry string) string {
		return "sprint: 7\n" + key + "in_progress\nstories:\n  two:\n    " + key + "done\n    file: story-1-2-b.md\n" + entry
	}
	files := []string{story, transitionStatus + transitionDone, dir + "/story-1-2-b.md", "---\n" + key + "done\n---\n"}
	b.commit(files...)
	for i := 0; i < len(files); i += 2 {
		b.put(b.w.Root+"/"+files[i], files[i+1])
	}
	args := b.threeArgs("1")
	for i := range args {
		if args[i] == transitionStory {
			args[i] = story
		}
	}
	entry := func(fields string) string { return "  story-7-1-1:\n" + fields + "    file: " + story + "\n" }
	right, wrong, none := entry("    "+key+"review\n"), entry("    "+key+"dev\n"), entry("")
	remedy := (&transitionRun{tree: b.tree, ask: transitionAsk{Index: "1-1", Gate: "3", Sprint: "7", Story: story, Base: b.base}}).statusRemedy()

	for _, c := range []struct {
		name       string
		impl, plan string   // the entry in each view of the worktree
		lead       string   // and in both of the lead checkout
		says       []string // what the refusal says; none for a gate that passes
		logs       string   // what its plan says then
		derived    int      // the exit of the derive alone
		alone      bool     // and whether it mends both views
	}{
		{"a wrong status in both", wrong, wrong, right, []string{"DRIFT"}, "", 0, true},
		{"missing from the planning view", right, "", right, []string{"NO ENTRY [planning]"}, "", 0, false},
		{"missing from the implementation view", "", right, right, []string{"NO ENTRY [implementation]"}, "", 0, false},
		{"missing from one, wrong in the other", wrong, "", right, []string{"DRIFT", "NO ENTRY [planning]"}, "", 0, false},
		{"no status in one", right, none, right, []string{"COMPARED NOTHING"}, "", 1, false},
		{"no status in either", none, none, right, []string{"COMPARED NOTHING"}, "", 1, false},
		{"missing from both, on the lead checkout", "", "", right, nil, "SKIP reason=story-absent", 1, false},
		{"missing everywhere", "", "", "", []string{"selects no entry in " + b.tree + " nor in the lead checkout"}, "", 1, false},
	} {
		was := []string{view(c.impl), view(c.plan)}
		for _, p := range views {
			b.put(b.w.Root+"/"+p, view(c.lead))
		}
		mended := func() bool {
			t.Helper()
			n := 0
			for _, p := range views {
				got, err := os.ReadFile(b.tree + "/" + p)
				if err != nil {
					t.Fatal(err)
				}
				if string(got) == view(right) {
					n++
				}
			}
			return n == 2
		}
		b.write(views[0], was[0], views[1], was[1])
		alone := base.Call(b.w, record.SprintDeriveVerb, "--root", b.tree, "--sprint", "7", "--story", story)
		if alone.Exit != c.derived || mended() != c.alone {
			t.Errorf("%s: the derive alone: exit %d, both right %v", c.name, alone.Exit, mended())
		}

		b.commit(views[0], was[0], views[1], was[1])
		said := remedy // for a gate that passes, what it would have said
		if c.says == nil {
			if p := b.pass(args...); c.logs != "" {
				transitionHas(t, c.name, p.All("gate-log"), c.logs)
			}
		} else {
			b.stops(c.name, 1, append([]string{"REFUSED check-5", "at the new sha\n"}, c.says...), args...)
			_, _, said = b.run(args...)
		}
		b.typed(said, record.SprintSetVerb)
		b.typed(said, record.SprintDeriveVerb)
		if !mended() {
			t.Errorf("%s: the two commands did not make both views right", c.name)
		}
		for _, p := range views {
			if got, err := os.ReadFile(b.w.Root + "/" + p); err != nil || string(got) != view(c.lead) {
				t.Errorf("%s: %s of the lead checkout moved: %v\n%s", c.name, p, err, got)
			}
		}
		b.commit()
		b.pass(args...)
	}
}

// A path that a shell would cut is one word of each command.
func TestTransitionStatusRemedyWords(t *testing.T) {
	r := &transitionRun{tree: "/a b/it's", ask: transitionAsk{Index: "1-1", Gate: "3", Sprint: "7", Story: "s/x y.md", Base: "c0"}}
	on := ` --root '/a b/it'\''s' --sprint 7 --story 's/x y.md'`
	for _, want := range []string{"\n    " + gateProgram + " sprint set" + on + " --add\n", "\n    " + gateProgram + " sprint derive" + on + "\n"} {
		if got := r.statusRemedy(); strings.Count(got, want) != 1 {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
}
