package update

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

const (
	applyMarkerRel = KeyApplyingRel
	applyMaskRel   = ".claude/skills/ai-dlc-update/mask-reinject" + ".md"
)

// finish is ApplyFinish once both commits are known.
func (a *applyPull) finish() (ApplyReport, error) {
	d, p := a.refs.Dist, a.refs.Proj
	stamp, present, err := StampRead(p)
	if err == nil && !present {
		err = fmt.Errorf("the project has no %s, so there is nothing to move", StampRel)
	}
	if err != nil {
		return a.fail(err)
	}
	marker, flying, err := applyMarkerRead(a.w)
	if err != nil {
		return a.fail(err)
	}
	if !flying {
		if row, err := a.notApplied(stamp); err != nil {
			return a.fail(err)
		} else if row != nil {
			a.rep.Rows = append(a.rep.Rows, *row)
			return a.stop(ApplyMismatch)
		}
	}
	theirs, err := a.coreTree(a.refs.Theirs)
	if err != nil {
		return a.fail(err)
	}
	if flying {
		wrote, err := a.trees(marker.Theirs)
		if err != nil {
			return a.fail(fmt.Errorf("the marker of the pull in flight names a release that cannot be read: %w", err))
		}
		named, err := a.trees(a.refs.Theirs)
		if err != nil {
			return a.fail(err)
		}
		if wrote != named {
			a.rep.Rows = append(a.rep.Rows, applyRowOf(ApplyDecide, "restamp-identity-mismatch", StampRel,
				"the project was written from %s, and this command names %s, whose files are others. Nothing was written. Finish that pull with %s, then run %s, which names the next step",
				base.ShownName(marker.Theirs), base.ShownName(a.req.Theirs), applyForms{Base: marker.Base, Theirs: marker.Theirs}.next(applyNextFinish)+applyCarriedHint, a.shown().next(applyNextFinish)))
			return a.stop(ApplyMismatch)
		}
		at, err := a.stamped(stamp)
		if err != nil {
			return a.fail(err)
		}
		held, err := a.trees(at)
		if err != nil {
			return a.fail(err)
		}
		// A marker from another base than the stamp's recorded other merges. One that cannot be read is told by the apply.
		if from, err := a.trees(marker.Base); held != wrote && (err != nil || from != held) {
			if row, err := a.notNewer(at); err != nil {
				return a.fail(err)
			} else if row != nil {
				a.rep.Rows = append(a.rep.Rows, *row)
				return a.stop(ApplyMismatch)
			}
			a.rep.Rows = append(a.rep.Rows, applyRowOf(ApplyDecide, "restamp-base-mismatch", StampRel,
				"the project was written by a pull from %s, and it is stamped with %s, so the merges between the two were not told. Nothing was written. Run %s first",
				base.ShownName(marker.Base), base.ShownName(stamp.Commit.Value), applyForms{Base: stamp.Commit.Value, Theirs: a.req.Theirs, Carried: a.req.Carried}.next(applyNextApply)))
			return a.stop(ApplyMismatch)
		}
	}
	files, err := applyRelease(d, a.refs.Theirs)
	if err != nil {
		return a.fail(err)
	}
	if err := a.strays(files); err != nil {
		return a.fail(err)
	}
	if err := a.finishRows(stamp, marker, flying, files, theirs); err != nil {
		return a.fail(err)
	}
	kept, err := a.kept(files, marker.Open)
	if err != nil {
		return a.fail(err)
	}
	a.rep.Decisions = append(a.rep.Decisions, kept...)
	if applyOutstanding(a.rep.Rows, ApplyWorklist) {
		return a.stop(ApplyWithheld)
	}
	return a.stampNow(stamp, flying)
}

// notApplied is the row that holds the stamp when no apply of the release is recorded: a file the release takes away or a
// template it changes is known to an apply alone. A stamp that names the release already is not moved by a finish.
func (a *applyPull) notApplied(stamp Stamp) (*ApplyRow, error) {
	at, err := a.stamped(stamp)
	if err != nil || at == a.refs.Theirs {
		return nil, err
	}
	if row, err := a.notNewer(at); err != nil || row != nil {
		return row, err
	}
	flags := a.flags()
	row := applyRowOf(ApplyDecide, "finish-not-applied", StampRel,
		"there is no %s, so no apply of %s is recorded here, and what it takes away or changes in a template would be lost. Nothing was written. Run %s, then %s. A file that was merged by hand before is then named as not merged: do what its row says to keep it as it is",
		applyMarkerRel, base.ShownName(a.req.Theirs), applyRun(PullApplyVerb, append(flags, at, a.refs.Theirs)...), applyRun(PullFinishVerb, append(flags, at, a.refs.Theirs)...))
	return &row, nil
}

// applyToolUnmoved is the row of a finish that was told the pull carried the update tool, and did not stamp it.
const applyToolUnmoved = "restamp-machinery-unmoved"

// notNewer is the row for a release that is not after the one the stamp names, whose apply would be refused.
func (a *applyPull) notNewer(at string) (*ApplyRow, error) {
	way, err := pullNewerRead(a.refs.Dist, at, a.refs.Theirs)
	if err != nil {
		return nil, err
	}
	told := pullNotNewer(way, a.flags()...)
	if told == "" {
		return nil, nil
	}
	row := applyRowOf(ApplyDecide, "finish-theirs-not-newer", StampRel, "%s Nothing was written", told)
	return &row, nil
}

// toolAt is the release the stamp gives the update tool; known is false where it gives none that the clone holds.
func (a *applyPull) toolAt(stamp Stamp) (at string, known bool) {
	at, err := a.refs.Dist.Commit(stamp.SkillCommit.Value)
	return at, err == nil
}

// flags are those the printed commands of this pull need.
func (a *applyPull) flags() []string {
	if a.req.Carried {
		return []string{pullCarriedFlag}
	}
	return nil
}

// shown is the pull as its caller named it, for the commands of rows.
func (a *applyPull) shown() applyForms {
	return applyForms{Base: a.req.Base, Theirs: a.req.Theirs, Carried: a.req.Carried}
}

func (a *applyPull) coreTree(ref string) (string, error) {
	id, there, err := a.refs.Dist.Blob(ref, "core")
	if err == nil && !there {
		err = fmt.Errorf("%s has no core directory", base.ShownName(ref))
	}
	return id, err
}

// goTreeOwed says how the project's Go tree is not the release's, "" when it is. why is what is wrong with each file, none when it is
// what a stopped run left.
func (a *applyPull) goTreeOwed() (tree string, why map[string]string, err error) {
	want, err := applyGoWant(a.refs.Dist, a.refs.Theirs)
	if err != nil {
		return "", nil, err
	}
	have, _, err := applyGoRead(a.refs.Proj, applyGoTreeRel)
	if err != nil {
		return "", nil, err
	}
	left, err := applyGoLeft(a.refs.Proj)
	if err != nil {
		return "", nil, err
	}
	names, why := incomingDiff(have, want)
	switch {
	case len(names) > 0:
		return applyGoLines(applyGoTreeRel, applyGoFound{names: names, why: why}), why, nil
	case len(left) > 0:
		return "a run was stopped and left " + strings.Join(left, " and "), nil, nil
	}
	return "", nil, nil
}

// baseGone is what a stopped finish says whose mark names a base that this clone does not give. The stamp names the release already, so a
// person who takes the mark away without a look at the files would have the ones that were never written pass.
func (a *applyPull) baseGone(m applyMarker, err error) error {
	return fmt.Errorf("%s stands, and this clone does not give %s, the release it names as the base, so what the pull has not written cannot be told: fetch that release into %s, then run this again. Where no upstream has it any more, look at each file of the release %s by hand, then remove %s: %w",
		applyMarkerRel, base.ShownName(m.Base), base.ShownName(a.refs.Dist.Dir()), base.ShownName(m.Theirs), applyMarkerRel, err)
}

// stampBack is how the stamp that names from, of before the pull, comes back.
func (a *applyPull) stampBack(from string) string {
	at, was, err := pullBaseStamp(a.refs.Proj, a.refs.Theirs)
	switch {
	case err != nil || !was.names(from):
		return "put " + from + " back into the `commit:` line of " + StampRel
	case at == "HEAD":
		return "`git checkout HEAD -- " + StampRel + "`"
	}
	return "`" + nextShowTo("git", at+":"+StampRel, StampRel) + "`"
}

// finishRows makes every check of the tree. A WORKLIST row holds the stamp.
func (a *applyPull) finishRows(stamp Stamp, marker applyMarker, flying bool, files map[string]DistFile, theirs string) error {
	say := func(rows ...ApplyRow) { a.rep.Rows = append(a.rep.Rows, rows...) }
	refs := a.shown()
	again := "Then run " + refs.next(applyNextFinish)
	at, err := a.stamped(stamp)
	if err != nil {
		return err
	}
	// Which files still wait for the pull is told against the release it began at. Any other base would find none. That is the release
	// the stamp names, but for a finish that was stopped after it had stamped: the mark alone still tells it.
	began, named, stamped := at, stamp.Commit.Value, false
	if flying {
		held, err := a.trees(at)
		if err != nil {
			return err
		}
		wrote, err := a.trees(marker.Theirs)
		if err != nil {
			return err
		}
		stamped = held == wrote
	}
	if stamped {
		if began, err = a.refs.Dist.Commit(marker.Base); err != nil {
			return a.baseGone(marker, err)
		}
		if named = marker.Base; began != at {
			refs.Back = a.stampBack(began)
		}
	}

	tree, why, err := a.goTreeOwed()
	if err != nil {
		return err
	}
	if tree != "" && at == a.refs.Theirs && !flying { // an apply is refused beside such a stamp
		say(applyRowOf(ApplyWorklist, "finish-go-tree", applyGoTreeRel, "it is not, whole, the release's: %s. %s", a.goTreeWay(tree, why), again))
	} else if tree != "" {
		say(applyRowOf(ApplyWorklist, "finish-go-tree", applyGoTreeRel, "it is not, whole, the release's: %s. Run %s again, which puts it in place. %s", tree, refs.next(applyNextApply), again))
	}

	missing, err := a.missing(files)
	if err != nil {
		return err
	}
	unfilled, err := a.unfilled(files, again)
	if err != nil {
		return err
	}
	say(unfilled...)
	from, err := a.coreTree(began)
	if err != nil {
		return err
	}
	given, err := a.coreTree(a.refs.Base)
	if err != nil {
		return err
	}
	unapplied := map[string]bool{}
	var changed []applyFile
	switch {
	case from == given:
		if changed, err = a.finishFiles(files); err != nil {
			return err
		}
		rows := applyUnapplied(changed, refs, a.restore)
		for _, r := range rows {
			unapplied[r.Subject] = true
		}
		say(rows...)
	case at == a.refs.Theirs && !flying && len(missing) > 0:
		say(applyRowOf(ApplyWorklist, "finish-base-unverified", StampRel, "the stamp names %s already and no pull is in flight, but core files are missing: do what each finish-declared-missing row says before you deliver", base.ShownName(a.req.Theirs)))
	case at == a.refs.Theirs && !flying:
		say(applyRowOf(ApplyWorklist, "finish-base-unverified", StampRel, "the stamp names %s already and no pull is in flight, so an earlier finish did this. What is left is to deliver, which looks whether each file is there", base.ShownName(a.req.Theirs)))
	default:
		say(applyRowOf(ApplyWorklist, "finish-base-unverified", StampRel, "the pull began at %s and this command names %s as the base, whose core files are others, so what the pull has not written cannot be told. Run %s",
			base.ShownName(named), base.ShownName(a.req.Base), applyForms{Base: named, Theirs: a.req.Theirs, Carried: a.req.Carried}.next(applyNextFinish)))
	}

	for _, f := range missing {
		if !unapplied[base.ShownName(f.Project)] {
			say(applyRowOf(ApplyWorklist, "finish-declared-missing", f.Project, "the release has this core file and the project does not; to delete one is not a way to settle it. %s. %s", a.restore(f), again))
		}
	}
	if flying && a.req.Reported && at != a.refs.Theirs { // a stamp that names the release was moved by a finish that saw the report
		report, _, err := a.refs.Proj.Read(ReportRel)
		if err != nil {
			return err
		}
		own := false
		if region, has := ReportRegionOf(report); has { // an earlier release's report can lie there, for a delivery commits it
			if _, th, told := ReportPairOf(region); told {
				at, err := a.refs.Dist.Commit(th)
				own = err == nil && at == a.refs.Theirs
			}
		}
		if !own {
			say(applyRowOf(ApplyWorklist, "finish-report-gone", ReportRel, "the report of this pull is not there, and it alone names what the operator was asked. Run %s, which writes it again. %s", refs.next(applyNextApply), again))
		}
	}
	stand, err := a.undeleted(files)
	if err != nil {
		return fmt.Errorf("whether a file the operator gave up is gone was not told: %w", err)
	}
	for _, d := range stand {
		unsaved, err := a.unsaved(d.Path)
		if err != nil {
			return err
		}
		say(applyRowOf(ApplyWorklist, "finish-deletion-owed", d.Path, "the operator answered that this file goes, and it still stands. %s; or, to keep it after all, record an answer that opens with `Keep` to the question %s. %s", applyAway(d.Path, unsaved), d.Ask.Digest, again))
	}
	if flying {
		say(applyOpenLeft(marker.Open, refs)...)
	}
	rows, err := a.marksLeft(marker, again)
	if err != nil {
		return err
	}
	say(rows...)
	if flying {
		for _, s := range []struct {
			word string
			set  applyMarkerSet
		}{{applyMarkerClassify, marker.Classify}, {applyMarkerTemplate, marker.Template}, {applyMarkerFilled, marker.Filled}} {
			now := map[string]applyNow{}
			for _, f := range s.set.Files {
				now[f.Path] = applyNowOf(a.refs.Proj, f.Path)
			}
			s.set.Files = slices.DeleteFunc(slices.Clone(s.set.Files), func(f applyMarkerFile) bool { // it is to go, and a row says so
				return slices.ContainsFunc(stand, func(d ApplyDropped) bool { return d.Path == f.Path })
			})
			// Where the command's base is not the pull's, what the release changed is not told here: the lines stand as
			// they are, and the finish-base-unverified row holds the stamp.
			if s.word == applyMarkerClassify && from == given {
				left, used, err := a.keptSame(s.set.Files, changed, now, refs)
				if err != nil {
					return err
				}
				s.set.Files = left
				say(used...)
			}
			if s.word != applyMarkerFilled {
				say(applyMergesLeft(s.word, s.set, now, refs)...)
				continue
			}
			left, err := a.filledLeft(s.set, now, changed, refs)
			if err != nil {
				return err
			}
			a.rep.Rows = slices.DeleteFunc(a.rep.Rows, func(r ApplyRow) bool { // what finishFiles could not tell, the marker tells
				return r.Code == applyUnverified && slices.ContainsFunc(left, func(l ApplyRow) bool { return l.Subject == r.Subject })
			})
			say(left...)
		}
		if slices.ContainsFunc(marker.Template.Files, func(f applyMarkerFile) bool { return f.Path == settingsPath }) {
			owed, err := applySettingsOwed(a.refs)
			if err != nil {
				return err
			}
			if owed {
				say(applyRowOf(ApplyWorklist, "finish-template-json-unmerged", settingsPath, "the release's settings are still not all in it: run `%s`. %s. To keep the file as it is, take its `template:` line out of %s and lower the number on the `template-hashes:` line by one",
					NextStep(SettingsMergeVerb, "--base", a.refs.Base, "--theirs", a.refs.Theirs), again, applyMarkerRel))
			}
		}
	}
	if from == given {
		if err := a.finishRefile(); err != nil {
			return err
		}
	}
	hits := ClassifyCollisions(a.w, a.refs, ClassifySides{Theirs: true})
	if err := hits.Err(); err != nil {
		return fmt.Errorf("whether an extension still owes a label was not told: %w", err)
	}
	own, err := applyRelabelOwn(a.refs.Proj, hits.Rows)
	if err != nil {
		return err
	}
	say(applyLabelsLeft(own, NextStep(ApplyRelabelVerb, "--theirs", a.refs.Theirs, "--write"))...)
	modes, err := a.modes(files)
	if err != nil {
		return err
	}
	for _, f := range modes {
		if !unapplied[base.ShownName(f.Project)] {
			say(applyRowOf(ApplyWorklist, "finish-exec-owed", f.Project, "%s. %s", applyModeStep(f), again))
		}
	}
	return nil
}

// keptSame takes out of a marker's set each untouched copy that the project keeps of a core file the release did not
// change in this pull: one that uses nothing retired holds nothing, and one that does has a row of its own.
func (a *applyPull) keptSame(set []applyMarkerFile, changed []applyFile, now map[string]applyNow, refs applyForms) (left []applyMarkerFile, rows []ApplyRow, err error) {
	if len(set) == 0 {
		return set, nil, nil
	}
	was, err := applyRelease(a.refs.Dist, a.refs.Base)
	if err != nil {
		return nil, nil, err
	}
	for _, m := range set {
		at := slices.IndexFunc(changed, func(f applyFile) bool { return f.Project == m.Path && applyKeptCopy(f.Bucket) })
		untouched, _ := applyOwed(m, now[m.Path])
		if at < 0 || !untouched || changed[at].Theirs.Blob == "" || applyReleaseSide(was, changed[at].Core) != changed[at].Theirs {
			left = append(left, m)
			continue
		}
		retired := classifyRetiredNamesAt(a.w, a.refs, changed[at].Core, m.Path)
		if err := retired.Err(); err != nil {
			return nil, nil, fmt.Errorf("whether %s still uses something retired was not told: %w", base.ShownName(m.Path), err)
		}
		if len(retired.Rows) > 0 {
			rows = append(rows, applyKeptUsed(m, applyRetiredSaid(retired.Rows), refs))
		}
	}
	return left, rows, nil
}

// unfilled is a row for each line of a file that setup fills in which the project still holds as the release has it,
// token and all. Every finish looks, whether the pull wrote the file or not. A file that is not there is the missing
// files' row.
func (a *applyPull) unfilled(files map[string]DistFile, again string) (rows []ApplyRow, err error) {
	for _, core := range ClassifySited() {
		if _, has := files[core]; !has {
			continue
		}
		at, _ := base.MapToInstalled(core)
		cannot := func(err error) error {
			return fmt.Errorf("whether %s still holds a {token} of setup cannot be told: %w", base.ShownName(at), err)
		}
		release, there, err := a.refs.Dist.Show(a.refs.Theirs, core)
		if err == nil && !there {
			err = errors.New("the release's copy could not be read")
		}
		if err != nil {
			return nil, cannot(err)
		}
		var text []byte
		info, there, err := a.refs.Proj.Stat(at)
		if err == nil && there && info.IsRegular {
			text, _, err = a.refs.Proj.Read(at)
		}
		if err != nil {
			return nil, cannot(err)
		}
		hits, err := applyUnfilled(core, release, text)
		if err != nil {
			return nil, cannot(err)
		}
		for _, h := range hits {
			rows = append(rows, applyRowOf(ApplyWorklist, "finish-token-unfilled", fmt.Sprintf("%s:%d", at, h.Line),
				"setup fills in this line, and it still holds %s. Fill it with the project's value: rule 3 of the ai-dlc-setup skill says that template variables must be replaced with actual values. Setup names no value for a project that has none, such as one with no deploy command, so ask the operator for the value. Any value of the project's own in place of the token passes. %s",
				strings.Join(h.Tokens, " "), again))
		}
	}
	return rows, nil
}

// filledLeft is a row for each merge of a file with filled values that nobody made. An untouched one can be merged as it is:
// where the release changed only what the values write over, the merge gives the old text.
func (a *applyPull) filledLeft(set applyMarkerSet, now map[string]applyNow, changed []applyFile, refs applyForms) ([]ApplyRow, error) {
	if set.State == applyMarkerUnrecorded {
		var owed []string
		for _, f := range changed {
			if applyActOf(f.Core, f.Bucket) != applyActMerge || applySitedAt(f.Project) == "" || f.Theirs.Blob == "" || applyNowOf(a.refs.Proj, f.Project).Gone {
				continue
			}
			if settled, err := a.siteSettled(f.Core); err != nil {
				return nil, err
			} else if !settled {
				owed = append(owed, f.Project)
			}
		}
		return applyFilledUnrecorded(owed, refs), nil
	}
	var owed []applyMarkerFile
	for _, f := range set.Files {
		core := applySitedAt(f.Path)
		if untouched, _ := applyOwed(f, now[f.Path]); untouched && core != "" {
			if settled, err := a.siteSettled(core); err != nil {
				return nil, err
			} else if settled {
				continue
			}
		}
		owed = append(owed, f)
	}
	set.Files = owed
	return applyMergesLeft(applyMarkerFilled, set, now, refs), nil
}

// siteSettled says whether the project's copy of a file with filled values is the release's but for those values, and uses
// nothing that a release retired.
func (a *applyPull) siteSettled(core string) (bool, error) {
	if filled, err := a.siteFilled(core); err != nil || !filled {
		return false, err
	}
	retired := ClassifyRetiredNamesIn(a.w, a.refs, core)
	if err := retired.Err(); err != nil {
		return false, fmt.Errorf("whether %s still uses something retired was not told: %w", base.ShownName(core), err)
	}
	return len(retired.Rows) == 0, nil
}

// siteFilled says whether the project's copy of a file with filled values is the release's but for those values.
func (a *applyPull) siteFilled(core string) (bool, error) {
	at, _ := base.MapToInstalled(core)
	ours, there, err := a.refs.Proj.Read(at)
	if err != nil {
		return false, err
	}
	theirs, shipped, err := a.refs.Dist.Show(a.refs.Theirs, core)
	if err != nil || !there || !shipped || bytes.IndexByte(ours, 0) >= 0 {
		return false, err
	}
	from, _, err := a.refs.Dist.Show(a.refs.Base, core)
	if err != nil {
		return false, err
	}
	blocks, err := ClassifyBlocks(a.w, theirs, ours)
	return err == nil && classifySiteFilled(core, from, theirs, blocks), err
}

func applyNowOf(p Proj, rel string) applyNow {
	_, there, err := p.Lstat(rel)
	if err != nil {
		return applyNow{Fault: err.Error()}
	}
	if !there {
		return applyNow{Gone: true}
	}
	s, err := applyProjectSide(p, rel)
	if err != nil {
		return applyNow{Fault: err.Error()}
	}
	return applyNow{Side: s}
}

// finishFiles classifies the pull's files again, and says of each with filled values whether it is the release's
// outside them.
func (a *applyPull) finishFiles(now map[string]DistFile) (files []applyFile, err error) {
	buckets := ClassifyBuckets(a.w, a.refs)
	if err := buckets.Err(); err != nil {
		return nil, fmt.Errorf("which files still wait for the pull was not told: %w", err)
	}
	if err := a.classified(buckets.Rows); err != nil {
		return nil, err
	}
	for _, c := range buckets.Rows {
		f := applyFile{Core: c.Core, Project: c.Project, Bucket: c.Bucket, Theirs: applyReleaseSide(now, c.Core)}
		files = append(files, f)
		if applyActOf(c.Core, c.Bucket) != applyActMerge || !slices.Contains(ClassifySited(), c.Core) || f.Theirs.Blob == "" {
			continue
		}
		answer := ClassifySiteFile(a.w, a.refs, c.Core, a.refs.Theirs)
		filled, err := a.siteFilled(c.Core)
		if filled {
			continue
		}
		var said []string
		if err != nil {
			said = append(said, err.Error())
		} else if applySitesMatch(answer) {
			said = append(said, "a line that holds a value is not the release's beside it")
		}
		for _, s := range answer.Rows {
			if s.Failing {
				said = append(said, s.Status+" "+s.Detail)
			}
		}
		if err := answer.Err(); err != nil {
			said = append(said, err.Error())
		}
		a.rep.Rows = append(a.rep.Rows, applyRowOf(ApplyNote, applyUnverified, c.Project,
			"it carries values filled in at setup, and differs from the release's outside them, so whether it was merged is not told here: look that the release's changes are in it. %s", strings.Join(said, "; ")))
	}
	return files, nil
}

// finishRefile holds the stamp while skills the project added to core's own list are not in the project's list.
func (a *applyPull) finishRefile() error {
	owed, err := a.refileOwed()
	if err != nil || len(owed) == 0 {
		return err
	}
	rel, _ := base.MapToInstalled(applySkillSchema)
	refs := a.shown()
	a.rep.Rows = append(a.rep.Rows, applyRowOf(ApplyWorklist, "finish-refile-owed", rel,
		"skills the project added here are not in %s: %s. Add each to that file, a JSON list of names such as [\"one\", \"two\"], and then put the release's file back, which drops every other edit of yours in it: `%s`. Then run %s",
		applySkillsRel, strings.Join(owed, " "), nextShowTo("git -C "+nextQuote(a.refs.Dist.Dir()), nextQuote(a.refs.Theirs+":"+applySkillSchema), nextQuote(rel)), refs.next(applyNextFinish)))
	return nil
}

// refileOwed is those skills.
func (a *applyPull) refileOwed() ([]string, error) {
	rel, _ := base.MapToInstalled(applySkillSchema)
	ours, there, err := a.refs.Proj.Read(rel)
	if err != nil {
		return nil, err
	}
	theirs, shipped, err := a.refs.Dist.Show(a.refs.Theirs, applySkillSchema)
	if err != nil {
		return nil, err
	}
	if !there || !shipped || string(ours) == string(theirs) {
		return nil, nil
	}
	drift := ClassifyCoreDrift(a.w, a.refs, nil)
	if err := drift.Err(); err != nil {
		return nil, fmt.Errorf("whether %s was changed in place was not told: %w", base.ShownName(rel), err)
	}
	if !slices.ContainsFunc(drift.Rows, func(d ClassifyDrift) bool { return d.Status == applyDrifted && d.Core == applySkillSchema }) {
		return nil, nil
	}
	was, _, err := a.refs.Dist.Show(a.refs.Base, applySkillSchema)
	if err != nil {
		return nil, err
	}
	list, there, err := a.refs.Proj.Read(applySkillsRel)
	if err != nil {
		return nil, err
	}
	owed, err := applySkillsOwed(applyRefileIn{Base: was, Theirs: theirs, Project: ours, Extension: list, HasExtension: there})
	if err != nil {
		return nil, fmt.Errorf("which skills the project added to %s was not told: %w", base.ShownName(rel), err)
	}
	return owed, nil
}

// stampNow moves the stamp and then takes the marker away.
func (a *applyPull) stampNow(stamp Stamp, flying bool) (ApplyReport, error) {
	d, p := a.refs.Dist, a.refs.Proj
	short, err := applyShortID(d, a.refs.Theirs)
	if err != nil {
		return a.fail(err)
	}
	text, there, err := d.Show(a.refs.Theirs, "VERSION")
	if err == nil && !there {
		err = errors.New("the release has no VERSION file")
	}
	version := base.TrimSpaceC(string(text))
	if err == nil && version == "" {
		err = errors.New("the release's VERSION file is empty")
	}
	if err != nil {
		return a.fail(fmt.Errorf("the stamp is not moved: %w", err))
	}
	// Before the stamp moves: a release that cannot be built must not leave a pull half finished.
	in, err := IncomingBuild(a.w, d, a.refs.Theirs)
	if err != nil {
		return a.fail(fmt.Errorf("the stamp is not moved: %w", err))
	}
	pair := StampPair{Version: version, Commit: short}
	var tool *StampPair
	if a.req.Carried && flying { // the tool's files are known to have come by an apply alone
		tool = &pair
	}
	a.rep.Wrote = true
	if err := StampWrite(p, &pair, tool); err != nil {
		return a.fail(err)
	}
	moved := base.ShownName(a.req.Base) + " -> " + short
	a.rep.Rows = append(a.rep.Rows, applyRowOf(ApplyResolved, "restamp", moved, ""))
	if tool != nil {
		a.rep.Rows = append(a.rep.Rows, applyRowOf(ApplyResolved, "restamp-machinery", moved, "the pull brought the update tool too, so the tool's version and commit moved to %s with the rulebook's", version))
	}
	if at, known := a.toolAt(stamp); a.req.Carried && tool == nil && (!known || at != a.refs.Theirs) {
		a.rep.Rows = append(a.rep.Rows, ApplyRow{Kind: ApplyDecide, Code: applyToolUnmoved, Subject: StampRel, Advisory: true,
			Detail: applyOneLine("the update tool's own version was not moved: there was no " + applyMarkerRel + ", so no apply is recorded that brought its files")})
	}
	if flying {
		if err := a.w.FS.Remove(record.StatefileApplyingPath(a.w)); err != nil {
			return a.fail(a.markerStays(err))
		}
		if _, still, err := p.Lstat(applyMarkerRel); err != nil || still {
			return a.fail(a.markerStays(err))
		}
	} else {
		a.rep.Rows = append(a.rep.Rows, ApplyRow{Kind: ApplyDecide, Code: "restamp-identity-unchecked", Subject: StampRel, Advisory: true,
			Detail: applyOneLine("the stamp was moved, but there was no " + applyMarkerRel + ", so nothing shows that " + base.ShownName(a.req.Theirs) + " is the release this project was written from: look before the next pull, which starts from this stamp")})
	}
	a.rep.Rows = append(a.rep.Rows, applyRowOf(ApplyResolved, "consistent", short, "every check of the project against the release passed"))
	a.rep.Outcome = ApplyFinished
	if err := a.after(in); err != nil {
		return a.fail(fmt.Errorf("the stamp is moved and the pull is finished, but what the release says of the project could not be read: %w", err))
	}
	return a.rep, nil
}

func (a *applyPull) markerStays(err error) error {
	return errors.Join(fmt.Errorf("the stamp is moved, and %s could not be removed, so the project still reads as in the middle of a pull: take it away with `rm -- %s`", applyMarkerRel, applyMarkerRel), err)
}

// applyShortID is the short name of a commit, as stamps and overrides hold it.
func applyShortID(d *Dist, commit string) (string, error) {
	out := d.Git(nil, "rev-parse", "--short", commit)
	short := strings.TrimSuffix(string(out.Stdout), "\n")
	if out.Err != nil || out.Exit != 0 || short == "" || !strings.HasPrefix(commit, short) {
		return "", fmt.Errorf("the short name of %s could not be read%s", commit, distSaid(out))
	}
	return short, nil
}
