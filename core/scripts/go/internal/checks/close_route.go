package checks

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// CloseUpstreamRouting reports the carry-over entries that name AI/DLC's own machinery and cite no push
// candidate. It is a report: what it finds is printed and never changes the exit. No core set, or a backlog
// that is there and cannot be read, is exit 2; a backlog that is absent or holds no entry is SKIP empty.
func CloseUpstreamRouting(w base.World, args []string) base.Result {
	shown, asJSON, ok := closeDebtArgs(args, "--backlog")
	if !ok {
		return base.Usage(w, CloseUpstreamRoutingVerb)
	}
	if shown == "" {
		shown = record.CloseBacklogPath(w)
	}
	all, _, err := base.CoreGlobs(w)
	if err != nil {
		return base.Refuse(w, "%s: EXAMINED NOTHING: it cannot be told what is core: %v", CloseUpstreamRoutingVerb, err)
	}
	globs := closeRouteGlobs(all)
	path := closeAbs(w, shown)
	if in, err := w.FS.Stat(path); err == nil && !in.IsRegular {
		return base.Refuse(w, "%s: EXAMINED NOTHING: the backlog %s is not a regular file", CloseUpstreamRoutingVerb, base.ShownName(shown))
	}
	read, err := record.CloseBacklogRead(w, path)
	if err != nil {
		return base.Refuse(w, "%s: EXAMINED NOTHING: the backlog %s cannot be read: %v. This is not no misrouted entries.", CloseUpstreamRoutingVerb, base.ShownName(shown), err)
	}
	entries := closeRouteEntries(read)
	if len(entries) == 0 {
		fmt.Fprintf(w.Stderr, "%s: EXAMINED NOTHING: no carry-over entry in %s. This is not no misrouted entries.\n", CloseUpstreamRoutingVerb, base.ShownName(shown))
		return base.Result{Status: "SKIP", Reason: "empty"}
	}
	look := &closeLook{w: w}
	tree, placed := closeRouteTree(look, path)
	rep := closeRouteCompute(entries, globs, func(p string) bool {
		return !placed || closeRoutePresent(look, tree, p)
	})
	if look.err != nil {
		return base.Refuse(w, "%s: whether a path the backlog names is there cannot be told: %v", CloseUpstreamRoutingVerb, look.err)
	}
	rep.Backlog = shown
	if asJSON {
		fmt.Fprint(w.Stdout, closeDebtJSON(rep, "  "))
	} else {
		fmt.Fprint(w.Stdout, closeRouteText(rep))
	}
	return base.Result{}
}

// closeRouteTree is the project the backlog belongs to: the nearest directory above the file that holds a
// version stamp and both layer directories. ok is false when there is none.
func closeRouteTree(look *closeLook, file string) (dir string, ok bool) {
	dir, _ = closeRouteUp(file)
	for {
		if look.isFile(dir+"/.claude/.ai-dlc-version") && look.isDir(dir+"/.claude/skills/ai-dlc/overrides") &&
			look.isDir(dir+"/.claude/skills/ai-dlc/extensions") {
			return dir, true
		}
		if dir == "" {
			return "", false
		}
		next, climbs := closeRouteUp(dir)
		if climbs {
			same, err := look.w.FS.SameFile(dir, next)
			if err != nil && look.err == nil {
				look.err = err
			}
			if err != nil || same {
				return "", false
			}
		}
		dir = next
	}
}

// closeRoutePresent reports whether a path an entry names leads to something in the tree. A * in it stands
// for the names closeRouteName takes, one directory at a time.
func closeRoutePresent(look *closeLook, tree, p string) bool {
	if look.isThere(tree + "/" + p) {
		return true
	}
	if !strings.Contains(p, "*") {
		return false
	}
	at := []string{tree}
	for _, part := range strings.Split(p, "/") {
		var next []string
		for _, dir := range at {
			names := []string{part}
			if strings.Contains(part, "*") {
				if !look.isDir(dir) {
					continue
				}
				found, err := look.w.FS.ReadDir(dir)
				if err != nil && look.err == nil {
					look.err = err
				}
				names = closeRouteName(part, found)
			}
			for _, name := range names {
				next = append(next, dir+"/"+name)
			}
		}
		at = next
	}
	for _, p := range at {
		if look.isThere(p) {
			return true
		}
	}
	return false
}
