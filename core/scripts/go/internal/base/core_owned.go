package base

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
)

// The verbs that say which files are upstream-owned core.
const (
	PathsCoreVerb     = "paths core"
	PathsCoreListVerb = "paths core-list"
)

// CoreGlobs returns the core set as project-relative patterns for IsCore, and the manifest it was read
// from. An error means it cannot be told what is core; there is never an empty set without one.
func CoreGlobs(w World) ([]string, string, error) {
	files := map[string]coreFile{}
	for _, p := range coreFiles(coreManifests) {
		b, err := w.FS.ReadFile(w.Root + "/" + p)
		switch {
		case err == nil:
			files[p] = coreFile{Text: string(b), There: true}
		case !errors.Is(err, fs.ErrNotExist):
			files[p] = coreFile{There: true, Fault: err.Error()}
		}
	}
	globs, used, why := coreSet(coreManifests, files)
	if why != "" {
		return nil, "", errors.New(why)
	}
	return globs, used, nil
}

// PathsCore says whether a project-relative path is core: exit 0 core, 1 not core, 2 cannot tell.
func PathsCore(w World, args []string) Result {
	if len(args) != 1 || strings.TrimPrefix(args[0], "./") == "" {
		return Usage(w, PathsCoreVerb)
	}
	globs, used, err := CoreGlobs(w)
	if err != nil {
		return Refuse(w, "%s: cannot tell: %v", PathsCoreVerb, err)
	}
	path := strings.TrimPrefix(args[0], "./")
	glob, ok := IsCore(globs, path)
	if !ok {
		fmt.Fprintf(w.Stdout, "not core: %s (nothing in %s matches it)\n", ShownName(path), used)
		return Result{Exit: 1}
	}
	fmt.Fprintf(w.Stdout, "core: %s (matches %s in %s)\n", ShownName(path), glob, used)
	return Result{}
}

// PathsCoreList prints the core set, one pattern a line; exit 2 when no manifest gives one.
func PathsCoreList(w World, args []string) Result {
	if len(args) != 0 {
		return Usage(w, PathsCoreListVerb)
	}
	globs, _, err := CoreGlobs(w)
	if err != nil {
		return Refuse(w, "%s: %v", PathsCoreListVerb, err)
	}
	for _, g := range globs {
		fmt.Fprintln(w.Stdout, g)
	}
	return Result{}
}

func init() {
	Register(Verb{Name: PathsCoreVerb, Usage: "<path>", Run: PathsCore})
	Register(Verb{Name: PathsCoreListVerb, Usage: "", Run: PathsCoreList})
}
