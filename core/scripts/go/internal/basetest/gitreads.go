package basetest

import (
	"fmt"
	"slices"

	"ai-dlc/internal/base"
)

// Answers is run for one test, with git's reads kept until another git command clears them: the second bounded form of
// docs/go-unit-standards.md 3.6.
//
//   - reads names subcommands that change no answer kept here. Their answers are kept, whatever words follow. One may write what no answer
//     kept here rests on: `git status` refreshes the times and sizes that the index holds of files.
//   - bare names subcommands kept only when no further word follows: `git remote` lists, and `git remote add` writes.
//   - Any other git command clears all that is kept, and runs.
//   - A command that is not git runs each time and clears nothing.
//   - A failure is never kept: an Err, or an exit other than 0. A caller that reads exit 1 as an answer asks for it again each time.
//   - A command whose output goes elsewhere (OutputFile, Stdout or Stderr) runs each time. It is not kept, and it clears nothing.
//   - An answer is kept under the directory, the argv, the variables set and dropped, and the standard input.
//
// What a caller owes: the two lists are the caller's claim that no question of its tests which they name changes what git answers to any
// question of those tests, whatever words follow a name in reads. A subcommand that writes nothing meets it; for one that writes, as `git status`
// does, the caller has looked at what it writes. Nothing here can tell. A caller whose claim is wrong gets a stale answer, with no failure
// and no test that fires. The claim is not empty even for a command that reads: `git diff --output=<file>` writes that file, `git log` and
// `git show` take the same option, and `git rev-list` with it makes the file, or empties one that is there, and writes nothing into it. So with
// a path in the repository each of them can change the status, and with .git/HEAD it breaks HEAD. A caller that names one of the four claims
// that no test of its own passes --output.
//
// A caller also owes that nothing changes what was asked about unseen: a file written by hand (a tracked one for `status`, one below .git for
// any question), a git started past this run, or a program that starts git itself. None of them clears anything.
func Answers(run func(base.Cmd) base.Out, reads, bare []string) func(base.Cmd) base.Out {
	kept := map[string]base.Out{}
	return func(c base.Cmd) base.Out {
		words, git := gitWords(c.Argv)
		if !git {
			return run(c)
		}
		if len(words) == 0 || !slices.Contains(reads, words[0]) && !(len(words) == 1 && slices.Contains(bare, words[0])) {
			clear(kept)
			return run(c)
		}
		if c.OutputFile != "" || c.Stdout != nil || c.Stderr != nil {
			return run(c)
		}
		key := fmt.Sprintf("%q %q %q %q %q", c.Dir, c.Argv, c.Env, c.Unset, c.Stdin)
		out, ok := kept[key]
		if !ok {
			if out = run(c); out.Err == nil && out.Exit == 0 {
				kept[key] = out
			}
		}
		return out
	}
}

// AnsweredWorld is w with its Run answered by Answers. What a caller owes stands there.
func AnsweredWorld(w base.World, reads, bare []string) base.World {
	w.Run = Answers(w.Run, reads, bare)
	return w
}

// Subcommand is a git command from its subcommand on, past git's own options and their values: nil for what is not git, and for a git with no
// subcommand. A test that sorts git commands itself asks here, so that git's options are read in one place.
func Subcommand(argv []string) []string {
	if words, git := gitWords(argv); git && len(words) > 0 {
		return words
	}
	return nil
}
