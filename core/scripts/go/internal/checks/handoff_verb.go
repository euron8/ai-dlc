package checks

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The rules on what a developer hands over with a story.
const (
	// HandoffEvidenceVerb judges the evidence of a story at the commit a reviewer will read.
	HandoffEvidenceVerb = "check handoff evidence"
	// HandoffStrategyVerb asks whether every row of the stories' strategy tables still resolves at a commit.
	HandoffStrategyVerb = "check handoff strategy"
	// HandoffSmokeVerb judges the smoke tests of a story alone.
	HandoffSmokeVerb = "check handoff smoke"
	// HandoffCapturesVerb lists the captures a story cites.
	HandoffCapturesVerb = "check handoff captures"
	// HandoffDarVerb prints the capture-heads block for a story's Dev Agent Record.
	HandoffDarVerb = "check handoff dar"
	// HandoffDarCheckVerb compares the block in the story with the one HandoffDarVerb prints.
	HandoffDarCheckVerb = "check handoff dar-check"
)

func init() {
	for _, v := range []base.Verb{
		{Name: HandoffEvidenceVerb, Usage: "[-C <dir>] [--gate2] <story> <base> <frozen>", Run: HandoffEvidence},
		{Name: HandoffStrategyVerb, Usage: "[-C <dir>] <ref> <story>...", Run: HandoffStrategy},
		{Name: HandoffSmokeVerb, Usage: "[-C <dir>] <story> <base> <frozen>", Run: HandoffSmoke},
		{Name: HandoffCapturesVerb, Usage: "[-C <dir>] <story> <frozen>", Run: HandoffCaptures},
		{Name: HandoffDarVerb, Usage: "[-C <dir>] <story> <frozen>", Run: HandoffDar},
		{Name: HandoffDarCheckVerb, Usage: "[-C <dir>] <story> <frozen>", Run: HandoffDarCheck},
	} {
		base.Register(v)
	}
}

// handoffRun is one verb's work: the repository it reads and what it has to say.
type handoffRun struct {
	w    base.World
	verb string
	top  string // the repository's top level, a physical path
	sub  bool   // the directory asked from is not the top level

	refused, warned, notes []string
	cannot                 string // why some part could not be judged; the first reason stands

	blobs   map[string]string
	zero    map[string]bool // the objects read whose bytes hold a NUL
	ignores *handoffIgnore
}

func (r *handoffRun) refuse(format string, a ...any) {
	r.refused = append(r.refused, checksLine(format, a...))
}
func (r *handoffRun) warn(format string, a ...any) {
	r.warned = append(r.warned, checksLine(format, a...))
}
func (r *handoffRun) note(format string, a ...any) {
	r.notes = append(r.notes, checksLine(format, a...))
}
func (r *handoffRun) stop(format string, a ...any) {
	if r.cannot == "" {
		r.cannot = checksLine(format, a...)
	}
}

// end says everything and answers. A refusal is exit 1 even when another part could not be judged; without one
// that part is exit 2; warnings change no exit. On Stderr the refusals come first, then what could not be judged,
// then the warnings; the notes are on Stdout. Values: "refused", "warnings", "notes" and "unevaluable", each a
// line for each, a key with nothing to say left out.
func (r *handoffRun) end(refusal, ok string) base.Result {
	res := base.Result{Values: map[string]string{}}
	put := func(key string, lines []string) {
		if len(lines) > 0 {
			res.Values[key] = strings.Join(lines, "\n")
		}
	}
	put("refused", r.refused)
	put("warnings", r.warned)
	put("notes", r.notes)
	for _, l := range r.refused {
		checksSay(r.w.Stderr, "%s", "REFUSED "+l)
	}
	if r.cannot != "" {
		put("unevaluable", []string{r.cannot})
		res = handoffCannot(r.w, r.verb, r.cannot, res)
	}
	for _, l := range r.warned {
		checksSay(r.w.Stderr, "%s", "WARN "+l)
	}
	for _, l := range r.notes {
		checksSay(r.w.Stdout, "%s", l)
	}
	switch {
	case len(r.refused) > 0:
		res.Exit = 1
		checksSay(r.w.Stderr, "%s: REFUSED — %s\n", r.verb, refusal)
	case res.Exit == 0:
		checksSay(r.w.Stdout, "%s: OK — %s\n", r.verb, ok)
	}
	return res
}

func handoffCannot(w base.World, verb, why string, res base.Result) base.Result {
	res.Exit = checksRefuse(w, "%s: UNEVALUABLE — %s", verb, why).Exit
	return res
}

// handoffOpen reads the arguments every form shares: -C, which must come first, names the directory whose
// repository is read; without it that is where the caller stands. least and most count the arguments after the
// options; most 0 is no limit.
func handoffOpen(w base.World, verb string, args []string, least, most int) (*handoffRun, []string, *base.Result) {
	fail := func(res base.Result) (*handoffRun, []string, *base.Result) { return nil, nil, &res }
	cannot := func(format string, a ...any) (*handoffRun, []string, *base.Result) {
		why := fmt.Sprintf(format, a...)
		return fail(handoffCannot(w, verb, why, base.Result{Values: map[string]string{"unevaluable": why}}))
	}
	from := "."
	if len(args) > 0 && args[0] == "-C" {
		if len(args) < 2 || args[1] == "" {
			return cannot("-C needs a directory")
		}
		from, args = args[1], args[2:]
	}
	if len(args) < least || most > 0 && len(args) > most {
		return fail(base.Usage(w, verb))
	}
	dir, err := checksAsked(w, w.Cwd, from)
	if st, serr := w.FS.Stat(from); err != nil || serr != nil || !st.IsDir {
		return cannot("not a directory: %s", from)
	}
	r := &handoffRun{w: w, verb: verb, top: dir, blobs: map[string]string{}, zero: map[string]bool{}}
	out := r.git("rev-parse", "--show-toplevel")
	if !carriedRan(out) || len(out.Stdout) < 2 {
		return cannot("no working tree of a git repository at %s", from)
	}
	if _, err := base.OwnGitDir(w, dir); err != nil {
		return cannot("%v", err)
	}
	if r.top, err = checksAsked(w, dir, strings.TrimSuffix(string(out.Stdout), "\n")); err != nil {
		return cannot("the top level of the repository at %s does not resolve: %v", from, err)
	}
	r.sub = dir != r.top
	return r, args, nil
}

// git runs git at the top level, blind to a repository the caller's environment names.
func (r *handoffRun) git(args ...string) base.Out {
	return r.w.Run(base.Cmd{Dir: r.top, Argv: append([]string{"git", "-c", "log.showSignature=false"}, args...),
		Unset: base.GitVars()})
}

// names splits a -z listing.
func handoffNames(out []byte) []string {
	if len(out) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
}

// commit resolves a ref to a commit; "" when it names none.
func (r *handoffRun) commit(ref string) string {
	sha, _ := r.named(ref)
	return sha
}

// named is commit for a caller that goes on without one: an error means git does not say.
func (r *handoffRun) named(ref string) (string, error) {
	if ref == "" || strings.HasPrefix(ref, "-") {
		return "", nil
	}
	out := r.git("rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if out.Err != nil || out.Exit > 1 {
		return "", checksErrorf("git does not say whether %s names a commit", ref)
	}
	if out.Exit != 0 {
		return "", nil
	}
	return carriedFirst(out.Stdout), nil
}

// changed lists the paths that differ between two commits, or a commit and the empty tree, within the pathspecs.
func (r *handoffRun) changed(from, to string, specs ...string) ([]string, error) {
	out := r.git(append([]string{"diff", "--name-only", "--no-renames", "-z", from, to, "--"}, specs...)...)
	if !carriedRan(out) {
		return nil, checksErrorf("git diff %s..%s failed, exit %d", handoffShort(from), handoffShort(to), out.Exit)
	}
	return handoffNames(out.Stdout), nil
}

// handoffTree is every path a commit tracks.
type handoffTree struct {
	sha   string
	names []string
	files map[string]string // a file's object; a submodule has none
}

func (r *handoffRun) tree(sha string) (handoffTree, error) {
	t := handoffTree{sha: sha, files: map[string]string{}}
	out := r.git("ls-tree", "-r", "-z", "--full-tree", sha)
	if !carriedRan(out) {
		return t, checksErrorf("the paths tracked at %s cannot be listed", handoffShort(sha))
	}
	for _, e := range handoffNames(out.Stdout) {
		meta, name, ok := strings.Cut(e, "\t")
		f := strings.Split(meta, " ")
		if !ok || len(f) != 3 {
			return t, checksErrorf("the paths tracked at %s cannot be read", handoffShort(sha))
		}
		t.names = append(t.names, name)
		if f[1] == "blob" {
			t.files[name] = f[2]
		}
	}
	return t, nil
}

func (t handoffTree) has(p string) bool { _, ok := t.files[p]; return ok }

// text is a tracked file's text at the commit, cleaned.
func (r *handoffRun) text(t handoffTree, p string) (string, error) {
	id := t.files[p]
	if s, ok := r.blobs[id]; ok && id != "" {
		return s, nil
	}
	out := r.git("cat-file", "blob", id)
	if id == "" || !carriedRan(out) {
		return "", checksErrorf("cannot read %s at %s", p, handoffShort(t.sha))
	}
	r.blobs[id], r.zero[id] = handoffClean(out.Stdout), handoffZero(string(out.Stdout))
	return r.blobs[id], nil
}

// handoffStory is a story as a verb reads it.
type handoffStory struct {
	path    string // from the top level
	tracked bool   // read from the commit; otherwise from the working tree
	zero    bool   // its bytes hold a NUL
	text    string
	lines   []string
}

// cited is the story without its capture-heads blocks, which cite nothing.
func (s handoffStory) cited() []string { return handoffStrip(s.lines) }

// story finds and reads a story: at the commit when it is tracked there, else from the working tree. A relative
// path is taken from the top level. A path or a link that leads outside the repository is an error.
func (r *handoffRun) story(t handoffTree, name string) (handoffStory, error) {
	s := handoffStory{path: name}
	if b := handoffBase(name); b == "" || b == "." || b == ".." {
		return s, checksErrorf("the story path names no file: %q", name)
	}
	at, err := checksAskedFile(r.w, r.top, name)
	if err != nil {
		return s, checksErrorf("the story's directory does not resolve: %s: %v", name, err)
	}
	rel, ok := r.within(at)
	if !ok {
		return s, checksErrorf("the story resolves outside the repository top level %s: %s", r.top, name)
	}
	s.path = rel
	if s.tracked = t.has(rel); s.tracked {
		s.text, err = r.text(t, rel)
		s.zero = r.zero[t.files[rel]]
	} else {
		s.text, err = r.loose(at, rel, t.sha)
		s.zero, s.text = handoffZero(s.text), handoffClean([]byte(s.text))
	}
	s.lines = strings.Split(s.text, "\n")
	return s, err
}

func (r *handoffRun) within(at string) (string, bool) {
	return strings.CutPrefix(at, strings.TrimRight(r.top, "/")+"/")
}

func (r *handoffRun) loose(at, rel, sha string) (string, error) {
	to, err := checksAsked(r.w, r.top, at)
	if err != nil {
		return "", checksErrorf("cannot read %s at %s or on disk: %v", rel, handoffShort(sha), err)
	}
	if _, ok := r.within(to); !ok {
		return "", checksErrorf("the story is a link to a file outside the repository top level %s: %s", r.top, rel)
	}
	if st, err := r.w.FS.Stat(to); err != nil || !st.IsRegular {
		return "", checksErrorf("cannot read %s at %s or on disk", rel, handoffShort(sha))
	}
	data, err := r.w.FS.ReadFile(to)
	if err != nil {
		return "", checksErrorf("cannot read %s at %s or on disk: %v", rel, handoffShort(sha), err)
	}
	return string(data), nil
}

// needText stops on a story with nothing in it: no rule passes for want of a text to read.
func (r *handoffRun) needText(s handoffStory) {
	if strings.Trim(s.text, handoffBlanks) == "" {
		r.stop("%s is empty", s.path)
	}
}

// whole refuses a story that holds a NUL byte: what is read of it is not what every reader sees there.
func (r *handoffRun) whole(s handoffStory) {
	if s.zero {
		r.refuse("story-nul %s: the story holds a NUL byte, so its lines are in doubt; take it out and commit the story", s.path)
	}
}

// at reads the story and the frozen commit the last two arguments name.
func (r *handoffRun) at(name, ref string) (t handoffTree, s handoffStory, ok bool) {
	sha := r.commit(ref)
	if sha == "" {
		r.stop("frozen does not resolve: %s", ref)
		return t, s, false
	}
	t, err := r.tree(sha)
	if err == nil {
		s, err = r.story(t, name)
	}
	if err != nil {
		r.stop("%v", err)
	}
	return t, s, err == nil
}

// HandoffStrategy reads the strategy table of every story named, at the commit. A refusal is exit 1 even when
// another story could not be read; that one is named on Stderr.
func HandoffStrategy(w base.World, args []string) base.Result {
	r, args, bad := handoffOpen(w, HandoffStrategyVerb, args, 2, 0)
	if bad != nil {
		return *bad
	}
	sha := r.commit(args[0])
	if sha == "" {
		r.stop("ref does not resolve: %s", args[0])
		return r.end("", "")
	}
	t, err := r.tree(sha)
	if err != nil {
		r.stop("%v", err)
		return r.end("", "")
	}
	rows := 0
	var unread []string
	for _, name := range args[1:] {
		s, err := r.story(t, name)
		if err != nil {
			unread = append(unread, err.Error())
			continue
		}
		if strings.Trim(s.text, handoffBlanks) == "" {
			unread = append(unread, s.path+" is empty")
			continue
		}
		rows += r.strategy(t, s)
	}
	if len(unread) > 0 {
		r.stop("%s", strings.Join(unread, "; "))
	}
	return r.end("re-bind every "+record.StrategyHeading+" cell named above (a rename re-binds every cell naming the old node, across all story files)",
		fmt.Sprintf("strategy: %d row(s) in %d story file(s) at %s", rows, len(args)-1, handoffShort(sha)))
}

// strategy judges one story's table and says how many rows it has.
func (r *handoffRun) strategy(t handoffTree, s handoffStory) int {
	r.whole(s)
	table := record.StrategyParse([]byte(s.text))
	for _, row := range table.Rows {
		id := row.ID
		if id == "" {
			id = "<blank id>"
		}
		empty := ""
		switch {
		case row.Short:
			r.refuse("short-row %s: %s has fewer than four cells under a header that carries Resolves to", s.path, id)
			continue
		case strings.Contains(row.ID+row.Case+row.Kind, "\t"):
			r.refuse("cell-tab %s: %q case %q kind %q: a tab inside a cell parts it in two; write a blank", s.path, row.ID, row.Case, row.Kind)
			continue
		case row.ID == "SHORT" || row.ID == "UNCLOSED":
			r.refuse("id-reserved %s: %s is no Strategy id: the word marks a row that cannot be read; name the row otherwise", s.path, row.ID)
			continue
		case row.Kind == "":
			empty = "Kind"
		case row.ResolvesTo == "":
			empty = "Resolves to"
		case row.ID == "":
			empty = "Strategy id"
		case row.Case == "":
			empty = "Case"
		}
		if empty != "" {
			r.refuse("empty-cell %s: %s case %s has an empty %s cell", s.path, id, handoffOr(row.Case), empty)
			continue
		}
		if row.Kind != "test" {
			continue
		}
		for _, n := range handoffNodes(row.ResolvesTo) {
			p := n.Path
			if dot := strings.HasPrefix(p, "./"); dot && r.sub {
				r.refuse("node-missing %s: %s case %s names %s, and a path opening with ./ is read only from the repository's top level; write it without", s.path, id, handoffOr(row.Case), n.Text)
				continue
			} else if dot { // from the top level; any other path is a name as git lists it
				p, _ = handoffUnder(p)
			}
			if !t.has(p) {
				r.refuse("node-missing %s: %s case %s names %s, and %s is not tracked at %s", s.path, id, handoffOr(row.Case), n.Text, n.Path, handoffShort(t.sha))
				continue
			}
			src, err := r.text(t, p)
			if err != nil {
				r.stop("%v", err)
				continue
			}
			if lost := handoffNodeLost(src, n.Names); lost != "" {
				r.refuse("node-missing %s: %s case %s names %s, and %s defines no class or def '%s' at %s", s.path, id, handoffOr(row.Case), n.Text, n.Path, lost, handoffShort(t.sha))
			}
		}
	}
	if table.Unclosed > 0 {
		r.refuse("fence-unclosed %s: a fence opened at line %d is never closed, so no %s row after it is read; close the fence", s.path, table.Unclosed, record.StrategyHeading)
	}
	return len(table.Rows)
}
