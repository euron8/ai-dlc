package prov

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// A pass or story is read and written as ONE file: the one the path leads to when its links are followed,
// as the system would open it. A path that steps back out of a linked directory names a file beside the
// link's target, not beside the link.
func TestStampReadsAndWritesOneFile(t *testing.T) {
	// work/ln leads to far/deep, so work/ln/../<name> is far/<name>.
	setup := func(t *testing.T) (root string, w base.World) {
		t.Helper()
		bw, _ := distWorld(t)
		put(t, bw.Root, "work/pass.md", passOf(native().block()))
		put(t, bw.Root, "work/one.md", tBody)
		put(t, bw.Root, "far/deep/keep.md", "x\n")
		if err := os.Symlink(filepath.Join(bw.Root, "far", "deep"), filepath.Join(bw.Root, "work", "ln")); err != nil {
			t.Fatal(err)
		}
		return bw.Root, bw
	}
	tree := func(t *testing.T, root string) map[string]string {
		t.Helper()
		out := map[string]string{}
		for _, dir := range []string{"work", "far", "far/deep"} {
			entries, err := os.ReadDir(filepath.Join(root, dir))
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				if e.Type().IsRegular() {
					p := filepath.Join(root, dir, e.Name())
					out[dir+"/"+e.Name()] = modeOf(t, p).String() + "\n" + slurp(t, p)
				}
			}
		}
		return out
	}

	t.Run("no file where the path leads: refused, nothing written or made", func(t *testing.T) {
		root, w := setup(t)
		before := tree(t, root)
		wantExit(t, "stamp", Stamp(w, []string{"--terminal", "work/pass.md", "work/one.md", "work/ln/../one.md"}), 1)
		if !same(before, tree(t, root)) {
			t.Errorf("a refused stamp changed or made a file: %v", tree(t, root))
		}
	})

	t.Run("another file where the path leads: that file is read and that file is written", func(t *testing.T) {
		root, w := setup(t)
		other := "# Other\n\nA different story.\n"
		far := put(t, root, "far/one.md", other)
		near := filepath.Join(root, "work", "one.md")
		wantExit(t, "stamp", Stamp(w, []string{"--terminal", "work/pass.md", "work/ln/../one.md"}), 0)
		if slurp(t, near) != tBody {
			t.Error("the file beside the link was written")
		}
		got := slurp(t, far)
		if !strings.HasPrefix(got, other+"\n"+tOpen+"\n") || !strings.Contains(got, "\nartifact: far/one.md\nartifact_sha: "+BodySha(tSchema(t, nil), other)+"\n") {
			t.Errorf("the file the path leads to:\n%s", got)
		}
		wantExit(t, "check", Stamp(w, []string{"--terminal", "work/pass.md", "--check", "work/ln/../one.md"}), 0)
	})

	t.Run("the pass named the same way is backfilled where it was read", func(t *testing.T) {
		root, w := setup(t)
		const when = "2031-01-01T00:00:00Z" // only the pass the path leads to carries this
		holder := native().with("invoked_at", when).with("tool_use_id", "toolu_placeholder")
		far := put(t, root, "far/pass.md", passOf(holder.block()))
		near := filepath.Join(root, "work", "pass.md")
		wantExit(t, "stamp", Stamp(w, []string{"--terminal", "work/ln/../pass.md", "--tool-use-id", "toolu_real_id_42", "work/one.md"}), 0)
		if slurp(t, near) != passOf(native().block()) {
			t.Error("the pass beside the link was written")
		}
		if slurp(t, far) != passOf(holder.with("tool_use_id", "toolu_real_id_42").block()) {
			t.Errorf("the pass the path leads to:\n%s", slurp(t, far))
		}
		if one := slurp(t, filepath.Join(root, "work", "one.md")); !strings.Contains(one, "\ninvoked_at: "+when+"\n") || !strings.Contains(one, "\ntool_use_id: toolu_real_id_42\n") {
			t.Errorf("the story was stamped from another pass:\n%s", one)
		}
	})

	t.Run("a later story named through a plain file: refused before the first write", func(t *testing.T) {
		root, w := setup(t)
		put(t, root, "work/a.md", "x\n")
		put(t, root, "work/b.md", tBody)
		before := tree(t, root)
		wantExit(t, "stamp", Stamp(w, []string{"--terminal", "work/pass.md", "work/one.md", "work/a.md/../b.md"}), 2)
		if !same(before, tree(t, root)) {
			t.Errorf("a refused stamp changed a file: %v", tree(t, root))
		}
		wantExit(t, "the same name as the pass", Stamp(w, []string{"--terminal", "work/a.md/../pass.md", "work/one.md"}), 2)
		wantExit(t, "the same name to the check", Check(w, []string{"work/a.md/../b.md", "--allow-missing"}), 2)
		if !same(before, tree(t, root)) {
			t.Errorf("a refused stamp changed a file: %v", tree(t, root))
		}
	})

	t.Run("a series prefix named that way lists the directory the path leads to", func(t *testing.T) {
		root, w := setup(t)
		const when = "2031-01-01T00:00:00Z"
		put(t, root, "work/s1-adv-p9.md", passOf(native().block())) // beside the link: not the series
		put(t, root, "far/s1-adv-p2.md", passOf(native().with("invoked_at", when).block()))
		wantExit(t, "stamp", Stamp(w, []string{"--series", "work/ln/../s1-adv", "work/one.md"}), 0)
		if one := slurp(t, filepath.Join(root, "work", "one.md")); !strings.Contains(one, "\ninvoked_at: "+when+"\n") {
			t.Errorf("the story was stamped from a pass beside the link:\n%s", one)
		}
	})
}

// The check judges the file the path leads to, the one the caller's other tools open.
func TestCheckJudgesTheFileThePathLeadsTo(t *testing.T) {
	good := doc(skillBlock("bmad-prd").block())
	setup := func(t *testing.T) base.World {
		t.Helper()
		w, _ := distWorld(t)
		put(t, w.Root, "far/deep/keep.md", "x\n")
		if err := os.MkdirAll(filepath.Join(w.Root, "work"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(w.Root, "far", "deep"), filepath.Join(w.Root, "work", "ln")); err != nil {
			t.Fatal(err)
		}
		return w
	}
	args := []string{"work/ln/../x.md", "--require-skill", "bmad-prd"}

	t.Run("a good file beside the link, none where the path leads", func(t *testing.T) {
		w := setup(t)
		put(t, w.Root, "work/x.md", good)
		r := Check(w, args)
		if r.Exit != 1 || rule(r) != RuleAbsent {
			t.Errorf("want the artifact reported absent: %+v", r)
		}
	})
	t.Run("a good file beside the link, one with no block where the path leads", func(t *testing.T) {
		w := setup(t)
		put(t, w.Root, "work/x.md", good)
		put(t, w.Root, "far/x.md", "# No block here\n")
		wantExit(t, "check", Check(w, args), 1)
	})
	t.Run("no block beside the link, a good file where the path leads", func(t *testing.T) {
		w := setup(t)
		put(t, w.Root, "work/x.md", "# No block here\n")
		put(t, w.Root, "far/x.md", good)
		wantExit(t, "check", Check(w, args), 0)
	})
	t.Run("a retro reached through a link is still held to the retro rule", func(t *testing.T) {
		w := setup(t)
		retro := strings.Join([]string{"do" + "cs", "retro", "s3", "retro.md"}, "/")
		put(t, w.Root, "real/s3/retro.md", "# Retro\n")
		if err := os.MkdirAll(filepath.Join(w.Root, "do"+"cs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(w.Root, "real"), filepath.Join(w.Root, "do"+"cs", "retro")); err != nil {
			t.Fatal(err)
		}
		r := Check(w, []string{retro, "--allow-missing"})
		if r.Exit != 1 || rule(r) != RuleRetro {
			t.Errorf("want the retro rule: %+v", r)
		}
		// Other spellings of the same typed name, each naming the same file.
		dir := "do" + "cs"
		for _, typed := range []string{dir + "/./retro/s3/retro.md", dir + "//retro/s3/retro.md", dir + "/retro/s3/./retro.md", dir + "/retro/s3/../s3/retro.md", w.Root + "/" + dir + "/retro//s3/retro.md"} {
			if r := Check(w, []string{typed, "--allow-missing"}); r.Exit != 1 || rule(r) != RuleRetro {
				t.Errorf("%s: want the retro rule: %+v", typed, r)
			}
		}
	})
	t.Run("a retro behind a link, named with a step back out of another link", func(t *testing.T) {
		w := setup(t)
		dir := "do" + "cs"
		put(t, w.Root, "real/s3/retro.md", "# Retro\n")
		put(t, w.Root, "sub/keep.md", "x\n")
		for from, to := range map[string]string{"real": filepath.Join(dir, "retro"), "sub": "lnsub"} {
			if err := os.MkdirAll(filepath.Dir(filepath.Join(w.Root, to)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(w.Root, from), filepath.Join(w.Root, to)); err != nil {
				t.Fatal(err)
			}
		}
		if r := Check(w, []string{"lnsub/../" + dir + "/retro/s3/retro.md", "--allow-missing"}); r.Exit != 1 || rule(r) != RuleRetro {
			t.Errorf("from the root: want the retro rule: %+v", r)
		}
		in := w
		in.Cwd = w.Root + "/lnsub"
		if r := Check(in, []string{"../" + dir + "/retro/s3/retro.md", "--allow-missing"}); r.Exit != 1 || rule(r) != RuleRetro {
			t.Errorf("standing in a linked directory: want the retro rule: %+v", r)
		}
	})
	t.Run("a name that only reads like a retro's, stepping back out of a link, is no retro", func(t *testing.T) {
		w := setup(t)
		dir := "do" + "cs"
		put(t, w.Root, dir+"/retro/s3/retro.md", "# Retro\n")
		put(t, w.Root, "far/retro.md", "# Not a retro\n") // where <dir>/retro/s3/ln/../retro.md leads
		if err := os.Symlink(filepath.Join(w.Root, "far", "deep"), filepath.Join(w.Root, dir, "retro", "s3", "ln")); err != nil {
			t.Fatal(err)
		}
		wantExit(t, "the file beside the link's target", Check(w, []string{dir + "/retro/s3/ln/../retro.md", "--allow-missing"}), 0)
	})
	t.Run("a retro or a residue under another name is known by the file's real name", func(t *testing.T) {
		w := setup(t)
		put(t, w.Root, strings.Join([]string{"do" + "cs", "retro", "s4", "retro.md"}, "/"), "# Retro\n")
		if err := os.Symlink(filepath.Join(w.Root, "do"+"cs", "retro", "s4", "retro.md"), filepath.Join(w.Root, "alias.md")); err != nil {
			t.Fatal(err)
		}
		if r := Check(w, []string{"alias.md", "--allow-missing"}); r.Exit != 1 || rule(r) != RuleRetro {
			t.Errorf("an alias of a retro: want the retro rule: %+v", r)
		}
		put(t, w.Root, "plain.md", "# No block here\n")
		wantExit(t, "a file that is no retro, the nearest quiet case", Check(w, []string{"plain.md", "--allow-missing"}), 0)

		put(t, w.Root, "real/fold-architecture-x.md", doc(native().block()))
		if err := os.Symlink(filepath.Join(w.Root, "real", "fold-architecture-x.md"), filepath.Join(w.Root, "other.md")); err != nil {
			t.Fatal(err)
		}
		r := Check(w, []string{"other.md", "--require-skill", "bmad-review"})
		said := func(r base.Result) string {
			var all []string
			for _, f := range r.Findings {
				all = append(all, f.Text)
			}
			return strings.Join(all, "\n")
		}
		if r.Exit != 1 || !strings.Contains(said(r), "RESIDUE is wrong") {
			t.Errorf("an alias of a residue: want the residue named as wrong: %+v", r)
		}
		put(t, w.Root, "story.md", doc(native().block()))
		r = Check(w, []string{"story.md", "--require-skill", "bmad-review"})
		if r.Exit != 1 || !strings.Contains(said(r), "RETIRED PIN") || strings.Contains(said(r), "RESIDUE is wrong") {
			t.Errorf("a story, the nearest quiet case: %+v", r)
		}
	})
}

// The two other paths a caller or a pass hands over are resolved the same way: the extension file the
// variable names, and the story a one-shot pass names in its block.
func TestOtherGivenPathsLeadToOneFile(t *testing.T) {
	link := func(t *testing.T, root string) {
		t.Helper()
		put(t, root, "far/deep/keep.md", "x\n")
		if err := os.MkdirAll(filepath.Join(root, "work"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(root, "far", "deep"), filepath.Join(root, "work", "ln")); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("the extension file", func(t *testing.T) {
		w, c := distWorld(t)
		link(t, w.Root)
		put(t, w.Root, "a.md", doc(skillBlock("house-review").block()))
		put(t, w.Root, "work/ext.json", `["house-review"]`) // beside the link: not the file named
		put(t, w.Root, "far/ext.json", `["other-skill"]`)
		c.SetEnv(extEnv, "work/ln/../ext.json")
		wantExit(t, "the file the path leads to does not know the skill", Check(w, []string{"a.md"}), 1)
		put(t, w.Root, "far/ext.json", `["house-review"]`)
		put(t, w.Root, "work/ext.json", `["other-skill"]`)
		wantExit(t, "the file the path leads to knows the skill", Check(w, []string{"a.md"}), 0)
	})
	t.Run("the story a one-shot names", func(t *testing.T) {
		prof := []string{"--profile", "bug-story-provenance", "--terminal", "work/shot.md"}
		w, _ := distWorld(t)
		link(t, w.Root)
		put(t, w.Root, "work/shot.md", passOf(oneShot().with("artifact", "work/ln/../one.md").block()))
		put(t, w.Root, "work/one.md", tBody)
		put(t, w.Root, "far/one.md", tBody)
		wantExit(t, "the story beside the link is not the one named", Stamp(w, append(prof, "work/one.md")), 1)
		wantExit(t, "the story the path leads to is", Stamp(w, append(prof, "far/one.md")), 0)
	})
}
