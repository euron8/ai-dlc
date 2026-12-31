package base

import (
	"fmt"
	"strings"
)

// GitVars is the names of the variables that point git at another repository, working tree, index or object store,
// or change what a path means to it. A verb's own git calls drop them all (Cmd.Unset). Settings handed over by
// variable (GIT_CONFIG_COUNT and its like) are not among them: they can carry the caller's sign-in and
// safe.directory.
func GitVars() []string {
	return []string{
		"GIT_DIR",               // first: OwnGitDir hands on this one alone
		"GIT_REFERENCE_BACKEND", // names a repository too, and `git rev-parse --local-env-vars` does not list it
		"GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_PREFIX", "GIT_NAMESPACE",
		"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_IMPLICIT_WORK_TREE",
		"GIT_GRAFT_FILE", "GIT_SHALLOW_FILE", "GIT_REPLACE_REF_BASE",
		"GIT_LITERAL_PATHSPECS", "GIT_GLOB_PATHSPECS", "GIT_NOGLOB_PATHSPECS", "GIT_ICASE_PATHSPECS",
	}
}

// OwnGitDir is the git directory of the worktree that holds root, for a verb that judges a project by its repository
// or writes there; it is asked before anything else. A caller whose GIT_DIR names another repository, or none, meant
// something else than this project, and is refused: exit 2 with the error's text. The worktree's own passes, as git
// hooks export it. A relative GIT_DIR is read from root, as `git -C root` reads it.
//
// It judges GIT_DIR alone. The verb's own git calls after it still drop every name of GitVars and name their
// directory: with GIT_DIR left in place git takes the directory it runs in for the top of the working tree.
func OwnGitDir(w World, root string) (string, error) {
	if root == "" {
		return "", fmt.Errorf("no project is named")
	}
	vars := GitVars()
	ask := Cmd{Dir: root, Argv: []string{"git", "rev-parse", "--absolute-git-dir"}, Unset: vars}
	out := w.Run(ask)
	if out.Err != nil || out.Exit != 0 {
		return "", fmt.Errorf("git finds no repository at %s%s", ShownName(root), GitSaid(out))
	}
	own, err := PhysicalPath(w.FS, root, strings.TrimSuffix(string(out.Stdout), "\n"))
	if err != nil {
		return "", fmt.Errorf("the git directory of %s: %w", ShownName(root), err)
	}
	if !w.EnvSet("GIT_DIR") {
		return own, nil // the second question would be the first one again
	}
	ask.Unset = vars[1:] // the same question with GIT_DIR handed on, and nothing else
	if out = w.Run(ask); out.Err != nil {
		return "", fmt.Errorf("git could not be asked what GIT_DIR names%s", GitSaid(out))
	}
	if out.Exit != 0 {
		return "", fmt.Errorf("the environment's GIT_DIR (%s) names no git repository, read from %s; the project's is %s%s", ShownName(w.Env("GIT_DIR")), ShownName(root), ShownName(own), GitSaid(out))
	}
	asked := strings.TrimSuffix(string(out.Stdout), "\n")
	same, err := w.FS.SameFile(asked, own)
	if err != nil {
		return "", fmt.Errorf("the environment's GIT_DIR names %s, which cannot be compared with the project's git directory %s: %w", ShownName(asked), ShownName(own), err)
	}
	if !same {
		return "", fmt.Errorf("the environment's GIT_DIR names %s, and the project's git directory is %s", ShownName(asked), ShownName(own))
	}
	return own, nil
}

// GitSaid is why a git call failed, to end a sentence with.
func GitSaid(out Out) string {
	if out.Err != nil {
		first, _, _ := strings.Cut(TrimSpaceC(out.Err.Error()), "\n")
		return ": " + ShownName(first)
	}
	first, _, _ := strings.Cut(TrimSpaceC(string(out.Stderr)), "\n")
	if first == "" {
		return fmt.Sprintf(" (git ended with %d)", out.Exit)
	}
	return ": " + ShownName(first)
}
