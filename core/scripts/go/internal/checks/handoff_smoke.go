package checks

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
)

var handoffContracts = []string{".claude/skills/ai-dlc/layer-contract.yaml", "core/skills/ai-dlc/layer-contract.yaml"}

// span reads the base and the frozen commit a story is judged between, and the story at the frozen one.
func (r *handoffRun) span(name, from, to string) (b, f handoffTree, s handoffStory, ok bool) {
	sha := r.commit(from)
	if sha == "" {
		r.stop("base does not resolve: %s", from)
		return b, f, s, false
	}
	b, err := r.tree(sha)
	if err != nil {
		r.stop("%v", err)
		return b, f, s, false
	}
	f, s, ok = r.at(name, to)
	return b, f, s, ok
}

func handoffRange(b, f handoffTree) string { return handoffShort(b.sha) + ".." + handoffShort(f.sha) }

// HandoffSmoke judges a story's smoke tests alone: the story and what it lists at the frozen commit, the surface
// and the contract that names it at the base. What it says of the surface when no smoke test is owed is a note.
func HandoffSmoke(w base.World, args []string) base.Result {
	r, args, bad := handoffOpen(w, HandoffSmokeVerb, args, 3, 3)
	if bad != nil {
		return *bad
	}
	defer r.tidy()
	b, f, s, ok := r.span(args[0], args[1], args[2])
	if ok {
		if !s.tracked {
			r.refuseUntracked(f, s)
		}
		r.whole(s)
		r.smoke(b, f, s)
		r.needText(s)
	}
	return r.end(fmt.Sprintf("%s smoke coverage at %s (range %s); the story returns to the dev with the lines above", s.path, handoffShort(f.sha), handoffRange(b, f)),
		fmt.Sprintf("smoke of %s at %s", s.path, handoffShort(f.sha)))
}

func (r *handoffRun) refuseUntracked(f handoffTree, s handoffStory) {
	r.refuse("story-untracked %s: the story file is not tracked at %s; commit it on the story branch before the handoff", s.path, handoffShort(f.sha))
}

// smoke judges the story's smoke section against the range and the surface.
func (r *handoffRun) smoke(b, f handoffTree, s handoffStory) {
	listed := handoffSmokeListed(s.lines)
	seen := map[string]bool{}
	for _, l := range listed {
		// Only a name with a dot in its last part is held to be a file; a directory is prose.
		if seen[l.Path] || !strings.Contains(handoffBase(l.Path), ".") {
			continue
		}
		seen[l.Path] = true
		if r.sub && strings.HasPrefix(l.Path, "./") {
			if !l.Gone {
				r.refuse("smoke-listed-absent %s: `%s` in ## %s opens with ./, which is read only from the repository's top level; write the path without", s.path, l.Path, handoffSmokeHeading)
			}
			continue
		}
		object := f.sha + ":" + l.Path
		if kind := carriedFirst(r.git("cat-file", "-t", object).Stdout); kind != "blob" && kind != "tree" && !l.Gone {
			r.refuse("smoke-listed-absent %s: `%s` in ## %s is not tracked at %s; commit it, correct the path, or say on its line that it was removed", s.path, l.Path, handoffSmokeHeading, handoffShort(f.sha))
		}
	}
	changed, err := r.changed(b.sha, f.sha)
	if err != nil {
		r.stop("smoke surface: %v", err)
		return
	}
	surface, err := r.surface(b, s)
	if err != nil {
		r.stop("smoke surface: %v", err)
		return
	}
	if surface == "" {
		return
	}
	at := handoffShort(b.sha)
	edited, err := r.changed(b.sha, f.sha, surface)
	if err != nil {
		r.stop("smoke surface %s: %v", surface, err)
		return
	}
	if len(edited) > 0 {
		r.refuse("smoke-surface-edited %s: %s changed in %s; the smoke surface is read at the story's base, so change it outside the story's range", s.path, surface, handoffRange(b, f))
	}
	if !b.has(surface) {
		if r.isDir(b, surface) {
			r.refuse("smoke-surface-unevaluable %s: %s is a directory at %s, not a file of pathspecs", s.path, surface, at)
			return
		}
		if r.ignored(b, surface) {
			r.warnIgnored(b, s, surface)
		}
		r.note("SKIP SMOKE-SURFACE (undeclared: no %s at %s)", surface, at)
		return
	}
	text, err := r.text(b, surface)
	if err != nil {
		r.stop("smoke surface: %v", err)
		return
	}
	if r.zero[b.files[surface]] {
		r.refuse("smoke-surface-unevaluable %s: %s at %s holds a NUL byte, so its lines are in doubt; take it out outside the story's range", s.path, surface, at)
		return
	}
	specs, none := handoffSurfaceSpecs(text)
	if len(specs) == 0 {
		r.note("SKIP SMOKE-SURFACE (empty: write globs or none)")
		return
	}
	if none {
		r.note("SMOKE NO-SURFACE (declared none in %s at %s)", surface, at)
		return
	}
	if !r.surfaceMatches(b, f, s, surface, specs) {
		return
	}
	hits, err := r.changed(b.sha, f.sha, specs...)
	if err != nil {
		r.stop("smoke surface: %v", err)
		return
	}
	if len(hits) == 0 {
		r.note("SMOKE OK (no smoke-surface path changed in %s)", handoffRange(b, f))
	} else if hit := handoffSmokeHit(listed, changed); hit != "" {
		r.note("SMOKE OK (%s changed in range, beside smoke-surface path %s)", hit, hits[0])
	} else {
		r.refuse("smoke-not-updated %s: %s changes smoke-surface path %s and no path token in ## %s is changed in that range; add or update the smoke test and list it there", s.path, handoffRange(b, f), hits[0], handoffSmokeHeading)
	}
}

func (r *handoffRun) isDir(t handoffTree, p string) bool {
	for _, n := range t.names {
		if strings.HasPrefix(n, strings.TrimRight(p, "/")+"/") {
			return true
		}
	}
	return false
}

// surface is the file that declares the smoke surface, as the contract at the base names it; "" once a contract
// that names no path, or one in doubt, is refused.
func (r *handoffRun) surface(b handoffTree, s handoffStory) (string, error) {
	for _, c := range handoffContracts {
		if !b.has(c) {
			continue
		}
		text, err := r.text(b, c)
		if err != nil {
			return "", err
		}
		file, ok := handoffSurfaceDeclared(text)
		if !ok {
			break
		}
		if file == "" {
			r.refuse("smoke-surface-unevaluable %s: %s at %s declares %s with no path; an empty path names the whole tree, so declare the surface file's path (or delete the key for %s) outside the story's range", s.path, c, handoffShort(b.sha), handoffSurfaceKey, handoffSurfaceUsual)
		} else if !utf8.ValidString(text) {
			r.refuse("smoke-surface-unevaluable %s: %s at %s declares %s and holds bytes that are not UTF-8, so the path it names is in doubt; correct them outside the story's range", s.path, c, handoffShort(b.sha), handoffSurfaceKey)
			return "", nil
		}
		if handoffEdge(file) {
			r.refuse("smoke-surface-unevaluable %s: %s at %s declares %s %q, which begins or ends with a blank outside ASCII; correct the path outside the story's range", s.path, c, handoffShort(b.sha), handoffSurfaceKey, file)
			return "", nil
		}
		if strings.HasPrefix(file, "./") {
			if r.sub {
				r.refuse("smoke-surface-unevaluable %s: %s at %s declares %s %s, and a path opening with ./ is read only from the repository's top level; write it without, outside the story's range", s.path, c, handoffShort(b.sha), handoffSurfaceKey, file)
				return "", nil
			}
			file, _ = handoffUnder(file)
		}
		if !b.has(file) && handoffBeyondASCII(file) {
			// A blank outside ASCII beside the path is part of the name here and none to a reader who sees the line.
			r.refuse("smoke-surface-unevaluable %s: %s at %s declares %s %q, which is not tracked there and holds characters outside ASCII; correct the path outside the story's range", s.path, c, handoffShort(b.sha), handoffSurfaceKey, file)
			return "", nil
		}
		return file, nil
	}
	return handoffSurfaceUsual, nil
}

// surfaceMatches refuses a surface git cannot read, and one that names no path at either commit: either would
// otherwise read as a surface nothing touched.
func (r *handoffRun) surfaceMatches(b, f handoffTree, s handoffStory, surface string, specs []string) bool {
	out := r.git("hash-object", "-t", "tree", "--stdin")
	empty := carriedFirst(out.Stdout)
	if !carriedRan(out) || empty == "" {
		r.stop("smoke surface: git does not name the empty tree")
		return false
	}
	paths, err := r.changed(empty, b.sha, specs...)
	if err != nil {
		// The same pathspecs between two empty trees read no object: they fail there only when git rejects one.
		if _, bad := r.changed(empty, empty, specs...); bad != nil {
			r.refuse("smoke-surface-unevaluable %s: git rejected a pathspec in %s at %s; correct the line outside the story's range", s.path, surface, handoffShort(b.sha))
		} else {
			r.stop("smoke surface: %v; the pathspecs parse", err)
		}
		return false
	}
	if len(paths) == 0 {
		if paths, err = r.changed(empty, f.sha, specs...); err != nil {
			r.stop("smoke surface: %v", err)
			return false
		}
	}
	if len(paths) == 0 {
		r.refuse("smoke-surface-unevaluable %s: the lines of %s at %s match no path tracked at %s or at %s; write pathspecs that match the surface, or a lone none, outside the story's range", s.path, surface, handoffShort(b.sha), handoffShort(b.sha), handoffShort(f.sha))
	}
	return len(paths) > 0
}

func (r *handoffRun) warnIgnored(b handoffTree, s handoffStory, surface string) {
	line, above := r.ignoredBy(b, surface)
	fix := "`git add -f " + surface + "`"
	if above {
		fix += " (a directory above it is excluded, so no negation can re-include it)"
	} else {
		from, _, _ := strings.Cut(line, ":")
		rel := surface
		if dir, ok := strings.CutSuffix(from, "/.gitignore"); ok {
			rel = strings.TrimPrefix(surface, dir+"/")
		}
		fix += fmt.Sprintf(" or un-ignore it (`!%s` in %s)", rel, from)
	}
	r.warn("smoke-surface-ignored %s: %s is not tracked at %s and the .gitignore committed there ignores it (%s); smoke-not-updated cannot run until it is committed: %s and commit it outside a story's range", s.path, surface, handoffShort(b.sha), line, fix)
}
