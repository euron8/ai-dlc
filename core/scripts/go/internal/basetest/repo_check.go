package basetest

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"ai-dlc/internal/base"
)

// A test makes no repository with git but by MadeByGit (docs/go-unit-standards.md 5.10). The World's Run judges each start: git init,
// clone, worktree add and submodule add are refused when the test itself starts them. What the program under test starts is its own.
//
// Not seen: git inside a shell's text, a branch that did not run, a start that passes no World (package base reads the source for those), one
// by a test's function that a maker of the program calls, submodule update, which clones, and what a preparation makes: whether a Prepare
// that one test takes is a shape, or that test's own state (degree 4), is for the reader to see.

// makersFile holds what still offends in a package: a line for each top-level test, and "kit <function>" for a function
// that has git make a repository in the first test that asks, whichever that is.
//
// The file that base.ListMakersEnv names gets a line for every offender, those this list excuses too: package
// directory, test, command, "kit" when a listed kit started it, and the functions of this module on the stack, the innermost first. A function that keeps what it
// made for the next test must be listed as a kit: the test named here is only the first that asked.
const makersFile = "testdata/makes_repositories.txt"

type makerList struct {
	tests, kits []string
	err         error
}

// The directory is asked where the test program starts, before a test can change it. The list is read by the first test that has a World:
// package testing logs what is read then, and `release go-test` knows by that log that a changed list makes the package run again.
var (
	makersDir, makersLost = os.Getwd()
	makers                = sync.OnceValue(func() makerList {
		if makersLost != nil {
			return makerList{err: makersLost}
		}
		return readMakers(filepath.Join(makersDir, makersFile))
	})
)

func readMakers(path string) (l makerList) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return l
	}
	l.err = err
	for _, line := range strings.Split(string(b), "\n") {
		if kit, ok := strings.CutPrefix(line, "kit "); ok {
			l.kits = append(l.kits, kit)
		} else if line != "" && !strings.HasPrefix(line, "#") {
			l.tests = append(l.tests, line)
		}
	}
	return l
}

type guard struct {
	list   makerList
	makers []string // the program's
	test   string   // the top-level test: a subtest runs on a goroutine of its own, so the stack does not name it
	listTo string
	errorf func(format string, args ...any)

	words bool // the package holds its tests to a word for each repository they change (write_check.go)
	word  *word
}

func guardOf(t *testing.T) guard { return guardIn(t, makersDir) }

// guardIn is the guard of a test whose package stands in dir.
func guardIn(t *testing.T, dir string) guard {
	test, _, _ := strings.Cut(t.Name(), "/")
	return guard{list: makers(), makers: programMakers, test: test, listTo: os.Getenv(base.ListMakersEnv), errorf: t.Errorf,
		words: holdsWords(dir), word: &word{}}
}

// leave marks a start of MadeByGit. It is taken out before the command starts, and no test can spell it.
var leave = "AI_DLC_MADE_BY_GIT=" + rand.Text()

func (g guard) run(run func(base.Cmd) base.Out) func(base.Cmd) base.Out {
	return func(c base.Cmd) base.Out {
		if i := slices.Index(c.Env, leave); i >= 0 {
			c.Env = slices.Delete(slices.Clone(c.Env), i, i+1)
			return run(c)
		}
		if what := makesRepository(c.Argv); what != "" {
			if err := g.refuse(what); err != nil {
				return base.Out{Exit: -1, Err: err}
			}
		} else if what := changesRepository(c.Argv); what != "" {
			if err := g.refuseWrite(what); err != nil {
				return base.Out{Exit: -1, Err: err}
			}
		}
		return run(c)
	}
}

func (g guard) refuse(what string) error {
	s := startedBy(g.makers, g.list.kits)
	if s.program || g.listTo == "" && (s.kit || g.list.err == nil && slices.Contains(g.list.tests, g.test)) {
		return nil
	}
	err := fmt.Errorf("%s has git make a repository (%s): take a prepared one, or call basetest.MadeByGit with the need "+
		"(docs/go-unit-standards.md 5.10); a function of the program that makes one stands in programMakers", g.test, what)
	if g.list.err != nil {
		err = fmt.Errorf("%s: %w", makersFile, g.list.err)
	} else if g.listTo != "" {
		by := map[bool]string{true: "kit"}[s.kit]
		line := strings.Join([]string{makersDir, g.test, what, by, strings.Join(s.names, " ")}, "\t") + "\n"
		if err = appendLine(g.listTo, line); err == nil {
			return nil
		}
	}
	g.errorf("basetest: %v", err) // never Fatal: this may be another goroutine than the test's
	return err
}

func appendLine(path, line string) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(line)
	return errors.Join(err, f.Close())
}

// makesRepository is the part of a git command that makes a repository or a linked worktree, or "".
func makesRepository(argv []string) string {
	words, _ := gitWords(argv)
	if len(words) == 0 {
		return ""
	}
	switch words[0] {
	case "init", "init-db", "clone":
		return words[0]
	case "worktree", "submodule":
		for _, w := range words[1:] {
			if w == "add" {
				return words[0] + " add"
			}
			if !strings.HasPrefix(w, "-") {
				break
			}
		}
	}
	return ""
}

// MakeRefusal is what a helper of a test that starts git past the World, and takes git's words from its caller, says when
// those words make a repository: such a helper fails its test when the answer is not "". argv is the command from "git" on.
func MakeRefusal(argv []string) string {
	what := makesRepository(argv)
	if what == "" {
		return ""
	}
	return "git " + what + " started past the World: call basetest.MadeByGit (docs/go-unit-standards.md 5.10)"
}

// gitWords is the command and the arguments of a start of git, less git's own options before them.
func gitWords(argv []string) (words []string, git bool) {
	if len(argv) == 0 || filepath.Base(argv[0]) != "git" {
		return nil, false
	}
	words = argv[1:]
	for len(words) > 0 && strings.HasPrefix(words[0], "-") {
		skip := 1
		switch words[0] {
		case "-c", "-C", "--git-dir", "--work-tree", "--namespace", "--config-env", "--super-prefix", "--attr-source":
			skip = min(2, len(words))
		}
		words = words[skip:]
	}
	return words, true
}

// programMakers is every function of the program that has git make a repository, by the name the runtime gives it. A start below one of them is the
// program's, and every other is laid on the test: a test may hand its own words to a function of the program that runs git.
var programMakers = []string{
	"ai-dlc/internal/checks.attestRetroRepo",
	"ai-dlc/internal/checks.(*closeTrunkTree).add",
	"ai-dlc/internal/checks.(*handoffRun).ignored",
	"ai-dlc/internal/release.(*backlogRun).backlogCheckout",
	"ai-dlc/internal/release.(*leadDesk).build",
	"ai-dlc/internal/state.StoryDispatch",
	"ai-dlc/internal/update.(*classifyDiffer).worktree",
	"ai-dlc/internal/update.(*cloneRepo).make",
}

type starter struct {
	program bool     // one of the program's makers is on the stack
	kit     bool     // a listed kit is
	writer  bool     // any function of the program is, but those in passOn
	names   []string // the functions of this module on it, the innermost first: of a test file bare, of the program with their package
}

// oneOf says whether function is one of names, or a closure that one of them made.
func oneOf(names []string, function string) bool {
	return slices.ContainsFunc(names, func(name string) bool { return function == name || strings.HasPrefix(function, name+".") })
}

// startedBy reads the whole stack, by the names of functions: -trimpath changes the names of files.
func startedBy(programs, kits []string) (s starter) {
	pc := make([]uintptr, 64)
	n := runtime.Callers(2, pc)
	for n == len(pc) {
		pc = make([]uintptr, 2*len(pc))
		n = runtime.Callers(2, pc)
	}
	frames := runtime.CallersFrames(pc[:n])
	for {
		f, more := frames.Next()
		slash := strings.LastIndex(f.Function, "/") + 1
		pkg, function, _ := strings.Cut(f.Function[slash:], ".")
		pkg = f.Function[:slash] + pkg
		if strings.HasSuffix(f.File, "_test.go") {
			s.names, s.kit = append(s.names, function), s.kit || oneOf(kits, function)
		} else if strings.HasPrefix(pkg, "ai-dlc/") && pkg != "ai-dlc/internal/base" && pkg != "ai-dlc/internal/basetest" && !strings.HasPrefix(pkg, "ai-dlc/internal/basetest/") {
			s.names, s.program = append(s.names, f.Function), s.program || oneOf(programs, f.Function)
			s.writer = s.writer || writesItself(f.Function)
		}
		if !more {
			return s
		}
	}
}

// foundIn says whether text holds name in letters of any case.
func foundIn(text, name string) bool { return strings.Contains(base.LowerASCII(text), name) }
