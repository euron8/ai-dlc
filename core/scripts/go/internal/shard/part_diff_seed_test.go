package shard

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// The seeded repository of the recorded answers. Its content, authors and dates are fixed, so its commits have
// the same names on every run and in the run the answers were recorded from.

type partDiffRepo struct {
	t    *testing.T
	w    base.World
	c    *basetest.Control
	refs map[string]string // branch name -> full sha; the test's own
}

func (r *partDiffRepo) git(stdin string, args ...string) string {
	r.t.Helper()
	out := r.w.Run(base.Cmd{Dir: r.w.Root, Stdin: []byte(stdin), Argv: append([]string{"git", "-c", "gc.auto=0", "-c", "maintenance.auto=false"}, args...)})
	if out.Err != nil || out.Exit != 0 {
		r.t.Fatalf("git %v: exit %d, %v: %s", args, out.Exit, out.Err, out.Stderr)
	}
	return strings.TrimRight(string(out.Stdout), "\n")
}

func (r *partDiffRepo) put(rel, text string) {
	r.t.Helper()
	p := filepath.Join(r.w.Root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

// partDiffStream is commits in the form git fast-import reads.
type partDiffStream struct{ strings.Builder }

// commit adds a commit to the stream: branch name, from parent, with these files written; a file
// whose text is partDiffGone is removed, and one whose text is partDiffLink and a sha is a submodule at that sha.
func (r *partDiffStream) commit(name, parent string, files map[string]string) {
	fmt.Fprintf(r, "commit refs/heads/%s\ncommitter seed <seed@invalid> 1893456000 +0000\ndata %d\n%s\n", name, len(name), name)
	if parent != "" {
		fmt.Fprintf(r, "from refs/heads/%s\n", parent)
	}
	for p, text := range files {
		if text == partDiffGone {
			fmt.Fprintf(r, "D %s\n", p)
			continue
		}
		if sha, link := strings.CutPrefix(text, partDiffLink); link {
			fmt.Fprintf(r, "M 160000 %s %s\n", sha, p)
			continue
		}
		fmt.Fprintf(r, "M 100644 inline %s\ndata %d\n%s\n", p, len(text), text)
	}
	r.WriteString("\n")
}

const (
	partDiffGone = "\x00gone"
	partDiffLink = "\x00link"
)

// rows is n lines of text that differ from each other.
func partDiffRows(word string, n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "%s = %d\n", word, i)
	}
	return b.String()
}

const (
	partDiffGrammar = "# g\n\n```scan-roots\nout\nnotes/rev/\n```\n\nareas:\n  out\n"

	partDiffPy = "import os\n# a comment\n\n\"\"\"module text\nmore text\n\"\"\"\n\n\ndef f(a):\n    r'''one line'''\n    x = '''value\n    in a value\n    '''\n    call(\n        \"\"\"an argument\n        \"\"\")\n    return a  # tail\n"
	partDiffJs = "// head\n/* block\n   inside\n*/\nconst a = 1;\n/* one */\nfunction f() {\n  return a; // tail\n}\n"
	partDiffYm = "# head\nkey: 1\n\nother: 2\n"

	partDiffStory = "# Story\n\n## Acceptance\n\n- one\n\n## Dev Agent Record\n\n- did it\n\n### Files\n\n- x\n\n## Tasks\n\n- t\n"
)

var partDiffState = prepare(func(s *seeder) {
	var r partDiffStream
	r.commit("c0", "", map[string]string{
		"core/skills/ai-dlc/artifact-path-grammar.md": partDiffGrammar,
		"core/skills/ai-dlc/layer-contract.yaml":      "x: y\n",
		".gitignore":                                  "/run/\n/other.git/\n/link\n",
		"base.txt":                                    "one\n",
	})
	r.commit("big", "c0", map[string]string{
		"web/app/a.js":           partDiffJs + partDiffRows("a", 30),
		"web/app/a.test.js":      partDiffRows("ta", 12),
		"web/lib/b.ts":           partDiffRows("b", 9),
		"web/lib/deep/b.spec.ts": partDiffRows("tb", 4),
		"api/x.py":               partDiffPy,
		"api/tests/test_x.py":    partDiffRows("tx", 21),
		"api/y_test.py":          partDiffRows("ty", 3),
		"api/deep/one/z.go":      partDiffRows("z", 14),
		"api/deep/two/z.go":      partDiffRows("zz", 6),
		"api/deep/one/z_test.go": partDiffRows("tz", 5),
		"conf/k.yaml":            partDiffYm,
		"conf/tool.cfg":          partDiffRows("cfg", 2),
		"9":                      "nine\n",
		"10":                     "ten\n",
		"a,b.txt":                "comma\n",
		"one blank.txt":          "blank\n",
		"*":                      "star\n",
		"café.txt":               "utf\n",
		"bin.dat":                "a\x00b\n",
		"captures/c1.txt":        partDiffRows("c1", 7),
		"captures/c2.log":        partDiffRows("c2", 3),
		"tests/golden/g.txt":     partDiffRows("g", 2),
		"plan/story.md":          partDiffStory,
		"out/report.txt":         partDiffRows("o", 50),
		"notes/rev/old.txt":      partDiffRows("n", 50),
		"outer.txt":              "not under out\n",
	})
	r.commit("small", "c0", map[string]string{"src/a.go": "a\n", "src/b.go": "b\n", "src/c_test.go": "c\n"})
	r.commit("even", "c0", map[string]string{"d/a": "1\n", "c/a": "1\n", "b/a": "1\n", "a/a": "1\n", "e/a": "1\n"})
	r.commit("wide", "c0", map[string]string{"a/two  blanks.txt": "1\n", "b/x": "1\n"})
	r.commit("trail", "c0", map[string]string{"z ": partDiffRows("z", 9), "y": "1\n", "x": "1\n"})
	r.commit("lead", "c0", map[string]string{" z": partDiffRows("z", 9), "y": "1\n", "x": "1\n"})
	r.commit("quoted", "c0", map[string]string{"a/tab\there.py": "x = 1\n", "b/x": "1\n"})
	r.commit("quoted2", "quoted", map[string]string{"a/tab\there.py": "x = 2\n"})
	r.commit("numbers", "c0", map[string]string{"9": "1\n", "10": "1\n", "2x": "1\n", "1e2": "1\n", "-3": "1\n", "-20": "1\n", "d/10": "1\n", "d/9": "1\n"})
	r.commit("sub1", "c0", map[string]string{"lib/sub": partDiffLink + strings.Repeat("1", 40), "a.py": "# one\nx = 1\n"})
	r.commit("sub2", "sub1", map[string]string{"lib/sub": partDiffLink + strings.Repeat("2", 40)})
	r.commit("subgone", "sub1", map[string]string{"lib/sub": partDiffGone})
	r.commit("subkept", "sub1", map[string]string{"a.py": "# two\nx = 1\n"})
	r.commit("odd", "c0", map[string]string{":b.py": "# one\nx = 1\n", "a[1].py": "# one\nx = 1\n", "*.py": "# one\nx = 1\n", "out/z.py": "# one\nx = 1\n"})
	r.commit("oddcolon", "odd", map[string]string{":b.py": "# one\nx = 2\n"})
	r.commit("oddcolonnote", "odd", map[string]string{":b.py": "# two\nx = 1\n"})
	r.commit("oddclass", "odd", map[string]string{"a[1].py": "# one\nx = 2\n"})
	r.commit("oddstar", "odd", map[string]string{"*.py": "# one\nx = 2\n"})
	r.commit("oddstarnote", "odd", map[string]string{"*.py": "# two\nx = 1\n", "out/z.py": "# one\nx = 2\n"})
	r.commit("side", "c0", map[string]string{"side.txt": "1\n"})

	// Reworks of big.
	edit := func(text, from, to string) string {
		if strings.Count(text, from) != 1 && s.err == nil {
			s.err = fmt.Errorf("seed edit %q occurs %d times", from, strings.Count(text, from))
		}
		return strings.Replace(text, from, to, 1)
	}
	r.commit("rework", "big", map[string]string{
		"web/app/a.js":       edit(partDiffJs, "a = 1", "a = 2") + partDiffRows("a", 30),
		"api/x.py":           edit(partDiffPy, "return a ", "return 2 "),
		"api/new.py":         "n = 1\n",
		"web/lib/b.ts":       partDiffRows("b", 5),
		"tests/golden/g.txt": partDiffRows("g", 3),
		"captures/c1.txt":    partDiffRows("c1", 8),
		"out/more.txt":       "o\n",
		"README.md":          "r\n",
		"conf/k.yaml":        partDiffGone,
	})
	r.commit("records", "big", map[string]string{
		"out/report.txt": "o\n", "README.md": "r\n", "captures/c1.txt": "c\n", "notes/rev/more.txt": "n\n"})
	r.commit("golden", "big", map[string]string{"tests/golden/g.txt": "changed\n"})
	r.commit("comments", "big", map[string]string{
		"web/app/a.js": edit(edit(partDiffJs, "// head", "// other"), "   inside", "   still") + "\n\n" + partDiffRows("a", 30),
		"api/x.py":     edit(edit(edit(partDiffPy, "more text", "other text"), "# a comment", "# another"), "r'''one line'''", "r'''two'''"),
		"conf/k.yaml":  edit(partDiffYm, "# head", "  # other"),
		"9":            "nine\n\n  \n",
	})
	r.commit("value", "big", map[string]string{"api/x.py": edit(partDiffPy, "in a value", "in another value")})
	r.commit("argument", "big", map[string]string{"api/x.py": edit(partDiffPy, "\"\"\"an argument", "\"\"\"another")})
	r.commit("jscode", "big", map[string]string{"web/app/a.js": edit(partDiffJs, "return a; // tail", "return b; // tail") + partDiffRows("a", 30)})
	r.commit("plain", "big", map[string]string{"conf/tool.cfg": partDiffRows("cfg", 2) + "# not a comment here\n"})
	r.commit("binary", "big", map[string]string{"bin.dat": "a\x00c\n"})
	r.commit("addtest", "big", map[string]string{"web/new.test.ts": "\n"})
	r.commit("deleted", "big", map[string]string{"web/lib/deep/b.spec.ts": partDiffGone})
	r.commit("record", "big", map[string]string{"plan/story.md": edit(partDiffStory, "- did it", "- did it again\n- and more")})
	r.commit("record2", "record", map[string]string{"out/report.txt": "again\n"})
	r.commit("subhead", "big", map[string]string{"plan/story.md": edit(partDiffStory, "- x", "- y")})
	r.commit("accept", "big", map[string]string{"plan/story.md": edit(partDiffStory, "- one", "- two")})
	r.commit("tasks", "big", map[string]string{"plan/story.md": edit(partDiffStory, "- t\n", "- u\n")})
	r.commit("nostory", "big", map[string]string{"plan/story.md": partDiffGone})
	s.gitIn(s.w.Root, r.String(), "fast-import", "--quiet")
	s.git("checkout", "-q", "big")
	s.git("init", "-q", "--bare", "other.git")
	if s.err != nil {
		return
	}
	refs, err := branchesOf(s.w.Root)
	if s.err = err; err != nil {
		return
	}
	for name, text := range partDiffPriors {
		s.put("run/"+name+".md", partDiffFill(refs, text))
	}
	for name, text := range partDiffLists {
		s.put("run/"+name, text)
	}
	s.link("..", "run/link")
})

// partDiffSeed is a copy of the seeded repository: the test, or a program it runs, writes there, or the test asks whether one did.
func partDiffSeed(t *testing.T) *partDiffRepo {
	t.Helper()
	w, c, _ := partDiffState.Copy(t)
	return &partDiffRepo{t: t, w: w, c: c, refs: branches(t, w)}
}

// partDiffSeedToChange is one that the test changes with git.
func partDiffSeedToChange(t *testing.T, why basetest.WhyChange) *partDiffRepo {
	t.Helper()
	w, c, _ := partDiffState.CopyToChange(t, why)
	return &partDiffRepo{t: t, w: w, c: c, refs: branches(t, w)}
}

// partDiffReadOnly is the one that nothing writes.
func partDiffReadOnly(t *testing.T) *partDiffRepo {
	t.Helper()
	w, c, _ := partDiffState.ReadOnly(t)
	return &partDiffRepo{t: t, w: w, c: c, refs: branches(t, w)}
}

// fill puts the real shas in the place of @<branch>@ and the worktree in the place of @WT@.
func (r *partDiffRepo) fill(s string) string {
	return strings.ReplaceAll(partDiffFill(r.refs, s), "@WT@", r.w.Root)
}

func partDiffFill(refs map[string]string, s string) string {
	for name, sha := range refs {
		s = strings.ReplaceAll(s, "@"+name+"@", sha)
		s = strings.ReplaceAll(s, "@"+name+":12@", sha[:12])
	}
	return s
}

const partDiffHead = "# Review\n\nreviewed-sha: `@big@`\n\n## Findings\n\n### Critical\n\n"

// partDiffPriors is the prior reviews, by name.
var partDiffPriors = map[string]string{
	"evidence": partDiffHead + "#### C1. first\nClass: EVIDENCE\n\n### Important\n\n#### I1. second\nClass: BOOKKEEPING\nFiles: out/report.txt\n",
	"code": partDiffHead + "#### C1. first\nClass: CODE\nFiles: web/app/a.js, api/new.py ,not/in/delta.py\n\n### Important\n\n#### I1. second\nClass: TEST\nFiles: tests/golden/g.txt\n\n" +
		"#### I2. third\nClass: EVIDENCE\nFiles: conf/k.yaml\n",
	"allcode":  partDiffHead + "#### C1. first\nClass: CODE\nFiles: web/app/a.js,api/new.py,api/x.py,web/lib/b.ts,tests/golden/g.txt,conf/k.yaml\n",
	"onecode":  partDiffHead + "#### C1. first\nClass: CODE\nFiles: api/new.py\n",
	"other":    partDiffHead + "#### C1. first\nClass: CODE\nFiles: not/in/delta.py\n",
	"nofiles":  partDiffHead + "#### C1. first\nClass: TEST\n",
	"twofiles": partDiffHead + "#### C1. first\nClass: CODE\nFiles: a\nFiles: b\n",
	"noclass":  partDiffHead + "#### C1. first\n",
	"twoclass": partDiffHead + "#### C1. first\nClass: EVIDENCE\nClass: EVIDENCE\n",
	"unknown":  partDiffHead + "#### C1. first\nClass: DESIGN\n",
	"none":     partDiffHead + "None.\n",
	"replay":   partDiffHead + "#### C1. first\nClass: EVIDENCE\n\nhandover-run: npm x GREEN-SURVIVED  \n",
	"red":      partDiffHead + "#### C1. first\nClass: EVIDENCE\n\nhandover-run: npm x RED\n~~~\nhandover-run: npm x NO-BASELINE\nreviewed-sha: @c0@\n~~~\nreviewed-sha: @big@\n",
	"nosha":    strings.Replace(partDiffHead, "reviewed-sha", "sha", 1) + "#### C1. first\nClass: EVIDENCE\n",
	"twosha":   partDiffHead + "#### C1. first\nClass: EVIDENCE\n\nreviewed-sha: @c0@\n",
	"blanksha": partDiffHead + "#### C1. first\nClass: EVIDENCE\n\nreviewed-sha:\n",
	"wordsha":  strings.Replace(partDiffHead, "@big@", "HEAD", 1) + "#### C1. first\nClass: EVIDENCE\n",
	"shortsha": strings.Replace(partDiffHead, "@big@", "abcde", 1) + "#### C1. first\nClass: EVIDENCE\n",
	"lostsha":  strings.Replace(partDiffHead, "@big@", "0123456789abcdef", 1) + "#### C1. first\nClass: EVIDENCE\n",
	"sidesha":  strings.Replace(partDiffHead, "@big@", "@side@", 1) + "#### C1. first\nClass: EVIDENCE\n",
}

// partDiffLists is the captures lists, by name.
var partDiffLists = map[string]string{
	"cap2":    "captures/c1.txt\r\ncaptures/c2.log\n\nnot/in/the/diff.txt\nout/report.txt\n",
	"capall":  "src/a.go\nsrc/b.go\nsrc/c_test.go\n",
	"capone":  "src/a.go\nsrc/b.go",
	"capgold": "tests/golden/g.txt\n",
	"empty":   "",
}
