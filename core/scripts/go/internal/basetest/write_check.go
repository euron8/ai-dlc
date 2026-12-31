package basetest

import (
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"ai-dlc/internal/base"
)

// A test that changes a repository with git says why: it takes its World from WorldToChange or CopyToChange, or a second repository from
// EmptyAtToChange, EmptyBareAtToChange or MadeByGit (docs/go-unit-standards.md 5.10, degree 4). In the packages below the World's Run refuses a
// git write that a test starts over a World for which no word was said. What the program under test writes needs no word.
//
// Not seen: a start that passes no World, one over a World whose Run the test has put another in place of, git inside a shell's text, a branch that did not run, a file written into .git by hand, a write in
// a test's function that the program calls, one that a test hands to a function of the program that passOn does not name, and a second repository under a World whose word was said for another. A word said in a shared
// helper holds for all its callers: whether each needs it is for the reader to see, with the list below.
//
// With base.ListMakersEnv set nothing is refused, and its file gets these lines too: "writes", package directory, test, command and stack of each
// git write with no word, in every package; and "unused", package directory and test of each World that took a word and in which no write of the
// test's was seen. One made while a verb runs is not seen, so such a word can be right all the same.

// wordsHeldIn is every package that has tests, but for those below internal/update: they run the tests of internal/update, so its entry
// covers their writes. TestWherePackagesAreHeld holds the list to the tree.
var wordsHeldIn = []string{
	"internal/base", "internal/base/lazyre", "internal/basetest", "internal/basetest/routine", "internal/basetest/share", "internal/checks",
	"internal/derive", "internal/extract", "internal/gate", "internal/hooks", "internal/jointest", "internal/prov", "internal/push",
	"internal/record", "internal/release", "internal/round", "internal/seal", "internal/shard", "internal/state", "internal/steer",
	"internal/update",
}

// passOn is the functions of the program that run whatever git words a caller hands them. Tests hand them writes, so they do not make a start
// the program's: below a verb the verb is on the stack too.
var passOn = []string{
	"ai-dlc/internal/checks.closeGit",
	"ai-dlc/internal/round.mergeGitPlain",
	"ai-dlc/internal/shard.partDocGit",
	"ai-dlc/internal/update.selfupGit",
}

// writesItself says whether a git write below this function of the program is the program's own.
func writesItself(function string) bool { return !oneOf(passOn, function) }

// word is whether a test has said why it changes the repository of its World, and whether it has written there. The World's guard and its
// Control share one.
type word struct{ said, used atomic.Bool }

func holdsWords(dir string) bool {
	return slices.ContainsFunc(wordsHeldIn, func(p string) bool { return strings.HasSuffix(dir, "/"+p) })
}

// sayOver marks w as a World whose repository its test changes. The word is found through the World's Stdin, which every copy of a World keeps.
func sayOver(t *testing.T, w base.World) *word {
	t.Helper()
	in, ok := w.Stdin.(stdinReader)
	if !ok {
		t.Fatalf("basetest: this World has another Stdin than basetest gave it, so no word can be said for it: say it first")
	}
	in.c.word.said.Store(true)
	return in.c.word
}

// refuseWrite judges a git write.
func (g guard) refuseWrite(what string) error {
	s := startedBy(g.makers, g.list.kits)
	if s.writer {
		return nil
	}
	g.word.used.Store(true)
	if g.word.said.Load() {
		return nil
	}
	if g.listTo != "" {
		return appendLine(g.listTo, strings.Join([]string{"writes", makersDir, g.test, what, strings.Join(s.names, " ")}, "\t")+"\n")
	}
	if !g.words {
		return nil
	}
	err := fmt.Errorf("%s changes its repository with git (%s: a git command that changes the repository, or one not on the list of reading ones in "+
		"readsOnly) and does not say why: take the World from basetest.WorldToChange or CopyToChange, or the repository from EmptyAtToChange or "+
		"EmptyBareAtToChange; or put the state into a Prepare (docs/go-unit-standards.md 5.10)", g.test, what)
	g.errorf("basetest: %v", err) // never Fatal: this may be another goroutine than the test's
	return err
}

// listUnused is asked when the test ends.
func (g guard) listUnused() {
	if g.listTo != "" && g.word.said.Load() && !g.word.used.Load() {
		if err := appendLine(g.listTo, strings.Join([]string{"unused", makersDir, g.test}, "\t")+"\n"); err != nil {
			g.errorf("basetest: %v", err)
		}
	}
}

// changesRepository is the git command of argv when it is a write, or "": every command is one but those that readsOnly knows.
func changesRepository(argv []string) string {
	words, git := gitWords(argv)
	if !git || len(words) == 0 || readsOnly(words[0], words[1:]) {
		return ""
	}
	return words[0]
}

var alwaysReads = []string{"rev-parse", "cat-file", "ls-tree", "ls-files", "ls-remote", "status", "diff", "diff-tree", "diff-index", "diff-files",
	"merge-base", "log", "rev-list", "show", "for-each-ref", "show-ref", "check-ignore", "check-attr", "check-ref-format", "grep", "blame", "describe",
	"name-rev", "shortlog", "cherry", "count-objects", "version", "help", "var"}

// readsOnly says whether a git command with these arguments changes nothing in the repository. A refresh of the index is no change
// (5.10, degree 3). Not seen: --output of diff, log and show with a path in the repository.
func readsOnly(command string, args []string) bool {
	if slices.Contains(alwaysReads, command) {
		return true
	}
	has := func(options ...string) bool {
		return slices.ContainsFunc(args, func(a string) bool {
			return slices.ContainsFunc(options, func(o string) bool { return a == o || strings.HasPrefix(o, "--") && strings.HasPrefix(a, o+"=") })
		})
	}
	sub := func(names ...string) bool { return len(args) > 0 && slices.Contains(names, args[0]) }
	switch command {
	case "update-index":
		return has("--refresh", "--really-refresh") && onlyOptions(args, "-q", "--refresh", "--really-refresh", "--unmerged", "--ignore-missing", "--ignore-submodules")
	case "hash-object":
		return !has("-w")
	case "merge-file":
		return has("-p", "--stdout")
	case "format-patch":
		return has("--stdout")
	case "archive":
		return !has("--output") && !slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, "-o") })
	case "fsck":
		return !has("--lost-found")
	case "apply":
		return has("--check", "--stat", "--numstat") && !has("--apply")
	case "branch", "tag":
		return lists(args)
	case "remote":
		return len(args) == 0 || onlyOptions(args, "-v", "--verbose") || sub("show", "get-url")
	case "stash":
		return sub("list", "show")
	case "notes":
		return len(args) == 0 || sub("list", "show")
	case "worktree", "hook":
		return sub("list")
	case "reflog":
		return len(args) == 0 || sub("show", "list", "exists")
	case "submodule":
		return len(args) == 0 || sub("status", "summary")
	case "config":
		return getsConfig(args)
	case "symbolic-ref":
		return !has("-d", "--delete", "-m") && len(places(args)) == 1
	}
	return false
}

func onlyOptions(args []string, options ...string) bool {
	return !slices.ContainsFunc(args, func(a string) bool { return !slices.Contains(options, a) })
}

// places is the arguments that are no options.
func places(args []string) (p []string) {
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			p = append(p, a)
		}
	}
	return p
}

// lists says whether git branch or git tag only lists: each option is one of listing, and a name stands only beside one that takes a pattern or a commit.
func lists(args []string) bool {
	named := false
	for _, a := range args {
		option, _, _ := strings.Cut(a, "=")
		switch option {
		case "-l", "--list", "--contains", "--no-contains", "--merged", "--no-merged", "--points-at":
			named = true
		case "-a", "--all", "-r", "--remotes", "-v", "-vv", "--verbose", "--show-current", "-n", "--sort", "--format", "--column", "--no-column", "--color",
			"--no-color", "--abbrev", "--no-abbrev", "-i", "--ignore-case", "--omit-empty":
		default:
			if strings.HasPrefix(a, "-") {
				return false
			}
		}
	}
	return named || len(places(args)) == 0
}

// getsConfig says whether git config only gets or lists: by an option, by the word get or list, or by one name with no value.
func getsConfig(args []string) bool {
	var names []string
	for i := 0; i < len(args); i++ {
		option, _, joined := strings.Cut(args[i], "=")
		switch option {
		case "--get", "--get-all", "--get-regexp", "--get-urlmatch", "--get-color", "--get-colorbool", "--list", "-l":
			return true
		case "-f", "--file", "--blob", "--type", "--default":
			if !joined {
				i++
			}
		case "--global", "--system", "--local", "--worktree", "-z", "--null", "--name-only", "--show-origin", "--show-scope", "--includes", "--no-includes",
			"--bool", "--int", "--bool-or-int", "--path", "--expiry-date":
		default:
			if strings.HasPrefix(args[i], "-") {
				return false
			}
			names = append(names, args[i])
		}
	}
	return len(names) == 1 && names[0] != "edit" || len(names) > 0 && (names[0] == "get" || names[0] == "list")
}
