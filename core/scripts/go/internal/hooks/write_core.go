package hooks

import (
	"errors"
	"io/fs"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// The files the check reads, from the root.
const (
	writeCoreStamp    = ".claude/.ai-dlc-version"
	writeCoreSkill    = ".claude/skills/ai-dlc"
	writeCoreManifest = writeCoreSkill + "/core-manifest.md"
	writeCoreSetup    = ".claude/skills/ai-dlc-update/reconcile/setup-sites.md"
)

// writeCoreGuard refuses an Edit, Write or MultiEdit of an upstream-owned core file in a project that has the
// layers to put the change in, and says which layer that is. A setup fill passes: an edit whose every replaced
// line that is not blank is a whole line of a region the setup sites declare in the file as it is now. What
// is not there is no objection; what is there, or may be, and cannot be read or told is a refusal.
func writeCoreGuard(w base.World, p Payload) Answer {
	p.ToolName = writeCoreCaptured(p.ToolName)
	switch p.ToolName {
	case "Edit", "Write", "MultiEdit":
	default:
		return Answer{}
	}
	target := writeCoreCaptured(writeString(p, "file_path"))
	if target == "" {
		return Answer{}
	}
	active, unknown := writeCoreActive(w)
	if !active && unknown == nil {
		return Answer{}
	}
	names, asked, unread := writeCoreNames(w, p.Cwd, target)
	if len(names) == 0 && unread == nil {
		return Answer{} // outside the project
	}
	if unknown == nil {
		unknown = unread
	}
	a := Answer{}
	if len(names) > 0 {
		var why error
		if a, why = writeCoreJudged(w, p, names, asked); unknown == nil {
			unknown = why
		}
	}
	if a.Deny != "" || unknown == nil {
		return a
	}
	// No refusal so far, and something the answer rests on could not be read: that is no "yes".
	reason, ctx := writeCoreUnread(target, unknown.Error())
	return Answer{Deny: reason, Context: writeContext(w, "ai-dlc-core-guard", evPre, ctx), Message: a.Message}
}

// writeCoreJudged judges a target by its names in the project; asked holds those it was asked for by.
// unknown is what could not be read on the way;
// with it an answer that is no refusal is not one that lets the call through.
func writeCoreJudged(w base.World, p Payload, names []string, asked map[string]bool) (a Answer, unknown error) {
	globs, used, err := base.CoreGlobs(w)
	if err != nil {
		if writeCoreNoManifest(w) {
			return Answer{}, nil
		}
		// A manifest is there and does not say what is core: nothing in the project is let through.
		reason, ctx := writeCoreUntold(names[0], err.Error())
		return Answer{Deny: reason, Context: writeContext(w, "ai-dlc-core-guard", evPre, ctx)}, nil
	}
	for _, rel := range writeCoreLists(used) {
		text, _, err := writeCoreRead(w, rel)
		why := ""
		if err != nil {
			why = err.Error()
		} else if !writeCorePlain(text) {
			why = rel + " holds a NUL byte or is not valid UTF-8"
		}
		if why != "" {
			reason, ctx := writeCoreUntold(names[0], why)
			return Answer{Deny: reason, Context: writeContext(w, "ai-dlc-core-guard", evPre, ctx)}, nil
		}
	}
	var core []string
	for _, rel := range names {
		if _, ok := base.IsCore(globs, rel); ok {
			core = append(core, rel)
		}
	}
	if len(core) == 0 {
		return Answer{}, nil
	}
	sites, ok, err := writeCoreRead(w, writeCoreSetup)
	if !ok {
		return Answer{}, err // a setup fill cannot be told from any other edit
	}

	// A path can be a core file under more than one name; it passes only if it passes under each, and only by a name
	// it was asked for: one the disk alone holds refuses, and lets nothing through.
	var message string
	for _, rel := range core {
		v := writeCoreVerdict{Deny: true}
		if p.ToolName != "Write" && asked[rel] { // a whole-file write is never a setup fill
			text, readable, err := writeCoreRead(w, rel)
			if unknown == nil {
				unknown = err
			}
			v = writeCoreJudge(WriteCoreSites(sites), rel, text, readable, writeCoreOld(p))
		}
		if v.BadSite != "" {
			message = "AI/DLC core guard: the pattern of setup site " + v.BadSite + " in " + writeCoreSetup +
				" is not taken (" + v.Why + "), so that site declares no line of " + rel + "."
		}
		if v.Deny {
			manifest, _, _ := writeCoreRead(w, writeCoreManifest)
			reason, ctx := writeCoreRoute(rel, writeCoreHomesOf(manifest, sites))
			return Answer{Deny: reason, Context: writeContext(w, "ai-dlc-core-guard", evPre, ctx), Message: message}, nil
		}
	}
	return Answer{Message: message}, unknown
}

// writeCoreNoManifest: neither file that can say what is core is there.
func writeCoreNoManifest(w base.World) bool {
	for _, rel := range []string{writeCoreManifest, writeCoreSetup} {
		if _, err := w.FS.Lstat(w.Root + "/" + rel); !errors.Is(err, fs.ErrNotExist) {
			return false
		}
	}
	return true
}

// writeCoreActive: the version stamp and both layer directories are there. unknown is set when one of them
// could not be looked at and none is known to be missing.
func writeCoreActive(w base.World) (active bool, unknown error) {
	for _, at := range []struct {
		rel string
		dir bool
	}{{writeCoreStamp, false}, {writeCoreSkill + "/overrides", true}, {writeCoreSkill + "/extensions", true}} {
		p := w.Root + "/" + at.rel
		st, err := w.FS.Stat(p)
		if err != nil {
			if err = writeUnless(err); err == nil {
				return false, nil
			}
			unknown = err
			continue
		}
		if (at.dir && !st.IsDir) || (!at.dir && !st.IsRegular) {
			return false, nil
		}
	}
	return unknown == nil, unknown
}

// writeCoreRead is a file of the project as text; ok is false when it is not there or cannot be read, and
// unknown then says which: nil for a file that is not there. What is there and is no plain file (a directory)
// reads as a file with nothing in it: it declares nothing.
func writeCoreRead(w base.World, rel string) (text string, ok bool, unknown error) {
	p := w.Root + "/" + rel
	st, err := w.FS.Stat(p)
	if err != nil {
		return "", false, writeUnless(err)
	}
	if !st.IsRegular {
		return "", true, nil
	}
	b, err := w.FS.ReadFile(p)
	if err != nil {
		return "", false, writeUnless(err)
	}
	return string(b), true, nil
}

// writeCoreNames is every name, from the root, that a target has in the project: the file the system opens,
// with and without following a link in its last name, by the names the disk holds and by those asked for, the
// path as the writing tool folds it, and the path as spelled below each point at which it stands in the root (so a
// core directory that is itself a link is still core). None for a path outside the project in every one of these
// readings. A relative target is taken from the root, and from where the session stands. asked holds every name
// but those the disk alone gives.
// unknown is set when a reading could not be taken for a reason other than that nothing is there.
func writeCoreNames(w base.World, cwd, target string) (out []string, asked map[string]bool, unknown error) {
	asked = map[string]bool{}
	note := func(err error) {
		if unknown == nil {
			unknown = writeUnless(err)
		}
	}
	roots, err := writeRootNamed(w)
	if err != nil {
		note(err)
		roots = []string{strings.TrimRight(w.Root, "/") + "/"}
	}
	root := strings.TrimRight(roots[0], "/")
	if root == "" {
		root = "/"
	}
	name := func(rel string) {
		if rel != "" && !slices.Contains(out, rel) {
			out = append(out, rel)
		}
	}
	add := func(rel string) {
		name(rel)
		asked[rel] = true
	}
	paths := []string{target}
	if !strings.HasPrefix(target, "/") {
		paths[0] = w.Root + "/" + target
		if strings.HasPrefix(cwd, "/") {
			paths = append(paths, cwd+"/"+target)
		}
	}
	if full, ok := writeUndotted(target); ok {
		paths = append(paths, full)
	}
	// The path as the writing tool folds it is a path of its own: a link in it is followed like any other.
	for _, p := range paths {
		if folded := writeFolded(p); folded != p {
			paths = append(paths, folded)
		}
	}
	for _, p := range paths {
		// The path as the writing tool folds it, under the root as given and as the system resolves it.
		folded := writeFolded(p)
		for _, r := range []string{writeFolded(w.Root), writeFolded(root)} {
			if rel, ok := strings.CutPrefix(folded, strings.TrimRight(r, "/")+"/"); ok {
				add(rel)
			}
		}
		opened := func(cwd, p string) (string, string, error) { return base.PhysicalPathAsked(w.FS, cwd, p) }
		named := func(_, p string) (string, string, error) { return writeFileNamed(w, p) }
		for _, resolve := range []func(cwd, p string) (string, string, error){named, opened} {
			stored, as, err := resolve(w.Root, p)
			note(err)
			for _, r := range roots {
				if rel, ok := strings.CutPrefix(stored, r); ok {
					name(rel)
				}
				if rel, ok := strings.CutPrefix(as, r); ok {
					add(rel)
				}
			}
		}
		for i := range len(p) {
			if p[i] != '/' {
				continue
			}
			// What does not resolve here does not resolve in the whole path either, and is noted above.
			if dir, err := base.PhysicalPath(w.FS, w.Root, p[:i+1]); err == nil && dir == root {
				add(writeCoreBare(p[i+1:]))
			}
		}
	}
	return out, asked, unknown
}
