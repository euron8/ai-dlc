package update

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// pullStopFS fails the first write of a file whose name ends so, as a program that is stopped there leaves it.
type pullStopFS struct {
	base.FS
	at   string
	done *bool
}

func (f pullStopFS) WriteFile(at string, data []byte, mode uint32) error {
	if strings.HasSuffix(at, f.at) && !*f.done {
		*f.done = true
		return errors.New("stopped")
	}
	return f.FS.WriteFile(at, data, mode)
}

// carriedBoth is an override that conflicts with the release, and carriedClean one that merges.
const (
	carriedShadows = "steps/a.md#One"
	carriedBoth    = "\n## One\n\nalpha\nbeta\ngamma\ndelta, ours\n"
	carriedClean   = "\n## One\n\nalpha, ours\nbeta\ngamma\ndelta\n"
	carriedOwn     = "own.md"
)

// overrideMerged merges the override and stamps it. One of carriedBoth is settled with line first; a clean merge has no line.
func (k *newerKit) overrideMerged(theirs, line string) {
	k.t.Helper()
	exit := 0
	if line != "" {
		exit = 1
	}
	k.types("the merge", []string{PullMergeVerb, k.b, theirs, typedOverride}, exit)
	if line != "" {
		put(k.t, k.w.Root, typedOverride, applyMergeHead(ClassifyRefs{Base: k.b}, carriedShadows)+"\n## One\n\nalpha\nbeta\ngamma\n"+line+"\n")
	}
	k.types("the stamp", k.stamps(theirs, "readopt"), 0)
}

// carriedLaid lays the project of a case, and gives the id of a release newer than theirs.
func (k *newerKit) carriedLaid(body string) (newer string) {
	k.t.Helper()
	k.overridden(carriedShadows, body)
	put(k.t, k.w.Root, carriedOwn, "own\n")
	put(k.t, k.w.Root, applyOverridesRel+"README.md", "# `overrides/`\n\nWhat this directory is for.\n")
	k.commit()
	dist := k.r.Dist.dir
	put(k.t, dist, "VERSION", "9.0.0\n")
	git(k.t, k.w, dist, "commit", "-qam", "a newer release")
	_, err := CloneFetch(k.w, CloneSpec{Project: k.w.Root, Upstream: dist})
	must(k.t, err)
	return git(k.t, k.w, dist, "rev-parse", "HEAD")
}

// carriedKept is a project taken as far as the cases of one opening go together. It says the ids of its three releases.
func carriedKept(body, line string, held, applied bool) *settledKept {
	return settled(func(k *newerKit) (remote, said string) {
		newer := k.carriedLaid(body)
		if held {
			k.types("the apply is held", []string{PullApplyVerb, k.b, k.th}, 1)
		}
		k.overrideMerged(k.th, line)
		if applied {
			k.types("the apply", []string{PullApplyVerb, k.b, k.th}, 0)
		}
		return "", k.b + " " + k.th + " " + newer
	})
}

// deliveredKept is a project whose update, with a merge of the override, was finished, committed and delivered. It says the ids of its
// two releases, and the stamp that it had before.
func deliveredKept(body, line string) *settledKept {
	return settled(func(k *newerKit) (remote, said string) {
		k.overridden(carriedShadows, body)
		stamp := k.read(filepath.Join(k.w.Root, StampRel))
		k.overrideMerged(k.th, line)
		k.types("the apply", []string{PullApplyVerb, k.b, k.th}, 0)
		k.types("the finish", []string{PullFinishVerb, k.b, k.th}, 0)
		k.commit()
		put(k.t, k.gitDir, "ai-dlc-pull/pull-writes.delivered", k.th+"\n")
		return "", k.b + " " + k.th + " " + stamp
	})
}

const carriedLine = "delta, ours and more"

var (
	carriedOpen = settled(func(k *newerKit) (remote, said string) { // the override is not merged yet
		newer := k.carriedLaid(carriedClean)
		return "", k.b + " " + k.th + " " + newer
	})
	carriedMerged     = carriedKept(carriedClean, "", false, false)
	carriedHeld       = carriedKept(carriedClean, "", true, false)
	carriedApplied    = carriedKept(carriedClean, "", false, true)
	carriedSettled    = carriedKept(carriedBoth, carriedLine, false, false)
	carriedSetApplied = carriedKept(carriedBoth, carriedLine, false, true)
	deliveredMerged   = deliveredKept(carriedClean, "")
	deliveredSettled  = deliveredKept(carriedBoth, carriedLine)
)

// carriedKit is a case's own copy of a kept project, and what is said of it after the ids of its pair.
func carriedKit(t *testing.T, from *settledKept) (k *newerKit, more string) {
	t.Helper()
	k, _, said := from.kit(t)
	ids := strings.SplitN(said, " ", 3)
	k.b, k.th = ids[0], ids[1]
	return k, ids[2]
}

// Each merge of an override that the finished update carries has its row, whoever committed it, and a merge that was put back has none.
// The merge writes a clean merge's row, the apply drops it or lets it stay, and the finish changes it by pullDecisionsCarried alone: a row
// that is there after the apply is held to that, where another case runs the finish on the same outcome. An override that was edited since, or that is not read as one, has its finish. A conflict's row is the finish's own.
func TestOverrideRowsAreOfWhatIsCarried(t *testing.T) {
	const hunk, drift, other = "conflict-hunk", "override-drift", applyOverridesRel + "renamed.md"
	type steps struct {
		k                     *newerKit
		a, b                  string
		back, commits, stands func()
		ends, carried         func(theirs string) // carried: the apply was run, and in place of the finish what it asks
	}
	type opened = func(t *testing.T) (k *newerKit, newer string)
	from := func(kept *settledKept) opened {
		return func(t *testing.T) (*newerKit, string) { return carriedKit(t, kept) }
	}
	laid := func(body string) opened {
		return func(t *testing.T) (*newerKit, string) {
			k := newNewerKit(t)
			return k, k.carriedLaid(body)
		}
	}
	// twice renames a settled override, and gives it its last name after a finish that is withheld.
	twice := func(s steps, last string) {
		const between = applyOverridesRel + "between.md"
		core := filepath.Join(s.k.w.Root, ".claude/skills/ai-dlc/steps/both.md")
		text := s.k.read(core)
		git(s.k.t, s.k.w, s.k.w.Root, "mv", "--", typedOverride, between)
		must(s.k.t, os.Remove(core))
		s.k.types("the finish is withheld", []string{PullFinishVerb, s.k.b, s.a}, 1)
		must(s.k.t, os.WriteFile(core, []byte(text), 0o644))
		git(s.k.t, s.k.w, s.k.w.Root, "mv", "--", between, last)
		s.k.types("the finish", []string{PullFinishVerb, s.k.b, s.a}, 0)
	}
	for _, x := range []struct {
		name  string
		opens opened
		rows  string
		do    func(s steps)
	}{
		{"merged, put back, stamped", from(carriedMerged), "", func(s steps) { s.back(); s.stands(); s.ends(s.a) }},
		{"the apply held, merged, put back, stamped", from(carriedHeld), "", func(s steps) { s.back(); s.stands(); s.ends(s.a) }},
		{"settled, put back, stamped, which reads as settled with the own side", from(carriedSettled), hunk, func(s steps) { s.back(); s.stands(); s.ends(s.a) }},
		{"merged and committed before the first apply", from(carriedMerged), drift, func(s steps) { s.commits(); s.ends(s.a) }},
		{"merged and committed, then a newer release", from(carriedMerged), drift, func(s steps) { s.commits(); s.ends(s.b) }},
		{"settled and committed, then a newer release", from(carriedSettled), hunk, func(s steps) { s.commits(); s.ends(s.b) }},
		{"the apply held, merged and committed with work of the project's, then a newer release", from(carriedHeld), drift, func(s steps) {
			put(s.k.t, s.k.w.Root, carriedOwn, "own, more\n")
			s.k.commit()
			s.k.types("the apply", []string{PullApplyVerb, s.k.b, s.b}, 0)
			s.carried(s.b)
		}},
		{"settled, committed, merged again for the same release", from(carriedSettled), hunk, func(s steps) {
			s.commits()
			s.k.types("the merge again", []string{PullMergeVerb, s.k.b, s.a, typedOverride}, 0)
			s.ends(s.a)
		}},
		{"merged, stamped, renamed", from(carriedMerged), drift, func(s steps) {
			git(s.k.t, s.k.w, s.k.w.Root, "mv", "--", typedOverride, other)
			s.ends(s.a)
		}},
		{"merged, committed, renamed", from(carriedHeld), drift, func(s steps) {
			s.commits()
			git(s.k.t, s.k.w, s.k.w.Root, "mv", "--", typedOverride, other)
			s.k.commit()
			s.k.types("the apply", []string{PullApplyVerb, s.k.b, s.a}, 0)
			s.carried(s.a)
		}},
		{"settled, renamed", from(carriedSettled), hunk, func(s steps) {
			git(s.k.t, s.k.w, s.k.w.Root, "mv", "--", typedOverride, other)
			s.ends(s.a)
		}},
		{"settled, renamed to one of two that hold it", from(carriedSettled), hunk, func(s steps) {
			git(s.k.t, s.k.w, s.k.w.Root, "mv", "--", typedOverride, other)
			put(s.k.t, s.k.w.Root, applyOverridesRel+"second.md", s.k.read(filepath.Join(s.k.w.Root, other)))
			s.ends(s.a)
			if said := s.k.read(filepath.Join(s.k.w.Root, KeyDecisionsRel)); !strings.Contains(said, "\tgone\t") || strings.Contains(said, "\tretired\t") {
				s.k.t.Errorf("an override that was not retired: %s", said)
			}
		}},
		{"settled, beside one for other text of core with the same lines, renamed", from(carriedSettled), hunk, func(s steps) {
			git(s.k.t, s.k.w, s.k.w.Root, "mv", "--", typedOverride, other)
			put(s.k.t, s.k.w.Root, applyOverridesRel+"second.md", strings.Replace(s.k.read(filepath.Join(s.k.w.Root, other)), "steps/a.md#One", "steps/a.md#Two", 1))
			s.ends(s.a)
		}},
		{"settled, retired", from(carriedSettled), hunk, func(s steps) {
			s.k.types("the way out", s.k.stamps(s.a, "retire"), 0)
			s.ends(s.a)
			if said := s.k.read(filepath.Join(s.k.w.Root, KeyDecisionsRel)); !strings.Contains(said, "\tretired\t") {
				s.k.t.Errorf("an override that was retired: %s", said)
			}
		}},
		{"merged, applied, put back, stamped", from(carriedApplied), "", func(s steps) {
			s.back()
			s.stands()
			s.k.types("the finish", []string{PullFinishVerb, s.k.b, s.a}, 0)
		}},
		{"a merge that had nothing to change", laid(carriedClean[:len(carriedClean)-1] + ", now more\n"), drift, func(s steps) { s.k.overrideMerged(s.a, ""); s.ends(s.a) }},
		{"the apply held, merged and committed, in a history that is cut short", from(carriedHeld), drift, func(s steps) {
			s.commits()
			put(s.k.t, s.k.w.Root, ".git/shallow", git(s.k.t, s.k.w, s.k.w.Root, "rev-parse", "HEAD")+"\n")
			s.ends(s.a)
		}},
		{"merged and retired, beside another that is merged", from(carriedOpen), drift, func(s steps) {
			put(s.k.t, s.k.w.Root, other, s.k.read(filepath.Join(s.k.w.Root, typedOverride)))
			s.k.commit()
			s.k.overrideMerged(s.a, "")
			s.k.types("the other merge", []string{PullMergeVerb, s.k.b, s.a, other}, 0)
			s.k.types("its stamp", []string{ApplyReadoptStampVerb, "--theirs", s.a, other, "readopt"}, 0)
			s.k.types("the way out", s.k.stamps(s.a, "retire"), 0)
			s.k.types("the apply", []string{PullApplyVerb, s.k.b, s.a}, 0)
			s.carried(s.a)
		}},
		{"merged twice before the stamp, then put back after the apply", from(carriedOpen), "", func(s steps) {
			s.k.types("the first merge", []string{PullMergeVerb, s.k.b, s.a, typedOverride}, 0)
			s.k.overrideMerged(s.a, "")
			s.k.types("the apply", []string{PullApplyVerb, s.k.b, s.a}, 0)
			s.back()
			s.stands()
			s.carried(s.a)
		}},
		{"merged, finished, committed, and the stamp's other lines changed", from(carriedMerged), drift, func(s steps) {
			s.ends(s.a)
			s.k.commit()
			at := filepath.Join(s.k.w.Root, StampRel)
			put(s.k.t, s.k.w.Root, StampRel, strings.Replace(s.k.read(at), "skill_version: ", "skill_version: 0", 1))
			s.k.commit()
			s.k.types("the finish again is withheld, its base being unverified", []string{PullFinishVerb, s.k.b, s.a}, 1)
		}},
		{"merged for one update, taken back after it, merged again for the next", from(carriedMerged), drift, func(s steps) {
			s.ends(s.a)
			s.k.commit()
			put(s.k.t, s.k.gitDir, "ai-dlc-pull/pull-writes.delivered", s.a+"\n")
			git(s.k.t, s.k.w, s.k.w.Root, "checkout", "HEAD~1", "--", typedOverride)
			s.k.commit()
			s.k.types("the next merge", []string{PullMergeVerb, s.a, s.b, typedOverride}, 0)
			s.k.types("its stamp", s.k.stamps(s.b, "readopt"), 0)
			s.k.types("the next apply", []string{PullApplyVerb, s.a, s.b}, 0)
			s.k.types("the next finish", []string{PullFinishVerb, s.a, s.b}, 0)
		}},
		{"merged, applied, renamed and edited on the merged line", from(carriedApplied), drift, func(s steps) {
			put(s.k.t, s.k.w.Root, other, strings.Replace(s.k.read(filepath.Join(s.k.w.Root, typedOverride)), "delta, now more", "delta, mine", 1))
			must(s.k.t, os.Remove(filepath.Join(s.k.w.Root, typedOverride)))
			s.k.types("the finish", []string{PullFinishVerb, s.k.b, s.a}, 0)
		}},
		{"merged, applied, away while a finish is withheld", from(carriedApplied), drift, func(s steps) {
			at, core := filepath.Join(s.k.w.Root, typedOverride), filepath.Join(s.k.w.Root, ".claude/skills/ai-dlc/steps/both.md")
			own, text := s.k.read(at), s.k.read(core)
			must(s.k.t, errors.Join(os.Remove(at), os.Remove(core)))
			s.k.types("the finish is withheld", []string{PullFinishVerb, s.k.b, s.a}, 1)
			must(s.k.t, errors.Join(os.WriteFile(at, []byte(own), 0o644), os.WriteFile(core, []byte(text), 0o644)))
			s.k.types("the finish", []string{PullFinishVerb, s.k.b, s.a}, 0)
		}},
		{"merged, applied, moved to a file that is not read as an override", from(carriedApplied), drift, func(s steps) {
			at := filepath.Join(s.k.w.Root, typedOverride)
			put(s.k.t, s.k.w.Root, other, strings.TrimPrefix(s.k.read(at), "---\n"))
			must(s.k.t, os.Remove(at))
			s.k.types("the finish", []string{PullFinishVerb, s.k.b, s.a}, 0)
		}},
		{"settled, applied, renamed, a finish withheld, its first name again", from(carriedSetApplied), hunk, func(s steps) { twice(s, typedOverride) }},
		{"settled, applied, renamed, a finish withheld, renamed again, renamed", from(carriedSetApplied), hunk, func(s steps) { twice(s, other) }},
		{"merged, applied, retired", from(carriedApplied), "", func(s steps) {
			s.k.types("the way out", s.k.stamps(s.a, "retire"), 0)
			s.carried(s.a)
		}},
	} {
		t.Run(x.name, func(t *testing.T) {
			basetest.Beside(t)
			k, b := x.opens(t)
			first := k.b
			s := steps{k: k, a: k.th, b: b}
			s.back = func() { git(t, k.w, k.w.Root, "checkout", "--", typedOverride) }
			s.stands = func() { k.types("the stamp", k.stamps(s.a, "reaffirm", "--note", "it stands"), 0) }
			s.commits = func() { git(t, k.w, k.w.Root, "commit", "-qm", "mine", "--", typedOverride) }
			s.ends = func(theirs string) {
				k.types("the apply", []string{PullApplyVerb, first, theirs}, 0)
				k.types("the finish", []string{PullFinishVerb, first, theirs}, 0)
			}
			s.carried = func(theirs string) {
				if !strings.Contains(k.overrideRows(), "override-drift") {
					t.Fatal("no row is there for the finish to judge")
				}
				must(t, pullDecisionsCarried(k.r.Proj, theirs))
			}
			x.do(s)
			if said := k.read(filepath.Join(k.w.Root, KeyDecisionsRel)); strings.HasSuffix(x.name, "renamed") && (!strings.Contains(said, other) || strings.Contains(said, typedOverride) || strings.Contains(said, "is gone")) {
				t.Errorf("the row does not name the override as it is called now:\n%s", said)
			}
			if got := k.overrideRows(); got != x.rows {
				t.Errorf("the rows about the override are %q, not %q\n%s", got, x.rows, k.read(filepath.Join(k.w.Root, KeyDecisionsRel)))
			}
		})
	}
}

// An update that is delivered and then applied again starts its decisions anew: also when that apply is stopped on the way, and
// with a row of what was merged for it since the delivery.
func TestOverrideRowsOfAnUpdateAppliedAgain(t *testing.T) {
	const both, clean = carriedBoth, carriedClean
	for _, x := range []struct {
		name, body, stop, rows string
		merged                 bool // for the second one too, and committed by hand
	}{
		{"a conflict", both, "", "", false},
		{"a clean merge", clean, "", "", false},
		{"a conflict, stopped at its ledger", both, "ai-dlc-pull/" + keyLedger, "", false},
		{"a clean merge, stopped at its decisions", clean, KeyDecisionsRel, "", false},
		{"a clean merge, merged again and committed", clean, "", "override-drift", true},
		{"a conflict, settled again and committed", both, "", "conflict-hunk", true},
	} {
		t.Run(x.name, func(t *testing.T) {
			basetest.Beside(t)
			kept, line := deliveredMerged, ""
			if x.body == both {
				kept, line = deliveredSettled, carriedLine
			}
			k, stamp := carriedKit(t, kept)
			a := k.th
			git(t, k.w, k.w.Root, "checkout", "-q", "-b", "next")
			put(t, k.w.Root, typedOverride, applyMergeHead(ClassifyRefs{Base: k.b}, carriedShadows)+x.body)
			put(t, k.w.Root, StampRel, stamp)
			if x.merged {
				k.commit()
				k.overrideMerged(a, line)
			} else {
				k.types("the stamp", k.stamps(a, "reaffirm", "--note", "it stands"), 0)
			}
			k.commit()
			if x.stop != "" {
				done, fs := false, k.w.FS
				k.w.FS = pullStopFS{fs, x.stop, &done}
				k.types("the apply is stopped", []string{PullApplyVerb, k.b, a}, 2)
				k.w.FS = fs
				if !done {
					t.Fatal("it was not stopped there")
				}
			}
			if !x.merged {
				defer func() {
					if left := k.read(filepath.Join(k.gitDir, "ai-dlc-pull", pullMergeRecord)); left != "" {
						t.Errorf("the delivered update's merges are still noted: %q", left)
					}
				}()
			}
			k.types("the second apply", []string{PullApplyVerb, k.b, a}, 0)
			k.types("the second finish", []string{PullFinishVerb, k.b, a}, 0)
			if got := k.overrideRows(); got != x.rows {
				t.Errorf("the rows about the override are %q, not %q", got, x.rows)
			}
		})
	}
}

// A merge for a release that was delivered already begins its decisions anew: they are not those of the update that was delivered.
func TestOverrideRowsAfterADelivery(t *testing.T) {
	const second = applyOverridesRel + "second.md"
	for _, x := range []struct {
		name, branch string
		want         []string
		exit         int
	}{
		{"on another branch", "next", []string{second}, 0},
		{"on the update's own branch", "", []string{typedOverride, second}, 0},
		{"on another branch, the merge is refused", "next", []string{typedOverride}, 1},
		{"on another branch, the record is damaged", "next", []string{second}, 0},
	} {
		t.Run(x.name, func(t *testing.T) {
			basetest.Beside(t)
			k, _ := carriedKit(t, deliveredMerged)
			a, was := k.th, applyMergeHead(ClassifyRefs{Base: k.b}, carriedShadows)+carriedClean
			pair := []string{k.b, a}
			if x.branch != "" {
				git(t, k.w, k.w.Root, "checkout", "-q", "-b", x.branch)
			}
			if x.exit != 0 {
				was = strings.Replace(was, "steps/a.md#One", "steps/a.md#Nowhere", 1)
			}
			put(t, k.w.Root, second, was)
			k.commit()
			if strings.HasSuffix(x.name, "damaged") {
				put(t, k.gitDir, "ai-dlc-pull/"+pullMergeRecord, "cut")
			}
			k.types("the second merge", append([]string{PullMergeVerb}, append(pair, second)...), x.exit)
			if x.exit == 0 {
				k.types("its stamp", []string{ApplyReadoptStampVerb, "--theirs", a, second, "readopt"}, 0)
			}
			var got []string
			for _, l := range strings.Split(k.read(filepath.Join(k.w.Root, KeyDecisionsRel)), "\n") {
				if d, ok := ApplyDecisionParse(l); ok && d.Kind == "override-drift" {
					got = append(got, applyUnshown(d.Path))
				}
			}
			if strings.Join(got, "|") != strings.Join(x.want, "|") {
				t.Errorf("the rows are about %q, not %q", got, x.want)
			}
		})
	}
}
