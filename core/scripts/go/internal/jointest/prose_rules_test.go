package jointest

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/checks"
	"ai-dlc/internal/gate"
	"ai-dlc/internal/round"
)

// These tests hold rules that stand in prose only, over the files the installer ships.

// proseFiles is the text of every tracked .md file directly in one of the directories, or anywhere under one
// that ends in a slash, by its path from the root.
func proseFiles(t *testing.T, root string, dirs ...string) map[string]string {
	t.Helper()
	files := map[string]string{}
	for _, p := range filesToRead(t, root, "") {
		for _, d := range dirs {
			if !strings.HasSuffix(p, ".md") || filepath.Dir(p) != d && !(strings.HasSuffix(d, "/") && strings.HasPrefix(p, d)) {
				continue
			}
			b, err := os.ReadFile(filepath.Join(root, p))
			if err != nil {
				t.Fatalf("%s: %v", p, err)
			}
			if why := OddBytes(string(b)); why != "" {
				t.Fatalf("%s %s", p, why)
			}
			files[p] = string(b)
			break
		}
	}
	return files
}

func rows(sites []ProseSite) string {
	s := []string{}
	for _, x := range sites {
		s = append(s, fmt.Sprintf("%d:%v", x.Line, x.OK))
	}
	return strings.Join(s, " ")
}

const (
	skillDir = "core/skills/ai-dlc"
	// The one address that was seen to arrive. A rule and its sites changed together to another one still fail.
	leadAddress = `to: "main"`
	// How many instructions the files held when the floor was set: fewer means the shapes no longer see them.
	leadFloor = 23
)

// TestTeammatesAreToldTheLeadsAddress: a teammate loads no rule body, so every instruction to message or escalate
// to the lead carries the address Rule 28 gives.
func TestTeammatesAreToldTheLeadsAddress(t *testing.T) {
	files := proseFiles(t, repoRoot(t), skillDir, skillDir+"/steps/", skillDir+"/rule-bodies/", "core/team-roles/")
	if a := LeadAddress(files[skillDir+"/rule-bodies/rule-28.md"]); a != leadAddress {
		t.Fatalf("Rule 28's sentence on how a teammate reaches the lead gives %q, want %s", a, leadAddress)
	}
	n := 0
	for p, text := range files {
		for _, s := range LeadSites(text, leadAddress) {
			n++
			if !s.OK {
				t.Errorf("%s:%d: tells a teammate to write to the lead without %s", p, s.Line, leadAddress)
			}
		}
	}
	if n < leadFloor {
		t.Errorf("found %d such instructions, want at least %d", n, leadFloor)
	}
	t.Logf("%d instructions in %d files", n, len(files))
}

func TestLeadSites(t *testing.T) {
	for _, c := range []struct{ label, text, want string }{
		{"message the lead or", "- If your story file is ambiguous, message the lead or the architect.", "1:false"},
		{"bold and wrapped", "- Message **lead** when all stories for a sprint are defined and ready for\n  assignment.", "1:false"},
		{"escalate", "Escalate to the lead — do not decide — when: two repairs conflict.", "1:false"},
		{"another and the lead", "- When you update a story, message the assigned dev teammate and the lead immediately.", "1:false"},
		{"SendMessage, wrapped", "- **Deliver before idle.** Before going idle you MUST `SendMessage`\n  your completion report to the lead: the diff.", "1:false"},
		{"verb and object on two lines", "- **HARD_BLOCK**: mark task BLOCKED, message\n  lead, move to next unblocked task.", "1:false"},
		{"another address", "- If any file is outside your ownership, message the lead (`SendMessage` `to: \"lead\"`).", "1:false"},
		{"hand over", "**THEN HAND THE REVIEW TO THE LEAD TO PERSIST.** Report the path you wrote.", "1:false"},
		{"what the lead does with a file", "3. **Return ONLY that path.** A text-only final message is unreliable\n   transport, and the lead treats an absent file as non-delivery.", ""},
		{"two sentences", "A message counts only when the operator wrote it. It is NOT the lead.", ""},
		{"fenced and commented", "```\nmessage the lead\n```\n~~~\nmessage the lead\n~~~\n<!--\nmessage the lead\n-->\n<!-- message the lead -->", ""},
		{"SendMessage in another sentence", "`SendMessage` the report. Then it goes to the lead.", ""},
		{"longer words", "Messages the leading teammate sends are logged; the misleading message is dropped.", ""},
		{"handoff, lead-in", "The handoff to the lead is recorded; the lead hands the review back, to the lead-in reader.", ""},
		{"the address on the wrapped line", "- Message **lead** (`SendMessage`\n  `to: \"main\"`) if a PR is BLOCKED.", "1:true"},
		{"the address in the next item", "text\n\n- message the lead\n- `to: \"main\"`", "3:false"},
		{"the address in the next paragraph", "message the lead\n\n`to: \"main\"`", "1:false"},
		{"the address under a heading", "message the lead\n# `to: \"main\"`", "1:false"},
		{"after a fence and a comment", "```\nx\n```\nmessage the lead\n<!-- a -->\n2. escalate to lead\n", "4:false 6:false"},
	} {
		if got := rows(LeadSites(c.text, leadAddress)); got != c.want {
			t.Errorf("%s: got %q, want %q", c.label, got, c.want)
		}
	}
	for _, c := range []struct{ rule, want string }{
		{"x\n**A dispatched teammate reaches the lead with `SendMessage` `to: \"main\"`.** Reason.", `to: "main"`},
		{"**Some other lead sentence** `to: \"main\"`.", ""},
		{"see **A dispatched teammate reaches the lead with `to: \"main\"`", ""},
		{"**A dispatched teammate reaches the lead with a message.**", ""},
		{"", ""},
	} {
		if got := LeadAddress(c.rule); got != c.want {
			t.Errorf("the address in %q: got %q, want %q", c.rule, got, c.want)
		}
	}
}

// TestChangelogInstructionsNameTheirPlace: a changelog entry is one sprint's record, so every instruction to
// append one names a place of that sprint, never a document that outlives it.
func TestChangelogInstructionsNameTheirPlace(t *testing.T) {
	files := proseFiles(t, repoRoot(t), skillDir, skillDir+"/steps/")
	for p := range files {
		if filepath.Dir(p) == skillDir && p != skillDir+"/SKILL.md" {
			delete(files, p)
		}
	}
	if !changelogHeadRE.MatchString(files[skillDir+"/steps/_gate-procedures.md"]) {
		t.Errorf("steps/_gate-procedures.md has no section %q, and the instructions point at it", changelogSection)
	}
	n, in, slotted, pointing := 0, 0, 0, 0
	for p, text := range files {
		sites := ChangelogSites(text)
		for _, s := range sites {
			if !s.OK {
				t.Errorf("%s:%d: an instruction to append a changelog names neither %s, the section %q nor a story", p, s.Line, changelogSlot, changelogSection)
			}
			if strings.Contains(s.Text, changelogSlot) {
				slotted++
			}
		}
		n += len(sites)
		if len(sites) > 0 {
			in++
		}
		if strings.Contains(text, changelogSection) {
			pointing++
		}
	}
	if n < 6 || in < 4 || slotted < 4 || pointing < 5 {
		t.Errorf("found %d instructions in %d files, %d with the sprint's path, and %d files that name the section; want at least 6, 4, 4 and 5", n, in, slotted, pointing)
	}
	t.Logf("%d instructions in %d files; path in %d, section in %d", n, in, slotted, pointing)
}

func TestChangelogSites(t *testing.T) {
	for _, c := range []struct{ label, text, want string }{
		{"a lasting document", "x\nAppend a brief changelog to the brief.", "2:false"},
		{"the sprint's path", "append the step's changelog to `s<N>/changelog-prd.md`", "1:true"},
		{"the path three lines on", "Append a changelog\na\nb\nto `s<N>/changelog-prd.md`", "1:true"},
		{"the path four lines on", "Append a changelog\na\nb\nc\nto `s<N>/changelog-prd.md`", "1:false"},
		{"the section", "append changelog (\"Where a changelog is written\" below)", "1:true"},
		{"a story", "appending the changelog to the Story file", "1:true"},
		{"another verb", "write the changelog to the brief", ""},
		{"two sentences", "Append the row. The changelog is the lead's.", ""},
		{"too far apart", "append " + strings.Repeat("x", 48) + " changelog", ""},
		{"two in one reach", "Append a changelog to the brief\nand append a changelog to\n`s<N>/changelog-prd.md`", "1:true 2:true"},
	} {
		if got := rows(ChangelogSites(c.text)); got != c.want {
			t.Errorf("%s: got %q, want %q", c.label, got, c.want)
		}
	}
	for text, want := range map[string]bool{
		"## Where a changelog is written\n": true, "a\n### Where a changelog is written, and why": true,
		"see \"Where a changelog is written\"": false, "# Where a changelog is written": false,
	} {
		if changelogHeadRE.MatchString(text) != want {
			t.Errorf("a heading in %q: want %v", text, want)
		}
	}
}

// fastTrackWrong runs the command on each seeded impact file and returns the seeds it answers wrongly.
func fastTrackWrong(t *testing.T, command string) []string {
	t.Helper()
	dir := t.TempDir()
	const none = "- FR-S1-1: architecture_impact: none\n"
	wrong := []string{}
	for _, c := range []struct {
		label, text string
		want        int
	}{
		{"one none", none, 0},
		{"all none", none + "text\n" + none, 0},
		{"none-for-now last", none + "- FR-S1-2: architecture_impact: none-for-now\n", 1},
		{"none-for-now first", "- FR-S1-2: architecture_impact: none-for-now\n" + none, 1},
		{"an impact behind a none", none + "- FR-S1-2: architecture_impact: adds a queue\n", 1},
		{"an impact that ends in none", "architecture_impact: the old cache becomes none\n", 1},
		{"None", "architecture_impact: None\n", 1},
		{"a blank behind it", "architecture_impact: none \n", 1},
		{"a word behind it", "architecture_impact: none yet\n", 1},
		{"an impact", "architecture_impact: adds a queue\n", 1},
		{"an empty file", "", 1},
		{"no such line", "no relevant line here\n", 1},
		{"no file", "", -1},
	} {
		f := filepath.Join(dir, "impact.md")
		if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if c.want >= 0 {
			if err := os.WriteFile(f, []byte(c.text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		cmd := exec.Command("/bin/bash", "-c", command)
		cmd.Dir = dir
		cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + dir, "TMPDIR=" + dir, "f=" + f}
		got, exit := 0, (*exec.ExitError)(nil)
		if err := cmd.Run(); errors.As(err, &exit) {
			got = exit.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		// The seats row of the gates asks the same question in Go.
		if c.want >= 0 && round.FastTrackNone([]byte(c.text)) != (c.want == 0) {
			wrong = append(wrong, c.label+": round.FastTrackNone differs")
		}
		if c.want < 0 && got == 0 || c.want >= 0 && got != c.want {
			wrong = append(wrong, fmt.Sprintf("%s: exit %d", c.label, got))
		}
	}
	return wrong
}

// TestFastTrackPredicate takes the command under the marker in steps/architecture.md and runs it: the step may be
// skipped only when every architecture_impact line reads none and there is one.
func TestFastTrackPredicate(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(repoRoot(t), skillDir, "steps", "architecture.md"))
	if err != nil {
		t.Fatal(err)
	}
	command, err := FastTrackLine(string(b))
	if err != nil {
		t.Fatalf("steps/architecture.md: %v", err)
	}
	if wrong := fastTrackWrong(t, command); len(wrong) != 0 {
		t.Errorf("the command of steps/architecture.md answers these impact files wrongly: %s\n%s", strings.Join(wrong, "; "), command)
	}
	// A looser command must be caught, and so must one the shell cannot run.
	for command, want := range map[string]string{
		`grep -q "architecture_impact: none" "$f"`: "none-for-now last: exit 0; none-for-now first: exit 0; an impact behind a none: exit 0; a blank behind it: exit 0; a word behind it: exit 0",
		`awk '{' "$f"`: "one none: exit 2",
	} {
		if got := strings.Join(fastTrackWrong(t, command), "; "); !strings.HasPrefix(got, want) {
			t.Errorf("%s: got %q, want %q", command, got, want)
		}
	}
}

func TestFastTrackLine(t *testing.T) {
	const m, f = "  <!-- FAST_TRACK_PREDICATE -->\n", "  ```\n"
	for _, c := range []struct{ label, text, want, err string }{
		{"as it is written", "text\n" + m + f + "  awk x\n" + f + "more", "awk x", ""},
		{"no marker", f + "awk x\n" + f, "", "is not there"},
		{"two markers", m + f + "awk x\n" + f + m + f + "awk y\n" + f, "", "twice"},
		{"no fence", m + "awk x\n" + f, "", "one line"},
		{"a line before the fence", m + "text\nawk x\n" + f, "", "one line"},
		{"two lines", m + f + "awk x\nawk y\n" + f, "", "one line"},
		{"an empty line", m + f + "\n" + f, "", "one line"},
		{"cut off", m + f, "", "one line"},
	} {
		got, err := FastTrackLine(c.text)
		if got != c.want || (err == nil) != (c.err == "") || err != nil && !strings.Contains(err.Error(), c.err) {
			t.Errorf("%s: got %q, %v", c.label, got, err)
		}
	}
}

func TestOddBytes(t *testing.T) {
	for text, bad := range map[string]bool{"a\x00b": true, "a\xffb": true, "a — \u00a0é\r\n": false, "": false} {
		if (OddBytes(text) != "") != bad {
			t.Errorf("%q: %q", text, OddBytes(text))
		}
	}
}

// TestFastTrackNamesAgree: the three steps of the fast track name the same file, line and log entry.
func TestFastTrackNamesAgree(t *testing.T) {
	files := proseFiles(t, repoRoot(t), skillDir+"/steps/")
	step := func(name string) string { return files[skillDir+"/steps/"+name+".md"] }
	if missing := FastTrackNames(step("requirements"), step("architecture"), step("gate-validation")); len(missing) != 0 {
		t.Errorf("the fast track is not named in all its steps: %s", strings.Join(missing, "; "))
	}
	const file, none, log = "`s1/architecture-impact.md`\n", "`architecture_impact: none`\n", "`fast_track: architecture-impact-none`\n"
	const shown = "- FR-1: architecture_impact: none\n"
	req, arch := "### 4. a\n"+file+shown+"### 5. b\n", file+none+log
	gate := "### 20. x\n" + arch + "`architecture.md`\n### 21. y\n"
	for _, c := range []struct{ label, req, arch, gate, want string }{
		{"all there", req, arch, gate, ""},
		{"named in section 5 only", "### 4. a\n### 5. b\n" + file + shown, arch, gate,
			"requirements.md section 4: architecture-impact.md`; requirements.md section 4: architecture_impact: none"},
		{"a longer line shown", "### 4. a\n" + file + "architecture_impact: none-for-now\n", arch, gate,
			"requirements.md section 4: architecture_impact: none"},
		{"only the predicate holds the line", req, file + log + "awk '/architecture_impact: none$/'", gate,
			"architecture.md: `architecture_impact: none`"},
		{"a longer log entry", req, arch, strings.Replace(gate, "impact-none`", "impact-none-declared`", 1),
			"gate-validation.md check 20: `fast_track: architecture-impact-none`"},
		{"named in another check only", req, arch, "### 2. a\n" + arch + "### 20. x\n" + file + none + "`architecture.md`\n### 21. y\n" + arch,
			"gate-validation.md check 20: `fast_track: architecture-impact-none`"},
		{"the predicate's file not named", req, arch, "### 20. x\n" + arch, "gate-validation.md check 20: `architecture.md`"},
		{"no such heading", req, arch, "see " + gate[:len(gate)-10],
			"gate-validation.md check 20: architecture-impact.md`; gate-validation.md check 20: `architecture_impact: none`; " +
				"gate-validation.md check 20: `fast_track: architecture-impact-none`; gate-validation.md check 20: `architecture.md`"},
	} {
		if got := strings.Join(FastTrackNames(c.req, c.arch, c.gate), "; "); got != c.want {
			t.Errorf("%s: got %q, want %q", c.label, got, c.want)
		}
	}
}

// spinePaths is the two files row 30 of the story gate reads, as the rulebook writes the sprint.
func spinePaths(t *testing.T) (spine, lint string) {
	t.Helper()
	g, ok := gate.Table("story")
	if !ok {
		t.Fatal("there is no story gate")
	}
	for _, r := range g.Rows {
		if r.ID != "30" {
			continue
		}
		paths := []string{}
		for _, flag := range []string{"--spine", "--spine-lint"} {
			i := slices.Index(r.Args, flag)
			if i < 0 || i+1 >= len(r.Args) || !strings.Contains(r.Args[i+1], "{SPRINT}") {
				t.Fatalf("row 30 of the story gate gives %s no path of the sprint: %q", flag, r.Args)
			}
			paths = append(paths, strings.ReplaceAll(r.Args[i+1], "{SPRINT}", "<N>"))
		}
		return paths[0], paths[1]
	}
	t.Fatal("the story gate has no row 30")
	return "", ""
}

// TestSpinePathsNamed: the steps that write and read the spine and its lint file name the paths the story gate reads.
func TestSpinePathsNamed(t *testing.T) {
	files := proseFiles(t, repoRoot(t), skillDir+"/steps/")
	step := func(name string) string { return files[skillDir+"/steps/"+name+".md"] }
	realSpine, realLint := spinePaths(t)
	if missing := SpinePathsNamed(step("architecture"), step("gate-validation"), step("stories-test-strategy"), realSpine, realLint); len(missing) != 0 {
		t.Errorf("the paths row 30 reads are not named: %s", strings.Join(missing, "; "))
	}
	const spine, lint = "p/s<N>/spine/SPINE.md", "p/s<N>/lint.json"
	const both = "`" + spine + "` and\n`--spine-lint " + lint + "`\n"
	const run = "`uv run .claude/skills/bmad-architecture/scripts/lint_spine.py --workspace p/s<N>/spine/ -o " + lint + "`.\n"
	const selfHead, joinHead = "   **Authoring self-check.** Lint:\n", "**Spec-join check, last.** Lint:\n"
	const self, join = selfHead + run + "`strategy self-check` " + both, joinHead + run + "`gate verdict check spec-join` " + both
	arch, gateText := "### 2. a\n"+both+run+"### 3. b\n", "### 30. x\n"+both+run+"### 31. y\n"
	stories := self + "\n" + join
	const inArch, inGate = "architecture.md section 2: ", "gate-validation.md check 30: "
	const inSelf, inJoin = "stories-test-strategy.md authoring self-check: ", "stories-test-strategy.md spec-join check: "
	const command = "the lint command"
	for _, c := range []struct{ label, arch, gate, stories, want string }{
		{"all there", arch, gateText, stories, ""},
		{"a path only in another section", arch, "### 30. x\n`" + spine + "`\n" + run + "### 31. y\n" + lint + "\n", stories, inGate + lint},
		{"the command writes the lint elsewhere", strings.Replace(arch, "-o "+lint, "-o lint.json", 1), gateText, stories, inArch + command},
		{"the command reads another directory", strings.Replace(arch, "--workspace p/s<N>/spine/", "--workspace p/s<N>/", 1), gateText, stories,
			inArch + command},
		{"a longer lint path", arch, strings.Replace(gateText, "lint.json`\n", "lint.json.old`\n", 1), stories, inGate + lint},
		{"the spine by its bare name", "### 2. a\n`SPINE.md` " + lint + "\n" + run, gateText, stories, inArch + spine},
		{"only the self-check has them", arch, gateText, self + "\n" + joinHead + "run it\n\n" + both + run,
			inJoin + spine + "; " + inJoin + lint + "; " + inJoin + command},
		{"only the spec-join check has them", arch, gateText, selfHead + "run it\n\n" + join,
			inSelf + spine + "; " + inSelf + lint + "; " + inSelf + command},
		{"check 30 without the lint", arch, strings.Replace(gateText, run, "", 1), stories, inGate + command},
		{"the self-check without the lint", arch, gateText, strings.Replace(stories, run, "", 1), inSelf + command},
		{"the spec-join check without the lint", arch, gateText, self + "\n" + strings.Replace(join, run, "", 1), inJoin + command},
		{"the lint after the self-check", arch, gateText, selfHead + "`strategy self-check` " + both + run + "\n" + join,
			inSelf + command + " before strategy self-check"},
		{"the lint after the spec-join check", arch, gateText, self + "\n" + joinHead + "`check spec-join` " + both + run,
			inJoin + command + " before check spec-join"},
		{"the self-check does not name its program", arch, gateText, strings.Replace(stories, "strategy self-check", "it", 1),
			inSelf + command + " before strategy self-check"},
		{"no such heading", "see " + arch[4:], gateText, stories, inArch + spine + "; " + inArch + lint + "; " + inArch + command},
	} {
		if got := strings.Join(SpinePathsNamed(c.arch, c.gate, c.stories, spine, lint), "; "); got != c.want {
			t.Errorf("%s: got %q, want %q", c.label, got, c.want)
		}
	}
}

// TestRetroReadsWhatItRotates: the retro step names the archives of the sprint before for each log the size check
// rotates, in section 3 or 4b, and names the audit's line for damaged lines.
func TestRetroReadsWhatItRotates(t *testing.T) {
	root := repoRoot(t)
	retro := proseFiles(t, root, skillDir+"/steps/")[skillDir+"/steps/retro.md"]
	audit, err := os.ReadFile(filepath.Join(root, "core/scripts/go/internal/steer/audit.go"))
	if err != nil {
		t.Fatal(err)
	}
	if missing := ArchivesUnread(retro, checks.ArtifactBudgetRotated()); len(missing) != 0 {
		t.Errorf("steps/retro.md does not name what was archived between two sprints: %s", strings.Join(missing, "; "))
	}
	if missing := DamagedUnnamed(retro, string(audit)); len(missing) != 0 {
		t.Errorf("steps/retro.md does not name the audit's line: %s", strings.Join(missing, "; "))
	}
}

func TestRetroArchiveRules(t *testing.T) {
	const at = "_bmad-output/implementation-artifacts/"
	read := func(slot string, logs ...string) (text string) {
		for _, log := range logs {
			text += "`" + at + slot + "/" + log + "-archive-*.md`\n"
		}
		return text
	}
	four := []string{"a-log.md", "b-log.md", "c-log.md", "d-log.md"}
	const third, fourth, unread = "### 3. a\n", "### 4. b\n### 4b. c\n", at + "s<N-1>/b-log-archive-*.md"
	rest := third + read("s<N-1>", "a-log", "c-log") + fourth + read("s<N-1>", "d-log")
	all := rest + read("s<N-1>", "b-log")
	for _, c := range []struct {
		label, text string
		logs        []string
		want        string
	}{
		{"all there", all, four, ""},
		{"one log missing", rest, four, unread},
		{"the path only in another section", rest + "### 5b. d\n" + read("s<N-1>", "b-log"), four, unread},
		{"the sprint's own slot", rest + read("s<N>", "b-log"), four, unread},
		{"no logs", all, nil, "found 0 logs to look for, want at least 4"},
	} {
		if got := strings.Join(ArchivesUnread(c.text, c.logs), "; "); got != c.want {
			t.Errorf("%s: got %q, want %q", c.label, got, c.want)
		}
	}
	const source = "line += fmt.Sprintf(\" (%d damaged line(s) left out)\", rep.Damaged)\n" +
		"fmt.Fprintf(w.Stdout, \"odd lines       : %d left out, the first is %s\\n\", rep.Damaged, rep.DamagedAt)\n"
	const named, gone = "### 4b. a\nan `odd lines` line\n### 5b. b\n", "section 4b: `odd lines`"
	for _, c := range []struct{ label, retro, source, want string }{
		{"named", named, source, ""},
		{"only in another section", "### 4b. a\n### 5b. b\nan `odd lines` line\n", source, gone},
		{"without backquotes", "### 4b. a\nodd lines\n", source, gone},
		{"the count's line only", named, source[:strings.Index(source, "fmt.Fprintf")], "the label of the damaged lines is not in the audit's source"},
	} {
		if got := strings.Join(DamagedUnnamed(c.retro, c.source), "; "); got != c.want {
			t.Errorf("%s: got %q, want %q", c.label, got, c.want)
		}
	}
}
