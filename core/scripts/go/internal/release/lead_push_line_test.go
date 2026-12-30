package release

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// The push line pushes only while the hook that the push would run is the stamp's own and can be executed, whatever the
// hook was when the line was printed.
func TestLeadPushLineLooksAtTheHook(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	own := strings.Replace(leadLabHook, testSh, testSh+"# the release's own\n", 1)
	if own == leadLabHook {
		t.Fatal("the release's hook is its base's")
	}
	stamp := l.want(LeadStamp, 0, "", "--branch", "a", l.commit(l.base, "a hook\n", map[string]string{leadHook: own})).Values["stamp"]
	hook, ran := l.w.Root+"/"+leadHook, l.w.Root+"/.git/hook.lines"
	// What verify-push says to do before the verbs, when this release holds the window. A person puts the hook right.
	look := "this release holds the window already: see what changed in the main checkout with git -C " + leadQuote(l.w.Root) + " status, put that right (keep what is somebody's work), then "
	repair := func() { l.git("checkout", "-q", "HEAD", "--", leadHook) }
	verbs := map[string]func(base.World, []string) base.Result{LeadWindowCloseVerb: LeadWindowClose, LeadWindowOpenVerb: LeadWindowOpen, LeadPushVerb: LeadPush}
	again := LeadWindowOpenVerb + " --release a --confirmed <session>..., then " + LeadPushVerb + " --release a"
	closed := LeadWindowCloseVerb + " --release a, then " + again
	open := func() { l.want(LeadWindowOpen, 0, "", "--confirmed", "s") }
	shut := func() { l.want(LeadWindowClose, 0, "") }
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	onOrigin := func() string { return l.git("ls-remote", "origin", "refs/heads/a") }
	shells := []string{"bash -c "}
	if l.there("/bin/zsh") {
		shells = append(shells, "/bin/zsh -f -c ")
	} else {
		t.Log("there is no /bin/zsh here: the line was typed in bash alone")
	}
	open()
	after := l.home + "/after"
	for _, name := range shells {
		push := func() string {
			t.Helper()
			line := l.want(LeadPush, 0, "").Values["line"]
			if strings.Contains(line, "\n") {
				t.Fatalf("the push line is more than one line: %q", line)
			}
			return line
		}
		for _, c := range []struct {
			name          string
			spoil, amend  func()
			before, typed string // the remedy: what a person does, and the verbs
		}{
			{"the window was closed", shut, func() {}, "", again},
			{"the hook lost its executable bit", func() { must(os.Chmod(hook, 0o644)) }, repair, look, closed},
			{"the hook is gone", func() { must(os.Remove(hook)) }, repair, look, closed},
			{"an edit of the hook is staged", func() { must(os.WriteFile(hook, []byte(own+"# an edit\n"), 0o755)); l.git("add", leadHook) }, repair, look, closed},
		} {
			line := push()
			c.spoil()
			// The line ends its shell with 3: what is typed behind it does not run.
			l.shell(name + leadQuote(line+"; : > "+leadQuote(after)) + `; [ "$?" = 3 ]`)
			log := l.state("a/push.log")
			if l.state("a/push.rc") != "3\n" || !strings.Contains(log, leadPushHeldWords+"\n") || onOrigin() != "" || l.there(ran) || l.there(after) {
				t.Errorf("%s: %s: exit file %q, log %q, origin %q, the hook ran: %v, the shell went on: %v", name, c.name, l.state("a/push.rc"), log, onOrigin(), l.there(ran), l.there(after))
			}
			at, from := len(l.c.Stderr()), len(l.c.Stdout())
			l.want(LeadVerifyPush, 1, "V1")
			said := l.c.Stderr()[at:]
			for _, want := range []string{"the push did not start, for the hook it would have run was not the stamp's own", "remedy: " + c.before + c.typed + "\n"} {
				if !strings.Contains(said, want) {
					t.Errorf("%s: %s: verify-push does not say %q:\n%s", name, c.name, want, said)
				}
			}
			l.want(LeadMerge, 1, "M1")
			l.want(LeadStatus, 0, "")
			if out := l.c.Stdout()[from:]; !strings.Contains(out, "  push: exit 3\n") || strings.Contains(out, "verified") {
				t.Errorf("%s: %s: status says\n%s", name, c.name, out)
			}
			c.amend()
			for _, step := range strings.Split(c.typed, ", then ") {
				verb, words, _ := strings.Cut(step, " --")
				l.want(verbs[verb], 0, "", strings.Fields("--"+strings.Replace(words, "<session>...", "s", 1))...)
			}
		}

		// The same line with the window kept open: its shell goes on, in its own directory and with no new variable.
		l.shell(name + leadQuote("unset h; p=$PWD; "+push()+`; [ "$PWD${h-}" = "$p" ] && : > `+leadQuote(after)))
		if l.state("a/push.rc") != "0\n" || !strings.HasPrefix(onOrigin(), stamp+"\t") || !l.there(ran) || !l.there(after) {
			t.Errorf("%s: the hook is the stamp's own: exit file %q, log %q, origin %q, the hook ran: %v", name, l.state("a/push.rc"), l.state("a/push.log"), onOrigin(), l.there(ran))
		}
		l.want(LeadVerifyPush, 0, "")
		l.git("push", "-q", "--no-verify", "origin", ":refs/heads/a")
		must(os.Remove(ran))
		must(os.Remove(after))
	}

	// Any other exit is told as a push that was red.
	put(t, base.World{Root: l.home}, "a/push.rc", "1\n")
	at := len(l.c.Stderr())
	l.want(LeadVerifyPush, 1, "V1")
	if said := l.c.Stderr()[at:]; !strings.Contains(said, "the push's exit file is 1") || strings.Contains(said, "did not start") {
		t.Errorf("a red push: verify-push says\n%s", said)
	}
}
