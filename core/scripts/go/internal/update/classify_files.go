package update

import (
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// classifyLooker reads one path in the project and in the two commits, and keeps what could not be read.
type classifyLooker struct {
	r            ClassifyRefs
	detector     string
	from, theirs map[string]classifySide
	names        []string // every path of theirs, in byte order
	refusals     []ClassifyRefusal
	unjudged     []string // ClassifyAnswer.Unjudged
	skill        string   // selfRelease's commit; "" for none
}

func classifyLook(r ClassifyRefs, detector string) *classifyLooker {
	l := &classifyLooker{r: r, detector: detector}
	l.from = l.side(r.Base)
	l.theirs = l.side(r.Theirs)
	for p := range l.theirs {
		l.names = append(l.names, p)
	}
	slices.Sort(l.names)
	return l
}

func (l *classifyLooker) refuse(cause, format string, a ...any) {
	l.refusals = append(l.refusals, ClassifyRefusal{Detector: l.detector, Cause: cause, Text: fmt.Sprintf(format, a...)})
}

func (l *classifyLooker) side(ref string) map[string]classifySide {
	files, err := l.r.Dist.Files(ref)
	if err != nil {
		l.refuse("release-unreadable", "%v", err)
		return nil
	}
	m := make(map[string]classifySide, len(files))
	for _, f := range files {
		m[f.Path] = classifySide{Blob: f.Blob, Mode: f.Mode}
	}
	return m
}

// ours is what the project has at rel. ok is false when it could not be told, and the refusal is kept.
func (l *classifyLooker) ours(rel string) (o classifyOurs, ok bool) {
	o, err := classifyOursAt(l.r.Proj, rel)
	if err != nil {
		l.refuse("project-unreadable", "%v", err)
	}
	return o, err == nil
}

func classifyOursAt(p Proj, rel string) (o classifyOurs, err error) {
	info, there, err := p.Lstat(rel)
	if err != nil || !there {
		return o, err
	}
	if o.Link = info.IsLink; o.Link {
		if info, there, err = p.Stat(rel); err != nil || !there {
			return o, err
		}
	}
	if o.Dir = info.IsDir; o.Dir {
		return o, nil
	}
	o.Exec = info.Mode&0o100 != 0
	o.Blob, _, err = p.Hash(rel)
	return o, err
}

// isFile says a file can be read at rel, through a link too.
func (l *classifyLooker) isFile(rel string) (is, ok bool) {
	o, ok := l.ours(rel)
	return o.Blob != "", ok
}

func (l *classifyLooker) isDir(rel string) (is, ok bool) {
	info, there, err := l.r.Proj.Stat(rel)
	if err != nil {
		l.refuse("project-unreadable", "%v", err)
	}
	return there && info.IsDir, err == nil
}

func classifyAnswered[R any](l *classifyLooker, rows []R, notes []string) ClassifyAnswer[R] {
	a := ClassifyAnswer[R]{State: ClassifyRan, Rows: rows, Refusals: l.refusals, Notes: notes, Unjudged: l.unjudged}
	if len(l.refusals) > 0 {
		a.State = ClassifyPartial
	}
	return a
}

// ClassifyBuckets says of every core file the pull touches whether the project changed it, and finds the core
// files still at a place an older layout gave them. Rows: the scripts to move ('R'), the changed files (git's
// letter), the files left behind ('O'), each in the order of the paths' bytes.
func ClassifyBuckets(w base.World, r ClassifyRefs) ClassifyAnswer[ClassifyFile] {
	return classifyBuckets(r, ClassifySited())
}

func classifyBuckets(r ClassifyRefs, sited []string) ClassifyAnswer[ClassifyFile] {
	l := classifyLook(r, "buckets")
	if len(l.refusals) > 0 {
		return ClassifyAnswer[ClassifyFile]{Refusals: l.refusals}
	}
	var rows []ClassifyFile
	var notes []string

	for _, core := range l.names {
		name, ok := classifyScript(core)
		if !ok {
			continue
		}
		now, _ := base.MapToInstalled(core)
		if is, ok := l.isFile(now); is || !ok {
			continue
		}
		old := "scripts/" + name
		if ours, ok := l.ours(old); ok && ours.Blob != "" {
			rows = append(rows, ClassifyFile{Pass: "relocate", Git: 'R', Core: core, Project: old, Now: now,
				Bucket: classifyMoved(ours, l.from[core], l.theirs[core])})
		}
	}

	self, note := l.selfRelease()
	notes = append(notes, note...)
	changes, err := r.Dist.Changes(r.Base, r.Theirs, "core")
	if err != nil {
		l.refuse("release-unreadable", "%v", err)
	}
	for _, c := range changes {
		if row, ok := l.changed(c, self, slices.Contains(sited, c.Path)); ok {
			rows = append(rows, row)
		}
	}

	for _, place := range classifyOldPlaces {
		more, note := l.orphans(place[0], place[1])
		rows, notes = append(rows, more...), append(notes, note...)
	}
	return classifyAnswered(l, rows, notes)
}

// changed is the row of one path that differs between the commits; ok is false when the project's side could
// not be told.
func (l *classifyLooker) changed(c DistChange, self map[string]classifySide, sited bool) (row ClassifyFile, ok bool) {
	at, placed := base.MapToInstalled(c.Path)
	row = ClassifyFile{Pass: "changed", Git: c.Status, Core: c.Path, Project: at}
	if name, is := classifyScript(c.Path); is {
		there, ok := l.isFile(at)
		if !ok {
			return row, false
		}
		if !there {
			if old, ok := l.isFile("scripts/" + name); !ok {
				return row, false
			} else if old {
				row.Bucket = ClassifyPreRelocationNoop
				return row, true
			}
		}
	}
	if dir, is := classifyFixture(c.Path); is && l.theirs[dir+"/.dist-only"].Blob != "" {
		row.Bucket = ClassifyDistOnly
		return row, true
	}
	if !placed {
		row.Bucket = ClassifyNotPlaced
		return row, true
	}
	if strings.HasPrefix(at, ".github/workflows/") {
		if is, ok := l.isDir(".github/workflows"); !ok {
			return row, false
		} else if !is {
			row.Bucket = ClassifyConsumerMissing
			return row, true
		}
	}
	ours, ok := l.ours(at)
	if !ok {
		return row, false
	}
	speaks, from := "", l.from[c.Path]
	if _, isTest := classifyFixture(c.Path); isTest || classifyIsMachinery(c.Path) {
		speaks = self[c.Path].Blob
	} else if id := l.rendered(c.Path, at); ours.is(classifySide{Blob: id}) {
		from.Blob, row.Rendered = id, id
	}
	row.Bucket = classifyChanged(c.Status, ours, from, l.theirs[c.Path], speaks, sited)
	return row, true
}

// selfRelease is the files of the release the project's machinery is at, when that is another than the base. A
// release the clone does not hold speaks for no file, so what only it could explain stays the project's change.
func (l *classifyLooker) selfRelease() (files map[string]classifySide, notes []string) {
	stamp, there, err := StampRead(l.r.Proj)
	if err != nil {
		l.refuse("stamp-unreadable", "%v", err)
		return nil, nil
	}
	if !there || !stamp.SkillCommit.Present {
		return nil, nil
	}
	commit, held, err := classifyHeld(l.r.Dist, stamp.SkillCommit.Value)
	if err != nil {
		if held {
			l.refuse("release-unreadable", "whether the release clone holds the stamp's skill_commit could not be told: %v", err)
			return nil, nil
		}
		return nil, []string{fmt.Sprintf("the stamp's skill_commit is not in the release clone (%v), so a file only that release explains is "+
			"shown as changed by the project", err)}
	}
	if commit == l.r.Base {
		return nil, nil
	}
	l.skill = commit
	return l.side(commit), nil
}

// rendered is the id of what the self-update makes of the base's text: its examples as the schemas of the project's
// machinery release render them, and every other byte the base's. "" when it makes nothing else of it.
func (l *classifyLooker) rendered(core, place string) string {
	if l.skill == "" || !taughtShows(place) {
		return ""
	}
	render, err := taughtRender(l.r.Dist, l.skill)
	var text []byte
	if err == nil {
		text, _, err = l.r.Dist.Show(l.r.Base, core)
	}
	if err != nil {
		l.refuse("release-unreadable", "%v", err)
		return ""
	}
	if render == nil {
		return ""
	}
	next := render(text)
	if next == nil {
		return ""
	}
	return projBlobID(next)
}

// classifyHeld is the full id of a commit. With an error, held is false only when git itself said, by ending with 1,
// that the name is of no one commit there; any other end says nothing of it.
func classifyHeld(d *Dist, ref string) (id string, held bool, err error) {
	if id, err = d.Commit(ref); err != nil {
		out := d.Git(nil, "rev-parse", "-q", "--verify", "--end-of-options", ref+"^{commit}")
		return "", out.Err != nil || out.Exit != 1, err
	}
	return id, true, nil
}

func (l *classifyLooker) orphans(old, core string) (rows []ClassifyFile, notes []string) {
	info, there, err := l.r.Proj.Lstat(old)
	if err != nil {
		l.refuse("project-unreadable", "%v", err)
		return nil, nil
	}
	if !there || !info.IsDir && !info.IsLink {
		return nil, nil
	}
	if info.IsLink {
		return nil, []string{old + " is a link: what it leads to was not searched for files an older layout left"}
	}
	files, _, err := l.r.Proj.Walk(old)
	if err != nil {
		l.refuse("project-unreadable", "%s could not be searched for files an older layout left: %v", old, err)
		return nil, nil
	}
	for _, at := range files {
		ours, ok := l.ours(at)
		if !ok {
			continue
		}
		path := core + strings.TrimPrefix(at, old)
		now, _ := base.MapToInstalled(path)
		rows = append(rows, ClassifyFile{Pass: "orphan", Git: 'O', Core: path, Project: at, Now: now,
			Bucket: classifyOrphan(ours, l.from[path], l.theirs[path])})
	}
	return rows, nil
}

// ClassifyUntangle asks of every core file that ships whether the project's copy is the release's. It is for a
// project whose stamp already names theirs, where nothing differs between the commits: both must be the same.
func ClassifyUntangle(w base.World, r ClassifyRefs) ClassifyAnswer[ClassifyFile] {
	l := classifyLook(r, "untangle")
	if len(l.refusals) > 0 {
		return ClassifyAnswer[ClassifyFile]{Refusals: l.refusals}
	}
	if r.Base != r.Theirs {
		l.refuse("two-releases", "it holds the project against one release, so --base and --theirs must name the same commit")
		return ClassifyAnswer[ClassifyFile]{Refusals: l.refusals}
	}
	var rows []ClassifyFile
	for _, core := range l.names {
		dir, isTest := classifyFixture(core)
		ships := isTest && l.theirs[dir+"/.dist-only"].Blob == "" ||
			slices.ContainsFunc(classifyCore, func(spec string) bool { return classifyMatch(spec, core) })
		if !ships {
			continue
		}
		row := ClassifyFile{Pass: "untangle", Git: 'U', Core: core}
		var placed bool
		if row.Project, placed = base.MapToInstalled(core); !placed {
			row.Bucket = ClassifyNotPlaced
		} else if ours, ok := l.ours(row.Project); ok {
			row.Bucket = classifyUntangled(ours, l.from[core], l.theirs[core])
		} else {
			continue
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		l.refuse("nothing-listed", "theirs holds no core file that ships, so nothing was compared")
	}
	return classifyAnswered(l, rows, nil)
}

// ClassifyTemplates answers for the files made from a template at setup, in the order of the list.
func ClassifyTemplates(w base.World, r ClassifyRefs) ClassifyAnswer[ClassifyTemplate] {
	l := classifyLook(r, "templates")
	if len(l.refusals) > 0 {
		return ClassifyAnswer[ClassifyTemplate]{Refusals: l.refusals}
	}
	var rows []ClassifyTemplate
	for _, s := range classifyTemplateSites {
		if there, ok := l.isFile(s.Project); ok {
			rows = append(rows, ClassifyTemplate{Template: s.Template, Project: s.Project,
				Bucket: classifyTemplate(there, l.from[s.Template].Blob, l.theirs[s.Template].Blob, s.Kind)})
		}
	}
	return classifyAnswered(l, rows, nil)
}
