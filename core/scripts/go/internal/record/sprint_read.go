package record

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"ai-dlc/internal/base"
)

// SprintError is why a sprint function gave no answer. Exit 1: the project's state refuses it (the views
// disagree, a view has no sprint key, a mapping in a shape no reader takes). Exit 2: the work could not be
// done (a file, the schema or git could not be read; a write failed).
type SprintError struct {
	Exit    int
	Outcome string // for Exit 1, the word a caller branches on, where one is defined
	Msg     string
	// For a status file that answers nothing, why, without the file's name.
	Unanswered error
	// SprintFile.NulLine of that file, 0 for none. It can be set where Unanswered names another cause.
	NulLine int
}

func (e *SprintError) Error() string { return e.Msg }

func sprintRefused(outcome, format string, a ...any) *SprintError {
	return &SprintError{Exit: 1, Outcome: outcome, Msg: fmt.Sprintf(format, a...)}
}

func sprintBroken(format string, a ...any) *SprintError {
	return &SprintError{Exit: 2, Msg: fmt.Sprintf(format, a...)}
}

// sprintResult turns an error into a verb's result: its text on standard error, its exit, its outcome.
func sprintResult(w base.World, verb string, err error) base.Result {
	var se *SprintError
	if !errors.As(err, &se) {
		se = &SprintError{Exit: 2, Msg: err.Error()}
	}
	fmt.Fprintf(w.Stderr, "%s: %s\n", verb, base.ShownName(se.Msg))
	res := base.Result{Exit: se.Exit}
	if se.Outcome != "" {
		res.Values = map[string]string{"outcome": se.Outcome}
	}
	return res
}

const sprintSchemaDist = "core/schemas/sprint-status.json"

// SprintLoadSchema reads the schema of the engine that is running: under the project root, where the layout
// puts it. Never from the tree being read, and from no environment variable. A schema that cannot be read or
// compiled is an error; this package has no patterns of its own to fall back on.
func SprintLoadSchema(w base.World) (*SprintSchema, error) {
	rel, ok := base.InLayout(w.Layout, sprintSchemaDist)
	if !ok {
		return nil, sprintBroken("the layout places no schema file")
	}
	p := w.Root + "/" + rel
	data, err := w.FS.ReadFile(p)
	if err != nil {
		return nil, sprintBroken("cannot read the schema %s (the one statement of this file's grammar; nothing here guesses it): %v", base.ShownName(p), err)
	}
	s, err := sprintParseSchema(data)
	if err != nil {
		return nil, sprintBroken("%s: %v", base.ShownName(p), err)
	}
	return s, nil
}

// SprintTree is the tree a sprint verb reads: rootFlag when given (a relative one against where the caller
// stands); otherwise the nearest directory at or above the caller that holds a view, the walk ending at the
// first one that holds .git; otherwise the project root. rootFlag is taken as the system resolves it; one
// that does not resolve is an error, and so is a look on the way up that fails for any reason but that nothing
// is there: the walk never goes past a directory it could not judge.
func SprintTree(w base.World, rootFlag string) (string, error) {
	if rootFlag != "" {
		tree, err := base.PhysicalNew(w.FS, w.Cwd, rootFlag)
		if err != nil {
			return "", sprintBroken("--root %s does not resolve: %v", base.ShownName(rootFlag), err)
		}
		return tree, nil
	}
	var steps []sprintWalkStep
	for d := path.Clean(w.Cwd); d != "" && d != "." && d != "/"; d = path.Dir(d) {
		st := sprintWalkStep{Dir: d}
		for _, v := range SprintViews {
			there, err := sprintIsFile(w, SprintViewPath(d, v))
			if err != nil {
				return "", err
			}
			st.HasView = st.HasView || there
		}
		if _, err := w.FS.Lstat(d + "/.git"); err == nil {
			st.HasGit = true
		} else if !base.NothingThere(err) {
			return "", sprintBroken("cannot look at %s: %v", base.ShownName(d+"/.git"), err)
		}
		steps = append(steps, st)
		if st.HasView || st.HasGit {
			break
		}
	}
	return sprintPickTree(steps, w.Root), nil
}

// sprintIsFile reports whether a path, links followed, is something other than a directory. Nothing there is
// no; a look that fails for any other reason is an error.
func sprintIsFile(w base.World, p string) (bool, error) {
	st, err := w.FS.Stat(p)
	if err != nil {
		if base.NothingThere(err) {
			return false, nil
		}
		return false, sprintBroken("cannot look at %s: %v", base.ShownName(p), err)
	}
	return !st.IsDir, nil
}

// The three things a path can be, for roll and for the check made before a write.
const (
	sprintAbsent  = "absent" // nothing there, not even a link
	sprintIsAFile = "file"   // a file, links followed
	sprintOther   = "other"  // a directory, or a link that leads nowhere
)

// sprintSeen is what one path held when it was looked at.
type sprintSeen struct {
	Path string
	Kind string
	Data []byte // for a file
}

// sprintLook reads what a path holds now.
func sprintLook(w base.World, p string) (sprintSeen, error) {
	s := sprintSeen{Path: p, Kind: sprintAbsent}
	if _, err := w.FS.Lstat(p); err != nil {
		if errors.Is(err, fs.ErrNotExist) || sprintUnderAFile(w, p) {
			return s, nil
		}
		return s, sprintBroken("cannot look at %s: %v", base.ShownName(p), err)
	}
	st, err := w.FS.Stat(p)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return s, sprintBroken("cannot look at %s: %v", base.ShownName(p), err)
	}
	if err != nil || st.IsDir {
		s.Kind = sprintOther // a directory, or a link that leads nowhere
		return s, nil
	}
	if !st.IsRegular {
		return s, sprintBroken("cannot read %s: it is no plain file", base.ShownName(p))
	}
	data, err := w.FS.ReadFile(p)
	if err != nil {
		return s, sprintBroken("cannot read %s: %v", base.ShownName(p), err)
	}
	s.Kind, s.Data = sprintIsAFile, data
	return s, nil
}

// sprintUnderAFile reports whether a directory on the way to p is a file: nothing can be there, and the look
// itself fails with an error that is not "does not exist".
func sprintUnderAFile(w base.World, p string) bool {
	for d := path.Dir(p); d != "/" && d != "."; d = path.Dir(d) {
		st, err := w.FS.Stat(d)
		if err == nil {
			return !st.IsDir
		}
		if errors.Is(err, fs.ErrNotExist) {
			return false
		}
	}
	return false
}

// sprintPhys is a path with every link that is there followed, as base.PhysicalPath gives it, except that a
// part that is missing or cannot be examined is kept by its name and the walk goes on: a writer makes the
// missing directories, so two paths that will be one file once they exist have one answer here already.
func sprintPhys(w base.World, p string) string {
	if !strings.HasPrefix(p, "/") {
		p = w.Cwd + "/" + p
	}
	rest := strings.Split(p, "/")
	done := ""
	for hops := 0; len(rest) > 0; {
		part := rest[0]
		rest = rest[1:]
		switch part {
		case "", ".":
			continue
		case "..":
			if i := strings.LastIndex(done, "/"); i >= 0 {
				done = done[:i]
			}
			continue
		}
		next := done + "/" + part
		st, err := w.FS.Lstat(next)
		if err != nil || !st.IsLink {
			done = next
			continue
		}
		to, err := w.FS.Readlink(next)
		if hops++; err != nil || hops > 255 {
			done = next
			continue
		}
		if strings.HasPrefix(to, "/") {
			done = ""
		}
		rest = append(strings.Split(to, "/"), rest...)
	}
	if done == "" {
		return "/"
	}
	return done
}

// sprintAliased is the refusal of a writer when two of the paths it works on are one file on disk (a link
// between the views, the freeze slots, the old-spelling freezes or the planner copies), "" when none are.
// A writer treats each of those paths as a file of its own; through such a link one write would land in
// another's file, so it writes nothing. A link to a file that is none of these paths is written through.
func sprintAliased(w base.World, paths []string) string {
	at := map[string]string{}
	for _, p := range paths {
		t := sprintPhys(w, p)
		if stored, err := namedFile(w, t); err == nil {
			t = stored // a link may ask for a file by another name than its stored one
		}
		if q, ok := at[t]; ok {
			return fmt.Sprintf("%s and %s are one file on disk (a link between them). This verb writes each as a file of its own and does not write through such a link; NOTHING was written. Remedy: replace the link with a file or a directory of its own, then re-run.", base.ShownName(q), base.ShownName(p))
		}
		at[t] = p
	}
	return ""
}

// sprintSeenPaths lists the paths of what was looked at.
func sprintSeenPaths(seen []sprintSeen) []string {
	out := make([]string, len(seen))
	for i, s := range seen {
		out[i] = s.Path
	}
	return out
}

// sprintUnchanged looks at each path again and names the first that no longer holds what it held: a hand or
// another program wrote it while this one ran.
func sprintUnchanged(w base.World, seen []sprintSeen) error {
	for _, was := range seen {
		now, err := sprintLook(w, was.Path)
		if err != nil {
			return err
		}
		if now.Kind != was.Kind || !bytes.Equal(now.Data, was.Data) {
			return sprintBroken("%s changed while this ran; nothing was written. Re-run.", base.ShownName(was.Path))
		}
	}
	return nil
}

// sprintStill looks again at one path among those seen, right before it is written, moved or removed: an
// edit made while the earlier files were being written is not overwritten either.
func sprintStill(w base.World, seen []sprintSeen, p string) error {
	for _, was := range seen {
		if was.Path != p {
			continue
		}
		now, err := sprintLook(w, p)
		if err != nil {
			return err
		}
		if now.Kind != was.Kind || !bytes.Equal(now.Data, was.Data) {
			return sprintBroken("%s changed while this ran; it was not written. Re-run.", base.ShownName(p))
		}
	}
	return nil
}

// sprintWrite writes a file through the World (a temporary file, then a rename: a reader sees the old bytes
// or the new ones), then reads it back. A link is written through, not replaced; an existing file keeps its
// mode.
func sprintWrite(w base.World, p string, data []byte, what string) error {
	if err := w.FS.Mkdir(path.Dir(p), 0o755); err != nil {
		return sprintBroken("%s: cannot make the directory of %s: %v", what, base.ShownName(p), err)
	}
	target, err := base.PhysicalPath(w.FS, w.Cwd, p)
	if err != nil {
		return sprintBroken("%s: cannot resolve %s: %v", what, base.ShownName(p), err)
	}
	mode := uint32(0o644)
	if st, err := w.FS.Stat(target); err == nil {
		mode = st.Mode
	}
	if err := w.FS.WriteFile(target, data, mode); err != nil {
		return sprintBroken("%s: cannot write %s: %v", what, base.ShownName(p), err)
	}
	back, err := w.FS.ReadFile(target)
	if err != nil || !bytes.Equal(back, data) {
		return sprintBroken("%s: %s does not read back as written (wrote %d bytes, read %d)", what, base.ShownName(p), len(data), len(back))
	}
	return nil
}

// SprintRead reads one view of a tree. found is false when the view is not there (a directory in its place
// counts as not there); an error is a view that is there and could not be read.
func SprintRead(w base.World, tree, view string) (f SprintFile, found bool, err error) {
	s, err := SprintLoadSchema(w)
	if err != nil {
		return f, false, err
	}
	return sprintReadView(w, s, tree, view)
}

func sprintReadView(w base.World, s *SprintSchema, tree, view string) (SprintFile, bool, error) {
	return sprintReadPath(w, s, SprintViewPath(tree, view))
}

func sprintReadPath(w base.World, s *SprintSchema, p string) (SprintFile, bool, error) {
	return sprintReadBy(w, s, p, sprintParsed)
}

func sprintReadBy(w base.World, s *SprintSchema, p string, parsed sprintReader) (SprintFile, bool, error) {
	got, err := sprintLook(w, p)
	if err != nil {
		return SprintFile{}, false, err
	}
	if got.Kind != sprintIsAFile {
		return SprintFile{}, false, nil
	}
	f, err := parsed(s, got.Data, got.Path)
	return f, err == nil, err
}

// SprintViewBytes is what one view of a tree holds, as it stands: no schema is read and nothing is judged. found is false
// when nothing is there, or a link that leads nowhere. Anything else that gives no bytes, a directory included, is an
// error, in the words of the file system.
func SprintViewBytes(w base.World, tree, view string) (data []byte, found bool, err error) {
	data, err = base.ReadPlain(w.FS, SprintViewPath(tree, view))
	if base.NothingThere(err) {
		return nil, false, nil
	}
	return data, err == nil, err
}

// sprintViewsOf reads every view of a tree that is there, in view order.
type sprintViewFile struct {
	View, Path string
	File       SprintFile
}

func sprintViewsOf(w base.World, s *SprintSchema, tree string) ([]sprintViewFile, error) {
	var out []sprintViewFile
	for _, v := range SprintViews {
		p := SprintViewPath(tree, v)
		f, found, err := sprintReadPath(w, s, p)
		if err != nil {
			return nil, err
		}
		if found {
			out = append(out, sprintViewFile{View: v, Path: p, File: f})
		}
	}
	return out, nil
}

// sprintTopsNulAsText reads every view of a tree that is there, in view order, with a NUL byte read as text. It goes on
// past a view that gives no answer and returns the first such error beside the views: of those, only the line a NUL byte
// leaves unread may then be asked for, because a view is missing among them or stands there with nothing but that line.
func sprintTopsNulAsText(w base.World, s *SprintSchema, tree string) (views []sprintViewTop, first error) {
	for _, v := range SprintViews {
		p := SprintViewPath(tree, v)
		f, found, err := sprintReadBy(w, s, p, sprintParsedNulAsText)
		if err != nil && first == nil {
			first = err
		}
		var se *SprintError
		switch {
		case found:
			views = append(views, sprintTops([]sprintViewFile{{View: v, Path: p, File: f}})...)
		case errors.As(err, &se) && se.NulLine > 0:
			views = append(views, sprintViewTop{View: v, Path: p, NulLine: se.NulLine})
		}
	}
	return views, first
}

// SprintFrozen reads the freeze of a closed sprint under one view: the slot, then the old spelling.
func SprintFrozen(w base.World, tree, view string, n int) (f SprintFile, at string, found bool, err error) {
	s, err := SprintLoadSchema(w)
	if err != nil {
		return f, "", false, err
	}
	for _, rel := range []string{sprintSlotRel(view, n), sprintLegacyRel(view, n)} {
		p := tree + "/" + rel
		f, found, err = sprintReadPath(w, s, p)
		if err != nil || found {
			return f, p, found, err
		}
	}
	return f, "", false, nil
}

// SprintIntensity is the validation intensity recorded for one sprint, dir being the sprint's own physical directory,
// which need not lie in the project, and sprint its digits. Three files are asked in this order: the status file in dir,
// the one beside dir, and the implementation view's beside the directory that one lies in. The first whose sprint is the
// one asked for answers, an empty value included, and from is its path; no later one is read. from is "" when none
// answers, and unread is then the last of them that has a value at `sprint:` which is no plain number. A file that is
// there and cannot be read, or that holds a NUL byte, or whose number is too large to hold, is an error.
func SprintIntensity(w base.World, dir, sprint string) (intensity, from, unread string, err error) {
	s, err := SprintLoadSchema(w)
	if err != nil {
		return "", "", "", err
	}
	views := path.Dir(dir)
	building := path.Dir(views) + "/" + path.Base(sprintArea(SprintImplementation))
	for _, d := range []string{dir, views, building} {
		p := d + "/" + sprintFileName
		f, there, err := sprintReadPath(w, s, p)
		switch {
		case err != nil:
			return "", "", "", err
		case !there:
		case sprintIsNumbered(f, sprint):
			return f.Intensity, p, "", nil
		case !f.HasSprint && f.Top["sprint"] != "":
			unread = p
		}
	}
	return "", "", unread, nil
}

// SprintStoriesDir is the stories directory of one sprint, from the root of a tree.
func SprintStoriesDir(w base.World, n int) (string, error) {
	s, err := SprintLoadSchema(w)
	if err != nil {
		return "", err
	}
	return s.StoriesDir(n), nil
}

// SprintStoryFileStatus reads a story file's status from its text; see SprintSchema.StoryFileStatus.
func SprintStoryFileStatus(w base.World, text string) (status, how string, ok bool, err error) {
	s, err := SprintLoadSchema(w)
	if err != nil {
		return "", "", false, err
	}
	status, how, ok = s.StoryFileStatus(text)
	return status, how, ok, nil
}

// sprintResolveOn resolves an entry's story file in the working tree. one is the file's path from the root of
// the tree (absolute for an absolute declaration); many holds every candidate when the name is ambiguous. A
// look or a listing that fails, for any reason but that nothing is there, is an error whatever else was found:
// the file it hid might have been the one.
func sprintResolveOn(w base.World, s *SprintSchema, tree, view string, e SprintEntry, sprint int) (one string, many []string, err error) {
	c := sprintCandidates(s, tree, sprintViewRel(view), e.Key, e.Fields["file"], sprint)
	one, many = sprintResolve(c,
		func(p string) bool {
			there, lerr := sprintIsFile(w, sprintUnder(tree, p))
			if err == nil {
				err = lerr
			}
			return there
		},
		func(dir string) []string {
			names, lerr := w.FS.ReadDir(sprintUnder(tree, dir))
			if lerr != nil && !base.NothingThere(lerr) && err == nil {
				err = sprintBroken("the story files in %s cannot be listed: %v", base.ShownName(sprintUnder(tree, dir)), lerr)
			}
			return names
		})
	if err != nil {
		return "", nil, err
	}
	return one, many, nil
}

// sprintReadText reads as text a story file that was found; one that cannot be read is an error.
func sprintReadText(w base.World, p string) (string, error) {
	data, err := base.ReadPlain(w.FS, p)
	if err != nil {
		return "", sprintBroken("cannot read %s: %v", base.ShownName(p), err)
	}
	return string(data), nil
}

// sprintSelected resolves --story against a tree's views.
func sprintSelected(w base.World, s *SprintSchema, tree, arg string, sprint int) ([]string, error) {
	views, err := sprintViewsOf(w, s, tree)
	if err != nil {
		return nil, err
	}
	var entries []sprintEntryNames
	for _, v := range views {
		for _, e := range v.File.Entries {
			en := sprintEntryNames{Key: e.Key}
			one, many, err := sprintResolveOn(w, s, tree, v.View, e, sprint)
			if err != nil {
				return nil, err
			}
			switch {
			case one != "":
				en.Names = []string{path.Base(one)}
			case len(many) > 0:
				for _, m := range many {
					en.Names = append(en.Names, path.Base(m))
				}
			case e.Fields["file"] != "":
				en.Names = []string{path.Base(e.Fields["file"])}
			}
			entries = append(entries, en)
		}
	}
	dir := s.StoriesDir(sprint)
	names, err := w.FS.ReadDir(tree + "/" + dir)
	if err != nil && !base.NothingThere(err) {
		return nil, sprintBroken("the story files of sprint %d cannot be listed: %v", sprint, err)
	}
	keys, usage := sprintSelect(arg, sprint, entries, names, dir)
	if usage != "" {
		return nil, sprintBroken("%s", usage)
	}
	return keys, nil
}

// sprintArgs reads a verb's arguments: every one is a flag; takes says which flags take a value. A flag
// given twice keeps the last value. ok is false for anything else.
func sprintArgs(args []string, takes map[string]bool) (vals map[string]string, ok bool) {
	vals = map[string]string{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		value, known := takes[a]
		if !known || !strings.HasPrefix(a, "--") {
			return nil, false
		}
		if !value {
			vals[a] = "1"
			continue
		}
		if i+1 >= len(args) {
			return nil, false
		}
		i++
		vals[a] = args[i]
	}
	return vals, true
}
