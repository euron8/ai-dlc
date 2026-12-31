package jointest

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// TestInstallDiff: each difference the join refuses fires, and the nearest tree without it stays quiet.
func TestInstallDiff(t *testing.T) {
	want := map[string]installFact{
		"go.mod": {Sum: "a"},
		"launch": {Sum: "b", Exec: true},
	}
	same := func() map[string]installFact {
		return map[string]installFact{"go.mod": {Sum: "a"}, "launch": {Sum: "b", Exec: true}}
	}
	if d := installDiff(want, same()); d != nil {
		t.Fatalf("an identical tree: %v", d)
	}
	cases := []struct {
		name   string
		change func(m map[string]installFact)
		line   string
	}{
		{"a file did not arrive", func(m map[string]installFact) { delete(m, "go.mod") }, "missing: go.mod"},
		{"an entry file lost its executable bit", func(m map[string]installFact) { m["launch"] = installFact{Sum: "b"} }, "executable bit differs: launch"},
		{"a file arrived with other bytes", func(m map[string]installFact) { m["go.mod"] = installFact{Sum: "z"} }, "bytes differ: go.mod"},
		{"a built file sits in the source", func(m map[string]installFact) { m["ai-dlc.bin"] = installFact{Sum: "q", Exec: true} }, "not tracked in the distribution: ai-dlc.bin"},
	}
	for _, c := range cases {
		got := same()
		c.change(got)
		d := installDiff(want, got)
		if len(d) != 1 || d[0] != c.line {
			t.Errorf("%s: want [%s], got %v", c.name, c.line, d)
		}
	}
}

// TestInstallJoin: the installer puts the Go source into an empty project as tracked, the entry file builds
// and runs the program there, in a fresh clone of it and in a second worktree, nothing built lands in any
// source tree, and the uninstaller takes the Go tree away and leaves a neighbour's file alone.
func TestInstallJoin(t *testing.T) {
	basetest.Beside(t)
	dist := installDistRoot(t)
	const goDir = "core/scripts/go"
	goInstalled, ok := base.MapToInstalled(goDir)
	if !ok {
		t.Fatalf("no installed path for %s", goDir)
	}
	ours := strings.SplitN(goInstalled, "/", 3)
	oursDir := filepath.Join(ours[0], ours[1]) // the directory install fills with everything under core/scripts

	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	proj, home, cache := filepath.Join(tmp, "project"), filepath.Join(tmp, "home"), filepath.Join(tmp, "programs")
	second := filepath.Join(tmp, "second")
	// Before the first write: a copy goes where nothing is.
	unbornShape.CopyToChange(t, basetest.OtherChange("the project this test installs into, which it then commits in, and its linked worktree"),
		basetest.At("repo", proj), basetest.At("linked", second))
	for _, d := range []string{filepath.Join(proj, "_bmad"), home} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	env := installEnv(t, home, cache)
	// Git's own maintenance stays off, and a file of more than one byte is added to one pack, not as a file of its own:
	// each file this test makes and then deletes costs more the busier the computer is.
	git := []string{"git", "-c", "init.defaultBranch=main", "-c", "user.name=join", "-c", "user.email=join@example.invalid", "-c", "commit.gpgsign=false",
		"-c", "maintenance.auto=false", "-c", "gc.auto=0", "-c", "core.bigFileThreshold=1"}
	gitIn := func(dir string, args ...string) string {
		return installMust(t, env, dir, append(append([]string{}, git...), args...)...)
	}
	w, _ := basetest.World(t)
	made := func(dir string, why basetest.WhyMake, args ...string) {
		t.Helper()
		basetest.MadeByGit(t, w, dir, why, append(slices.Clone(git[1:]), args...)...)
	}
	// What the project's people had before: settings of their own with a hook, a permission and a tuned role, one
	// hook of ours from an older release, an agent definition of their own, and an ignore rule over a scaffolded file.
	for name, text := range map[string]string{
		".claude/settings.json": `{"permissions":{"allow":["Bash(ls:*)"]},"aiDlcModels":{"opus":"claude-opus-4-8"},"aiDlcRoles":{"dev":{"model":"opus","effort":"low"}},"hooks":{"Stop":[` +
			`{"hooks":[{"type":"command","command":"their-hook.sh"}]},` +
			`{"hooks":[{"type":"command","command":"\"$CLAUDE_PROJECT_DIR\"/.claude/hooks/ai-dlc-old.sh"}]}]}}` + "\n",
		".claude/hooks/ai-dlc-old.sh": "old\n",
		".claude/agents/theirs.md":    "---\nname: theirs\n---\n",
		".gitignore":                  "docs/*-feedback.md\n",
		"CLAUDE.md":                   "the project's own\n",
	} {
		p := filepath.Join(proj, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(proj, name))
		if err != nil {
			t.Errorf("reading %s: %v", name, err)
		}
		return string(b)
	}

	env = installInto(t, env, dist, proj)

	// The settings run the hook program on every event and keep what was theirs; the old hook is gone from both sides.
	if out, rc := installRun(t, env, proj, filepath.Join(proj, goInstalled, "ai-dlc"), "check", "hook-registration"); rc != 0 {
		t.Errorf("the hook registration after install: exit %d\n%s", rc, out)
	}
	if set := read(".claude/settings.json"); !strings.Contains(set, "their-hook.sh") || !strings.Contains(set, "Bash(ls:*)") {
		t.Errorf("the project's own settings are not all there:\n%s", set)
	}
	block := read(".gitignore")
	if !strings.HasPrefix(block, "docs/*-feedback.md\n") || strings.Count(block, "\n") < 3 {
		t.Errorf("the ignore block was not added below the project's own rule:\n%s", block)
	}
	generated, _ := filepath.Glob(filepath.Join(proj, ".claude/agents/*.md"))
	if len(generated) < 2 {
		t.Errorf("no agent definition was rendered beside the project's own: %v", generated)
	}

	// What arrived is what the distribution tracks: every file, its bytes, its executable bit, nothing more.
	want := installTracked(t, env, dist, goDir)
	if len(want) == 0 {
		t.Fatalf("the distribution tracks no file under %s", goDir)
	}
	for _, name := range []string{"go.mod", "launch", "ai-dlc"} {
		if _, ok := want[name]; !ok {
			t.Fatalf("the distribution does not track %s/%s", goDir, name)
		}
	}
	for _, name := range []string{"launch", "ai-dlc"} {
		if !want[name].Exec {
			t.Errorf("%s/%s is not committed executable", goDir, name)
		}
	}
	src := filepath.Join(proj, goInstalled)
	if d := installDiff(want, installOnDisk(t, src)); d != nil {
		t.Fatalf("%s after install:\n%s", src, strings.Join(d, "\n"))
	}

	// Every path under the Go tree that the installed prose names is there.
	absent, prose, cited := installCitedAbsent(t, proj)
	t.Logf("%d Markdown files name %d paths under %s", prose, cited, goInstalled)
	if prose == 0 || absent != nil {
		t.Errorf("read %d Markdown files; paths that are not in the project:\n%s", prose, strings.Join(absent, "\n"))
	}

	// No file of the project has a line that a secret scanner's rule for keys reads as one.
	places, scanned := keyShapesUnder(t, proj)
	t.Logf("%d files read for a value shaped like a key", scanned)
	if scanned < len(want) || places != nil {
		t.Errorf("read %d files, %d or more expected; a project's commit hook may refuse:\n%s", scanned, len(want), strings.Join(places, "\n"))
	}

	// The program answers with the version the installer stamped, built on first call, in three trees.
	stamped, err := os.ReadFile(filepath.Join(dist, "VERSION"))
	if err != nil {
		t.Fatal(err)
	}
	version := strings.TrimSpace(string(stamped))
	// The clone and the second worktree hold all that was installed but the Go module's own tests and their data, which go into no
	// program. It is therefore not checked that git takes those files in and brings them there unchanged; the project itself is compared with all.
	add := []string{"add", "-A", "--", ".", ":(exclude,glob)" + goInstalled + "/**/*_test.go", ":(exclude,glob)" + goInstalled + "/**/testdata/**"}
	sent := map[string]installFact{}
	for name, fact := range want {
		if !strings.HasSuffix(name, "_test.go") && !strings.Contains("/"+name, "/testdata/") {
			sent[name] = fact
		}
	}
	gitIn(proj, add...)
	gitIn(proj, "commit", "-q", "-m", "install")
	clone := filepath.Join(tmp, "clone")
	made(tmp, basetest.OtherMake("a fresh clone of what this test installed and committed"), "clone", "-q", proj, clone)
	gitIn(second, "checkout", "-q", "--detach", strings.TrimSpace(gitIn(proj, "rev-parse", "HEAD")))
	trees := []string{proj, clone, second}
	for _, tree := range trees {
		before := installListing(t, tree)
		out, rc := installRun(t, env, tree, filepath.Join(tree, goInstalled, "ai-dlc"), "version")
		if rc != 0 || strings.TrimSpace(out) != version {
			t.Errorf("in %s: want %q and exit 0, got exit %d and %q", tree, version, rc, out)
		}
		if after := installListing(t, tree); after != before {
			t.Errorf("running the program changed the files of %s", tree)
		}
		expect := sent
		if tree == proj {
			expect = want
		}
		if d := installDiff(expect, installOnDisk(t, filepath.Join(tree, goInstalled))); d != nil {
			t.Errorf("%s after the program ran:\n%s", tree, strings.Join(d, "\n"))
		}
	}
	// One built program for each source tree, each naming its source, all inside the test's own cache.
	sources := map[string]bool{}
	built, _ := filepath.Glob(filepath.Join(cache, "*", "ai-dlc"))
	for _, b := range built {
		s, err := os.ReadFile(filepath.Join(filepath.Dir(b), "source"))
		if err != nil {
			t.Errorf("a built program with no source file beside it: %v", err)
		}
		sources[strings.TrimSpace(string(s))] = true
	}
	for _, tree := range trees {
		if s := filepath.Join(tree, goInstalled); !sources[s] {
			t.Errorf("no built program names the source %s (found %d built, sources %v)", s, len(built), sources)
		}
	}
	if len(built) != len(trees)+1 { // and one for the distribution, whose verbs the installer runs
		t.Errorf("want %d built programs under %s, found %d", len(trees)+1, cache, len(built))
	}
	// The default place for built programs is under the home directory; the join's own cache took its place.
	// (The Go toolchain keeps its own counters under a home directory; those are not ours.)
	if _, err := os.Lstat(filepath.Join(home, ".cache")); !os.IsNotExist(err) {
		t.Errorf("a program was built under the home directory, not under %s:\n%s", cache, installListing(t, home))
	}

	// A second install: a file of ours that was edited and a file of the project's own go to the archive, the tree is
	// as tracked again, and the settings still pass.
	edited := map[string]string{goInstalled + "/go.mod": "edited here\n", oursDir + "/theirs.sh": "the project's\n"}
	for name, text := range edited {
		if err := os.WriteFile(filepath.Join(proj, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	again := installMust(t, env, dist, "bash", filepath.Join(dist, "scripts/install.sh"), proj)
	if !strings.Contains(again, "WARNING hidden docs/ai-dlc-feedback.md") {
		t.Errorf("the hidden scaffold file is not reported:\n%s", again)
	}
	for name, text := range edited {
		found, _ := filepath.Glob(filepath.Join(proj, "docs/pre-ai-dlc/*/_divergence", name))
		if len(found) != 1 {
			t.Errorf("%d archives hold %s after the second install", len(found), name)
		} else if b, err := os.ReadFile(found[0]); err != nil || string(b) != text {
			t.Errorf("%s: %v, %q", found[0], err, b)
		}
	}
	if d := installDiff(want, installOnDisk(t, src)); d != nil {
		t.Errorf("%s after the second install:\n%s", src, strings.Join(d, "\n"))
	}
	if out, rc := installRun(t, env, proj, filepath.Join(src, "ai-dlc"), "check", "hook-registration"); rc != 0 {
		t.Errorf("the hook registration after the second install: exit %d\n%s", rc, out)
	}

	// Uninstall: the directory that held our scripts was there and is gone; a neighbour's file is not ours.
	if st, err := os.Stat(filepath.Join(proj, oursDir)); err != nil || !st.IsDir() {
		t.Fatalf("%s is not there before uninstall, so its absence after would show nothing", oursDir)
	}
	neighbour := filepath.Join(proj, ours[0], "keep-me.txt")
	if err := os.WriteFile(neighbour, []byte("not ours\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	uninstalled := installMust(t, env, dist, "bash", filepath.Join(dist, "scripts/uninstall.sh"), proj, "--force")
	set := read(".claude/settings.json")
	for _, own := range []string{"their-hook.sh", "Bash(ls:*)", `"dev"`} {
		if !strings.Contains(set, own) {
			t.Errorf("uninstall lost the project's own %s:\n%s", own, set)
		}
	}
	if strings.Contains(set, "ai-dlc-") || !strings.Contains(uninstalled, "\n      aiDlcRoles.dev\n") {
		t.Errorf("a registration of ours is left, or the tuned role is not named:\n%s\n%s", set, uninstalled)
	}
	if left := read("CLAUDE.md"); left != "the project's own\n" {
		t.Errorf("the project's CLAUDE.md after two installs and an uninstall:\n%s", left)
	}
	if _, err := os.Lstat(filepath.Join(proj, ".githooks")); !os.IsNotExist(err) {
		t.Errorf("the project had no .githooks and has one after uninstall (%v)", err)
	}
	// The blank line that sync ignore put above its block stays.
	if left := read(".gitignore"); left != "docs/*-feedback.md\n\n" {
		t.Errorf("the project's .gitignore after uninstall:\n%s", left)
	}
	if left, _ := filepath.Glob(filepath.Join(proj, ".claude/agents/*.md")); len(left) != 1 || filepath.Base(left[0]) != "theirs.md" {
		t.Errorf("agent definitions after uninstall: %v", left)
	}
	if _, err := os.Lstat(filepath.Join(proj, oursDir)); !os.IsNotExist(err) {
		t.Errorf("%s is still there after uninstall (%v)", oursDir, err)
	}
	if b, err := os.ReadFile(neighbour); err != nil || string(b) != "not ours\n" {
		t.Errorf("uninstall touched a file that is not ours: %v %q", err, b)
	}
	// Each directory `go` two levels down is found once, and every name is looked for in it.
	goDirs, err := filepath.Glob(filepath.Join(proj, "*", "*", "go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range goDirs {
		for name := range want {
			if _, err := os.Lstat(filepath.Join(d, name)); !base.NothingThere(err) {
				t.Errorf("uninstall left %s (%v)", filepath.Join(d, name), err)
			}
		}
	}
}
