package hooks

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
	"ai-dlc/internal/seal"
)

// Every command here is text to be read; none is run.

const (
	tAdvHome  = "/home/op"
	tAdvProjs = "/home/op/conf/projects"
	tAdvTr    = tAdvProjs + "/proj/s1.jsonl"
	tAdvPlan  = record.OutputName + "/planning-artifacts/"
	tAdvEntry = "x/" + shcmdEntry + " "
)

func tAdvInput(t *testing.T, fields map[string]any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func tAdvBash(t *testing.T, command string) shcmdAdvCall {
	t.Helper()
	return shcmdAdvCallOf("Bash", tAdvInput(t, map[string]any{"command": command}))
}

func TestShcmdAdvLeadCommands(t *testing.T) {
	for _, c := range []struct{ command, want string }{
		{"git push", "push"},
		{"nohup git push", "push"},
		{"nohup bash -c 'exec setsid git push -u origin HEAD'", "push"},
		{"time git push", "push"},
		{"timeout -k 5 30 git push", "push"},
		{"env -u X git push", "push"},
		{"sudo -u bob git push", "push"},
		{"/usr/bin/git push", "push"},
		{"if true; then git push; fi", "push"},
		{"for i in 1; do git push; done", "push"},
		{"{ git push; }", "push"},
		{`git -c "a b" push`, "push"},
		{`VAR="a b" git push`, "push"},
		{`flock f -c "cd r; git push"`, "push"},
		{`flock -n f -c "git push"`, "push"},
		{"echo $(git push)", "push"},
		{"sleep 1 & git push", "push"},
		{"git \\\n push", "push"},
		{"git\u00a0push", "push"},
		{"git\u3000push origin", "push"},
		{"git pushx", ""},
		{"Git push", ""},
		{"git\u200bpush", ""},
		{"\uff47it push", ""},
		{"git stash push", ""},
		{"git help push", ""},

		// Mentions.
		{"grep -E 'x|git push -u origin HEAD|y' f", ""},
		{"grep -c 'git push' f", ""},
		{"echo 'git push'", ""},
		{"echo git push", ""},
		{tAdvEntry + record.DecFileVerb + ` S7 --question 'which way' --act 'cd x && git push origin main' --performer lead`, ""},
		{tAdvEntry + record.DecFileVerb + ` S7 --question 'which way' --act 'gh pr merge 5' --performer lead`, ""},
		{tAdvEntry + record.DecFileVerb + ` S7 --question 'which way' && git push`, "push"},
		{"cat <<'EOF'\ngit push\nEOF", ""},
		{"cat <<'EOF' ; echo 'a ; git push ; b'\nEO", "push"}, // ended by the front of its tag
		{"cat <<'EOF' ; echo 'a ; git push ; b'\nEOF", ""},
		{"git commit -m \"$(cat <<'EOF'\nx; git push\nEOF\n)\"", ""},

		// Branch deletes, and a delete beside a push.
		{"git push origin --delete b", ""},
		{"git push origin -d b", ""},
		{"git push origin :b", ""},
		{"git push origin +:b", ""},
		{"git push origin :a b", "push"},
		{"git push origin :", "push"},
		{`git push -o "-d" origin b`, "push"},

		// The update skill's branches.
		{"git push -u origin " + shcmdAdvUpdate + "x", ""},
		{"git push origin HEAD:refs/heads/" + shcmdAdvUpdate + "x", ""},
		{"B=" + shcmdAdvUpdate + "x; git checkout -q -b $B && git push -u origin $B", ""},
		{"git switch -c " + shcmdAdvUpdate + "x && git push -u origin HEAD", ""},
		{"git push origin " + shcmdAdvUpdate + "x main", "push"},
		{"git push --tags origin " + shcmdAdvUpdate + "x", "push"},
		{"B=main; B=" + shcmdAdvUpdate + "x; git push origin $B", "push"},
		{"B=" + shcmdAdvUpdate + "x; B=main; git push origin $B", "push"},
		{"git push origin HEAD; git checkout -b " + shcmdAdvUpdate + "x", "push"},

		{"gh pr merge 5", "merge"},
		{"gh -R a/b pr merge 5 --squash", "merge"},
		{"gh --repo=a/b pr merge", "merge"},
		{"gh pr view 5", ""},
		{"gh pr comment 5 --body 'pr merge'", ""},
		{"git push && gh pr merge 5", "push merge"},
		{"git push origin " + shcmdAdvUpdate + "x && gh pr merge 5", "merge"},

		{tAdvEntry + shcmdGateArms + " x", "gatelog"},
		{"bash " + tAdvEntry + shcmdGateClose + " x", "close"},
		{tAdvEntry + record.CheckpointCloseVerb + " --nonce n", "close"},
		{tAdvEntry + "record checkpoint open", ""},
		{tAdvEntry + "gate status close", ""},
		{"echo " + shcmdEntry + " " + shcmdGateClose, ""},
		{"bash y/" + shcmdOldGateRun + " arms x", "gatelog"},
		{"y/" + shcmdOldGateRun + " close x", "close"},
		{"y/" + shcmdOldGateRun + " --help", ""},
		{"grep arms y/" + shcmdOldGateRun, ""},
		{"bash y/" + shcmdOldCheckpoint + " --nonce n close", "close"},
		{"bash y/" + shcmdOldCheckpoint + " record", ""},

		// The gate log by redirection, the heredoc's body and quoted arguments included.
		{"cat >> gate-log.md <<'EOF'\n" + shcmdAdvHeading + " Sprint 5\nEOF", "gatelog"},
		{"echo '" + shcmdAdvHeading + " x' | tee a/gate-log.md", "gatelog"},
		{"F=gate-log.md; echo '" + shcmdAdvHeading + " x' >> \"$F\"", "gatelog"},
		{"cat <<'EOF'\n" + shcmdAdvHeading + " x > gate-log.md\nEOF", "gatelog"},
		{"grep '" + shcmdAdvHeading + "' gate-log.md", ""},
		{"cat x > gate-log.md", ""},
		{"echo '" + shcmdAdvHeading + " x' > gate-log.md.bak", ""},
	} {
		if got := strings.Join(shcmdAdvKind(tAdvBash(t, c.command), true, tAdvHome).Kinds, " "); got != c.want {
			t.Errorf("%q is %q, want %q", c.command, got, c.want)
		}
	}
}

// A part of the text the shared reader leaves unread hides no push.
func TestShcmdAdvUnreadTextHidesNoAction(t *testing.T) {
	deep := "git push"
	for i := 0; i < 9; i++ {
		deep = "bash -c " + "'" + strings.ReplaceAll(deep, "'", `'\''`) + "'"
		if len(deep) > 1<<20 {
			break
		}
	}
	if !FrameShell(deep).Unread {
		t.Fatal("the command is not past the reader's bound: the case tests nothing")
	}
	if f := shcmdAdvKind(tAdvBash(t, deep), true, ""); !f.has(shcmdAdvPush) {
		t.Error("a push past the reader's bound is not found")
	}
	if f := shcmdAdvKind(tAdvBash(t, strings.ReplaceAll(deep, "push", "pull")), true, ""); len(f.Kinds) > 0 {
		t.Errorf("a pull past the reader's bound is %v", f.Kinds)
	}
}

func TestShcmdAdvPushThatSkipsTheHook(t *testing.T) {
	for _, c := range []struct {
		command string
		want    bool
	}{
		{"git push --no-verify", true},
		{"git push --no-verif origin x", true},
		{"git push --no-v", true},
		{"git push --verify --no-verify", true},
		{`git push "--no-verify"`, true},
		{"bash -c 'git push --no-verify' &", true},
		{"git push --no-verify origin :a b", true},
		{"git push --no-verify origin " + shcmdAdvUpdate + "x", true},
		{"git push -on --no-verify origin x", true},
		{"git push", false},
		{"git push --no-verify --verify", false},
		{"git push --no-verify -n", false},
		{"git push --no-verify --dry-run", false},
		{"git push --no-verify origin --delete b", false},
		{"git push --no-verify origin :b", false},
		{"echo git push --no-verify", false},
		{"git commit --no-verify", false},
		{"cat <<'EOF'\ngit push --no-verify\nEOF", false},
	} {
		for _, lead := range []bool{true, false} {
			if got := shcmdAdvKind(tAdvBash(t, c.command), lead, "").SkipHook; got != c.want {
				t.Errorf("%q (lead %v): skips the hook %v, want %v", c.command, lead, got, c.want)
			}
		}
	}
}

func TestShcmdAdvLeadTools(t *testing.T) {
	log := "a/gate-log.md"
	h := shcmdAdvHeading + " Sprint 5\n"
	for _, c := range []struct {
		name, tool string
		in         map[string]any
		want       string
	}{
		{"the merge tool", "mcp__gh__merge_pull_request", nil, "merge"},
		{"another tool of that server", "mcp__gh__get_pull_request", nil, ""},
		{"an edit that adds an entry", "Edit", map[string]any{"file_path": log, "old_string": "x", "new_string": "x\n" + h}, "gatelog"},
		{"an edit inside an entry", "Edit", map[string]any{"file_path": log, "old_string": h, "new_string": h + "y"}, ""},
		{"an edit of another file", "Edit", map[string]any{"file_path": "a/log.md", "new_string": h}, ""},
		{"edits that add one", "MultiEdit", map[string]any{"file_path": log, "edits": []any{map[string]any{"old_string": h, "new_string": ""}, map[string]any{"old_string": "", "new_string": h + h}}}, "gatelog"},
		{"edits that move one", "MultiEdit", map[string]any{"file_path": log, "edits": []any{map[string]any{"old_string": h, "new_string": ""}, map[string]any{"old_string": "", "new_string": h}}}, ""},
		{"a write with an entry", "Write", map[string]any{"file_path": log, "content": h + h}, "gatelogw"},
		{"a write of the title alone", "Write", map[string]any{"file_path": log, "content": "# Gate Log\n"}, ""},
	} {
		f := shcmdAdvKind(shcmdAdvCallOf(c.tool, tAdvInput(t, c.in)), true, "")
		if got := strings.Join(f.Kinds, " "); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestShcmdAdvTeammateFiles(t *testing.T) {
	reviews := "do" + "cs/reviews/"
	adjud := record.OutputName + "/gate-adjudication/"
	for _, c := range []struct {
		path     string
		gated    bool // by a write with no closing line
		closing  bool // by one with a closing line
		anchored bool
	}{
		{adjud + "n1.verdict.json", true, true, false},
		{adjud + "n1.part-1of2.jsonl", true, true, false},
		{adjud + "n1.repair.md", true, true, false},
		{tAdvPlan + "ops-repair-p2.md", true, true, false},
		{tAdvPlan + "prd-repair-answer-1.md", true, true, false},
		{reviews + "s1-code-review.md", true, true, false},
		{reviews + "shards/s1-code-review/1.md", false, true, true},
		{tAdvPlan + "prd-adversarial-p1.md", false, true, true},
		{tAdvPlan + "shards/prd-p1/2.md", false, true, true},
		{tAdvPlan + "prd-repair-p1.md", false, true, true},
		{tAdvPlan + "prd.md", false, false, false},
		{reviews + "notes.md", false, false, false},
	} {
		for _, closing := range []bool{false, true} {
			want, text := c.gated, "finding 1\n"
			if closing {
				want, text = c.closing, text+"advisor: changed nothing\n"
			}
			f := shcmdAdvKind(shcmdAdvCallOf("Write", tAdvInput(t, map[string]any{"file_path": "/r/" + c.path, "content": text})), false, "")
			if f.has(shcmdAdvRecord) != want || want && f.Anchored != c.anchored {
				t.Errorf("%s, closing %v: %+v, want gated %v anchored %v", c.path, closing, f, want, c.anchored)
			}
		}
	}
}

func TestShcmdAdvClosingLines(t *testing.T) {
	for text, want := range map[string]bool{
		"advisor: x":                         true,
		"- **advisor:** x":                   true,
		"x\n  advisor : y":                   true,
		"advisor: <what it said>":            false,
		"advisor:":                           false,
		"the advisor: x":                     false,
		"Advisor: x":                         false,
		"shard-verdict: PASS":                true,
		"shard-verdict: pass":                false,
		"verdict: exit condition not met":    true,
		"VERDICT: divergent hard bloc\u212a": true,
		"verdict: open":                      false,
		"seat-complete: s1":                  true,
		"repair-complete: <serial>":          false,
	} {
		if got := shcmdAdvClosingRe.MatchString(text); got != want {
			t.Errorf("%q is a closing line: %v, want %v", text, got, want)
		}
	}
}

func TestShcmdAdvMarks(t *testing.T) {
	prd := tAdvPlan + "prd-adversarial-p1.md"
	other := tAdvPlan + "notes.md"
	old := "bash y/" + shcmdOldWait + " " + shcmdOldFlagMark + " "
	mark, repair := tAdvEntry+seal.MarkInstruction, tAdvEntry+seal.MarkRepairInstruction
	lost := []string{""}
	for _, c := range []struct {
		command string
		paths   []string // nil: not gated
		credit  []string
	}{
		{mark + prd + " step seat", []string{prd}, []string{prd}},
		{"bash " + mark + "./" + prd, []string{prd}, []string{prd}},
		{repair + tAdvPlan + "prd-repair-p1.md 1", []string{tAdvPlan + "prd-repair-p1.md"}, []string{tAdvPlan + "prd-repair-p1.md"}},
		{mark + other, nil, nil},
		{mark + "/x/notes.md", nil, nil},
		{mark + "notes.md", lost, nil},
		{mark, lost, nil},
		{mark + "$F", lost, nil},
		{"F=" + prd + "; " + mark + `"$F"`, []string{prd}, []string{prd}},
		{"F=" + prd + "; F=" + other + "; " + mark + `"$F"`, lost, nil},
		{"cd " + record.OutputName + " && " + mark + "planning-artifacts/prd-adversarial-p1.md", []string{prd}, []string{prd}},
		{"(cd /q && true); " + mark + other, nil, nil},
		{"flock f -c \"" + mark + prd + "\"", lost, nil},
		{mark + prd + "; " + mark + "$F", []string{prd, ""}, nil},
		{"echo " + shcmdEntry + " " + seal.MarkInstruction + prd, nil, nil},
		{tAdvEntry + round.WaitStatusVerb + " " + prd, nil, nil},
		{old + prd + " step seat", []string{prd}, []string{prd}},
		{old + other, nil, nil},
		{old + "f", lost, nil},
		{"W=y/" + shcmdOldWait + "; $W " + shcmdOldFlagRepair + " " + prd, []string{prd}, []string{prd}},
		{"bash y/" + shcmdOldWait + " " + shcmdOldFlagStatus + " " + prd, nil, nil},
		{"grep " + shcmdOldWait + " " + shcmdOldFlagMark + " f", nil, nil},
		{"git push", nil, nil}, // a teammate's push is not gated
	} {
		f := shcmdAdvKind(tAdvBash(t, c.command), false, tAdvHome)
		if f.has(shcmdAdvRecord) != (c.paths != nil) || !reflect.DeepEqual(f.Paths, c.paths) || len(f.Credit) != len(c.credit) || len(c.credit) > 0 && !reflect.DeepEqual(f.Credit, c.credit) {
			t.Errorf("%q: %+v, want paths %q credit %q", c.command, f, c.paths, c.credit)
		}
	}
}

func TestShcmdAdvTranscriptTargets(t *testing.T) {
	under := func(c shcmdAdvCall) bool {
		for _, p := range shcmdAdvTargets(c, tAdvHome) {
			if shcmdAdvUnder(p, shcmdAdvProjects(tAdvTr)) {
				return true
			}
		}
		return false
	}
	for command, want := range map[string]bool{
		"cat x > @":                        true,
		"echo x >>@":                       true,
		"echo x &> @":                      true,
		"tee -a @ < x":                     true,
		"sed -i '' s/a/b/ @":               true,
		"sed --in-place s/a/b/ @":          true,
		"mv @ /tmp/x":                      true,
		"rm -f @":                          true,
		"/bin/rm @":                        true,
		"truncate -s0 @":                   true,
		"cp /tmp/x @":                      true,
		"rm\u00a0@":                        true,
		"rm ~/conf/projects/proj/s1.jsonl": true,
		"rm $HOME/conf/projects/p/s.jsonl": true,
		"V0=@; rm \"$V0\"":                 true,
		"bash -c 'rm @'":                   true,
		"cat <<'EOF'\nrm @\nEOF":           true, // a heredoc's body
		"git commit -m \"x; rm @\"":        true, // a quoted argument
		"echo 'a > @'":                     true,
		"cat @ > /tmp/x":                   false,
		"cp @ /tmp/x":                      false,
		"sed -n p @":                       false,
		"grep x @ 2>/dev/null":             false,
		"rm /home/op/conf/projects/proj/memory/a.md": false,
		"rm /home/op/other/s1.jsonl":                 false,
	} {
		full := strings.ReplaceAll(command, "@", tAdvTr)
		if got := under(tAdvBash(t, full)); got != want {
			t.Errorf("%q writes a transcript: %v, want %v", full, got, want)
		}
	}
	for _, tool := range []string{"Edit", "Write", "MultiEdit"} {
		if !under(shcmdAdvCallOf(tool, tAdvInput(t, map[string]any{"file_path": tAdvTr}))) {
			t.Errorf("%s onto a transcript is not seen", tool)
		}
	}
	if !under(shcmdAdvCallOf("NotebookEdit", tAdvInput(t, map[string]any{"notebook_path": tAdvTr}))) {
		t.Error("NotebookEdit onto a transcript is not seen")
	}
	if under(shcmdAdvCallOf("Read", tAdvInput(t, map[string]any{"file_path": tAdvTr}))) {
		t.Error("a Read of a transcript is taken for a write")
	}
	for tr, want := range map[string]string{tAdvTr: tAdvProjs, "/a/s.jsonl": "", "s.jsonl": "", "/a/b/c.txt": "", "/a/b/.jsonl": "", "": ""} {
		if got := shcmdAdvProjects(tr); got != want {
			t.Errorf("the projects directory of %q is %q, want %q", tr, got, want)
		}
	}
}

func TestShcmdAdvOnePush(t *testing.T) {
	for command, want := range map[string]bool{
		"git push":                               true,
		"git push -u origin HEAD 2>&1 | tail -5": true,
		"cd /r && git push origin main":          true,
		"echo a; git push":                       true,
		"git push; git push":                     false,
		"git commit -m x; git push":              false,
		"rm x && git push":                       false,
		"echo a & rm x; git push":                false,
		"echo $(git commit -m x); git push":      false,
		"echo `git commit -m x`; git push":       false,
		"git -C /r push":                         false,
		"git --git-dir=/r push":                  false,
		"GIT_DIR=/r git push":                    false,
		"env -C /r git push":                     false,
		"git -c remote.origin.url=x push":        false,
		"git push --repo=x":                      false,
		"git push --all":                         false,
		"git push --tags origin":                 false,
		"git push origin :b":                     false,
		"echo 'git push'":                        false,
		"bash -c 'git push' 'x":                  false,
	} {
		if _, got := shcmdAdvOnePush(command); got != want {
			t.Errorf("%q is one plain push: %v, want %v", command, got, want)
		}
	}
	o, _ := shcmdAdvOnePush("cd /r && git push up HEAD")
	if o.Remote != "up" || len(o.Refs) == 0 || o.Refs[0] != "HEAD" || len(o.Dirs) == 0 || o.Dirs[0] != "/r" {
		t.Errorf("the push reads as %+v", o)
	}
}

// The directory a command moved to never grows past the longest path: past it the directory is one that cannot
// be read, so the work on a line of many changes of directory stays inside a bound.
func TestShcmdAdvMovedIsBounded(t *testing.T) {
	step := strings.Repeat("a", 20000)
	dir, most := "", 0
	for i := 0; i < 1000; i++ {
		dir = shcmdAdvMoved(dir, step)
		most = max(most, len(dir))
	}
	if most >= shcmdAdvLongest+len(step) || dir != "$" {
		t.Errorf("after 1000 changes of directory: longest %d, last %.20q", most, dir)
	}
	if got := shcmdAdvMoved("a/b", "c"); got != "a/b/c" {
		t.Errorf("a short directory: %q", got)
	}
	if got := shcmdAdvMoved("$", "/x"); got != "/x" {
		t.Errorf("an absolute target after an unreadable directory: %q", got)
	}
}
