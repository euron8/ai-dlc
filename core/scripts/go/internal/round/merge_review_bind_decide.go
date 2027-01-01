package round

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/shard"
)

// Two bindings a passing QA review is held to: the story it was given is the story of its own index, and the result
// it reports is a recorded run's.

// mergeReviewBind is one review's story binding, filled as the rules are asked.
type mergeReviewBind struct {
	ask    mergeReviewCanonAsk
	Story  string // the story file under the repository's top
	Sprint int
	Row    string // the key of the one row with a status that names the story at the frozen sha
	// Declared: the story bound by a row that declares it, not by its name or the row's key.
	Declared bool
}

// mergeReviewBindCell is an absent value as the view's listing spells it.
func mergeReviewBindCell(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func mergeReviewBindName(p string) string { return p[strings.LastIndexByte(p, '/')+1:] }

// mergeReviewBindLast is the last line of an error.
func mergeReviewBindLast(err error) string {
	s := strings.TrimRight(err.Error(), "\n")
	return s[strings.LastIndexByte(s, '\n')+1:]
}

// claims refuses under the opening words every binding refusal shares.
func (b *mergeReviewBind) claims(format string, a ...any) *mergeReviewRefusal {
	return b.ask.refuse("STORY-BIND: %s claims the record-only exemption%s", b.ask.File, fmt.Sprintf(format, a...))
}

// claimsIndex is claims with the story index named.
func (b *mergeReviewBind) claimsIndex(format string, a ...any) *mergeReviewRefusal {
	return b.claims(" for story index %s, and %s", b.ask.Index, fmt.Sprintf(format, a...))
}

// mergeReviewBindOpen holds the review's own place to a story index and a sprint.
func mergeReviewBindOpen(a mergeReviewCanonAsk) (*mergeReviewBind, *mergeReviewRefusal) {
	b := &mergeReviewBind{ask: a}
	if !mergeReviewIndexOK(a.Index) {
		return nil, b.claims(" and its name carries no story index (<idx>-%[1]s.md or <idx>-%[1]s-p<M>.md, <idx> digits joined by '-', each with at most one trailing letter, or opening with a letter and carrying no '/', '.' or whitespace); write the review at the path qa.md names", a.Suffix)
	}
	n, err := strconv.Atoi(a.Sprint)
	if err != nil || !mergeReviewDigits(a.Sprint) {
		return nil, b.claims(" and its path carries no sprint (docs" + "/reviews/s<N>/, the slot qa.md names); write the review at the path qa.md names")
	}
	b.Sprint = n
	return b, nil
}

// inside takes the story's place in the repository.
func (b *mergeReviewBind) inside(rel shard.PartRo) *mergeReviewRefusal {
	if rel.Answer != shard.PartRoYes {
		r := b.claims(" and --story %s is not a path inside the repository (%s); pass the story file", b.ask.Story, rel.Text)
		if rel.Answer == shard.PartRoUnevaluable {
			r.Exit = 2
		}
		return r
	}
	b.Story = rel.Text
	return nil
}

// stems is the keys whose stem, the sprint's slot after `story-` left out, is story-<idx>. ok is false when an
// empty index leaves nothing to ask by.
func (b *mergeReviewBind) stems(keys []string, idx string) (out []string, ok bool) {
	if len(keys) == 0 {
		return nil, true
	}
	if idx == "" {
		return nil, false
	}
	return record.SprintStemNames(b.Sprint, keys, idx), true
}

// under says whether a file name is story-<idx>.md or opens story-<idx>-, whatever its slug.
func (b *mergeReviewBind) under(name string) bool {
	stem := "story-" + b.ask.Index
	return name == stem+".md" || strings.HasPrefix(name, stem+"-")
}

// digitSlug says whether the story's name is story-<idx>-<slug>.md with a slug that opens with a digit.
func (b *mergeReviewBind) digitSlug() bool {
	slug, ok := strings.CutPrefix(mergeReviewBindName(b.Story), "story-"+b.ask.Index+"-")
	return ok && slug != "" && slug[0] >= '0' && slug[0] <= '9' && strings.HasSuffix(slug, ".md")
}

// otherIndex is the keys that read as another index of the story's name: every leading run of its parts that is an
// index is one, the review's own index excepted.
func (b *mergeReviewBind) otherIndex(keys []string) (bad []string) {
	name := strings.TrimSuffix(strings.TrimPrefix(mergeReviewBindName(b.Story), "story-"), ".md")
	idx := ""
	for _, part := range strings.Split(name, "-") {
		if idx != "" {
			idx += "-"
		}
		if idx += part; !mergeReviewIndexOK(idx) {
			break
		}
		if idx != b.ask.Index {
			more, _ := b.stems(keys, idx)
			bad = append(bad, more...)
		}
	}
	return bad
}

// sprintSlot says whether the part after `story-` in a key is the review's sprint.
func (b *mergeReviewBind) sprintSlot(key string) bool {
	rest := key
	if tail, ok := strings.CutPrefix(key, "story-"); ok {
		if _, after, cut := strings.Cut(tail, "-"); cut {
			rest = after
		}
	}
	got, ok := b.stems([]string{key}, rest)
	return ok && len(got) == 1
}

func (b *mergeReviewBind) indexText() (why, remedy string) {
	i, z := b.ask.Index, b.ask.Frozen
	why = fmt.Sprintf("STORY-BIND: %[1]s claims the record-only exemption for story index %[2]s, and --story %[3]s is not story-%[2]s.md or story-%[2]s-*.md, or its slug opens with a digit (a longer index)", b.ask.File, i, b.ask.Story)
	remedy = fmt.Sprintf("--story binds index %[1]s only as story-%[1]s.md or story-%[1]s-<slug>.md whose slug opens with no digit, by a view row at %[2]s whose key with the review's sprint stripped from the slot after 'story-' is story-%[1]s, or, for story-%[1]s-<digit-led slug>.md, by the row keyed story-%[3]s-<...> that declares it by 'file:' and whose key reads no other index of that name, with no other entry naming a file under the index at --base or frozen; pass the lead's own story file for this review, or correct the view's row", i, z, b.ask.Sprint)
	return why, remedy
}

// declaredBad is the refusal of the declared-row rule, naming the condition that failed.
func (b *mergeReviewBind) declaredBad(format string, a ...any) *mergeReviewRefusal {
	why, remedy := b.indexText()
	row := b.Row
	if row == "" {
		row = "<none>"
	}
	return b.ask.refuse("%s; the view's row %s names it, and %s; %s", why, row, fmt.Sprintf(format, a...), remedy)
}

// index binds the story by its name, else by the key of its row. declared is true when only the row's own
// declaration can bind it yet.
func (b *mergeReviewBind) index(at record.SprintStoryAt, err error) (declared bool, bad *mergeReviewRefusal) {
	if mergeReviewStoryIndexNamed(mergeReviewBindName(b.Story), b.ask.Index) {
		return false, nil
	}
	if err == nil && at.RowStatus != "" {
		b.Row = at.RowKey
	}
	if b.Row != "" {
		if got, ok := b.stems([]string{b.Row}, b.ask.Index); ok && len(got) == 1 {
			return false, nil
		}
	}
	if b.digitSlug() {
		if b.Row == "" {
			return false, b.declaredBad("no single row with a status names it at %s", b.ask.Frozen)
		}
		if b.ask.Base == "" {
			return false, b.declaredBad("no --base was given, so no other entry under the index can be ruled out at the base")
		}
		return true, nil
	}
	why, remedy := b.indexText()
	return false, b.ask.refuse("%s; %s", why, remedy)
}

// declaredRow holds the row to declaring the story by `file:`, and its key to this index and this sprint.
func (b *mergeReviewBind) declaredRow(frozen []record.SprintStory, err error) *mergeReviewRefusal {
	if err != nil {
		return b.declaredBad("the implementation view gives no answer at %s (%s)", b.ask.Frozen, mergeReviewBindLast(err))
	}
	name, file, resolved := mergeReviewBindName(b.Story), "", ""
	for _, r := range frozen {
		if r.Key == b.Row {
			file, resolved = mergeReviewBindCell(r.File), mergeReviewBindCell(r.Resolved)
			break
		}
	}
	if resolved != b.Story || mergeReviewBindName(file) != name {
		return b.declaredBad("that row does not declare it by 'file:' (declared %s); a row that names it only through its key binds no digit-led slug", mergeReviewBindCell(file))
	}
	if len(b.otherIndex([]string{b.Row})) != 0 {
		return b.declaredBad("its key reads another index of %s, so the name binds that index, not %s", name, b.ask.Index)
	}
	if !b.sprintSlot(b.Row) {
		return b.declaredBad("its key carries no sprint-%s slot right after 'story-'", b.ask.Sprint)
	}
	return nil
}

// declaredAlone holds the view to naming no other file under the index at either end.
func (b *mergeReviewBind) declaredAlone(from []record.SprintStory, err error, frozen []record.SprintStory) *mergeReviewRefusal {
	if err != nil {
		return b.declaredBad("the implementation view gives no answer at %s (%s)", b.ask.Base, mergeReviewBindLast(err))
	}
	name := mergeReviewBindName(b.Story)
	var others []string
	for i, rows := range [][]record.SprintStory{from, frozen} {
		ref := []string{b.ask.Base, b.ask.Frozen}[i]
		for _, r := range rows {
			if r.Key == "" || r.Resolved == b.Story || mergeReviewBindName(r.File) == name {
				continue
			}
			if b.under(mergeReviewBindName(r.File)) || b.under(mergeReviewBindName(r.Resolved)) {
				return b.declaredBad("the view's entry %s (status %s, file %s, resolved %s) names another file under index %s at %s",
					r.Key, mergeReviewBindCell(r.Status), mergeReviewBindCell(r.File), mergeReviewBindCell(r.Resolved), b.ask.Index, ref)
			}
			others = append(others, r.Key)
		}
	}
	if keyed, _ := b.stems(others, b.ask.Index); len(keyed) != 0 {
		return b.declaredBad("the view's entry %s is keyed under index %s at --base %s or frozen", keyed[0], b.ask.Index, b.ask.Base)
	}
	b.Declared = true
	return nil
}

// listed holds the story to one row with a status at the frozen sha.
func (b *mergeReviewBind) listed(at record.SprintStoryAt, err error) *mergeReviewRefusal {
	if err == nil && at.RowStatus != "" {
		return nil
	}
	why := at.RowWhy
	if err != nil {
		why = mergeReviewBindLast(err)
	}
	return b.claims(", and --story %[1]s is not a story the implementation view lists at %[2]s (%[3]s); pass the lead's own story file for this review (implementation.md, the lead re-runs a serial QA's check), which the view must list at %[2]s under one row with a status, keyed for index %[4]s or, for a digit-led slug story-%[4]s-<digit>...md, declaring it by 'file:' under the declared-row rule; on the no-run exemption claim STORY-BIND also holds --story's pairs to the index from --base to frozen, because inside the range the view is a record the dev writes, so a row moved there is no authority",
		b.Story, b.ask.Frozen, why, b.ask.Index)
}

// alone holds the view at one end of the range to naming no other story under the index, whatever its status.
func (b *mergeReviewBind) alone(ref string, rows []record.SprintStory, err error) *mergeReviewRefusal {
	if err != nil {
		return b.claimsIndex("the implementation view gives no answer at %s (%s), so the stories under that index are unknown; the exemption is decided only over a range whose view lists the sprint's stories at both ends", ref, mergeReviewBindLast(err))
	}
	name, idx := mergeReviewBindName(b.Story), b.ask.Index
	var others []string
	for _, r := range rows {
		// An entry that names no file names no other story.
		if r.Key != "" && r.Resolved != b.Story && mergeReviewBindName(r.File) != name && r.Resolved+r.File != "" {
			others = append(others, r.Key)
		}
	}
	keyed, _ := b.stems(others, idx)
	for _, r := range rows {
		file, resolved := mergeReviewBindName(r.File), mergeReviewBindName(r.Resolved)
		if file != name && mergeReviewStoryIndexNamed(file, idx) || r.Resolved != b.Story && mergeReviewStoryIndexNamed(resolved, idx) ||
			r.Resolved != b.Story && file != name && slices.Contains(keyed, r.Key) {
			return b.claimsIndex("--story %s is not the only story under that index: the implementation view's entry %s (status %s, file %s) names another story under it at %s; pass the story the view listed for this index before the range, and decide the exemption over it",
				b.Story, r.Key, mergeReviewBindCell(r.Status), mergeReviewBindCell(r.File), ref)
		}
	}
	return nil
}

// history holds every file the view named since the stories directory was created: none of this sprint but the story
// is under the index, and from the base on, the story's own file is keyed under no other.
func (b *mergeReviewBind) history(h record.SprintHistory, err error) *mergeReviewRefusal {
	if err != nil || h.Since == "" {
		why := ""
		if err != nil {
			why = mergeReviewBindLast(err)
		}
		return b.claimsIndex("the implementation view's history up to %s is unknown (%s); the exemption is decided only where that history can be read", b.ask.Frozen, why)
	}
	name, idx := mergeReviewBindName(b.Story), b.ask.Index
	var keys []string
	for _, p := range append(slices.Clone(h.Pairs), h.Window...) {
		if p.Key != "" {
			keys = append(keys, p.Key)
		}
	}
	keyed, _ := b.stems(keys, idx)
	passing := []string{b.Row} // the declared rule's keys for the story's own file
	if b.Declared {
		var asked []string
		for _, p := range h.Window {
			if p.Key != "" && p.Key != b.Row && mergeReviewBindName(p.File) == name && !slices.Contains(asked, p.Key) {
				asked = append(asked, p.Key)
			}
		}
		other := b.otherIndex(asked)
		for _, k := range asked {
			if !slices.Contains(other, k) && b.sprintSlot(k) {
				passing = append(passing, k)
			}
		}
	}
	for _, p := range h.Pairs {
		file := mergeReviewBindName(p.File)
		if file == name || !b.sameSprint(p.File) {
			continue
		}
		if mergeReviewStoryIndexNamed(file, idx) || b.Declared && b.under(file) || p.Key != "" && slices.Contains(keyed, p.Key) {
			return b.claimsIndex("the implementation view named %s under that index between %s (where %s was created) and %s; pass the story the view listed for this index, and decide the exemption over it",
				p.File, mergeReviewShort(h.Since), mergeReviewBindDir(b.Story), b.ask.Frozen)
		}
	}
	for _, p := range h.Window {
		file := mergeReviewBindName(p.File)
		if file != name || mergeReviewStoryIndexNamed(file, idx) || !b.sameSprint(p.File) ||
			p.Key != "" && (slices.Contains(keyed, p.Key) || b.Declared && slices.Contains(passing, p.Key)) {
			continue
		}
		key := p.Key
		if key == "" {
			key = "<none>"
		}
		return b.claimsIndex("the implementation view keyed --story's file %s under row %s, not under that index, in a version of the view between --base %s and %s: --story binds this index only by its row, and the no-run exemption claim holds --story's pairs to the index from --base to frozen; pass the lead's own story file for this review",
			p.File, key, b.ask.Base, b.ask.Frozen)
	}
	return nil
}

// mergeReviewBindDir is the directory part of a path; a path with none is its own.
func mergeReviewBindDir(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[:i]
	}
	return p
}

// sameSprint says whether a declared file lies in the story's own directory: the directory it names, leading "../"
// and "./" dropped, ends the story's. A file with no directory does.
func (b *mergeReviewBind) sameSprint(file string) bool {
	i := strings.LastIndexByte(file, '/')
	if i < 0 {
		return true
	}
	dir := file[:i]
	for {
		if d, ok := strings.CutPrefix(dir, "../"); ok {
			dir = d
		} else if d, ok := strings.CutPrefix(dir, "./"); ok {
			dir = d
		} else {
			break
		}
	}
	return dir == "" || strings.HasSuffix("/"+mergeReviewBindDir(b.Story), "/"+dir)
}

// mergeReviewBindRun is where a passing review's recorded run is looked up.
type mergeReviewBindRun struct {
	Era  string         // legacy asks for no record
	At   string         // what said so, as the line names it
	Repo string         // where the lead record is asked from
	Lead mergeLeadPlace // the same place when git was asked there already, else empty
	Name string         // the record's name, "" for none
	Key  string         // this pass's own run
	Sha  string         // the frozen sha
	// Worktree is the repository the frozen sha is read in; Arg is what the recording verb is given; Frozen is the
	// serial form's own sha argument, "" for a shard directory.
	Worktree, Arg, Frozen string
	Engine                string // the scripts/ai-dlc directory the printed recorder is run from
	Sprint                string // the review's sprint, "" when its path names none
}

// mergeReviewBindRecorded is one recorded run.
type mergeReviewBindRecorded struct{ Key, Sha string }

// remedy is the recorder's command, through the box's suite queue, and what to copy from it.
func (r mergeReviewBindRun) remedy() string {
	words := []string{base.ShellWord(r.Arg)}
	if r.Frozen != "" {
		words = append(words, "--frozen", r.Frozen)
	}
	sprint, which := r.Sprint, ""
	if sprint == "" {
		sprint, which = "<N>", ", where <N> is the sprint's number"
	}
	return mergeRecordRunWrapped(r.Engine, sprint, append(words, "[--dir <subdir>]", "--", "<the canonical invocation>")...) + which +
		", run from the lead checkout, and copy its RECORDED-RESULT line verbatim and alone into 'Canonical result:'"
}

func (r mergeReviewBindRun) legacy() string {
	return "LEGACY: canonical-run record not checked: " + r.At + " prescribes no " + MergeRunSentinel + " line"
}

func mergeReviewBindNoRecord(a mergeReviewCanonAsk) *mergeReviewRefusal {
	r := a.Run
	return a.refuse("%s reads PASS, and its canonical run cannot be looked up: no lead record name or no frozen sha (record %s, sha %s); write the review at the path qa.md names with its reviewed-sha: line, and run %s",
		a.File, mergePathOr(r.Name, "<none>"), mergePathOr(r.Sha, "<none>"), r.remedy())
}

// mergeReviewBindRuns is every run a lead record holds, by its `run.<key>.sha` line. A line with no key is no run.
func mergeReviewBindRuns(data []byte) (runs []mergeReviewBindRecorded) {
	for _, l := range mergeAdvLines(data) {
		tail, ok := strings.CutPrefix(l, "run.")
		if !ok || !strings.Contains(tail, ".sha: ") {
			continue
		}
		words := base.FieldsBlank(tail)
		r := mergeReviewBindRecorded{Key: strings.TrimSuffix(words[0], ".sha:")}
		if r.Key == "" {
			continue
		}
		if len(words) > 1 {
			r.Sha = words[1]
		}
		runs = append(runs, r)
	}
	return runs
}

func mergeReviewBindNoRun(a mergeReviewCanonAsk, path string) *mergeReviewRefusal {
	return a.refuse("%s reads PASS, and no canonical run is recorded for this story (%s holds none); run %s", a.File, path, a.Run.remedy())
}

// mergeReviewBindOwn is the run recorded at the frozen sha: this pass's own, else the first of any pass.
func mergeReviewBindOwn(r mergeReviewBindRun, runs []mergeReviewBindRecorded) (key string, ok bool) {
	for _, x := range runs {
		if x.Sha != r.Sha {
			continue
		}
		if x.Key == strings.TrimPrefix(r.Key, "run.") {
			return x.Key, true
		}
		if !ok {
			key, ok = x.Key, true
		}
	}
	return key, ok
}

func mergeReviewBindNoStory(a mergeReviewCanonAsk, runs []mergeReviewBindRecorded) *mergeReviewRefusal {
	var at []string
	for _, x := range runs {
		at = append(at, x.Sha)
	}
	return a.refuse("%s reads PASS, and no canonical run is recorded at the frozen sha %s (recorded at: %s); an earlier pass's run is reused only over a record-only change, decided with --story: pass --story <story file>, or run %s",
		a.File, a.Run.Sha, strings.Join(at, ", "), a.Run.remedy())
}

// mergeReviewBindNotReused is why one earlier run is not reused.
func mergeReviewBindNotReused(r mergeReviewBindRun, x mergeReviewBindRecorded, ans shard.PartRo) string {
	why, _, _ := strings.Cut(ans.Text, "\n")
	return "; " + x.Sha + ".." + r.Sha + ": " + why
}

func mergeReviewBindNoReuse(a mergeReviewCanonAsk, last shard.PartRo, why string) *mergeReviewRefusal {
	return a.undecided(last, "%s reads PASS, and no canonical run is recorded at the frozen sha %s, and no earlier pass's run is reusable (record-only paths%s); an earlier pass's run is accepted only when it ran at this frozen sha or the change since it is record-only: run %s",
		a.File, a.Run.Sha, why, a.Run.remedy())
}

// mergeReviewBindSame holds the review's two lines to the recorded run's command and result.
func mergeReviewBindSame(a mergeReviewCanonAsk, path string, run mergeReviewBindRecorded, invocation, result, ran, reported string) *mergeReviewRefusal {
	if canonical, reason := shard.PartRunFilter("`"+invocation+"`", a.Conv); !canonical {
		return a.refuse("%s reads PASS, and the recorded run (run.%s) invoked `%s`, which %s; run %s with the full collection", a.File, run.Key, invocation, reason, a.Run.remedy())
	}
	if span := shard.PartRunSpan(ran); mergeRecordRunNorm(span) != mergeRecordRunNorm(invocation) {
		return a.refuse("%s 'Canonical run: `%s`' is not the recorded run's invocation `%s` (run.%s in %s); copy the RECORDED-RUN invocation into 'Canonical run:', or run %s",
			a.File, span, invocation, run.Key, path, a.Run.remedy())
	}
	if mergeRecordRunNorm(reported) != mergeRecordRunNorm(result) {
		return a.refuse("%s 'Canonical result: %s' is not the recorded run's result '%s' (run.%s in %s, sha %s); copy the RECORDED-RESULT line verbatim and alone, commentary on the next line",
			a.File, reported, result, run.Key, path, run.Sha)
	}
	return nil
}
