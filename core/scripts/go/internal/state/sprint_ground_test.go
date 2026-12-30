package state

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const (
	groundStory = "_bmad-output/planning-artifacts/s3/stories/story-1-a.md"
	groundPlans = "_bmad-output/implementation-artifacts/s3/gate-transition/"
	groundQA    = "docs/reviews/s3/3-1-qa-validation"
	groundRule  = "- **The verdict line.** `grep -inE '^[-#*[:space:]]*([A-Za-z][A-Za-z-]*[[:space:]]+)?(verdict|decision)[*[:space:]]*(:.*)?$' <review-file>`\n"
	groundHead  = "---\nid: S3-1\nstatus: done\n---\n\n"
	groundACs   = "## Acceptance Criteria\n\n- **AC1** one\n- **AC5** five\n\n## Deferred ACs\n\nAC9\n"
)

func groundPlan(story string, more ...string) string {
	return "gate: 2\nstory-file: " + story + "\n" + strings.Join(more, "")
}

// groundVerdict is a QA verdict file: its verdict, the rows of its per-AC table and what follows.
func groundVerdict(verdict, rows, after string) string {
	return "# QA\n\nVerdict: " + verdict + "\n\n## Acceptance Criteria\n\n| AC | Result |\n|---|---|\n" + rows + "\n## Notes\n\n" + after + "\n"
}

func groundWorld(t *testing.T) base.World {
	w, c := basetest.World(t)
	strategyPut(t, w, map[string]string{"core/skills/ai-dlc/steps/gate-validation" + ".md": groundRule})
	(&retroKit{t: t, w: w, c: c}).schema("sprint-status.json")
	return w
}

// Each row is a tree of its own beside the engine's.
func TestSprintGround(t *testing.T) {
	w := groundWorld(t)
	const pass = "| AC5 | PASS |\n"
	base1 := map[string]string{groundStory: groundHead + groundACs, groundPlans + "3-1-g2-p1.plan": groundPlan(groundStory), groundQA + ".md": groundVerdict("PASS", pass, "")}
	story := func(text string) map[string]string { return map[string]string{groundStory: groundHead + text} }
	qa := func(verdict, rows, after string) map[string]string {
		return map[string]string{groundQA + ".md": groundVerdict(verdict, rows, after)}
	}
	later := func(rows string) map[string]string {
		return map[string]string{groundPlans + "3-1-g2-p2.plan": groundPlan(groundStory), groundQA + "-p2.md": groundVerdict("PASS", rows, "")}
	}
	noPlan := map[string]string{groundPlans + "3-1-g2-p1.plan": ""}
	for _, tc := range []struct {
		name, id string
		with     map[string]string // over base1; "" takes the file away
		from     string            // the file of the ground, with the line; "" when refused
		refused  string
		broken   string
	}{
		// The id is no criterion of the story.
		{name: "no criterion", id: "AC9", from: groundStory + ", line 6"},
		{name: "no criterion, no plan", id: "AC9", with: noPlan, from: groundStory + ", line 6"},
		{name: "a longer id is one", id: "AC50", with: noPlan, from: groundStory + ", line 6"},
		{name: "a criterion, no plan", id: "AC5", with: noPlan, refused: "no gate-2 plan of sprint 3 in "},
		{name: "not bold", id: "AC9", with: story("## Acceptance Criteria\n\n- **AC1** one\n- AC9: nine\n"), refused: "names AC9, or a case of it, in its Acceptance Criteria section, at line 9"},
		{name: "in another form", id: "AC9", with: story("## Acceptance Criteria\n\n- **AC1** one, see ac-9.\n"), refused: "names AC9, or a case of it, in its Acceptance Criteria section, at line 8"},
		{name: "in a fence of the section", id: "AC9", with: story("## Acceptance Criteria\n\n- **AC1** one\n```\nAC9\n```\n"), refused: "at line 10"},
		{name: "a case of a criterion", id: "AC5b", refused: "names AC5b, or a case of it, in its Acceptance Criteria section, at line 9"},
		{name: "a case in small letters", id: "ac5B", refused: "at line 9"},
		{name: "a numbered case", id: "AC5.1", refused: "at line 9"},
		{name: "a named case", id: "AC5-live", refused: "at line 9"},
		{name: "a criterion that stands in its cases", id: "AC5", with: map[string]string{groundStory: groundHead + "## Acceptance Criteria\n\n- **AC5a** one\n- **AC5b** two\n", groundPlans + "3-1-g2-p1.plan": ""}, refused: "at line 8"},
		{name: "a case beside another case", id: "AC5b", with: story("## Acceptance Criteria\n\n- **AC5a** one\n"), from: groundStory + ", line 6"},
		{name: "no section", id: "AC9", with: story("- **AC1** one\n"), refused: "no Acceptance Criteria heading"},
		{name: "two sections", id: "AC9", with: story("## Acceptance Criteria\n\n- **AC1** one\n\n## Acceptance Criteria\n\n- **AC2** two\n"), refused: "2 Acceptance Criteria sections"},
		{name: "no criterion reads", id: "AC9", with: story("## Acceptance Criteria\n\n- AC1 one\n"), refused: "no `- **AC<n>` line"},
		{name: "one label twice", id: "AC9", with: story("## Acceptance Criteria\n\n- **AC1** one\n- **AC1** two\n"), refused: "AC1 opens a criterion at line"},
		{name: "a fence never closed", id: "AC9", with: story("## Acceptance Criteria\n\n- **AC1** one\n```\n"), refused: "never closed"},
		{name: "a story that is no text", id: "AC9", with: story("## Acceptance Criteria\n\n- **AC1** \x00\n"), broken: "line"},

		// The newest gate-2 verdict records it as met.
		{name: "met", id: "AC5", from: groundQA + ".md, line 9"},
		{name: "met, marked up", id: "AC5", with: qa("PASS", "| `AC5` holds | **pass** |\n", ""), from: groundQA + ".md, line 9"},
		{name: "met on two rows", id: "AC5", with: qa("PASS", pass+pass, ""), from: groundQA + ".md, line 9"},
		{name: "no verdict file", id: "AC5", with: map[string]string{groundQA + ".md": ""}, refused: "is not there"},
		{name: "no row", id: "AC5", with: qa("PASS", "| AC1 | PASS |\n| AC50 | PASS |\n", ""), refused: "no row of its per-AC table has AC5"},
		{name: "a row that only cites it", id: "AC5", with: qa("PASS", "| AC1 and AC5 | PASS |\n", ""), refused: "no row of its per-AC table has AC5"},
		{name: "FAIL", id: "AC5", with: qa("PASS", "| AC5 | FAIL |\n", ""), refused: `line 9 reads "FAIL" and not PASS`},
		{name: "deferred", id: "AC5", with: qa("PASS", "| AC5 | DEFERRED |\n", ""), refused: "line 9 names AC5, or a case of it, where it speaks of a deferral"},
		{name: "another value", id: "AC5", with: qa("PASS", "| AC5 | PASS (partly) |\n", ""), refused: "and not PASS"},
		{name: "PASS and another value", id: "AC5", with: qa("PASS", pass+"| AC5 | N/A |\n", ""), refused: `line 10 reads "N/A"`},
		{name: "a row with no result", id: "AC5", with: qa("PASS", pass+"| AC5 |\n", ""), refused: "another number of cells"},
		{name: "a row with a cell more", id: "AC5", with: qa("PASS", "| AC5 | PASS | FAIL |\n", ""), refused: "another number of cells"},
		{name: "a verdict of its own that is FAIL", id: "AC5", with: qa("FAIL", pass, ""), refused: "is not PASS (FAIL)"},
		{name: "two verdicts", id: "AC5", with: qa("PASS", pass, "Verdict: FAIL"), refused: "is not PASS"},
		{name: "a verdict that is no text", id: "AC5", with: qa("PASS", pass, "\x00"), broken: "NUL"},
		{name: "a verdict with an open fence", id: "AC5", with: qa("PASS", pass, "```"), refused: "never closed"},

		// The same file's deferred record.
		{name: "deferred on a line", id: "AC5", with: qa("PASS", pass, "The lead DEFERRED ac-5."), refused: "line 13 names AC5, or"},
		{name: "deferred under a heading", id: "AC5", with: qa("PASS", pass, "### Deferred\n#5 is it\n\n#### Why\n- AC5: x"), refused: "line 17 names AC5, or"},
		{name: "deferred under a label", id: "AC5", with: qa("PASS", pass, "**Deferred ACs:**\n\n- AC5"), refused: "line 15 names AC5, or"},
		{name: "deferred in CRLF lines", id: "AC5", with: map[string]string{groundQA + ".md": strings.ReplaceAll(groundVerdict("PASS", pass, "**Deferred ACs:**\n\n- AC5"), "\n", "\r\n")}, refused: "line 15 names AC5, or"},
		{name: "met in CRLF lines", id: "AC5", with: map[string]string{groundQA + ".md": strings.ReplaceAll(groundVerdict("PASS", pass, ""), "\n", "\r\n")}, from: groundQA + ".md, line 9"},
		{name: "deferred under a bold label", id: "AC5", with: qa("PASS", pass, "**Deferred ACs**\n\n- AC5"), refused: "line 15 names AC5, or"},
		{name: "deferred by its number", id: "AC5", with: qa("PASS", pass, "ACs 5 and 6 are deferred"), refused: "line 13 names AC5, or"},
		{name: "a number in the row of a deferred one", id: "AC5", with: qa("PASS", pass+"| AC7 | DEFERRED |\n", "| AC7 | DEFERRED | 200 within 5s | - |"), from: groundQA + ".md, line 9"},
		{name: "a case of it is deferred", id: "AC5", with: qa("PASS", pass, "AC5b is deferred"), refused: "line 13 names AC5, or"},
		{name: "a case of it fails", id: "AC5", with: qa("PASS", pass+"| AC5b | FAIL |\n", ""), refused: `line 10 reads "FAIL"`},
		{name: "after the deferred record", id: "AC5", with: qa("PASS", pass, "### Deferred\n- AC1\n### Met\n- AC5"), from: groundQA + ".md, line 9"},
		{name: "a deferral in a fence", id: "AC5", with: qa("PASS", pass, "```\ndefer AC5\n```"), from: groundQA + ".md, line 9"},
		{name: "a longer id deferred", id: "AC5", with: qa("PASS", pass, "Deferred: AC50, AC15"), from: groundQA + ".md, line 9"},
		{name: "a shorter id deferred", id: "AC50", with: map[string]string{groundStory: groundHead + "## Acceptance Criteria\n\n- **AC50** x\n",
			groundQA + ".md": groundVerdict("PASS", "| AC50 | PASS |\n", "Deferred: AC5")}, from: groundQA + ".md, line 9"},

		// Which verdict is the newest one of the story.
		{name: "silent latest pass, PASS in an earlier one", id: "AC5", with: later("| AC1 | PASS |\n"), refused: "-p2.md: no row"},
		{name: "PASS in the latest pass alone", id: "AC5", with: map[string]string{groundQA + ".md": groundVerdict("FAIL", "| AC5 | FAIL |\n", ""),
			groundPlans + "3-1-g2-p2.plan": groundPlan(groundStory), groundQA + "-p2.md": groundVerdict("PASS", pass, "")}, from: groundQA + "-p2.md, line 9"},
		{name: "10 after 9", id: "AC5", with: map[string]string{groundPlans + "3-1-g2-p9.plan": groundPlan(groundStory), groundPlans + "3-1-g2-p10.plan": groundPlan(groundStory),
			groundQA + "-p9.md": groundVerdict("PASS", pass, ""), groundQA + "-p10.md": groundVerdict("PASS", "| AC5 | FAIL |\n", "")}, refused: "-p10.md: the row at line 9"},
		{name: "a skipped gate", id: "AC5", with: map[string]string{groundPlans + "3-1-g2-p2.plan": strings.Replace(groundPlan(groundStory), "gate: 2", "gate: skip", 1)}, refused: "skipped the gate"},
		{name: "a later file that no plan names", id: "AC5", with: map[string]string{groundQA + "-p2.md": groundVerdict("FAIL", "", "")}, refused: "-p2.md is of a later pass"},
		{name: "the same, its index with a point", id: "AC5", with: map[string]string{"docs/reviews/s3/3.1-qa-validation-p2.md": "x"}, refused: "-p2.md is of a later pass"},
		{name: "a later file of another story", id: "AC5", with: map[string]string{"docs/reviews/s3/3-10-qa-validation-p2.md": "x"}, from: groundQA + ".md, line 9"},
		{name: "two indexes", id: "AC5", with: map[string]string{groundPlans + "1-g2-p1.plan": groundPlan(groundStory)}, refused: "under two indexes"},
		{name: "a plan of another story", id: "AC5", with: map[string]string{"_bmad-output/planning-artifacts/s3/stories/story-2-b.md": "x",
			groundPlans + "3-2-g2-p4.plan": groundPlan("_bmad-output/planning-artifacts/s3/stories/story-2-b.md")}, from: groundQA + ".md, line 9"},
		{name: "a plan of gate 3 alone", id: "AC5", with: map[string]string{groundPlans + "3-1-g2-p1.plan": "", groundPlans + "3-1-g3-p1.plan": groundPlan(groundStory)}, refused: "no gate-2 plan"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := strings.NewReplacer(" ", "-", ",", "").Replace(tc.name)
			files := map[string]string{}
			for _, m := range []map[string]string{base1, tc.with} {
				for name, text := range m {
					if files[dir+"/"+name] = text; text == "" {
						delete(files, dir+"/"+name)
					}
				}
			}
			strategyPut(t, w, files)
			g, err := sprintGround(w, record.SprintSetGroundAsk{Tree: w.Root + "/" + dir, Sprint: 3, Key: "story-3-1", File: groundStory, ID: tc.id})
			said, no := strings.Join(g.Lines, "\n"), strings.Join(g.Refusal, "\n")
			switch {
			case tc.broken != "":
				if err == nil || !strings.Contains(err.Error(), tc.broken) {
					t.Fatalf("%v\n%s\n%s", err, said, no)
				}
			case err != nil:
				t.Fatal(err)
			case tc.refused != "":
				if said != "" || !strings.Contains(no, tc.refused) || strings.Contains(no, "name that tree with --root") != strings.Contains(no, "no gate-2 plan") {
					t.Fatalf("%s\n%s\nwant %q", said, no, tc.refused)
				}
			default:
				file, _, _ := strings.Cut(tc.from, ", line")
				if no != "" || !strings.Contains(said, "("+tc.from+")") || !strings.HasSuffix(said, "\nnot-deferred: story-3-1 "+tc.id+" "+file) {
					t.Fatalf("%s\n%s\nwant %q", said, no, tc.from)
				}
			}
		})
	}
}

// From the refusal of a shorter list to the list without the id, by the commands that are printed.
func TestSprintSetListedInError(t *testing.T) {
	w := groundWorld(t)
	view := func(ids string) string {
		return "sprint: 3\nstatus: in_progress\nstories:\n  story-3-1:\n    status: done\n    deferred_acs: " + ids + "\n    file: " + groundStory + "\n"
	}
	put := func(files map[string]string) {
		t.Helper()
		for _, v := range record.SprintViews {
			files[strings.TrimPrefix(record.SprintViewPath("", v), "/")] = view("[AC5, AC9, AC1]")
		}
		strategyPut(t, w, files)
	}
	both := func(want string) {
		t.Helper()
		for _, v := range record.SprintViews {
			if data, err := os.ReadFile(record.SprintViewPath(w.Root, v)); err != nil || string(data) != want {
				t.Fatalf("%s: %v\n%s\nwant\n%s", v, err, data, want)
			}
		}
	}
	put(map[string]string{groundStory: groundHead + groundACs, groundPlans + "3-1-g2-p1.plan": groundPlan(groundStory), groundQA + ".md": groundVerdict("PASS", "| AC5 | PASS |\n", "")})
	first := []string{"--story", "story-3-1", "--deferred-acs", "AC1"}
	r := base.Call(w, record.SprintSetVerb, first...)
	both(view("[AC5, AC9, AC1]"))
	var cmds []string
	for _, ln := range strings.Split(string(r.PrintedErr), "\n") {
		if line, ok := strings.CutPrefix(strings.TrimSpace(ln), "scripts/ai-dlc/go/ai-dlc sprint set "); ok {
			cmds = append(cmds, line)
		}
	}
	if r.Exit != 1 || len(cmds) != 4 {
		t.Fatalf("exit %d, %d commands: %s", r.Exit, len(cmds), r.PrintedErr)
	}
	for i, line := range cmds[1:] { // the first is the other way out, that keeps the ids
		if c := base.Call(w, record.SprintSetVerb, strings.Fields(line)...); c.Exit != 0 {
			t.Fatalf("%s: exit %d %s", line, c.Exit, c.PrintedErr)
		} else if id := []string{"", "AC5 " + groundQA + ".md\n", "AC9 " + groundStory + "\n", ""}[i+1]; id != "" && !strings.Contains(string(c.Printed), "\nnot-deferred: story-3-1 "+id) {
			t.Fatalf("%s: %s", line, c.Printed)
		}
	}
	both(view("[AC1]"))
	// A criterion that nothing proves stays, and without the flag it goes.
	r = base.Call(w, record.SprintSetVerb, "--story", "story-3-1", "--clear-ac", "AC1", "--listed-in-error")
	if r.Exit != 1 || !strings.Contains(string(r.PrintedErr), "no row of its per-AC table has AC1") {
		t.Fatalf("exit %d %s", r.Exit, r.PrintedErr)
	}
	both(view("[AC1]"))
	if r = base.Call(w, record.SprintSetVerb, "--story", "story-3-1", "--clear-ac", "AC1"); r.Exit != 0 {
		t.Fatalf("exit %d %s", r.Exit, r.PrintedErr)
	}
	both(view("[]"))
}
