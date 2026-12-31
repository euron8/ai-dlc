package round

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// convTestWrite puts a file under the World's root.
func convTestWrite(t *testing.T, w base.World, path, text string) {
	t.Helper()
	if err := w.FS.Mkdir(path[:strings.LastIndex(path, "/")], 0o755); err != nil {
		t.Fatal(err)
	}
	if err := w.FS.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// convTestGit runs git in dir, at a committer time when one is given.
func convTestGit(t *testing.T, w base.World, dir, at string, args ...string) {
	t.Helper()
	c := base.Cmd{Dir: dir, Argv: append([]string{"git", "-c", "user.name=t", "-c", "user.email=t@localhost"}, args...)}
	if at != "" {
		c.Env = []string{"GIT_COMMITTER_DATE=" + at, "GIT_AUTHOR_DATE=2020-01-01T00:00:00Z"}
	}
	if out := w.Run(c); out.Err != nil || out.Exit != 0 {
		t.Fatalf("git %v: %v %s", args, out.Err, out.Stderr)
	}
}

// Must-not 7, 41.
func TestConvEraResolve(t *testing.T) {
	basetest.Beside(t)
	const token = ConvEraToken
	w, _ := basetest.WorldToChange(t, basetest.BetweenRuns, basetest.Installed())
	pass := w.Root + "/st/s1/x-adversarial-p1.md"
	convTestWrite(t, w, pass, "x\n")
	book := w.Root + "/" + convEraRulebook
	ask := func(at string) ConvEra { return ConvEraResolve(w, token, pass, at) }
	want := func(name string, got ConvEra, state ConvEraState, stamp string) {
		t.Helper()
		if got.State != state || got.Stamp != stamp {
			t.Errorf("%s: %+v, want %s %q", name, got, state, stamp)
		}
	}

	if got := ConvEraResolve(w, "", pass, "2030-01-01T00:00:00Z"); got.State != ConvEraUndeclared {
		t.Errorf("no sentence: %+v", got)
	}
	want("no rulebook", ask("2030-01-01T00:00:00Z"), ConvEraNoToken, "")
	convTestWrite(t, w, book, "no such rule\n")
	want("a rulebook without the sentence", ask("2030-01-01T00:00:00Z"), ConvEraNoToken, "")
	convTestGit(t, w, w.Root, "2026-03-01T00:00:00Z", "add", "-f", convEraRulebook)
	convTestGit(t, w, w.Root, "2026-03-01T00:00:00Z", "commit", "-q", "-m", "rulebook")
	convTestWrite(t, w, book, "rule: "+token+" caps.\n")
	want("a sentence not committed", ask("2030-01-01T00:00:00Z"), ConvEraLegacy, "")

	// The stamp is in UTC, whatever the committer's zone.
	convTestGit(t, w, w.Root, "2026-04-01T05:00:00-05:00", "commit", "-q", "-am", "the rule")
	convTestWrite(t, w, book, "more\nrule: "+token+" caps.\n")
	convTestGit(t, w, w.Root, "2026-05-01T00:00:00Z", "commit", "-q", "-am", "another line")
	const stamp = "2026-04-01T10:00:00Z"
	want("opened after", ask("2026-04-01T10:00:00.5Z"), ConvEraBound, stamp)
	want("opened before", ask("2026-04-01T09:59:59Z"), ConvEraLegacy, stamp)
	want("no time", ask(""), ConvEraLegacy, stamp)

	// Taken out and put back: the oldest commit that touched the sentence dates it.
	convTestWrite(t, w, book, "none\n")
	convTestGit(t, w, w.Root, "2026-06-01T00:00:00Z", "commit", "-q", "-am", "out")
	convTestWrite(t, w, book, token+"\n")
	convTestGit(t, w, w.Root, "2026-07-01T00:00:00Z", "commit", "-q", "-am", "back")
	want("put back", ask("2026-04-02T00:00:00Z"), ConvEraBound, stamp)

	// A series reached through a link: the rulebook stands above the path as given, not above the place it leads to.
	far := t.TempDir()
	convTestWrite(t, w, far+"/s1/x-adversarial-p1.md", "x\n")
	if err := os.Symlink(far, w.Root+"/linked"); err != nil {
		t.Fatal(err)
	}
	for _, linked := range []string{w.Root + "/linked/s1/x-adversarial-p1.md", "linked/s1/x-adversarial-p1.md"} {
		want("through a link, "+linked, ConvEraResolve(w, token, linked, "2026-04-02T00:00:00Z"), ConvEraBound, stamp)
	}
	want("the place the link leads to", ConvEraResolve(w, token, far+"/s1/x-adversarial-p1.md", "2026-04-02T00:00:00Z"), ConvEraNoToken, "")

	// A series named from outside, through a link that leads in: no rulebook stands above that name.
	away := t.TempDir()
	if err := os.Symlink(w.Root+"/st", away+"/in"); err != nil {
		t.Fatal(err)
	}
	want("named from outside", ConvEraResolve(w, token, away+"/in/s1/x-adversarial-p1.md", "2026-04-02T00:00:00Z"), ConvEraNoToken, "")
	// A name with a step to a parent finds none either.
	want("a step to a parent", ConvEraResolve(w, token, w.Root+"/st/s1/../s1/x-adversarial-p1.md", "2026-04-02T00:00:00Z"), ConvEraNoToken, "")
	want("a doubled slash", ConvEraResolve(w, token, w.Root+"/st//s1/x-adversarial-p1.md", "2026-04-02T00:00:00Z"), ConvEraBound, stamp)

	// A shallow clone's oldest commit reads as the one that brought the sentence.
	w, _, _ = convShallowOlder.Copy(t)
	shallow := w.Root + "/shallow"
	convTestWrite(t, w, shallow+"/st/x-adversarial-p1.md", "x\n")
	if got := ConvEraResolve(w, token, shallow+"/st/x-adversarial-p1.md", "2030-01-01T00:00:00Z"); got.State != ConvEraLegacy {
		t.Errorf("a shallow history: %+v", got)
	}
}

// Must-not 7: a sentence that arrives by a merge is dated by the merge, not by the commit on the merged branch.
func TestConvEraResolveMerged(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.OnlyThisTest)
	pass, book := w.Root+"/st/x-adversarial-p1.md", w.Root+"/"+convEraRulebook
	convTestWrite(t, w, pass, "x\n")
	convTestWrite(t, w, book, "no such rule\n")
	convTestGit(t, w, w.Root, "2026-01-01T00:00:00Z", "add", "-f", convEraRulebook)
	convTestGit(t, w, w.Root, "2026-01-01T00:00:00Z", "commit", "-q", "-m", "rulebook")
	convTestGit(t, w, w.Root, "", "checkout", "-q", "-b", "side")
	convTestWrite(t, w, book, ConvEraToken+"\n")
	convTestGit(t, w, w.Root, "2026-02-01T00:00:00Z", "commit", "-q", "-am", "the rule")
	convTestGit(t, w, w.Root, "", "checkout", "-q", "-")
	convTestGit(t, w, w.Root, "2026-04-01T00:00:00Z", "merge", "-q", "--no-ff", "-m", "merge", "side")
	for at, want := range map[string]ConvEraState{"2026-03-01T00:00:00Z": ConvEraLegacy, "2026-05-01T00:00:00Z": ConvEraBound} {
		if got := ConvEraResolve(w, ConvEraToken, pass, at); got.State != want || got.Stamp != "2026-04-01T00:00:00Z" {
			t.Errorf("%s: %+v, want %s", at, got, want)
		}
	}
}

// With no work tree the installed sentence is the only evidence.
func TestConvEraDecide(t *testing.T) {
	for _, c := range []struct {
		name string
		git  convEraGit
		want ConvEraState
	}{
		{"no work tree", convEraGit{}, ConvEraBound},
		{"a history cut short", convEraGit{WorkTree: true, Commits: "1\n"}, ConvEraLegacy},
		{"no commit", convEraGit{WorkTree: true, Full: true}, ConvEraLegacy},
		{"the last line is the oldest", convEraGit{WorkTree: true, Full: true, Commits: "4000000000\n1000\n"}, ConvEraBound},
		{"opened before it", convEraGit{WorkTree: true, Full: true, Commits: "1000\n4000000000\n"}, ConvEraLegacy},
	} {
		if got := convEraDecide("st", "2026-01-01T00:00:00Z", c.git); got.State != c.want {
			t.Errorf("%s: %+v, want %s", c.name, got, c.want)
		}
	}
}
