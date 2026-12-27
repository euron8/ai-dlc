package update

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// ClassifyCollisions finds the extension headings whose check or rule number core uses too, in the copies of
// core that s names. A heading that repeats core's title or already names its catalog is a hit too, and says so.
// With only Installed named no release is needed, and r.Dist may be nil: NewThisPull is then false of every hit.
// An entry that could be joined with nothing is a note, a README.md with no hooks: line excepted.
func ClassifyCollisions(w base.World, r ClassifyRefs, s ClassifySides) ClassifyAnswer[ClassifyHit] {
	l := &classifyLooker{r: r, detector: "collisions"}
	switch {
	case !s.Installed && !s.Theirs:
		l.refuse("no-side", "neither the installed copy of core nor theirs was named, so nothing was compared")
	case s.Theirs && r.Dist == nil:
		l.refuse("no-release", "core at theirs was asked for, and no release was given")
	}
	if len(l.refusals) > 0 {
		return ClassifyAnswer[ClassifyHit]{State: ClassifyPartial, Refusals: l.refusals}
	}
	var rows []ClassifyHit
	var notes []string
	for _, e := range l.layer(classifyLayerExtensions, true) {
		hook := classifyCollisionHook(e.Text)
		if hook == "" {
			if strings.HasSuffix(e.Path, "/README.md") { // most are plain words and no extension
				continue
			}
			notes = append(notes, base.ShownName(e.Path)+" names no core file in a hooks: line of its frontmatter, so its headings were compared with nothing")
			continue
		}
		copies, was, there, ok := l.coreCopies(e.Path, hook, s)
		if !ok {
			continue
		}
		if !there {
			notes = append(notes, fmt.Sprintf("%s hooks %s, which core does not have where it was looked for, so its headings were compared with nothing",
				base.ShownName(e.Path), base.ShownName(hook)))
		}
		for _, h := range classifyCollisionHits(e.Path, e.Text, copies, was) {
			h.NewThisPull = h.NewThisPull && r.Dist != nil
			rows = append(rows, h)
		}
	}
	return classifyAnswered(l, rows, notes)
}

// coreCopies is the text of a core file in the asked places, theirs first, and at the pull's base, and whether one
// of the asked places has it. A place that does not have the file has no text.
func (l *classifyLooker) coreCopies(entry, hook string, s ClassifySides) (copies []string, was string, there, ok bool) {
	if err := projGuard(hook); err != nil || strings.HasPrefix(hook, "-") {
		l.refuse("hooks-refused", "the hooks: of %s is %s: it has to name a file below core's own, with no \"..\" in it and no \"/\" or \"-\" before it",
			base.ShownName(entry), base.ShownName(hook))
		return nil, "", false, false
	}
	path := classifyLayerCorePath(hook)
	before := len(l.refusals)
	show := func(ref string) (string, bool) {
		e, is, err := l.r.Dist.find(ref, path)
		var text []byte
		if is = is && e.kind == "blob"; err == nil && is {
			text, _, err = l.r.Dist.Show(ref, path)
		}
		if err != nil {
			l.refuse("release-unreadable", "%v", err)
		}
		return string(text), is
	}
	if l.r.Dist != nil {
		was, _ = show(l.r.Base)
	}
	if s.Theirs {
		text, is := show(l.r.Theirs)
		copies, there = append(copies, text), is
	}
	if s.Installed {
		at, _ := base.MapToInstalled(path)
		text, is, err := l.r.Proj.Read(at)
		if err != nil {
			l.refuse("project-unreadable", "%v", err)
		}
		copies, there = append(copies, string(text)), there || is
	}
	return copies, was, there, len(l.refusals) == before
}
