package update

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// A temporary directory has a random name and is made new. Without the name, or where the name is taken, whoever wants it refuses in
// plain words, asks for no worktree and leaves what is there alone.
func TestClassifyTempRefused(t *testing.T) {
	basetest.Beside(t)
	const hex = "30313233343536373839616263646566"
	p := newClassifyPulled(t, nil)
	tmp := t.TempDir()
	p.c.SetEnv("TMPDIR", tmp)
	verbs := "check adjudication series\ncheck snapshot-conservation\ncheck suppressions\nprovenance check\n"
	rules, rc, refs := classifyPair(t, classifyRuleTree(verbs, "exit 0\n"), classifyRuleTree(verbs, "exit 1\n"), classifyFiles{"docs/x.md": "x\n"})
	rc.SetEnv("TMPDIR", tmp)
	all := []byte("0123456789abcdef")
	name := fmt.Sprintf("ai-dlc-classify.%d.%s", p.w.Pid, hex)
	for _, c := range []struct {
		name  string
		out   base.Out
		taken bool
		said  string // empty: it goes on
	}{
		{"all of it is read", base.Out{Stdout: all}, false, ""},
		{"a byte is missing", base.Out{Stdout: all[1:]}, false, "head read 15 of 16 bytes from /dev/urandom, exit 0"},
		{"head fails", base.Out{Stdout: all, Stderr: []byte("not permitted\n"), Exit: 1}, false, "head read 16 of 16 bytes from /dev/urandom, exit 1: not permitted"},
		{"head cannot be started", base.Out{Stdout: all, Err: errors.New("no head")}, false, "no head"},
		{"the name is taken", base.Out{Stdout: all}, true, name + " could not be made, exit 1: mkdir: "},
	} {
		if c.taken {
			put(t, tmp, name+"/theirs", "x")
		}
		added := 0
		var exits []func(base.World)              // what the end of the program calls
		stands := func(w base.World) base.World { // its head answers as the row says
			run := w.Run
			w.Run = func(k base.Cmd) base.Out {
				if k.Argv[0] == "head" {
					return c.out
				}
				if strings.Contains(strings.Join(k.Argv, " "), "worktree add") {
					added++
				}
				return run(k)
			}
			w.AtExit = func(f func(base.World)) { exits = append(exits, f) }
			return w
		}
		w := stands(p.w)
		for _, by := range []struct {
			name, says string
			ask        func() string
		}{
			{"the comparison", "no place for temporary files: ", func() string {
				res, out, _ := classifyCall(t, w, p.c, ClassifyDiffVerb, "--dist", p.r.Dist.Dir(), "--base", p.r.Base, "--theirs", p.r.Theirs)
				if want := map[bool]int{true: 1, false: 2}[c.said == ""]; res.Exit != want || (added == 1) != (c.said == "") {
					t.Errorf("%s: %d worktrees asked for, %+v\n%s", c.name, added, res, out)
				}
				return out
			}},
			{"the rules", "no place for temporary files: ", func() string {
				return fmt.Sprintf("%+v", ClassifyPredicates(stands(rules), refs).Refusals)
			}},
			{"the blocks", "", func() string {
				blocks, err := ClassifyBlocks(w, []byte("a\n"), []byte("b\n"))
				if (len(blocks) == 1) != (err == nil) {
					t.Errorf("%s: %+v %v", c.name, blocks, err)
				}
				return fmt.Sprint(err)
			}},
		} {
			got := by.ask()
			for _, f := range slices.Backward(exits) {
				f(p.w)
			}
			exits = nil
			if c.said != "" && (!strings.Contains(got, by.says) || !strings.Contains(got, c.said) || strings.Contains(got, "<nil>")) {
				t.Errorf("%s, %s: %s", by.name, c.name, got)
			}
			if c.said == "" && (strings.Contains(got, "no random name") || strings.Contains(got, "could not be made")) {
				t.Errorf("%s, %s: refused: %s", by.name, c.name, got)
			}
			left, err := os.ReadDir(tmp)
			if want := map[bool]int{true: 1}[c.taken]; err != nil || len(left) != want {
				t.Errorf("%s, %s: left in the directory for temporary files: %v %v", by.name, c.name, left, err)
			}
			if text, err := os.ReadFile(filepath.Join(tmp, name, "theirs")); c.taken && string(text) != "x" {
				t.Errorf("%s, %s: another's file is gone: %q %v", by.name, c.name, text, err)
			}
		}
	}
}
