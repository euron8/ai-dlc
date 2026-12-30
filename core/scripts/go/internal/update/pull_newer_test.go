package update

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func TestPullNotNewer(t *testing.T) {
	const resolve, main = "ai-dlc-update pull resolve`,", "ai-dlc-update pull apply --x s m`."
	for _, c := range []struct {
		name string
		f    pullNewerFacts
		says string // "" for a pull that is let through
	}{
		{"newer", pullNewerFacts{Newer: true, StampOnMain: true, TheirsOnMain: true}, ""},
		{"newer, both off main", pullNewerFacts{Newer: true}, ""},
		{"the other side of a merge on main", pullNewerFacts{StampOnMain: true, TheirsOnMain: true}, resolve},
		{"off main to main", pullNewerFacts{TheirsOnMain: true}, ""},
		{"older", pullNewerFacts{Older: true, StampOnMain: true, TheirsOnMain: true}, resolve},
		{"older, the stamp off main", pullNewerFacts{Older: true, TheirsOnMain: true}, main},
		{"older, the stamp ahead of main", pullNewerFacts{Older: true, TheirsOnMain: true, MainOlder: true}, "nothing to pull"},
		{"a side branch", pullNewerFacts{StampOnMain: true}, resolve},
		{"another side branch", pullNewerFacts{}, main},
	} {
		c.f.Stamp, c.f.Theirs, c.f.Main = "s", "t", "m"
		got := pullNotNewer(c.f, "--x")
		if (got == "") != (c.says == "") || !strings.Contains(got, c.says) {
			t.Errorf("%s: %q", c.name, got)
		}
		if c.says == resolve && strings.Contains(got, "pull apply") {
			t.Errorf("%s: it names an apply: %q", c.name, got)
		}
	}
}

// newerKit is the pull kit with a third release, drops, that only takes a script away, and a branch side cut at base.
type newerKit struct {
	pullKit
	b, th, drops, side string
	one                string
}

func makeNewerKit(t *testing.T, named basetest.Option) *newerKit {
	t.Helper()
	k := &newerKit{pullKit: newPullKit(t, named)}
	k.b, k.th, k.one = k.r.Base, k.r.Theirs, filepath.Join(k.w.Root, pullScripts+"one.sh")
	dir := k.r.Dist.dir
	branch := git(t, k.w, dir, "branch", "--show-current")
	git(t, k.w, dir, "rm", "-q", "core/scripts/one.sh")
	git(t, k.w, dir, "commit", "-qm", "drops")
	k.drops = git(t, k.w, dir, "rev-parse", "HEAD")
	git(t, k.w, dir, "checkout", "-q", "-b", "side", k.b)
	put(t, dir, "core/scripts/one.sh", "one side\n")
	git(t, k.w, dir, "commit", "-qam", "side")
	k.side = git(t, k.w, dir, "rev-parse", "HEAD")
	git(t, k.w, dir, "checkout", "-q", branch)
	_, err := CloneFetch(k.w, CloneSpec{Project: k.w.Root, Upstream: dir, Refs: []string{k.side}})
	must(t, err)
	return k
}

// at lays the project out as release files with its stamp at commit.
func (k *newerKit) at(files classifyFiles, commit string) {
	k.t.Helper()
	k.lay(k.t, files)
	typedBystanders(k.t, k.w.Root)
	put(k.t, k.w.Root, StampRel, "version: 1.0.0\ncommit: "+commit+"\nupstream: "+k.r.Dist.dir+"\nskill_version: 1.0.0\nskill_commit: "+commit+"\n")
	k.commit()
}

func (k *newerKit) commit() {
	k.t.Helper()
	git(k.t, k.w, k.w.Root, "add", "-A")
	git(k.t, k.w, k.w.Root, "commit", "-q", "--allow-empty", "-m", "project")
}

// step runs a form and holds its exit, what it says, and whether the stamp and the tree stood still.
func (k *newerKit) step(name string, form func(base.World, []string, pullArtifacts) base.Result, exit int, still bool, args, says, not []string) string {
	k.t.Helper()
	stamp := k.read(filepath.Join(k.w.Root, StampRel))
	before := git(k.t, k.w, k.w.Root, "status", "--porcelain", "-uall")
	r, out, errOut := k.run(func(w base.World) base.Result { return form(w, args, SelfupArtifacts) })
	all := out + errOut
	if r.Exit != exit {
		k.t.Errorf("%s: exit %d, want %d\n%s", name, r.Exit, exit, all)
	}
	for _, s := range says {
		if !strings.Contains(all, s) {
			k.t.Errorf("%s: %q is not said:\n%s", name, s, all)
		}
	}
	for _, s := range not {
		if strings.Contains(all, s) {
			k.t.Errorf("%s: %q is said:\n%s", name, s, all)
		}
	}
	if after := git(k.t, k.w, k.w.Root, "status", "--porcelain", "-uall"); still && (after != before || k.read(filepath.Join(k.w.Root, StampRel)) != stamp) {
		k.t.Errorf("%s: something was written: %q, then %q", name, before, after)
	}
	return all
}

func pullResolveStep(w base.World, args []string, _ pullArtifacts) base.Result {
	return PullResolve(w, args)
}

// A finish stamps no release whose apply is not recorded, and says the way on; each way on is run to its end.
func TestFinishNeedsAnApply(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	const held = "DECIDE finish-not-applied " + StampRel + " withheld"
	next := func(verb string, args ...string) string { return applyRun(verb, args...) }

	k.at(k.now, k.th)
	k.step("a script is dropped", pullFinish, 1, true, []string{k.th, k.drops}, []string{held, next(PullApplyVerb, k.th, k.drops) + ", then " + next(PullFinishVerb, k.th, k.drops)}, nil)
	k.step("its apply", pullApply, 0, false, []string{k.th, k.drops}, []string{"DECIDE pristine-delete "}, nil)
	k.step("its finish", pullFinish, 0, false, []string{k.th, k.drops}, nil, []string{held})
	if k.read(k.one) != "" {
		t.Error("the dropped script stands")
	}

	k.at(k.now, k.th)
	k.step("another base, carried", pullFinish, 1, true, []string{pullCarriedFlag, k.b, k.drops}, []string{held, next(PullApplyVerb, pullCarriedFlag, k.th, k.drops)}, []string{"finish-base-unverified"})
	k.step("an older release", pullFinish, 1, true, []string{k.th, k.b}, []string{"DECIDE finish-theirs-not-newer ", next(PullResolveVerb) + ","}, []string{"pull apply", held})
	k.mark(t, func(m *applyMarker) { m.Base, m.Theirs = k.drops, k.b })
	k.step("an older release, by a mark from another base", pullFinish, 1, true, []string{k.drops, k.b}, []string{"DECIDE finish-theirs-not-newer ", applyRun(PullResolveVerb) + ","}, []string{"pull apply", "restamp-base-mismatch"})
	must(t, os.Remove(filepath.Join(k.w.Root, applyMarkerRel)))
	k.mark(t, func(m *applyMarker) { m.Base, m.Theirs = k.b, k.drops })
	k.step("an older release than the mark's", pullFinish, 1, true, []string{k.th, k.b}, []string{"DECIDE restamp-identity-mismatch ", "which names the next step"}, []string{"pull apply"})
	must(t, os.Remove(filepath.Join(k.w.Root, applyMarkerRel)))
	k.step("the way on", pullResolveStep, 0, true, nil, []string{"RESOLVE base=" + k.th + " theirs=" + k.drops}, nil)

	// The tree is the release already: the way on asks nothing and leaves every file as it is.
	k.at(k.now, k.b)
	must(t, os.Remove(k.one))
	k.commit()
	k.step("the release already", pullFinish, 1, true, []string{k.b, k.drops}, []string{held}, nil)
	k.step("its apply", pullApply, 0, false, []string{k.b, k.drops}, nil, []string{"ASK ", "WORK "})
	if got := git(t, k.w, k.w.Root, "status", "--porcelain", "-uall"); got != "?? "+applyMarkerRel+"\n?? "+ReportRel {
		t.Errorf("an apply over the release itself wrote %q", got)
	}
	k.step("its finish", pullFinish, 0, false, []string{k.b, k.drops}, nil, nil)

	// A stamp at the release is not moved, so it is not held.
	k.at(k.now, k.drops)
	k.step("stamped already", pullFinish, 1, false, []string{k.b, k.drops}, []string{"finish-base-unverified"}, []string{held})
}

// The mark is gone after a merge by hand: the new apply takes the merged file for the one it found.
func TestFinishAfterAMergeByHand(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	k.at(k.from, k.b)
	put(t, k.w.Root, pullScripts+"one.sh", "one mine\n")
	k.commit()
	pair := []string{k.b, k.th}
	k.step("apply", pullApply, 0, false, pair, []string{"WORK classify "}, nil)
	put(t, k.w.Root, pullScripts+"one.sh", "one 2 and mine\n")
	must(t, os.Remove(filepath.Join(k.w.Root, applyMarkerRel)))
	k.step("no mark", pullFinish, 1, false, pair, []string{"finish-not-applied", "named as not merged"}, nil)
	k.step("apply again", pullApply, 0, false, pair, nil, nil)
	k.step("held for the merge", pullFinish, 1, false, pair, []string{"finish-classify-unmerged"}, nil)
	mark, count := k.read(filepath.Join(k.w.Root, applyMarkerRel)), 0
	var kept []string
	for _, l := range strings.Split(mark, "\n") {
		if strings.HasPrefix(l, "classify: ") {
			count++
			continue
		}
		kept = append(kept, l)
	}
	mark = strings.Replace(strings.Join(kept, "\n"), "classify-hashes: 1", "classify-hashes: 0", 1)
	if count != 1 || !strings.Contains(mark, "classify-hashes: 0") {
		t.Fatalf("the mark: %d, %q", count, mark)
	}
	put(t, k.w.Root, applyMarkerRel, mark)
	k.step("as the row says", pullFinish, 0, false, pair, nil, nil)
	if k.read(k.one) != "one 2 and mine\n" {
		t.Errorf("the merge is lost: %q", k.read(k.one))
	}
}

// filledPull is a project with values filled in at setup, after the apply of a release that changes each file so: dev.md in a line of
// its own too, qa.md only in the text that the value writes over, deploy-validate.md in its
// last line and by a line less above the command, where the project's command has two lines and a value stands in a line of prose too, and implementation.md as given.
func filledPull(t *testing.T, value string, impl ...string) (k *newerKit, pair []string, at map[string]string) {
	t.Helper()
	k, at = newNewerKit(t), map[string]string{}
	for core := range siteTree() {
		at[core], _ = base.MapToInstalled(core)
	}
	sub := func(text string, pairs ...string) string { return strings.NewReplacer(pairs...).Replace(text) }
	block := []string{"- more\n", "- more of it\n"}
	tree := siteTree()
	tree[siteDeploy] = sub(siteDeployText, "{deploy_command}", "set -e\n{deploy_command}")
	k.at(k.typedRelease(tree, classifyFiles{
		siteDev:    sub(siteDevText, append(block, "r1\n", "r1\nthe new duty\n")...),
		siteQA:     sub(siteDevText, block...),
		siteImpl:   sub(siteImplText, impl...),
		siteDeploy: sub(siteDeployText, "last\n", "last 2\n"),
	}), k.b)
	own := sub(siteDevText, "- {own_paths}\n- more\n", "- src\n")
	put(t, k.w.Root, at[siteDev], own)
	put(t, k.w.Root, at[siteQA], own)
	put(t, k.w.Root, at[siteImpl], sub(siteImplText, "{smoke_command}", value))
	put(t, k.w.Root, at[siteDeploy], sub(tree[siteDeploy], "{x}", "make one", "{deploy_command}", "make one\nmake two", "{smoke_command}", "make smoke"))
	k.commit()
	pair = []string{k.b, k.th}
	k.step("apply", pullApply, 0, false, pair, []string{"WORK classify " + siteDev, "WORK classify " + siteQA, "WORK classify " + siteImpl, "WORK classify " + siteDeploy}, nil)
	return k, pair, at
}

// unmarked takes the lines of these files, or with none the whole record, out of what the marker says of files with filled values.
func (k *newerKit) unmarked(from, to string, paths ...string) {
	k.t.Helper()
	var kept []string
	for _, l := range strings.Split(k.read(filepath.Join(k.w.Root, applyMarkerRel)), "\n") {
		_, path, _ := strings.Cut(l, "\t")
		if !strings.HasPrefix(l, "filled: ") || len(paths) > 0 && !slices.Contains(paths, path) {
			kept = append(kept, l)
		}
	}
	text := strings.Join(kept, "\n")
	if strings.Count(text, from) != 1 {
		k.t.Fatalf("%q is not once in %q", from, text)
	}
	put(k.t, k.w.Root, applyMarkerRel, strings.Replace(text, from, to, 1))
}

// A file with values filled in at setup that was handed back and left alone holds the finish, but not where the release changed only
// what those values write over: there the merge is the old text.
func TestFinishHoldsForAFileWithFilledValues(t *testing.T) {
	basetest.Beside(t)
	retired, _ := base.MapToInstalled(base.ReplacedAll()[0].Old)
	k, pair, at := filledPull(t, retired, "({smoke_command})", "({smoke_command} --all)")
	const unmerged = "finish-filled-unmerged "
	out := k.step("left alone", pullFinish, 1, false, pair, []string{unmerged + at[siteDev], unmerged + at[siteImpl], unmerged + at[siteDeploy]}, []string{at[siteQA]})
	if rows := k.rows(out); strings.Contains(rows, applyUnverified) || !strings.Contains(rows, applyMaskRel) {
		t.Errorf("the rows: %s", rows)
	}
	if stamp := k.read(filepath.Join(k.w.Root, StampRel)); !strings.Contains(stamp, "\ncommit: "+k.b+"\n") {
		t.Errorf("it is stamped: %s", stamp)
	}

	put(t, k.w.Root, at[siteDeploy], strings.Replace(k.read(filepath.Join(k.w.Root, at[siteDeploy])), "last\n", "<<<<<<< mine\nlast\n=======\nlast 2\n>>>>>>> theirs\n", 1))
	k.step("merged halfway", pullFinish, 1, false, pair, []string{"finish-conflict-marks " + at[siteDeploy]}, nil)

	// Two are merged, and the third kept as its row says: that one is still named.
	put(t, k.w.Root, at[siteDeploy], strings.NewReplacer("{x}", "make one", "{deploy_command}", "make one\nmake two", "{smoke_command}", "make smoke", "last\n", "last 2\n").Replace(siteDeployText))
	put(t, k.w.Root, at[siteImpl], strings.Replace(siteImplText, "{smoke_command}", "make smoke", 1))
	k.unmarked("filled-hashes: 4", "filled-hashes: 3", at[siteDev])
	k.step("merged and kept", pullFinish, 0, false, pair, []string{"pull: " + at[siteDev] + ": it carries values filled in at setup"}, []string{unmerged, "pull: " + at[siteDeploy]})
}

// The marker of an older engine names no such file. The finish holds for it all the same, by a row of its own, and what that row says
// lets through a file that is kept. One that is merged is no longer named, with no edit of the marker, wherever its values stand.
func TestFinishHoldsForFilledValuesAfterAnOlderEngine(t *testing.T) {
	basetest.Beside(t)
	k, pair, at := filledPull(t, "make smoke", "story file. ", "story file. NEW DUTY. ")
	k.unmarked("filled-hashes: 4\n", "")
	const unrecorded = "finish-filled-unrecorded "
	out := k.step("left alone", pullFinish, 1, false, pair, []string{unrecorded + at[siteDev], unrecorded + at[siteImpl], unrecorded + at[siteDeploy]}, []string{at[siteQA], "finish-filled-unmerged"})
	if rows := k.rows(out); strings.Contains(rows, applyUnverified) {
		t.Errorf("the rows: %s", rows)
	}
	for _, core := range []string{siteDev, siteDeploy} {
		text := k.read(filepath.Join(k.w.Root, at[core]))
		put(t, k.w.Root, at[core], strings.NewReplacer("r1\n", "r1\nthe new duty\n", "last\n", "last 2\n", "set -e\n", "").Replace(text))
	}
	merged := k.read(filepath.Join(k.w.Root, at[siteDeploy]))
	for name, text := range map[string]string{
		"a byte of the project's beside a value":   strings.Replace(merged, "above the site\n", "above the site.\n", 1),
		"a line that the release took out, beside": strings.Replace(merged, "make one\nmake two", "set -e\nmake one\nmake two", 1),
	} {
		put(t, k.w.Root, at[siteDeploy], text)
		k.step(name, pullFinish, 1, false, pair, []string{unrecorded + at[siteDeploy]}, []string{unrecorded + at[siteDev]})
	}
	put(t, k.w.Root, at[siteDeploy], merged)
	out = k.step("two merged", pullFinish, 1, false, pair, []string{unrecorded + at[siteImpl]}, []string{unrecorded + at[siteDev], unrecorded + at[siteDeploy], at[siteQA]})
	row := rowOf(t, k.rows(out), strings.TrimSuffix(unrecorded, " "))
	line := lineOf(t, row, "filled-hashes: ")
	marker := k.read(filepath.Join(k.w.Root, applyMarkerRel))
	if strings.Contains(marker, applyMarkerOpens) {
		t.Fatalf("something is open, so the line does not go at the end: %q", marker)
	}
	put(t, k.w.Root, applyMarkerRel, marker+line+"\n")
	k.types("the finish", k.printed("two merged", row, append([]string{PullFinishVerb}, pair...))[0], 0)
	k.delivers("then", pair)
}

func TestApplyGoesNoReleaseBack(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	resolve := applyRun(PullResolveVerb) + ","
	k.at(k.now, k.th)
	for _, base := range []string{k.drops, k.th} {
		k.step("older", pullApply, 1, true, []string{base, k.b}, []string{"REFUSED apply-theirs-not-newer rc=1", "is older", resolve}, []string{"pull apply"})
	}
	k.step("a side branch", pullApply, 1, true, []string{k.th, k.side}, []string{"REFUSED apply-theirs-not-newer rc=1", resolve}, []string{"pull apply"})
	k.step("a dry run", func(w base.World, args []string, _ pullArtifacts) base.Result { return PullDryRun(w, args) }, 1, true, []string{k.th, k.b}, []string{"REFUSED dry-run-theirs-not-newer rc=1"}, nil)
	k.step("the nearest that passes", pullApply, 1, true, []string{k.b, k.drops}, []string{"REFUSED apply-base-stale rc=1", applyRun(PullApplyVerb, k.th, k.drops)}, nil)

	// A pull back that an older engine began goes on to its end; one of another pair does not.
	put(t, k.w.Root, applyMarkerRel, "nothing\n")
	k.step("a mark that cannot be read", pullApply, 2, true, []string{k.th, k.b}, nil, []string{"not-newer"})
	k.mark(t, func(m *applyMarker) { m.Base, m.Theirs = k.th, k.side })
	k.step("another pair's mark", pullApply, 1, false, []string{k.th, k.b}, []string{"REFUSED apply-theirs-not-newer rc=1"}, nil)
	k.mark(t, func(m *applyMarker) { m.Base, m.Theirs = k.th, k.b })
	k.step("begun", pullApply, 0, false, []string{k.th, k.b}, []string{"NEXT " + NextStep(PullFinishVerb, k.th, k.b)}, nil)
	k.step("and finished", pullFinish, 0, false, []string{k.th, k.b}, nil, nil)
}

// A project stamped off main is brought to main by the command that is printed.
func TestApplyFromASideBranch(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	k.at(k.from, k.side)
	put(t, k.w.Root, pullScripts+"one.sh", "one side\n")
	k.commit()
	text := k.step("older than the branch", pullApply, 1, true, []string{k.side, k.b}, []string{"REFUSED apply-theirs-not-newer rc=1"}, nil)
	k.types("the command", k.printed("older", text, []string{PullApplyVerb, k.side, k.drops})[0], 0)
	k.step("its finish", pullFinish, 0, false, []string{k.side, k.drops}, nil, nil)
}

// The operator said the file goes. An apply hands it back, and the finish holds until it is gone or is to stay.
func TestFinishHoldsForADeletion(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	for _, end := range []string{"rm", "keep", "kept later"} {
		must(t, os.RemoveAll(filepath.Join(k.gitDir, "ai-dlc-pull")))
		must(t, os.RemoveAll(record.HistoryAnswersPath(k.w)))
		git(t, k.w, k.w.Root, "checkout", "-q", "-f", "-B", strings.ReplaceAll(end, " ", "-"))
		k.at(k.now, k.th)
		put(t, k.w.Root, pullScripts+"one.sh", "one mine "+end+"\n")
		k.commit()
		pair := []string{k.th, k.drops}
		k.step("the apply", pullApply, 0, false, pair, nil, []string{"ASK "})
		digest := k.digestOf(pullScripts + "one.sh")
		k.answer(digest, "Delete it")
		k.step("still there", pullFinish, 1, false, pair, []string{"finish-deletion-owed"}, nil)
		switch end {
		case "rm":
			must(t, os.Remove(k.one))
		case "keep":
			k.answer(digest, "Keep it")
		default: // asked once more, after the write
			later := strings.Repeat("d", 64)
			_, err := KeyLedgerAdd(k.r.Proj, KeyLedgerRow{Family: applyDropFamily, Path: "scripts/one.sh", Digest: later, State: "-", Theirs: k.drops})
			must(t, err)
			k.answer(later, "Keep it")
		}
		k.step(end, pullFinish, 0, false, pair, nil, []string{"finish-deletion-owed"})
	}
}

func TestReportMarkSaysWhy(t *testing.T) {
	w, _ := basetest.World(t, basetest.Installed())
	w.Run = func(base.Cmd) base.Out { return base.Out{Exit: -1, Err: os.ErrPermission} }
	p, err := ProjOpen(w, w.Root)
	must(t, err)
	if _, err := reportMark(p, ReportRecord{}, nil); err == nil || !strings.Contains(err.Error(), os.ErrPermission.Error()) {
		t.Errorf("the reason: %v", err)
	}
}

// The question is of the old copy of a file that the release moved. The copy the release ships is never named.
func TestFinishHoldsForAnOldCopy(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	dir := k.r.Dist.dir
	add := func(name string) string {
		t.Helper()
		put(t, dir, name, "fx\n")
		git(t, k.w, dir, "add", "-A")
		git(t, k.w, dir, "commit", "-qm", name)
		return git(t, k.w, dir, "rev-parse", "HEAD")
	}
	pair := []string{add("core/fixtures/fx/run.sh"), add("core/scripts/two.sh")}
	_, err := CloneFetch(k.w, CloneSpec{Project: k.w.Root, Upstream: dir})
	must(t, err)
	const old, ships = ".claude/fixtures/fx/run.sh", "tests/fixtures/fx/run.sh"
	k.at(k.now, pair[0])
	must(t, os.Remove(k.one))
	put(t, k.w.Root, ships, "fx\n")
	put(t, k.w.Root, old, "fx mine\n")
	k.commit()
	k.step("the apply", pullApply, 0, false, pair, nil, []string{"ASK "})
	k.answer(k.digestOf(old), "Delete it")
	k.step("the old copy stands", pullFinish, 1, false, pair, []string{"finish-deletion-owed " + old + " "}, []string{ships})
	must(t, os.Remove(filepath.Join(k.w.Root, old)))
	// A question of the pull's ledger that names the file by its place in core alone.
	later := strings.Repeat("d", 64)
	_, err = KeyLedgerAdd(k.r.Proj, KeyLedgerRow{Family: applyDropFamily, Path: "fixtures/fx/run.sh", Digest: later, State: "-", Theirs: pair[1]})
	must(t, err)
	k.answer(later, "Delete it")
	k.step("it is gone", pullFinish, 0, false, pair, nil, nil)
	if k.read(filepath.Join(k.w.Root, ships)) != "fx\n" {
		t.Error("the release's own file is gone")
	}
}

// With no apply recorded nothing shows that the update tool's files came.
func TestFinishMovesNoToolWithoutAnApply(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	k.at(k.now, k.drops)
	must(t, os.Remove(k.one))
	at := filepath.Join(k.w.Root, StampRel)
	put(t, k.w.Root, StampRel, strings.Replace(k.read(at), "skill_commit: "+k.drops, "skill_commit: "+k.b, 1))
	k.commit()
	k.step("carried", pullFinish, 0, false, []string{pullCarriedFlag, k.drops, k.drops}, []string{"pull: the update tool's own version was not moved: "}, nil)
	if got := k.read(at); !strings.Contains(got, "skill_version: 1.0.0\n") || !strings.Contains(got, "skill_commit: "+k.b+"\n") {
		t.Errorf("the tool's stamp moved: %q", got)
	}
}

// answer records an answer to a question.
func (k *newerKit) answer(digest, word string) {
	k.t.Helper()
	file := record.HistoryAnswersPath(k.w)
	must(k.t, os.MkdirAll(filepath.Dir(file), 0o755))
	put(k.t, "/", file, k.read(file)+answersEntry(answersWhen+applyAnswerHead, "- Question 1: "+digest, word))
}

// Not the release's repository's own file at the place where core's was installed: that one reaches no project.
func TestFinishHoldsForADroppedHook(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	dir := k.r.Dist.dir
	commit := func() string {
		git(t, k.w, dir, "add", "-A")
		git(t, k.w, dir, "commit", "-qm", "c")
		return git(t, k.w, dir, "rev-parse", "HEAD")
	}
	put(t, dir, "core/git-hooks/zz", "hook\n")
	put(t, dir, ".githooks/zz", "the repository's own\n")
	pair := []string{commit(), ""}
	must(t, os.Remove(filepath.Join(dir, "core/git-hooks/zz")))
	pair[1] = commit()
	_, err := CloneFetch(k.w, CloneSpec{Project: k.w.Root, Upstream: dir})
	must(t, err)
	k.at(k.now, pair[0])
	must(t, os.Remove(k.one))
	k.asked(pair, ".githooks/zz", applyDropFamily, nil)
	k.step("it stands", pullFinish, 1, false, pair, []string{"finish-deletion-owed .githooks/zz "}, nil)
}

func TestFinishHoldsForAFileNoReleaseShipped(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	k.at(k.now, k.th)
	const old = ".claude/fixtures/zz/run.sh"
	pair := []string{k.th, k.drops}
	digest := k.asked(pair, old, applyUnknownFamily, nil)
	k.step("it stands", pullFinish, 1, false, pair, []string{"finish-deletion-owed " + old + " "}, []string{"tests/fixtures"})
	k.answer(digest, "Keep it")
	k.step("it is kept after all", pullFinish, 0, false, pair, nil, nil)
	if k.read(filepath.Join(k.w.Root, old)) == "" {
		t.Error("the kept file is gone")
	}
}

// The command that a withheld finish prints keeps the flag, so the update tool's version moves with the project's.
func TestFinishPrintsTheCarriedFlag(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	k.at(k.now, k.th)
	pair := []string{k.th, k.drops}
	k.asked(pair, pullScripts+"one.sh", applyDropFamily, []string{pullCarriedFlag})
	with := append([]string{pullCarriedFlag}, pair...)
	out := k.step("held", pullFinish, 1, false, with, nil, nil)
	_, at, _ := strings.Cut(out, "with its remedy, is in ")
	at, _, _ = strings.Cut(at, "\n")
	if row := k.read(at); !strings.Contains(row, "Then run `"+NextStep(PullFinishVerb, with...)+"`") {
		t.Errorf("the row: %q", row)
	}
	must(t, os.Remove(k.one))
	k.step("as it is printed", pullFinish, 0, false, with, nil, nil)
	if got := k.read(filepath.Join(k.w.Root, StampRel)); !strings.Contains(got, "skill_commit: "+k.drops[:7]) {
		t.Errorf("the tool's stamp: %q", got)
	}
	k.step("once more", pullFinish, 0, false, []string{pullCarriedFlag, k.drops, k.drops}, nil, []string{"was not moved"})
}

// asked is a pull that keeps the project's own copy at rel, for which an earlier engine's question was then answered with Delete.
func (k *newerKit) asked(pair []string, rel, family string, flags []string) string {
	k.t.Helper()
	put(k.t, k.w.Root, rel, "mine\n")
	k.commit()
	k.step("the apply", pullApply, 0, false, append(flags, pair...), []string{"DECIDE " + family + " " + rel + " kept"}, []string{"ASK "})
	digest := k.digestOf(rel)
	k.answer(digest, "Delete it")
	return digest
}

// digestOf is what an earlier engine's question about the file at rel quoted, by the row of the pull's report.
func (k *newerKit) digestOf(rel string) string {
	k.t.Helper()
	region, ok := ReportRegionOf([]byte(k.read(filepath.Join(k.w.Root, ReportRel))))
	_, theirs, told := ReportPairOf(region)
	if !ok || !told {
		k.t.Fatalf("no region: %q", region)
	}
	asks, err := KeyRegionAsks(k.r.Dist, theirs, k.r.Proj, []byte(region))
	must(k.t, err)
	for _, a := range asks {
		if a.ask().place() == rel {
			return a.Digest
		}
	}
	k.t.Fatalf("no row of %s: %+v", rel, asks)
	return ""
}

// An apply with nothing to write leaves its mark all the same, so the finish of an empty update stamps.
func TestFinishAfterAnEmptyApply(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	dir := k.r.Dist.dir
	put(t, dir, "docs/only.md", "outside core\n")
	git(t, k.w, dir, "add", "-A")
	git(t, k.w, dir, "commit", "-qm", "outside core")
	outside := git(t, k.w, dir, "rev-parse", "HEAD")
	_, err := CloneFetch(k.w, CloneSpec{Project: k.w.Root, Upstream: dir})
	must(t, err)
	for _, c := range []struct{ name, from, to string }{
		{"no core file changes", k.drops, outside},
		{"the files are the release's already", k.th, k.drops},
	} {
		k.at(k.now, c.from)
		must(t, os.Remove(k.one))
		k.commit()
		pair := []string{c.from, c.to}
		k.step(c.name+": no apply", pullFinish, 1, true, pair, []string{"DECIDE finish-not-applied "}, nil)
		k.step(c.name+": the apply", pullApply, 0, false, pair, []string{"NEXT "}, []string{"ASK "})
		if got := git(t, k.w, k.w.Root, "status", "--porcelain", "-uall"); got != "?? "+applyMarkerRel+"\n?? "+ReportRel {
			t.Errorf("%s: the apply wrote %q", c.name, got)
		}
		k.step(c.name+": the finish", pullFinish, 0, false, pair, nil, nil)
		if got := k.read(filepath.Join(k.w.Root, StampRel)); !strings.Contains(got, "\ncommit: "+c.to[:7]) {
			t.Errorf("%s: the stamp: %q", c.name, got)
		}
		git(t, k.w, k.w.Root, "checkout", "-q", "-f", "-B", "next-"+c.from[:7]) // off the branch the update made
	}
}

// What the operator wrote, or put there, after the answer is in no commit: no command that deletes it is printed.
func TestFinishDeletesNoNewWork(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	k.at(k.now, k.th)
	pair := []string{k.th, k.drops}
	digest := k.asked(pair, pullScripts+"one.sh", applyDropFamily, nil)
	row := func(name string, deletes bool) {
		t.Helper()
		out := k.step(name, pullFinish, 1, false, pair, []string{"finish-deletion-owed "}, nil)
		if text := k.rows(out); strings.Contains(text, "`rm -- ") != deletes || strings.Contains(text, "move it out of the project") == deletes {
			t.Errorf("%s: %q", name, text)
		}
	}
	row("as it was answered", true)
	put(t, k.w.Root, pullScripts+"one.sh", "mine\nnew work\n")
	row("new work", false)
	must(t, os.Remove(k.one))
	put(t, k.w.Root, "same", git(t, k.w, k.w.Root, "show", "HEAD:"+pullScripts+"one.sh")+"\n")
	must(t, os.Symlink("../../same", k.one))
	row("a link", false)
	must(t, os.Remove(k.one))
	put(t, k.w.Root, pullScripts+"one.sh/in.txt", "x\n")
	row("a directory", false)
	must(t, os.RemoveAll(k.one))
	put(t, k.w.Root, pullScripts+"one.sh", "mine\nnew work\n")
	aside := filepath.Join(t.TempDir(), "one.sh")
	must(t, os.Rename(k.one, aside))
	stamp := k.read(filepath.Join(k.w.Root, StampRel))
	mark := k.read(filepath.Join(k.w.Root, applyMarkerRel))
	k.step("moved out", pullFinish, 0, false, pair, nil, nil)
	// The other way on, from the same state.
	put(t, k.w.Root, StampRel, stamp)
	put(t, k.w.Root, applyMarkerRel, mark)
	must(t, os.Rename(aside, k.one))
	k.answer(digest, "Keep it")
	k.step("kept", pullFinish, 0, false, pair, nil, nil)
	if got := k.read(k.one); got != "mine\nnew work\n" {
		t.Errorf("the new work: %q", got)
	}
}

// The commands that the row of unmerged settings prints are run as they stand, one after the other.
func TestApplySettingsRowIsFollowed(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	dir := k.r.Dist.dir
	commit := func(text string) string {
		put(t, dir, settingsTemplatePath, text)
		git(t, k.w, dir, "add", "-A")
		git(t, k.w, dir, "commit", "-qm", "settings")
		return git(t, k.w, dir, "rev-parse", "HEAD")
	}
	const was = `{"aiDlcModels": {"A": "1"}}` + "\n"
	pair := []string{commit(was), commit(`{"aiDlcModels": {"A": "1", "B": "2"}}` + "\n")}
	_, err := CloneFetch(k.w, CloneSpec{Project: k.w.Root, Upstream: dir})
	must(t, err)
	k.at(k.now, pair[0])
	must(t, os.Remove(k.one))
	put(t, k.w.Root, settingsPath, was)
	k.commit()
	r, out, errOut := k.run(func(w base.World) base.Result { return pullApply(w, pair, SelfupArtifacts) })
	text := k.rows(out + errOut)
	_, row, ok := strings.Cut(text, "template-json-merge")
	row, _, _ = strings.Cut(row, "\n")
	if !ok {
		t.Fatalf("no row: exit %d\n%s%s\n%s", r.Exit, out, errOut, text)
	}
	ran := 0
	for i, quoted := range strings.Split(row, "`") {
		if i%2 == 0 {
			continue
		}
		words := strings.Fields(quoted)
		r, out, errOut := k.run(func(w base.World) base.Result {
			if words[1]+" "+words[2] == PullFinishVerb {
				return pullFinish(w, words[3:], SelfupArtifacts)
			}
			return base.Call(w, words[1]+" "+words[2], words[3:]...)
		})
		if ran++; r.Exit != 0 {
			t.Fatalf("%s: exit %d\n%s%s", quoted, r.Exit, out, errOut)
		}
	}
	if got := k.read(filepath.Join(k.w.Root, settingsPath)); ran != 2 || !strings.Contains(got, `"B"`) {
		t.Errorf("%d commands, settings %q", ran, got)
	}
	want := settingsPath + "\t" + git(t, k.w, k.w.Root, "hash-object", settingsPath)
	if got := k.read(filepath.Join(k.gitDir, "ai-dlc-pull", "pull-writes")); !strings.Contains(got, want) {
		t.Errorf("the merged settings are not recorded as the pull's: %q", got)
	}
}

// rows is the newest file of rows that a step kept, whose name what it printed gives, or that stands in its run directory.
func (k *newerKit) rows(out string) string {
	k.t.Helper()
	if _, at, ok := strings.Cut(out, "with its remedy, is in "); ok {
		at, _, _ = strings.Cut(at, "\n")
		return k.read(at)
	}
	_, run, _ := strings.Cut(out, "PULL run=")
	run, _, _ = strings.Cut(run, "\n")
	return k.read(run + "/apply.out")
}

// When what the apply wrote could not be recorded, the way on it prints is one that its own mark lets through.
func TestApplyUnrecordedGoesOn(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	k.at(k.now, k.th)
	must(t, os.Remove(k.one))
	k.commit()
	pair := []string{k.th, k.drops}
	var atExit bytes.Buffer
	k.w.Stderr = &atExit // where the work at the exit writes
	r, out, errOut := k.run(func(w base.World) base.Result {
		return pullApply(w, pair, func(w base.World, gitDir, theirs string) ([]string, error) {
			if _, err := os.Stat(filepath.Join(k.w.Root, applyMarkerRel)); err == nil { // the apply has begun to write
				return nil, errors.New("not read")
			}
			return SelfupArtifacts(w, gitDir, theirs)
		})
	})
	if r.Exit != 0 {
		t.Fatalf("exit %d\n%s%s", r.Exit, out, errOut+atExit.String())
	}
	c := k.printed("at the exit", atExit.String(), []string{PullFinishVerb, k.th, k.drops}, []string{PullRecordVerb, k.th, k.drops})
	k.types("while it has not finished", c[0], 0)
}

// printed holds that a text prints these commands of the program and no other, types each as it stands, and is them.
func (k *newerKit) printed(name, text string, want ...[]string) [][]string {
	k.t.Helper()
	if faults := (typedProject{t: k.t, w: k.w}).typed(text, want...); len(faults) > 0 {
		k.t.Fatalf("%s: %s\n%s", name, strings.Join(faults, "\n"), text)
	}
	return want
}

// line holds that a text prints this shell line between backquotes, types it in the project, and is what it printed. may is what the line may
// change there, as typedProject.line names it.
func (k *newerKit) line(name, text, want string, may ...string) string {
	k.t.Helper()
	if !strings.Contains(text, "`"+want+"`") {
		k.t.Fatalf("%s: `%s` is not printed:\n%s", name, want, text)
	}
	out := typedProject{t: k.t, w: k.w}.line(want, may...)
	if out.Err != nil || out.Exit != 0 {
		k.t.Fatalf("%s: `%s`: exit %d %v\n%s", name, want, out.Exit, out.Err, out.Stderr)
	}
	return string(out.Stdout)
}

func (k *newerKit) verb(command []string) func(base.World) base.Result {
	k.t.Helper()
	verbs := base.Verbs()
	i := slices.IndexFunc(verbs, func(v base.Verb) bool { return v.Name == command[0] })
	if i < 0 {
		k.t.Fatalf("no verb %q", command[0])
	}
	return func(w base.World) base.Result { return verbs[i].Run(w, command[1:]) }
}

// types runs one printed command, given to the verb as a shell gave it to the program.
func (k *newerKit) types(name string, command []string, exit int) string {
	k.t.Helper()
	r, out, errOut := k.run(k.verb(command))
	if r.Exit != exit {
		k.t.Fatalf("%s: %q: exit %d, want %d\n%s%s", name, command, r.Exit, exit, out, errOut)
	}
	return out + errOut
}

// delivers says that the update goes on to its commit: the project has no remote to push it to.
func (k *newerKit) delivers(name string, pair []string) {
	k.t.Helper()
	if all := k.types(name, append([]string{PullDeliverVerb}, pair...), 1); !strings.Contains(all, "REFUSED deliver-no-remote rc=1") {
		k.t.Errorf("%s: the delivery: %s", name, all)
	}
}

// github gives the project a remote, and a gh that opens a pull request.
func (k *newerKit) github() (remote string) {
	k.t.Helper()
	remote = basetest.EmptyBareAtToChange(k.t, k.w, filepath.Join(k.t.TempDir(), "remote.git"), basetest.BetweenRuns)
	git(k.t, k.w, k.w.Root, "remote", "add", "origin", remote)
	k.hosted()
	return remote
}

// hosted answers gh.
func (k *newerKit) hosted() {
	run := k.w.Run
	k.w.Run = func(c base.Cmd) base.Out {
		if c.Argv[0] != "gh" {
			return run(c)
		}
		if slices.Contains(c.Argv, "create") {
			return base.Out{Stdout: []byte("https://example.invalid/pull/7\n")}
		}
		return base.Out{}
	}
}

// owedKept is a pull whose question of the project's own one.sh was answered with Delete, and applied. It says the question's digest.
var owedKept = settled(func(k *newerKit) (remote, said string) {
	k.at(k.now, k.th)
	return "", k.asked([]string{k.th, k.drops}, pullScripts+"one.sh", applyDropFamily, nil)
})

// laidKept is a project laid out as the release th, stamped at it and committed.
var laidKept = settled(func(k *newerKit) (remote, said string) {
	k.at(k.now, k.th)
	return "", ""
})

// unpushedKept is an update that was applied, finished and committed, and whose push the project's hook refused. The hook is gone.
var unpushedKept = settled(func(k *newerKit) (remote, said string) {
	put(k.t, k.w.Root, "own.md", "own\n")
	k.at(k.now, k.th)
	remote = k.github()
	k.unpushed(remote)
	return remote, ""
})

func (k *newerKit) unpushed(remote string) {
	k.t.Helper()
	k.types("the apply", []string{PullApplyVerb, k.th, k.drops}, 0)
	k.types("the finish", []string{PullFinishVerb, k.th, k.drops}, 0)
	hook := k.hook("pre-push", "exit 1")
	k.types("the push is refused", []string{PullDeliverVerb, k.th, k.drops}, 1)
	if got := git(k.t, k.w, remote, "for-each-ref", "--format=%(refname)"); got != "" {
		k.t.Fatalf("pushed: %q", got)
	}
	must(k.t, os.Remove(hook))
}

// Each command that a refusal of these verbs prints is typed as it stands, and then the verb that refused is run again.
func TestRefusalsAreFollowed(t *testing.T) { inParts(t, refusalRows) }

func refusalRows(t *testing.T, mine func() bool) {
	var k *newerKit // each row has its own
	at := func(files classifyFiles, commit string) { k.at(files, commit) }
	on := func(name, text string, want ...[]string) [][]string {
		k.t.Helper()
		return k.printed(name, text, want...)
	}
	cmd := func(words ...string) []string { return words }
	last := func(text, from string) string {
		k.t.Helper()
		i := strings.Index(text, from)
		if i < 0 {
			k.t.Fatalf("no %q in %s", from, text)
		}
		return text[i:]
	}
	start := func(name string, kit func(*testing.T) *newerKit, run func(t *testing.T)) {
		if !mine() {
			return
		}
		t.Run(name, func(t *testing.T) {
			k = kit(t)
			run(t)
		})
	}
	row := func(name string, run func(t *testing.T)) { start(name, newNewerKit, run) }
	applied := func(name string, run func(t *testing.T)) { start(name, newAppliedKit, run) }
	kept := func(name string, s *settledKept, run func(t *testing.T, remote, said string)) {
		var remote, said string
		start(name, func(t *testing.T) (k *newerKit) { k, remote, said = s.kit(t); return k }, func(t *testing.T) { run(t, remote, said) })
	}
	laid := func(name string, run func(t *testing.T)) {
		kept(name, laidKept, func(t *testing.T, _, _ string) { run(t) })
	}
	// refused types a command that is refused, and holds that it left the project as it was: the bytes and the mode of every
	// file, those of the git directory among them, so of the index, the refs, HEAD and the pull's records. may are the only
	// differences that pass: a file that was not there, by its pattern; and ".git/index", which git writes anew when it lists
	// the changes, so that with it the index is compared by its rows. The pull's lock is gone when the step ends.
	refused := func(name string, command []string, may ...string) string {
		k.t.Helper()
		byRows := slices.Contains(may, ".git/index")
		held := func() map[string]string {
			at := map[string]string{}
			if byRows {
				at["the rows of the index"] = git(k.t, k.w, k.w.Root, "ls-files", "-s", "-v")
			}
			for _, f := range kitFiles(k.t, k.w.Root) {
				at[f.path] = f.mode.String() + " " + string(f.text)
			}
			return at
		}
		was := held()
		out := k.types(name, command, 1)
		for _, file := range []string{StampRel, ".git/HEAD", ".git/index"} {
			if was[file] == "" {
				k.t.Fatalf("%s: %s is not in what is compared", name, file)
			}
		}
		for _, changed := range typedChanged(was, held()) {
			_, stood := was[changed]
			if !slices.ContainsFunc(may, func(pattern string) bool {
				matches, err := filepath.Match(pattern, changed)
				must(k.t, err)
				return matches && (!stood || changed == ".git/index")
			}) {
				k.t.Errorf("%s: the refusal changed %s", name, changed)
			}
		}
		return out
	}
	// A step that takes the pull's lock makes the records' directory where it is missing, and a directory for its run. A
	// finish keeps its rows there, and lists the changes.
	const runDir = ".git/ai-dlc-pull/run-*"
	finishMay := []string{".git/index", ".git/ai-dlc-pull", runDir, runDir + "/finish.out"}

	laid("no apply, another base", func(t *testing.T) {
		c := on("held", k.types("held", []string{PullFinishVerb, pullCarriedFlag, k.b, k.drops}, 1), cmd("pull apply", "--carried-machinery-slice", k.th, k.drops), cmd("pull finish", "--carried-machinery-slice", k.th, k.drops))
		k.types("the apply", c[0], 0)
		k.types("the finish", c[1], 0)
		k.delivers("then", []string{k.th, k.drops})
	})
	applied("a mark of another release", func(t *testing.T) {
		c := on("held", k.types("held", []string{PullFinishVerb, k.b, k.drops}, 1), cmd("pull finish", k.b, k.th), cmd("pull finish", k.b, k.drops))
		k.types("that pull", c[0], 0)
		k.delivers("that pull", c[0][1:])
		c = on("the next step", k.types("the next step", c[1], 1), cmd("pull apply", k.th, k.drops), cmd("pull finish", k.th, k.drops))
		k.types("its apply", c[0], 0)
		k.types("its finish", c[1], 0)
	})
	laid("an older release", func(t *testing.T) {
		var c [][]string
		for _, v := range []string{PullFinishVerb, PullApplyVerb, PullDryRunVerb} {
			var may []string
			if v == PullFinishVerb {
				may = finishMay
			}
			c = on(v, refused(v, []string{v, k.th, k.b}, may...), cmd("pull resolve"))
		}
		out := k.types("resolve", c[0], 0)
		if !strings.Contains(out, "RESOLVE base="+k.th+" theirs="+k.drops) {
			t.Fatal(out)
		}
		k.types("its apply", []string{PullApplyVerb, k.th, k.drops}, 0)
		k.types("its finish", []string{PullFinishVerb, k.th, k.drops}, 0)
	})
	laid("a stale base", func(t *testing.T) {
		c := on("refused", last(k.types("refused", []string{PullApplyVerb, k.b, k.drops}, 1), "is the stamp's commit"), cmd("pull apply", k.th, k.drops))
		k.types("the apply", c[0], 0)
		k.types("the finish", []string{PullFinishVerb, k.th, k.drops}, 0)
	})
	row("a mark that still stands", func(t *testing.T) {
		at(k.now, k.drops)
		must(t, os.Remove(k.one))
		k.commit()
		k.mark(t, func(m *applyMarker) { m.Base, m.Theirs = k.th, k.drops })
		c := on("arrived", k.types("arrived", []string{PullApplyVerb, k.th, k.drops}, 1), cmd("pull finish", k.th, k.drops))
		k.types("the finish", c[0], 0)
		if k.read(filepath.Join(k.w.Root, applyMarkerRel)) != "" {
			t.Error("the mark stands after it")
		}
	})
	applied("another pull in flight", func(t *testing.T) {
		c := on("refused", last(k.types("refused", []string{PullApplyVerb, k.b, k.drops}, 1), "Finish that pull first"), cmd("pull apply", k.b, k.th), cmd("pull finish", k.b, k.th))
		k.types("its apply", c[0], 0)
		k.types("its finish", c[1], 0)
		k.delivers("that pull", []string{k.b, k.th})
		c = on("again", last(k.types("again", []string{PullApplyVerb, k.b, k.drops}, 1), "is the stamp's commit"), cmd("pull apply", k.th, k.drops))
		k.types("the one it names", c[0], 0)
	})
	laid("deliver and record before the finish", func(t *testing.T) {
		k.types("the apply", []string{PullApplyVerb, k.th, k.drops}, 0)
		c := on("deliver", k.types("deliver", []string{PullDeliverVerb, k.th, k.drops}, 1), cmd("pull finish", k.th, k.drops))
		d := on("record", k.types("record", []string{PullRecordVerb, k.th, k.drops}, 1), cmd("pull finish", k.th, k.drops))
		if !slices.Equal(c[0], d[0]) {
			t.Errorf("%q and %q", c, d)
		}
		k.types("the finish", c[0], 0)
		k.types("record", []string{PullRecordVerb, k.th, k.drops}, 0)
		k.delivers("deliver", []string{k.th, k.drops})
	})
	row("what the finish wrote is not recorded", func(t *testing.T) {
		at(k.now, k.th)
		put(t, k.w.Root, ".claude/schemas/pipeline-state-paths.json", pullTestSchema) // with it a step looks for edits since the last one
		k.commit()
		pair := []string{k.th, k.drops}
		k.types("the apply", append([]string{PullApplyVerb}, pair...), 0)
		var atExit bytes.Buffer
		was := k.w.Stderr
		k.w.Stderr = &atExit
		r, out, errOut := k.run(func(w base.World) base.Result {
			return pullFinish(w, pair, func(w base.World, gitDir, theirs string) ([]string, error) {
				if _, err := os.Stat(filepath.Join(k.w.Root, applyMarkerRel)); err != nil { // the finish is over
					return nil, errors.New("not read")
				}
				return SelfupArtifacts(w, gitDir, theirs)
			})
		})
		k.w.Stderr = was
		if r.Exit != 0 {
			t.Fatal(out, errOut)
		}
		c := on("the message", atExit.String(), cmd("pull finish", k.th, k.drops), cmd("pull record", k.th, k.drops))
		const wrote = ".claude/skills/ai-dlc/steps/plain.md"
		put(t, k.w.Root, wrote, "as the finish left it\n")
		if early := k.types("too early", append([]string{PullDeliverVerb}, pair...), 1); !strings.Contains(early, "REFUSED deliver-pull-writes-moved rc=1") {
			t.Error(early)
		}
		k.types("the record", on("the record", k.types("which files", c[1], 1), cmd("pull record", k.th, k.drops, "--", wrote))[0], 0)
		k.delivers("then", pair)
	})

	// The operator's own copy of a dropped file: as committed, edited, staged, and in no commit.
	const rel = pullScripts + "one.sh"
	states := []struct {
		name    string
		deletes bool
		lay     func()
	}{
		{"as committed", true, func() {}},
		{"edited", false, func() { put(t, k.w.Root, rel, "new work\n") }},
		{"staged", false, func() { put(t, k.w.Root, rel, "new work\n"); git(t, k.w, k.w.Root, "add", "--", rel) }},
		{"staged, and put back on disk", true, func() {
			put(t, k.w.Root, rel, "new work\n")
			git(t, k.w, k.w.Root, "add", "--", rel)
			put(t, k.w.Root, rel, "mine\n")
		}},
		{"out of the index", true, func() { git(t, k.w, k.w.Root, "rm", "-q", "--cached", "--", rel) }},
	}
	for _, s := range states {
		for _, way := range []string{"goes", "stays"} {
			if way == "stays" && s.deletes {
				continue
			}
			kept("a deletion owed, "+s.name+", "+way, owedKept, func(t *testing.T, _, digest string) {
				pair := []string{k.th, k.drops}
				s.lay()
				text := last(k.rows(k.types("held", append([]string{PullFinishVerb}, pair...), 1)), "finish-deletion-owed")
				if strings.Contains(text, "`rm -- "+rel+"`") != s.deletes {
					t.Fatal(text)
				}
				disk := k.read(k.one)
				switch {
				case way == "stays":
					k.answer(digest, "Keep it")
				case s.deletes:
					k.line("held", text, "rm -- "+pullScripts+"one.sh", pullScripts+"one.sh")
				default:
					must(t, os.Remove(k.one)) // moved out of the project, as told
				}
				k.types("again", on("held", text, cmd("pull finish", k.th, k.drops))[0], 0)
				if way == "stays" && k.read(k.one) != disk {
					t.Error("the kept file changed")
				}
				k.delivers("then", pair)
			})
		}
	}

	kept("a deletion whose file had a version staged", owedKept, func(t *testing.T, _, _ string) {
		pair := []string{k.th, k.drops}
		states[3].lay()
		must(t, os.Remove(k.one))
		k.types("the finish", append([]string{PullFinishVerb}, pair...), 0)
		k.github()
		out := k.types("the delivery", append([]string{PullDeliverVerb}, pair...), 0)
		_, id, _ := strings.Cut(last(out, "NOTE deliver-staged-replaced "+rel), "`git show ")
		id, _, _ = strings.Cut(id, "`")
		if got := k.line("the delivery", out, "git show "+id); got != "new work\n" {
			t.Errorf("the staged version: %q", got)
		}
	})
	kept("committed and not pushed, apply and dry run", unpushedKept, func(t *testing.T, remote, _ string) {
		pair := []string{k.th, k.drops}
		var c [][]string
		for _, verb := range []string{PullApplyVerb, PullDryRunVerb} {
			c = on(verb, refused(verb, append([]string{verb}, pair...)), cmd("pull deliver", k.th, k.drops))
		}
		k.types("the delivery", c[0], 0)
		if got := git(t, k.w, remote, "for-each-ref", "--format=%(refname)"); !strings.HasPrefix(got, "refs/heads/"+pullBranchPrefix) {
			t.Errorf("not pushed: %q", got)
		}
	})
	for _, world := range []string{"", ", own edits", ", own edits, .claude ignored"} {
		again := func(t *testing.T, remote, _ string) {
			pair := []string{k.th, k.drops}
			branch, commit := git(t, k.w, k.w.Root, "rev-parse", "--abbrev-ref", "HEAD"), git(t, k.w, k.w.Root, "rev-parse", "HEAD")
			git(t, k.w, k.w.Root, "checkout", "-q", "main")
			if world != "" {
				put(t, k.w.Root, "own.md", "own, edited\n")
				put(t, k.w.Root, typedOdd, "new\n")
			}
			out := last(k.types("again", append([]string{PullApplyVerb}, pair...), 0), "NOTE pull-delivered-retry ")
			for _, says := range []string{"is committed already", "check that branch out", " there. After it,"} {
				if !strings.Contains(out, says) {
					t.Errorf("not said: %q in %s", says, out)
				}
			}
			note, _, _ := strings.Cut(out, "\n") // the note alone: a NEXT line after it has a command of its own
			k.printed("the note", note, append([]string{PullDeliverVerb}, pair...))
			k.line("again", out, "git stash push -u", typedAll+"git stash push -u") // all of the project's changes, as the note says
			k.line("again", out, "rm -f -- "+applyMarkerRel, applyMarkerRel)
			git(t, k.w, k.w.Root, "checkout", "-q", branch)
			k.types("the delivery", append([]string{PullDeliverVerb}, pair...), 0)
			if got := git(t, k.w, remote, "for-each-ref", "--format=%(refname) %(objectname)"); got != "refs/heads/"+branch+" "+commit {
				t.Errorf("the remote holds %q", got)
			}
			if world == "" {
				return
			}
			k.typedFor("again", out, "git --literal-pathspecs restore --source='stash@{0}' ", "own.md", "own.md")
			k.typedFor("again", out, "git --literal-pathspecs restore --source='stash@{0}^3' ", typedOdd, typedOdd)
			if got := k.typedFor("again", out, "git show 'stash@{0}:", "own.md"); got != "own, edited\n" {
				t.Errorf("the stash shows %q", got)
			}
			if own, odd := k.read(filepath.Join(k.w.Root, "own.md")), k.read(filepath.Join(k.w.Root, typedOdd)); own != "own, edited\n" || odd != "new\n" {
				t.Errorf("after it own.md holds %q, the new file %q", own, odd)
			}
			if got := git(t, k.w, k.w.Root, "status", "--porcelain", "-uall", "--", ".claude", "scripts"); got != "" {
				t.Errorf("files of the apply came back: %s", got)
			}
		}
		name := "committed and not pushed, applied again from main" + world
		if !strings.HasSuffix(world, "ignored") {
			kept(name, unpushedKept, again)
			continue
		}
		row(name, func(t *testing.T) {
			put(t, k.w.Root, "own.md", "own\n")
			at(k.now, k.th)
			put(t, k.w.Root, ".gitignore", ".claude/**\n")
			k.commit()
			remote := k.github()
			k.unpushed(remote)
			again(t, remote, "")
		})
	}
	for _, staged := range []bool{false, true} {
		applied(fmt.Sprintf("an edit after the apply, on another branch, staged %v", staged), func(t *testing.T) {
			git(t, k.w, k.w.Root, "checkout", "-q", "-b", "elsewhere")
			wrote := k.read(k.one)
			put(t, k.w.Root, rel, wrote+"mine\n")
			if staged {
				git(t, k.w, k.w.Root, "add", "--", rel)
			}
			out := k.types("refused", []string{PullApplyVerb, k.b, k.th}, 1)
			c := on("refused", last(out, "Then run"), cmd("pull apply", k.b, k.th), cmd("pull finish", k.b, k.th))
			put(t, k.w.Root, rel, wrote) // as told: the edit is undone by hand
			if id := git(t, k.w, k.w.Root, "hash-object", "--no-filters", rel); !strings.Contains(out, rel+" recorded "+id+" now ") {
				t.Fatalf("%s: %s", id, out)
			}
			k.types("the apply again", c[0], 0)
			k.types("the finish", c[1], 0)
		})
	}

	for _, s := range []string{"committed", "staged", "in no commit"} {
		row("settings to merge, "+s, func(t *testing.T) {
			dir := k.r.Dist.dir
			commit := func(text string) string {
				put(t, dir, settingsTemplatePath, text)
				git(t, k.w, dir, "add", "-A")
				git(t, k.w, dir, "commit", "-q", "--allow-empty", "-m", "settings")
				return git(t, k.w, dir, "rev-parse", "HEAD")
			}
			const was = `{"aiDlcModels": {"A": "1"}}` + "\n"
			pair := []string{commit(was), commit(`{"aiDlcModels": {"A": "1", "B": "2"}}` + "\n")}
			_, err := CloneFetch(k.w, CloneSpec{Project: k.w.Root, Upstream: dir})
			must(t, err)
			at(k.now, pair[0])
			must(t, os.Remove(k.one))
			k.commit()
			put(t, k.w.Root, settingsPath, was)
			switch s {
			case "committed":
				k.commit()
			case "staged":
				git(t, k.w, k.w.Root, "add", "--", settingsPath)
			}
			k.types("the apply", append([]string{PullApplyVerb}, pair...), 0)
			// The finish that comes too early prints the same two commands.
			c := on("held", last(k.rows(k.types("too early", append([]string{PullFinishVerb}, pair...), 1)), "finish-template-json-unmerged"), cmd("settings merge", "--base", pair[0], "--theirs", pair[1]), cmd("pull finish", pair[0], pair[1]))
			k.types("the merge", c[0], 0)
			k.types("the finish", c[1], 0)
			if !strings.Contains(k.read(filepath.Join(k.w.Root, settingsPath)), `"B"`) {
				t.Error("not merged")
			}
			if s == "committed" {
				k.delivers("then", pair)
				return
			}
			// The operator's own settings were in no commit: the delivery asks for them by name.
			d := on("the delivery", k.types("the delivery", append([]string{PullDeliverVerb}, pair...), 1), cmd("pull deliver", "--whole", ".claude/settings.json", pair[0], pair[1]))
			if all := k.types("with them", d[0], 1); !strings.Contains(all, "REFUSED deliver-no-remote rc=1") {
				t.Error(all)
			}
		})
	}
}

const oldPlace = ".claude/fixtures/zz/run.sh"

// Of a file that the release moved, the old copy holds the work that a deletion would lose. An earlier engine's update was answered
// with Delete: the row says to move the file out, and the delivery holds until it is away.
func TestAnswerOfAnEarlierEngineIsFollowed(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	dir := k.r.Dist.dir
	add := func(name string) string {
		put(t, dir, name, "fx\n")
		git(t, k.w, dir, "add", "-A")
		git(t, k.w, dir, "commit", "-qm", name)
		return git(t, k.w, dir, "rev-parse", "HEAD")
	}
	pair := []string{add("core/fixtures/fx/run.sh"), add("core/scripts/two.sh")}
	_, err := CloneFetch(k.w, CloneSpec{Project: k.w.Root, Upstream: dir})
	must(t, err)
	k.at(k.now, pair[0])
	const old = ".claude/fixtures/fx/run.sh"
	must(t, os.Remove(k.one))
	put(t, k.w.Root, "tests/fixtures/fx/run.sh", "fx\n")
	put(t, k.w.Root, old, "fx mine\n")
	k.commit()
	finish := append([]string{PullFinishVerb}, pair...)
	k.types("the apply", append([]string{PullApplyVerb}, pair...), 0)
	digest := k.digestOf(old)
	k.answer(digest, "Delete it")
	put(t, k.w.Root, old, "fx mine\nnew work\n")
	text := k.rows(k.types("it holds work", finish, 1))
	if !strings.Contains(text, "\tfinish-deletion-owed\t"+old+"\t") || strings.Contains(text, "`rm ") || strings.Contains(text, "finish-classify-unmerged") {
		t.Error(text)
	}
	aside := filepath.Join(t.TempDir(), "aside")
	must(t, os.Rename(filepath.Join(k.w.Root, old), aside))
	k.types("moved out", k.printed("the row", text, append([]string{"pull finish"}, pair...))[0], 0)
	must(t, os.Rename(aside, filepath.Join(k.w.Root, old)))
	all := k.types("moved back after the finish", append([]string{PullDeliverVerb}, pair...), 1)
	if !strings.Contains(all, "NOTE deliver-not-whole "+old+" the operator answered that this file goes") {
		t.Error(all)
	}
	_, all, _ = strings.Cut(all, "REFUSED deliver-not-whole ")
	k.printed("moved back after the finish", all, append([]string{"pull deliver"}, pair...))
	k.answer(digest, "Keep it")
	k.types("kept", []string{PullFinishVerb, pair[1], pair[1]}, 0)
	if k.read(filepath.Join(k.w.Root, old)) != "fx mine\nnew work\n" {
		t.Error("the work is gone")
	}
}

// A list that pull.sh began names a file by its place in core of today. An answer there is about the file at that place and names
// no other for deletion, also when the project has a file at the place of an older layout.
func TestAListOfTheShellNamesNoOtherFile(t *testing.T) {
	basetest.Beside(t)
	const now, old = "tests/fixtures/zz/run.sh", ".claude/fixtures/zz/run.sh"
	digest := strings.Repeat("e", 64)
	for _, state := range []string{"committed", "on disk alone", "not there"} {
		k := newNewerKit(t)
		k.at(k.now, k.drops)
		must(t, os.Remove(k.one))
		put(t, k.w.Root, old, "another\n")
		if state == "committed" {
			put(t, k.w.Root, now, "mine\n")
		}
		k.commit()
		blob := "MISSING"
		switch state {
		case "committed":
			blob = git(t, k.w, k.w.Root, "rev-parse", "HEAD:"+now)
		case "on disk alone":
			put(t, k.w.Root, now, "mine\n")
		}
		_, err := KeyLedgerAdd(k.r.Proj, KeyLedgerRow{Family: applyDropFamily, Path: "fixtures/zz/run.sh", Digest: digest, State: blob, Theirs: k.drops})
		must(t, err)
		finish := []string{PullFinishVerb, k.drops, k.drops}
		k.answer(digest, "Delete it")
		if state != "not there" {
			text := k.rows(k.types(state+": it stands", finish, 1))
			if !strings.Contains(text, "\tfinish-deletion-owed\t"+now+"\t") || strings.Contains(text, old) {
				t.Errorf("%s: %s", state, text)
			}
			must(t, os.Remove(filepath.Join(k.w.Root, now)))
			k.commit()
		}
		k.types(state+": it is gone", finish, 0)
		if k.read(filepath.Join(k.w.Root, old)) != "another\n" {
			t.Errorf("%s: the other file changed", state)
		}
	}
}
