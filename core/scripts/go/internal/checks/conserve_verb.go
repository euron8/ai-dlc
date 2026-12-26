package checks

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// ConserveVerb judges whether what left the snapshot since the last gate still exists somewhere.
const ConserveVerb = "check snapshot-conservation"

func init() {
	base.Register(base.Verb{
		Name:  ConserveVerb,
		Usage: "[--snapshot <path from the root>] [--candidate <file> --extra <file>]",
		Run:   Conserve,
	})
}

// conserveRun is one call: what it was asked, and what it has found so far.
type conserveRun struct {
	w                      base.World
	rel, asked             string // the snapshot from the root: as the directories hold it, and as it was asked for
	candidate, extra       string
	floor, min             int64
	metrics, base, baseWas string
	current                []byte // the snapshot on disk
}

// conserveStop is an answer reached before the end.
type conserveStop struct{ res base.Result }

// Conserve finds the lines that left the snapshot since the newest gate whose commit is an ancestor of HEAD,
// and looks for each in every tracked markdown file. It answers 0 when fewer than the floor are nowhere, 1 when
// the floor is reached, 2 when anything it needed could not be read, and SKIP empty when there is no snapshot,
// no gate or no usable gate commit to measure from.
//
// With --candidate it judges a write before it is made: the candidate takes the snapshot's place, and --extra
// holds the lines the write moves elsewhere. It then refuses only a write that leaves more destroyed lines than
// there are already. It takes no lock: the snapshot's writer calls it while holding the snapshot's.
func Conserve(w base.World, args []string) base.Result {
	r := &conserveRun{w: w}
	if !r.args(args) {
		return base.Usage(w, ConserveVerb)
	}
	for _, step := range []func() *conserveStop{r.settings, r.snapshot, r.gate, r.judge} {
		if s := step(); s != nil {
			return s.res
		}
	}
	return base.Result{Exit: 2} // judge always answers
}

func (r *conserveRun) args(args []string) bool {
	seen := map[string]bool{}
	for ; len(args) > 0; args = args[2:] {
		if len(args) < 2 || args[1] == "" || seen[args[0]] {
			return false
		}
		seen[args[0]] = true
		switch args[0] {
		case "--snapshot":
			r.rel = args[1]
		case "--candidate":
			r.candidate = args[1]
		case "--extra":
			r.extra = args[1]
		default:
			return false
		}
	}
	return (r.candidate == "") == (r.extra == "")
}

func (r *conserveRun) say(format string, a ...any) { fmt.Fprintf(r.w.Stdout, format+"\n", a...) }

func (r *conserveRun) unjudged(format string, a ...any) *conserveStop {
	return &conserveStop{base.Refuse(r.w, "ERROR: "+format+", so nothing was judged.", a...)}
}

func (r *conserveRun) nothing(why string) *conserveStop {
	r.say("verdict             : NOT-APPLICABLE -- EXAMINED NOTHING -- %s", why)
	return &conserveStop{base.Result{Status: "SKIP", Reason: "empty"}}
}

func (r *conserveRun) answer(exit int, destroyed int, removed int) *conserveStop {
	v := map[string]string{"base_sha": r.base, "lines_removed": strconv.Itoa(removed)}
	if destroyed >= 0 {
		v["lines_destroyed"] = strconv.Itoa(destroyed)
	}
	return &conserveStop{base.Result{Exit: exit, Values: v}}
}

// git runs git in the root, blind to a repository the caller's environment names.
func (r *conserveRun) git(stdin string, args ...string) base.Out {
	return r.w.Run(base.Cmd{
		Dir:   r.w.Root,
		Argv:  append([]string{"git", "--literal-pathspecs", "--no-optional-locks"}, args...),
		Stdin: []byte(stdin),
		Unset: []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR"},
	})
}

func conserveBad(o base.Out) bool { return o.Err != nil || o.Exit != 0 }

func (r *conserveRun) settings() *conserveStop {
	var err error
	r.floor, err = windowCount("AI_DLC_SNAPSHOT_CONSERVATION_FLOOR", r.w.Env("AI_DLC_SNAPSHOT_CONSERVATION_FLOOR"), ConserveFloor, 0)
	if err == nil {
		r.min, err = windowCount("AI_DLC_SNAPSHOT_CONSERVATION_MIN_LEN", r.w.Env("AI_DLC_SNAPSHOT_CONSERVATION_MIN_LEN"),
			record.SnapshotConservationMinBytes, 0)
	}
	if err != nil {
		return r.unjudged("%v", err)
	}
	if conserveBad(r.git("", "rev-parse", "--git-dir")) {
		return r.unjudged("%s is not a git repository: without history there is no earlier snapshot to compare with", base.ShownName(r.w.Root))
	}
	return nil
}

// file reads a plain file; there is false when nothing is at the path.
func (r *conserveRun) file(path string) (data []byte, there bool, err error) {
	info, err := r.w.FS.Stat(path)
	if base.NothingThere(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, true, err
	}
	if !info.IsRegular {
		return nil, true, fmt.Errorf("%s is not a plain file", base.ShownName(path))
	}
	data, err = r.w.FS.ReadFile(path)
	return data, true, err
}

// first reads the first of the paths from the root that holds something.
func (r *conserveRun) first(rels ...string) (rel string, data []byte, err error) {
	for _, rel := range rels {
		data, there, err := r.file(r.w.Root + "/" + rel)
		if err != nil || there {
			return rel, data, err
		}
	}
	return "", nil, nil
}

func (r *conserveRun) snapshot() *conserveStop {
	rels := []string{record.OutputName + "/" + record.SnapshotName, "docs/" + record.OutputName + "/" + record.SnapshotName}
	if r.rel != "" {
		rels = []string{strings.TrimPrefix(r.rel, r.w.Root+"/")}
	}
	rel, data, err := r.first(rels...)
	if err != nil {
		return r.unjudged("the snapshot cannot be read: %v", err)
	}
	if rel == "" {
		r.say("snapshot            : (absent)")
		return r.nothing("no snapshot to evaluate.")
	}
	held, err := base.PhysicalPath(r.w.FS, r.w.Cwd, r.w.Root+"/"+rel)
	root, rootErr := base.PhysicalPath(r.w.FS, r.w.Cwd, r.w.Root)
	if err != nil || rootErr != nil {
		return r.unjudged("the snapshot's path cannot be resolved: %v %v", err, rootErr)
	}
	under, ok := strings.CutPrefix(held, root+"/")
	if !ok {
		return r.unjudged("the snapshot %s is outside the project", base.ShownName(held))
	}
	r.rel, r.asked, r.current = under, rel, data
	return nil
}

// gate finds the base: the newest gate commit that is an ancestor of HEAD. A commit written in a worktree that
// is gone, or before a rebase, is passed over.
func (r *conserveRun) gate() *conserveStop {
	rel, data, err := r.first(record.OutputName+"/"+record.GatelogMetricsRel,
		"docs/"+record.OutputName+"/"+record.GatelogMetricsRel, record.OutputName+"/gate-metrics.jsonl")
	if err != nil {
		return r.unjudged("the gate metrics cannot be read: %v", err)
	}
	none := func(why string) *conserveStop {
		r.say("snapshot            : %s\nbase_sha            : none\nlines_removed       : 0\nlines_destroyed     : 0", base.ShownName(r.rel))
		return r.nothing(why)
	}
	if rel == "" {
		return none("no gate metrics, so no gate has closed here yet.")
	}
	shas := conserveShas(data)
	if len(shas) == 0 {
		return r.unjudged("%s names no commit", rel)
	}
	var ask strings.Builder
	for _, s := range shas {
		ask.WriteString(s + "^{commit}\n")
	}
	out := r.git(ask.String(), "cat-file", "--batch-check")
	commits, ok := conserveCommits(out.Stdout, len(shas))
	if conserveBad(out) || !ok {
		return r.unjudged("git could not say which gate commits exist")
	}
	for i, c := range commits {
		if c == "" {
			continue
		}
		o := r.git("", "merge-base", "--is-ancestor", c, "HEAD")
		if o.Err != nil || o.Exit > 1 {
			return r.unjudged("git could not say whether %s is an ancestor of HEAD", shas[i])
		}
		if o.Exit == 0 {
			r.base, r.baseWas = c, c[:min(9, len(c))]
			r.metrics = rel
			return nil
		}
	}
	return none("none of the " + strconv.Itoa(len(shas)) + " recorded gate commits is reachable from HEAD.")
}

// corpus reads every tracked markdown file of the working tree, and more, marking what of keys is there.
// without leaves out the snapshot, by whatever name git or a link has it. A tracked file gone from disk holds
// nothing; one that cannot be read stops the run, because a corpus cut short reads as destruction.
func (r *conserveRun) corpus(keys conserveSet, without bool, more ...string) (kept conserveSet, lines int, stop *conserveStop) {
	out := r.git("", "ls-files", "-z")
	if conserveBad(out) {
		return nil, 0, r.unjudged("git could not list the tracked files")
	}
	snap := r.w.Root + "/" + r.rel
	kept = conserveSet{}
	for _, name := range conserveCorpus(out.Stdout) {
		path := r.w.Root + "/" + name
		info, err := r.w.FS.Lstat(path)
		if base.NothingThere(err) {
			continue
		}
		if err != nil {
			return nil, 0, r.unjudged("%s cannot be looked at: %v", base.ShownName(name), err)
		}
		if info.IsDir {
			continue // a repository inside this one: git tracks its commit, not its text
		}
		if without && (info.IsLink || base.FoldEither(name) == base.FoldEither(r.rel)) {
			same, err := r.w.FS.SameFile(path, snap)
			if err != nil && !base.NothingThere(err) {
				return nil, 0, r.unjudged("%s cannot be told from the snapshot: %v", base.ShownName(name), err)
			}
			if same {
				continue
			}
		}
		if info.IsLink {
			if to, err := r.w.FS.Stat(path); err == nil && to.IsDir {
				continue
			}
		}
		data, _, err := r.file(path)
		if err != nil {
			return nil, 0, r.unjudged("%s cannot be read: %v", base.ShownName(name), err)
		}
		lines += conserveMark(keys, kept, data)
	}
	for _, path := range more {
		data, there, err := r.file(path)
		if err == nil && !there {
			err = fmt.Errorf("no such file")
		}
		if err != nil {
			return nil, 0, r.unjudged("%s cannot be read: %v", base.ShownName(path), err)
		}
		lines += conserveMark(keys, kept, data)
	}
	if lines == 0 {
		return nil, 0, r.unjudged("no tracked markdown file holds a line: every removed line would count as destroyed")
	}
	return kept, lines, nil
}

// baseListing finds the snapshot in the base: by the name asked for when the base holds a plain file there, so a
// snapshot that has since become a link is judged by its own history and not by its target's; else by the name
// the directories hold, git may track it by either. name is the one the base has it by.
func (r *conserveRun) baseListing() (listing []byte, name string, stop *conserveStop) {
	name = r.rel
	for _, ask := range []string{r.asked, r.rel} {
		out := r.git("", "ls-tree", "-z", r.base, "--", ask)
		if conserveBad(out) {
			return nil, "", r.unjudged("git could not look for the snapshot in the base")
		}
		if len(out.Stdout) == 0 {
			continue
		}
		listing, name = out.Stdout, ask
		if _, _, plain := conserveBlob(listing); plain {
			break
		}
	}
	return listing, name, nil
}

func (r *conserveRun) judge() *conserveStop {
	if r.candidate != "" {
		return r.judgeWrite()
	}
	_, name, stop := r.baseListing()
	if stop != nil {
		return stop
	}
	out := r.git("", "diff", "--text", "--no-color", "--no-ext-diff", "--no-textconv", r.base, "--", name)
	if conserveBad(out) {
		return r.unjudged("git could not compare the snapshot with the base")
	}
	removed := conserveLines(conserveRemoved(out.Stdout), r.min)
	r.say("snapshot            : %s", base.ShownName(r.rel))
	r.say("base_sha            : %s  (from %s)", r.baseWas, base.ShownName(r.metrics))
	r.say("floor               : %d destroyed line(s)", r.floor)
	r.say("lines_removed       : %d  (substantive, >= %d bytes, deduplicated)", len(removed), r.min)
	if len(removed) == 0 {
		r.say("lines_destroyed     : 0")
		r.say("verdict             : PASS -- nothing substantive left the snapshot since the base.")
		return r.answer(0, 0, 0)
	}
	kept, lines, stop := r.corpus(removed, false)
	if stop != nil {
		return stop
	}
	r.say("corpus_lines        : %d  (lines scanned, tracked *.md, working tree)", lines)
	gone := conserveMinus(removed, kept)
	r.say("lines_destroyed     : %d  (present in NO tracked markdown file)", len(gone))
	if int64(len(gone)) < r.floor {
		r.say("verdict             : PASS -- %d of %d removed line(s) still exist; %d below the floor of %d.",
			len(removed)-len(gone), len(removed), len(gone), r.floor)
		return r.answer(0, len(gone), len(removed))
	}
	fmt.Fprintf(r.w.Stderr, "FAIL: %d line(s) removed from %s exist nowhere in the repository.\n\n"+
		"      Rule 25(a): superseded snapshot content is MOVED to the snapshot history, never\n"+
		"      deleted. These lines were removed from the snapshot since %s and are in no\n"+
		"      tracked markdown file:\n\n%s\n"+
		"      REMEDY. Recover them from git and append them verbatim to the snapshot history,\n"+
		"      then re-run:\n\n"+
		"        git show %s\n\n"+
		"      The history is append-only, so adding to it cannot break anything a later gate\n"+
		"      reads. This is not a size complaint: the content did not go anywhere.\n",
		len(gone), base.ShownName(r.rel), r.baseWas, conserveQuote(gone), heldWord(r.baseWas+":./"+name))
	return r.answer(1, len(gone), len(removed))
}

func (r *conserveRun) judgeWrite() *conserveStop {
	listing, _, stop := r.baseListing()
	if stop != nil {
		return stop
	}
	id, there, plain := conserveBlob(listing)
	switch {
	case !there:
		return r.nothing("the snapshot is not in the base commit.")
	case !plain:
		return r.unjudged("the snapshot is no plain file in the base")
	}
	blob := r.git("", "cat-file", "blob", id)
	if conserveBad(blob) {
		return r.unjudged("git could not read the base's snapshot")
	}
	data, thereToo, err := r.file(r.candidate)
	if err != nil || !thereToo {
		return r.unjudged("the candidate %s cannot be read: %v", base.ShownName(r.candidate), err)
	}
	if _, there, err := r.file(r.extra); err != nil || !there {
		return r.unjudged("the moved lines %s cannot be read: %v", base.ShownName(r.extra), err)
	}
	was := conserveLines(blob.Stdout, r.min)
	byWrite := conserveMinus(was, conserveLines(data, r.min))
	already := conserveMinus(was, conserveLines(r.current, r.min))
	newly := conserveMinus(byWrite, already)
	r.say("candidate           : %d line(s) of the base missing from it, %d of them removed by this write", len(byWrite), len(newly))
	if int64(len(byWrite)) < r.floor || len(newly) == 0 {
		r.say("verdict             : PASS -- below the floor of %d, or nothing newly removed.", r.floor)
		return r.answer(0, -1, len(byWrite))
	}
	kept, _, stop := r.corpus(was, true, r.candidate, r.extra)
	if stop != nil {
		return stop
	}
	gone, before := conserveMinus(byWrite, kept), conserveMinus(already, kept)
	r.say("lines_destroyed     : %d in the candidate, %d in the working copy (floor %d)", len(gone), len(before), r.floor)
	if int64(len(gone)) < r.floor || len(gone) <= len(before) {
		r.say("verdict             : PASS -- this write does not take destruction to the floor.")
		return r.answer(0, len(gone), len(byWrite))
	}
	fmt.Fprintf(r.w.Stderr, "FAIL: this write leaves %d line(s) removed from %s since %s in no tracked markdown file (floor %d; %d before it).\n%s"+
		"      Rule 25(a): superseded content is MOVED, never deleted. Use --move-to-history <section> <match>\n"+
		"      (appends the line to the snapshot history first) instead of --line-delete, --close-item,\n"+
		"      --row-delete or --line-replace on lines that carry a record.\n",
		len(gone), base.ShownName(r.rel), r.baseWas, r.floor, len(before), conserveQuote(gone))
	return r.answer(1, len(gone), len(byWrite))
}
