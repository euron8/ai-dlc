package release

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/basetest/share"
)

// passLab is a goTestLab whose module lies on the disk, with two packages: a, which rests on dep, and b. When a package ends, its log and its
// starts file say what the test wrote for it. The clock is the real one, for the times of the last change are.
type passLab struct {
	*goTestLab
	logs    map[string]string // by package and kind: "a log"
	reaches string            // what is added to a starts file
	during  func()            // what happens while the tests of a run
	fails   bool
}

const passModule = "core/scripts/go/internal/"

// newPassLab takes the empty repository of basetest.World and adds plain files (standards 5.10, degree 3): each test changes them.
func newPassLab(t *testing.T) *passLab {
	l := &passLab{goTestLab: newGoTestLab(t), logs: map[string]string{}, during: func() {}}
	l.w.Now = time.Now
	l.c.SetEnv(goTestCacheEnv, t.TempDir())
	for name, text := range map[string]string{
		"core/scripts/go/go.mod":    "module ai-dlc\n",
		passModule + "a/a.go":       "package a\n",
		passModule + "a/a_test.go":  "package a // test\n",
		passModule + "a/embed.txt":  "embedded\n",
		passModule + "dep/dep.go":   "package dep\n",
		passModule + "b/b.go":       "package b\n",
		passModule + "none/none.go": "package none\n",
		"docs/read.md":              "read\n",
		"docs/sized.md":             "sized\n",
		"docs/list/one":             "1\n",
		"docs/stood/one":            "1\n",
		"docs/unread":               "u\n",
		"docs/far/target":           "t\n",
	} {
		l.put(name, text)
	}
	l.logs["ai-dlc/internal/a log"] = "# test log\ngetenv PATH\nopen ../../../../../docs/read.md\nstat ../../../../../docs/read.md\nstat ../../../../../docs/sized.md\nopen " + l.w.Root +
		"/docs/list\nstat ../../../../../docs/stood\nopen ../../../../../docs/none/deeper\nopen /etc/hosts\nstat ../../../../..\n" +
		"stat ../../../../../.git/HEAD\nopen ../../../../..\nchdir " + l.w.Root + "/docs\nstat far\nstat late\n"
	l.logs["ai-dlc/internal/b log"] = "# test log\n"
	l.deps = l.listed
	l.leave = func(pkg string, c base.Cmd) {
		if pkg == "ai-dlc/internal/a" {
			l.during()
		}
		for _, a := range c.Argv {
			if at, is := strings.CutPrefix(a, "-test.testlogfile="); is {
				for _, kind := range goTestLogs {
					if text, said := l.logs[pkg+" "+kind]; said {
						l.do(os.WriteFile(at+strings.TrimPrefix(kind, "log"), []byte(text), 0o644))
					}
				}
			}
		}
		for _, kv := range c.Env {
			if at, is := strings.CutPrefix(kv, base.StartsFileEnv+"="); is {
				l.do(l.w.FS.Append(at, []byte("."+l.reaches), 0o644))
			}
		}
	}
	l.step = func(int) {
		for _, p := range []string{"a", "b", "none", "jointest", "update", "update/half"} {
			l.end("ai-dlc/internal/"+p, map[bool]int{true: 1}[l.fails])
		}
	}
	return l
}

func (l *passLab) at(name string) string { return l.w.Root + "/" + name }

func (l *passLab) do(err error) {
	l.Helper()
	if err != nil {
		l.Error(err)
	}
}

func (l *passLab) put(name, text string) {
	l.Helper()
	l.do(os.MkdirAll(filepath.Dir(l.at(name)), 0o755))
	l.do(os.WriteFile(l.at(name), []byte(text), 0o644))
}

// listed is what go list -deps -test -json says of the files that are there: every package rests on dep, and the test of one has an entry of its own.
func (l *passLab) listed() base.Out {
	var out []byte
	for _, dir := range []string{"a", "b", "dep", "none", "jointest", "update", "update/half", "basetest/share"} {
		at := l.at(passModule + dir)
		names, err := os.ReadDir(at)
		if err != nil {
			continue
		}
		p := map[string]any{"ImportPath": "ai-dlc/internal/" + dir, "Dir": at, "Module": map[string]bool{"Main": true}}
		var files, embedded []string
		for _, n := range names {
			if strings.HasSuffix(n.Name(), ".go") {
				files = append(files, n.Name())
			} else if !n.IsDir() {
				embedded = append(embedded, n.Name())
			}
		}
		p["GoFiles"], p["EmbedFiles"] = files, embedded
		deps := []string{"ai-dlc/internal/dep", "fmt"}
		if dir == "dep" {
			deps = nil
		}
		if dir == "update/half" {
			p["TestImports"] = []string{goPassShare}
		}
		p["Deps"] = deps
		text, _ := json.Marshal(p)
		out = append(out, text...)
		if dir != "none" && dir != "dep" {
			text, _ = json.Marshal(map[string]any{"ImportPath": "ai-dlc/internal/" + dir + ".test", "Dir": at, "Module": map[string]bool{"Main": true},
				"GoFiles": []string{"/a/build/cache-d"}, "Deps": append(deps, "ai-dlc/internal/"+dir)})
			out = append(out, text...)
		}
	}
	return base.Out{Stdout: append(out, `{"ImportPath":"fmt","Dir":"/go/src/fmt","GoFiles":["print.go"]}`...)}
}

// tests runs the verb, and gives the packages that ran, each by the last word of its name, and what the verb said this time.
func (l *passLab) tests(args ...string) (ran []string, said string) {
	l.Helper()
	before, begun := l.c.Stderr(), len(l.begun)
	if len(args) == 0 {
		args = []string{"ai-dlc/internal/a"}
	}
	if got := l.run(args...); got.Exit != map[bool]int{true: 1}[l.fails] {
		l.Fatalf("exit %d: %s", got.Exit, l.c.Stderr())
	}
	for _, pkg := range l.begun[begun:] {
		ran = append(ran, filepath.Base(pkg))
	}
	if left, err := os.ReadDir(l.w.Env(goTestCacheEnv)); err != nil || len(left) != 0 {
		l.Errorf("files that a run left: %v %v", left, err)
	}
	return ran, strings.TrimPrefix(l.c.Stderr(), before)
}

// askedOf is how often the lab was handed a command with these first two words.
func (l *passLab) askedOf(words string) (n int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, a := range l.asked {
		if a == words {
			n++
		}
	}
	return n
}

func (l *passLab) records(pkg string) []os.DirEntry {
	all, err := os.ReadDir(l.w.Root + "/.git/ai-dlc-go-passes/ai-dlc-internal-" + pkg)
	if err != nil && !os.IsNotExist(err) {
		l.Error(err)
	}
	return all
}

// A package that passed does not run again until an input of it is another one. Each row changes one thing after a pass; says is why the
// package runs, and "" where it does not.
func TestPassHoldsUntilAnInputChanges(t *testing.T) {
	t.Parallel()
	env := func(name, value string) func(l *passLab) { return func(l *passLab) { l.c.SetEnv(name, value) } }
	put := func(name, text string) func(l *passLab) { return func(l *passLab) { l.put(name, text) } }
	mode := func(name string, m os.FileMode) func(l *passLab) {
		return func(l *passLab) { l.do(os.Chmod(l.at(name), m)) }
	}
	record := func(change func(p *goPass)) func(l *passLab) {
		return func(l *passLab) {
			at := l.w.Root + "/.git/ai-dlc-go-passes/ai-dlc-internal-a/" + l.records("a")[0].Name()
			text, err := os.ReadFile(at)
			var p goPass
			if err == nil {
				err = json.Unmarshal(text, &p)
			}
			change(&p)
			if text, _ = json.Marshal(p); p.Package == "" {
				text = text[:len(text)/2]
			}
			l.do(err)
			l.do(os.WriteFile(at, text, 0o644))
		}
	}
	for name, c := range map[string]struct {
		change func(l *passLab)
		says   string
	}{
		"nothing": {func(*passLab) {}, ""},

		"a source":                              {put(passModule+"a/a.go", "package a // b\n"), "source " + passModule + "a/a.go changed"},
		"a test's source":                       {put(passModule+"a/a_test.go", "package a // tesT\n"), "source " + passModule + "a/a_test.go changed"},
		"an embedded file":                      {put(passModule+"a/embed.txt", "embeddeD\n"), "source " + passModule + "a/embed.txt changed"},
		"a source it rests on":                  {put(passModule+"dep/dep.go", "package deP\n"), "source " + passModule + "dep/dep.go changed"},
		"a new source":                          {put(passModule+"a/z.go", "package a\n"), "source " + passModule + "a/z.go is new"},
		"a source that is gone":                 {func(l *passLab) { l.do(os.Remove(l.at(passModule + "a/a_test.go"))) }, "source " + passModule + "a/a_test.go is no input any more"},
		"go.mod":                                {put("core/scripts/go/go.mod", "module ai-dlC\n"), "source core/scripts/go/go.mod changed"},
		"go.sum comes":                          {put("core/scripts/go/go.sum", ""), "source core/scripts/go/go.sum changed"},
		"a source of a package it does not use": {put(passModule+"b/b.go", "package B\n"), ""},

		"a file it read":         {put("docs/read.md", "reaD\n"), "open docs/read.md changed"},
		"its mode":               {mode("docs/read.md", 0o755), "open docs/read.md changed"},
		"a file it read is gone": {func(l *passLab) { l.do(os.Remove(l.at("docs/read.md"))) }, "open docs/read.md changed"},
		"it is a directory now":  {func(l *passLab) { l.do(os.Remove(l.at("docs/read.md"))); l.do(os.Mkdir(l.at("docs/read.md"), 0o644)) }, "open docs/read.md changed"},
		"it is a link to the same text now": {func(l *passLab) {
			l.do(os.Rename(l.at("docs/read.md"), l.at("docs/r")))
			l.do(os.Symlink("r", l.at("docs/read.md")))
		}, "open docs/read.md changed"},
		"it is spelled in other letters":     {func(l *passLab) { l.do(os.Rename(l.at("docs/read.md"), l.at("docs/READ.md"))) }, "open docs/read.md changed"},
		"a file it read, written again":      {put("docs/read.md", "read\n"), ""},
		"the size of a file it asked for":    {put("docs/sized.md", "size\n"), "stat docs/sized.md changed"},
		"the mode of a file it asked for":    {mode("docs/sized.md", 0o600), "stat docs/sized.md changed"},
		"other text of the same size there":  {put("docs/sized.md", "sizeD\n"), ""},
		"a new name in a directory it read":  {put("docs/list/two", ""), "open docs/list changed"},
		"a mode in a directory it read":      {mode("docs/list/one", 0o755), "open docs/list changed"},
		"another kind in it":                 {func(l *passLab) { l.do(os.Remove(l.at("docs/list/one"))); l.do(os.Mkdir(l.at("docs/list/one"), 0o644)) }, "open docs/list changed"},
		"other text in it":                   {put("docs/list/one", "one\n"), ""},
		"the mode of a directory":            {mode("docs/stood", 0o700), "stat docs/stood changed"},
		"a new name in one it only asked of": {put("docs/stood/two", ""), ""},
		"what was not there comes":           {put("docs/none/deeper", ""), "open docs/none/deeper changed"},
		"what is above it comes":             {func(l *passLab) { l.do(os.Mkdir(l.at("docs/none"), 0o755)) }, ""},
		"a name asked after the test moved":  {put("docs/late", ""), "stat docs/late changed"},
		"a file that nothing read":           {put("docs/unread", "U\n"), ""},
		"what the repository's git holds":    {put(".git/HEAD", "ref: refs/heads/other\n"), ""},
		"a new name at the top":              {put("new.md", ""), "open . changed"},

		"another go":                              {func(l *passLab) { l.tools["go version"] = "go10" }, "the answer of go version changed"},
		"another git":                             {func(l *passLab) { l.tools["git version"] = "git 2" }, "the answer of git version changed"},
		"another system":                          {func(l *passLab) { l.tools["sw_vers -buildVersion"] = "1B" }, "the answer of sw_vers -buildVersion changed"},
		"another processor":                       {func(l *passLab) { l.tools["uname -m"] = "y" }, "the answer of uname -m changed"},
		"another user":                            {func(l *passLab) { l.tools["id -u"] = "0" }, "the answer of id -u changed"},
		"a tool says nothing":                     {func(l *passLab) { l.tools["uname -m"] = "" }, "every package runs, and no pass is kept: uname -m: exit 0"},
		"go list fails":                           {func(l *passLab) { l.deps = func() base.Out { return base.Out{Exit: 1} } }, "every package runs, and no pass is kept: go list -deps: exit 1"},
		"another build cache":                     {env("GOCACHE", "/another"), ""},
		"another HOME":                            {env("HOME", "/another"), ""},
		"the caller's LANG":                       {env("LANG", "C"), ""},
		"the caller's width":                      {env(goGateWidthEnv, "9"), ""},
		"another TMPDIR":                          {env("TMPDIR", "/another"), ""},
		"a variable of others":                    {env("PWD", "/another"), ""},
		"the caller's flags":                      {env("GOFLAGS", "-race"), ""},
		"the caller's PATH":                       {env("PATH", "/another"), ""},
		"every package asked for by the variable": {env(goTestAllEnv, "1"), "every package is asked for"},
		"another word there":                      {env(goTestAllEnv, "yes"), ""},

		"a record that is cut":               {record(func(p *goPass) { p.Package = "" }), "no pass"},
		"a record of another package":        {record(func(p *goPass) { p.Package = "b" }), "no pass"},
		"a record whose key is not its name": {record(func(p *goPass) { p.Key[0].Is = "x" }), "what keeps the passes changed"},
		"a file that cannot be read":         {mode("docs/read.md", 0), "an input cannot be read: "},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newPassLab(t)
			if ran, said := l.tests(); !slices.Equal(ran, []string{"a"}) || len(l.records("a")) != 1 || !strings.Contains(said, "runs ai-dlc/internal/a: no pass\n") {
				t.Fatalf("the first run: %v, %d record(s): %s", ran, len(l.records("a")), said)
			}
			trees, heads := l.askedOf("git worktree"), l.askedOf("git rev-parse")
			c.change(l)
			ran, said := l.tests()
			// Each run asks for itself which worktrees there are, where the git directory is and what HEAD names: a row may have written .git/HEAD between.
			if trees, heads = l.askedOf("git worktree")-trees, l.askedOf("git rev-parse")-heads; trees < 1 || heads < 2 {
				t.Errorf("the second run started git worktree %d time(s) and git rev-parse %d, want 1 and 2 at least", trees, heads)
			}
			if c.says == "" {
				if len(ran) != 0 || !strings.Contains(said, "does not run ai-dlc/internal/a: it passed on 20") || !strings.Contains(said, " with HEAD at ") || !strings.Contains(said, "0 package(s) passed, 0 failed, 1 did not run") {
					t.Errorf("it ran: %v: %s", ran, said)
				}
			} else if !slices.Equal(ran, []string{"a"}) || !strings.Contains(said, c.says) {
				t.Errorf("ran %v, and it does not say %q: %s", ran, c.says, said)
			}
		})
	}
}

// A run that passed leaves no record when anything it rests on may have changed under it, or is not known whole. Each row is beside "nothing".
func TestPassThatIsNotKept(t *testing.T) {
	t.Parallel()
	again := func(name string) func(l *passLab) { // as it was, but written during the run
		return func(l *passLab) {
			text, err := os.ReadFile(l.at(name))
			l.do(err)
			l.put(name, string(text))
		}
	}
	passing := func(name string) func(l *passLab) { // a name that comes and goes
		return func(l *passLab) { l.put(name, ""); l.do(os.Remove(l.at(name))) }
	}
	log := func(change func(log string) string) func(l *passLab) {
		return func(l *passLab) { l.logs["ai-dlc/internal/a log"] = change(l.logs["ai-dlc/internal/a log"]) }
	}
	// the top of the repository is only asked of: the line of the log that opens it is taken out
	topAsked := log(func(s string) string { return strings.Replace(s, "open ../../../../..\n", "", 1) })
	linked := func(l *passLab) { // the repository is asked for by a link to it, for the whole run
		topAsked(l)
		at := l.TempDir() + "/link"
		l.do(os.Symlink(l.w.Root, at))
		l.w.Root = at
	}
	modeOfTop := func(l *passLab) { // changed, and left so
		st, err := os.Stat(l.w.Root)
		l.do(err)
		l.do(os.Chmod(l.w.Root, st.Mode().Perm()^0o001))
	}
	for name, c := range map[string]struct {
		before, during func(l *passLab)
		args           []string
		says           string
	}{
		"nothing":                           {},
		"a file nothing read":               {during: again("docs/unread")},
		"a flag":                            {args: []string{"-short", "ai-dlc/internal/a"}, says: "a flag of go test is given: every package runs, and no pass is kept"},
		"a file it read is written":         {during: again("docs/read.md"), says: "docs/read.md changed during the run"},
		"a file it asked for is written":    {during: again("docs/sized.md"), says: "docs/sized.md changed during the run"},
		"a source is written":               {during: again(passModule + "dep/dep.go"), says: "internal/dep/dep.go changed during the run"},
		"go.mod is written":                 {during: again("core/scripts/go/go.mod"), says: "go.mod changed during the run"},
		"a source comes and goes":           {during: passing(passModule + "a/z.go"), says: "internal/a changed during the run"},
		"a name in a directory it read":     {during: passing("docs/list/two"), says: "docs/list changed during the run"},
		"what was not there comes and goes": {during: passing("docs/two"), says: "docs changed during the run"},
		"the time of the top is set": {before: topAsked, during: func(l *passLab) {
			at := time.Now().Add(-time.Hour).Truncate(time.Millisecond)
			l.do(os.Chtimes(l.w.Root, at, at))
		}},
		"a file in the top is replaced": {before: func(l *passLab) {
			l.put("CHANGELOG.md", "one\n")
			topAsked(l)
		}, during: func(l *passLab) {
			l.put("CHANGELOG.new", "two\n")
			l.do(os.Rename(l.at("CHANGELOG.new"), l.at("CHANGELOG.md")))
		}},
		"the mode of the top is changed":                   {before: topAsked, during: modeOfTop, says: "changed during the run"},
		"the top is asked for by a link":                   {before: linked},
		"the mode of a top asked for by a link is changed": {before: linked, during: modeOfTop, says: "/link changed during the run"},
		"a name comes and goes below the top":              {during: passing("docs/stood/two"), says: "docs/stood changed during the run"},
		"a look through a link": {before: func(l *passLab) {
			l.do(os.Symlink("far", l.at("docs/way")))
			l.logs["ai-dlc/internal/a log"] += "open " + l.w.Root + "/docs/way/target\n"
		}, says: "is not kept: its tests look through the link docs/way of the repository"},
		"another go at the end":        {during: func(l *passLab) { l.tools["go version"] = "go10" }, says: "the answer of go version changed during the run"},
		"a tool that fails at the end": {during: func(l *passLab) { l.tools["uname -m"] = "" }, says: "is not kept: uname -m"},
		"no log":                       {during: func(l *passLab) { delete(l.logs, "ai-dlc/internal/a log") }, says: "no such file"},
		"a log without its first line": {before: log(func(s string) string { return strings.TrimPrefix(s, "# test log\n") }), says: "the log of its reads is not whole"},
		"a log that is cut":            {before: log(func(s string) string { return s[:len(s)-1] }), says: "the log of its reads is not whole"},
		"a line the log does not have": {before: log(func(s string) string { return s + "link x\n" }), says: `holds the line "link x\n"`},
		"no starts file":               {says: "what it started is not known"},
		"a starts file that is cut":    {before: func(l *passLab) { l.reaches = "!half" }, says: "what it started is not known"},
		"a command that reaches in":    {before: func(l *passLab) { l.reaches = "!a command run in it: sh\n." }, says: "reach into the repository by what they start: a command run in it: sh"},
		"a file that cannot be read":   {before: func(l *passLab) { l.do(os.Chmod(l.at("docs/read.md"), 0)) }, says: "docs/read.md: permission denied"},
		"neither a file nor a directory": {before: func(l *passLab) {
			l.do(os.Remove(l.at("docs/read.md")))
			l.do(syscall.Mkfifo(l.at("docs/read.md"), 0o644))
		}, says: "neither a file nor a directory"},
		"a system that says no time of a change":  {before: func(l *passLab) { l.w.FS = noChangeTime{l.w.FS} }, says: "changed during the run"},
		"a directory in which nothing is told of": {before: func(l *passLab) { l.do(os.Mkdir(l.at("docs/none"), 0)) }, says: "docs/none/deeper: permission denied"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newPassLab(t)
			if c.before != nil {
				c.before(l)
			}
			if c.during != nil {
				l.during = func() { c.during(l) }
			}
			if name == "no starts file" {
				l.leave = l.leaveNoStarts(l.leave)
			}
			ran, said := l.tests(c.args...)
			if kept := len(l.records("a")); !slices.Equal(ran, []string{"a"}) || (kept == 0) != (c.says != "") || kept > 1 || !strings.Contains(said, c.says) {
				t.Errorf("ran %v, %d record(s), and it is to say %q: %s", ran, kept, c.says, said)
			}
			os.Chmod(l.at("docs/none"), 0o755)
		})
	}
	t.Run("a failure", func(t *testing.T) {
		t.Parallel()
		l := newPassLab(t)
		l.fails = true
		if ran, _ := l.tests(); len(ran) != 1 || len(l.records("a")) != 0 {
			t.Errorf("ran %v, %d record(s)", ran, len(l.records("a")))
		}
	})
}

func (l *passLab) leaveNoStarts(leave func(string, base.Cmd)) func(string, base.Cmd) {
	return func(pkg string, c base.Cmd) {
		leave(pkg, c)
		for _, kv := range c.Env {
			if at, is := strings.CutPrefix(kv, base.StartsFileEnv+"="); is {
				l.do(os.Remove(at))
			}
		}
	}
}

// A pass holds in every worktree with the same files, whether .git is a directory there or a file. Both have one common git directory: here
// the records of the second lie where the first has them.
func TestPassHoldsInAnotherCheckout(t *testing.T) {
	t.Parallel()
	one, two := newPassLab(t), newPassLab(t)
	one.do(os.Mkdir(one.at(".git/ai-dlc-go-passes"), 0o755))
	two.do(os.Symlink(one.at(".git/ai-dlc-go-passes"), two.at(".git/ai-dlc-go-passes")))
	if ran, said := one.tests(); len(ran) != 1 || len(one.records("a")) != 1 {
		t.Fatalf("ran %v: %s", ran, said)
	}
	two.do(os.Rename(two.at(".git"), two.at("../held")))
	two.do(os.WriteFile(two.at(".git"), []byte("gitdir: "+two.at("../held")+"\n"), 0o644))
	if ran, said := two.tests(); len(ran) != 0 {
		t.Errorf("ran %v: %s", ran, said)
	}
	two.put("docs/read.md", "other")
	if ran, _ := two.tests(); len(ran) != 1 {
		t.Errorf("with another file: ran %v", ran)
	}
	if ran, _ := one.tests(); len(ran) != 0 || len(one.records("a")) != 2 {
		t.Errorf("both passes hold, each where its files are: ran %v, %d record(s)", ran, len(one.records("a")))
	}
}

// What runs and what does not, of several packages: one that starts programs on the repository always runs, one with no test keeps its pass
// too, and a share of package update rests on update's sources and on what the go test inside it read.
func TestPassesOfManyPackages(t *testing.T) {
	t.Parallel()
	if goTestLogs[1] != goTestLogs[0]+share.Log {
		t.Errorf("the log of an inner run is read from %s", goTestLogs[1])
	}
	l := newPassLab(t)
	const in = "ai-dlc/internal/"
	for _, f := range []string{"jointest/j.go", "update/u.go", "update/half/half_test.go", "basetest/share/s.go"} {
		l.put(passModule+f, "package x\n")
	}
	all := []string{in + "a", in + "none", in + "jointest", in + "update/half"}
	l.logs[in+"jointest log"], l.logs[in+"update/half log"] = "# test log\n", "# test log\n"
	if _, said := l.tests(all...); !strings.Contains(said, "the pass of "+in+"update/half is not kept: ") || !strings.Contains(said, ".log.share: no such file") || len(l.records("update-half")) != 0 {
		t.Errorf("a share with no log of its inner run: %s", said)
	}
	l.logs[in+"update/half log.share"] = "# test log\nopen ../../../../../docs/read.md\n" // from the directory of package update
	if ran, said := l.tests(all...); !slices.Equal(slices.Sorted(slices.Values(ran)), []string{"half", "jointest"}) || !strings.Contains(said, "runs "+in+"jointest: it always runs") {
		t.Errorf("ran %v: %s", ran, said)
	}
	step := func(name, want string, change func(), args ...string) {
		t.Helper()
		change()
		ran, said := l.tests(append(args, all...)...)
		if slices.Sort(ran); strings.Join(ran, " ") != want {
			t.Errorf("%s: ran %v, want %s: %s", name, ran, want, said)
		}
	}
	step("nothing changed", "jointest", func() {})
	step("a source of update", "half jointest", func() { l.put(passModule+"update/u.go", "package u\n") })
	step("what the inner run read, and a too", "a half jointest", func() { l.put("docs/read.md", "other\n") })
	step("every package", "a half jointest none", func() {}, "-all")
	step("their passes hold", "jointest", func() {})
	if len(l.records("jointest")) != 0 {
		t.Error("the pass of jointest is kept")
	}
}

// The reason a package runs is taken from the newest pass of the inputs it has now, not from the newest pass of all: that one may be of
// another tree.
func TestPassReasonIsOfThisTree(t *testing.T) {
	t.Parallel()
	two := func(t *testing.T) *passLab { // a pass of one tree, and a newer one of another
		l := newPassLab(t)
		l.tests()
		l.put(passModule+"a/a.go", "package a // b\n")
		if ran, said := l.tests(); len(ran) != 1 || len(l.records("a")) != 2 {
			t.Fatalf("ran %v, %d record(s): %s", ran, len(l.records("a")), said)
		}
		return l
	}
	t.Run("a pass of these inputs", func(t *testing.T) {
		t.Parallel()
		l := two(t)
		l.put(passModule+"a/a.go", "package a\n")
		l.put("docs/read.md", "other\n")
		if ran, said := l.tests(); len(ran) != 1 || !strings.Contains(said, "runs ai-dlc/internal/a: open docs/read.md changed\n") {
			t.Errorf("ran %v: %s", ran, said)
		}
	})
	t.Run("no pass of these inputs", func(t *testing.T) {
		t.Parallel()
		l := two(t)
		l.put(passModule+"dep/dep.go", "package deP\n") // against the older pass, a/a.go is the first that differs
		if ran, said := l.tests(); len(ran) != 1 || !strings.Contains(said, "runs ai-dlc/internal/a: source "+passModule+"dep/dep.go changed\n") {
			t.Errorf("ran %v: %s", ran, said)
		}
	})
}

// A new pass takes the place of the older ones of the same inputs and the same reads.
func TestPassKeptOnce(t *testing.T) {
	t.Parallel()
	forced := func(t *testing.T, l *passLab) { // the same package again, though its pass holds
		t.Helper()
		l.c.SetEnv(goTestAllEnv, "1")
		if ran, said := l.tests(); len(ran) != 1 {
			t.Fatalf("ran %v: %s", ran, said)
		}
		l.c.SetEnv(goTestAllEnv, "")
	}
	names := func(l *passLab) (all []string) {
		for _, e := range l.records("a") {
			all = append(all, e.Name())
		}
		return all
	}
	t.Run("the same reads", func(t *testing.T) {
		t.Parallel()
		l := newPassLab(t)
		l.tests()
		first := names(l)
		forced(t, l)
		if now := names(l); len(now) != 1 || slices.Equal(now, first) {
			t.Errorf("first %v, now %v", first, now)
		}
		if ran, said := l.tests(); len(ran) != 0 {
			t.Errorf("ran %v: %s", ran, said)
		}
	})
	t.Run("one read differs", func(t *testing.T) {
		t.Parallel()
		l := newPassLab(t)
		l.tests()
		l.put("docs/read.md", "other\n")
		l.tests()
		if now := names(l); len(now) != 2 {
			t.Fatalf("%v", now)
		}
		forced(t, l) // only the pass with these reads goes
		if now := names(l); len(now) != 2 {
			t.Errorf("after one more: %v", now)
		}
	})
	t.Run("a newer one by its name", func(t *testing.T) { // of a session that writes at the same time
		t.Parallel()
		l := newPassLab(t)
		l.tests()
		first := names(l)[0]
		digest, _, _ := strings.Cut(first, "-")
		later := digest + "-9999999999999999999.1"
		dir := l.w.Root + "/.git/ai-dlc-go-passes/ai-dlc-internal-a/"
		l.do(os.Rename(dir+first, dir+later))
		forced(t, l)
		if now := names(l); len(now) != 2 || !slices.Contains(now, later) {
			t.Errorf("%v", now)
		}
	})
}

// A package keeps its newest passes; one that is used again is as good as new.
func TestPassesThatGo(t *testing.T) {
	t.Parallel()
	l := newPassLab(t)
	texts := func(n int) { l.put("docs/read.md", fmt.Sprintf("%d\n", n)) }
	for n := range goPassKept {
		texts(n)
		l.tests()
	}
	texts(0)
	if ran, _ := l.tests(); len(ran) != 0 || len(l.records("a")) != goPassKept {
		t.Fatalf("the first text again: ran %v, %d record(s)", ran, len(l.records("a")))
	}
	texts(-1)
	l.tests()
	for _, c := range [][2]int{{0, 0}, {2, 0}, {1, 1}} { // the one used again stayed, and the oldest went
		texts(c[0])
		if ran, _ := l.tests(); len(ran) != c[1] {
			t.Errorf("text %d: ran %v, want %d", c[0], ran, c[1])
		}
	}
	if n := len(l.records("a")); n != goPassKept {
		t.Errorf("%d record(s)", n)
	}
}

// gateToo stands in for the commands of the gate, over packages a and b.
func (l *passLab) gateToo() {
	run := l.w.Run
	l.w.Run = func(c base.Cmd) base.Out {
		words := strings.Join(c.Argv, " ")
		switch {
		case strings.HasSuffix(words, "go list ./..."):
			return base.Out{Stdout: []byte("ai-dlc/internal/a\nai-dlc/internal/b\n")}
		case strings.HasSuffix(words, "sw_vers -productVersion"):
			return base.Out{Stdout: []byte("27\n")}
		case c.Argv[0] == "iostat":
			time.Sleep(time.Millisecond)
			return base.Out{Stdout: []byte(gateIostat)}
		}
		return run(c)
	}
}

// A pass of one verb holds for the other, under whatever variables each is started: what the tests get is the same but for the places.
func TestPassHoldsAcrossTheVerbs(t *testing.T) {
	t.Parallel()
	const keyed = "GOENV=off GOFLAGS=-trimpath GOPROXY=off GOTOOLCHAIN=local GOWORK=off LANG=en_US.UTF-8 PATH=" + goTestPath
	for name, set := range map[string]map[string]string{
		"the same":       {},
		"GOFLAGS":        {"GOFLAGS": "-race"},
		"PATH":           {"PATH": "/another"},
		"LANG":           {"LANG": "C", "LC_ALL": "C", "LC_CTYPE": "C"},
		"HOME":           {"HOME": "/another/home"},
		"the width":      {goGateWidthEnv: "10"},
		"go's own":       {"GOPROXY": "direct", "GOTOOLCHAIN": "auto", "GOENV": "/x", "GOWORK": "/y"},
		"another's":      {"AI_DLC_PROJECT_ROOT_X": "1", "PWD": "/z"},
		"another TMPDIR": {"TMPDIR": "/tmp/x", "GOCACHE": "/tmp/y"},
	} {
		for _, gateFirst := range []bool{false, true} {
			t.Run(fmt.Sprint(name, ", the gate first: ", gateFirst), func(t *testing.T) {
				t.Parallel()
				l := newPassLab(t)
				l.gateToo()
				both := []func() base.Result{
					func() base.Result { return LeadGoTest(l.w, []string{"ai-dlc/internal/a", "ai-dlc/internal/b"}) },
					func() base.Result { return LeadGoGate(l.w, nil) },
				}
				if gateFirst {
					slices.Reverse(both)
				}
				got := func() string {
					return strings.Join(slices.DeleteFunc(slices.Clone(l.env), func(kv string) bool {
						name, _, _ := strings.Cut(kv, "=")
						return slices.Contains(goTestPlaces, name)
					}), " ")
				}
				if r := both[0](); r.Exit != 0 || r.Values["passed"] != "2" || got() != keyed {
					t.Errorf("the first: %v, with %s: %s", r, got(), l.c.Stderr())
				}
				for name, value := range set {
					l.c.SetEnv(name, value)
				}
				if r := both[1](); r.Exit != 0 || r.Values["unchanged"] != "2" || len(l.begun) != 2 {
					t.Errorf("the second ran: %v: %s", r, l.c.Stderr())
				}
				l.c.SetEnv(goTestAllEnv, "1")
				if r := both[1](); r.Exit != 0 || r.Values["passed"] != "2" || got() != keyed {
					t.Errorf("the second, made to run: %v, with %s", r, got())
				}
			})
		}
	}
}

// Where the tests make their files is no input of a pass: one of a run with a volume in memory holds for a run without, and the other way round.
func TestPassHoldsOnAnotherPlace(t *testing.T) {
	t.Parallel()
	for _, first := range []bool{true, false} {
		l := newPassLab(t)
		run := func(placed bool) (left int) {
			d, err := leadOpen(l.w, GoTestVerb)
			l.do(err)
			r, err := newGoTester(d, 1, nil, false)
			l.do(err)
			if placed {
				r.env = append(r.env, goTestPlaceEnv+"=/a/place") // before the plan, so that only its name keeps it out of the key
			}
			r.plan([]string{"ai-dlc/internal/a"})
			l.do(r.all())
			if got := slices.Contains(l.env, goTestPlaceEnv+"=/a/place"); r.left == 0 && got != placed {
				t.Errorf("the place is handed on: %v, want %v", got, placed)
			}
			return r.left
		}
		if a, b := run(first), run(!first); a != 0 || b != 1 || len(l.records("a")) != 1 {
			t.Errorf("with a place first: %v: %d and %d did not run, %d record(s): %s", first, a, b, len(l.records("a")), l.c.Stderr())
		}
	}
}

// go-test hands on the variable by which the tests write down who makes repositories, and then neither uses nor keeps a pass. The gate does not.
func TestPassAndTheListOfMakers(t *testing.T) {
	t.Parallel()
	for at, want := range map[string]string{"/a/list": "/a/list", "list": ""} {
		l := newPassLab(t)
		l.gateToo()
		if want == "" {
			want = l.w.Cwd + "/" + at
		}
		has := func() bool { return slices.Contains(l.env, base.ListMakersEnv+"="+want) }
		l.tests()
		l.c.SetEnv(base.ListMakersEnv, at)
		if ran, said := l.tests(); len(ran) != 1 || !has() || len(l.records("a")) != 1 || !strings.Contains(said, base.ListMakersEnv+" is set: every package runs, and no pass is kept") {
			t.Errorf("go-test: ran %v, with %v: %s", ran, l.env, said)
		}
		if r := LeadGoGate(l.w, nil); r.Exit != 0 || r.Values["unchanged"] != "1" || r.Values["passed"] != "1" || strings.Contains(strings.Join(l.env, " "), base.ListMakersEnv) {
			t.Errorf("go-gate: %v, with %v: %s", r, l.env, l.c.Stderr())
		}
	}
}

// The gate leaves out what holds too. With nothing to run it passes, and says so without a reading.
func TestGoGateLeavesOutWhatHolds(t *testing.T) {
	t.Parallel()
	l := newPassLab(t)
	l.gateToo()
	gate := func(ran int, passed, unchanged string, says ...string) {
		t.Helper()
		before, begun := l.c.Stderr(), len(l.begun)
		got := LeadGoGate(l.w, nil)
		said := strings.TrimPrefix(l.c.Stderr(), before)
		if got.Exit != 0 || len(l.begun)-begun != ran || got.Values["passed"] != passed || got.Values["unchanged"] != unchanged {
			t.Errorf("exit %d, values %v, %d ran: %s", got.Exit, got.Values, len(l.begun)-begun, said)
		}
		for _, s := range says {
			if strings.Count(said, s) != 1 {
				t.Errorf("it does not say %q once: %s", s, said)
			}
		}
		// The gate has a line of its own, with how many did not run; one in which none ran has read nothing of the box, and the next one can read it.
		text, err := os.ReadFile(l.at(".git/" + goGateFile))
		l.do(err)
		lines := strings.Split(strings.TrimSuffix(string(text), "\n"), "\n")
		var whole goGateWhole
		l.do(json.Unmarshal([]byte(lines[len(lines)-1]), &whole))
		if _, bad := goGateReadings(text); bad != 0 || whole.Gate == "" || whole.Width != goGateWidth || whole.Packages != ran || fmt.Sprint(whole.Skipped) != unchanged || (whole.Load == nil) != (ran == 0) {
			t.Errorf("%d bad line(s); the line of the gate: %s", bad, lines[len(lines)-1])
		}
		if strings.Contains(said, "NaN") || strings.Contains(said, "how many processors") || strings.Contains(said, "the packages took") != (ran > 0) {
			t.Errorf("%d ran, and it says %s", ran, said)
		}
	}
	gate(2, "2", "0", "runs 2 packages of 2: no pass\n", "how long the 2 package(s) take is not known\n")
	gate(0, "0", "2", "0 package(s) passed, 0 failed, 2 did not run for they passed before\n")
	l.put(passModule+"b/b.go", "package c\n")
	gate(1, "1", "1", "runs ai-dlc/internal/b: source "+passModule+"b/b.go changed\n", "the longest ai-dlc/internal/b with ")
	l.c.SetEnv(goTestAllEnv, "1")
	gate(2, "2", "0", "runs 2 packages of 2: every package is asked for\n")
	// A go that is not found is no failed test.
	run := l.w.Run
	l.w.Run = func(c base.Cmd) base.Out {
		if c.Argv[0] == "/usr/bin/env" && slices.Contains(c.Argv, "go") {
			return base.Out{Exit: 127, Stderr: []byte("env: go: No such file\n")}
		}
		return run(c)
	}
	if got := LeadGoGate(l.w, nil); got.Exit != 2 || !strings.Contains(l.c.Stderr(), "go does not start: env: go: No such file") {
		t.Errorf("without go: exit %d, %s", got.Exit, l.c.Stderr())
	}
}

func TestPassSays(t *testing.T) {
	t.Parallel()
	why := map[string]string{"a": "x", "b": "x", "c": "x", "d": "y", "e": "z"}
	for _, c := range []struct {
		queue string
		all   int
		want  string
	}{
		{"a b c d e", 5, "runs 3 packages of 5: x|runs d: y|runs e: z"},
		{"a b c d e", 6, "runs a: x|runs b: x|runs c: x|runs d: y|runs e: z"}, // a half is not more than half
		{"d", 1, "runs d: y"},
		{"", 5, ""},
	} {
		if got := strings.Join(goPassSays(strings.Fields(c.queue), why, c.all), "|"); got != c.want {
			t.Errorf("%s of %d: %s, want %s", c.queue, c.all, got, c.want)
		}
	}
	took := map[string]float64{"a": 1.2, "b": 30, "gone": 99}
	for queue, want := range map[string]string{
		"a b":   "the 2 package(s) to run took 32 s one after another when they last passed, the longest b with 30 s",
		"b c a": "the 3 package(s) to run took 32 s one after another when they last passed, the longest b with 30 s; 1 of them have no such reading",
		"c":     "how long the 1 package(s) take is not known",
	} {
		if got := goPassCost(strings.Fields(queue), took); got != want {
			t.Errorf("%s: %s", queue, got)
		}
	}
}

// What a go test is built from: nothing of the standard library, and nothing at all where go list does not name a part of it.
func TestPassSources(t *testing.T) {
	t.Parallel()
	main := &struct{ Main bool }{true}
	all := map[string]*goPassListed{
		"a":      {ImportPath: "a", Dir: "/m/a", GoFiles: []string{"a.go"}, IgnoredGoFiles: []string{"a_linux.go"}, TestGoFiles: []string{"a_test.go"}, TestEmbedFiles: []string{"a1"}, XTestGoFiles: []string{"ax_test.go"}, XTestEmbedFiles: []string{"a2"}, Deps: []string{"d", "fmt"}, Module: main},
		"a.test": {ImportPath: "a.test", Dir: "/m/a", GoFiles: []string{"/cache/x-d"}, Deps: []string{"a", "d", "e", "fmt"}, Module: main},
		"d":      {ImportPath: "d", Dir: "/m/d", GoFiles: []string{"d.go"}, EmbedFiles: []string{"in/d.txt"}, TestGoFiles: []string{"d_test.go"}, TestEmbedFiles: []string{"d1"}, XTestGoFiles: []string{"dx_test.go"}, XTestEmbedFiles: []string{"d2"}, Module: main},
		"e":      {ImportPath: "e", Dir: "/m/e", GoFiles: []string{"e.go"}, Module: main},
		"fmt":    {ImportPath: "fmt", Dir: "/go/fmt", GoFiles: []string{"print.go"}},
		"far":    {ImportPath: "far", Deps: []string{"other"}, Module: main},
		"other":  {ImportPath: "other", GoFiles: []string{"o.go"}, Module: &struct{ Main bool }{}},
		"lost":   {ImportPath: "lost", Deps: []string{"nowhere"}, Module: main},
		// A share is built from update's tests too, for it runs them.
		goPassUpdate:           {ImportPath: goPassUpdate, Dir: "/m/u", GoFiles: []string{"u.go"}, TestGoFiles: []string{"u_test.go"}, Module: main},
		goPassUpdate + "/half": {ImportPath: goPassUpdate + "/half", Dir: "/m/h", TestGoFiles: []string{"h_test.go"}, TestImports: []string{goPassShare}, Module: main},
	}
	for pkg, want := range map[string]string{
		"a":                    "/m/a/a.go /m/a/a1 /m/a/a2 /m/a/a_linux.go /m/a/a_test.go /m/a/ax_test.go /m/d/d.go /m/d/in/d.txt /m/e/e.go",
		"far":                  "error: other is of another module",
		"lost":                 "error: go list does not name nowhere, on which lost rests",
		"no":                   "error: go list does not name no",
		goPassUpdate + "/half": "/m/h/h_test.go /m/u/u.go /m/u/u_test.go",
	} {
		files, err := goPassSources(all, pkg)
		got := strings.Join(files, " ")
		if err != nil {
			got = "error: " + err.Error()
		}
		if got != want {
			t.Errorf("%s: %s, want %s", pkg, got, want)
		}
	}
}

// untrimmedGoCache leads to the build cache of this run, which every session builds with, by a name that the trim of `release go-test` refuses.
func untrimmedGoCache(t *testing.T) string {
	at, own := t.TempDir()+"/linked", os.Getenv("GOCACHE")
	if own != "" {
		if err := os.Symlink(own, at); err != nil {
			t.Fatal(err)
		}
	}
	return at
}

// A real module, with the real go: what go list, package testing's log and a World's marks look like is theirs to say. It takes a repository
// that git prepared once (standards 5.10, degree 3) and adds plain files.
func TestPassWithTheRealGo(t *testing.T) {
	t.Parallel()
	w, c := basetest.World(t)
	c.SetEnv("HOME", t.TempDir())
	c.SetEnv("GOCACHE", untrimmedGoCache(t))
	c.SetEnv("TMPDIR", t.TempDir())
	c.SetEnv(goTestCacheEnv, t.TempDir())
	c.SetEnv(leadHomeEnv, t.TempDir())
	w.Now, w.Sleep = time.Now, time.Sleep
	put := func(name, text string) {
		t.Helper()
		at := w.Root + "/" + name
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("core/scripts/go/go.mod", "module tiny\n\ngo 1.27\n")
	put("core/scripts/go/one/one.go", "package one\n")
	put("core/scripts/go/one/one_test.go", `package one

import (
	"os"
	"testing"
)

func TestReads(t *testing.T) {
	if _, err := os.ReadFile("../../../../docs/read.md"); err != nil {
		t.Fatal(err)
	}
	if _, set := os.LookupEnv("AI_DLC_FIXTURE_JOBS"); set {
		t.Fatal("a variable of the caller's")
	}
}
`)
	put("docs/read.md", "one\n")
	test := func(want string) {
		t.Helper()
		before := c.Stderr()
		got := LeadGoTest(w, nil)
		if said := strings.TrimPrefix(c.Stderr(), before); got.Exit != 0 || !strings.Contains(said, want) || strings.Contains(said, "is not kept") || !strings.Contains(said, "/linked is no absolute path that ends in /go-build") {
			t.Errorf("exit %d, and it does not say %q: %s%s", got.Exit, want, said, c.Stdout())
		}
	}
	test("runs tiny/one: no pass\n")
	test("does not run tiny/one: it passed on ")
	put("docs/read.md", "two\n")
	test("runs tiny/one: open docs/read.md changed\n")
}

// noChangeTime is a file system that does not say when a file last changed.
type noChangeTime struct{ base.FS }

func (f noChangeTime) Lstat(p string) (base.Info, error) {
	st, err := f.FS.Lstat(p)
	st.ChangeTime = time.Time{}
	return st, err
}

// What a pass rests on beside files: each is in the key, by the text this program was built from and by what the tools say.
func TestPassKey(t *testing.T) {
	t.Parallel()
	l := newPassLab(t)
	l.tests()
	text, err := os.ReadFile(l.at(".git/ai-dlc-go-passes/ai-dlc-internal-a/" + l.records("a")[0].Name()))
	l.do(err)
	p := goPassRecord(text, "ai-dlc/internal/a")
	if p == nil {
		t.Fatalf("no record: %s", text)
	}
	var own []byte
	for _, f := range []string{"gopass.go", "gopass_decide.go", "../base/within.go"} {
		text, err := os.ReadFile(f)
		l.do(err)
		own = append(own, text...)
	}
	zone, err := os.Readlink("/etc/localtime")
	l.do(err)
	want := []goPassInput{{"what keeps the passes", goPassSum(own)}, {"the words of go test", "test -count=1 -p 1 -timeout=0 -json"}, {"the answer of go version", "go9"}, {"the answer of git version", "git 1"},
		{"the answer of sw_vers -buildVersion", "1A"}, {"the answer of uname -m", "x"}, {"the answer of id -u", "501"}, {"link /etc/localtime", zone}, {"the variable GOENV", "off"}, {"the variable GOFLAGS", "-trimpath"},
		{"the variable GOPROXY", "off"}, {"the variable GOTOOLCHAIN", "local"}, {"the variable GOWORK", "off"}, {"the variable LANG", "en_US.UTF-8"}, {"the variable PATH", goTestPath}}
	got := slices.DeleteFunc(slices.Clone(p.Key), func(in goPassInput) bool { return strings.HasPrefix(in.What, "source ") })
	if !slices.Equal(got, want) {
		t.Errorf("the key holds\n%q\nwant\n%q", got, want)
	}
}
