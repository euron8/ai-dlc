package state

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
)

func TestStoryIntegrateSilence(t *testing.T) {
	for _, c := range []struct {
		text string
		want int // 0: refused
	}{
		{"", 1800}, {"1", 1}, {"99999", 99999}, {"0060", 60},
		{"0", 0}, {"00000", 0}, {"100000", 0}, {"000001", 0}, {"-1", 0}, {"1.5", 0}, {"30m", 0}, {" 60", 0}, {"60 ", 0}, {"off", 0}, {"\u0661", 0}, {"6\x000", 0}, {"6\xff", 0},
	} {
		got, why := storyIntegrateSilence(c.text)
		if got != c.want || (why == "") != (c.want != 0) || why != "" && !strings.HasPrefix(why, "AI_DLC_SUITE_SILENCE is ") {
			t.Errorf("%q: %d %q, want %d", c.text, got, why, c.want)
		}
	}
}

// A suite that the limit ended has a finding, a summary and a log of its own; the same output with an exit is a failed suite.
func TestStoryIntegrateSuiteSilent(t *testing.T) {
	storySideBySide(t)
	args := []string{"--story-file", "story.md", "--suite", "the suite", "--suite-summary", "out/sum.txt"}
	const printed = "ok 1\nFAIL a\n"
	f := storyIntegrateWorld(t)
	run := f.w.Run
	var suite base.Cmd
	var answer base.Out
	f.w.Run = func(k base.Cmd) base.Out {
		if k.Argv[0] != "bash" {
			return run(k)
		}
		suite = k
		if err := os.WriteFile(k.OutputFile, []byte(printed), 0o644); err != nil {
			t.Error(err)
		}
		return answer
	}
	f.c.SetEnv(StoryIntegrateSilenceEnv, "77")

	answer = base.Out{Exit: 3}
	out, stderr := f.run(1, args...)
	if suite.Idle != 77*time.Second || suite.Timeout != 0 {
		t.Errorf("the suite was started as %+v", suite)
	}
	if !strings.Contains(stderr, "writes to "+suite.OutputFile+"; it is ended when nothing reaches that log for at least 77 seconds (AI_DLC_SUITE_SILENCE)\n") {
		t.Errorf("at the start: %q", stderr)
	}
	if !strings.HasPrefix(out, "SUITE-SUMMARY out/sum.txt\nSUITE-FAIL 3\nRESULT FAIL 1 ") || f.get("out/sum.txt") != "suite_exit: 3\npass_lines: 1\nfail_lines: 1\nfailing: FAIL a\n" || len(f.logs()) != 0 {
		t.Errorf("a failed suite: %q %q %v", out, f.get("out/sum.txt"), f.logs())
	}

	answer = base.Out{Exit: -1, Err: base.ErrIdle}
	out, _ = f.run(1, args...)
	if !strings.HasPrefix(out, "SUITE-SUMMARY out/sum.txt\nSUITE-SILENT 77\nRESULT FAIL 1 ") {
		t.Errorf("a silent suite: %q", out)
	}
	first, rest, _ := strings.Cut(f.get("out/sum.txt"), "\n")
	for _, words := range []string{"SUITE-SILENT: nothing the suite wrote reached its log for at least 77 seconds and it was ended for that", "at " + suite.OutputFile + ".", "set AI_DLC_SUITE_SILENCE to more seconds"} {
		if !strings.Contains(first, words) {
			t.Errorf("the summary's first line lacks %q: %q", words, first)
		}
	}
	if rest != "pass_lines: 1\nfail_lines: 1\nfailing: FAIL a\n" {
		t.Errorf("the summary goes on %q", rest)
	}
	if got, err := os.ReadFile(suite.OutputFile); err != nil || string(got) != printed {
		t.Errorf("the kept log: %q %v", got, err)
	}

	// With nothing printed it is still that finding, and no vacuous or unmatched one.
	s := storyIntegrateReadSuite(-1, "")
	s.Silent = 77
	if got := s.summary("log"); s.finding() != "SUITE-SILENT 77" || !s.keepLog() || strings.Contains(got, "unmatched") || strings.Contains(got, "vacuous") {
		t.Errorf("%q %q", s.finding(), got)
	}
}

// A bad setting is refused before a branch is merged; without a suite nobody reads it.
func TestStoryIntegrateSilenceRefused(t *testing.T) {
	storySideBySide(t)
	f := storyIntegrateWorld(t)
	f.branch("s1", "main", "a.txt", "a\n")
	f.c.SetEnv(StoryIntegrateSilenceEnv, "30m")
	f.untouched("AI_DLC_SUITE_SILENCE is 30m, not a whole number of seconds from 1 to 99999; nothing was merged",
		"--onto", "sprint", "--suite", "echo ok 1", "--suite-summary", "sum", "s1")
	if out, _ := f.run(0, "--onto", "sprint", "s1"); !strings.HasPrefix(out, "MERGED s1\n") {
		t.Error(out)
	}
}

// A real suite that goes silent is ended with what it started. On a busy computer that can be before it has printed or
// started anything, so nothing here asks for either. The child would live as long as this test does.
func TestStoryIntegrateSuiteHangs(t *testing.T) {
	storySideBySide(t)
	f := storyIntegrateWorld(t)
	f.c.SetEnv(StoryIntegrateSilenceEnv, "1")
	out, _ := f.run(1, "--story-file", "story.md", "--suite", fmt.Sprintf("echo ok 1; while kill -0 %d 2>/dev/null; do sleep 0.1; done & echo $! > .git/child; wait", os.Getpid()), "--suite-summary", "sum")
	if !strings.HasPrefix(out, "SUITE-SUMMARY sum\nSUITE-SILENT 1\nRESULT FAIL 1 ") || !strings.HasPrefix(f.get("sum"), "SUITE-SILENT: ") {
		t.Errorf("%q %q", out, f.get("sum"))
	}
	var child int
	if fmt.Sscan(f.get(".git/child"), &child); child > 1 {
		for alive := true; alive; time.Sleep(5 * time.Millisecond) { // a killed child is there until the system has collected it
			_, alive = base.OSAlive(child)
		}
	}
}
