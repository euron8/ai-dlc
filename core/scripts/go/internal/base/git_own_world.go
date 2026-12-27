package base

import (
	"slices"
	"strings"
)

// GitWorld is w for a verb that asks git about a directory it names: every git it starts drops the names of GitVars,
// so the directory alone decides which repository answers. A command that is not git keeps what the caller set: a
// project's own suite or probe sees the environment its caller gave it. A name a git call sets itself (Cmd.Env) stays.
// The World an exit function is handed is wrapped too: what undoes the verb's work asks the same repository.
func GitWorld(w World) World {
	run := w.Run
	w.Run = func(c Cmd) Out {
		if len(c.Argv) > 0 && c.Argv[0] == "git" {
			c.Unset = slices.Concat(c.Unset, GitVars())
		}
		return run(c)
	}
	if atExit := w.AtExit; atExit != nil {
		w.AtExit = func(f func(World)) {
			if f != nil {
				atExit(func(side World) { f(GitWorld(side)) })
			}
		}
	}
	return w
}

// EnvSet says whether the caller's environment holds the variable. An empty one counts: git reads an empty GIT_DIR as
// the name of a repository, and finds none.
func (w World) EnvSet(name string) bool {
	if w.HasEnv != nil {
		return w.HasEnv(name)
	}
	return w.Env(name) != ""
}

// OwnGitWorld is GitWorld for a verb that answers for the repository of root, asked before the verb reads or writes
// anything. The error is OwnGitDir's: the caller's GIT_DIR is not that repository's. A root in no repository is an error
// only when GIT_DIR names one, which cannot be root's; a verb that needs a repository finds that out by itself.
//
// An unset GIT_DIR asks nothing: no git of the World gets it. A set one, empty or not, is judged by what git answers
// through w.Run and never by its text, so a World that already drops it is not refused.
func OwnGitWorld(w World, root string) (World, error) {
	if !w.EnvSet("GIT_DIR") {
		return GitWorld(w), nil
	}
	_, err := OwnGitDir(w, root)
	if err == nil || root != "" && !gitAnswers(w, root, GitVars()) && !gitAnswers(w, root, GitVars()[1:]) {
		return GitWorld(w), nil
	}
	return w, err
}

// gitAnswers says whether a git started in root without those names finds a repository. One that could not start or
// that found one it will not read has not said that there is none.
func gitAnswers(w World, root string, unset []string) bool {
	out := w.Run(Cmd{Dir: root, Argv: []string{"git", "rev-parse", "--absolute-git-dir"}, Env: []string{"LC_ALL=C"}, Unset: unset})
	return out.Err != nil || out.Exit == 0 || !strings.Contains(string(out.Stderr), "not a git repository")
}
