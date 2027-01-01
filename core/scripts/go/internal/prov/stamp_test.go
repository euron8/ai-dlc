package prov

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const tBody = "# Story\n\nAs a reader.\n"

func modeOf(t *testing.T, p string) os.FileMode {
	t.Helper()
	st, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	return st.Mode()
}

// snapshot is every file under a directory with its bytes and mode, to show a refusal changed nothing.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		if e.IsDir() {
			continue
		}
		out[e.Name()] = modeOf(t, p).String() + "\n" + slurp(t, p)
	}
	return out
}

func same(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// Must-not 30, 32, 33: stamp, check, stamp again.
func TestStampThenCheckThenStampAgain(t *testing.T) {
	w, c := distWorld(t)
	pass := put(t, w.Root, "work/s1-adv-p2.md", passOf(native().block()))
	put(t, w.Root, "work/s1-adv-p1.md", passOf(native().with("verdict", "CONTINUE").block()))
	put(t, w.Root, "work/s1-adv-repair-p3.md", passOf(native().with("invoked_at", "2031-01-01T00:00:00Z").block()))
	one := put(t, w.Root, "work/story-1.md", tBody)
	two := put(t, w.Root, "work/story-2.md", "# Two\r\n\r\nSecond.\r\n")
	if err := os.Chmod(two, 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"--series", "work/s1-adv", "work/story-1.md", "work/story-2.md"}

	r := Stamp(w, append([]string{"--check"}, args...))
	if r.Exit != 1 || rule(r) != RuleDrift+","+RuleDrift || slurp(t, one) != tBody {
		t.Fatalf("a check before the stamp: %+v", r)
	}
	wantExit(t, "stamp", Stamp(w, args), 0)
	stamped := slurp(t, one)
	if !strings.HasPrefix(stamped, tBody+"\n"+tOpen+"\n") || !strings.Contains(stamped, "\nartifact: work/story-1.md\nartifact_sha: "+BodySha(tSchema(t, nil), tBody)+"\n") {
		t.Errorf("the stamped story:\n%s", stamped)
	}
	if !strings.Contains(slurp(t, two), "# Two\n\nSecond.\n\n"+tOpen) || modeOf(t, two).Perm() != 0o600 || modeOf(t, one).Perm() != 0o644 {
		t.Errorf("the second story: mode %v\n%q", modeOf(t, two), slurp(t, two))
	}
	if slurp(t, pass) != passOf(native().block()) {
		t.Error("a pass with a good id was rewritten")
	}
	if !strings.Contains(c.Stdout(), "stamped 2 of 2 story file(s) from work/s1-adv-p2.md (verdict EXIT_CONDITION_MET); 0 already current.") {
		t.Errorf("stdout: %s", c.Stdout())
	}
	wantExit(t, "the gate's check on the stamped story", Check(w, []string{"work/story-1.md", "--require-skill", "ai-dlc-adversary-review"}), 0)

	before := snapshot(t, filepath.Join(w.Root, "work"))
	wantExit(t, "check", Stamp(w, append([]string{"--check"}, args...)), 0)
	wantExit(t, "stamp again", Stamp(w, args), 0)
	if !same(before, snapshot(t, filepath.Join(w.Root, "work"))) {
		t.Error("a check or a second stamp changed a file")
	}
	if !strings.Contains(c.Stdout(), "stamped 0 of 2 story file(s)") || !strings.Contains(c.Stdout(), "--check: OK (2 story file(s) current)") {
		t.Errorf("stdout: %s", c.Stdout())
	}

	// Drift is reported by a check and written by nobody but a stamp.
	put(t, w.Root, "work/story-1.md", strings.Replace(stamped, "As a reader.", "As a writer.", 1))
	moved := snapshot(t, filepath.Join(w.Root, "work"))
	r = Stamp(w, append([]string{"--check"}, args...))
	if r.Exit != 1 || rule(r) != RuleDrift || r.Findings[0].Path != "work/story-1.md" || !same(moved, snapshot(t, filepath.Join(w.Root, "work"))) {
		t.Errorf("a check on a story whose body moved: %+v", r)
	}
	// The shape check alone still passes on it: that is the implementation gate's reading.
	wantExit(t, "the shape check on a moved body", Check(w, []string{"work/story-1.md", "--require-skill", "ai-dlc-adversary-review"}), 0)
}

// Must-not 31, 35: a refused stamp leaves every byte and mode as it was.
func TestRefusedStampWritesNothing(t *testing.T) {
	w, _ := distWorld(t)
	work := filepath.Join(w.Root, "work")
	holder := native().with("tool_use_id", "toolu_placeholder")
	put(t, w.Root, "work/pass.md", passOf(holder.block()))
	put(t, w.Root, "work/one.md", tBody)
	put(t, w.Root, "work/bad.md", "a\xffb")
	put(t, w.Root, "work/shot.md", passOf(oneShot().with("tool_use_id", "toolu_placeholder").with("artifact", "work/one.md").block()))
	before := snapshot(t, work)
	id := []string{"--tool-use-id", "toolu_real_id_42"}

	for name, c := range map[string]struct {
		args []string
		exit int
	}{
		"a placeholder and no override":       {[]string{"--terminal", "work/pass.md", "work/one.md"}, 1},
		"a later story that is not there":     {append(id, "--terminal", "work/pass.md", "work/one.md", "work/absent.md"), 1},
		"a later story that is not text":      {append(id, "--terminal", "work/pass.md", "work/one.md", "work/bad.md"), 2},
		"a later story that is a directory":   {append(id, "--terminal", "work/pass.md", "work/one.md", "work"), 2},
		"a one-shot that names another story": {append(id, "--terminal", "work/shot.md", "--profile", "bug-story-provenance", "work/one.md", "work/pass.md"), 1},
		"a pass that is not there":            {append(id, "--terminal", "work/absent.md", "work/one.md"), 1},
		"a series with no pass":               {append(id, "--series", "work/s9-adv", "work/one.md"), 1},
		"a profile that stamps nothing":       {append(id, "--terminal", "work/pass.md", "--profile", "full", "work/one.md"), 2},
		"both ways to name the pass":          {append(id, "--terminal", "work/pass.md", "--series", "work/s1", "work/one.md"), 2},
		"no story":                            {append(id, "--terminal", "work/pass.md"), 2},
	} {
		r := Stamp(w, c.args)
		wantExit(t, name, r, c.exit)
		if !same(before, snapshot(t, work)) {
			t.Fatalf("%s: a refused stamp changed a file", name)
		}
	}
}

// A series prefix that ends in a directory takes that directory's passes and no hidden file.
func TestSeriesPrefixEndingInADirectory(t *testing.T) {
	w, c := distWorld(t)
	put(t, w.Root, "work/a-p1.md", passOf(native().block()))
	put(t, w.Root, "work/.hidden-p9.md", passOf(native().with("verdict", "CONTINUE").block()))
	put(t, w.Root, "one.md", tBody)
	wantExit(t, "stamp", Stamp(w, []string{"--series", "work/", "one.md"}), 0)
	if !strings.Contains(c.Stdout(), "from work/a-p1.md") {
		t.Errorf("stdout: %s", c.Stdout())
	}
}

// Must-not 36: the pass is backfilled once, in each of its two blocks that are alike, and the next check needs no
// override. An id written into one of them alone would make them differ.
func TestStampBackfillsThePass(t *testing.T) {
	w, c := distWorld(t)
	block := native().with("tool_use_id", "toolu_placeholder").block()
	raw := strings.ReplaceAll(passOf(block, block), "\n", "\r\n")
	pass := put(t, w.Root, "work/pass.md", raw)
	if err := os.Chmod(pass, 0o640); err != nil {
		t.Fatal(err)
	}
	put(t, w.Root, "work/one.md", tBody)

	wantExit(t, "a check with the override writes nothing", Stamp(w, []string{"--terminal", "work/pass.md", "--tool-use-id", "toolu_real_id_42", "--check", "work/one.md"}), 1)
	if slurp(t, pass) != raw {
		t.Fatal("a check backfilled the pass")
	}
	wantExit(t, "stamp with the override", Stamp(w, []string{"--terminal", "work/pass.md", "--tool-use-id", "toolu_real_id_42", "work/one.md"}), 0)
	want := strings.ReplaceAll(raw, "tool_use_id: toolu_placeholder", "tool_use_id: toolu_real_id_42")
	if strings.Count(want, "toolu_real_id_42") != 2 || slurp(t, pass) != want || modeOf(t, pass).Perm() != 0o640 {
		t.Errorf("the pass after the backfill (mode %v):\n%q\nwant\n%q", modeOf(t, pass), slurp(t, pass), want)
	}
	if !strings.Contains(c.Stdout(), "backfilled tool_use_id in the terminal pass: work/pass.md") {
		t.Errorf("stdout: %s", c.Stdout())
	}
	if !strings.Contains(slurp(t, filepath.Join(w.Root, "work/one.md")), "tool_use_id: toolu_real_id_42\n") {
		t.Error("the story does not carry the override id")
	}
	wantExit(t, "the gate's check needs no override", Stamp(w, []string{"--terminal", "work/pass.md", "--check", "work/one.md"}), 0)
}

// shippedSchema is the schema that ships with these programs: the nearest one, walking up from the test's directory.
func shippedSchema(t *testing.T) string {
	t.Helper()
	d, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for ; ; d = filepath.Dir(d) {
		for _, sub := range []string{distSchemas, instSchemas} {
			if data, err := os.ReadFile(filepath.Join(d, sub, SchemaFile)); err == nil {
				return string(data)
			}
		}
		if filepath.Dir(d) == d {
			t.Fatal("no schema is above the test's directory")
		}
	}
}

// Must-not: an unsharded adversary that writes, as it is told to, that it cannot know its own dispatch id is refused by
// the gate's check, or the stamp takes that for an id, or the id the lead hands the stamp does not reach the pass, or a
// refusal says to write another id than the schema does, or says to do what does not end in a stamp.
func TestUnshardedSentinelUnderTheShippedSchema(t *testing.T) {
	const sentinel, id = "NOT_ACCESSIBLE", "toolu_real_id_42"
	for _, c := range []struct {
		name, skill string
		pass        string
		args        []string
	}{
		{"a review pass", "ai-dlc-adversary-review", native().with("tool_use_id", sentinel).block(), nil},
		{"a bug-fix one-shot", "bmad-review", oneShot().with("tool_use_id", sentinel).block(), []string{"--profile", "bug-story-provenance"}},
	} {
		w, _ := basetest.World(t)
		// printed is a refusal as the program prints it.
		printed := func(what string, r base.Result) string {
			wantExit(t, c.name+what, r, 1)
			out := ""
			for _, f := range r.Findings {
				out += base.FindingLine(f) + "\n"
			}
			return out
		}
		put(t, w.Root, distSchemas+"/"+SchemaFile, shippedSchema(t))
		put(t, w.Root, "_bmad-output/spawn-ledger.jsonl", `{"tool_use_id":"`+id+`"}`+"\n")
		pass := put(t, w.Root, "work/pass.md", passOf(c.pass))
		story := put(t, w.Root, tStory, tBody)
		stamp := func(more ...string) base.Result {
			return Stamp(w, append(append(append([]string{}, c.args...), "--terminal", "work/pass.md"), append(more, tStory)...))
		}
		wantExit(t, c.name+": the gate's check", Check(w, []string{"work/pass.md", "--require-skill", c.skill}), 0)
		put(t, w.Root, "work/forged.md", strings.Replace(slurp(t, pass), sentinel, "toolu_placeholder", 1))
		if out := printed(": the gate's check of a placeholder", Check(w, []string{"work/forged.md", "--require-skill", c.skill})); !strings.Contains(out, "A dispatched adversary writes NOT_ACCESSIBLE; a lead that made the call writes the id from that call's response.") {
			t.Errorf("%s: the refusal of a placeholder:\n%s", c.name, out)
		}
		// What the refusal says to do, as it prints it: the file to take the id from, and the flag to add.
		refusal := printed(": a stamp with no id", stamp())
		said := regexp.MustCompile(`\. Take the tool_use_id of the row of the adversary that wrote work/pass\.md, in (\S+), and stamp again with (--\S+) <toolu_\.\.\.>\. Refusing`).FindStringSubmatch(refusal)
		if said == nil {
			t.Fatalf("%s: the refusal of a stamp with no id:\n%s", c.name, refusal)
		}
		row := regexp.MustCompile(`"tool_use_id":"([^"]+)"`).FindStringSubmatch(slurp(t, filepath.Join(w.Root, said[1])))
		wantExit(t, c.name+": a check with the id", stamp("--tool-use-id", id, "--check"), 1)
		if slurp(t, pass) != passOf(c.pass) || slurp(t, story) != tBody {
			t.Errorf("%s: a refused stamp wrote", c.name)
		}
		wantExit(t, c.name+": a stamp as the refusal says", stamp(said[2], row[1]), 0)
		if got := slurp(t, pass); got != strings.Replace(passOf(c.pass), sentinel, id, 1) || !strings.Contains(slurp(t, story), "tool_use_id: "+id+"\n") {
			t.Errorf("%s: the pass after the stamp:\n%s", c.name, got)
		}
		wantExit(t, c.name+": the gate's --check", stamp("--check"), 0)
	}
}

// Must-not 26: a one-shot binds the story its artifact field names, under every spelling, and no other.
func TestOneShotBind(t *testing.T) {
	prof := []string{"--profile", "bug-story-provenance"}
	setup := func(t *testing.T, opts ...basetest.Option) (base.World, string) {
		w, _ := distWorld(t, opts...)
		put(t, w.Root, "work/shot.md", passOf(oneShot().block()))
		put(t, w.Root, "work/story-2.md", tBody)
		return w, put(t, w.Root, tStory, tBody)
	}
	t.Run("relative", func(t *testing.T) {
		w, story := setup(t)
		wantExit(t, "stamp", Stamp(w, append(prof, "--terminal", "work/shot.md", tStory)), 0)
		if !strings.Contains(slurp(t, story), "skill: bmad-review\nlens: adversarial\n") || !strings.Contains(slurp(t, story), "\nartifact: "+tStory+"\n") || strings.Contains(slurp(t, story), "verdict") {
			t.Errorf("the stamped story:\n%s", slurp(t, story))
		}
		wantExit(t, "check", Stamp(w, append(prof, "--terminal", "work/shot.md", "--check", "./work/../"+tStory)), 0)
		wantExit(t, "the gate's check", Check(w, []string{tStory, "--require-skill", "bmad-review"}), 0)
	})
	t.Run("absolute", func(t *testing.T) {
		w, story := setup(t)
		wantExit(t, "stamp", Stamp(w, append(prof, "--terminal", w.Root+"/work/shot.md", story)), 0)
		if !strings.Contains(slurp(t, story), "\nartifact: "+tStory+"\n") {
			t.Errorf("an absolute story path was written as typed:\n%s", slurp(t, story))
		}
		wantExit(t, "check, relative", Stamp(w, append(prof, "--terminal", "work/shot.md", "--check", tStory)), 0)
	})
	t.Run("through a link", func(t *testing.T) {
		w, story := setup(t)
		link := filepath.Join(w.Root, "alias.md")
		if err := os.Symlink(story, link); err != nil {
			t.Fatal(err)
		}
		wantExit(t, "stamp", Stamp(w, append(prof, "--terminal", "work/shot.md", "alias.md")), 0)
		if modeOf(t, link)&os.ModeSymlink == 0 {
			t.Error("the stamp replaced the link with a file")
		}
		if !strings.Contains(slurp(t, story), "\nartifact: "+tStory+"\n") {
			t.Errorf("the story behind the link:\n%s", slurp(t, story))
		}
		wantExit(t, "check by its own name", Stamp(w, append(prof, "--terminal", "work/shot.md", "--check", tStory)), 0)
	})
	t.Run("from a subdirectory", func(t *testing.T) {
		w, story := setup(t, basetest.In("work"))
		wantExit(t, "stamp", Stamp(w, append(prof, "--terminal", "shot.md", "story-1.md")), 0)
		if !strings.Contains(slurp(t, story), "\nartifact: "+tStory+"\n") {
			t.Errorf("the story stamped from its own directory:\n%s", slurp(t, story))
		}
		wantExit(t, "check from there", Stamp(w, append(prof, "--terminal", "shot.md", "--check", "story-1.md")), 0)
	})
	t.Run("another story", func(t *testing.T) {
		w, _ := setup(t)
		r := Stamp(w, append(prof, "--terminal", "work/shot.md", "work/story-2.md"))
		if r.Exit != 1 || rule(r) != RuleStamp || !strings.Contains(r.Findings[0].Text, "work/story-2.md") {
			t.Errorf("a story the one-shot did not review: %+v", r)
		}
		r = Stamp(w, append(prof, "--terminal", "work/shot.md", "--check", "work/story-2.md"))
		if r.Exit != 1 || rule(r) != RuleStamp {
			t.Errorf("a check of a story the one-shot did not review: %+v", r)
		}
		if slurp(t, w.Root+"/work/story-2.md") != tBody {
			t.Error("the other story was written")
		}
	})
	t.Run("a one-shot that names no story", func(t *testing.T) {
		w, _ := setup(t)
		put(t, w.Root, "work/shot.md", passOf(oneShot().without("artifact").block()))
		wantExit(t, "stamp", Stamp(w, append(prof, "--terminal", "work/shot.md", tStory)), 1)
	})
}

// Q4: a story stamped under another spelling of its path is current, and a stamp over it writes nothing.
func TestStoryStampedUnderAnotherSpelling(t *testing.T) {
	w, _ := distWorld(t)
	s := tSchema(t, nil)
	put(t, w.Root, "work/pass.md", passOf(native().block()))
	p := plan(t, s, DefaultProfile, passOf(native().block()), "")
	asTyped := tBody + "\n" + render(s, p.Profile, p.Values, "./work/story-1.md", BodySha(s, tBody)) + "\n"
	story := put(t, w.Root, tStory, asTyped)
	wantExit(t, "check", Stamp(w, []string{"--terminal", "work/pass.md", "--check", tStory}), 0)
	wantExit(t, "stamp", Stamp(w, []string{"--terminal", "work/pass.md", tStory}), 0)
	if slurp(t, story) != asTyped {
		t.Error("a stamp rewrote a story that was current under another spelling")
	}
	// An artifact value that names another file is not kept.
	put(t, w.Root, tStory, strings.Replace(asTyped, "./work/story-1.md", "work/pass.md", 1))
	wantExit(t, "check", Stamp(w, []string{"--terminal", "work/pass.md", "--check", tStory}), 1)
	wantExit(t, "stamp", Stamp(w, []string{"--terminal", "work/pass.md", tStory}), 0)
	if !strings.Contains(slurp(t, story), "\nartifact: "+tStory+"\n") {
		t.Errorf("the story:\n%s", slurp(t, story))
	}
}

// A write that fails midway is exit 2 and names what was written.
func TestStampWriteFailure(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("SKIP root-writes-everywhere: a directory cannot be made unwritable for this user")
	}
	w, c := distWorld(t)
	put(t, w.Root, "work/pass.md", passOf(native().block()))
	put(t, w.Root, "work/one.md", tBody)
	sealed := put(t, w.Root, "sealed/two.md", tBody)
	if err := os.Chmod(filepath.Dir(sealed), 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(filepath.Dir(sealed), 0o755) })
	wantExit(t, "stamp", Stamp(w, []string{"--terminal", "work/pass.md", "work/one.md", "sealed/two.md"}), 2)
	if !strings.Contains(c.Stderr(), "writing sealed/two.md failed") || !strings.Contains(c.Stderr(), "already written: work/one.md") {
		t.Errorf("stderr: %s", c.Stderr())
	}
	if slurp(t, sealed) != tBody {
		t.Error("the story that could not be written changed")
	}
}

// --strip writes the body a stamp hashes, says which files it wrote, and writes nothing when one of them cannot
// be stripped.
func TestStampStrip(t *testing.T) {
	w, c := distWorld(t)
	pass := put(t, w.Root, "work/s1-adv-p1.md", passOf(native().block()))
	stamped := put(t, w.Root, "work/story-1.md", tBody)
	if res := Stamp(w, []string{"--terminal", pass, stamped}); res.Exit != 0 {
		t.Fatalf("stamp: %+v %s", res, c.Stderr())
	}
	loose := put(t, w.Root, "work/story-2.md", tBody+"\n\n")
	plain := put(t, w.Root, "work/story-3.md", tBody)
	open := put(t, w.Root, "work/story-4.md", tBody+tOpen+"\nskill: x\n")
	before := snapshot(t, w.Root+"/work")
	if res := Stamp(w, []string{"--strip", stamped, open}); res.Exit != 1 || !same(before, snapshot(t, w.Root+"/work")) {
		t.Errorf("a block never closed: %+v", res)
	}
	if res := Stamp(w, []string{"--strip", stamped, loose, plain}); res.Exit != 0 {
		t.Fatalf("strip: %+v %s", res, c.Stderr())
	}
	for _, p := range []string{stamped, loose, plain} {
		if got := slurp(t, p); got != tBody {
			t.Errorf("%s: %q", p, got)
		}
	}
	if said := c.Stdout(); !strings.Contains(said, "stripped 2 of 3 story file(s); 1 already in body form") {
		t.Errorf("said: %s", said)
	}
	for _, args := range [][]string{{"--strip"}, {"--strip", "--check", plain}, {"--strip", "--series", "x", plain}, {"--strip", "--terminal", pass, plain}} {
		if res := Stamp(w, args); res.Exit != 2 {
			t.Errorf("%v: %+v", args, res)
		}
	}
}
