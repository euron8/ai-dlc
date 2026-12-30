package gate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const rotateLive1 = "/gate-adjudication/"

func rotateDoc(series, word string) string {
	id, _ := json.Marshal(series)
	return `{"gate_series_id":` + string(id) + `,"verdicts":[{"check_id":"7","verdict":"` + word + `"}]}`
}

// rotatePut writes a live verdict whose stem is name-stamp.
func rotatePut(t *testing.T, w base.World, name, stamp, series, word string) string {
	t.Helper()
	stem := outDir + rotateLive1 + name + "-" + stamp
	put(t, w, stem+".verdict.json", rotateDoc(series, word))
	return stem
}

func rotateArchive(sprint string) string {
	return outDir + "/" + rotateArtifacts + "/" + sprint + rotateLive1
}

// rotateRun runs the verb as the program does, its exit functions included.
func rotateRun(w base.World, args ...string) int {
	return base.RunProgram(w, "ai-dlc", append(strings.Split(RotateVerb, " "), args...))
}

func TestRotateNothing(t *testing.T) {
	w, c := basetest.World(t)
	if exit := rotateRun(w, "--sprint", "s3", "--apply"); exit != 0 || !strings.Contains(c.Stdout(), "nothing to rotate") {
		t.Errorf("no directory: %d %q %q", exit, c.Stdout(), c.Stderr())
	}
	rotatePut(t, w, "p", rotateT1, "p-s4-x", "FAIL")
	before := tree(t, w)
	if exit := rotateRun(w, "--sprint", "s3", "--apply"); exit != 0 || !strings.Contains(c.Stdout(), "nothing to move") || tree(t, w) != before {
		t.Errorf("no verdict of the sprint: %d %q %q", exit, c.Stdout(), c.Stderr())
	}
	if exit := rotateRun(w, "--sprint", "3"); exit != 2 || !strings.Contains(c.Stderr(), "usage: "+RotateVerb) {
		t.Errorf("a wrong sprint: %d %q", exit, c.Stderr())
	}
}

// The live directory that cannot be listed, a file in its place and a link to nowhere are no empty directory.
func TestRotateUnreadableDirectory(t *testing.T) {
	for name, make := range map[string]func(dir string) error{
		"a file":            func(d string) error { return os.WriteFile(d, nil, 0o644) },
		"a link to nowhere": func(d string) error { return os.Symlink("nowhere", d) },
		"not listable":      func(d string) error { return os.Mkdir(d, 0o300) },
	} {
		w, c := basetest.World(t)
		dir := w.Root + "/" + outDir + "/gate-adjudication"
		put(t, w, outDir+"/x", "")
		if err := make(dir); err != nil {
			t.Fatal(err)
		}
		if _, err := os.ReadDir(dir); err == nil {
			t.Skip("this user lists every directory")
		}
		if exit := rotateRun(w, "--sprint", "s3"); exit != 2 {
			t.Errorf("%s: %d %q", name, exit, c.Stdout())
		}
		os.Chmod(dir, 0o755)
	}
}

// A report changes nothing and names what --apply then moves, tracked files and others, and nothing else.
func TestRotateReportThenApply(t *testing.T) {
	w, c := basetest.WorldToChange(t, basetest.OnlyThisTest, basetest.Installed())
	a := rotatePut(t, w, "p", rotateT1, "p-s3-x", "FAIL")
	b := rotatePut(t, w, "q", rotateT2, "q-s3-x", "PASS")
	put(t, w, a+".repair.md", "tracked")
	put(t, w, "x", "")
	git(t, w, w.Root, "add", "-A")
	git(t, w, w.Root, "commit", "-qm", "x")
	put(t, w, b+".authorization.md", "not tracked")
	put(t, w, b+".d/keep", "a directory")
	other := rotatePut(t, w, "r", rotateT3, "r-s30-x", "FAIL")
	put(t, w, other+".repair.md", "r")
	before := tree(t, w)
	if exit := rotateRun(w, "--sprint", "s3"); exit != 0 || tree(t, w) != before {
		t.Fatalf("report: %d %q", exit, c.Stderr())
	}
	var moved []string
	run := w.Run
	w.Run = func(cmd base.Cmd) base.Out {
		if n := len(cmd.Argv); cmd.Argv[n-3] == "--" {
			moved = append(moved, cmd.Argv[0]+" "+filepath.Base(cmd.Argv[n-1]))
		}
		return run(cmd)
	}
	report := c.Stdout()
	if exit := rotateRun(w, "--sprint", "s3", "--apply"); exit != 0 {
		t.Fatalf("apply: %d %q", exit, c.Stderr())
	}
	names := []string{"p-" + rotateT1 + ".verdict.json", "q-" + rotateT2 + ".verdict.json", "p-" + rotateT1 + ".repair.md", "q-" + rotateT2 + ".authorization.md"}
	want := "git " + names[0] + ",git " + names[1] + ",git " + names[2] + ",mv " + names[3]
	if got := strings.Join(moved, ","); got != want {
		t.Errorf("moves %s\nwant  %s", got, want)
	}
	list := "\n  " + strings.Join(names, "\n  ") + "\n"
	if !strings.Contains(report, "2 verdict(s) and 2 sidecar(s) would move") || !strings.Contains(report, list) || strings.Count(c.Stdout(), list) != 2 {
		t.Errorf("said %q", c.Stdout())
	}
	after := strings.NewReplacer(a+".", rotateArchive("s3")+"p-"+rotateT1+".", b+".v", rotateArchive("s3")+"q-"+rotateT2+".v", b+".a", rotateArchive("s3")+"q-"+rotateT2+".a").Replace(before)
	if got := strings.Split(tree(t, w), "\n"); len(got) != strings.Count(after, "\n")+1 {
		t.Errorf("%d files", len(got))
	} else {
		for _, l := range got {
			if !strings.Contains("\n"+after+"\n", "\n"+l+"\n") {
				t.Errorf("not expected: %s", l)
			}
		}
	}
	if s := git(t, w, w.Root, "status", "--porcelain", "-uno"); strings.Count(s, "R  ") != 3 || strings.Contains(s, "D") {
		t.Errorf("git sees %q", s)
	}
	if exit := rotateRun(w, "--sprint", "s3", "--apply"); exit != 0 {
		t.Errorf("again: %d %q", exit, c.Stderr())
	}
}

// Every refusal leaves the tree as it was, and its nearest neighbour goes on.
func TestRotateRefuses(t *testing.T) {
	const live = rotateLive1
	mine := func(t *testing.T, w base.World) { rotatePut(t, w, "p", rotateT3, "p-s3-x", "PASS") }
	for _, c := range []struct {
		name string
		make func(t *testing.T, w base.World)
		args string
		exit int
		says string
	}{
		{"not JSON", func(t *testing.T, w base.World) { mine(t, w); put(t, w, outDir+live+"z.verdict.json", "{") }, "--sprint s3", 1, "not one JSON document"},
		{"empty", func(t *testing.T, w base.World) { put(t, w, outDir+live+"z.verdict.json", "") }, "--sprint s3", 1, "not one JSON document"},
		{"two documents", func(t *testing.T, w base.World) { put(t, w, outDir+live+"z.verdict.json", "{}{}") }, "--sprint s3 --apply", 1, "not one JSON document"},
		{"not UTF-8", func(t *testing.T, w base.World) { put(t, w, outDir+live+"z.verdict.json", rotateDoc("a", "\xff")) }, "--sprint s3", 1, "not one JSON document"},
		{"a NUL", func(t *testing.T, w base.World) { put(t, w, outDir+live+"z.verdict.json", rotateDoc("a\x00b", "PASS")) }, "--sprint s3", 1, "control character"},
		{"a list", func(t *testing.T, w base.World) { put(t, w, outDir+live+"z.verdict.json", "[]") }, "--sprint s3", 1, "not an object"},
		{"a directory", func(t *testing.T, w base.World) { put(t, w, outDir+live+"z.verdict.json/x", "") }, "--sprint s3", 2, "cannot be read"},
		{"a hidden name is no verdict", func(t *testing.T, w base.World) { mine(t, w); put(t, w, outDir+live+".z.verdict.json", "{") }, "--sprint s3", 0, ""},
		{"a link to move", func(t *testing.T, w base.World) {
			mine(t, w)
			os.Symlink("x", w.Root+"/"+outDir+live+"p-"+rotateT3+".repair.md")
		}, "--sprint s3", 1, "are links"},
		{"a link that stays", func(t *testing.T, w base.World) { mine(t, w); os.Symlink("x", w.Root+"/"+outDir+live+"other.md") }, "--sprint s3", 0, ""},
		{"only a failing series", func(t *testing.T, w base.World) { rotatePut(t, w, "a", rotateT1, "story-s3", "FAIL") }, "--sprint s3 --apply", 1, "--sprint s3 --series 'story-s3'\n"},
		{"only a waived series", func(t *testing.T, w base.World) { rotatePut(t, w, "a", rotateT1, "x", "FAIL_WAIVED") }, "--sprint s3 --apply", 1, "NO HINT (..s3)"},
		{"only a series that was retried", func(t *testing.T, w base.World) {
			rotatePut(t, w, "a", rotateT1, "x", "FAIL")
			rotatePut(t, w, "a", rotateT2, "x", "PASS")
		}, "--sprint s3", 0, "WARN -- 2 verdict(s)"},
		{"a stranded verdict with no id", func(t *testing.T, w base.World) { mine(t, w); rotatePut(t, w, "a", rotateT1, "", "FAIL") }, "--sprint s3 --apply", 1, "--legacy-through " + rotateT1 + " --apply\n"},
		{"it passes", func(t *testing.T, w base.World) { mine(t, w); rotatePut(t, w, "a", rotateT1, "", "PASS") }, "--sprint s3", 0, ""},
		{"a stranded series, in the report too", func(t *testing.T, w base.World) { mine(t, w); rotatePut(t, w, "a", rotateT4, "x", "FAIL") }, "--sprint s3", 1, "--sprint s<N> --series 'x' --apply\n"},
		{"two of one stamp", func(t *testing.T, w base.World) {
			rotatePut(t, w, "a", rotateT1, "x", "FAIL")
			rotatePut(t, w, "b", rotateT1, "y", "FAIL")
		}, "--sprint s3 --series x --apply", 1, "'<gate_type>-s<N>-" + rotateT1 + "'"},
		{"a destination that is there", func(t *testing.T, w base.World) {
			mine(t, w)
			put(t, w, rotateArchive("s3")+"p-"+rotateT3+".verdict.json", "old")
		}, "--sprint s3 --apply", 1, "already exist"},
		{"a destination that is a link to nowhere", func(t *testing.T, w base.World) {
			mine(t, w)
			put(t, w, rotateArchive("s3")+"x", "")
			os.Symlink("x9", w.Root+"/"+rotateArchive("s3")+"p-"+rotateT3+".verdict.json")
		}, "--sprint s3 --apply", 1, "already exist"},
		{"an ignored directory", func(t *testing.T, w base.World) { mine(t, w); put(t, w, ".gitignore", rotateArtifacts+"/\n") }, "--sprint s3 --apply", 1, "git-ignored"},
		{"an ignored file", func(t *testing.T, w base.World) { mine(t, w); put(t, w, ".gitignore", "**/s3/**/*.verdict.json\n") }, "--sprint s3 --apply", 1, "git-ignored"},
		{"another is ignored", func(t *testing.T, w base.World) { mine(t, w); put(t, w, ".gitignore", "s4/\n") }, "--sprint s3", 0, ""},
		{"archives that are no directory", func(t *testing.T, w base.World) {
			rotatePut(t, w, "a", rotateT1, "x", "FAIL")
			put(t, w, outDir+"/"+rotateArtifacts, "")
		}, "--sprint s3", 2, "not a directory"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, ctl := basetest.World(t)
			c.make(t, w)
			before := rotateNames(t, w)
			if exit := rotateRun(w, strings.Split(c.args, " ")...); exit != c.exit || !strings.Contains(ctl.Stderr(), c.says) {
				t.Errorf("%d, want %d and %q:\n%s", exit, c.exit, c.says, ctl.Stderr())
			}
			if rotateNames(t, w) != before {
				t.Errorf("the tree changed:\n%s\n%s", before, rotateNames(t, w))
			}
		})
	}
}

// rotateNames is every name under the state directory, links too.
func rotateNames(t *testing.T, w base.World) string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(w.Root+"/"+outDir, func(p string, d os.DirEntry, err error) error {
		out = append(out, p)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(out, "\n")
}

// A git that cannot answer is never "not tracked", "not ignored" or "no repository".
func TestRotateGitFails(t *testing.T) {
	for _, word := range []string{"rev-parse", "ls-files", "check-ignore"} {
		w, c := basetest.World(t)
		rotatePut(t, w, "p", rotateT1, "p-s3-x", "PASS")
		before, run := rotateNames(t, w), w.Run
		w.Run = func(cmd base.Cmd) base.Out {
			if cmd.Argv[1] == word {
				return base.Out{Exit: 128, Stderr: []byte("fatal: broken")}
			}
			return run(cmd)
		}
		if exit := rotateRun(w, "--sprint", "s3", "--apply"); exit != 2 || rotateNames(t, w) != before || !strings.Contains(c.Stderr(), "broken") {
			t.Errorf("%s: %d %q", word, exit, c.Stderr())
		}
	}
	w, c := basetest.World(t)
	rotatePut(t, w, "p", rotateT1, "p-s3-x", "PASS")
	before := rotateNames(t, w)
	os.Remove(w.Root + "/.git/HEAD")
	if exit := rotateRun(w, "--sprint", "s3", "--apply"); exit != 2 || rotateNames(t, w) != before {
		t.Errorf("in a damaged repository: %d %q", exit, c.Stderr())
	}
	os.RemoveAll(w.Root + "/.git")
	if exit := rotateRun(w, "--sprint", "s3", "--apply"); exit != 0 || get(t, w, rotateArchive("s3")+"p-"+rotateT1+".verdict.json") == "" {
		t.Errorf("in no repository: %d %q", exit, c.Stderr())
	}
}

// Names that are patterns to git, or that a shell would cut, are files like any other.
func TestRotateOddNames(t *testing.T) {
	w, c := basetest.WorldToChange(t, basetest.OnlyThisTest)
	for _, n := range []string{"a[b]*", "sp ace", "it's", "é", "t\tb"} {
		rotatePut(t, w, n, rotateT1, "p-s3-x", "PASS")
	}
	rotatePut(t, w, "ab", rotateT1, "other", "PASS") // what the pattern would match
	git(t, w, w.Root, "add", "--", ":(literal)"+outDir+rotateLive1+"ab-"+rotateT1+".verdict.json", ":(literal)"+outDir+rotateLive1+"é-"+rotateT1+".verdict.json")
	if exit := rotateRun(w, "--sprint", "s3", "--apply"); exit != 0 || !strings.Contains(c.Stdout(), "moved 5 verdict(s)") || !strings.Contains(c.Stdout(), `t\tb`) {
		t.Fatalf("%d %q %q", exit, c.Stdout(), c.Stderr())
	}
	if s := git(t, w, w.Root, "-c", "core.quotePath=false", "ls-files"); !strings.Contains(s, "s3"+rotateLive1+"é") || strings.Contains(s, "a[") {
		t.Errorf("the index names %q", s)
	}
}

// The directory a caller names is resolved from where it stands, and the hint names it as the system does.
func TestRotateStateDir(t *testing.T) {
	for i, c := range []struct{ from, given string }{{"sub", "../other dir"}, {"", "other dir"}, {"sub", "/other dir"}, {"", "link/"}} {
		w, ctl := basetest.World(t, basetest.In(c.from))
		put(t, w, "other dir"+rotateLive1+"p-"+rotateT1+".verdict.json", rotateDoc("x", "FAIL"))
		os.Symlink("other dir", w.Root+"/link")
		if strings.HasPrefix(c.given, "/") {
			c.given = w.Root + c.given
		}
		if i > 0 { // the first row is carried through to the hint and the move
			ask := rotateAsk{Sprint: "s3", StateDir: c.given}
			at := w.Root + "/other dir"
			d, there, err := rotateResolve(w, &ask)
			if err != nil || !there || ask.StateDir != at || d.State != at || d.Live != at+strings.TrimSuffix(rotateLive1, "/") ||
				d.Dest != at+"/"+rotateArtifacts+"/s3"+strings.TrimSuffix(rotateLive1, "/") {
				t.Errorf("%+v: %+v, there %v, %v; the caller's word reads %q", c, d, there, err, ask.StateDir)
			}
			continue
		}
		exit := rotateRun(w, "--sprint", "s3", "--state-dir", c.given)
		if want := " --series 'x' --state-dir '" + w.Root + "/other dir'\n"; exit != 1 || !strings.Contains(ctl.Stderr(), want) {
			t.Errorf("%+v: %d %q", c, exit, ctl.Stderr())
		}
		if exit := rotateRun(w, "--sprint", "s3", "--series", "x", "--state-dir", c.given, "--apply"); exit != 0 ||
			get(t, w, "other dir/"+rotateArtifacts+"/s3"+rotateLive1+"p-"+rotateT1+".verdict.json") == "" {
			t.Errorf("%+v: %d %q", c, exit, ctl.Stderr())
		}
	}
}

func TestRotateLinkedWorktree(t *testing.T) {
	w, c, places := rotateLinkedMade.Copy(t)
	stem, linked := rotateMadeStem, places[madeTree]
	x := w
	x.Root, x.Cwd = linked, linked
	if exit := rotateRun(x, "--sprint", "s3", "--apply"); exit != 0 || get(t, w, stem+".verdict.json") == "" || get(t, x, stem+".verdict.json") != "" {
		t.Errorf("%d %q", exit, c.Stderr())
	}
	if s := git(t, w, linked, "status", "--porcelain"); !strings.HasPrefix(s, "R  ") {
		t.Errorf("git sees %q", s)
	}
}

// The printed commands, run in the order printed with --apply, end in a close that passes.
func TestRotateRemediesConverge(t *testing.T) {
	line := regexp.MustCompile(`(?m)^    ` + regexp.QuoteMeta(gateProgram+" "+RotateVerb) + ` (.*)$`)
	for name, make := range map[string]func(t *testing.T, w base.World){
		"no tagged verdict": func(t *testing.T, w base.World) {
			rotatePut(t, w, "a", rotateT3, "a b-"+rotateT3, "FAIL")
			rotatePut(t, w, "b", rotateT1, "it's\té", "FAIL")
			rotatePut(t, w, "c", rotateT2, "", "FAIL")
			rotatePut(t, w, "d", rotateT4, "d", "PASS")
		},
		"stranded below and above": func(t *testing.T, w base.World) {
			rotatePut(t, w, "p", rotateT2, "p-s3-x", "FAIL")
			rotatePut(t, w, "a", rotateT1, "", "FAIL")
			rotatePut(t, w, "b", rotateT3, "b", "FAIL")
			rotatePut(t, w, "c", rotateT4, "", "FAIL")
		},
		"a pass and a fail of one stamp": func(t *testing.T, w base.World) {
			rotatePut(t, w, "a", rotateT1, "x", "PASS")
			rotatePut(t, w, "b", rotateT1, "", "FAIL")
			rotatePut(t, w, "p", rotateT2, "p-s3-x", "PASS")
		},
	} {
		t.Run(name, func(t *testing.T) {
			w, c := basetest.World(t)
			make(t, w)
			if name != "no tagged verdict" { // what is selected and printed never asks git: one row moves with it
				if err := os.RemoveAll(w.Root + "/.git"); err != nil {
					t.Fatal(err)
				}
			}
			said := 0
			run := func(args ...string) (int, []string) {
				exit := rotateRun(w, args...)
				text := c.Stderr()[said:]
				said = len(c.Stderr())
				var cmds []string
				for _, m := range line.FindAllStringSubmatch(text, -1) {
					cmds = append(cmds, m[1])
				}
				return exit, cmds
			}
			var follow func(depth int, args ...string)
			follow = func(depth int, args ...string) {
				for ; depth < 6; depth++ {
					exit, cmds := run(args...)
					if exit == 0 {
						return
					}
					for _, cmd := range cmds {
						cmd = strings.Replace(strings.TrimSuffix(cmd, " --apply"), rotateNoSprint, "s3", 1)
						cut := w.Run(base.Cmd{Argv: []string{"bash", "-c", `printf '%s\0' ` + cmd}})
						if cut.Exit != 0 || len(cut.Stdout) == 0 {
							t.Fatalf("the command does not cut: %s", cmd)
						}
						words := strings.Split(strings.TrimSuffix(string(cut.Stdout), "\x00"), "\x00")
						follow(depth+1, append(words, "--apply")...)
					}
				}
				t.Fatalf("%q is refused still:\n%s", args, c.Stderr())
			}
			follow(0, "--sprint", "s3", "--apply")
			if exit, _ := run("--sprint", "s3", "--apply"); exit != 0 {
				t.Errorf("the close answers %d", exit)
			}
		})
	}
}

// TestRotateABadArchive: the archives choose a hint, so none that is broken stops a rotation.
func TestRotateABadArchive(t *testing.T) {
	for name, c := range map[string]struct {
		make func(t *testing.T, w base.World, at string)
		says string
	}{
		"a dead link": {func(t *testing.T, w base.World, at string) {
			os.MkdirAll(w.Root+"/"+filepath.Dir(at), 0o755)
			os.Symlink("nowhere", w.Root+"/"+at)
		}, "NO HINT (..s3)"},
		"a plain file":     {func(t *testing.T, w base.World, at string) { put(t, w, at, "") }, "NO HINT (..s3)"},
		"no archive in it": {func(t *testing.T, w base.World, at string) { put(t, w, at+strings.TrimSuffix(rotateLive1, "/"), "") }, "NO HINT (..s3)"},
		"unreadable":       {func(t *testing.T, w base.World, at string) { put(t, w, at+rotateLive1+"x", "") }, "NO HINT (the sprint archives cannot be read"},
	} {
		w, ctl := basetest.World(t)
		rotatePut(t, w, "p", rotateT3, "p-s3-x", "PASS")
		rotatePut(t, w, "q", rotateT3, "odd", "PASS")
		c.make(t, w, outDir+"/"+rotateArtifacts+"/s2")
		if name == "unreadable" {
			w.FS = rotateNoListFS{w.FS, "/s2" + strings.TrimSuffix(rotateLive1, "/")}
		}
		// The hint is made before a file moves: one row moves it, the others say what would.
		args, done := []string{"--sprint", "s3"}, "1 verdict(s) and 0 sidecar(s) would move"
		if name == "a dead link" {
			args, done = append(args, "--apply"), "moved 1 verdict(s)"
		}
		res := Rotate(w, args)
		if res.Exit != 0 || !strings.Contains(ctl.Stdout(), done) || !strings.Contains(ctl.Stderr(), c.says) {
			t.Errorf("%s: %+v\n%s%s", name, res, ctl.Stdout(), ctl.Stderr())
		}
	}
}

type rotateNoListFS struct {
	base.FS
	end string
}

func (f rotateNoListFS) ReadDir(p string) ([]string, error) {
	if strings.HasSuffix(p, f.end) {
		return nil, os.ErrPermission
	}
	return f.FS.ReadDir(p)
}
