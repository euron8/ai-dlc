package update

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
)

const (
	classifyLayerOverrides  = ".claude/skills/ai-dlc/overrides"
	classifyLayerExtensions = ".claude/skills/ai-dlc/extensions"
)

// ClassifyLayers compares every override and extension with the core text it stands on: an override from its own
// base_sha, an extension from the pull's base. An entry that stands has a row too, OVERRIDE-OK or EXTENSION-OK, so
// Clean is true only of a project with no layer entry; what blocks is Hard.
func ClassifyLayers(w base.World, r ClassifyRefs) ClassifyAnswer[ClassifyLayer] {
	l := classifyLayerOpen(r, "layers")
	return classifyAnswered(l.classifyLooker, classifyLayersOf(l.gather()).rows, l.notes)
}

// ClassifyAdjudicable is every layer entry a verdict can be recorded on in this pull, with the verdicts that clear
// it; one with none is still open. A core file that theirs does not have leaves no digest to record one under.
func ClassifyAdjudicable(w base.World, r ClassifyRefs) ClassifyAnswer[ClassifySubject] {
	l := classifyLayerOpen(r, "adjudicable")
	rows := classifyLayersOf(l.gather()).subjects()
	return classifyAnswered(l.classifyLooker, rows, l.notes)
}

// classifyLayerLoader reads what the judgement needs. What it cannot read is a refusal, and an entry that rests on
// it is not judged.
type classifyLayerLoader struct {
	*classifyLooker
	in    *classifyLayerInput
	notes []string
	bad   map[classifyLayerAt]bool
}

func classifyLayerOpen(r ClassifyRefs, detector string) *classifyLayerLoader {
	next := func(verb string, words ...string) string {
		return applyRun(verb, append(slices.Clone(words), "--dist", r.Dist.Dir())...)
	}
	return &classifyLayerLoader{classifyLooker: classifyLook(r, detector), bad: map[classifyLayerAt]bool{}, in: &classifyLayerInput{
		Base: r.Base, Theirs: r.Theirs, Next: next, Shared: map[string]bool{}, Core: map[classifyLayerAt]classifyLayerCore{},
		Changed: map[classifyLayerAt]bool{}, Moved: map[string]*string{}, Bases: map[string]classifyLayerBase{}, Fixtures: map[string]bool{}}}
}

func (l *classifyLayerLoader) gather() *classifyLayerInput {
	if l.r.Base == l.r.Theirs {
		l.notes = append(l.notes, "DRIFT-RANGE-DEGENERATE: base and theirs are the same commit, so no extension can have drifted between them and no "+
			"verdict on drift is asked for. That is silence, not a clean layer. Run it again with the base this pull started from.")
	}
	if _, _, err := StampRead(l.r.Proj); err != nil {
		l.refuse("stamp-unreadable", "%v", err)
	}
	l.known()
	l.shared()
	l.in.Overrides = l.entries(classifyLayerOverrides, l.override)
	l.in.Extensions = l.entries(classifyLayerExtensions, l.extension)
	l.evidence()
	return l.in
}

// known reads what theirs says of the statuses, and the project's register.
func (l *classifyLayerLoader) known() {
	contract, there, err := l.r.Dist.Show(l.r.Theirs, classifyLayerContractRel)
	if err == nil && there {
		if l.in.Known.Clauses, err = checks.LayerClauses(string(contract)); err == nil {
			l.in.Known.Supers, err = classifyLayerSupers(string(contract))
		}
	}
	if err != nil {
		l.refuse("contract-unreadable", "%s at theirs: %v", classifyLayerContractRel, err)
		return
	}
	schema, there, err := l.r.Dist.Show(l.r.Theirs, classifyLayerSchemaRel)
	if err == nil && there {
		l.in.Verdicts, err = classifyLayerVerdicts(schema)
	} else if err == nil && l.in.Known.adjudicates() {
		err = errors.New("it is not there, and the contract asks for verdicts")
	}
	if err != nil {
		l.refuse("vocabulary-unreadable", "%s at theirs: %v", classifyLayerSchemaRel, err)
		return
	}
	text, there, err := l.r.Proj.Read(KeyRegisterRel)
	if err == nil && !there {
		var link bool
		if _, link, err = l.r.Proj.Lstat(KeyRegisterRel); err == nil && link {
			err = errors.New("it is a link to nothing")
		}
	}
	if err == nil {
		l.in.Register, err = classifyLayerRegister(string(text))
	}
	if err != nil {
		l.refuse("register-unreadable", "%s: %v", KeyRegisterRel, err)
		return
	}
	l.in.Asked = true
}

// shared finds the titles that head a section in two rulebook files or more: the form of a document, not a section
// core and a project could both have.
func (l *classifyLayerLoader) shared() {
	globs, err := classifyRulebook(l.r.Dist, l.r.Theirs)
	if err != nil {
		l.refuse("rulebook-unreadable", "%v", err)
		return
	}
	seen := map[string]bool{}
	for _, f := range l.names {
		if !classifyRulebookHas(globs, f) {
			continue
		}
		text, _, err := l.r.Dist.Show(l.r.Theirs, f)
		if err != nil {
			l.refuse("release-unreadable", "%v", err)
			continue
		}
		for _, t := range classifyLayerTitles(string(text)) {
			l.in.Shared[t] = l.in.Shared[t] || seen[t]
			seen[t] = true
		}
	}
	if !slices.Contains(classifyLayerValues(l.in.Shared), true) {
		l.notes = append(l.notes, "no heading is shared by two rulebook files at theirs, so rows on headings that are only a document's form are to be expected")
	}
}

func classifyLayerValues(m map[string]bool) (out []bool) {
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

// core reads one path at one commit, once.
func (l *classifyLayerLoader) core(ref, target string) (classifyLayerCore, bool) {
	at := classifyLayerAt{ref, classifyLayerCorePath(target)}
	if c, had := l.in.Core[at]; had || l.bad[at] {
		return c, had
	}
	e, there, err := l.r.Dist.find(ref, at.Path)
	c := classifyLayerCore{There: there, Blob: e.id}
	if err == nil && there && e.kind == "blob" {
		var text []byte
		text, _, err = l.r.Dist.Show(ref, at.Path)
		c.Text = string(text)
	}
	if err != nil {
		l.bad[at] = true
		l.refuse("release-unreadable", "%v", err)
		return c, false
	}
	l.in.Core[at] = c
	return c, true
}

// both reads a core file at the commit an entry is compared from and at theirs, and whether it differs.
func (l *classifyLayerLoader) both(from, target string) bool {
	_, a := l.core(from, target)
	_, b := l.core(l.r.Theirs, target)
	if !a || !b {
		return false
	}
	at := classifyLayerAt{from, classifyLayerCorePath(target)}
	if _, had := l.in.Changed[at]; had {
		return true
	}
	changes, err := l.r.Dist.Changes(from, l.r.Theirs, at.Path)
	if err != nil {
		l.refuse("release-unreadable", "%v", err)
		return false
	}
	l.in.Changed[at] = len(changes) > 0
	return true
}

// entries reads the files of a layer directory; need reads what one of them rests on.
func (l *classifyLayerLoader) entries(dir string, need func(classifyLayerEntry) bool) []classifyLayerEntry {
	var out []classifyLayerEntry
	for _, e := range l.layer(dir, false) {
		if need(e) {
			out = append(out, e)
		}
	}
	return out
}

// layer reads every entry of a layer directory.
func (l *classifyLooker) layer(dir string, readme bool) (out []classifyLayerEntry) {
	for _, path := range l.layerFiles(dir, true, readme) {
		data, there, err := l.r.Proj.Read(path)
		switch {
		case err == nil && !there:
			err = errors.New(base.ShownName(path) + " went away while it was read")
		case err == nil && slices.Contains(data, 0):
			err = errors.New(base.ShownName(path) + " is not text: it has a zero byte")
		case err == nil && !classifyLayerSpelled(string(data)): // one locale of the shell stops here
			err = errors.New(base.ShownName(path) + " names what it shadows or extends in bytes that are no UTF-8")
		}
		if err != nil {
			l.refuse("entry-unreadable", "%v", err)
			continue
		}
		out = append(out, classifyLayerEntry{Path: path, Text: string(data), Blob: projBlobID(data)})
	}
	return out
}

// layerFiles is every .md file below a layer directory, a README.md only when it is asked for. The directory itself may be a link. One
// below it that is a link is refused, never passed over; a linked file is read.
func (l *classifyLooker) layerFiles(dir string, top, readme bool) (out []string) {
	lost := func(at string, why any) { l.refuse("layer-unreadable", "%s: %v", base.ShownName(at), why) }
	if top {
		info, there, err := l.r.Proj.Stat(dir)
		if err == nil && !there {
			if _, there, err = l.r.Proj.Lstat(dir); err == nil && !there {
				return nil
			}
		}
		if err == nil && !info.IsDir {
			err = errors.New("it is there and is no directory")
		}
		if err != nil {
			lost(dir, err)
			return nil
		}
	}
	at, err := l.r.Proj.Path(dir)
	var names []string
	if err == nil {
		names, err = l.r.Proj.w.FS.ReadDir(at)
	}
	if err != nil {
		lost(dir, err)
		return nil
	}
	for _, name := range names {
		path := projBelow(dir, name)
		info, there, err := l.r.Proj.Lstat(path)
		link := info.IsLink
		if err == nil && link {
			info, there, err = l.r.Proj.Stat(path)
		}
		entry := strings.HasSuffix(name, ".md") && (readme || name != "README.md")
		switch {
		case err != nil:
			lost(path, err)
		case there && info.IsDir && link:
			lost(path, "it is a link to a directory, which is not entered")
		case there && info.IsDir:
			out = append(out, l.layerFiles(path, false, readme)...)
		case link && !there:
			lost(path, "it is a link to nothing")
		case entry && !there:
			lost(path, "it went away while the directory was read")
		case entry && !info.IsRegular:
			lost(path, "it is not a plain file")
		case entry:
			out = append(out, path)
		}
	}
	slices.Sort(out)
	return out
}

func (l *classifyLayerLoader) override(e classifyLayerEntry) bool {
	shadows, sha := checks.LayerField(e.Text, "shadows"), checks.LayerField(e.Text, "base_sha")
	target := classifyLayerTarget(shadows)
	if target == "" || sha == "" {
		return true
	}
	from, ok := l.commit(sha)
	if !ok || from.Release == "" {
		return ok
	}
	ok = l.both(from.Release, target)
	for _, p := range classifyLayerParts(shadows) {
		ok = l.both(from.Release, p.File) && ok
	}
	return ok
}

// commit asks both repositories for a base_sha. git ends with 1 for a name that is no commit there; any other end
// is no answer.
func (l *classifyLayerLoader) commit(sha string) (classifyLayerBase, bool) {
	if b, had := l.in.Bases[sha]; had && b.Unasked == "" { // a failure is asked again
		return b, true
	}
	args := []string{"rev-parse", "-q", "--verify", "--end-of-options", sha + "^{commit}"}
	var b classifyLayerBase
	out := l.r.Dist.Git(nil, args...)
	id := strings.TrimSuffix(string(out.Stdout), "\n")
	switch {
	case out.Err == nil && out.Exit == 0 && distIsID(id):
		b.Release = id
	case out.Err != nil || out.Exit != 1:
		l.refuse("release-unreadable", "base_sha %s could not be asked of the release%s", base.ShownName(sha), distSaid(out))
		return b, false
	default:
		out = l.r.Proj.Git(nil, args...)
		if b.Project = out.Err == nil && out.Exit == 0; b.Project {
			said := l.r.Proj.Git(nil, "log", "-1", "--no-color", "--format=%s", "--end-of-options", sha)
			subject := []rune(strings.TrimSuffix(string(said.Stdout), "\n"))
			b.Subject = string(subject[:min(len(subject), 40)])
		} else if out.Err != nil || out.Exit != 1 {
			b.Unasked = fmt.Sprintf("git ended with %d", out.Exit)
		}
	}
	l.in.Bases[sha] = b
	return b, true
}

func (l *classifyLayerLoader) extension(e classifyLayerEntry) bool {
	hook := classifyLayerHook(e.Text)
	if hook == "" {
		return true
	}
	ok := l.both(l.r.Base, hook)
	for _, f := range classifyLayerFixtures(e.Text) {
		dir, inside := classifyLayerFixtureDir(f)
		if !inside {
			continue
		}
		is, read := l.isDir(dir)
		l.in.Fixtures[dir], ok = is, ok && read
	}
	return ok
}

// evidence reads what only a recorded verdict needs: the lines a pull moved, and whether an entry has edits that
// are not committed.
func (l *classifyLayerLoader) evidence() {
	for _, list := range [][]classifyLayerEntry{l.in.Overrides, l.in.Extensions} {
		for i, e := range list {
			if slices.ContainsFunc(l.in.Register, func(r classifyLayerRecord) bool { return r.Entry == e.Path }) {
				out := l.r.Proj.Git(nil, "--literal-pathspecs", "diff", "--quiet", "--no-ext-diff", "--no-textconv", "--", e.Path)
				if out.Err != nil || out.Exit > 1 {
					l.refuse("project-unreadable", "whether %s has edits that are not committed could not be asked%s", base.ShownName(e.Path), distSaid(out))
				}
				list[i].Edited = out.Exit == 1
			}
		}
	}
	for _, e := range l.in.Extensions {
		hook := classifyLayerHook(e.Text)
		core, path := l.in.at(l.r.Theirs, hook), classifyLayerCorePath(hook)
		if _, had := l.in.Moved[path]; had || hook == "" || !core.There {
			continue
		}
		digest := classifyLayerDigest(e.Blob, core.Blob)
		if !slices.ContainsFunc(l.in.Register, func(r classifyLayerRecord) bool { return r.Read && r.Digest == digest }) {
			continue
		}
		out := l.r.Dist.Git(nil, "--literal-pathspecs", "-c", "diff.interHunkContext=0", "diff", "--diff-algorithm=myers", "--indent-heuristic",
			"--no-ext-diff", "--no-textconv", "--no-color", "--text", "-U0", l.r.Base, l.r.Theirs, "--", path)
		if out.Err != nil || out.Exit != 0 {
			l.in.Moved[path] = nil
			l.refuse("release-unreadable", "the change of %s could not be read%s", base.ShownName(path), distSaid(out))
			continue
		}
		moved := classifyLayerMoved(string(out.Stdout))
		l.in.Moved[path] = &moved
	}
}
