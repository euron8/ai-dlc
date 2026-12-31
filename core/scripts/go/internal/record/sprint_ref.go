package record

import (
	"path"
	"strings"

	"ai-dlc/internal/base"
)

// sprintRef reads a tree at one commit. Every git it starts has replace objects off and a graft file that
// cannot exist, so a local rewrite of history does not change the answer, and ignores a repository named by
// the caller's environment: the tree's own repository is the one read.
type sprintRef struct {
	w      base.World
	s      *SprintSchema
	tree   string
	full   string          // the commit
	known  map[string]bool // "<commit>:<path>" is a file there
	listed map[string][]string
	unread error // the first listing git failed at
}

var sprintGitEnv = []string{"GIT_NO_REPLACE_OBJECTS=1", "GIT_GRAFT_FILE=/dev/null/ai-dlc-no-grafts"}

// git runs one git command in the tree; ok is false when it could not run or failed.
func (r *sprintRef) git(stdin []byte, args ...string) ([]byte, bool) {
	argv := append([]string{"git", "-c", "core.quotePath=off"}, args...)
	out := r.w.Run(base.Cmd{Dir: r.tree, Argv: argv, Stdin: stdin, Env: sprintGitEnv, Unset: base.GitVars()})
	return out.Stdout, out.Err == nil && out.Exit == 0
}

func (r *sprintRef) words(args ...string) ([]string, bool) {
	out, ok := r.git(nil, args...)
	return base.FieldsAwk(string(out)), ok
}

// sprintRefOpen resolves a ref to a commit of the tree's repository.
func sprintRefOpen(w base.World, tree, ref string) (*sprintRef, error) {
	s, err := SprintLoadSchema(w)
	if err != nil {
		return nil, err
	}
	r := &sprintRef{w: w, s: s, tree: tree, known: map[string]bool{}, listed: map[string][]string{}}
	if ref == "" || strings.HasPrefix(ref, "-") {
		return nil, sprintBroken("ref does not resolve in %s: %q", base.ShownName(tree), ref)
	}
	full, ok := r.words("rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if !ok || len(full) != 1 {
		return nil, sprintBroken("ref does not resolve in %s: %s", base.ShownName(tree), base.ShownName(ref))
	}
	r.full = full[0]
	return r, nil
}

// objects reads names through one batch process: content, or with headers only just the kind.
func (r *sprintRef) objects(specs []string, content bool) ([]sprintRefObject, error) {
	if len(specs) == 0 {
		return nil, nil
	}
	mode := "--batch-check"
	if content {
		mode = "--batch"
	}
	out, ok := r.git([]byte(strings.Join(specs, "\n")+"\n"), "cat-file", mode)
	if !ok {
		return nil, sprintBroken("git cat-file failed in %s", base.ShownName(r.tree))
	}
	objs, err := sprintBatchParse(out, len(specs), content)
	if err != nil {
		return nil, sprintBroken("%v", err)
	}
	return objs, nil
}

// learn asks, in one process, which of the paths are files at a commit.
func (r *sprintRef) learn(commit string, paths []string) error {
	var specs, asked []string
	for _, p := range paths {
		key := commit + ":" + p
		if _, done := r.known[key]; done {
			continue
		}
		r.known[key] = false
		if sprintRefPathOK(p) {
			specs, asked = append(specs, key), append(asked, key)
		}
	}
	objs, err := r.objects(specs, false)
	if err != nil {
		return err
	}
	for i, o := range objs {
		r.known[asked[i]] = o.Kind == "blob"
	}
	return nil
}

// names lists the files directly inside a directory at the commit. A listing git failed at is noted in unread:
// resolveAll answers with it.
func (r *sprintRef) names(dir string) []string {
	dir = path.Clean(dir)
	if !sprintRefPathOK(dir) {
		return nil
	}
	if got, done := r.listed[dir]; done {
		return got
	}
	out, ok := r.git(nil, "ls-tree", "-z", r.full, "--", dir+"/")
	if !ok {
		if r.unread == nil {
			r.unread = sprintBroken("git ls-tree of %s failed in %s", base.ShownName(dir), base.ShownName(r.tree))
		}
		return nil
	}
	r.listed[dir] = sprintTreeNames(out, dir)
	return r.listed[dir]
}

// resolveAll resolves every entry's story file at a commit, asking for all candidates at once. names may be
// nil: then only the declared and exact-name candidates are tried.
func (r *sprintRef) resolveAll(commit string, entries []SprintEntry, sprint int, names func(string) []string) ([]string, error) {
	cands := make([]sprintCands, len(entries))
	var all []string
	for i, e := range entries {
		cands[i] = sprintCandidates(r.s, r.tree, sprintViewRel(SprintImplementation), e.Key, e.Fields["file"], sprint)
		all = append(all, cands[i].Paths...)
	}
	if err := r.learn(commit, all); err != nil {
		return nil, err
	}
	if names == nil {
		names = func(string) []string { return nil }
	}
	out := make([]string, len(entries))
	for i := range entries {
		out[i], _ = sprintResolve(cands[i], func(p string) bool { return r.known[commit+":"+p] }, names)
	}
	if r.unread != nil {
		return nil, r.unread
	}
	return out, nil
}

// view reads the implementation view at the commit, by the reader its caller names; found is false when it is not tracked
// there.
func (r *sprintRef) view(parsed sprintReader) (f SprintFile, found bool, err error) {
	rel := sprintViewRel(SprintImplementation)
	if err := r.learn(r.full, []string{rel}); err != nil {
		return f, false, err
	}
	if !r.known[r.full+":"+rel] {
		return f, false, nil
	}
	objs, err := r.objects([]string{r.full + ":" + rel}, true)
	if err != nil {
		return f, false, err
	}
	f, err = parsed(r.s, objs[0].Data, rel+" at "+sprintShort(r.full))
	return f, err == nil, err
}

// listable reads the view at the commit for the readers that need its entries: a view that is not tracked,
// carries no sprint, or whose stories block is not a mapping with entries gives no answer.
func (r *sprintRef) listable(parsed sprintReader) (SprintFile, error) {
	rel, short := sprintViewRel(SprintImplementation), sprintShort(r.full)
	f, found, err := r.view(parsed)
	switch {
	case err != nil:
		return f, err
	case !found:
		return f, sprintRefused("", "no %s view tracked at %s (%s)", SprintImplementation, short, base.ShownName(rel))
	case !f.HasSprint:
		return f, sprintRefused("", "%s carries no `sprint:` at %s", base.ShownName(rel), short)
	case f.StoriesState != SprintOK:
		return f, sprintRefused("", "%s `stories:` is %s at %s", base.ShownName(rel), f.StoriesState, short)
	}
	return f, nil
}

// SprintReadAt reads the implementation view as a commit holds it, never the working tree. found is false
// when the view is not tracked there.
func SprintReadAt(w base.World, tree, ref string) (f SprintFile, found bool, err error) {
	r, err := sprintRefOpen(w, tree, ref)
	if err != nil {
		return f, false, err
	}
	return r.view(sprintParsedNulAsText)
}

// SprintStoriesAt lists the implementation view's entries as a commit holds them, each resolved against the
// files tracked at that commit. A view that gives no answer there is an error, never an empty list. The commit is the
// frozen one, which its author can mend by a later commit, so a NUL byte in the view is refused.
func SprintStoriesAt(w base.World, tree, ref string) ([]SprintStory, error) {
	return sprintStoriesAt(w, tree, ref, sprintParsedFrozen)
}

// SprintStoriesAtBase is SprintStoriesAt at a base, a commit already in history that nothing can mend: a NUL byte in
// the view is read as text.
func SprintStoriesAtBase(w base.World, tree, ref string) ([]SprintStory, error) {
	return sprintStoriesAt(w, tree, ref, sprintParsedNulAsText)
}

func sprintStoriesAt(w base.World, tree, ref string, parsed sprintReader) ([]SprintStory, error) {
	r, err := sprintRefOpen(w, tree, ref)
	if err != nil {
		return nil, err
	}
	f, err := r.listable(parsed)
	if err != nil {
		return nil, err
	}
	resolved, err := r.resolveAll(r.full, f.Entries, f.Sprint, r.names)
	if err != nil {
		return nil, err
	}
	out := make([]SprintStory, len(f.Entries))
	for i, e := range f.Entries {
		out[i] = SprintStory{Key: e.Key, Status: e.Fields["status"], File: e.Fields["file"], Resolved: resolved[i], Line: e.Line}
	}
	return out, nil
}

// SprintStoryStatusAt reads one story's status and its entry's status from a commit. The story half is
// answered even when the view half gives no answer; an error is a ref or a git that
// failed, or a view that answers nothing (a NUL byte in it, or a sprint number that cannot be read).
func SprintStoryStatusAt(w base.World, tree, ref, story string) (SprintStoryAt, error) {
	var at SprintStoryAt
	r, err := sprintRefOpen(w, tree, ref)
	if err != nil {
		return at, err
	}
	storyRel, short := path.Clean(story), sprintShort(r.full)
	if err := r.learn(r.full, []string{storyRel}); err != nil {
		return at, err
	}
	if !r.known[r.full+":"+storyRel] {
		at.How = "not tracked at " + short
	} else {
		objs, err := r.objects([]string{r.full + ":" + storyRel}, true)
		if err != nil {
			return at, err
		}
		at.Tracked = true
		at.Status, at.How, _ = r.s.StoryFileStatus(string(objs[0].Data))
	}
	f, err := r.listable(sprintParsedFrozen)
	if err != nil {
		if se, ok := err.(*SprintError); ok && se.Exit == 1 {
			at.RowWhy, at.ViewMissing = se.Msg, true
			return at, nil
		}
		return at, err
	}
	resolved, err := r.resolveAll(r.full, f.Entries, f.Sprint, r.names)
	if err != nil {
		return at, err
	}
	var hits []sprintRowHit
	for i, e := range f.Entries {
		if resolved[i] != "" && resolved[i] == storyRel {
			st, has := e.Fields["status"]
			hits = append(hits, sprintRowHit{Key: e.Key, Status: st, HasStatus: has, Line: e.Line})
		}
	}
	sprintRowDecide(&at, hits, sprintViewRel(SprintImplementation), storyRel, short, f.Sprint)
	return at, nil
}

// SprintViewHistory reads what the commits of the implementation view added or removed, from the commit
// reachable from ref that created the sprint's stories directory through ref. The creation is chosen by
// ancestry, never by date. Unknown history is an error, never an empty answer: a shallow repository, a view
// that reads another sprint at ref or at the base, a story outside the sprint's stories directory, no
// creating commit or several unrelated ones, any git failure. With withKey the pairs are filled, and with a
// base as well the window.
func SprintViewHistory(w base.World, tree, ref, baseRef string, sprint int, story string, withKey bool) (SprintHistory, error) {
	var h SprintHistory
	r, err := sprintRefOpen(w, tree, ref)
	if err != nil {
		return h, err
	}
	// A shallow boundary reads as a root, so the history is unknown there.
	shallow, ok := r.words("rev-parse", "--is-shallow-repository")
	if !ok || len(shallow) != 1 {
		return h, sprintBroken("cannot tell whether %s is a shallow repository", base.ShownName(tree))
	}
	if shallow[0] != "false" {
		return h, sprintRefused("", "%s is a shallow repository; its boundary reads as a root", base.ShownName(tree))
	}
	if baseRef != "" {
		b, ok := r.words("rev-parse", "--verify", "--quiet", baseRef+"^{commit}")
		if strings.HasPrefix(baseRef, "-") || !ok || len(b) != 1 {
			return h, sprintBroken("the base does not resolve in %s: %s", base.ShownName(tree), base.ShownName(baseRef))
		}
		baseRef = b[0]
	}
	full, short, viewRel := r.full, sprintShort(r.full), sprintViewRel(SprintImplementation)

	// The view must read the sprint at the ref and at the base: a range whose view moved to another sprint
	// is unknown history, never another stories directory.
	ends := []string{full + ":" + viewRel}
	labels := []string{""}
	if baseRef != "" {
		ends, labels = append(ends, baseRef+":"+viewRel), append(labels, "the base ")
	}
	objs, err := r.objects(ends, true)
	if err != nil {
		return h, err
	}
	for i, o := range objs {
		reads := "none"
		if o.Kind == "blob" {
			parsed := sprintParsedFrozen
			if labels[i] != "" {
				parsed = sprintParsedNulAsText // the base
			}
			f, err := parsed(r.s, o.Data, viewRel+" at "+labels[i]+sprintShort(strings.SplitN(ends[i], ":", 2)[0]))
			if err != nil {
				return h, err
			}
			if f.HasSprint {
				if f.Sprint == sprint {
					continue
				}
				reads = sprintItoa(f.Sprint)
			}
		}
		return h, sprintRefused("", "%s reads `sprint: %s` at %s%s, which is not sprint %d; the history is read only over a range whose view is that sprint at both ends",
			viewRel, reads, labels[i], sprintShort(strings.SplitN(ends[i], ":", 2)[0]), sprint)
	}
	story = path.Clean(story)
	sdir := path.Clean(r.s.StoriesDir(sprint))
	if path.Dir(story) != sdir {
		return h, sprintRefused("", "%s is not in sprint %d's stories directory %s", base.ShownName(story), sprint, base.ShownName(sdir))
	}

	// The creation, by ancestry: a commit adding a file under the directory whose first parent has none.
	adds, ok := r.words("log", "--full-history", "--no-renames", "--diff-filter=A", "--format=%H", full, "--", sdir)
	if !ok {
		return h, sprintBroken("git log over %s failed at %s", base.ShownName(sdir), short)
	}
	parents := make([]string, len(adds))
	for i, c := range adds {
		parents[i] = c + "^1:" + sdir
	}
	had, err := r.objects(parents, false)
	if err != nil {
		return h, err
	}
	var born []string
	for i, c := range adds {
		if had[i].Kind == "" {
			born = append(born, c)
		}
	}
	if len(born) == 0 {
		return h, sprintRefused("", "no commit reachable from %s created %s", short, base.ShownName(sdir))
	}
	if len(born) > 1 {
		low, _ := r.words(append([]string{"merge-base", "--octopus"}, born...)...)
		if len(low) != 1 || !sprintIn(born, low[0]) {
			shorts := make([]string, len(born))
			for i, c := range born {
				shorts[i] = sprintShort(c)
			}
			return h, sprintRefused("", "%d commits reachable from %s created %s and none is an ancestor of the others (%s)", len(born), short, base.ShownName(sdir), strings.Join(shorts, ", "))
		}
		born = low
	}
	h.Since = born[0]

	pairsAt := func(specs []string) ([]map[SprintPair]bool, error) {
		objs, err := r.objects(specs, true)
		if err != nil {
			return nil, err
		}
		out := make([]map[SprintPair]bool, len(objs))
		for i, o := range objs {
			switch o.Kind {
			case "blob":
				out[i] = sprintPairsOf(r.s, o.Data)
			case "":
				out[i] = map[SprintPair]bool{}
			default:
				return nil, sprintBroken("%s is a %s, not a file", base.ShownName(specs[i]), o.Kind)
			}
		}
		return out, nil
	}
	walk, ok := r.words("rev-list", "--full-history", full, "--not", h.Since+"^@", "--", viewRel)
	if !ok {
		return h, sprintBroken("git rev-list over %s failed between %s and %s", base.ShownName(viewRel), sprintShort(h.Since), short)
	}
	var specs []string
	for _, c := range walk {
		specs = append(specs, c+":"+viewRel, c+"^1:"+viewRel)
	}
	got, err := pairsAt(specs)
	if err != nil {
		return h, err
	}
	steps := make([]sprintHistoryStep, len(walk))
	for i, c := range walk {
		steps[i] = sprintHistoryStep{Commit: c, Cur: got[2*i], Prev: got[2*i+1]}
	}
	// The roll: a value the creating commit removed, which its parent's view resolved into an earlier
	// sprint's stories directory, is that sprint's story.
	retired := map[string]bool{}
	for _, st := range steps {
		if st.Commit != h.Since {
			continue
		}
		parent := h.Since + "^1"
		pv, err := r.objects([]string{parent + ":" + viewRel}, true)
		if err != nil {
			return h, err
		}
		if pv[0].Kind != "blob" {
			break
		}
		pf, err := sprintParsedNulAsText(r.s, pv[0].Data, viewRel+" at the parent of "+sprintShort(h.Since))
		if err != nil {
			return h, err
		}
		if !pf.HasSprint || pf.Sprint == sprint {
			break
		}
		pdir := path.Clean(r.s.StoriesDir(pf.Sprint))
		cur := sprintFilesOf(st.Cur)
		var removed []SprintEntry
		for v := range sprintFilesOf(st.Prev) {
			if !cur[v] {
				removed = append(removed, SprintEntry{Key: "-", Fields: map[string]string{"file": v}})
			}
		}
		resolved, err := r.resolveAll(parent, removed, pf.Sprint, nil)
		if err != nil {
			return h, err
		}
		for i, e := range removed {
			if resolved[i] != "" && path.Dir(resolved[i]) == pdir {
				retired[e.Fields["file"]] = true
			}
		}
	}
	files, pairs := sprintHistoryDecide(steps, h.Since, retired)
	if !withKey {
		h.Files = files
		return h, nil
	}
	h.Pairs = pairs
	if baseRef != "" {
		wwalk, ok := r.words("rev-list", "--full-history", full, "--not", baseRef, "--", viewRel)
		if !ok {
			return h, sprintBroken("git rev-list over %s failed between %s and %s", base.ShownName(viewRel), sprintShort(baseRef), short)
		}
		specs = nil
		for _, c := range append([]string{baseRef}, wwalk...) {
			specs = append(specs, c+":"+viewRel)
		}
		got, err := pairsAt(specs)
		if err != nil {
			return h, err
		}
		window := map[SprintPair]bool{}
		for _, m := range got {
			for p := range m {
				window[p] = true
			}
		}
		h.Window = sprintSortedPairs(window)
	}
	return h, nil
}
