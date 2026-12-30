package shard

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const (
	partRoStoryPath = "stories/s1.md"
	partRoReady     = "---\ntitle: one\nstatus: ready-for-dev\n---\n## Canonical-run waivers\n" +
		"- **AC-1** waives the canonical run: docs only\n```\n- **AC-2** waives the canonical run: fenced\n```\n" +
		"  - **AC-3** waives the canonical run: indented\n## Notes\n- **AC-4** waives the canonical run: elsewhere\n"
)

// partRoState is the repository the answers were recorded on, standing at "ready". Each tag is one commit; `from` in a step names the
// tag it starts at, and an empty content removes the file. Beside it stand a worktree of it at "records" and three clones: one
// shallow, one with objects replaced, one with a graft.
var partRoState = prepare(func(s *seeder) {
	step := func(tag, from string, files ...string) {
		if from != "" {
			s.git("checkout", "-q", "--detach", from)
		}
		for i := 0; i < len(files); i += 2 {
			if files[i+1] == "" {
				s.git("rm", "-q", files[i])
			} else {
				s.put(files[i], files[i+1])
			}
		}
		s.git("add", "-A")
		s.git("commit", "-q", "--allow-empty", "-m", tag)
		s.git("tag", tag)
	}
	story := func(old, new string) string { return strings.Replace(partRoReady, old, new, 1) }
	view := "sprint-status.yaml"
	step("empty", "", "README", "x\n")
	step("ready", "", partRoStoryPath, partRoReady)

	step("records", "ready", partRoStoryPath, partRoReady+"more\n", "docs/reviews/s1/a.md", "a\n", "test-results/x.txt", "x\n",
		"docs/escalations/e.md", "e\n", "_bmad-output/implementation-artifacts/"+view, "a: 1\n", "_bmad-output/planning-artifacts/"+view, "a: 1\n")
	step("otherview", "ready", "_bmad-output/planning-artifacts/x-"+view, "a: 1\n")
	for tag, path := range map[string]string{"py": "docs/reviews/t.py", "conftest": "test-results/conftest.py", "toml": "docs/escalations/x.toml",
		"cfg": "test-results/s.cfg", "shell": "docs/reviews/s1/r." + "sh", "ini": "test-results/pytest.ini", "otherini": "test-results/tox.ini",
		"code": "src/a.go", "outside": "xdocs/reviews/a.md", "docs": "docs/notes.txt", "quoted": "docs/reviews/\u00e9.md"} {
		step(tag, "ready", path, "x\n")
	}
	step("pygone", "py", "docs/reviews/t.py", "")
	step("mixed", "ready", "docs/reviews/a.md", "x\n", "src/a.go", "x\n", "src/b.go", "x\n")
	s.git("checkout", "-q", "--detach", "ready")
	s.link("s2", "docs/reviews/link")
	step("link", "")
	s.git("checkout", "-q", "--detach", "ready")
	s.git("update-index", "--add", "--cacheinfo", "160000,"+s.git("rev-parse", "ready")+",docs/reviews/sub")
	s.git("commit", "-q", "-m", "gitlink")
	s.git("tag", "gitlink")

	step("labelled", "ready", partRoStoryPath, partRoReady+"- Full-collection run: `pytest`\n")
	step("fencedlabel", "ready", partRoStoryPath, partRoReady+"```\nFull-collection run: `pytest`\n```\n")
	step("review", "ready", partRoStoryPath, story("ready-for-dev", "review"))
	step("done", "ready", partRoStoryPath, story("ready-for-dev", "done # x"))
	step("reviewcr", "ready", partRoStoryPath, story("ready-for-dev\n", "review\r\n"))
	step("reviewed", "ready", partRoStoryPath, story("ready-for-dev", "reviewed"))
	step("bodystatus", "ready", partRoStoryPath, partRoReady+" status: done\n")
	step("reset", "review", partRoStoryPath, partRoReady)
	step("deleted", "ready", partRoStoryPath, "")
	step("readded", "", partRoStoryPath, partRoReady)
	step("side", "empty", "side", "x\n") // never held the story, so the merge hides its deletion from the default walk
	s.git("merge", "-q", "--no-ff", "-m", "merged", "deleted")
	s.git("tag", "merged")
	step("mergedadded", "", partRoStoryPath, partRoReady)
	for _, side := range []string{"reset", "docs"} { // the story is the same in both parents, so the default walk leaves the merged side out
		s.git("checkout", "-q", "--detach", "ready")
		s.git("merge", "-q", "--no-ff", "-m", "merged"+side, side)
		s.git("tag", "merged"+side)
	}

	step("nowaiver", "ready", partRoStoryPath, "---\nstatus: ready\n---\n### Canonical-run waivers\n- **AC-1** waives the canonical run\n")
	step("lateentry", "nowaiver", partRoStoryPath, partRoReady)
	step("twice", "ready", partRoStoryPath, partRoReady+"##  Canonical-run waivers \n- **AC-1** waives the canonical run\n")
	step("crlf", "ready", partRoStoryPath, strings.ReplaceAll(partRoReady, "\n", "\r\n"))
	s.git("checkout", "-q", "--detach", "ready")

	s.link("stories", "into")
	for _, tag := range []string{"deleted", "readded"} { // a shallow clone holds what a branch names
		s.git("branch", "at-"+tag, tag)
	}
	s.git("worktree", "add", "-q", "--detach", s.place("records"), "records")
	clone := func(name string, options ...string) string {
		at := s.place(name)
		s.git(append(append([]string{"clone", "-q"}, options...), "file://"+s.w.Root, at)...)
		return at
	}
	clone("shallow", "--depth", "1", "--no-single-branch")
	replaced := clone("replaced")
	s.gitIn(replaced, "", "replace", "--graft", "deleted")
	s.gitIn(replaced, "", "replace", "code", "records")
	s.putAt(clone("grafted")+"/.git/info/grafts", s.git("rev-parse", "deleted")+"\n")
})

type partRoCase struct {
	world, fn string
	args      []string // the directory git is asked in, the story, then the refs or the value; {ROOT} is filled in
}

var partRoCases = func() []partRoCase {
	var out []partRoCase
	add := func(world, fn string, args ...string) { out = append(out, partRoCase{world, fn, args}) }
	for _, frozen := range []string{"ready", "records", "otherview", "py", "conftest", "toml", "cfg", "shell", "ini", "otherini", "code",
		"outside", "docs", "quoted", "mixed", "link", "gitlink", "nosuch"} {
		add("plain", "paths", ".", partRoStoryPath, "ready", frozen)
	}
	add("plain", "paths", ".", partRoStoryPath, "py", "pygone")
	add("plain", "paths", ".", partRoStoryPath, "nosuch", "ready")
	add("plain", "paths", ".", "stories/s2.md", "ready", "records")
	add("plain", "paths", "stories", "{ROOT}/"+partRoStoryPath, "ready", "records")
	add("plain", "paths", "nowhere", partRoStoryPath, "ready", "records")
	for _, story := range []string{partRoStoryPath, "./stories/s1.md", ".//.///stories/s1.md", "stories//s1.md", "stories/./s1.md", "stories/../s1.md",
		"../s1.md", "stories/", "", ".", "./", "new/file.md", "{ROOT}/stories/s1.md", "{ROOT}/stories/../stories/s1.md", "{ROOT}/stories/new.md",
		"{ROOT}/missing/s1.md", "{ROOT}/README/s1.md", "{ROOT}/top.md", "{ROOT}/stories/", "{ROOT}/stories/..", "/s1.md", "{ROOT}", "{ROOT}/into/s1.md"} {
		add("plain", "story-rel", ".", story)
	}
	add("plain", "story-rel", "stories", "{ROOT}/stories/s1.md")
	add("plain", "story-rel", "nowhere", "{ROOT}/stories/s1.md")
	add("norepo", "story-rel", ".", "{ROOT}/stories/s1.md")
	add("norepo", "story-rel", ".", partRoStoryPath)
	add("norepo", "paths", ".", partRoStoryPath, "ready", "records")
	for _, from := range []string{"ready", "labelled", "fencedlabel", "review", "done", "reviewcr", "reviewed", "bodystatus", "reset", "nosuch",
		"empty", "deleted", "merged"} {
		add("plain", "story-base", ".", partRoStoryPath, from, "readded")
		add("plain", "story-base", ".", partRoStoryPath, from, "")
	}
	add("plain", "story-base", "stories", partRoStoryPath, "deleted", "readded")
	add("plain", "story-base", ".", partRoStoryPath, "empty", "nosuch")
	add("plain", "story-base", ".", partRoStoryPath, "merged", "mergedadded")
	add("plain", "story-base", ".", partRoStoryPath, "mergedreset", "readded")
	add("plain", "story-base", ".", partRoStoryPath, "mergeddocs", "readded")
	add("plain", "story-base", ".", "stories", "ready", "records")
	add("plain", "story-base", ".", "stories", "empty", "records")
	add("plain", "story-base", ".", "stories", "ready", "")
	add("plain", "story-base", ".", "stories/typo.md", "ready", "records")
	add("plain", "story-base", ".", "stories/typo.md", "ready", "")
	add("plain", "story-base", ".", "../x", "ready", "records")
	for _, world := range []string{"shallow", "replaced", "grafted"} {
		add(world, "story-base", ".", partRoStoryPath, "deleted", "readded")
		add(world, "story-base", ".", partRoStoryPath, "deleted", "")
	}
	add("replaced", "paths", ".", partRoStoryPath, "ready", "code")
	for _, value := range []string{"none, AC-1 waives it", "**none, AC-1 waives it", "none, AC-1 waives it; docs", "none, AC-1 waives it, docs",
		"none, AC-1 waives it ", "None, AC-1 waives it", "none,  AC-1 waives it", "none, 1 waives it", "none, A.-1 waives it", "none, AC* waives it",
		"none, AC-1", "none", "none, AC-2 waives it", "none, AC-3 waives it", "none, AC-4 waives it", "none, AC waives it", "`pytest`"} {
		add("plain", "waiver", ".", partRoStoryPath, "ready", value)
	}
	for _, ref := range []string{"nowaiver", "lateentry", "twice", "crlf", "empty", "nosuch"} {
		add("plain", "waiver", ".", partRoStoryPath, ref, "none, AC-1 waives it")
	}
	add("plain", "waiver", ".", "stories", "ready", "none, AC-1 waives it")
	add("plain", "waiver", ".", "a//b", "ready", "none, AC-1 waives it")
	return out
}()

// partRoWorlds gives each world the cases stand in. The program only reads there.
func partRoWorlds(t *testing.T) map[string]base.World {
	plain, _, places := partRoState.ReadOnly(t)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	made := map[string]base.World{"plain": plain, "norepo": partRoStand(plain, dir)}
	for _, name := range []string{"shallow", "replaced", "grafted"} {
		made[name] = partRoStand(plain, places[name])
	}
	return made
}

// partRoStand is w with its caller in another directory.
func partRoStand(w base.World, at string) base.World {
	w.Cwd, w.FS, w.Run = at, base.OSFS(at), base.OSRunEnv(at, basetest.CleanEnv)
	return w
}

func partRoGitAsk(w base.World, fn string, a []string) PartRo {
	switch fn {
	case "paths":
		return PartRecordPaths(w, a[0], a[1], a[2], a[3])
	case "story-base":
		return PartStoryBase(w, a[0], a[1], a[2], a[3])
	case "waiver":
		return PartWaiver(w, a[0], a[1], a[2], a[3])
	}
	return PartStoryRel(w, a[0], a[1])
}

// TestPartRoGit compares every answer about a repository with the one record-only-diff gave on the same
// repository, recorded once by hand: world, function, arguments, exit, output. The two answers at mergedreset and
// mergeddocs were read from its text (`git log --full-history -G`), not recorded from a run.
func TestPartRoGit(t *testing.T) {
	data, err := os.ReadFile("testdata/part_ro/git_answers.tsv")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(lines) != len(partRoCases) {
		t.Fatalf("%d recorded answers for %d cases", len(lines), len(partRoCases))
	}
	worlds := partRoWorlds(t)
	for i, c := range partRoCases {
		w := worlds[c.world]
		f := strings.Split(lines[i], "\t")
		if asked := c.world + "\t" + c.fn + "\t" + strconv.QuoteToASCII(strings.Join(c.args, "|")); len(f) != 5 || strings.Join(f[:3], "\t") != asked {
			t.Fatalf("line %d is not the answer to %s", i+1, asked)
		}
		want, err := strconv.Unquote(f[4])
		if err != nil {
			t.Fatal(err)
		}
		fill := strings.NewReplacer("{ROOT}", w.Root, "{SH}", "."+"sh")
		args := make([]string, len(c.args))
		for k, a := range c.args {
			args[k] = fill.Replace(a)
		}
		got := partRoGitAsk(w, c.fn, args)
		exit := map[PartRoAnswer]string{PartRoYes: "0", PartRoNo: "1", PartRoUnevaluable: "2"}[got.Answer]
		if exit != f[3] || got.Text != fill.Replace(want) {
			t.Errorf("%s %s %q\n got %s %q\nwant %s %q", c.world, c.fn, c.args, exit, got.Text, f[3], want)
		}
	}
}
