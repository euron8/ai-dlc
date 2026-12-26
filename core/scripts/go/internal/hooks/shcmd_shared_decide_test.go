package hooks

import (
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/round"
)

func TestShcmdCFlag(t *testing.T) {
	for w, want := range map[string]bool{
		"-c": true, "-lc": true, "-xec": true, "--exec": true, "--c": true, "x-c": true, "a/b-ic": true,
		"c": false, "-": false, "": false, "-C": false, "-cd": false, "-c1": false, "-1c": false, "--no-c=": false,
		"-\u00e9c": false, "-c\u00a0": false, "\u2212c": false,
	} {
		if got := shcmdCFlag(w); got != want {
			t.Errorf("%q: %v, want %v", w, got, want)
		}
	}
}

// shcmdProgs lists the programs of the segments, in order, with a mark on those that come from a quoted
// text behind an option cluster.
func shcmdProgs(segs []FrameShellSeg) []string {
	var out []string
	for _, s := range segs {
		p := s.Prog()
		for _, w := range s.Words[min(1, len(s.Words)):] {
			p += " " + w.Text
		}
		if s.InC {
			p = "c:" + p
		}
		out = append(out, p)
	}
	return out
}

func TestShcmdReadOpensQuotedTextBehindAnOptionCluster(t *testing.T) {
	for _, c := range []struct {
		command string
		want    []string
	}{
		{`flock f -c "cd r; git push"`, []string{`flock f -c cd r; git push`, "c:cd r", "c:git push"}},
		{`flock -n f -c 'git push'`, []string{"flock -n f -c git push", "c:git push"}},
		{`find . --exec "x; git commit -m y"`, []string{"find . --exec x; git commit -m y", "c:x", "c:git commit -m y"}},
		{`runuser me -lc "git push" && ls`, []string{"runuser me -lc git push", "ls", "c:git push"}},
		// The nearest quiet forms: another letter, no quotes, a quoted word that follows no cluster.
		{`flock f -d "git push"`, []string{"flock f -d git push"}},
		{`flock f -c git push`, []string{"flock f -c git push"}},
		{`echo "git push"`, []string{"echo git push"}},
		{`grep -C "git push" f`, []string{"grep -C git push f"}},
	} {
		_, segs, unread := shcmdRead(c.command)
		if got := shcmdProgs(segs); !reflect.DeepEqual(got, c.want) || unread {
			t.Errorf("%q:\n got %q (unread %v)\nwant %q", c.command, got, unread, c.want)
		}
	}
}

// A text the reader does not read whole is reported, and so is a quoted text too long to open.
func TestShcmdReadSaysWhatItDidNotRead(t *testing.T) {
	deep := strings.Repeat("$(", 200) + "git push" + strings.Repeat(")", 200)
	if _, _, unread := shcmdRead(deep); !unread {
		t.Error("200 nested expansions were reported as read whole")
	}
	if _, _, unread := shcmdRead("ls -l"); unread {
		t.Error("a plain command was reported as not read")
	}
}

func TestShcmdVerbAndOldName(t *testing.T) {
	seg := func(command string) FrameShellSeg {
		c := FrameShell(command)
		if len(c.Segs) != 1 {
			t.Fatalf("%q: %d segments", command, len(c.Segs))
		}
		return c.Segs[0]
	}
	entry := shcmdEntry
	for command, want := range map[string]bool{
		entry + " round wait x":                    true,
		"bash scripts/" + entry + " round wait x":  true,
		"/a/b/" + entry + " round wait":            true,
		entry + " round wait-status x":             false,
		entry + " round":                           false,
		entry + " wait round":                      false,
		entry + "-hook round wait":                 false,
		"echo " + entry + " round wait":            false,
		entry + " 'round wait' x":                  false,
		entry + " round\u00a0wait x":               false,
		"AI-" + "DLC round wait x":                 false,
		entry + " ROUND wait x":                    false,
		"x" + entry + " round wait x":              false,
		entry + " --flag round wait x":             false,
		"env A=1 nohup " + entry + " round wait x": true,
	} {
		if _, got := shcmdVerb(seg(command), round.WaitVerb); got != want {
			t.Errorf("%q: %v, want %v", command, got, want)
		}
	}
	for command, want := range map[string]bool{
		"bash core/scripts/" + shcmdOldWait + " a b": true,
		shcmdOldWait + " --status":                   true,
		"x-" + shcmdOldWait:                          false,
		"cat " + shcmdOldWait:                        false,
		shcmdOldWait + ".bak a":                      false,
	} {
		if _, got := shcmdOld(seg(command), shcmdOldWait); got != want {
			t.Errorf("%q: %v, want %v", command, got, want)
		}
	}
	args, ok := shcmdVerb(seg(entry+" round wait a --complete-repair b"), round.WaitVerb)
	if !ok || len(args) != 3 || !shcmdHas(args, round.WaitCompleteRepairFlag) || shcmdHas(args, round.WaitCompleteFlag) {
		t.Errorf("the words after the verb: %v %v", args, ok)
	}
}
