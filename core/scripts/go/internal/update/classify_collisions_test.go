package update

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// classifyCollisionCore is the core step of classifyCollisionWorld as the first commit has it.
const classifyCollisionCore = "# C\n\n## 1. First gate\na\n\n### Check 2 — Second gate\nb\n\n## Check AP — Appendix walk\n\n**6. Bold gate words.**\n\n## Rule 5 -- Old rule words\nd\n"

// classifyCollisionFiles is the two releases of classifyCollisionWorld: theirs has number 9, and a step that is new.
func classifyCollisionFiles() []classifyFiles {
	return []classifyFiles{
		{"core/skills/ai-dlc/steps/core.md": classifyCollisionCore, "core/skills/ai-dlc/steps/late.md": "# L\n", "core/team-roles/dev.md": "# D\n\n## 1. Role gate\n"},
		{"core/skills/ai-dlc/steps/core.md": classifyCollisionCore + "\n## 9. Ninth gate\n\n## Rule 9 -- Ninth rule\n", "core/skills/ai-dlc/steps/new.md": "## 1. New gate\n"},
	}
}

// classifyCollisionRelease is the release of classifyCollisionFiles.
var classifyCollisionRelease = shareRelease(classifyCollisionFiles)

// classifyCollisionWorld is a project with an installed core file that differs from both commits: number 8 is only
// in the installed copy, number 9 only in theirs.
func classifyCollisionWorld(t *testing.T, odds map[string]string) (base.World, ClassifyRefs) {
	t.Helper()
	w, _, r := classifyCollisionRelease.pair(t, classifyFiles{".claude/skills/ai-dlc/steps/core.md": classifyCollisionCore + "\n## 8. Eighth gate\n", ".claude/team-roles/dev.md": "# D\n\n## 1. Role gate\n"})
	ext := func(name, front, body string) {
		put(t, w.Root, classifyLayerExtensions+"/"+name+".md", "---\nid: "+name+"\n"+front+"\n---\n"+body)
	}
	hook := "kind: check\nhooks: steps/core.md"
	ext("plain", hook, "## 1. Our words\nx\n## 1. Our words again\n## 3. No number of core\n")
	ext("form", hook, "### Check 2 — Our words\n")
	ext("appendix", hook, "### Check AP — Our words\n")
	ext("lettered", hook, "## 1b. Our words\n")
	ext("bold", hook, "**6. Our words.**\n")
	ext("rule", hook, "## Rule 5 -- Our words\n### Rule 5: Again\n")
	ext("late", hook, "## 9. Our words\n## Rule 9 — Our words\n")
	ext("early", hook, "## 8. Our words\n")
	ext("same", hook, "## 1. First gate\n")
	ext("has", hook, "## 1. [ext:has] Our words\n## Rule 5 [ext:has] -- Our words\n")
	ext("core", hook, "## 1. [core] Our words\n")
	ext("after", hook, "## 1. [ext:after] Our words\n## 1. Our later words\n")
	ext("a&b", hook, "## 1. Our words\n")
	ext("step", "kind: step-domain\nhooks: steps/core.md", "## 1. Our words\n")
	ext("other", "kind: qualifier\nhooks: steps/core.md", "## 1. Our words\n")
	ext("role", "kind: check\nhooks: team-roles/dev.md", "## 1. Our words\n")
	ext("new", "kind: check\nhooks: steps/new.md", "## 1. Our words\n")
	ext("none", "kind: check\nhooks: steps/none.md", "## 1. Our words\n")
	ext("no-hook", "kind: check", "## 1. Our words\n")
	put(t, w.Root, classifyLayerExtensions+"/no-id.md", "---\n"+hook+"\n---\n## 1. Our words\n")
	put(t, w.Root, classifyLayerExtensions+"/quoted.md", "---\nid: 'quoted'\nkind: \"check\"\nhooks: \"steps/core.md\"\n---\n## 1. Our words\n")
	put(t, w.Root, classifyLayerExtensions+"/crlf.md", "---\r\nid: crlf\r\nkind: check\r\nhooks: steps/core.md\r\n---\r\n## 1. Our words\r\n")
	put(t, w.Root, classifyLayerExtensions+"/bom.md", "\ufeff---\nid: bom\n"+hook+"\n---\n## 1. Our words\n")
	put(t, w.Root, classifyLayerExtensions+"/.dot.md", "---\nid: dot\n"+hook+"\n---\n## 1. Our words\n")
	put(t, w.Root, classifyLayerExtensions+"/words.md", "just words\n")
	put(t, w.Root, classifyLayerExtensions+"/deep/README.md", "just words\n")
	put(t, w.Root, classifyLayerExtensions+"/blank-first.md", "\n---\nid: blank-first\n"+hook+"\n---\n## 1. Our words\n")
	put(t, w.Root, classifyLayerExtensions+"/comment-first.md", "<!-- c -->\n---\nid: comment-first\n"+hook+"\n---\n## 1. Our words\n")
	put(t, w.Root, classifyLayerExtensions+"/README.md", "---\nid: readme\n"+hook+"\n---\n## 1. Our words\n")
	ext("front", "## 1. In the frontmatter\n"+hook, "x\n")
	ext("fence", hook, "```\n## 1. In a fence\n```\n")
	put(t, w.Root, "outside.md", "---\nid: linked\n"+hook+"\n---\n## 1. Our words\n")
	must(t, os.Symlink("../../../../outside.md", filepath.Join(w.Root, classifyLayerExtensions, "linked.md")))
	for name, odd := range odds {
		ext("odd-mark-"+name, hook, "##"+odd+"1. Our words\n")
		ext("odd-gap-"+name, hook, "## 1."+odd+"Our words\n")
		ext("odd-rule-"+name, hook, "## Rule"+odd+"5"+odd+"-- Our words\n")
		ext("odd-kind-"+name, "kind: check"+odd+"\nhooks: steps/core.md", "## 1. Our words\n")
		ext("odd-front-"+name, "kind: check\nhooks: steps/core.md"+odd, "## 1. Our words\n")
	}
	return w, r
}

func TestClassifyCollisionsAgainstTheShell(t *testing.T) {
	// The Go alone: a file of team-roles/ is looked for where it is installed; the second heading of one number is
	// a hit of its own; a label the readers could not read back is not written; frontmatter with quotes, carriage returns or a byte
	// order mark is read; a linked entry is read. An odd blank after a value, or in a heading, hides an entry from the
	// shell in one locale or in both, and never from the Go; the label stands before a wide blank or after it.
	differ := []string{"role", "plain", "rule", "a&b", "quoted", "crlf", "bom", "linked"}
	answers := classifyRecorded(t, 2)
	classifyBoth(t, func(t *testing.T, env []string) {
		odds := map[string]string{"nbsp": "\u00a0", "wide": "\u3000", "tab": "\t", "cr": "\r", "vt": "\v", "bom": "\ufeff", "ctl": "\x01"}
		if env[0] == "LC_ALL=C" {
			odds["byte"] = "\xff"
		}
		w, r := classifyCollisionWorld(t, odds)
		a := ClassifyCollisions(w, r, ClassifySides{Installed: true, Theirs: true})
		if err := a.Err(); err != nil {
			t.Fatal(err)
		}
		var got, want []string
		for _, h := range a.Rows {
			if h.Relabelled != "" {
				got = append(got, fmt.Sprintf("%s:%d\t%s\t%s", h.Entry, h.Line, h.Heading, h.Relabelled))
			}
		}
		dist := r.Dist.Dir()
		out := answers.of(t, dist, w.Root).ask(t, env[0], w.Root, "relabel-extension-checks.sh", w.Root, "--dist", dist, "--theirs", r.Theirs)
		if out.Exit != 1 {
			t.Fatalf("the shell ended %d: %s", out.Exit, out.Stderr)
		}
		lines := strings.Split(string(out.Stdout), "\n")
		for i, l := range lines {
			if strings.HasPrefix(l, "  -  ") && i+1 < len(lines) {
				want = append(want, lines[i-1]+"\t"+l[5:]+"\t"+strings.TrimPrefix(lines[i+1], "  +  "))
			}
		}
		if len(want) < 15 {
			t.Fatalf("only %d relabels from the shell", len(want))
		}
		shell, mine := classifyLayerDiff(want, got)
		for from, rows := range map[string][]string{"shell": shell, "go": mine} {
			for _, s := range rows {
				path, _, _ := strings.Cut(s, ":")
				name := strings.TrimSuffix(filepath.Base(path), ".md")
				found := slices.ContainsFunc(got, func(g string) bool { return strings.HasPrefix(g, path+":") })
				if !slices.Contains(differ, name) && !strings.HasPrefix(name, "odd-") || !found && name != "a&b" {
					t.Errorf("only the %s: %q", from, s)
				}
			}
		}
		for _, name := range differ {
			if !strings.Contains(strings.Join(append(shell, mine...), "\n"), "/"+name+".md:") {
				t.Errorf("no difference met on %s", name)
			}
		}
		t.Logf("shell %q\ngo %q", shell, mine)
	})
}

// The installed copy alone and no release: what a relabel asks. And what each of the two does with what it cannot read.
func TestClassifyCollisionsInstalledAgainstTheShell(t *testing.T) {
	answers := classifyRecorded(t, 8)
	w, r := classifyCollisionWorld(t, nil)
	a := ClassifyCollisions(w, ClassifyRefs{Proj: r.Proj}, ClassifySides{Installed: true})
	must(t, a.Err())
	var got []string
	for _, h := range a.Rows {
		if h.Relabelled != "" {
			got = append(got, fmt.Sprintf("%s:%d", strings.TrimPrefix(h.Entry, classifyLayerExtensions+"/"), h.Line))
		}
	}
	classifyBoth(t, func(t *testing.T, env []string) {
		old := answers.of(t, r.Dist.Dir(), w.Root)
		run := func(root string) base.Out { return old.ask(t, env[0], root, "relabel-extension-checks.sh", root) }
		var want []string
		out := run(w.Root)
		lines := strings.Split(string(out.Stdout), "\n")
		for i, l := range lines {
			if strings.HasPrefix(l, "  -  ") {
				want = append(want, strings.TrimPrefix(lines[i-1], classifyLayerExtensions+"/"))
			}
		}
		shell, mine := classifyLayerDiff(want, got)
		slices.Sort(mine)
		if out.Exit != 1 || len(want) < 10 || !slices.Equal(shell, []string{"a&b.md:6"}) ||
			!slices.Equal(mine, []string{"bom.md:6", "crlf.md:6", "linked.md:6", "plain.md:8", "quoted.md:6", "role.md:6", "rule.md:7"}) {
			t.Errorf("exit %d, %d rows; only the shell %q; only the go %q", out.Exit, len(want), shell, mine)
		}

		for _, c := range []struct {
			name, text string
			mode       os.FileMode
			shell      int // its exit: 0 says that there is no collision
		}{
			{"up", "---\nid: e\nkind: check\nhooks: ../steps/core.md\n---\n## 1. x\n", 0o644, 2},
			{"shut", "---\nid: e\nkind: check\nhooks: steps/core.md\n---\n## 1. x\n", 0, 2},
			{"zero byte", "---\nid: e\nkind: check\nhooks: steps/core.md\x00\n---\n## 1. x\n", 0o644, 0},
		} {
			small, _ := basetest.World(t, basetest.Installed())
			put(t, small.Root, ".claude/skills/ai-dlc/steps/core.md", "## 1. First gate\n")
			put(t, small.Root, classifyLayerExtensions+"/e.md", c.text)
			must(t, os.Chmod(filepath.Join(small.Root, classifyLayerExtensions, "e.md"), c.mode))
			old.token("{"+c.name+"}", small.Root)
			p, err := ProjOpen(small, small.Root)
			must(t, err)
			a := ClassifyCollisions(small, ClassifyRefs{Proj: p}, ClassifySides{Installed: true})
			if out := run(small.Root); out.Exit != c.shell || a.State != ClassifyPartial || len(a.Refusals) != 1 {
				t.Errorf("%s: the shell ended %d %s%s, the go %+v", c.name, out.Exit, out.Stdout, out.Stderr, a)
			}
		}
	})
}

func TestClassifyCollisions(t *testing.T) {
	basetest.Beside(t)
	w, r := classifyCollisionWorld(t, nil)
	asked := map[ClassifySides]ClassifyAnswer[ClassifyHit]{} // each question is put once
	find := func(s ClassifySides, name string, line int) (ClassifyHit, bool) {
		a, is := asked[s]
		if !is {
			a = ClassifyCollisions(w, r, s)
			asked[s] = a
		}
		if err := a.Err(); err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(a.Rows, func(h ClassifyHit) bool { return strings.HasSuffix(h.Entry, "/"+name+".md") && h.Line == line })
		if i < 0 {
			return ClassifyHit{}, false
		}
		return a.Rows[i], true
	}
	theirs, installed, whole := ClassifySides{Theirs: true}, ClassifySides{Installed: true}, ClassifySides{Installed: true, Theirs: true}
	for _, c := range []struct {
		sides ClassifySides
		name  string
		is    bool
	}{{theirs, "late", true}, {installed, "late", false}, {whole, "late", true}, {theirs, "early", false}, {installed, "early", true},
		{whole, "early", true}, {theirs, "new", true}, {theirs, "none", false}, {whole, "role", true}} {
		if _, is := find(c.sides, c.name, 6); is != c.is {
			t.Errorf("%s in %+v: a hit %v, want %v", c.name, c.sides, is, c.is)
		}
	}
	for _, c := range []struct {
		name string
		line int
		want ClassifyHit
	}{
		{"plain", 6, ClassifyHit{Kind: "check", Space: "check", Number: "1", Heading: "## 1. Our words", CoreHeading: "## 1. First gate", Relabelled: "## 1. [ext:plain] Our words"}},
		{"plain", 8, ClassifyHit{Kind: "check", Space: "check", Number: "1", Heading: "## 1. Our words again", CoreHeading: "## 1. First gate", Relabelled: "## 1. [ext:plain] Our words again"}},
		{"appendix", 6, ClassifyHit{Kind: "check", Space: "check", Number: "AP", Heading: "### Check AP — Our words", CoreHeading: "## Check AP — Appendix walk", Relabelled: "### Check AP — [ext:appendix] Our words"}},
		{"bold", 6, ClassifyHit{Kind: "check", Space: "check", Number: "6", Heading: "**6. Our words.**", CoreHeading: "**6. Bold gate words.**"}},
		{"rule", 6, ClassifyHit{Kind: "check", Space: "rule", Number: "5", Heading: "## Rule 5 -- Our words", CoreHeading: "## Rule 5 -- Old rule words", Relabelled: "## Rule 5 [ext:rule] -- Our words"}},
		{"late", 6, ClassifyHit{Kind: "check", Space: "check", Number: "9", Heading: "## 9. Our words", CoreHeading: "## 9. Ninth gate", Relabelled: "## 9. [ext:late] Our words", NewThisPull: true}},
		{"new", 6, ClassifyHit{Kind: "check", Space: "check", Number: "1", Heading: "## 1. Our words", CoreHeading: "## 1. New gate", Relabelled: "## 1. [ext:new] Our words", NewThisPull: true}},
		{"same", 6, ClassifyHit{Kind: "check", Space: "check", Number: "1", Heading: "## 1. First gate", CoreHeading: "## 1. First gate", Relabelled: "## 1. [ext:same] First gate", SameTitle: true}},
		{"has", 6, ClassifyHit{Kind: "check", Space: "check", Number: "1", Heading: "## 1. [ext:has] Our words", CoreHeading: "## 1. First gate", Labelled: true}},
		{"has", 7, ClassifyHit{Kind: "check", Space: "rule", Number: "5", Heading: "## Rule 5 [ext:has] -- Our words", CoreHeading: "## Rule 5 -- Old rule words", Labelled: true}},
		{"quoted", 6, ClassifyHit{Kind: "check", Space: "check", Number: "1", Heading: "## 1. Our words", CoreHeading: "## 1. First gate", Relabelled: "## 1. [ext:quoted] Our words"}},
		{"crlf", 6, ClassifyHit{Kind: "check", Space: "check", Number: "1", Heading: "## 1. Our words\r", CoreHeading: "## 1. First gate", Relabelled: "## 1. [ext:crlf] Our words\r"}},
		{"front", 3, ClassifyHit{Kind: "check", Space: "check", Number: "1", Heading: "## 1. In the frontmatter", CoreHeading: "## 1. First gate", Relabelled: "## 1. [ext:front] In the frontmatter"}},
		{"other", 6, ClassifyHit{Kind: "qualifier", Space: "check", Number: "1", Heading: "## 1. Our words", CoreHeading: "## 1. First gate"}},
		{"a&b", 6, ClassifyHit{Kind: "check", Space: "check", Number: "1", Heading: "## 1. Our words", CoreHeading: "## 1. First gate"}},
	} {
		c.want.Entry, c.want.Line = classifyLayerExtensions+"/"+c.name+".md", c.line
		if got, _ := find(theirs, c.name, c.line); got != c.want {
			t.Errorf("%s:%d\n got %+v\nwant %+v", c.name, c.line, got, c.want)
		}
	}

	// Without a release: the installed copy is enough, and theirs cannot be asked for.
	bare := ClassifyRefs{Proj: r.Proj}
	with, without := ClassifyCollisions(w, r, installed), ClassifyCollisions(w, bare, installed)
	for i := range with.Rows {
		with.Rows[i].NewThisPull = false
	}
	if without.Err() != nil || len(without.Rows) < 15 || !slices.Equal(without.Rows, with.Rows) {
		t.Errorf("no release: %v, %d rows, %d with one", without.Err(), len(without.Rows), len(with.Rows))
	}
	if slices.ContainsFunc(without.Notes, func(n string) bool { return strings.Contains(n, "README") }) {
		t.Errorf("a README of plain words is noted: %q", without.Notes)
	}
	for _, name := range []string{"words.md", "no-hook.md", "none.md"} {
		if !slices.ContainsFunc(without.Notes, func(n string) bool { return strings.Contains(n, "/"+name) }) {
			t.Errorf("%s was compared with nothing, and that is not said: %q", name, without.Notes)
		}
	}
	for _, s := range []ClassifySides{theirs, whole, {}} {
		if a := ClassifyCollisions(w, bare, s); a.Err() == nil || a.State != ClassifyPartial {
			t.Errorf("no release, and %+v is an answer", s)
		}
	}
	if a := ClassifyCollisions(w, r, ClassifySides{}); a.Err() == nil {
		t.Error("no side of core was named, and that is an answer")
	}
	refused := func(name, cause string) {
		t.Helper()
		a := ClassifyCollisions(w, r, whole)
		if a.State != ClassifyPartial || len(a.Refusals) != 1 || a.Refusals[0].Cause != cause || len(a.Rows) == 0 {
			t.Errorf("%s: %d rows, %+v", name, len(a.Rows), a.Refusals)
		}
	}
	bad := filepath.Join(w.Root, classifyLayerExtensions, "bad.md")
	for _, hook := range []string{"../steps/core.md", "/steps/core.md", "-x", "\"steps/../core.md\""} {
		put(t, w.Root, classifyLayerExtensions+"/bad.md", "---\nkind: check\nhooks: "+hook+"\n---\n## 1. x\n")
		refused(hook, "hooks-refused")
	}
	put(t, w.Root, classifyLayerExtensions+"/bad.md", "---\nkind: check\nhooks: steps/core.md\n---\n## 1. x\x00\n")
	refused("a zero byte", "entry-unreadable")
	must(t, os.Chmod(bad, 0))
	refused("an entry that is shut", "entry-unreadable")
	must(t, os.Remove(bad))
	must(t, os.Symlink("nowhere", bad))
	refused("an entry that is a link to nothing", "layer-unreadable")
	must(t, os.Remove(bad))
	must(t, os.Symlink(".", filepath.Join(filepath.Dir(bad), "sub")))
	refused("a linked directory", "layer-unreadable")
	must(t, os.Remove(filepath.Join(filepath.Dir(bad), "sub")))
	// The shared release cannot be written, so this arm has a release of the same commits of its own.
	files := classifyCollisionFiles()
	why := basetest.OtherChange("a refusal is tried by moving one loose object of the release, and a prepared copy holds its objects packed")
	_, _, own := classifyPairOver(t, why, files[0], files[1], nil, func() (base.World, *basetest.Control) { return basetest.World(t, basetest.Installed()) })
	id := git(t, w, own.Dist.Dir(), "rev-parse", r.Theirs+":core/skills/ai-dlc/steps/new.md")
	r.Dist = DistOpen(w, own.Dist.Dir()) // the reader keeps a text it has read once
	aside(t, object(r.Dist.Dir(), id), func() { refused("a core text that cannot be read", "release-unreadable") })
}
