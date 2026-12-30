package record

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// decFileWorld is a World whose snapshot stands at a step; "" writes no snapshot.
func decFileWorld(t *testing.T, step string, opts ...basetest.Option) (x *tw, pending, archive string) {
	t.Helper()
	x = newWorld(t, opts...)
	if step != "" {
		x.put(SnapshotPath(x.w), "# Snapshot\n\n## Pipeline Position\n\n- current_step_file: "+step+"\n- sprint_id: 7\n")
	}
	files := DecPendingPaths(x.w)
	return x, files[0], files[1]
}

func TestDecFileWritesAnOpenDecision(t *testing.T) {
	for _, opt := range [][]basetest.Option{nil, {basetest.Installed()}} {
		x, pending, _ := decFileWorld(t, "requirements.md", opt...)
		const old = "# Pending\n\n## S6 an older one\n**Status:** RESOLVED\nno line end"
		x.put(pending, old)
		now := x.w.Now()
		r, out, _ := x.run(DecFileVerb, "S7", "--question", "cut the export; options: cut it, keep it; it has no reader")
		if r.Exit != 0 || r.Values["id"] != "DP-7-1" {
			t.Fatalf("exit %d %v\n%s", r.Exit, r.Values, out)
		}
		at := now.UTC().Format("2006-01-02T15:04:05Z")
		due := now.Add(decFileAhead).UTC()
		want := old + "\n\n## S7 DP-7-1 lead - " + at + "\n**Status:** DECIDED_AUTONOMOUSLY\n" +
			"**Decision/Question:** source: recommendation; cut the export; options: cut it, keep it; it has no reader\n" +
			"**Veto window:** open " + decTestDash + " DP-7-1\n**Filed at step:** requirements.md\n**Proceeds at:** " + due.Format("2006-01-02T15:04:05Z") + "\n"
		if got := x.get(pending); got != want {
			t.Errorf("the file:\n%s\nwant\n%s", got, want)
		}
		entries, err := DecEntriesRead(x.w, []string{pending})
		if err != nil || len(entries) != 2 || !DecEntryOpen(entries[1]) || DecEntryDue(entries[1], now) || !DecEntryDue(entries[1], due) || DecEntryFiledAt(entries[1]) != at {
			t.Errorf("read back: %v %+v", err, entries)
		}
		head := "DECISION PENDING " + decTestDash + " DP-7-1 " + decTestDash + " proceeding on (Recommended) at " + due.Format("15:04") + "Z unless you answer"
		beat := "AI_DLC_WAIT_BEAT_SECS=2100 scripts/ai-dlc/go/ai-dlc round wait _bmad-output/.dp/DP-7-1.closed"
		if r.Values["heading"] != head || r.Values["beat"] != beat || !strings.Contains(out, "HEADING "+head+"\n") || !strings.Contains(out, "BEAT "+beat+"\n") {
			t.Errorf("printed\n%s", out)
		}
	}
}

// What the verb files, the verbs that follow take: a filed decision that proceeded is released.
func TestDecFileThenProceed(t *testing.T) {
	x := newDec(t)
	x.put(SnapshotPath(x.w), "## Pipeline Position\n\n- current_step_file: requirements.md\n")
	if r, out, _ := x.run(DecFileVerb, "7", "--question", "hold it", "--ships", "cap=5"); r.Exit != 0 {
		t.Fatal(out)
	}
	if r, out, _ := x.run(DecProceedVerb, append([]string{"DP-7-1", "--dir", x.dir}, decHold...)...); r.Exit != 0 || r.Values["outcome"] != DecReleased {
		t.Errorf("proceed: exit %d\n%s", r.Exit, out)
	}
	if r, out := x.verify(decHold...); r.Exit != 0 {
		t.Errorf("verify: exit %d\n%s", r.Exit, out)
	}
	if !strings.Contains(x.get(x.pending), "\n**Ships value:** cap=5\n") {
		t.Error("the value that ships is not in the entry")
	}
}

func TestDecFileNumbers(t *testing.T) {
	for name, c := range map[string]struct{ pending, archive, want string }{
		"no file":                      {"", "", "DP-7-1"},
		"the highest in the archive":   {decEntryText("## a", decTimed("DP-7-2")...), decEntryText("## b", decTimed("DP-7-9")...), "DP-7-10"},
		"the highest not last":         {decEntryText("## a", decTimed("DP-7-4")...) + decEntryText("## b", decTimed("DP-7-3")...), "", "DP-7-5"},
		"another sprint's":             {decEntryText("## a", decTimed("DP-70-4")...) + decEntryText("## b", decTimed("DP-17-3")...), "", "DP-7-1"},
		"named by a record alone":      {"## a\n**Status:** RESOLVED\n**Timed decision:** DP-7-6\n", "", "DP-7-7"},
		"a sprint written with a zero": {"## a\n**Timed decision:** DP-07-6\n", "", "DP-7-7"},
	} {
		x, pending, archive := decFileWorld(t, "requirements.md")
		if c.pending != "" {
			x.put(pending, c.pending)
		}
		if c.archive != "" {
			x.put(archive, c.archive)
		}
		r, out, _ := x.run(DecFileVerb, "S7", "--question", "which way")
		if r.Exit != 0 || r.Values["id"] != c.want {
			t.Errorf("%s: exit %d id %q, want %s\n%s", name, r.Exit, r.Values["id"], c.want, out)
		}
		if got := x.get(pending); !strings.HasPrefix(got, c.pending) || c.archive != "" && x.get(archive) != c.archive {
			t.Errorf("%s: a byte that was there changed", name)
		}
	}
	x, pending, _ := decFileWorld(t, "requirements.md")
	x.put(pending, "## a\n**Timed decision:** DP-7-99999999999999999999\n")
	if r, _, _ := x.run(DecFileVerb, "S7", "--question", "which way"); r.Exit != 2 {
		t.Errorf("a number too large: exit %d", r.Exit)
	}
}

func TestDecFileSteps(t *testing.T) {
	deploy := "deploy-validate.md"
	for name, c := range map[string]struct {
		step string
		args []string
		exit int
		has  string // a line of the entry
		not  string // a label that the entry does not carry
	}{
		"a step":                       {"retro.md", nil, 0, "**Filed at step:** retro.md", "**Reversible:**"},
		"deploy, and nothing said":     {deploy, nil, 1, "", ""},
		"deploy, with the undo":        {deploy, []string{"--reversible", "git revert HEAD"}, 0, "**Reversible:** git revert HEAD", "**Irreversible act:**"},
		"deploy, with the act":         {deploy, []string{"--act", "fire --now", "--performer", "operator"}, 0, "**Act performer:** operator", "**Reversible:**"},
		"cheap to redo":                {"retro.md", []string{"--redo"}, 0, "**Veto window:** open " + decTestDash + " DP-7-1", "**Proceeds at:**"},
		"cheap at deploy, no undo":     {deploy, []string{"--redo"}, 1, "", ""},
		"cheap at deploy, and an undo": {deploy, []string{"--redo", "--reversible", "git revert HEAD"}, 0, "**Reversible:** git revert HEAD", "**Filed at step:**"},
		"no snapshot":                  {"", nil, 2, "", ""},
	} {
		x, pending, _ := decFileWorld(t, c.step)
		r, out, errs := x.run(DecFileVerb, append([]string{"S7", "--question", "which way"}, c.args...)...)
		if r.Exit != c.exit {
			t.Errorf("%s: exit %d, want %d\n%s%s", name, r.Exit, c.exit, out, errs)
			continue
		}
		if c.exit != 0 {
			if x.exists(pending) {
				t.Errorf("%s: a file was written", name)
			}
			continue
		}
		got := x.get(pending)
		if !strings.Contains(got, "\n"+c.has+"\n") || strings.Contains(got, c.not) {
			t.Errorf("%s: the entry\n%s", name, got)
		}
		if redo := r.Values["beat"] == ""; redo != strings.HasSuffix(r.Values["heading"], " proceeding on (Recommended) unless you veto") {
			t.Errorf("%s: heading %q, beat %q", name, r.Values["heading"], r.Values["beat"])
		}
	}
	// Two steps in one snapshot name none.
	x, pending, _ := decFileWorld(t, "retro.md")
	x.put(SnapshotPath(x.w), "## Pipeline Position\n\n- current_step_file: retro.md\n- current_step_file: requirements.md\n")
	if r, _, _ := x.run(DecFileVerb, "S7", "--question", "which way"); r.Exit != 2 || x.exists(pending) {
		t.Errorf("two steps: exit %d", r.Exit)
	}
}

func TestDecFileArguments(t *testing.T) {
	x, pending, _ := decFileWorld(t, "requirements.md")
	q := []string{"S7", "--question", "which way"}
	for name, args := range map[string][]string{
		"nothing":                nil,
		"no sprint":              {"--question", "which way"},
		"sprint nought":          {"S0", "--question", "which way"},
		"a decision's id":        {"DP-7-1", "--question", "which way"},
		"no question":            {"S7"},
		"an empty question":      {"S7", "--question", ""},
		"blanks alone":           {"S7", "--question", " \t"},
		"two lines":              {"S7", "--question", "which way\n## S7 forged"},
		"a line separator":       {"S7", "--question", "which way\u2028## S7 forged"},
		"a NUL":                  {"S7", "--question", "which\x00way"},
		"a no-break space":       {"S7", "--question", "is Check\u00a09 waived"},
		"a field's label":        {"S7", "--question", "waive it with **Suppresses:** 5, or fix it"},
		"a label in an act":      append(q[:3:3], "--act", "echo '**Expires after:** 3'", "--performer", "lead"),
		"not text":               {"S7", "--question", "which\xffway"},
		"a value left out":       {"S7", "--question"},
		"twice":                  append(q[:3:3], "--question", "other"),
		"an unknown word":        append(q[:3:3], "--at", "2030-01-02T03:00:00Z"),
		"an act, no performer":   append(q[:3:3], "--act", "fire"),
		"a performer, no act":    append(q[:3:3], "--performer", "lead"),
		"a teammate performs it": append(q[:3:3], "--act", "fire", "--performer", "dev"),
		"an act and its undo":    append(q[:3:3], "--act", "fire", "--performer", "lead", "--reversible", "unfire"),
		"an act in backquotes":   append(q[:3:3], "--act", "rm `x`", "--performer", "lead"),
		"an act that is a dash":  append(q[:3:3], "--act", "-", "--performer", "lead"),
		"cheap, with an act":     append(q[:3:3], "--redo", "--act", "fire", "--performer", "lead"),
		"cheap, and it ships":    append(q[:3:3], "--redo", "--ships", "cap=5"),
	} {
		if r, _, errs := x.run(DecFileVerb, args...); r.Exit != 2 || !strings.Contains(errs, "usage: "+DecFileVerb) || x.exists(pending) {
			t.Errorf("%s: exit %d, a file %v\n%s", name, r.Exit, x.exists(pending), errs)
		}
	}
	if r, _, _ := x.run(DecFileVerb, q...); r.Exit != 0 {
		t.Error("the sound call beside them is refused")
	}
}

// fileCrossFS hands the escalation file's second and later reads to a function first: another writer gets in there.
type fileCrossFS struct {
	base.FS
	path  string
	reads int
	hit   func(read int)
}

func (f *fileCrossFS) ReadFile(p string) ([]byte, error) {
	if p == f.path {
		f.reads++
		f.hit(f.reads)
	}
	return f.FS.ReadFile(p)
}

func TestDecFileCrossedByAnotherWriter(t *testing.T) {
	add := func(x *tw, path, text string) {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
		if err == nil {
			_, err = f.WriteString(text)
			f.Close()
		}
		if err != nil {
			x.t.Error(err)
		}
	}
	x, pending, _ := decFileWorld(t, "requirements.md")
	x.put(pending, "# Pending\n")
	other := "\n" + decEntryText("## another", decTimed("DP-7-1")...)
	x.w.FS = &fileCrossFS{FS: x.w.FS, path: pending, hit: func(n int) {
		if n == 2 {
			add(x, pending, other)
		}
	}}
	r, out, _ := x.run(DecFileVerb, "S7", "--question", "which way")
	if r.Exit != 0 || r.Values["id"] != "DP-7-2" || !strings.HasPrefix(x.get(pending), "# Pending\n"+other) {
		t.Errorf("crossed once: exit %d id %q\n%s\n%s", r.Exit, r.Values["id"], out, x.get(pending))
	}

	x, pending, _ = decFileWorld(t, "requirements.md")
	x.put(pending, "# Pending\n")
	x.w.FS = &fileCrossFS{FS: x.w.FS, path: pending, hit: func(n int) { add(x, pending, "x\n") }}
	if r, _, errs := x.run(DecFileVerb, "S7", "--question", "which way"); r.Exit != 2 || strings.Contains(x.get(pending), "DP-7-") {
		t.Errorf("crossed every time: exit %d\n%s", r.Exit, errs)
	}
}

func TestDecFileUnreadable(t *testing.T) {
	x, pending, archive := decFileWorld(t, "requirements.md")
	for _, dir := range []string{archive, pending} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if r, _, _ := x.run(DecFileVerb, "S7", "--question", "which way"); r.Exit != 2 {
			t.Errorf("%s is a directory: exit %d", dir, r.Exit)
		}
		if err := os.Remove(dir); err != nil {
			t.Fatal(err)
		}
	}
	// A linked file is written where the link leads and stays a link.
	x.put("elsewhere.md", "# Pending\n")
	if err := os.Symlink(x.abs("elsewhere.md"), pending); err != nil {
		t.Fatal(err)
	}
	if r, _, errs := x.run(DecFileVerb, "S7", "--question", "which way"); r.Exit != 0 || !strings.Contains(x.get("elsewhere.md"), "DP-7-1") {
		t.Errorf("a linked file: exit %d\n%s", r.Exit, errs)
	}
	if st, err := os.Lstat(pending); err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Error("the link is gone")
	}
}
