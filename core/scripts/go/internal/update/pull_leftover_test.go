package update

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// A project stamped with a release still has a script that this release took out of core.
func TestPullResolveNamesALeftover(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	const rel, named = pullScripts + "one.sh", "core shipped " + pullScripts + "one.sh and no longer does"
	resolve := func(name string, says bool) string {
		t.Helper()
		out := k.types(name, []string{PullResolveVerb, k.drops}, 0)
		if strings.Contains(out, named) != says || strings.Contains(out, "could not be told") {
			t.Errorf("%s: %s", name, out)
		}
		return out
	}
	k.at(k.now, k.th)
	resolve("the release that drops it is still to come", false)

	k.at(k.now, k.drops)
	shipped := k.read(k.one)
	text := resolve("it stands", true)
	_, digest, _ := strings.Cut(text, "with `Keep` to the question ")
	digest, _, _ = strings.Cut(digest, "\n")
	put(t, k.w.Root, rel, "one side\n")
	resolve("a text of a release that is not before the stamp's", false)
	put(t, k.w.Root, rel, shipped+"mine\n")
	resolve("the project's own", false)
	put(t, k.w.Root, rel, "one side\n")
	k.commit()
	put(t, k.w.Root, rel, shipped)
	if out := resolve("no commit holds it", true); strings.Contains(out, "`rm -- ") || !strings.Contains(out, "move it out of the project") {
		t.Error(out)
	}
	k.commit()

	k.answer(digest, "Keep it")
	resolve("kept by an answer", false)
	k.answer(digest, "Delete it")
	resolve("and given up after all", true)
	must(t, os.RemoveAll(filepath.Join(k.w.Root, ".git/ai-dlc-pull")))

	git(t, k.w, k.w.Root, "checkout", "-q", "--detach")
	if out := k.types("something is open", []string{PullResolveVerb, k.drops}, 1); !strings.Contains(out, named) || !strings.Contains(out, "the project is on no branch") {
		t.Error(out)
	}
	git(t, k.w, k.w.Root, "checkout", "-q", "-")
	k.line("it stands", text, "rm -- "+nextQuote(rel), rel)
	put(t, k.w.Root, rel, shipped)
	put(t, k.w.Root, settingsPath, `{"hooks": {"x": "$CLAUDE_PROJECT_DIR/`+rel+`"}}`)
	if out := resolve("the settings name it", true); strings.Contains(out, "`rm -- ") || !strings.Contains(out, settingsPath+" still names it") {
		t.Error(out)
	}
	must(t, os.Remove(filepath.Join(k.w.Root, settingsPath)))
	must(t, os.Remove(k.one))
	resolve("as it is told", false)
}

// An update kept the file, and the decisions file has begun anew since.
func TestPullResolveKeptByAnUpdate(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	const rel = pullScripts + "one.sh"
	k.at(k.now, k.drops)
	a, err := applyOpen(k.w, ApplyRequest{Dist: k.r.Dist, Base: k.th, Theirs: k.drops})
	must(t, err)
	digest, err := a.keptDigest(applyDropFamily, rel)
	must(t, err)
	row, err := ApplyDecisionLine(applyKeptDecision(applyDropFamily, rel, digest, false))
	must(t, err)
	for _, c := range []struct {
		name, text string
		says       bool
	}{{"before", ApplyDecisionHead + "\n", true}, {"kept", ApplyDecisionHead + "\n" + row + "\n", false}, {"begun anew", ApplyDecisionHead + "\n", false}} {
		put(t, k.w.Root, KeyDecisionsRel, c.text)
		k.commit()
		if out := k.types(c.name, []string{PullResolveVerb, k.drops}, 0); strings.Contains(out, "core shipped "+rel) != c.says {
			t.Errorf("%s: %s", c.name, out)
		}
	}
}

// Twenty are named, and one more is said to be there. A clone without its whole history tells none, and that it cannot.
func TestPullLeftoversAtTheirBounds(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	ships, drops := classifyFiles{}, classifyFiles{}
	for i := 0; i <= pullLeftoverMost; i++ {
		name := fmt.Sprintf("core/scripts/z%02d.sh", i)
		ships[name], drops[name] = "z\n", ""
	}
	k.at(k.typedRelease(ships, drops), k.th)
	p, _, err := pullProject(k.w)
	must(t, err)
	look := func() ([]string, error) { return pullLeftovers(k.w, p, DistOpen(k.w, k.clone()), k.th, k.th) }
	lines, err := look()
	if err != nil || len(lines) != pullLeftoverMost+1 || !strings.HasPrefix(lines[pullLeftoverMost], "there are more") {
		t.Errorf("one too many: %q %v", lines, err)
	}
	must(t, os.Remove(filepath.Join(k.w.Root, pullScripts+"z00.sh")))
	if lines, err = look(); err != nil || len(lines) != pullLeftoverMost || strings.Contains(strings.Join(lines, "\n"), "there are more") {
		t.Errorf("as many as are named: %q %v", lines, err)
	}
	put(t, git(t, k.w, k.clone(), "rev-parse", "--absolute-git-dir"), "shallow", k.b+"\n")
	if lines, err = look(); err == nil || len(lines) > 0 || !strings.Contains(err.Error(), "may hold only a part of the history") {
		t.Errorf("a clone cut short: %q %v", lines, err)
	}
}

// The tests that core dropped are one line, whose command lists each.
func TestPullResolveNamesLeftoverTests(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	const a, b, mine = "core/fixtures/aa/run.sh", "core/fixtures/bb/run.sh", "tests/fixtures/zz/run.sh"
	files := k.typedRelease(classifyFiles{a: "a\n", b: "b\n"}, classifyFiles{a: "", b: ""})
	k.at(files, k.th)
	put(t, k.w.Root, mine, "mine\n")
	k.commit()
	text := k.types("they stand", []string{PullResolveVerb, k.th}, 0)
	if strings.Count(text, "core tests that core no longer ships") != 1 || strings.Contains(text, mine) {
		t.Fatal(text)
	}
	list := k.printed("they stand", text, []string{ClassifyVerb, "--only", "retired-tests", "--base", k.th, "--theirs", k.th}, []string{typedBare, PullResolveVerb})[0]
	out := k.types("the list", list, 0)
	for _, name := range []string{"tests/fixtures/aa", "tests/fixtures/bb"} {
		if !strings.Contains(out, name) {
			t.Errorf("%s is not listed: %s", name, out)
		}
		must(t, os.RemoveAll(filepath.Join(k.w.Root, name)))
	}
	if out := k.types("gone", []string{PullResolveVerb, k.th}, 0); strings.Contains(out, "core tests") {
		t.Error(out)
	}
}

func TestPullDroppedPlaces(t *testing.T) {
	list := "\ncore/scripts/a.sh\x00core/scripts/b.sh\x00\ncore/scripts/a.sh\x00core/fixtures/f/run.sh\x00core/scripts/go/x.go\x00core/VERSION\x00core/fixtures/g/gone.sh\x00"
	ships := map[string]bool{pullScripts + "b.sh": true, "tests/fixtures/g/run.sh": true}
	var got []string
	for _, f := range pullDroppedPlaces(list, ships) {
		at := f.At
		if f.test(ships) {
			at += " (a test)"
		}
		got = append(got, at)
	}
	want := []string{".claude/fixtures/f/run.sh", ".claude/fixtures/g/gone.sh", "scripts/a.sh", pullScripts + "a.sh", "tests/fixtures/f/run.sh (a test)", "tests/fixtures/g/gone.sh"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%q, want %q", got, want)
	}
}

// The questions that earlier engines asked quote other rows of the same file.
func TestPullKeepDigests(t *testing.T) {
	f := pullGoneFile{"core/scripts/a.sh", pullScripts + "a.sh"}
	ours := pullKeepDigests(f, []string{"r1", "r2"}, "blob", "-")
	asks, err := keyRows([]byte(ClassifyUpstreamDeletedMine + "   " + f.Core + "\n"))
	if err != nil || len(asks) != 1 {
		t.Fatalf("%+v %v", asks, err)
	}
	for name, c := range map[string]struct {
		digest string
		ours   bool
	}{
		"the report's row":   {keyRowDigest(asks[0].Row, "r1", "-"), true},
		"the list's row":     {keyRowDigest(applyDropFamily+"\tscripts/a.sh", "r2", "blob"), true},
		"the decision":       {keyRowDigest(applyDropFamily+"\t"+f.At, "r1", "blob"), true},
		"kept uncommitted":   {keyRowDigest(applyDropFamily+"\t"+f.At, "r2", "-"), true},
		"another content":    {keyRowDigest(applyDropFamily+"\t"+f.At, "r1", "blob 2"), false},
		"an unknown release": {keyRowDigest(applyDropFamily+"\t"+f.At, "r3", "blob"), false},
	} {
		if ours[c.digest] != c.ours {
			t.Errorf("%s: %v", name, !c.ours)
		}
	}
}

// A name that core gave up is no leftover where the volume finds a file of the release by it, nor where the stamp's release has it again.
func TestPullResolveNamesNoShippedFile(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	dist, again := k.r.Dist.dir, "core/scripts/again.sh"
	files := k.typedRelease(classifyFiles{"core/scripts/Up.sh": "up\n", again: "again\n"}, classifyFiles{again: ""})
	release := func(name string) string {
		t.Helper()
		git(t, k.w, dist, "add", "-A")
		git(t, k.w, dist, "commit", "-qm", name)
		return git(t, k.w, dist, "rev-parse", "HEAD")
	}
	git(t, k.w, dist, "mv", "core/scripts/Up.sh", "core/scripts/up.sh")
	put(t, dist, again, "again\n")
	stamped := release("renamed, and one is back")
	must(t, os.Remove(filepath.Join(dist, again)))
	newer := release("and gone again")
	delete(files, "core/scripts/Up.sh")
	files["core/scripts/up.sh"] = "up\n"
	k.at(files, stamped)
	for _, theirs := range []string{stamped, newer} {
		if r, out, errOut := k.run(func(w base.World) base.Result { return PullResolve(w, []string{theirs}) }); r.Values["outcome"] == "refused" || strings.Contains(errOut, "core shipped") || strings.Contains(errOut, "could not be told") {
			t.Errorf("%s: %+v %s%s", theirs, r, out, errOut)
		}
	}
}
