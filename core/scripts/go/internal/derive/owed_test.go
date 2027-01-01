package derive

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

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

// slow makes one command of the tree the one that never ends: the start of it that runs it, or with words the one that
// splits it, is answered as a start stopped at its limit. Nothing waits. Every start of a recorded command is held to the
// limit it was given. It returns the commands that were run.
func (x *tw) slow(command string, words bool) *[]string {
	var ran []string
	real := x.w.Run
	x.w.Run = func(c base.Cmd) base.Out {
		split, run := argvHas(c.Argv, wordsScript), argvHas(c.Argv, runScript)
		if !split && !run {
			return real(c)
		}
		if c.Timeout != OwedCommandWait {
			x.t.Errorf("a start was given %s, want %s: %q", c.Timeout, OwedCommandWait, c.Argv[len(c.Argv)-1])
		}
		if run {
			ran = append(ran, c.Argv[len(c.Argv)-1])
		}
		if strings.TrimSpace(c.Argv[len(c.Argv)-1]) == command && split == words {
			return base.Out{Exit: -1, Err: base.ErrTimeout}
		}
		return real(c)
	}
	return &ran
}

const (
	slowCmd  = "grep -c alpha slow.txt"
	slowNext = "grep -c beta slow.txt"
)

// wantCut runs the reader twice, without and with --summary: exit 2, those lines and no other, and the command at that
// place refused. It returns the refusal.
func (x *tw) wantCut(at string, want ...string) string {
	x.t.Helper()
	r, got, errOut := x.run(OwedVerb)
	wantExit(x.t, r, 2, got, errOut)
	text := ""
	for _, l := range want {
		text += l + "\n"
	}
	if got != text {
		x.t.Errorf("lines:\n%swant:\n%s", got, text)
	}
	if !strings.HasPrefix(errOut, "REFUSED: the command at "+at+" did not return within 30m0s, the limit for one command, ") || strings.Count(errOut, "\n") != 1 {
		x.t.Errorf("the refusal: %q", errOut)
	}
	sum := filepath.Join(x.w.Root, "sum.txt")
	r, short, again := x.run(OwedVerb, "--summary", sum)
	wantExit(x.t, r, 2, short, again)
	if b, err := os.ReadFile(sum); err != nil || string(b) != text || again != errOut {
		x.t.Errorf("--summary: %v, the file\n%sstderr %q", err, b, again)
	}
	head, open, _ := strings.Cut(short, "\n")
	wantOpen := ""
	for _, l := range want {
		if strings.HasPrefix(l, "OPEN\t") {
			wantOpen += l + "\n"
		}
	}
	if !strings.Contains(head, ", exit 2, ") || open != wantOpen {
		x.t.Errorf("--summary printed:\n%s", short)
	}
	return errOut
}

func owedOpen(key, reason, cmd string) string {
	return openLine(key, reason, cmd, "aaa..bbb", "log.md")
}

// A command that reaches its limit ends the reading: what was judged before it is printed, nothing after it is run or
// given a line, and the refusal names the first one.
func TestOwedLimitRows(t *testing.T) {
	x := owedWorld(t)
	f := plan + "s7/f.md"
	x.put(f, doc(countAlpha, "9", countBeta, "1", slowCmd, "1", slowNext, "1", "grep -c gamma slow.txt", "1"))
	x.put(plan+"s7/other.md", doc("grep -c gamma data.txt", "9"))
	past := owedRow(plan+"s6/story.md:4", countAlpha)
	x.owedRecord(owedRow(f+":24", "grep -c gamma slow.txt"), owedRow(f+":14", slowCmd), owedRow(f+":4", countAlpha), owedRow(f+":9", countBeta),
		owedRow(plan+"s7/other.md:4", "grep -c gamma data.txt"), past)
	ran := x.slow(slowCmd, false)
	lines := []string{owedOpen(f+":4", "STALE", countAlpha), infoLine(ScopePast, past)}
	said := x.wantCut(f+":14", lines...)
	for _, part := range []string{"It is `$ " + slowCmd + "`.", "edit " + f + " at line 14: ", "The owed row " + f + ":14 is judged by that command's block, ", "Where " + f + " may not be edited: "} {
		if !strings.Contains(said, part) {
			t.Errorf("the refusal does not say %q: %s", part, said)
		}
	}
	if want := []string{countAlpha, countBeta, slowCmd}; !reflect.DeepEqual((*ran)[:3], want) || len(*ran) != 6 {
		t.Errorf("run, in two readings: %q", *ran)
	}

	// The limit reached while the words are split, before the command runs.
	y := owedWorld(t)
	y.put(f, doc(countAlpha, "9", slowCmd, "1", slowNext, "1", countBeta, "1"))
	y.owedRecord(owedRow(f+":4", countAlpha), owedRow(f+":19", countBeta))
	ran = y.slow(slowCmd, true)
	y.wantCut(f+":9", owedOpen(f+":4", "STALE", countAlpha))
	if !reflect.DeepEqual(*ran, []string{countAlpha, countAlpha}) {
		t.Errorf("run: %q", *ran)
	}

	// And in the git that is asked whose repository a directory is.
	z := owedWorld(t)
	z.put(f, doc(countAlpha, "9", "git -C . show HEAD:data.txt", "1", countBeta, "1"))
	z.owedRecord(owedRow(f+":4", countAlpha))
	real, asked := z.w.Run, 0
	z.w.Run = func(c base.Cmd) base.Out {
		if !argvHas(c.Argv, "--git-common-dir") {
			return real(c)
		}
		if asked++; c.Timeout != OwedCommandWait {
			t.Errorf("git was given %s", c.Timeout)
		}
		return base.Out{Exit: -1, Err: base.ErrTimeout}
	}
	z.wantCut(f+":9", owedOpen(f+":4", "STALE", countAlpha))
	if asked != 2 {
		t.Errorf("git was asked %d times in two readings", asked)
	}
}

// A command that ended on a signal by itself has no verdict and refuses nothing: its file's rows are open, unassessed.
// Beside a command that reaches the limit in the same file both hold.
func TestOwedLimitIsNotASignal(t *testing.T) {
	const killed = "awk 'BEGIN { exit 143 }'"
	x := owedWorld(t)
	f := plan + "s7/f.md"
	x.put(f, doc(countAlpha, "9", killed, "", slowNext, "1"))
	x.put("slow.txt", "beta\n")
	x.owedRecord(owedRow(f+":4", countAlpha))
	r, got, errOut := x.run(OwedVerb)
	wantExit(t, r, 1, got, errOut)
	if got != owedOpen(f+":4", "UNASSESSED", countAlpha)+"\n" || errOut != "" {
		t.Errorf("a signal alone: %q %q", got, errOut)
	}
	x.slow(slowNext, false)
	x.wantCut(f+":13", owedOpen(f+":4", "UNASSESSED", countAlpha))

	// The mark is on the one command that took the limit: not on the signal's, nor on those after it, which say the same.
	rep := Run(x.w, Options{Targets: []string{x.put("m.md", doc(killed, "", slowNext, "1", countAlpha, "2", countBeta, "1"))}, Wait: OwedCommandWait})
	var marks []bool
	for _, d := range rep.Derivations {
		if d.Kind != KindUnrun {
			t.Errorf("line %d is %s", d.Line, d.Kind)
		}
		marks = append(marks, d.Limit)
	}
	if !reflect.DeepEqual(marks, []bool{false, true, false, false}) || rep.Derivations[1].Why != rep.Derivations[2].Why {
		t.Errorf("the marks are %v: %+v", marks, rep.Derivations)
	}
}

// The sweep: a broken living fence of an earlier file, and one before the command in its own file, are printed.
func TestOwedLimitSweep(t *testing.T) {
	const core = "scripts/ai-dlc/tool.txt"
	const stale = "grep -c alpha " + core
	living := func(key, reason, cmd string) string { return openLine(key, reason, cmd, "-", "living-sweep") }
	x := owedWorld(t)
	x.put(plan+"architecture.md", doc(stale, "9"))
	x.put(plan+"prd.md", doc(stale, "8", slowCmd, "1", slowNext, "1", stale, "7"))
	x.put(plan+"ux.md", doc(stale, "6"))
	ran := x.slow(slowCmd, false)
	said := x.wantCut(plan+"prd.md:9", unmeasuredAbsent(owedRel), living(plan+"architecture.md:4", "LIVING-STALE", stale), living(plan+"prd.md:4", "LIVING-STALE", stale))
	if strings.Contains(said, "The owed row") || strings.Contains(said, "may not be edited") || len(*ran) != 6 {
		t.Errorf("%d commands run; the refusal: %s", len(*ran), said)
	}

	// A stale row of the ledger whose later copy was not reached is not said to be open: that copy may close it.
	y := owedWorld(t)
	ledger := out + "/ai-dlc-update/push-candidate-ledger.md"
	y.put(ledger, doc(stale, "9", "grep -c beta "+core, "4", slowCmd, "1", stale, "1"))
	y.slow(slowCmd, false)
	y.wantCut(ledger+":14", unmeasuredAbsent(owedRel), living(ledger+":9", "LIVING-STALE", "grep -c beta "+core))

	// The limit reached while the words of a command are split, when its operands cannot be read either.
	v := owedWorld(t)
	v.put(plan+"prd.md", doc(stale, "9", slowCmd, "1"))
	v.slow(slowCmd, true)
	v.wantCut(plan+"prd.md:9", unmeasuredAbsent(owedRel), living(plan+"prd.md:4", "LIVING-STALE", stale))

	// What the limit left reads the project's own files alone: it is the project's to keep, and the sweep goes on.
	u := owedWorld(t)
	u.put(plan+"prd.md", doc(slowCmd, "1", countBeta, "7"))
	u.slow(slowCmd, false)
	if r, got, errOut := u.run(OwedVerb); r.Exit != 0 || got != unmeasuredAbsent(owedRel)+"\n" || errOut != "" {
		t.Errorf("the project's own: exit %d %q %q", r.Exit, got, errOut)
	}
	u.put(plan+"ux.md", doc(stale, "6"))
	if r, got, errOut := u.run(OwedVerb); r.Exit != 1 || got != unmeasuredAbsent(owedRel)+"\n"+living(plan+"ux.md:4", "LIVING-STALE", stale)+"\n" || errOut != "" {
		t.Errorf("a later document: exit %d %q %q", r.Exit, got, errOut)
	}

	// The limit reached while the operands of a broken living fence are read.
	z := owedWorld(t)
	const chain = "cd scripts/ai-dlc && wc -l tool.txt"
	z.put(plan+"prd.md", doc(stale, "9", chain, "", chain, ""))
	z.slow("wc -l tool.txt", true)
	if said := z.wantCut(plan+"prd.md:9", unmeasuredAbsent(owedRel), living(plan+"prd.md:4", "LIVING-STALE", stale)); !strings.Contains(said, " The same command also stands at line 13: ") {
		t.Errorf("the refusal does not name the other copy: %s", said)
	}
}

// What the refusal names clears it. The record's command is never run: its row comes to the block in the document.
func TestOwedLimitCleared(t *testing.T) {
	f, fresh := plan+"s7/story-repair-p1.md", plan+"s7/new.md"
	row := owedRow(f+":4", slowCmd)
	x := owedWorld(t)
	x.put(f, doc(slowCmd, "9", slowCmd, "2")) // the first copy is superseded by the one that is not reached
	x.put(fresh, doc(countBeta, "1"))
	x.owedRecord(row)
	ran := x.slow(slowCmd, false)
	if said := x.wantCut(f + ":9"); !strings.Contains(said, "The owed row "+f+":4 is judged by that command's block, ") {
		t.Errorf("the refusal does not name the row: %s", said)
	}
	// The document's way, a step at a time: the later copy alone is not enough, for the earlier one is then run.
	if said := x.wantCut(f + ":9"); !strings.Contains(said, " The same command also stands at line 4: change or remove every copy, or the next of them is run.") ||
		!strings.Contains(said, "When every copy is changed or gone the row reads MOVED") {
		t.Errorf("the refusal does not name the earlier copy: %s", said)
	}
	x.put(f, doc(slowCmd, "9", countBeta, "1"))
	if said := x.wantCut(f + ":4"); strings.Contains(said, "The same command also") || !strings.Contains(said, "When the block is changed or gone the row reads MOVED") {
		t.Errorf("one copy is left: %s", said)
	}
	x.put(f, doc(slowCmd, "9", slowCmd, "2"))
	*ran = nil
	clear := func(what string, exit int, want string) {
		t.Helper()
		r, got, errOut := x.run(OwedVerb)
		if r.Exit != exit || got != want || errOut != "" {
			t.Errorf("%s: exit %d %q %q, want %d %q", what, r.Exit, got, errOut, exit, want)
		}
	}
	// The record's way, where the document may not be edited: the row goes to a block of another file.
	x.owedRecord(row, repoint(f+":4", fresh+":4", countBeta))
	clear("re-pointed", 0, "")
	// Every copy changed, as printed: the row, whose command is still in the record, runs nothing.
	x.owedRecord(row)
	x.put(f, doc(countBeta, "1", countAlpha, "2"))
	clear("every copy changed", 1, owedOpen(f+":4", "MOVED", slowCmd)+"\n")
	if want := []string{countBeta, countBeta, countAlpha}; !reflect.DeepEqual(*ran, want) {
		t.Errorf("run: %q, want %q", *ran, want)
	}
	// And the last step as printed, a REPOINTED row that names the new block: nothing is owed.
	x.owedRecord(row, repoint(f+":4", f+":4", countBeta))
	clear("every copy changed and the row re-pointed to the new block", 0, "")
	// A record of three copies: each earlier one is named.
	x.owedRecord(row)
	x.put(f, doc(slowCmd, "9", slowCmd, "8", slowCmd, "2"))
	if said := x.wantCut(f + ":14"); !strings.Contains(said, " also stands at line 4, 9: ") {
		t.Errorf("the refusal does not name both earlier copies: %s", said)
	}
	// A file that is no record runs every copy, the first one first. The printed step, a copy at a time, to its end.
	plain := plan + "s7/f.md"
	x.owedRecord(owedRow(plain+":4", slowCmd), owedRow(plain+":9", slowCmd))
	x.put(plain, doc(slowCmd, "9", slowCmd, "2"))
	if said := x.wantCut(plain + ":4"); !strings.Contains(said, " The same command also stands at line 9: change or remove every copy, or the next of them is run.") ||
		!strings.Contains(said, "The owed row "+plain+":4, "+plain+":9 is judged by") || !strings.Contains(said, "When every copy is changed or gone the row reads MOVED") {
		t.Errorf("a file that is no record: %s", said)
	}
	x.put(plain, doc(countBeta, "1", slowCmd, "2"))
	x.wantCut(plain + ":9")
	x.put(plain, doc(countBeta, "1", countAlpha, "2"))
	clear("every copy of it changed", 1, owedOpen(plain+":4", "MOVED", slowCmd)+"\n"+owedOpen(plain+":9", "MOVED", slowCmd)+"\n")
	x.owedRecord(owedRow(plain+":4", slowCmd), owedRow(plain+":9", slowCmd), repoint(plain+":4", plain+":4", countBeta), repoint(plain+":9", plain+":9", countAlpha))
	clear("and both rows re-pointed", 0, "")
	// A row that was re-pointed to the command comes to the block it was re-pointed to.
	x.put(f, doc(countBeta, "1", slowCmd, "2"))
	x.owedRecord(owedRow(plan+"s7/old.md:4", countAlpha), repoint(plan+"s7/old.md:4", f+":9", slowCmd))
	if said := x.wantCut(f + ":9"); !strings.Contains(said, "The owed row "+plan+"s7/old.md:4 is judged by that command's block, ") {
		t.Errorf("the refusal does not name the re-pointed row: %s", said)
	}

	// A living document that reads core is read whatever the record says: a re-point does not clear it and is not offered, an edit does.
	const slowCore = "grep -c alpha scripts/ai-dlc/tool.txt"
	y := owedWorld(t)
	prd := plan + "prd.md"
	y.put(prd, doc(slowCore, "1"))
	y.put(fresh, doc(countBeta, "1"))
	y.slow(slowCore, false)
	y.owedRecord(owedRow(prd+":4", slowCore))
	if said := y.wantCut(prd + ":4"); strings.Contains(said, "may not be edited") {
		t.Errorf("a way that does not clear it is offered: %s", said)
	}
	y.owedRecord(owedRow(prd+":4", slowCore), repoint(prd+":4", fresh+":4", countBeta))
	y.wantCut(prd + ":4")
	y.put(prd, doc(countBeta, "1"))
	if r, got, errOut := y.run(OwedVerb); r.Exit != 0 || got+errOut != "" {
		t.Errorf("the block replaced: exit %d %q %q", r.Exit, got, errOut)
	}
}

// An owed row is judged in a living document: the limit ends the reading there whatever the command reads, for what the rows
// of that file owe is then not known. Without the row the same document ends nothing.
func TestOwedLimitRowInALivingDocument(t *testing.T) {
	x := owedWorld(t)
	prd := plan + "prd.md"
	x.put(prd, doc(countAlpha, "2", slowCmd, "1"))
	x.slow(slowCmd, false)
	x.owedRecord(owedRow(prd+":4", countAlpha))
	x.wantCut(prd + ":9")
	x.owedRecord()
	if r, got, errOut := x.run(OwedVerb); r.Exit != 0 || got != unmeasuredEmpty(owedRel)+"\n" || errOut != "" {
		t.Errorf("no row judged there: exit %d %q %q", r.Exit, got, errOut)
	}
}

// Where no command of the living document reads core, the refusal names a second way: each owed row judged there re-pointed to
// another file. It is carried out to its end, in the ledger too. Where one reads core it would clear nothing, and is not named.
func TestOwedLimitLivingRepointed(t *testing.T) {
	const way, core = " A REPOINTED row in the owed-derivations record, not in that document, for each owed row that is judged in it, naming a block in another file, clears this too.", "grep -c alpha scripts/ai-dlc/tool.txt"
	fresh := plan + "s7/new.md"
	for _, f := range []string{plan + "prd.md", owedLedger} {
		x := owedWorld(t)
		x.put(fresh, doc(countBeta, "1"))
		x.put(f, doc(countAlpha, "2", slowCmd, "1"))
		x.slow(slowCmd, false)
		first, second := owedRow(f+":4", countAlpha), owedRow(f+":9", slowCmd)
		x.owedRecord(first, second)
		if said := x.wantCut(f + ":9"); !strings.Contains(said, way) || strings.Contains(said, "may not be edited") {
			t.Errorf("%s: the way that clears it is not named: %s", f, said)
		}
		x.owedRecord(first, second, repoint(f+":4", fresh+":4", countBeta))
		if said := x.wantCut(f + ":9"); !strings.Contains(said, way) {
			t.Errorf("%s: one row of two re-pointed: %s", f, said)
		}
		x.owedRecord(first, second, repoint(f+":4", fresh+":4", countBeta), repoint(f+":9", fresh+":4", countBeta))
		if r, got, errOut := x.run(OwedVerb); r.Exit != 0 || got+errOut != "" {
			t.Errorf("%s: each row re-pointed: exit %d %q %q", f, r.Exit, got, errOut)
		}
		// Behind the limit stands one that reads core.
		x.put(f, doc(countAlpha, "2", slowCmd, "1", core, "1"))
		x.owedRecord(first, second)
		if said := x.wantCut(f + ":9"); strings.Contains(said, way) {
			t.Errorf("%s: a way that does not clear it is named: %s", f, said)
		}
		x.owedRecord(first, second, repoint(f+":4", fresh+":4", countBeta), repoint(f+":9", fresh+":4", countBeta))
		x.wantCut(f + ":9")
		// One that reads core stands before the limit. Each row re-pointed clears this too, and the refusal does not say so.
		x.put(f, doc(core, "1", countAlpha, "2", slowCmd, "1"))
		first, second = owedRow(f+":9", countAlpha), owedRow(f+":14", slowCmd)
		x.owedRecord(first, second)
		if said := x.wantCut(f + ":14"); strings.Contains(said, way) {
			t.Errorf("%s: the way is named beside a command that reads core: %s", f, said)
		}
		x.owedRecord(first, second, repoint(f+":9", fresh+":4", countBeta), repoint(f+":14", fresh+":4", countBeta))
		if r, got, errOut := x.run(OwedVerb); r.Exit != 0 || got+errOut != "" {
			t.Errorf("%s: core before the limit, each row re-pointed: exit %d %q %q", f, r.Exit, got, errOut)
		}
	}
	// A row that cannot be placed ends the reading before the rows end, and the refusal still names the way.
	y, prd := owedWorld(t), plan+"prd.md"
	y.put(fresh, doc(countBeta, "1"))
	y.put(prd, doc(countAlpha, "2", countAlpha, "2", slowCmd, "1"))
	y.slow(slowCmd, false)
	y.owedRecord(owedRow(prd+":99", countAlpha))
	if said := y.wantCut(prd + ":14"); !strings.Contains(said, way) {
		t.Errorf("a row that cannot be placed: the way is not named: %s", said)
	}
	y.owedRecord(owedRow(prd+":99", countAlpha), repoint(prd+":99", fresh+":4", countBeta))
	if r, got, errOut := y.run(OwedVerb); r.Exit != 0 || got+errOut != "" {
		t.Errorf("a row that cannot be placed, re-pointed: exit %d %q %q", r.Exit, got, errOut)
	}
	// The same file when it is no living document has its own sentence.
	x := owedWorld(t)
	x.put(plan+"s7/f.md", doc(slowCmd, "1"))
	x.slow(slowCmd, false)
	x.owedRecord(owedRow(plan+"s7/f.md:4", slowCmd))
	if said := x.wantCut(plan + "s7/f.md:4"); strings.Contains(said, way) || !strings.Contains(said, "may not be edited") {
		t.Errorf("a document of the sprint: %s", said)
	}
}

// ownAsks makes the question whose repository GIT_DIR names the one that does not return, after the first few of them. Nothing
// waits. It counts those that were started.
func (x *tw) ownAsks(answered int) *int {
	n, real := 0, x.w.Run
	x.w.Run = func(c base.Cmd) base.Out {
		if !argvHas(c.Argv, "--absolute-git-dir") {
			return real(c)
		}
		if n++; c.Timeout != OwedCommandWait {
			x.t.Errorf("git was given %s, want %s", c.Timeout, OwedCommandWait)
		}
		if n > answered {
			return base.Out{Exit: -1, Err: base.ErrTimeout}
		}
		return real(c)
	}
	return &n
}

// A git that does not return from the question whose repository GIT_DIR names ends the reading, and is not started again. What
// was judged before it stands. With GIT_DIR unset it is never asked.
func TestOwedOwnershipHangs(t *testing.T) {
	const stale = "grep -c alpha scripts/ai-dlc/tool.txt"
	f, g, prd := plan+"s7/f.md", plan+"s7/g.md", plan+"prd.md"
	for name, c := range map[string]struct {
		answered int
		noRepo   bool
		rows     []record.OwedRow
		want     string
	}{
		"the first file":     {0, false, []record.OwedRow{owedRow(f+":4", countAlpha)}, ""},
		"the second file":    {2, false, []record.OwedRow{owedRow(f+":4", countAlpha), owedRow(g+":4", countBeta)}, owedOpen(f+":4", "STALE", countAlpha) + "\n"},
		"a living document":  {0, false, nil, unmeasuredEmpty(owedRel) + "\n"},
		"its operands":       {2, false, nil, unmeasuredEmpty(owedRel) + "\n"},
		"the third question": {2, true, []record.OwedRow{owedRow(f+":4", countAlpha)}, ""},
	} {
		x := owedWorld(t)
		x.put(f, doc(countAlpha, "9"))
		x.put(g, doc(countBeta, "1"))
		if len(c.rows) == 0 {
			x.put(prd, doc(stale, "9"))
		}
		x.owedRecord(c.rows...)
		dir := x.w.Root + "/.git"
		if c.noRepo {
			dir = basetest.Twin(t, x.w)
			if err := os.RemoveAll(x.abs(".git")); err != nil {
				t.Fatal(err)
			}
		}
		n := x.ownAsks(c.answered)
		plain := x.w
		x.w = basetest.Inherit(plain, "GIT_DIR", dir)
		r, got, errOut := x.run(OwedVerb)
		if r.Exit != 2 || got != c.want || *n != c.answered+1 || !strings.HasPrefix(errOut, "REFUSED: git did not return within 30m0s. Run this again with GIT_DIR unset: ") ||
			!strings.Contains(errOut, "Git was asked in "+x.w.Root+" whose repository GIT_DIR names") {
			t.Errorf("%s: exit %d, %d questions, %q %q", name, r.Exit, *n, got, errOut)
		}
		// The printed words in front of a command take the variable from it.
		_, rest, _ := strings.Cut(errOut, "put `")
		words, _, _ := strings.Cut(rest, "`")
		show := []string{"sh", "-c", "echo ${GIT_DIR-unset}"}
		with := x.w.Run(base.Cmd{Dir: x.w.Root, Argv: show})
		without := x.w.Run(base.Cmd{Dir: x.w.Root, Argv: append(strings.Split(words, " "), show...)})
		if string(with.Stdout) != dir+"\n" || string(without.Stdout) != "unset\n" {
			t.Errorf("%s: %q: GIT_DIR is %q, and %q behind the printed words", name, words, with.Stdout, without.Stdout)
		}
		// The cure: the same tree with the variable unset is judged, and git is not asked.
		*n, x.w = 0, plain
		if r, got, errOut := x.run(OwedVerb); r.Exit != 1 || !strings.Contains(got, "STALE\t") || errOut != "" || *n != 0 {
			t.Errorf("%s, GIT_DIR unset: exit %d, %d questions, %q %q", name, r.Exit, *n, got, errOut)
		}
	}
}

// The questions of any other caller, whose repository GIT_DIR names, get no limit from this package.
func TestRunOwnershipHasNoLimit(t *testing.T) {
	x := newWorld(t)
	n, real := 0, x.w.Run
	x.w.Run = func(c base.Cmd) base.Out {
		if argvHas(c.Argv, "--absolute-git-dir") {
			if n++; c.Timeout != 0 {
				t.Errorf("git was given %s", c.Timeout)
			}
		}
		return real(c)
	}
	x.w = basetest.Inherit(x.w, "GIT_DIR", x.w.Root+"/.git")
	if rep := Run(x.w, Options{Targets: []string{x.put("m.md", doc(countAlpha, "2"))}}); rep.Refused != "" || n == 0 {
		t.Errorf("%d questions, %q", n, rep.Refused)
	}
}

// A command that holds a tab is shown quoted, and the refusal around it stays as it is.
func TestOwedLimitCommandWithATab(t *testing.T) {
	const tabbed = "grep -c alpha\tscripts/ai-dlc/tool.txt"
	x := owedWorld(t)
	x.put(plan+"prd.md", doc(tabbed, "1"))
	x.slow(tabbed, false)
	if said := x.wantCut(plan+"prd.md:4", unmeasuredAbsent(owedRel)); !strings.Contains(said, "It is `$ "+`"grep -c alpha\tscripts/ai-dlc/tool.txt"`+"`. To clear this, ") {
		t.Errorf("the command is not shown by itself: %s", said)
	}
}

// The ledger's rows are not edited, so its refusal names other ways. Each is carried out as it is printed, and the sweep then
// goes through: the stale block behind the command, which it had not reached, is judged and is open.
func TestOwedLimitClearedInTheLedger(t *testing.T) {
	const stale = "grep -c alpha scripts/ai-dlc/tool.txt"
	x := owedWorld(t)
	ledger := out + "/ai-dlc-update/push-candidate-ledger.md"
	x.put(ledger, doc(slowCmd, "1", stale, "9"))
	x.put("slow.txt", strings.Repeat("alpha\n", 100))
	// The command takes the whole limit for as long as what it reads is large.
	quick := x.w.Run
	x.slow(slowCmd, false)
	slow := x.w.Run
	x.w.Run = func(c base.Cmd) base.Out {
		if st, err := os.Stat(x.abs("slow.txt")); err == nil && st.Size() < 100 {
			return quick(c)
		}
		return slow(c)
	}
	said := x.wantCut(ledger+":4", unmeasuredAbsent(owedRel))
	at := 0
	for _, part := range []string{"No row appended to this file clears it: every block of the file is run each time", "Make what the command reads small enough that it ends within the limit",
		"Where that cannot be done, ask the operator for leave to edit this one block"} {
		i := strings.Index(said[at:], part)
		if i < 0 {
			t.Fatalf("the refusal does not say, in its place, %q: %s", part, said)
		}
		at += i
	}
	if strings.Contains(said, "or remove the block") {
		t.Errorf("the refusal tells to remove a row of the ledger: %s", said)
	}
	through := func(what string) {
		t.Helper()
		r, got, errOut := x.run(OwedVerb)
		if want := unmeasuredAbsent(owedRel) + "\n" + openLine(ledger+":9", "LIVING-STALE", stale, "-", "living-sweep") + "\n"; r.Exit != 1 || got != want || errOut != "" {
			t.Errorf("%s: exit %d %q %q, want 1 %q", what, r.Exit, got, errOut, want)
		}
	}
	// It is so that an appended row clears nothing.
	// Behind the appended copy stands a block that reads core, so that the limit there ends the sweep too.
	const last = "grep -c beta scripts/ai-dlc/tool.txt"
	x.put(ledger, doc(slowCmd, "1", stale, "9", slowCmd, "1", last, "0"))
	if said := x.wantCut(ledger+":4", unmeasuredAbsent(owedRel)); !strings.Contains(said, "ask the operator for leave to edit each of the blocks at lines 4, 14, which hold this command: ") ||
		strings.Contains(said, "this one block") || strings.Contains(said, "remove") {
		t.Errorf("the refusal does not name both blocks: %s", said)
	}
	// Each of them is edited, the appended one still there when the first is.
	open := openLine(ledger+":9", "LIVING-STALE", stale, "-", "living-sweep")
	x.put(ledger, doc(countBeta, "1", stale, "9", slowCmd, "1", last, "0"))
	x.wantCut(ledger+":14", unmeasuredAbsent(owedRel), open)
	x.put(ledger, doc(countBeta, "1", stale, "9", countAlpha, "2", last, "0"))
	through("each block edited")
	// And the stale block closed by a later one, which the limit no longer hides: nothing is open.
	x.put(ledger, doc(countBeta, "1", stale, "9", countAlpha, "2", last, "0", stale, "1"))
	if r, got, errOut := x.run(OwedVerb); r.Exit != 0 || got != unmeasuredAbsent(owedRel)+"\n" || errOut != "" {
		t.Errorf("nothing left open: exit %d %q %q", r.Exit, got, errOut)
	}
	// The edit of the one block.
	x.put(ledger, doc(countBeta, "1", stale, "9"))
	through("the block edited")
	// What the command reads made small, and no edit.
	x.put(ledger, doc(slowCmd, "1", stale, "9"))
	x.put("slow.txt", "alpha\n")
	through("what it reads made small")
}

// An earlier end that the caller set still ends a start, and is no limit of one command: the file is unassessed, as it was.
// Nothing but the owed reader gives a start the limit.
func TestOwedLimitAndADeadline(t *testing.T) {
	x := owedWorld(t)
	f := plan + "s7/f.md"
	x.put(f, doc(slowCmd, "1"))
	x.owedRecord(owedRow(f+":4", slowCmd))
	real := x.w.Run
	var given []time.Duration
	x.w.Run = func(c base.Cmd) base.Out {
		if argvHas(c.Argv, runScript) {
			given = append(given, c.Timeout)
			return base.Out{Exit: -1, Err: base.ErrTimeout}
		}
		return real(c)
	}
	now := x.w.Now()
	x.w.Now = func() time.Time { return now }
	near := OwedCheck(x.w, OwedOptions{Deadline: now.Add(OwedCommandWait - time.Second)})
	if near.Exit() != 1 || !reflect.DeepEqual(near.Lines, []string{owedOpen(f+":4", "UNASSESSED", slowCmd)}) {
		t.Errorf("an earlier deadline: %+v", near)
	}
	far := OwedCheck(x.w, OwedOptions{Deadline: now.Add(OwedCommandWait + time.Second)})
	if far.Exit() != 2 || !strings.Contains(far.Refused, "the command at "+f+":4 did not return within 30m0s") {
		t.Errorf("a later deadline: %+v", far)
	}
	Run(x.w, Options{Targets: []string{f}})
	RunCommand(x.w, "", slowCmd, time.Time{})
	RunCommand(x.w, "", slowCmd, now.Add(time.Hour))
	if want := []time.Duration{OwedCommandWait - time.Second, OwedCommandWait, 0, 0, time.Hour}; !reflect.DeepEqual(given, want) {
		t.Errorf("the starts were given %v, want %v", given, want)
	}
}
