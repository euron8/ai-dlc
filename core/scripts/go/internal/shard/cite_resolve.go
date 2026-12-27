package shard

import (
	"io"
	"strings"

	"ai-dlc/internal/base"
)

// CiteResolveVerb resolves every code path the subject files cite against the project's tracked files.
const CiteResolveVerb = "cite resolve"

func init() {
	base.Register(base.Verb{Name: CiteResolveVerb, Usage: "<subject-file> [<subject-file> ...]", Run: CiteResolve})
}

// CiteResolve is the verb. Exit 0: the block is on Stdout, never empty. Exit 2: one line on Stderr and nothing
// on Stdout. A subject file is taken against where the caller stands; the tracked files and the on-disk test
// are the project root's, wherever the caller stands. It changes nothing.
func CiteResolve(w base.World, args []string) base.Result {
	if len(args) == 0 {
		return base.Usage(w, CiteResolveVerb)
	}
	texts := make([][]byte, 0, len(args))
	for _, f := range args {
		info, err := w.FS.Stat(f)
		if err != nil || !info.IsRegular {
			return base.Refuse(w, "%s: cannot read subject file: %s", CiteResolveVerb, base.ShownName(f))
		}
		data, err := w.FS.ReadFile(f)
		if err != nil {
			return base.Refuse(w, "%s: cannot read subject file: %s", CiteResolveVerb, base.ShownName(f))
		}
		texts = append(texts, data)
	}
	w, err := base.OwnGitWorld(w, w.Root)
	if err != nil {
		return base.Refuse(w, "%s: %v", CiteResolveVerb, err)
	}
	in := base.Git(w, w.Root, "rev-parse", "--is-inside-work-tree")
	if in.Err != nil || in.Exit != 0 || base.TrimSpaceC(string(in.Stdout)) != "true" {
		return base.Refuse(w, "%s: not inside a git work tree: %s", CiteResolveVerb, base.ShownName(w.Root))
	}
	ls := base.Git(w, w.Root, "ls-files", "-z")
	if ls.Err != nil || ls.Exit != 0 {
		return base.Refuse(w, "%s: the tracked files could not be listed in %s", CiteResolveVerb, base.ShownName(w.Root))
	}
	tracked := citeResolveTracked(ls.Stdout)
	if len(tracked) == 0 {
		return base.Refuse(w, "%s: no tracked file in %s: nothing to resolve against", CiteResolveVerb, base.ShownName(w.Root))
	}
	cited := citeResolvePaths(texts)
	onDisk, blind := map[string]bool{}, map[string]bool{}
	for _, c := range cited {
		info, err := w.FS.Stat(citeJoin(w.Root, c))
		switch {
		case err != nil && !base.NothingThere(err):
			blind[c] = true
		case err == nil && (info.IsDir || !strings.HasSuffix(c, "/")):
			onDisk[c] = true
		}
	}
	rows := citeResolveClass(cited, tracked, onDisk)
	for _, row := range rows {
		// a path that is not tracked as cited and that the system would not let us look at: ABSENT would be a guess
		if row.Kind != citeWordFound && blind[row.Cited] {
			return base.Refuse(w, "%s: cannot tell whether a cited path is there: %s (the system does not let us look at it)", CiteResolveVerb, base.ShownName(row.Cited))
		}
	}
	text := citeResolveText(len(args), rows)
	if _, err := io.WriteString(w.Stdout, text); err != nil {
		return base.Refuse(w, "%s: the block could not be printed: %v", CiteResolveVerb, err)
	}
	return base.Result{}
}
