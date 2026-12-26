package hooks

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const operNotifyDecision = "## E1\n**Status:** DECIDED_AUTONOMOUSLY\n**Decision/Question:** source: recommendation\n**Veto window:** open \u2014 DP-7-1\n"

// operNotifyRig is a World whose commands are recorded and never started.
func operNotifyRig(t *testing.T, out base.Out) (base.World, *[]base.Cmd) {
	t.Helper()
	w, _ := basetest.World(t)
	ran := &[]base.Cmd{}
	w.Run = func(c base.Cmd) base.Out { *ran = append(*ran, c); return out }
	return w, ran
}

func operNotifyPayload(kind string) Payload {
	return Payload{Event: evNotify, NotificationType: kind, Message: "text", Deadline: basetest.Start.Add(time.Minute)}
}

func operNotifyPut(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if text == "a directory" {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		return
	}
	if text == "a file nobody may read" {
		if err := os.WriteFile(path, []byte("x"), 0o000); err != nil {
			t.Fatal(err)
		}
		return
	}
	if text == "a pipe" {
		if err := syscall.Mkfifo(path, 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	if text == "a link to itself" {
		if err := os.Symlink(path, path); err != nil {
			t.Fatal(err)
		}
		return
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestOperNotifyWhen(t *testing.T) {
	now := basetest.Start.Unix()
	live := fmt.Sprintf("%d 42", now+1)
	for _, tc := range []struct {
		name, kind, lease, pending string // "none": no such file
		said                       bool
	}{
		{"idle on a live beat", "idle_prompt", live, "none", false},
		{"idle on a live beat of one field", "idle_prompt", fmt.Sprint(now + 1), "none", false},
		{"idle on a live beat, nothing open", "idle_prompt", live, "# Pending\n", false},
		{"idle on a live beat, a decision open", "idle_prompt", live, operNotifyDecision, true},
		{"idle on a live beat, a decision that went ahead", "idle_prompt", live, operNotifyDecision + "**Proceeded:** yes\n", false},
		{"idle on a live beat, a closed window", "idle_prompt", live, strings.Replace(operNotifyDecision, "open", "closed", 1), false},
		{"idle on a live beat, the second decision open", "idle_prompt", live, operNotifyDecision + "**Reversed:** yes\n" + operNotifyDecision, true},
		{"idle on a live beat, the pending file a directory", "idle_prompt", live, "a directory", true},
		{"idle on a live beat, the pending file a link to itself", "idle_prompt", live, "a link to itself", true},
		{"idle on a live beat, the pending file a pipe nobody writes", "idle_prompt", live, "a pipe", true},
		{"idle on a lease that is a pipe nobody writes", "idle_prompt", "a pipe", "none", true},
		{"idle on a live beat, the pending file closed to us", "idle_prompt", live, "a file nobody may read", true},
		{"idle on a lease closed to us", "idle_prompt", "a file nobody may read", "none", true},
		{"idle with no lease", "idle_prompt", "none", "none", true},
		{"idle at the lease's last second", "idle_prompt", fmt.Sprintf("%d 42", now), "none", true},
		{"idle past the lease", "idle_prompt", fmt.Sprintf("%d 42", now-1), "none", true},
		{"idle on an empty lease", "idle_prompt", "", "none", true},
		{"idle on a lease that is no number", "idle_prompt", "x" + live, "none", true},
		{"idle on a lease with a NUL", "idle_prompt", "\x00" + live, "none", true},
		{"idle on a lease after a non-ASCII space", "idle_prompt", "\u00a0" + live, "none", true},
		{"idle on a lease of bytes that are no text", "idle_prompt", "\xff", "none", true},
		{"idle on a lease that is a directory", "idle_prompt", "a directory", "none", true},
		{"idle on a lease that is a link to itself", "idle_prompt", "a link to itself", "none", true},
		{"a permission prompt on a live beat", "permission_prompt", live, "none", true},
		{"a dialog on a live beat", "elicitation_dialog", live, "none", true},
		{"an agent that needs input on a live beat", "agent_needs_input", live, "none", true},
		{"no kind, on a live beat", "", live, "none", true},
		{"another spelling of idle, on a live beat", "Idle_prompt", live, "none", true},
	} {
		w, ran := operNotifyRig(t, base.Out{})
		if tc.lease != "none" {
			operNotifyPut(t, record.LeasePath(w), tc.lease)
		}
		if tc.pending != "none" {
			operNotifyPut(t, record.DecPendingPaths(w)[0], tc.pending)
		}
		ans := OperNotify(w, operNotifyPayload(tc.kind))
		want, runs := Answer{}, 0
		if tc.said {
			want, runs = Answer{Terminal: "\x07"}, 1
		}
		if !reflect.DeepEqual(ans, want) || len(*ran) != runs {
			t.Errorf("%s: %+v and %d commands, want said %v", tc.name, ans, len(*ran), tc.said)
		}
	}
	// The archive is not asked: what is there was closed.
	w, ran := operNotifyRig(t, base.Out{})
	operNotifyPut(t, record.LeasePath(w), live)
	operNotifyPut(t, record.DecPendingPaths(w)[1], operNotifyDecision)
	if ans := OperNotify(w, operNotifyPayload("idle_prompt")); !reflect.DeepEqual(ans, Answer{}) || len(*ran) != 0 {
		t.Errorf("an open entry in the archive: %+v", ans)
	}
}

func TestOperNotifyMessage(t *testing.T) {
	for _, tc := range []struct{ message, want string }{
		{"text", "text"}, {"a\tb\nc\x00d\x7fe\u0085f", "a b c d e f"}, {"\n", " "}, {`" & (do shell script "x") & "`, `" & (do shell script "x") & "`},
		{"-e return 1", "-e return 1"}, {"\u00e9\u00a0\u2014", "\u00e9\u00a0\u2014"},
	} {
		w, ran := operNotifyRig(t, base.Out{})
		p := operNotifyPayload("permission_prompt")
		p.Message = tc.message
		if ans := OperNotify(w, p); ans.Terminal != "\a" || len(*ran) != 1 {
			t.Errorf("%q: %+v, %d commands", tc.message, ans, len(*ran))
			continue
		}
		argv := (*ran)[0].Argv
		if n := len(argv); argv[n-1] != tc.want || argv[n-2] != "--" || argv[0] != "osascript" {
			t.Errorf("%q: %q", tc.message, argv)
		}
		if plain := operNotifyArgv("text"); !slices.Equal(argv[:len(argv)-1], plain[:len(plain)-1]) {
			t.Errorf("%q changed the script: %q", tc.message, argv)
		}
	}
	w, ran := operNotifyRig(t, base.Out{})
	p := operNotifyPayload("permission_prompt")
	p.Message = ""
	if ans := OperNotify(w, p); !reflect.DeepEqual(ans, Answer{}) || len(*ran) != 0 {
		t.Errorf("no message: %+v", ans)
	}
}

func TestOperNotifyBound(t *testing.T) {
	for _, tc := range []struct{ left, want time.Duration }{
		{time.Minute, 10 * time.Second}, {15 * time.Second, 10 * time.Second}, {14 * time.Second, 9 * time.Second},
		{5500 * time.Millisecond, 500 * time.Millisecond}, {5 * time.Second, 0}, {-time.Second, 0},
	} {
		w, ran := operNotifyRig(t, base.Out{Exit: -1, Err: base.ErrTimeout})
		p := operNotifyPayload("permission_prompt")
		p.Deadline = basetest.Start.Add(tc.left)
		if ans := OperNotify(w, p); ans.Terminal != "\a" {
			t.Errorf("%s left: the bell was lost", tc.left)
		}
		if tc.want == 0 {
			if len(*ran) != 0 {
				t.Errorf("%s left: started with %s", tc.left, (*ran)[0].Timeout)
			}
		} else if len(*ran) != 1 || (*ran)[0].Timeout != tc.want {
			t.Errorf("%s left: %+v, want %s", tc.left, *ran, tc.want)
		}
	}
	for _, out := range []base.Out{{Exit: 1}, {Exit: -1, Err: errors.New("no such program")}} {
		w, _ := operNotifyRig(t, out)
		if ans := OperNotify(w, operNotifyPayload("permission_prompt")); !reflect.DeepEqual(ans, Answer{Terminal: "\a"}) {
			t.Errorf("%+v: %+v", out, ans)
		}
	}
}

// Real commands in place of osascript, first on the path: one that records its arguments, one that hangs and
// one that is not there. Nothing is written under the project. A stub does nothing for a home or a scratch directory
// that is not the one its test hands out.
func TestOperNotifyCommand(t *testing.T) {
	outer := t.TempDir()
	t.Setenv("HOME", outer)
	t.Setenv("TMPDIR", outer)
	for _, name := range []string{"records", "hangs", "is not there"} {
		bin := t.TempDir()
		said := filepath.Join(bin, "said")
		// The World is made with the system's path, which git needs.
		t.Setenv("PATH", "/usr/bin:/bin")
		w, _ := basetest.World(t)
		own := w.Run(base.Cmd{Argv: []string{"/bin/sh", "-c", `printf '%s\n%s' "$HOME" "$TMPDIR"`}})
		home, tmp, _ := strings.Cut(string(own.Stdout), "\n")
		if own.Err != nil || home == "" || home == outer || tmp == "" || tmp == outer {
			t.Fatalf("the test's own home %q and scratch directory %q", home, tmp)
		}
		text := "#!/bin/sh\n[ \"$HOME\" = '" + home + "' ] && [ \"$TMPDIR\" = '" + tmp + "' ] || exit 9\nfor a; do printf '%s\\n' \"$a\"; done > '" + said + ".part' && /bin/mv '" + said + ".part' '" + said + "'\n"
		if name == "hangs" {
			text += "exec /bin/sleep 600\n"
		}
		if name != "is not there" {
			if err := os.WriteFile(filepath.Join(bin, "osascript"), []byte(text), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("PATH", bin) // nothing else is on it: the system's osascript cannot be reached
		var out base.Out
		run := w.Run
		w.Run = func(c base.Cmd) base.Out {
			switch name {
			case "records": // how long the stub takes on a busy machine is not the subject
				c.Timeout = 5 * time.Minute
			case "hangs": // stopped when it has written its arguments, which it shows whole, however long that takes
				c.Timeout, c.Idle = 5*time.Minute, 100*time.Millisecond
				c.Alive = func() bool { _, err := os.Stat(said); return err != nil }
			}
			out = run(c)
			return out
		}
		p := operNotifyPayload("permission_prompt")
		p.Message = "-e a\nb"
		if ans := OperNotify(w, p); !reflect.DeepEqual(ans, Answer{Terminal: "\a"}) {
			t.Errorf("%s: %+v", name, ans)
		}
		if (out.Err != nil) != (name != "records") || out.Exit == 9 {
			t.Errorf("%s: the command: %+v", name, out)
		}
		names, err := w.FS.ReadDir(w.Root)
		if err != nil || !slices.Equal(names, []string{".git", "core"}) {
			t.Errorf("%s: the project holds %q %v", name, names, err)
		}
		b, err := os.ReadFile(said)
		if want := strings.Join(operNotifyArgv("-e a b")[1:], "\n") + "\n"; (err != nil) != (name == "is not there") || err == nil && string(b) != want {
			t.Errorf("%s: the arguments: %q %v, want %q", name, b, err, want)
		}
	}
}

func TestOperNotifyFrame(t *testing.T) {
	for _, name := range []string{"Notification-idle_prompt", "Notification-permission_prompt"} {
		w, c, _ := frameWorld(t)
		var got base.Cmd
		w.Run = func(c base.Cmd) base.Out { got = c; return base.Out{} }
		frameSet(t, "notify", evNotify, 1, OperNotify)
		c.SetStdin(frameBytes(t, "built", name))
		if exit := frameMain(w, []string{evNotify}); exit != 0 {
			t.Errorf("%s: exit %d", name, exit)
		}
		if bell := frameStr(frameOne(t, c.Stdout()), "terminalSequence"); bell != "\a" || got.Timeout != 10*time.Second {
			t.Errorf("%s: %q, %s", name, bell, got.Timeout)
		}
	}
}
