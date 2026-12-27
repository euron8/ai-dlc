package seal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// tShell is a shell file of this repo that the Go here is compared with, by its directory under core/ and
// its name. Where this repo's shell is not beside the module (an installed tree) the comparison is skipped;
// in the distribution a missing file fails the test, so the comparison cannot silently stop running.
func tShell(t *testing.T, w base.World, dir, name string) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("..", "..", "..", "..", dir, name+"."+"sh"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); err != nil {
		d, _ := os.Getwd()
		for ; filepath.Dir(d) != d; d = filepath.Dir(d) {
			_, e1 := os.Stat(filepath.Join(d, "VERSION"))
			if st, e2 := os.Stat(filepath.Join(d, "core")); e1 == nil && e2 == nil && st.IsDir() {
				t.Fatalf("the shell file %s was not found in the distribution at %s: the comparison did not run", p, d)
			}
		}
		t.Skip("the shell this compares with is not beside the module")
	}
	if out := w.Run(base.Cmd{Argv: []string{"jq", "--version"}}); out.Err != nil || out.Exit != 0 {
		t.Skip("jq is not on the path")
	}
	return p
}

// tBash runs bash with arguments and gives back what it printed and its exit.
func tBash(t *testing.T, w base.World, env []string, stdin string, args ...string) (string, int) {
	t.Helper()
	out := w.Run(base.Cmd{Argv: append([]string{"bash"}, args...), Env: env, Stdin: []byte(stdin)})
	if out.Err != nil {
		t.Fatalf("bash %v: %v", args, out.Err)
	}
	return string(out.Stdout), out.Exit
}

func tLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

var tTS = regexp.MustCompile(`"ts":"[^"]*"`)

func tNoTS(line string) string { return tTS.ReplaceAllString(line, `"ts":""`) }

// The Go answers as the shell program did for the same files, ledger and hook payloads. The program's answers are
// recorded (testdata/answers); what it printed as errors is not kept. The rows it wrote stand in its answer, with
// no time, and not in the ledger of this test. Its two sealed sets are held by the tables of TestSealedSets.
func TestAgainstShell(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	state := tState(w)
	wt := tWorktree(t, w)
	stray, err := filepath.EvalSymlinks(t.TempDir()) // no repository holds it
	if err != nil {
		t.Fatal(err)
	}

	calls := basetest.Kept(t, 43).Calls(t, "{ROOT}", w.Root, "{WT}", wt, "{STRAY}", stray, "{OUT}", record.OutputName)
	// ask gives the program's answer to its arguments; about is what it read: files, and the ledger's rows for them.
	ask := func(about string, args ...string) (string, int) {
		t.Helper()
		a := calls.Answer(append(args, about)...)
		return a.Out, a.Exit
	}
	about := func(files ...string) string {
		var b strings.Builder
		for _, f := range files {
			text, err := os.ReadFile(f)
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			b.Write(text)
			for _, l := range tLedgerLines(t, w) {
				if strings.Contains(l, `"path":"`+tPath(w, f)+`"`) {
					b.WriteString(tNoTS(l))
				}
			}
		}
		return b.String()
	}

	// The body hash and the agent id pattern.
	for i, c := range tBodyCases {
		f := tPut(t, filepath.Join(w.Root, "bodies", string(rune('a'+i))), c.text)
		out, _ := ask(c.text, "the three hashes", f)
		if got := tLines(out); len(got) != 3 || got[0] != BodyHash([]byte(c.text), false) || got[1] != BodyHash([]byte(c.text), true) || got[2] != Sha([]byte(c.text)) {
			t.Errorf("%s: the shell hashes %v", c.name, got)
		}
	}
	if out, _ := ask("", "--agent-ere"); strings.TrimSpace(out) != AgentIDPattern {
		t.Errorf("the shell's agent id pattern is %q", out)
	}

	// One ledger: the program was asked about the same rows, and the inputs of its answers hold them.
	text := func(name string) string { return "text of " + name + "\n" }
	put := func(path string) string { return tPut(t, path, text(filepath.Base(path))) }
	a, b, c, d := put(tShard(w, "a.md")), put(tShard(w, "b.md")), put(tShard(w, "c.md")), put(tShard(w, "d.md"))
	e := put(filepath.Join(state, "gate-adjudication", "n1.part-1of2.jsonl"))
	g := put(filepath.Join(state, "specs", "s3", "slug", "SPEC.md"))
	out := put(filepath.Join(state, "pipeline-notes.md"))
	pass := put(filepath.Join(state, tPlan, "s3", "arch-adversarial-p1.md"))
	pass2 := put(filepath.Join(state, tPlan, "s3", "arch-adversarial-p2.md"))
	pass3 := put(filepath.Join(state, tPlan, "s3", "arch-adversarial-p3.md"))
	gone := tShard(w, "gone.md")
	n := 0
	row := func(file, actor, content, root string) {
		n++
		s := record.ArtifactSeal{TS: "2030-01-0" + string(rune('0'+n%9+1)) + "T00:00:00Z", Path: tPath(w, file), Actor: actor, Root: root, Tool: "Write", SHA256: Sha([]byte(content))}
		if actor == ActorAgent {
			s.AgentID = tAgent
		}
		if strings.HasPrefix(actor, ProgramActor) {
			s.Tool = ""
		}
		if err := record.ArtifactSealAppend(w, s); err != nil {
			t.Fatal(err)
		}
	}
	row(pass, ProgramActor+"merge", text("arch-adversarial-p1.md"), "/another/clone")
	row(a, ActorAgent, text("a.md"), w.Root)
	row(b, ActorAgent, "what the agent wrote\n", w.Root)
	row(d, ActorAgent, "first\n", w.Root)
	row(d, ActorSession, "second\n", w.Root)
	row(d, ProgramActor+ProgramWait, text("d.md"), w.Root)
	row(e, ActorAgent, text("n1.part-1of2.jsonl"), "/another/tree")
	row(e, ActorAgent, "other bytes\n", w.Root)
	row(out, ActorAgent, "other bytes\n", w.Root)
	row(pass2, ProgramActor+"merge", "other bytes\n", w.Root)
	row(pass2, ProgramActor+"join", text("arch-adversarial-p2.md"), w.Root)
	row(gone, ActorAgent, "x\n", w.Root)
	tPut(t, record.ArtifactLedgerPath(w), strings.Join(tLedgerLines(t, w), "")+
		`{"v":1,"kind":"content-seal","ts":"2029-12-31T00:00:00Z","path":"`+tPath(w, g)+`","actor":"session","agent_id":"","tool":"Edit","sha256":"`+Sha([]byte(text("SPEC.md")))+`"}`+"\n\n")
	files := []string{a, b, c, d, e, g, out, pass, pass2, pass3, gone}

	// The comparison: the same files differ, and the exit says so.
	shOut, shExit := ask(about(files...), append([]string{"--check", state}, files...)...)
	var shBad []string
	for _, l := range tLines(shOut) {
		f, _, ok := strings.Cut(l, " changed after its last sealed write")
		if !ok {
			t.Fatalf("a line of the shell's comparison: %s", l)
		}
		shBad = append(shBad, f)
	}
	got, err := Check(w, state, files)
	if err != nil {
		t.Fatal(err)
	}
	var bad []string
	for _, f := range got {
		if f.Status == StatusMismatch {
			bad = append(bad, f.File)
		}
	}
	if strings.Join(bad, " ") != strings.Join(shBad, " ") || shExit != 1 || len(bad) != 3 {
		t.Errorf("files that differ: Go %v, the shell %v (exit %d)", bad, shBad, shExit)
	}

	// The newest row per file.
	shOut, _ = ask(about(files...), append([]string{"--row", state}, files...)...)
	rows := tLines(shOut)
	if len(rows) != len(files) {
		t.Fatalf("the shell gave %d rows for %d files", len(rows), len(files))
	}
	for i, f := range files {
		r, ok, err := NewestRow(w, state, f)
		if err != nil {
			t.Fatal(err)
		}
		var sh struct{ Sha256, Actor string }
		if rows[i] != "null" {
			if err := json.Unmarshal([]byte(rows[i]), &sh); err != nil {
				t.Fatal(err)
			}
		}
		if ok != (rows[i] != "null") || r.SHA256 != sh.Sha256 || r.Actor != sh.Actor {
			t.Errorf("the newest row for %s: Go %v %+v, the shell %s", filepath.Base(f), ok, r, rows[i])
		}
	}

	// The last tool row per file.
	shOut, _ = ask(about(files...), append([]string{"--last-tool-row", state}, files...)...)
	tool, err := LastToolRow(w, state, files)
	if err != nil {
		t.Fatal(err)
	}
	var mine []string
	for _, r := range tool {
		if r.Has {
			mine = append(mine, strings.Join([]string{r.File, r.Row.Actor, r.Row.AgentID, r.Row.Tool, r.Row.TS}, "\x1f"))
		}
	}
	if strings.Join(mine, "\n") != strings.Join(tLines(shOut), "\n") || len(mine) != 6 {
		t.Errorf("the last tool rows:\nGo %q\nthe shell %q", mine, tLines(shOut))
	}

	// The recorder's first run.
	shOut, _ = ask(strings.Join(tLedgerLines(t, w), ""), "--first-tool-ts", state)
	if ts, ok, err := FirstToolTime(w, state); err != nil || !ok || ts != strings.TrimSpace(shOut) || ts != "2029-12-31T00:00:00Z" {
		t.Errorf("the first tool time: Go %q %v %v, the shell %q", ts, ok, err, shOut)
	}

	// Attestation by a program's own row.
	for _, program := range []string{"merge", "join", "nobody"} {
		shOut, _ = ask(about(files...), append([]string{"--program-row", state, program}, files...)...)
		att, err := ProgramRow(w, state, program, files)
		if err != nil {
			t.Fatal(err)
		}
		var mine []string
		for _, x := range att {
			mine = append(mine, x.File+"\t"+x.Status)
		}
		if strings.Join(mine, "\n") != strings.Join(tLines(shOut), "\n") {
			t.Errorf("program %s:\nGo %q\nthe shell %q", program, mine, tLines(shOut))
		}
	}

	// A program's row: the same line but for its time.
	sha := Sha([]byte(text("arch-adversarial-p3.md")))
	shOut, exit := ask(about(pass3), "--record-expect", state, ProgramActor+"merge", sha, pass3)
	if rec, err := Record(w, state, "merge", sha, pass3); err != nil || rec.Status != RecordAppended || exit != 0 {
		t.Fatalf("%+v %v, the shell exit %d", rec, err, exit)
	}
	if l := tLedgerLines(t, w); tNoTS(l[len(l)-1]) != shOut {
		t.Errorf("a program row:\nGo        %sthe shell %s", l[len(l)-1], shOut)
	}
	n = len(tLedgerLines(t, w))
	shOut, exit = ask(about(pass3), "--record-expect", state, ProgramActor+"merge", Sha([]byte("x")), pass3)
	rec, err := Record(w, state, "merge", Sha([]byte("x")), pass3)
	if err != nil || rec.Status != RecordMoved || len(tLedgerLines(t, w)) != n || shOut != "" || exit != 1 {
		t.Errorf("a record of a wrong hash: Go %+v %v, the shell exit %d and %q", rec, err, exit, shOut)
	}

	// The recorder: the hook's row and ours, for a shard, a review shard and a file outside the set.
	rv := tPut(t, tReviewShard(wt, "f.md"), "finding\n")
	for _, tw := range []ToolWrite{
		{Tool: "Write", FilePath: a, AgentID: tAgent, Session: "s1", ToolUseID: "toolu_1", TranscriptPath: "/t.jsonl"},
		{Tool: "Edit", FilePath: tPath(w, g), Session: "s1", ToolUseID: "toolu_2"},
		{Tool: "Write", FilePath: rv, AgentID: tAgent, Session: "s1", ToolUseID: "toolu_3"},
		{Tool: "Write", FilePath: out, AgentID: tAgent},
		{Tool: "Write", FilePath: gone, AgentID: tAgent},
	} {
		payload, err := json.Marshal(map[string]any{"tool_name": tw.Tool, "tool_input": map[string]string{"file_path": tw.FilePath},
			"agent_id": tw.AgentID, "session_id": tw.Session, "tool_use_id": tw.ToolUseID, "transcript_path": tw.TranscriptPath})
		if err != nil {
			t.Fatal(err)
		}
		before := len(tLedgerLines(t, w))
		shOut, exit := ask(string(payload), "the hook")
		if exit != 0 {
			t.Fatalf("the hook: exit %d", exit)
		}
		shell := tLines(shOut)
		rec, err := RecordTool(w, state, tw)
		if err != nil {
			t.Fatal(err)
		}
		ours := tLedgerLines(t, w)[before:]
		if len(shell) != len(ours) || (len(ours) == 1) != (rec.Status == RecordAppended) {
			t.Errorf("%s: the hook left %d rows, we left %d (%+v)", tw.FilePath, len(shell), len(ours), rec)
			continue
		}
		if len(ours) == 1 && tNoTS(ours[0]) != shell[0]+"\n" {
			t.Errorf("a tool row:\nGo        %sthe shell %s", ours[0], shell[0])
		}
	}

	// A review shard, through each state the callers tell apart.
	// A review shard's rows name it from its worktree's root.
	reviewed := func(file string) string {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range tLedgerLines(t, w) {
			if strings.Contains(l, `"path":"`+tReviewRel(filepath.Base(file))+`"`) {
				b = append(b, tNoTS(l)...)
			}
		}
		return string(b)
	}
	review := func(name string, legacy bool, want string) {
		t.Helper()
		args := []string{"--review-shard", rv}
		if legacy {
			args = append(args, "--legacy")
		}
		_, exit := ask(reviewed(rv), args...)
		ans, err := ReviewShard(w, rv, legacy)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if shell := map[int]string{0: ReviewSound, 1: ReviewRefused, 3: ReviewNoRow}[exit]; shell != want || ans.Status != want {
			t.Errorf("%s: Go %s, the shell exit %d, want %s", name, ans.Status, exit, want)
		}
	}
	review("as the reviewer wrote it", false, ReviewSound)
	tPut(t, rv, "finding\n"+seatMarker+"review code-reviewer\n")
	review("a marker appended by a shell", false, ReviewRefused)
	review("a marker appended by a shell, legacy", true, ReviewSound)
	tPut(t, rv, "finding\nanother line\n")
	review("another line appended, legacy", true, ReviewRefused)
	rv = tPut(t, tReviewShard(wt, "unrecorded.md"), "x\n")
	review("no row", false, ReviewRefused)
	review("no row, legacy", true, ReviewNoRow)
	lost := tPut(t, tReviewShard(stray, "f.md"), "x\n")
	if _, exit := ask("x\n", "--review-shard", lost); exit != 4 {
		t.Errorf("the shell on a file git cannot place: exit %d", exit)
	}
	if _, err := ReviewShard(w, lost, false); CauseOf(err) != CauseEnvironment || err == nil {
		t.Errorf("a file git cannot place: %v", err)
	}

	// The admission of a marker, file by file.
	roles := filepath.Join(w.Root, "core", "team-roles")
	tPut(t, filepath.Join(roles, "adversary.md"), "Run "+oldMarkText+"<shard> when done.\n")
	tPut(t, filepath.Join(roles, "analyst.md"), "Run "+oldMarkText+"<shard>; on "+oldFallbackText+" append the line.\n")
	tPut(t, filepath.Join(roles, "writer.md"), "Write the file.\n")
	tPut(t, filepath.Join(roles, repairSeat+".md"), "Run "+oldRepairText+" <file>.\n")
	body := "text\nmore\n"
	marked := body + seatMarker + "s adversary sha=" + Sha([]byte(body)) + "\n"
	admit := map[string]string{
		"closed.md":   "t\n" + seatMarker + "s adversary\n",
		"fallback.md": "t\n" + seatMarker + "s analyst\n",
		"older.md":    "t\n" + seatMarker + "s writer\n\n",
		"norole.md":   "t\n" + seatMarker + "s ghost\n",
		"noseat.md":   "t\n" + seatMarker + "s\n",
		"sealed.md":   marked,
		"moved.md":    "text\nchanged\n" + seatMarker + "s adversary sha=" + Sha([]byte(body)) + "\n",
		"emptysha.md": body + seatMarker + "s adversary sha=\n",
		"rowed.md":    marked,
		"rewrote.md":  marked,
		"plain.md":    "t\nno marker\n",
	}
	var names []string
	for name := range admit {
		names = append(names, name)
	}
	sort.Strings(names)
	admitFiles := []string{tPut(t, filepath.Join(state, tPlan, "epics", "part-1.md"), "t\n"+seatMarker+"s adversary\n"),
		tPut(t, filepath.Join(state, tPlan, "s3", "arch-repair-p1.md"), "t\n"+repairMarker+"x\n")}
	for _, name := range names {
		admitFiles = append(admitFiles, tPut(t, tShard(w, name), admit[name]))
	}
	row(tShard(w, "rowed.md"), ProgramActor+ProgramWait, marked, w.Root)
	row(tShard(w, "rewrote.md"), ProgramActor+ProgramWait, "what was marked\n", w.Root)
	refusals := 0
	for _, f := range admitFiles {
		_, exit := ask(about(f), "--admit-marker", f)
		got, err := AdmitMarker(w, []string{f})
		if err != nil || exit > 1 {
			t.Fatalf("%s: %v, the shell exit %d", filepath.Base(f), err, exit)
		}
		if got[0].Admitted != (exit == 0) {
			t.Errorf("%s: Go admitted %v (%s), the shell exit %d", filepath.Base(f), got[0].Admitted, got[0].Text, exit)
		}
		if !got[0].Admitted {
			refusals++
		}
	}
	if refusals != 7 {
		t.Errorf("%d of %d files refused; the table means 7", refusals, len(admitFiles))
	}
}
