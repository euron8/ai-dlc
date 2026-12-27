package update

import (
	"fmt"

	"ai-dlc/internal/base"
)

func selfupArtifactsDir(gitDir string) string { return gitDir + "/ai-dlc-pull" }

func selfupArtifactsFile(gitDir string) string { return selfupArtifactsDir(gitDir) + "/pull-artifacts" }

// SelfupArtifactAdd adds one path, from the project's root, to the list of files the pull of theirs wrote.
// gitDir is the worktree's own git directory; theirs is the commit's whole id, anything shorter is an error. A
// list of another theirs is replaced; a path is listed once. A list that cannot be read or does not parse is an
// error and stays as it is.
func SelfupArtifactAdd(w base.World, gitDir, theirs, path string) error {
	if err := selfupArtifactPath(path); err != nil {
		return err
	}
	paths, err := SelfupArtifacts(w, gitDir, theirs)
	if err != nil {
		return err
	}
	for _, p := range paths {
		if p == path {
			return nil
		}
	}
	if err := w.FS.Mkdir(selfupArtifactsDir(gitDir), 0o755); err != nil {
		return err
	}
	return w.FS.WriteFile(selfupArtifactsFile(gitDir), selfupArtifactsText(theirs, append(paths, path)), 0o644)
}

// SelfupArtifacts reads that list for theirs. No list, and a list of another theirs, are no paths; a list
// that cannot be read or does not parse is an error naming the file, and so is a theirs that is not a whole id.
func SelfupArtifacts(w base.World, gitDir, theirs string) ([]string, error) {
	if !selfupFullCommit(theirs) {
		return nil, errSelfupShortCommit
	}
	file := selfupArtifactsFile(gitDir)
	text, err := w.FS.ReadFile(file)
	if base.NothingThere(err) {
		// A link that leads nowhere reads as missing too; there is something of that name.
		if _, lerr := w.FS.Lstat(file); base.NothingThere(lerr) {
			return nil, nil
		}
		return nil, fmt.Errorf("%s leads to nothing", base.ShownName(file))
	}
	if err != nil {
		return nil, err
	}
	of, paths, err := selfupArtifactsParse(text)
	if err != nil {
		return nil, fmt.Errorf("%s cannot be read as the pull's artifacts: %v", base.ShownName(file), err)
	}
	if of != theirs {
		return nil, nil
	}
	return paths, nil
}
