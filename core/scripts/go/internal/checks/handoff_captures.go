package checks

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/shard"
)

// handoffRunLabel is the label a story's full test run stands after.
const handoffRunLabel = "Full-collection run:"

// handoffEdgeWhy says of a field what handoffEdge finds in it.
const handoffEdgeWhy = "begins or ends with a blank outside ASCII or a byte that is not UTF-8, or holds such a byte and ends in the byte A0"

// place is a cited path from the top level. A relative one is taken from there, wherever the story lies. An
// absolute one is followed by its deepest directory that can be entered. ok is false for one that leads outside. One
// that lies inside, below a directory that cannot be looked at, cites what is not known, and the verb stops.
func (r *handoffRun) place(token string) (string, bool) {
	if !strings.HasPrefix(token, "/") {
		return handoffUnder(token)
	}
	cut := strings.LastIndex(token, "/")
	dir, tail := token[:cut], token[cut+1:]
	at := ""
	var failed error
	for dir != "" {
		st, _, err := checksStat(r.w, dir)
		if err == nil && st.IsDir {
			if at, err = checksAsked(r.w, r.top, dir+"/"); err == nil {
				break
			}
		}
		if err != nil && failed == nil {
			failed = err
		}
		cut = strings.LastIndex(dir, "/")
		dir, tail = dir[:cut], dir[cut+1:]+"/"+tail
	}
	rel, ok := r.within(strings.TrimRight(at, "/") + "/" + tail)
	if !ok {
		return "", false
	}
	if failed != nil {
		r.stop("where %s leads cannot be told: %v", token, failed)
		return "", false
	}
	return handoffUnder(rel)
}

// captures lists the tracked captures the lines cite, sorted by bytes: those cited by a path, and every tracked
// file a bare name fits in the directory of one cited by a path.
func (r *handoffRun) captures(t handoffTree, lines []string) []string {
	found, dirs, bare := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, c := range handoffCites(lines) {
		if c.Bare {
			bare[c.Token] = true
		} else if p, ok := r.place(c.Token); ok {
			dirs[handoffDir(p)] = true
			if t.has(p) {
				found[p] = true
			}
		}
	}
	for p := range t.files {
		if bare[handoffBase(p)] && strings.Contains(p, "/") && dirs[handoffDir(p)] {
			found[p] = true
		}
	}
	out := make([]string, 0, len(found))
	for p := range found {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// block renders the capture-heads block for a story.
func (r *handoffRun) block(t handoffTree, cited []string) ([]string, error) {
	heads, _, err := r.heads(t, cited)
	if err != nil {
		return nil, err
	}
	return handoffBlock(heads), nil
}

// heads reads what the block shows of each capture. Only a capture the full run's label cites shows a count, and
// never one that holds a mutation replay. doubt names the first capture whose line two readers may show two ways, ""
// for none: an end of its command line or of its count is in doubt, as handoffEdge says, or it is cited for a count
// and holds a NUL byte.
func (r *handoffRun) heads(t handoffTree, cited []string) (heads []handoffHead, doubt string, err error) {
	counted := map[string]bool{}
	if v, ok := shard.PartLabel([]byte(strings.Join(cited, "\n")), handoffRunLabel); ok {
		for _, c := range handoffCites([]string{v}) {
			if p, ok := r.place(c.Token); ok && !c.Bare {
				counted[p] = true
			}
		}
	}
	for _, p := range r.captures(t, cited) {
		text, err := r.text(t, p)
		if err != nil {
			return nil, "", err
		}
		h, why := handoffHead{Path: p}, ""
		h.Head, _ = record.CaptureParse([]byte(text))
		if handoffEdge(h.Head.Command) {
			why = "its command line " + handoffEdgeWhy
		}
		if counted[p] && !h.Head.Replay {
			ok := false
			if h.Count, ok = handoffCount(text); r.zero[t.files[p]] {
				why = "it is cited for its count of tests and holds a NUL byte"
			} else if !ok {
				why = "its count of tests " + handoffEdgeWhy
			}
		}
		if why != "" && doubt == "" {
			doubt = p + ": " + why
		}
		heads = append(heads, h)
	}
	return heads, doubt, nil
}

// HandoffCaptures prints the tracked captures a story cites, one a line, from the top level. Values["captures"]
// holds the same list.
func HandoffCaptures(w base.World, args []string) base.Result {
	return handoffPrint(w, HandoffCapturesVerb, "captures", args, func(r *handoffRun, t handoffTree, cited []string) ([]string, error) {
		return r.captures(t, cited), nil
	})
}

// HandoffDar prints the capture-heads block for a story, to be pasted into its Dev Agent Record as it is.
// Values["block"] holds the same text.
func HandoffDar(w base.World, args []string) base.Result {
	return handoffPrint(w, HandoffDarVerb, "block", args, (*handoffRun).block)
}

func handoffPrint(w base.World, verb, key string, args []string, lines func(*handoffRun, handoffTree, []string) ([]string, error)) base.Result {
	r, args, bad := handoffOpen(w, verb, args, 2, 2)
	if bad != nil {
		return *bad
	}
	var out []string
	if t, s, ok := r.at(args[0], args[1]); ok {
		r.needText(s)
		var err error
		if out, err = lines(r, t, s.cited()); err != nil {
			r.stop("%v", err)
		}
	}
	if r.cannot != "" {
		return r.end("", "")
	}
	for _, l := range out {
		fmt.Fprintln(w.Stdout, l)
	}
	return base.Result{Values: map[string]string{key: strings.Join(out, "\n")}}
}

// HandoffDarCheck compares the block in a story with the one its captures render.
func HandoffDarCheck(w base.World, args []string) base.Result {
	r, args, bad := handoffOpen(w, HandoffDarCheckVerb, args, 2, 2)
	if bad != nil {
		return *bad
	}
	t, s, ok := r.at(args[0], args[1])
	if ok {
		r.needText(s)
		r.whole(s)
		if state, why := r.judgeBlock(t, s); state == handoffBlockMissing {
			r.refuse("%s", why)
		}
	}
	return r.end("the capture-heads block of "+s.path, fmt.Sprintf("capture-heads block of %s at %s", s.path, handoffShort(t.sha)))
}

// notFile is the first path the lines cite that the commit tracks as a directory or a submodule; "" for none.
func (r *handoffRun) notFile(t handoffTree, lines []string) string {
	for _, c := range handoffCites(lines) {
		if p, ok := r.place(c.Token); ok && !c.Bare && !t.has(p) && (slices.Contains(t.names, p) || r.isDir(t, p)) {
			return p
		}
	}
	return ""
}

// judgeBlock refuses a stale block, a second one, one that shows a capture in doubt, and a block beside a citation it
// cannot show. A block that is missing, or cannot show the only citation there is, is the caller's to weigh: why is
// what to say.
func (r *handoffRun) judgeBlock(t handoffTree, s handoffStory) (state handoffBlockState, why string) {
	heads, doubt, err := r.heads(t, s.cited())
	if err != nil {
		r.stop("%v", err)
		return handoffBlockNone, ""
	}
	at, again := handoffShort(t.sha), "ai-dlc "+HandoffDarVerb+" "+s.path+" HEAD"
	state, why = handoffBlockJudge(s.lines, handoffBlock(heads))
	if state == handoffBlockSame && doubt != "" {
		r.refuse("capture-in-doubt %s: %s, so what the block shows of it at %s is in doubt; mend the capture or take it again, then paste the output of '%s'", s.path, doubt, at, again)
	}
	if lost := r.notFile(t, s.cited()); lost != "" {
		why = fmt.Sprintf("capture-not-a-file %s: %s is tracked at %s and is no file, so no line of the block can show it; cite the capture's own path", s.path, lost, at)
		switch state {
		case handoffBlockNone:
			return handoffBlockMissing, why
		case handoffBlockSame:
			r.refuse("%s", why)
		}
	}
	switch state {
	case handoffBlockStale:
		r.refuse("dar-heads-stale %s: the capture-heads block differs from the render at %s, %s; run '%s' and paste its output verbatim", s.path, at, why, again)
	case handoffBlockDuplicate:
		r.refuse("dar-heads-duplicate %s: %s at %s; keep one, the verbatim output of '%s'", s.path, why, at, again)
	case handoffBlockMissing:
		why = fmt.Sprintf("dar-heads-missing %s: the story cites a capture and carries no capture-heads block at %s; paste the output of '%s' under ## %s and never retype a head", s.path, at, again, handoffRecordHeading)
	}
	return state, why
}
