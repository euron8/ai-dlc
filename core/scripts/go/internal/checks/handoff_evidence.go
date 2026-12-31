package checks

import (
	"fmt"
	"slices"
	"strings"
	"sync"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// HandoffEvidence judges what a story hands to a reviewer, read at the frozen commit: the captures it cites, its
// capture-heads block, its status and its entry's, its Dev Agent Record and its smoke tests. --gate2, first after
// -C, leaves the comparison with the entry out and says so. A rule younger than the story warns.
func HandoffEvidence(w base.World, args []string) base.Result {
	r, args, bad := handoffOpen(w, HandoffEvidenceVerb, args, 3, 4)
	if bad != nil {
		return *bad
	}
	gate2 := args[0] == "--gate2"
	if gate2 {
		args = args[1:]
	}
	if len(args) != 3 {
		return base.Usage(w, HandoffEvidenceVerb)
	}
	defer r.tidy()
	b, f, s, ok := r.span(args[0], args[1], args[2])
	if ok {
		r.evidence(b, f, s, gate2)
	}
	return r.end(fmt.Sprintf("%s handoff evidence at %s (range %s); fix the captures, status and headings named above before gate 1", s.path, handoffShort(f.sha), handoffRange(b, f)),
		fmt.Sprintf("%s at %s", s.path, handoffShort(f.sha)))
}

func (r *handoffRun) evidence(b, f handoffTree, s handoffStory, gate2 bool) {
	strict, err := r.strict(b)
	if err != nil {
		r.stop("%v", err)
	}
	if b.sha == f.sha {
		r.warn("range-empty: base %s is the frozen sha, so no capture is read as this story's (base is the gate-1 manifest's base on every handoff, rework included)", handoffShort(b.sha))
	} else if on, err := r.ancestor(b.sha, f.sha); err != nil {
		r.warn("range-base: %v, so whether the captures read are this story's range is not known", err)
	} else if !on {
		r.warn("range-base: base %s is not an ancestor of %s, so the captures are read from a diff, not this story's range", handoffShort(b.sha), handoffShort(f.sha))
	}
	changed, err := r.changed(b.sha, f.sha)
	if err != nil {
		r.stop("%v", err)
	}
	r.whole(s)
	cited := s.cited()
	// Asked for once, and only when a replay capture of this range is read.
	tree := sync.OnceValue(func() string { return r.storyTree(s) })
	r.cites(f, s, cited, changed, strict, tree)
	r.rowCites(f, s, cited)
	if state, why := r.judgeBlock(f, s); state == handoffBlockMissing {
		if off, err := r.blockDue(f.sha, s.path); err != nil {
			r.stop("%v", err)
		} else if off == "" {
			r.refuse("%s", why)
		} else {
			name, _, _ := strings.Cut(why, " ")
			r.warn("%s %s: no capture-heads block, not refused (%s)", name, s.path, off)
		}
	}
	r.status(f, s, gate2)
	if s.tracked {
		if how := handoffRecord(s.lines); how != "" {
			r.refuse("dar-missing %s: the '## %s' section is %s at %s (comments, blank table rows, subheadings, labels with no value and template placeholders are not content; a filled line inside a code fence is); the dev populates it in the story file before the handoff; for a lead-executed story the lead writes a one-line record carrying 'lead (self-executed'", s.path, handoffRecordHeading, how, handoffShort(f.sha))
		}
	}
	r.smoke(b, f, s)
	r.needText(s)
}

// handoffPlaced is a cited capture and where it lies.
type handoffPlaced struct {
	token, path string // path is "" for one that leads outside the repository
	red         bool
}

// cites judges the captures a story cites. One cited as a red run must be tracked; another that is not is warned
// of, unless the commit's own .gitignore says it is left out. One this range changed is read.
func (r *handoffRun) cites(f handoffTree, s handoffStory, cited, changed []string, strict bool, tree func() string) {
	at := handoffShort(f.sha)
	var caps []handoffPlaced
	dirs, own := map[string]bool{}, map[string]bool{s.path: true}
	for _, c := range handoffCites(cited) {
		if c.Bare {
			continue
		}
		p, _ := r.place(c.Token)
		if p != "" {
			dirs[handoffDir(p)], own[p] = true, true
		}
		// One that any line calls red is red.
		red := c.Red || handoffRedName(c.Token)
		if i := slices.IndexFunc(caps, func(x handoffPlaced) bool { return x.token == c.Token }); i < 0 {
			caps = append(caps, handoffPlaced{c.Token, p, red})
		} else if red {
			caps[i].red = true
		}
	}
	slices.SortFunc(caps, func(a, b handoffPlaced) int { return strings.Compare(a.token, b.token) })
	read := map[string]bool{}
	for _, c := range caps {
		switch {
		case c.path != "" && f.has(c.path):
			if slices.Contains(changed, c.path) && !read[c.path] {
				read[c.path] = true
				r.capture(f, c.path, own, strict, closeMandSelfLine(s.text) != 0, tree)
			}
		case c.red && c.path == "":
			r.refuse("red-untracked %s: cited as a mutation-RED capture by a spelling that resolves outside the repository (cite it by its path from the repository top level, and commit it)", c.token)
		case c.red:
			r.refuse("red-untracked %s: cited as a mutation-RED capture and %s is not tracked at %s (commit it; a gitignored capture needs git add -f)", c.token, c.path, at)
		case c.path == "":
			r.warn("capture-unresolved %s: resolves outside the repository", c.token)
		case !r.ignored(f, c.path):
			r.warn("capture-unresolved %s: not tracked at %s", c.token, at)
		}
	}
	for _, g := range handoffGlobs(cited, dirs) {
		if r.sub {
			r.refuse("glob-cited %s: a brace or glob token cited as a capture path is read only from the repository's top level; cite each capture by its own path", g)
		} else if !handoffGlobMatches(g, f.names) {
			r.refuse("glob-cited %s: a brace or glob token cited as a capture path, and some alternative matches no file tracked at %s; commit the captures and cite each by its own path", g, at)
		}
	}
}

// capture judges the head of one capture this range changed. self: the story's record says the lead did the work.
func (r *handoffRun) capture(f handoffTree, p string, own map[string]bool, strict, self bool, tree func() string) {
	text, err := r.text(f, p)
	if err != nil {
		r.stop("%v", err)
		return
	}
	tier := r.warn
	if strict {
		tier = r.refuse
	}
	c, ok := record.CaptureParseRaw([]byte(text))
	if !ok {
		r.refuse("no-command %s: none of its first %d lines is a command line ('$ <command>', 'command: <command>', 'cmd=<command>', or a mutation replay's own '%s' header; the capture header is '$ <command>' then 'head: <sha>')", p, record.CaptureHeadLines, record.CaptureReplayLine)
		return
	}
	if n := handoffUnquoted(c.Lines); n > 0 {
		r.refuse("k-unquoted %s: line %d passes -k an unquoted multi-word expression, which the shell splits, so the line does not replay the run; quote it (-k \"a or b\")", p, n)
	}
	for _, h := range handoffPlaceholders(c.Lines) {
		tier("placeholder %s: line %d carries %s on its '$ ' line, a placeholder the command cannot replay with; write the command as it ran", p, h.Line, h.Text)
	}
	if c.Replay && c.DollarLine > 0 && c.DollarLine != c.ReplayLine-1 {
		r.refuse("replay-preamble %s: line %d is a '$ ' line above line %d, the one a mutation replay prints right above its '%s' header (line %d); redirect its output to the capture and commit it as it is, with no '$ ' or 'head:' lines of your own", p, c.DollarLine, c.ReplayLine-1, record.CaptureReplayLine, c.ReplayLine)
		return
	}
	if c.Replay {
		if want := tree(); want != "" {
			if self {
				r.replayCwd(p, c, want, r.warn)
			} else {
				r.replayCwd(p, c, want, tier)
			}
		}
	}
	if c.Head == "" {
		tier("head-missing %s: no 'head: <sha>' line in its first %d lines (the capture header is '$ <command>' then 'head: <sha>'; commit the run summary the capture rule describes)", p, record.CaptureHeadLines)
		return
	}
	sha, err := r.named(c.Head)
	if err != nil {
		r.warn("head-unresolved %s: %v", p, err)
		return
	}
	if sha == "" {
		r.warn("head-unresolved %s: head %s does not resolve in this repository", p, c.Head)
		return
	}
	differ, err := r.changed(sha, f.sha)
	if err != nil {
		r.warn("head-tree %s: %v", p, err)
		return
	}
	differ = slices.DeleteFunc(differ, func(n string) bool { return own[n] })
	if len(differ) > 0 {
		r.warn("head-tree %s: head %s differs from %s in %d file(s) outside the cited captures and the story", p, handoffShort(c.Head), handoffShort(f.sha), len(differ))
	}
}

// storyTree is the worktree the story's lead record names. "" when none can be told, which is noted, or when the
// record could not be read, which leaves the call unjudged.
func (r *handoffRun) storyTree(s handoffStory) string {
	skip := func(why string) string {
		r.note("SKIP REPLAY-CWD %s: %s, so no replay's working directory is judged", s.path, why)
		return ""
	}
	stop := func(err error) string {
		r.stop("replay-cwd %s: %v", s.path, err)
		return ""
	}
	stories, err := record.StoriesDeclared(r.w)
	if err != nil {
		return stop(err)
	}
	name := handoffRecordName(stories.SprintOf(s.path), handoffBase(s.path))
	if name == "" {
		return skip("the story's path gives no record name")
	}
	at, said, err := record.MergeLeadAsk(r.w, r.top)
	if err != nil {
		return stop(err)
	}
	path, err := record.MergeLeadPathFrom(r.w, at, said, name)
	if err != nil {
		return stop(err)
	}
	tree, found, err := record.MergeLeadGet(r.w, path, "worktree")
	if err != nil {
		return stop(err)
	}
	if !found || !strings.HasPrefix(tree, "/") {
		return skip("the lead record " + name + " names no worktree")
	}
	return tree
}

// replayCwd holds where a replay ran against the story's worktree. tier takes the finding of another tree; what
// cannot be told is warned of.
func (r *handoffRun) replayCwd(p string, c record.Capture, tree string, tier func(string, ...any)) {
	dir, given := handoffRanIn(c)
	if !given {
		r.warn("replay-cwd %s: no 'cwd:' line under the replay's 'head:' line, so where the mutation ran is not known", p)
		return
	}
	if !strings.HasPrefix(dir, "/") {
		r.warn("replay-cwd %s: its 'cwd:' line gives '%s', which is not an absolute path, so where the mutation ran is not known", p, base.ShownName(dir))
		return
	}
	ran, err := base.PhysicalNew(r.w.FS, r.w.Cwd, dir)
	if err != nil {
		r.warn("replay-cwd %s: the directory it ran in, %s, cannot be looked at: %v", p, base.ShownName(dir), err)
		return
	}
	gone := func() {
		r.warn("replay-cwd %s: the story's worktree %s is not there, and the replay ran in %s", p, base.ShownName(tree), base.ShownName(dir))
	}
	want, err := base.PhysicalNew(r.w.FS, r.w.Cwd, tree)
	if err != nil {
		// A plain file at the worktree's place, or above it, leaves no worktree there.
		if base.NothingThere(err) {
			gone()
			return
		}
		r.stop("replay-cwd %s: the story's worktree %s cannot be looked at: %v", p, base.ShownName(tree), err)
		return
	}
	if ran == want || strings.HasPrefix(ran, want+"/") {
		return
	}
	if _, err := r.w.FS.Stat(tree); err != nil {
		if base.NothingThere(err) {
			gone()
		} else {
			r.stop("replay-cwd %s: the story's worktree %s cannot be looked at: %v", p, base.ShownName(tree), err)
		}
		return
	}
	tier("replay-cwd %s: the replay ran in %s, which is not the story's worktree %s; re-take the replay with the worktree as the working directory and commit it", p, base.ShownName(dir), base.ShownName(tree))
}

// rowCites warns of a file a `test` row of the strategy table cites that is not tracked. A capture is judged as
// one, not here.
func (r *handoffRun) rowCites(f handoffTree, s handoffStory, cited []string) {
	cites, unclosed := handoffRowCites(cited)
	if unclosed != "" && strings.Contains(s.text, record.StrategyHeading) {
		r.warn("ac-citation-unresolved %s: a fence opened by the line '%s' is never closed, so no %s row after it is read", s.path, strings.ReplaceAll(unclosed, "\t", " "), record.StrategyHeading)
	}
	var trees map[string]string
	unlisted := false
	for _, c := range cites {
		if slices.ContainsFunc(handoffCites([]string{c.Token}), func(x handoffCite) bool { return !x.Bare }) {
			continue
		}
		p := c.Token
		if strings.HasPrefix(p, "/") {
			rest, ok := r.within(p)
			if !ok {
				continue // a route, or a file of another tree
			}
			if trees == nil && !unlisted {
				var err error
				if trees, err = r.worktrees(); err != nil {
					unlisted = true
					r.warn("ac-citation-unresolved %s: %v, so no file a row cites by a path from the root is looked for", s.path, err)
				}
			}
			if unlisted {
				continue
			}
			dir := ""
			for d := range trees {
				if strings.HasPrefix(p, d+"/") && len(d) > len(dir) {
					dir = d
				}
			}
			if dir != "" {
				if trees[dir] != f.sha {
					continue // a tree that is not the one under review
				}
				rest = p[len(dir)+1:]
			}
			p = rest
		}
		lost := "resolves outside the repository"
		if at, ok := handoffUnder(p); ok {
			lost = handoffCiteLost(at, handoffShort(f.sha), f.names)
		}
		if lost != "" {
			r.warn("ac-citation-unresolved %s: %s case %s (test) cites %s, and %s", s.path, c.ID, c.Case, c.Token, lost)
		}
	}
}

// worktrees gives the commit of each of the repository's worktrees that lies inside its top level.
func (r *handoffRun) worktrees() (map[string]string, error) {
	listed := r.git("worktree", "list", "--porcelain")
	if !carriedRan(listed) {
		return nil, checksErrorf("git does not list the repository's worktrees")
	}
	out, dir := map[string]string{}, ""
	for _, l := range strings.Split(string(listed.Stdout), "\n") {
		if d, ok := strings.CutPrefix(l, "worktree "); ok {
			if dir = d; !strings.HasPrefix(d, r.top+"/") {
				dir = ""
			}
		} else if sha, ok := strings.CutPrefix(l, "HEAD "); ok && dir != "" {
			out[dir] = sha
		}
	}
	return out, nil
}

// status holds the story's own status to `review`, and to its entry's in the implementation view, both as the
// commit has them. A commit with nothing to compare is a SKIP STATUS note, never silence; one that cannot be read stops.
func (r *handoffRun) status(f handoffTree, s handoffStory, gate2 bool) {
	at := handoffShort(f.sha)
	got, err := record.SprintStoryStatusAt(r.w, r.top, f.sha, s.path)
	if err != nil && got.How == "" {
		r.stop("the status of %s at %s: %v", s.path, at, err)
		if !s.tracked {
			r.refuseUntracked(f, s)
		}
		return
	}
	skip := func(why string) { r.note("SKIP STATUS (%s)", why) }
	row := fmt.Sprintf("implementation-view row for %s at %s: ", s.path, at)
	switch {
	case !got.Tracked:
		r.refuseUntracked(f, s)
		return
	case got.Status == "":
		r.refuse("status-missing %s: no status at %s (%s); write 'status: review' in the story and commit it before the handoff", s.path, at, got.How)
		return
	case got.Status != "review":
		r.refuse("status-not-review %s: status is '%s' (%s) at %s, not 'review'; flip it in the story file on the story branch and commit it before the handoff", s.path, got.Status, got.How, at)
	}
	switch {
	case gate2:
		skip("--gate2: the entry is not compared at a gate-2 go-signal sha")
	case err != nil:
		r.stop("%s%v", row, err)
	case got.RowStatus == "" && got.RowWhy == "":
		skip(row + "no status")
	case got.RowStatus == "":
		skip(row + got.RowWhy)
	case got.RowStatus != got.Status:
		r.refuse("status-yaml-mismatch %s: the story says '%s' and its implementation-view row %s says '%s' at %s; make them agree in the commit", s.path, got.Status, got.RowKey, got.RowStatus, at)
	}
}
