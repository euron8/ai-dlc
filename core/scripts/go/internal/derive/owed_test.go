package derive

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const sprintSchemaDist = "core/schemas/" + "sprint-status.json"

// realSchema reads the sprint schema of the tree this test file lives in, where that tree's layout puts it.
func realSchema(t *testing.T) []byte {
	t.Helper()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	has := func(p string) (bool, bool) {
		st, err := os.Stat(p)
		if err != nil {
			return false, false
		}
		return true, st.IsDir()
	}
	root := base.ResolveRoot(base.RootInputs{Cwd: cwd, Has: has})
	rel, ok := base.InLayout(base.LayoutOf(root, has), sprintSchemaDist)
	if root == "" || !ok {
		t.Fatalf("no project root above %s", cwd)
	}
	b, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

const coreList = "# Core\n\n" + fence + "\ncore_manifest:\n  - SKILL.md\n  - scripts/ai-dlc/*\n" + fence + "\n"

func view(sprint, status string) string { return "sprint: " + sprint + "\nstatus: " + status + "\n" }

const (
	owedRel  = out + "/ai-dlc-update/owed-derivations.tsv"
	implView = out + "/implementation-artifacts/sprint-status.yaml"
	planView = out + "/planning-artifacts/sprint-status.yaml"
	plan     = out + "/planning-artifacts/"
)

// owedWorld is a tree in sprint 7 with the schema, the core list and one core file in place.
func owedWorld(t *testing.T, opts ...basetest.Option) *tw {
	t.Helper()
	return owedTree(t, newWorld(t, opts...))
}

// owedWorldToChange is owedWorld for a test that then changes its repository with git.
func owedWorldToChange(t *testing.T, why basetest.WhyChange, opts ...basetest.Option) *tw {
	t.Helper()
	return owedTree(t, newWorldToChange(t, why, opts...))
}

func owedTree(t *testing.T, x *tw) *tw {
	t.Helper()
	rel, _ := base.InLayout(x.w.Layout, sprintSchemaDist)
	x.put(rel, string(realSchema(t)))
	manifest := "core/skills/ai-dlc/core-manifest.md"
	if x.w.Layout == base.Installed {
		manifest = ".claude/skills/ai-dlc/core-manifest.md"
	}
	x.put(manifest, coreList)
	x.put(implView, view("7", "in_progress"))
	x.put("scripts/ai-dlc/tool.txt", "alpha\n")
	return x
}

func owedRow(key, cmd string) record.OwedRow {
	return record.OwedRow{Kind: record.OwedKindOwed, Key: key, Command: cmd, Recorded: "9", Actual: "2", Range: "aaa..bbb", Log: "log.md"}
}

func repoint(key, to, cmd string) record.OwedRow {
	return record.OwedRow{Kind: record.OwedKindRepointed, Key: key, NewKey: to, Command: cmd}
}

const (
	countAlpha = "grep -c alpha data.txt"
	countBeta  = "grep -c beta data.txt"
)

func TestOwedUnmeasured(t *testing.T) {
	for name, opts := range layouts {
		t.Run(name, func(t *testing.T) {
			x := owedWorld(t, opts...)
			r, out, errOut := x.run(OwedVerb)
			wantExit(t, r, 0, out, errOut)
			if out != "UNMEASURED: no owed-derivations record at "+owedRel+"; no reconcile has recorded what it owes, so no OPEN line is not a measurement of nothing owed.\n" {
				t.Errorf("no record: %q", out)
			}
			wantValues(t, r, map[string]string{"outcome": "clear", "open": "0", "unmeasured": "1"})
			if r.Status != "" {
				t.Errorf("the reader answered %s", r.Status)
			}
			// A record with no OWED row is said too.
			x.owedRecord(record.OwedRow{Kind: record.OwedKindShifted, Key: "a.md:1", Command: "c", Recorded: "ab", Actual: "cd", Range: "a..b", Log: "l"})
			r, out, errOut = x.run(OwedVerb)
			wantExit(t, r, 0, out, errOut)
			if !strings.HasPrefix(out, "UNMEASURED: owed-derivations record at "+owedRel+" is present with 0 OWED rows;") {
				t.Errorf("no OWED row: %q", out)
			}
			wantValues(t, r, map[string]string{"outcome": "clear", "open": "0", "unmeasured": "1"})
			// So are a record of re-points alone and an empty file.
			for label, text := range map[string]string{"re-points only": repoint("a.md:1", "b.md:2", "c").Text() + "\n", "an empty file": ""} {
				x.put(owedRel, text)
				r, out, errOut = x.run(OwedVerb)
				wantExit(t, r, 0, out, errOut)
				if !strings.HasPrefix(out, "UNMEASURED: owed-derivations record at "+owedRel+" is present with 0 OWED rows;") {
					t.Errorf("%s: %q", label, out)
				}
			}
			// A record that cannot be read in full is a refusal.
			for label, text := range map[string]string{"a short row": "OWED\ta.md:1\tc\n", "an unknown kind": "DONE\ta.md:1\n"} {
				x.put(owedRel, text)
				r, out, errOut = x.run(OwedVerb)
				wantExit(t, r, 2, out, errOut)
				if out != "" || !strings.HasPrefix(errOut, "REFUSED: ") || !strings.Contains(errOut, "line 1") {
					t.Errorf("%s: %q %q", label, out, errOut)
				}
				wantValues(t, r, map[string]string{"outcome": "refused", "open": "0", "unmeasured": "0"})
			}
			if err := os.Remove(x.abs(owedRel)); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(x.abs(owedRel), 0o755); err != nil {
				t.Fatal(err)
			}
			if r, _, _ := x.run(OwedVerb); r.Exit != 2 {
				t.Errorf("a directory where the record is: exit %d", r.Exit)
			}
			for _, args := range [][]string{{"--summary"}, {"a", "b"}, {"--bogus"}, {"--summary", "f", "a", "b"}} {
				if r, _, errOut := x.run(OwedVerb, args...); r.Exit != 2 || !strings.HasPrefix(errOut, "usage: "+OwedVerb) {
					t.Errorf("%v: exit %d %q", args, r.Exit, errOut)
				}
			}
		})
	}
}

func TestOwedRows(t *testing.T) {
	for name, opts := range layouts {
		t.Run(name, func(t *testing.T) {
			x := owedWorld(t, opts...)
			x.put(plan+"s7/stale.md", doc(countAlpha, "9"))
			x.put(plan+"s7/fixed.md", doc(countAlpha, "2"))
			x.put(plan+"s7/shifted.md", doc(countBeta, "1", countAlpha, "9"))
			x.put(plan+"s7/gone-cmd.md", doc(countBeta, "1"))
			x.put(plan+"s7/new.md", doc(countBeta, "5"))
			x.put(plan+"s7/new-ok.md", doc(countBeta, "1"))
			x.put(plan+"s7/twice.md", doc(countAlpha, "9", countBeta, "1", countAlpha, "2"))
			x.put(plan+"s7/killed.md", doc(countAlpha, "2", "awk 'BEGIN { exit 137 }'", ""))
			x.put(plan+"s7/story-repair-p1.md", doc(countAlpha, "9", countAlpha, "2"))
			x.put(plan+"s7/other-repair-p1.md", doc(countAlpha, "2", countAlpha, "9"))
			rows := []record.OwedRow{
				owedRow(plan+"s7/stale.md:4", countAlpha),
				owedRow(plan+"s7/fixed.md:4", countAlpha),
				owedRow(plan+"s7/shifted.md:4", countAlpha), // now at line 9: placed by content
				owedRow(plan+"s7/gone-cmd.md:4", countAlpha),
				owedRow(plan+"s7/gone-file.md:4", countAlpha),
				owedRow(plan+"s6/story.md:4", countAlpha),
				owedRow(plan+"prd-history.md:4", countAlpha),
				owedRow(plan+"s7/old.md:4", countAlpha),
				repoint(plan+"s7/old.md:4", plan+"s7/new.md:4", countBeta),
				owedRow(plan+"s7/old-ok.md:4", countAlpha),
				repoint(plan+"s7/old-ok.md:4", plan+"s7/new-ok.md:4", countBeta),
				owedRow(plan+"s7/twice.md:14", countAlpha), // two copies: the recorded line breaks the tie
				owedRow(plan+"s7/killed.md:4", countAlpha),
				owedRow(plan+"s7/story-repair-p1.md:4", countAlpha), // superseded by a copy that reproduces
				owedRow(plan+"s7/other-repair-p1.md:4", countAlpha), // superseded by a copy that is stale
			}
			x.owedRecord(rows...)
			r, got, errOut := x.run(OwedVerb)
			wantExit(t, r, 1, got, errOut)
			open := func(key, reason, cmd string) string { return openLine(key, reason, cmd, "aaa..bbb", "log.md") }
			want := []string{
				open(plan+"s7/stale.md:4", "STALE", countAlpha),
				open(plan+"s7/shifted.md:4", "STALE", countAlpha),
				open(plan+"s7/gone-cmd.md:4", "MOVED", countAlpha),
				open(plan+"s7/gone-file.md:4", "MOVED", countAlpha),
				infoLine(ScopePast, rows[5]),
				infoLine(ScopeHistory, rows[6]),
				open(plan+"s7/old.md:4", "REPOINTED-STALE", countBeta),
				open(plan+"s7/killed.md:4", "UNASSESSED", countAlpha),
				open(plan+"s7/other-repair-p1.md:4", "SUPERSEDED-STALE", countAlpha),
			}
			if lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n"); !reflect.DeepEqual(lines, want) {
				t.Fatalf("lines:\n%s\nwant:\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
			}
			wantValues(t, r, map[string]string{"outcome": "open", "open": "7", "unmeasured": "0"})

			// --summary: the whole output in the file, one count line and every OPEN line printed.
			sum := filepath.Join(x.w.Root, "tmp", "deep", "summary.txt")
			r, out2, errOut := x.run(OwedVerb, "--summary", sum)
			wantExit(t, r, 1, out2, errOut)
			if b, err := os.ReadFile(sum); err != nil || string(b) != got {
				t.Errorf("the summary file: %v\n%s", err, b)
			}
			wantSum := "owed-derivations: OPEN 7, INFO past-sprint 1, INFO history 1, UNMEASURED 0, exit 1, full output " + sum + "\n"
			for _, l := range want {
				if strings.HasPrefix(l, "OPEN\t") {
					wantSum += l + "\n"
				}
			}
			if out2 != wantSum {
				t.Errorf("--summary printed:\n%s\nwant:\n%s", out2, wantSum)
			}
			wantValues(t, r, map[string]string{"outcome": "open", "open": "7", "unmeasured": "0"})

			// A record named as an argument, and one whose only rows are no longer enforced.
			other := x.put("elsewhere/rows.tsv", rows[5].Text()+"\n"+rows[1].Text()+"\n")
			r, got, errOut = x.run(OwedVerb, other)
			wantExit(t, r, 0, got, errOut)
			if got != infoLine(ScopePast, rows[5])+"\n" {
				t.Errorf("a named record: %q", got)
			}
			wantValues(t, r, map[string]string{"outcome": "clear", "open": "0", "unmeasured": "0"})

			// Two copies and none at the recorded line: the row cannot be placed.
			x.owedRecord(owedRow(plan+"s7/twice.md:5", countAlpha))
			r, got, errOut = x.run(OwedVerb)
			wantExit(t, r, 2, got, errOut)
			if !strings.Contains(errOut, "2 derived-fence copies") {
				t.Errorf("stderr %q", errOut)
			}
			// A chain of re-points with no end.
			var chain []record.OwedRow
			chain = append(chain, owedRow("f.md:1", countAlpha))
			key := "f.md:1"
			for i := 0; i <= maxRepoints; i++ {
				next := key + "1"
				chain = append(chain, repoint(key, next, countAlpha))
				key = next
			}
			x.owedRecord(chain...)
			r, got, errOut = x.run(OwedVerb)
			wantExit(t, r, 2, got, errOut)
			// Views that disagree: the sprint is unknown and no scope is guessed.
			x.owedRecord(rows[0])
			x.put(planView, view("8", "in_progress"))
			r, got, errOut = x.run(OwedVerb)
			wantExit(t, r, 2, got, errOut)
			if got != "" || !strings.Contains(errOut, "A scope is never guessed") {
				t.Errorf("an unresolved sprint: %q %q", got, errOut)
			}
		})
	}
}

// The sweep of living documents: a broken derivation that reads an upstream-owned file is open whatever
// the record says; one that reads the project's own files is not the reader's to report.
func TestOwedLivingSweep(t *testing.T) {
	for name, opts := range layouts {
		t.Run(name, func(t *testing.T) {
			x := owedWorldToChange(t, basetest.OnlyThisTest, opts...)
			const core = "scripts/ai-dlc/tool.txt"
			x.put(plan+"prd.md", doc(
				"grep -c alpha "+core, "9", // stale, reads a core file
				countAlpha, "9", // stale, reads the project's own
				"grep -c alpha "+core, "1", // reproduces
				"grep --bogus alpha "+core, "", // refused, names a core file
				"cd scripts/ai-dlc && wc -l tool.txt", "", // refused as a chain; the carried directory names it
				"git show HEAD:"+core, "x", // refused or stale; a rev-path names it
			))
			x.put(plan+"s7/story.md", doc("grep -c alpha "+core, "9"))    // of the sprint: not a living document
			x.put(plan+"s6/story.md", doc("grep -c alpha "+core, "9"))    // of a past sprint
			x.put(plan+"archive/old.md", doc("grep -c alpha "+core, "9")) // history
			x.put(plan+"notes.txt", doc("grep -c alpha "+core, "9"))      // no markdown
			x.put("docs/outside.md", doc("grep -c alpha "+core, "9"))     // not under the state directory
			x.put(out+"/ai-dlc-update/push-candidate-ledger.md", doc("grep -c alpha "+core, "9", "grep -c alpha "+core, "1", "grep -c beta "+core, "4"))
			x.commit()
			r, got, errOut := x.run(OwedVerb)
			wantExit(t, r, 1, got, errOut)
			living := func(rel string, line string, reason, cmd string) string {
				return openLine(rel+":"+line, reason, cmd, "-", "living-sweep")
			}
			want := []string{
				unmeasuredAbsent(owedRel),
				living(out+"/ai-dlc-update/push-candidate-ledger.md", "14", "LIVING-STALE", "grep -c beta "+core),
				living(plan+"prd.md", "4", "LIVING-STALE", "grep -c alpha "+core),
				living(plan+"prd.md", "19", "LIVING-ALLOWLIST", "grep --bogus alpha "+core),
				living(plan+"prd.md", "23", "LIVING-ALLOWLIST", "cd scripts/ai-dlc && wc -l tool.txt"),
				living(plan+"prd.md", "27", "LIVING-STALE", "git show HEAD:"+core),
			}
			if lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n"); !reflect.DeepEqual(lines, want) {
				t.Fatalf("lines:\n%s\nwant:\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
			}
			wantValues(t, r, map[string]string{"outcome": "open", "open": "5", "unmeasured": "1"})

			// A line an owed row already reports is not reported twice.
			x.owedRecord(owedRow(plan+"prd.md:4", "grep -c alpha "+core))
			r, got, errOut = x.run(OwedVerb)
			wantExit(t, r, 1, got, errOut)
			if n := strings.Count(got, plan+"prd.md:4\t"); n != 1 || !strings.HasPrefix(got, openLine(plan+"prd.md:4", "STALE", "grep -c alpha "+core, "aaa..bbb", "log.md")+"\n") {
				t.Errorf("the owed row's line is reported %d time(s):\n%s", n, got)
			}
			wantValues(t, r, map[string]string{"outcome": "open", "open": "5", "unmeasured": "0"})

			// With no core list, what a broken living derivation reads cannot be decided: no verdict.
			manifest := "core/skills/ai-dlc/core-manifest.md"
			if x.w.Layout == base.Installed {
				manifest = ".claude/skills/ai-dlc/core-manifest.md"
			}
			if err := os.Remove(x.abs(manifest)); err != nil {
				t.Fatal(err)
			}
			r, got, errOut = x.run(OwedVerb)
			wantExit(t, r, 2, got, errOut)
			if !strings.Contains(errOut, "never assumed consumer-owned") {
				t.Errorf("stderr %q", errOut)
			}
			// The twin: with nothing broken in a living document, the core list is not needed.
			x.put(plan+"prd.md", doc("grep -c alpha "+core, "1"))
			x.put(out+"/ai-dlc-update/push-candidate-ledger.md", "")
			x.owedRecord(owedRow(plan+"s6/x.md:1", countAlpha))
			r, got, errOut = x.run(OwedVerb)
			wantExit(t, r, 0, got, errOut)
		})
	}
}

func TestScopeAndLiveGate(t *testing.T) {
	x := owedWorld(t)
	gate := out + "/gate-adjudication/"
	x.put(gate+"story-20300101T000000Z.verdict.json", "{}")
	x.put(gate+"story-20300105T000000Z.verdict.json", "{}")
	x.put(gate+"story-20300105T000000Z.review.md", "")
	x.put(gate+"other.verdict.json", "{}")
	if err := os.Mkdir(x.abs(gate+"dir-20300109T000000Z.verdict.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	g, err := LiveGate(x.w, "")
	if err != nil || g.Stem != "story-20300105T000000Z" || g.Verdict != x.abs(gate+"story-20300105T000000Z.verdict.json") || !reflect.DeepEqual(g.Stems, []string{"story-20300101T000000Z", "story-20300105T000000Z"}) {
		t.Errorf("LiveGate: %+v", g)
	}
	got, err := Scope(x.w, "", []string{plan + "prd.md", plan + "s7/a.md", plan + "s6/a.md", plan + "archive/a.md", gate + "story-20300105T000000Z.review.md", gate + "story-20300101T000000Z.verdict.json"})
	if want := []string{ScopeLiving, ScopeCurrent, ScopePast, ScopeHistory, ScopeCurrent, ScopeHistory}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Scope: %v %v", got, err)
	}
	// All or nothing.
	if got, err := Scope(x.w, "", []string{plan + "prd.md", ""}); err == nil || got != nil {
		t.Errorf("an empty path: %v %v", got, err)
	}
	// A closed sprint: the next one is current.
	x.put(implView, view("7", "done"))
	if got, _ := Scope(x.w, "", []string{plan + "s7/a.md", plan + "s8/a.md"}); !reflect.DeepEqual(got, []string{ScopePast, ScopeCurrent}) {
		t.Errorf("after the close: %v", got)
	}
	x.put(planView, view("9", "in_progress"))
	if got, err := Scope(x.w, "", []string{plan + "prd.md"}); err == nil || got != nil {
		t.Errorf("views that disagree: %v %v", got, err)
	}
	// No path needs no sprint.
	if got, err := Scope(x.w, "", nil); err != nil || got != nil {
		t.Errorf("no path: %v %v", got, err)
	}
	// A tree with no gate directory has no live gate, and that is no error.
	y := newWorld(t)
	if g, err := LiveGate(y.w, ""); err != nil || g.Stem != "" || g.Verdict != "" || g.Stems != nil {
		t.Errorf("no gate directory: %+v", g)
	}
	// A gate directory that cannot be listed is not "no gate": its files would be taken for history.
	z := owedWorld(t)
	z.put(gate+"story-20300105T000000Z.verdict.json", "{}")
	live := []string{gate + "story-20300105T000000Z.review.md"}
	if got, err := Scope(z.w, "", live); err != nil || !reflect.DeepEqual(got, []string{ScopeCurrent}) {
		t.Errorf("a gate directory that can be listed: %v %v", got, err)
	}
	closeListing(t, z.abs(gate))
	if got, err := Scope(z.w, "", live); err == nil || got != nil {
		t.Errorf("a gate directory that cannot be listed: %v %v", got, err)
	}
}
