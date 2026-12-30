package base

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"ai-dlc/internal/base/lazyre"
)

// The list of the patterns made before main ends when a program starts to run: its function finds it empty, and
// a pattern that it makes is not kept. This package makes patterns of its own, so a list that went on would hold
// them. Only the process's own way in ends it, so the test starts itself as a program.
func TestAProgramEndsThePatternList(t *testing.T) {
	if os.Getenv("AI_DLC_LIST_CHILD") != "" {
		SetMain("zzlist", func(w World, args []string) int {
			lazyre.MustCompile("made by the running program")
			if n := len(lazyre.TakeList().All()); n != 0 {
				w.Stdout.Write([]byte("listed while the program runs\n"))
				return 1
			}
			w.Stdout.Write([]byte("the list has ended\n"))
			return 0
		})
		os.Exit(runProcess("zzlist", nil, RunFunc))
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestAProgramEndsThePatternList$", "-test.count=1")
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), "AI_DLC_LIST_CHILD=1", "AI_DLC_PROJECT_ROOT="+cmd.Dir)
	out, err := cmd.CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "the list has ended" {
		t.Errorf("the program ended with %v and said %q", err, out)
	}
}
