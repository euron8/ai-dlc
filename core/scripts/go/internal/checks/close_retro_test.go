package checks

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const (
	closeRetroTestPath = record.OutputName + "/party-mode-transcripts/s7/retro.md"
	closeRetroTestSha  = "abcdef0123456789abcdef0123456789abcdef01"
)

// The attestation asks this unit's own rule, with no stand-in: its forged citation is refused for the commit
// it names alone, its honest retro holds, and the line is printed.
func TestCloseRetroEvidenceUnderAttest(t *testing.T) {
	for _, opts := range [][]basetest.Option{{basetest.In("a/b")}, {basetest.Installed()}} {
		w, c, _ := attestWorld(t, opts...)
		if r := Attest(w, []string{"--sprint", "7"}); r.Exit != 0 || !attestHasLine(c.Stdout()) {
			t.Errorf("attest: %+v\n%s\n%s", r, c.Stdout(), c.Stderr())
		}
	}
}

// closeRetroTestText is a transcript of exactly n characters with the given personas and phases.
func closeRetroTestText(n, personas, phases int) string {
	s := strings.Join(closeRetroPersonas[:personas], "\n") + "\n" + strings.Join(closeRetroPhases[:phases], "\n") + "\n"
	return s + strings.Repeat("\u00e9", n-len([]rune(s)))
}

// closeRetroTestFacts is a retro that passes, at the floor exactly.
func closeRetroTestFacts() closeRetroFacts {
	text := closeRetroTestText(closeRetroMinChars, closeRetroMinPersonas, closeRetroMinPhases)
	return closeRetroFacts{Sprint: "7", Ref: "b", DocPath: "doc", Path: closeRetroTestPath, DocPresent: true, CiteLine: 3,
		CiteSha: "abcdef0", BranchBlob: "b1", CitedBlob: "b1", HeadBlob: "b1", Text: text, Cited: text}
}

func closeRetroTestRules(fs []base.Finding) string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Rule)
	}
	return strings.Join(out, " ")
}

func TestCloseRetroJudge(t *testing.T) {
	text := func(f *closeRetroFacts, s string) { f.Text, f.Cited = s, s }
	cases := []struct {
		name string
		set  func(*closeRetroFacts)
		want string
	}{
		{"exactly at every floor", func(f *closeRetroFacts) {}, ""},
		{"no document", func(f *closeRetroFacts) { f.DocPresent, f.CiteLine, f.CiteSha = false, 0, "" }, "RETRO_DOC_MISSING"},
		{"a document that does not cite", func(f *closeRetroFacts) { f.CiteLine, f.CiteSha = 0, "" }, "CITATION_MISSING"},
		{"a citation with no sha", func(f *closeRetroFacts) { f.CiteSha = "" }, "SHA_MISSING"},
		{"a sha git cannot resolve", func(f *closeRetroFacts) { f.CitedBlob = "" }, "SHA_CHECK"},
		{"not at HEAD", func(f *closeRetroFacts) { f.HeadBlob = "" }, "SHA_CHECK"},
		{"another blob at HEAD", func(f *closeRetroFacts) { f.HeadBlob = "b2" }, "SHA_MISMATCH"},
		{"another blob on the branch", func(f *closeRetroFacts) { f.BranchBlob = "b2" }, "SHA_MISMATCH"},
		{"another text on disk", func(f *closeRetroFacts) { f.Text += "x" }, "SHA_MISMATCH"},
		{"other line ends on disk", func(f *closeRetroFacts) { f.Text = strings.ReplaceAll(f.Text, "\n", "\r\n") }, ""},
		{"not on the branch", func(f *closeRetroFacts) { f.BranchBlob = "" }, "TRANSCRIPT_MISSING"},
		{"absent or empty", func(f *closeRetroFacts) { f.Text = "" }, "TRANSCRIPT_EMPTY"},
		{"empty everywhere", func(f *closeRetroFacts) { text(f, "") }, "TRANSCRIPT_EMPTY"},
		{"one character under", func(f *closeRetroFacts) { text(f, closeRetroTestText(closeRetroMinChars-1, 4, 3)) }, "FLOOR_CHARS"},
		{"one persona under", func(f *closeRetroFacts) { text(f, closeRetroTestText(closeRetroMinChars, 3, 3)) }, "FLOOR_PERSONAS"},
		{"one phase under", func(f *closeRetroFacts) { text(f, closeRetroTestText(closeRetroMinChars, 4, 2)) }, "FLOOR_PHASES"},
		{"every floor under", func(f *closeRetroFacts) { text(f, "x") }, "FLOOR_CHARS FLOOR_PERSONAS FLOOR_PHASES"},
		{"nothing at all", func(f *closeRetroFacts) { *f = closeRetroFacts{} }, "RETRO_DOC_MISSING TRANSCRIPT_MISSING TRANSCRIPT_EMPTY"},
	}
	for _, c := range cases {
		f := closeRetroTestFacts()
		c.set(&f)
		if got := closeRetroTestRules(closeRetroJudge(f, closeRetroMeasure(f.Text))); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestCloseRetroMeasure(t *testing.T) {
	cases := []struct {
		name, text              string
		chars, personas, phases int
	}{
		{"empty", "", 0, 0, 0},
		{"a letter of two bytes, an icon of four", "\u00e9\U0001F3C3", 2, 1, 0},
		{"a letter and a combining mark", "e\u0301", 2, 0, 0},
		{"wide separators are characters", "\u00a0\u3000\t ", 4, 0, 0},
		{"a carriage return with its newline is one", "a\r\nb", 3, 0, 0},
		{"a lone carriage return is one", "a\rb\r\r\n", 5, 0, 0},
		{"the two code point icon", "\U0001F3D7\uFE0F", 2, 1, 0},
		{"the same icon with no selector", "\U0001F3D7", 1, 0, 0},
		{"a persona twice", "Bob (SM): x\nBob (SM): y", 23, 1, 0},
		{"no colon", "Bob (SM)", 8, 0, 0},
		{"another case", "bob (sm):", 9, 0, 0},
		{"a no-break space in the name", "Bob\u00a0(SM):", 9, 0, 0},
		{"an accented letter in the name", "B\u00f3b (SM):", 9, 0, 0},
		{"a wide colon", "Bob (SM)\uff1a", 9, 0, 0},
		{"two labels", "Phase 1, Phase 2.", 17, 0, 2},
		{"a label twice", "Phase 1 Phase 1", 15, 0, 1},
		{"a longer number", "Phase 12", 8, 0, 0},
		{"a longer number, then the label", "Phase 12 Phase 1", 16, 0, 1},
		{"another script's digit after it", "Phase 1\u0662", 8, 0, 0},
		{"a letter after it", "Phase 1b", 8, 0, 1},
		{"a wide space after it", "Phase 1\u3000", 8, 0, 1},
		{"a phase past the set", "Phase 6", 7, 0, 0},
		{"another case of the label", "phase 1", 7, 0, 0},
		{"a tab in the label", "Phase\t1", 7, 0, 0},
		{"a no-break space in the label", "Phase\u00a01", 7, 0, 0},
		{"a wide digit in the label", "Phase \uff11", 7, 0, 0},
	}
	for _, c := range cases {
		s := closeRetroMeasure(c.text)
		if s.Chars != c.chars || len(s.Personas) != c.personas || len(s.Phases) != c.phases {
			t.Errorf("%s: %d characters, %q, %q", c.name, s.Chars, s.Personas, s.Phases)
		}
	}
}

func TestCloseRetroCitation(t *testing.T) {
	const p = closeRetroTestPath
	cases := []struct {
		name, doc string
		line      int
		sha       string
	}{
		{"none", "a\nb\n", 0, ""},
		{"another sprint", strings.Replace(p, "s7", "s77", 1) + "@abcdef0", 0, ""},
		{"seven digits", "x\n" + p + "@abcdef0\n", 2, "abcdef0"},
		{"six digits", p + "@abcdef", 1, ""},
		{"forty digits", p + "@" + closeRetroTestSha, 1, closeRetroTestSha},
		{"forty-one digits", p + "@" + closeRetroTestSha + "2", 1, ""},
		{"a capital digit", p + "@ABCDEF0", 1, ""},
		{"a letter after it", p + "@abcdef0g", 1, ""},
		{"an accented letter after it", p + "@abcdef0\u00e9", 1, ""},
		{"a wide digit in it", p + "@abcdef\uff10", 1, ""},
		{"a space before the sign", p + " @abcdef0", 1, ""},
		{"a no-break space after the sign", p + "@\u00a0abcdef0", 1, ""},
		{"a wide space after the sha", p + "@abcdef0\u3000", 1, "abcdef0"},
		{"a backquote after the sha", "`" + p + "@abcdef0`", 1, "abcdef0"},
		{"the sha on a later line", p + "\n\n" + p + "@abcdef0", 1, "abcdef0"},
		{"two shas: the first", p + "@abcdef0 " + p + "@1234567\n" + p + "@7654321", 1, "abcdef0"},
		{"a bad one, then a good one", p + "@abcdef " + p + "@1234567", 1, "1234567"},
		{"one that runs on, then a good one", p + "@" + closeRetroTestSha + "2\n" + p + "@abcdef0", 1, ""},
		{"one with a letter after it, then a good one", p + "@abcdef0g " + p + "@1234567", 1, ""},
		{"carriage returns end lines", "a\rb\r\n" + p + "@abcdef0\r\n", 3, "abcdef0"},
		{"a next-line character does not", "a\u0085b\u2028" + p + "@abcdef0", 1, "abcdef0"},
		{"another character for a full stop", strings.Replace(p, "retro.md", "retroxmd", 1) + "@abcdef0", 0, ""},
	}
	for _, c := range cases {
		if line, sha := closeRetroCitation(c.doc, p); line != c.line || sha != c.sha {
			t.Errorf("%s: line %d sha %q, want %d %q", c.name, line, sha, c.line, c.sha)
		}
	}
}

func TestCloseRetroArguments(t *testing.T) {
	for s, want := range map[string]bool{"7": true, "007": true, "310": true, "": false, "0": false, "00": false, "7a": false,
		"-7": false, "+7": false, " 7": false, "7\n": false, "\uff17": false, "\u0667": false, "7\u00a0": false} {
		if closeRetroSprintOK(s) != want {
			t.Errorf("sprint %q: want %v", s, want)
		}
	}
	for b, want := range map[string]string{"b": "b origin/b", "origin/b": "origin/b", "origin": "origin origin/origin", "-b": "", "": "", "b\xff": "", "-": "",
		"b\u00e9": "b\u00e9 origin/b\u00e9"} {
		if got := strings.Join(closeRetroRefs(b), " "); got != want {
			t.Errorf("branch %q: %q, want %q", b, got, want)
		}
	}
}

func TestCloseRetroEntry(t *testing.T) {
	for l, want := range map[string]string{
		"100644 blob b1\tp\n": "b1", "100755 blob b1\tp\n": "b1", "": "", "120000 blob b1\tp\n": "", "040000 tree b1\tp\n": "",
		"160000 commit b1\tp\n": "", "100644 blob b1\tp2\n": "", "100644 blob b1 p\n": "",
	} {
		if got := closeRetroEntry(l, "p"); got != want {
			t.Errorf("%q: %q, want %q", l, got, want)
		}
	}
}

// closeRetroTestGit runs git in the World's root and answers its output.
func closeRetroTestGit(t *testing.T, w base.World, args ...string) string {
	t.Helper()
	o := closeGit(w, w.Root, append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
	if o.Err != nil || o.Exit != 0 {
		t.Fatalf("git %v: %v %d %s", args, o.Err, o.Exit, o.Stderr)
	}
	return strings.TrimRight(string(o.Stdout), "\n")
}

func closeRetroTestWrite(t *testing.T, dir, rel, text string) {
	t.Helper()
	p := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

const closeRetroTestBranch = "ai-dlc/retro/sprint-7"

// closeRetroTestWorld is a finished retro on its branch: the transcript committed, then the document citing it.
func closeRetroTestWorld(t *testing.T, opts ...basetest.Option) (base.World, *basetest.Control) {
	t.Helper()
	w, c := basetest.World(t, opts...)
	closeRetroTestLay(t, w, "main")
	return w, c
}

// closeRetroTestWorldToChange is closeRetroTestWorld for a test that then changes the repository with git itself.
func closeRetroTestWorldToChange(t *testing.T, why basetest.WhyChange, opts ...basetest.Option) (base.World, *basetest.Control) {
	t.Helper()
	w, c := basetest.WorldToChange(t, why, opts...)
	closeRetroTestLay(t, w, "main")
	return w, c
}

// closeRetroTestLay puts the retro into w, with a trunk of that name.
func closeRetroTestLay(t *testing.T, w base.World, trunk string) {
	t.Helper()
	closeSeeded(t, w, "retro beside "+trunk, nil, func(w base.World, _ []string) []string {
		closeRetroTestGit(t, w, "commit", "-q", "--allow-empty", "-m", "start")
		closeRetroTestGit(t, w, "checkout", "-q", "-b", closeRetroTestBranch)
		closeRetroTestCommit(t, w, closeRetroTestText(closeRetroMinChars, closeRetroMinPersonas, closeRetroMinPhases))
		if trunk != "main" {
			closeRetroTestGit(t, w, "branch", "-m", "main", trunk)
		}
		return nil
	})
}

// closeRetroTestCommit commits a transcript and then a document that cites that commit.
func closeRetroTestCommit(t *testing.T, w base.World, text string) {
	t.Helper()
	closeRetroTestWrite(t, w.Root, "core/schemas/provenance-block.json", attestSchema(t))
	closeRetroTestWrite(t, w.Root, closeRetroTestPath, text)
	closeRetroTestGit(t, w, "add", "-f", closeRetroTestPath)
	closeRetroTestGit(t, w, "commit", "-q", "-m", "transcript")
	sha := closeHead(t, w.Root)
	closeRetroTestWrite(t, w.Root, closeRetroDocName("7"), "# Retro\n\ntranscript_path: "+closeRetroTestPath+"@"+sha+"\n")
	closeRetroTestGit(t, w, "add", "-f", closeRetroDocName("7"))
	closeRetroTestGit(t, w, "commit", "-q", "-m", "document")
}

func closeRetroTestRun(t *testing.T, w base.World, c *basetest.Control, branch string, exit int, rules, stdout string) base.Result {
	t.Helper()
	res := CloseRetroEvidence(w, []string{branch, "7"})
	if res.Exit != exit || res.Status != "" || closeRetroTestRules(res.Findings) != rules || !strings.Contains(c.Stdout(), stdout) {
		t.Fatalf("%s: exit %d %q, want %d %q\n%+v\n%s%s", branch, res.Exit, closeRetroTestRules(res.Findings), exit, rules, res.Findings, c.Stdout(), c.Stderr())
	}
	return res
}

func TestCloseRetroEvidencePasses(t *testing.T) {
	basetest.Beside(t)
	const pass = "VALIDATE-RETRO-EVIDENCE: PASS\n"
	t.Run("on a branch, at the floor", func(t *testing.T) {
		w, c := closeRetroTestWorld(t)
		closeRetroTestRun(t, w, c, closeRetroTestBranch, 0, "", pass)
		if base := closeRetroTestGit(t, w, "rev-parse", "main"); !strings.Contains(c.Stdout(), "merge-base: "+base[:12]+"\n") {
			t.Errorf("no merge base %s in\n%s", base, c.Stdout())
		}
	})
	t.Run("installed, from a subdirectory that holds files of the same names", func(t *testing.T) {
		w, c := closeRetroTestWorld(t, basetest.Installed(), basetest.In("sub"))
		closeRetroTestWrite(t, w.Cwd, closeRetroTestPath, "")
		closeRetroTestWrite(t, w.Cwd, closeRetroDocName("7"), "")
		closeRetroTestRun(t, w, c, closeRetroTestBranch, 0, "", pass)
	})
	t.Run("under another trunk name", func(t *testing.T) {
		w, c := basetest.World(t)
		closeRetroTestLay(t, w, "trunk")
		c.SetEnv("AI_DLC_TRUNK", "trunk")
		closeRetroTestRun(t, w, c, closeRetroTestBranch, 0, "", "merge-base: "+closeRetroTestGit(t, w, "rev-parse", "trunk")[:12]+"\n")
	})
	t.Run("with no trunk to name a merge base", func(t *testing.T) {
		w, c := basetest.World(t)
		closeRetroTestLay(t, w, "trunk")
		closeRetroTestRun(t, w, c, closeRetroTestBranch, 0, "", "merge-base: (missing)\n")
	})
}

// closeRetroTestPush leaves the branch on a bare remote alone, with HEAD detached where it was.
func closeRetroTestPush(t *testing.T, w base.World) {
	t.Helper()
	bare := filepath.Join(t.TempDir(), "remote.git")
	basetest.EmptyBareAtToChange(t, w, bare, basetest.OnlyThisTest)
	closeRetroTestGit(t, w, "remote", "add", "origin", bare)
	closeRetroTestGit(t, w, "push", "-q", "origin", closeRetroTestBranch)
	closeRetroTestGit(t, w, "fetch", "-q", "origin")
	closeRetroTestGit(t, w, "checkout", "-q", "--detach")
	closeRetroTestGit(t, w, "branch", "-q", "-D", closeRetroTestBranch)
}

func TestCloseRetroEvidencePushedBranchOnly(t *testing.T) {
	basetest.Beside(t)
	w, c := closeRetroTestWorldToChange(t, basetest.OnlyThisTest)
	closeRetroTestPush(t, w)
	for _, b := range []string{closeRetroTestBranch, "origin/" + closeRetroTestBranch} {
		closeRetroTestRun(t, w, c, b, 0, "", "Sprint 7 / origin/"+closeRetroTestBranch+"\n")
	}
	closeRetroTestRun(t, w, c, "ai-dlc/retro/sprint-8", 1, "BRANCH_MISSING", "VALIDATE-RETRO-EVIDENCE: FAIL\n")
}

func TestCloseRetroEvidenceFinds(t *testing.T) {
	basetest.Beside(t)
	full := closeRetroTestText(closeRetroMinChars, closeRetroMinPersonas, closeRetroMinPhases)
	remove := func(t *testing.T, w base.World, rel string) {
		if err := os.Remove(filepath.Join(w.Root, rel)); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		name, branch string
		set          func(t *testing.T, w base.World)
		want         string
		commits      bool // set changes the repository with git
	}{
		{"no document", "", func(t *testing.T, w base.World) { remove(t, w, closeRetroDocName("7")) }, "RETRO_DOC_MISSING", false},
		{"an empty document", "", func(t *testing.T, w base.World) { closeRetroTestWrite(t, w.Root, closeRetroDocName("7"), "") }, "CITATION_MISSING", false},
		{"no sha", "", func(t *testing.T, w base.World) {
			closeRetroTestWrite(t, w.Root, closeRetroDocName("7"), closeRetroTestPath)
		}, "SHA_MISSING", false},
		{"a sha of no commit", "", func(t *testing.T, w base.World) {
			closeRetroTestWrite(t, w.Root, closeRetroDocName("7"), closeRetroTestPath+"@"+closeRetroTestSha)
		}, "SHA_CHECK", false},
		{"a commit without the transcript", "", func(t *testing.T, w base.World) {
			closeRetroTestWrite(t, w.Root, closeRetroDocName("7"), closeRetroTestPath+"@"+closeRetroTestGit(t, w, "rev-parse", "main"))
		}, "SHA_CHECK", false},
		{"HEAD without the transcript", "", func(t *testing.T, w base.World) {
			closeRetroTestGit(t, w, "symbolic-ref", "HEAD", "refs/heads/main")
		}, "SHA_CHECK", true},
		{"a branch without the transcript", "main", func(t *testing.T, w base.World) {}, "TRANSCRIPT_MISSING", false},
		{"no transcript on disk", "", func(t *testing.T, w base.World) { remove(t, w, closeRetroTestPath) }, "TRANSCRIPT_EMPTY", false},
		{"an empty transcript, committed and cited", "", func(t *testing.T, w base.World) { closeRetroTestCommit(t, w, "") }, "TRANSCRIPT_EMPTY", true},
		{"edited on disk", "", func(t *testing.T, w base.World) { closeRetroTestWrite(t, w.Root, closeRetroTestPath, full+"x") }, "SHA_MISMATCH", false},
		{"edited and committed", "", func(t *testing.T, w base.World) {
			closeRetroTestWrite(t, w.Root, closeRetroTestPath, full+"x")
			closeRetroTestGit(t, w, "commit", "-q", "-am", "edit")
		}, "SHA_MISMATCH", true},
		{"edited on the branch, HEAD elsewhere", "", func(t *testing.T, w base.World) {
			closeRetroTestWrite(t, w.Root, closeRetroTestPath, full+"x")
			closeRetroTestGit(t, w, "commit", "-q", "-am", "edit")
			closeRetroTestGit(t, w, "checkout", "-q", "--detach", "HEAD^")
		}, "SHA_MISMATCH", true},
		{"a short transcript, committed and cited", "", func(t *testing.T, w base.World) { closeRetroTestCommit(t, w, "Phase 1") },
			"FLOOR_CHARS FLOOR_PERSONAS FLOOR_PHASES", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var w base.World
			var ctl *basetest.Control
			if c.commits {
				w, ctl = closeRetroTestWorldToChange(t, basetest.OnlyThisTest)
			} else {
				w, ctl = closeRetroTestWorld(t)
			}
			c.set(t, w)
			if c.branch == "" {
				c.branch = closeRetroTestBranch
			}
			closeRetroTestRun(t, w, ctl, c.branch, 1, c.want, "VALIDATE-RETRO-EVIDENCE: FAIL\n")
		})
	}
}

func TestCloseRetroEvidenceCannotRun(t *testing.T) {
	basetest.Beside(t)
	w, c := closeRetroTestWorld(t)
	for _, args := range [][]string{nil, {closeRetroTestBranch}, {closeRetroTestBranch, "7", "8"}, {closeRetroTestBranch, "seven"}, {closeRetroTestBranch, "0"}} {
		if res := CloseRetroEvidence(w, args); res.Exit != 2 || !strings.HasSuffix(c.Stderr(), "usage: "+CloseRetroEvidenceVerb+" <branch> <sprint>\n") {
			t.Errorf("%q: exit %d, %s", args, res.Exit, c.Stderr())
		}
	}
	replace := map[string]func(t *testing.T, p string){
		"not UTF-8": func(t *testing.T, p string) {
			if err := os.WriteFile(p, []byte("a\xffb"), 0o644); err != nil {
				t.Fatal(err)
			}
		},
		"a directory": func(t *testing.T, p string) {
			if err := os.Mkdir(p, 0o755); err != nil {
				t.Fatal(err)
			}
		},
		"a fifo": func(t *testing.T, p string) {
			if out, err := exec.Command("mkfifo", p).CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
		},
	}
	for name, put := range replace {
		for _, rel := range []string{closeRetroDocName("7"), closeRetroTestPath} {
			t.Run(name+" at "+filepath.Dir(rel), func(t *testing.T) {
				w, c := closeRetroTestWorld(t)
				if err := os.Remove(filepath.Join(w.Root, rel)); err != nil {
					t.Fatal(err)
				}
				put(t, filepath.Join(w.Root, rel))
				closeRetroTestRun(t, w, c, closeRetroTestBranch, 2, "", "")
				if !strings.Contains(c.Stderr(), rel+" cannot be read") {
					t.Errorf("stderr: %s", c.Stderr())
				}
			})
		}
	}
	t.Run("a root that is no repository", func(t *testing.T) {
		w, c := basetest.World(t)
		w.Root = t.TempDir()
		closeRetroTestRun(t, w, c, closeRetroTestBranch, 2, "", "")
	})
	t.Run("a git that cannot be started", func(t *testing.T) {
		w, c := closeRetroTestWorld(t)
		run := w.Run
		w.Run = func(cmd base.Cmd) base.Out {
			if cmd.Argv[1] == "ls-tree" {
				cmd.Argv = []string{"no-such-program-here"}
			}
			return run(cmd)
		}
		closeRetroTestRun(t, w, c, closeRetroTestBranch, 2, "", "")
	})
}

// A party-mode block beside prose that cites the right transcript: the block has to cite it too.
func TestCloseRetroEvidenceBlock(t *testing.T) {
	basetest.Beside(t)
	w, c := closeRetroTestWorld(t)
	at := filepath.Join(w.Root, closeRetroDocName("7"))
	prose, err := os.ReadFile(at)
	if err != nil {
		t.Fatal(err)
	}
	cited := closeRetroTestGit(t, w, "log", "-1", "--format=%H", "--", closeRetroTestPath)
	later := closeRetroTestGit(t, w, "rev-parse", "HEAD") // holds the same transcript
	first := closeRetroTestGit(t, w, "rev-parse", "main") // holds none
	party := func(citation string) string {
		return "\n" + spawnBlock("skill: bmad-party-mode", "transcript_path: "+citation+"  # where it is")
	}
	good := closeRetroTestPath + "@" + cited
	short := strings.Replace(string(prose), cited, cited[:12], 1)
	for _, x := range []struct{ name, text, want string }{
		{"the same citation", party(good), ""},
		{"a shorter sha", party(good[:len(good)-30]), ""},
		{"written from ./", party("./" + good), ""},
		{"short prose, the whole sha in the block", party(good), ""},
		{"short prose, a longer sha of no commit", party(closeRetroTestPath + "@" + cited[:12] + strings.Repeat("0", 28)), "BLOCK_CITATION"},
		{"another commit that holds the transcript", party(closeRetroTestPath + "@" + later), ""},
		{"another file at a sha that is one", party("x.md@" + cited), "BLOCK_CITATION"},
		{"another sprint's transcript", party(strings.Replace(good, "s7", "s6", 1)), "BLOCK_CITATION"},
		{"a file whose name ends like it", party("old/" + good), "BLOCK_CITATION"},
		{"a commit without the transcript", party(closeRetroTestPath + "@" + first), "BLOCK_CITATION"},
		{"a sha of no commit", party(closeRetroTestPath + "@" + closeRetroTestSha), "BLOCK_CITATION"},
		{"no sha", party(closeRetroTestPath), "BLOCK_CITATION"},
		{"the second block alone is wrong", party(good) + party("x.md@"+cited), "BLOCK_CITATION"},
		{"a block of another skill", strings.Replace(party("x.md@"+cited), "bmad-party-mode", "bmad-prd", 1), ""},
		{"a block that names no transcript", "\n" + spawnBlock("skill: bmad-party-mode"), ""},
		{"a block that cannot be read", strings.Replace(party("x.md@"+cited), "skill:", "no field\nskill:", 1), ""},
	} {
		text := string(prose)
		if strings.HasPrefix(x.name, "short prose") {
			text = short
		}
		closeRetroTestWrite(t, w.Root, closeRetroDocName("7"), text+x.text)
		res := CloseRetroEvidence(w, []string{closeRetroTestBranch, "7"})
		if want := map[bool]int{true: 0, false: 1}[x.want == ""]; res.Exit != want || closeRetroTestRules(res.Findings) != x.want {
			t.Errorf("%s: exit %d %+v, want %q\n%s", x.name, res.Exit, res.Findings, x.want, c.Stderr())
		}
	}
	if err := os.Remove(filepath.Join(w.Root, "core/schemas/provenance-block.json")); err != nil {
		t.Fatal(err)
	}
	if res := CloseRetroEvidence(w, []string{closeRetroTestBranch, "7"}); res.Exit != 2 || !strings.Contains(c.Stderr(), "provenance-block.json not found") {
		t.Errorf("no schema: exit %d, %s", res.Exit, c.Stderr())
	}
}
