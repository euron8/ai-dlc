package prov

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

func init() {
	base.Register(base.Verb{
		Name:  StraysVerb,
		Usage: "",
		Run:   func(w base.World, args []string) base.Result { return Strays(w, args) },
	})
}

// strayWalk is one walk of the tree.
type strayWalk struct {
	w        base.World
	s        Schema
	homes    []string
	exclude  map[string]bool
	carriers int      // files that hold the marker
	unread   []string // files and directories that could not be read
	found    []base.Finding
}

// Strays is the verb `provenance strays`: no file outside the homes holds a party-mode block. It walks the
// whole tree under the project root, tracked or not, follows no link, and enters neither a root directory
// that is a home whole nor a directory the schema excludes by name. Exit 0 pass; 1 a stray; 2 no verdict:
// usage, no schema, a broken schema or extension file, a home pattern that cannot be judged, a root with
// nothing to walk, or something unreadable in a tree where no file held the marker.
func Strays(w base.World, args []string, opts ...Option) base.Result {
	if len(args) > 0 {
		return refuse(w, StraysVerb, "takes no arguments; it walks the whole tree under %s", w.Root)
	}
	s, err := LoadSchema(w)
	if err != nil {
		return refuse(w, StraysVerb, "%v", err)
	}
	var skills []string
	for _, k := range s.Stray.Skills {
		if k != "" {
			skills = append(skills, k)
		}
	}
	s.Stray.Skills = skills
	if len(skills) == 0 || s.RegionSlug == "" {
		return refuse(w, StraysVerb, "the schema %s has no stray_scan.party_mode_skills or no region_slug; the scan would pass every tree", s.Path)
	}
	if s.Stray.Homes == nil || s.Stray.ExcludeDirs == nil {
		return refuse(w, StraysVerb, "the schema %s has no stray_scan.homes or no stray_scan.scan_exclude_dirs; the scan cannot tell a home from a stray or what not to walk", s.Path)
	}
	homes := append([]string(nil), s.Stray.Homes...)
	o := gather(w, opts)
	if data, p, found, err := extension(w, o); err != nil {
		return refuse(w, StraysVerb, "the known-skills extension %s cannot be read: %v", p, err)
	} else if found {
		extra, err := extHomes(data)
		if err != nil {
			return refuse(w, StraysVerb, "the known-skills extension %s: %v. Fix or remove it: a broken extension is never read as no extra home", p, err)
		}
		homes = append(homes, extra...)
	}
	homes, err = normHomes(homes)
	if err != nil {
		return refuse(w, StraysVerb, "%v", err)
	}

	sw := &strayWalk{w: w, s: s, homes: homes, exclude: map[string]bool{}}
	for _, d := range s.Stray.ExcludeDirs {
		sw.exclude[d] = true
	}
	names, err := w.FS.ReadDir(w.Root)
	if err != nil {
		return refuse(w, StraysVerb, "the project root %s cannot be listed: %v", w.Root, err)
	}
	whole := wholeTop(homes)
	walked := 0
	for _, name := range names {
		st, err := w.FS.Lstat(w.Root + "/" + name)
		if err != nil {
			sw.unread = append(sw.unread, name)
			continue
		}
		// A top-level entry that is neither a directory nor a plain file (a pipe, a socket, a device) is no part
		// of the walk: a root holding nothing else has nothing to walk.
		if st.IsLink || (!st.IsDir && !st.IsRegular) || (st.IsDir && (whole[name] || sw.exclude[name])) {
			continue
		}
		walked++
		sw.visit(name, st)
	}
	if walked == 0 {
		return refuse(w, StraysVerb, "nothing to walk under %s outside the homes; no verdict", w.Root)
	}
	if len(sw.unread) > 0 && sw.carriers == 0 {
		return refuse(w, StraysVerb, "%d path(s) could not be read (first: %s) and no file held the marker, so the tree was not judged; no verdict", len(sw.unread), sw.unread[0])
	}
	if len(sw.found) > 0 {
		var plain []string
		for _, h := range homes {
			if !strings.Contains(h, "fixtures/") {
				plain = append(plain, h)
			}
		}
		fmt.Fprintf(w.Stderr, "%s: FAIL (%d out-of-place party-mode block(s)). A file with no pipeline-validation purpose is not a home for one; the homes are: %s.\n", StraysVerb, len(sw.found), base.ShownName(strings.Join(plain, ", ")))
		return base.Result{Exit: 1, Findings: sw.found}
	}
	if len(sw.unread) > 0 {
		fmt.Fprintf(w.Stderr, "%s: %d path(s) could not be read and were not judged (first: %s)\n", StraysVerb, len(sw.unread), base.ShownName(sw.unread[0]))
	}
	fmt.Fprintf(w.Stdout, "%s: PASS (no out-of-place party-mode blocks; %d file(s) carried the envelope)\n", StraysVerb, sw.carriers)
	return base.Result{}
}

// visit judges one path from the root: a directory is listed and each entry visited, a file is read.
func (sw *strayWalk) visit(rel string, st base.Info) {
	full := sw.w.Root + "/" + rel
	if st.IsDir {
		names, err := sw.w.FS.ReadDir(full)
		if err != nil {
			sw.unread = append(sw.unread, rel)
			return
		}
		for _, name := range names {
			child := rel + "/" + name
			cst, err := sw.w.FS.Lstat(sw.w.Root + "/" + child)
			if err != nil {
				sw.unread = append(sw.unread, child)
				continue
			}
			if cst.IsLink || (cst.IsDir && sw.exclude[name]) {
				continue
			}
			sw.visit(child, cst)
		}
		return
	}
	// Only a plain file is opened: reading a pipe, a socket or a device can wait for ever, whatever size it
	// reports. An empty plain file is read like any other and holds no marker.
	if !st.IsRegular {
		return
	}
	data, err := sw.w.FS.ReadFile(full)
	if err != nil {
		sw.unread = append(sw.unread, rel)
		return
	}
	if isBinary(data) || !strings.Contains(string(data), sw.s.Marker) {
		return
	}
	sw.carriers++
	if inHome(rel, sw.homes) {
		return
	}
	if skill, line, hit := strayIn(sw.s, newlines(string(data))); hit {
		sw.found = append(sw.found, base.Finding{Rule: RuleStray, Path: rel, Line: line,
			Text: fmt.Sprintf("STRAY PARTY-MODE PROVENANCE [skill:%s] [reason:out-of-place-party-mode]", skill)})
	}
}
