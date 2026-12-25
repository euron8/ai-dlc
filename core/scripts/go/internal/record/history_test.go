package record_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func TestHistoryPathsAndAppend(t *testing.T) {
	for _, opt := range [][]basetest.Option{nil, {basetest.Installed()}} {
		w, _ := basetest.World(t, opt...)
		out := filepath.Join(w.Root, "_bmad-output")
		if record.HistoryRequestsPath(w) != filepath.Join(out, "operator-requests-history.md") || record.HistoryAnswersPath(w) != filepath.Join(out, "operator-answers-history.md") {
			t.Fatalf("paths %s %s", record.HistoryRequestsPath(w), record.HistoryAnswersPath(w))
		}
		p := record.HistoryRequestsPath(w)
		if err := record.HistoryRequestsAppend(w, "## one\nbody\n"); err != nil {
			t.Fatal(err)
		}
		if err := record.HistoryRequestsAppend(w, "## two\n"); err != nil {
			t.Fatal(err)
		}
		got, _ := os.ReadFile(p)
		if string(got) != record.HistoryRequestsHeader+"## one\nbody\n## two\n" {
			t.Errorf("history: %q", got)
		}
		// a file that is there keeps the header it has, here an older release's, and gets no second one
		a := record.HistoryAnswersPath(w)
		os.WriteFile(a, []byte("# Operator Answers\n\nold words\n"), 0o644)
		record.HistoryAnswersAppend(w, "## a\n")
		if got, _ := os.ReadFile(a); string(got) != "# Operator Answers\n\nold words\n## a\n" {
			t.Errorf("a file that was there: %q", got)
		}
		os.Remove(a)
		record.HistoryAnswersAppend(w, "## a\n")
		if got, _ := os.ReadFile(a); string(got) != record.HistoryAnswersHeader+"## a\n" {
			t.Errorf("a new answers file: %q", got)
		}
		if err := record.HistoryRequestsAppend(w, ""); err == nil {
			t.Error("an empty entry was appended")
		}
		names, _ := os.ReadDir(out)
		for _, n := range names {
			if strings.HasSuffix(n.Name(), ".lock") || strings.HasSuffix(n.Name(), ".break") || strings.Contains(n.Name(), ".tmp") {
				t.Errorf("left behind: %s", n.Name())
			}
		}
	}
}

// historyOldHeader is the header an old hook writes: the first here-document of the file that opens with want.
func historyOldHeader(t *testing.T, hook, title string) string {
	t.Helper()
	data, err := os.ReadFile(inflightOldHook(t, hook))
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	i := strings.Index(s, "<<'EOF'\n"+title+"\n")
	if i < 0 {
		t.Fatalf("%s: the header was not found", hook)
	}
	rest := s[i+len("<<'EOF'\n"):]
	j := strings.Index(rest, "\nEOF\n")
	if j < 0 {
		t.Fatalf("%s: the header does not end", hook)
	}
	return rest[:j+1]
}

// Each header is the old hook's, line for line, except the lines that named a hook file as the writer:
// those name the hook program. The line that says how to verify an entry is unchanged.
func TestHistoryHeadersAsTheOldHooks(t *testing.T) {
	for _, c := range []struct {
		hook, title, got string
		changed          int
	}{
		{"ai-dlc-pause" + ".sh", "# Operator Requests", record.HistoryRequestsHeader, 1},
		{"ai-dlc-answer-capture" + ".sh", "# Operator Answers", record.HistoryAnswersHeader, 2},
	} {
		old := strings.Split(historyOldHeader(t, c.hook, c.title), "\n")
		got := strings.Split(c.got, "\n")
		if len(old) != len(got) {
			t.Errorf("%s: %d lines, the old header has %d", c.title, len(got), len(old))
			continue
		}
		differ, cite := 0, 0
		for i := range old {
			if strings.Contains(got[i], " --dir <transcript-dir> --cite ") {
				cite++
				if got[i] != old[i] {
					t.Errorf("%s: the verify line changed: %q", c.title, got[i])
				}
			}
			if old[i] == got[i] {
				continue
			}
			differ++
			if !strings.Contains(old[i], "ai-dlc-") || strings.Contains(got[i], ".sh") && !strings.Contains(got[i], "validate-steering-budget") {
				t.Errorf("%s line %d differs and the old line names no hook file, or the new one still does:\n old %q\n new %q", c.title, i+1, old[i], got[i])
			}
		}
		if differ != c.changed || cite != 1 {
			t.Errorf("%s: %d lines differ (want %d), %d verify lines (want 1)", c.title, differ, c.changed, cite)
		}
		if strings.Contains(c.got, "ai-dlc-pause") || strings.Contains(c.got, "ai-dlc-answer-capture") || !strings.Contains(c.got, "`ai-dlc-hook` program") {
			t.Errorf("%s: the writer named", c.title)
		}
	}
}

func TestHistoryLogHeaderAsTheOldHook(t *testing.T) {
	if old := historyOldHeader(t, "ai-dlc-pause"+".sh", "# Pipeline Flow Log"); old != record.HandoffLogHeader {
		t.Errorf("the legend differs from the old hook's (%d bytes here, %d there)", len(record.HandoffLogHeader), len(old))
	}
}

func TestHistoryLogAppend(t *testing.T) {
	w, _ := basetest.World(t)
	if err := record.HandoffLogSeed(w); err != nil {
		t.Fatal(err)
	}
	record.HandoffLogSeed(w)
	record.HandoffLogAppend(w, "## t -- USER_PAUSE\n- Session: s\n")
	got, _ := os.ReadFile(record.HandoffLogPath(w))
	if string(got) != record.HandoffLogHeader+"## t -- USER_PAUSE\n- Session: s\n" {
		t.Errorf("log: %d bytes, the legend once and then the entry is %d", len(got), len(record.HandoffLogHeader)+31)
	}
	if !strings.HasPrefix(record.HandoffLogHeader, "# Pipeline Flow Log\n") || !strings.HasSuffix(record.HandoffLogHeader, "\n") {
		t.Error("the legend's first and last lines")
	}
}

// Twenty processes that all find no history: one header, twenty whole entries, none above the header.
func TestHistoryFirstCreation(t *testing.T) {
	if dir := os.Getenv("AI_DLC_HISTORY_CONTENDER"); dir != "" {
		w := checkpointPatient(base.World{Root: dir, Cwd: dir, Pid: os.Getpid(), FS: base.OSFS(dir), Lock: base.OSLock(os.Getpid(), base.OSAlive)})
		n := os.Getenv("AI_DLC_HISTORY_CONTENDER_N")
		entry := "## entry " + n + "\n" + strings.Repeat("line of "+n+"\n", 200)
		if err := record.HistoryRequestsAppend(w, entry); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(3)
		}
		return
	}
	for round := 0; round < 3; round++ {
		w, _ := basetest.World(t)
		const n = 20
		cmds := make([]*exec.Cmd, n)
		for i := range cmds {
			c := exec.Command(os.Args[0], "-test.run=^TestHistoryFirstCreation$")
			c.Env = append(basetest.CleanEnv(), "AI_DLC_HISTORY_CONTENDER="+w.Root, fmt.Sprintf("AI_DLC_HISTORY_CONTENDER_N=%d", i))
			c.Stderr = os.Stderr
			cmds[i] = c
		}
		for _, c := range cmds {
			if err := c.Start(); err != nil {
				t.Fatal(err)
			}
		}
		for i, c := range cmds {
			if err := c.Wait(); err != nil {
				t.Fatalf("contender %d: %v", i, err)
			}
		}
		got, _ := os.ReadFile(record.HistoryRequestsPath(w))
		s := string(got)
		if !strings.HasPrefix(s, record.HistoryRequestsHeader) || strings.Count(s, "# Operator Requests\n") != 1 {
			t.Fatalf("round %d: the header is not there once, first: %q", round, s[:min(len(s), 60)])
		}
		want := len(record.HistoryRequestsHeader)
		for i := 0; i < n; i++ {
			whole := fmt.Sprintf("## entry %d\n", i) + strings.Repeat(fmt.Sprintf("line of %d\n", i), 200)
			want += len(whole)
			if strings.Count(s, whole) != 1 {
				t.Errorf("round %d: entry %d is not there whole and once", round, i)
			}
		}
		if len(s) != want {
			t.Errorf("round %d: %d bytes, want %d", round, len(s), want)
		}
	}
}
