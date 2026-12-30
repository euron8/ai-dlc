package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// takes runs an update to its delivery with no answer on record and no timed decision, and wants no step to ask or to wait. It gives what the apply said. between is what the session does after the apply.
func (k *newerKit) takes(pair []string, between func()) (applied string) {
	k.t.Helper()
	applied = k.asksNothing(PullApplyVerb, pair)
	if between != nil {
		between()
	}
	k.takesOn(pair)
	return applied
}

// takesOn is the rest of such an update once it is applied.
func (k *newerKit) takesOn(pair []string) {
	k.t.Helper()
	k.asksNothing(PullFinishVerb, pair)
	k.asksNothing(PullDeliverVerb, pair)
}

func (k *newerKit) asksNothing(verb string, pair []string) string {
	k.t.Helper()
	out := k.types(verb, append([]string{verb}, pair...), 0)
	if strings.Contains(out, "ASK ") || strings.Contains(out, "PENDING ") || strings.Contains(out, "asked") {
		k.t.Errorf("%s: it asks:\n%s", verb, out)
	}
	return out
}

// takenApplied is a project that had changed one.sh, which the release changes too, with the update applied, and its remote.
var takenApplied = settled(func(k *newerKit) (remote, said string) {
	k.at(k.from, k.b)
	put(k.t, k.w.Root, pullScripts+"one.sh", "one mine\n")
	k.commit()
	remote = k.github()
	k.asksNothing(PullApplyVerb, []string{k.b, k.th})
	return remote, ""
})

// takenMerged is a project whose override was merged with the release, which left a conflict in it, and its remote. It says the ids of the
// pair, the short one of theirs, and the override as it was before.
var takenMerged = settled(func(k *newerKit) (remote, said string) {
	k.overridden("steps/a.md#One", "\n## One\n\nalpha\nbeta\ngamma\ndelta, ours\n")
	remote = k.github()
	before := k.read(filepath.Join(k.w.Root, typedOverride))
	if out := k.types("the merge", []string{PullMergeVerb, k.b, k.th, typedOverride}, 1); !strings.Contains(out, "DECIDE conflict-hunk "+typedOverride+" pending\n") || strings.Contains(out, "ASK ") {
		k.t.Error(out)
	}
	return remote, k.b + " " + k.th + " " + k.short(k.th) + " " + before
})

// takenMergedKit is a case's own copy of it.
func takenMergedKit(t *testing.T) (k *newerKit, short, before string) {
	t.Helper()
	k, _, said := takenMerged.kit(t)
	ids := strings.SplitN(said, " ", 4)
	k.b, k.th = ids[0], ids[1]
	return k, ids[2], ids[3]
}

// decided is the one row of a kind in the pull's decisions, about the file at rel.
func (k *newerKit) decided(kind, rel string) ApplyDecision {
	k.t.Helper()
	var found []ApplyDecision
	text := k.read(filepath.Join(k.w.Root, KeyDecisionsRel))
	for _, l := range strings.Split(text, "\n") {
		if d, ok := ApplyDecisionParse(l); ok && d.Kind == kind && strings.Contains(d.Path, rel) {
			found = append(found, d)
		}
	}
	if len(found) != 1 {
		k.t.Fatalf("%d row(s) of %s about %s:\n%s", len(found), kind, rel, text)
	}
	return found[0]
}

// committed is the file in the update's own commit.
func (k *newerKit) committed(rel string) string {
	k.t.Helper()
	return git(k.t, k.w, k.w.Root, "show", "HEAD:"+rel)
}

// Where an update has a recommended option it takes that one and goes on. Its row says what was taken, and the command in it shows
// or takes the other side.
func TestRecommendedIsTaken(t *testing.T) {
	const one = pullScripts + "one.sh"
	const odd = ".claude/fixtures/zz/tab\tx.sh"
	t.Run("kept files that are committed", func(t *testing.T) {
		basetest.Beside(t)
		k := newNewerKit(t)
		k.at(k.now, k.th)
		files := []struct{ kind, at string }{{applyDropFamily, one}, {applyUnknownFamily, oldPlace}, {applyUnknownFamily, odd}}
		for _, c := range files {
			put(t, k.w.Root, c.at, "mine\n")
		}
		k.commit()
		k.github()
		k.takes([]string{k.th, k.drops}, nil)
		for _, c := range files {
			d := k.decided(c.kind, base.ShownName(c.at))
			if d.Verdict != applyKeptWord || k.committed(c.at) != "mine" {
				t.Errorf("%+v, and the commit holds %q", d, k.committed(c.at))
			}
			if base.ShownName(c.at) == c.at {
				k.line("the row", d.Evidence, lineOf(t, d.Evidence, "rm -- "), c.at)
			}
		}
	})

	t.Run("a kept file with an edit of the operator's own", func(t *testing.T) {
		basetest.Beside(t)
		k := newNewerKit(t)
		k.t = t
		k.at(k.now, k.th)
		put(t, k.w.Root, one, "mine\n")
		k.commit()
		put(t, k.w.Root, one, "mine\nnot committed\n")
		k.github()
		k.takes([]string{k.th, k.drops}, nil)
		if d := k.decided(applyDropFamily, one); strings.Contains(d.Evidence, "`rm ") {
			t.Errorf("the row removes work that no commit holds: %+v", d)
		}
		if k.committed(one) != "mine" || k.read(k.one) != "mine\nnot committed\n" {
			t.Errorf("the commit holds %q, the file %q", k.committed(one), k.read(k.one))
		}
	})

	// No commit holds the kept files, and the operator has a new file of their own where core's name of one has its place today.
	t.Run("kept files that were never committed", func(t *testing.T) {
		basetest.Beside(t)
		k := newNewerKit(t)
		k.at(k.now, k.th)
		git(t, k.w, k.w.Root, "rm", "-q", "--cached", "--", one)
		must(t, os.Remove(k.one))
		git(t, k.w, k.w.Root, "commit", "-q", "-m", "without it")
		const own = "tests/fixtures/zz/run.sh"
		files := []struct{ kind, at, core string }{{applyDropFamily, one, "core/scripts/one.sh"}, {applyUnknownFamily, oldPlace, "core/fixtures/zz/run.sh"}, {applyUnknownFamily, odd, ""}}
		holds := map[string]string{own: "my own\n"}
		for _, c := range files {
			holds[c.at] = "mine\n"
		}
		for at, text := range holds {
			put(t, k.w.Root, at, text)
		}
		k.github()
		said := k.takes([]string{k.th, k.drops}, func() {
			report := k.read(filepath.Join(k.w.Root, ReportRel)) // an earlier engine had the session write blocks about such a file
			for _, c := range files {
				if c.core != "" { // no FILE line can hold the odd name
					report += "\nFILE: " + c.core + "\n  - id: b1\n    bucket: conflict\n  - id: b2\n    confirmation_kind: judgment\n    action: keep-ours\n    note: x\n"
				}
			}
			put(t, k.w.Root, ReportRel, report)
		})
		if strings.Contains(said, "WORK classify") {
			t.Error("the apply hands out a file that stays:", said)
		}
		if text := k.read(filepath.Join(k.w.Root, KeyDecisionsRel)); strings.Contains(text, pullBlockSay) {
			t.Error("a file that stays has a row of a block:", text)
		}
		for _, c := range files {
			if !strings.Contains(said, "DECIDE "+c.kind+" "+base.ShownName(c.at)) {
				t.Errorf("the apply does not say that %s stays: %s", base.ShownName(c.at), said)
			}
			if d := k.decided(c.kind, base.ShownName(c.at)); d.Verdict != applyKeptWord || !strings.Contains(d.Evidence, "could lose work") {
				t.Errorf("%+v", d)
			}
		}
		for at, want := range holds {
			if got := k.read(filepath.Join(k.w.Root, at)); got != want {
				t.Errorf("%s holds %q", at, got)
			}
			if got := git(t, k.w, k.w.Root, "ls-tree", "--name-only", "HEAD", "--", at); got != "" {
				t.Errorf("the update's commit took %s", at)
			}
		}
	})

	// The operator gives up a kept file that they had an edit in: the update takes the removal.
	for _, at := range []string{one, ".claude/fixtures/zz/tab\tx.sh"} {
		t.Run("a kept file that is then removed, "+base.ShownName(at), func(t *testing.T) {
			basetest.Beside(t)
			k := newNewerKit(t)
			k.t = t
			k.at(k.now, k.th)
			put(t, k.w.Root, at, "mine\n")
			k.commit()
			put(t, k.w.Root, at, "mine\nnot committed\n")
			k.github()
			pair := []string{k.th, k.drops}
			k.types("the apply", append([]string{PullApplyVerb}, pair...), 0)
			must(t, os.Remove(filepath.Join(k.w.Root, at)))
			k.types("the finish", append([]string{PullFinishVerb}, pair...), 0)
			if base.ShownName(at) != at { // the refusal says what to do
				if text := k.types("with the odd name", append([]string{PullDeliverVerb}, pair...), 2); !strings.Contains(text, "commit its removal by itself") {
					t.Error(text)
				}
				git(t, k.w, k.w.Root, "commit", "-q", "-m", "without it", "--", at)
			}
			k.types("the delivery", append([]string{PullDeliverVerb}, pair...), 0)
			if got := git(t, k.w, k.w.Root, "ls-tree", "--name-only", "HEAD", "--", at); got != "" {
				t.Error("the commit still holds it")
			}
		})
	}

	for _, c := range []struct{ field, kind, action, text string }{
		{"bucket: conflict", keyClassifyConflict, "keep-ours", "one mine\n"},
		{"bucket: conflict", keyClassifyConflict, "take-theirs", "one 2\n"},
		{"confirmation_kind: blend", keyBlend, "blend", "one 2 and mine\n"},
	} {
		t.Run(c.kind+", "+c.action, func(t *testing.T) {
			basetest.Beside(t)
			k, _, _ := takenApplied.kit(t)
			report := filepath.Join(k.w.Root, ReportRel)
			head := k.read(report) + "\nFILE: core/scripts/one.sh\n  - id: b1\n    "
			block := head + c.field + "\n    note: the reason\n"
			put(t, k.w.Root, ReportRel, head+"confirmation_kind: blend\n    action: ask\n") // it is written anew below
			text := k.types("no side is named", []string{PullFinishVerb, k.b, k.th}, 1)
			if !strings.Contains(text, "REFUSED finish-side-unnamed rc=1\n") || !strings.Contains(text, "the block b1 of core/scripts/one.sh") {
				t.Error(text)
			}
			k.printed("no side is named", text, []string{"pull finish", k.b, k.th}) // the next step types it
			put(t, k.w.Root, ReportRel, block+"    action: "+c.action+"\n")
			if c.action != "keep-ours" {
				put(t, k.w.Root, one, c.text)
			} else {
				// A file that is to stay as it was is taken off the marker's list, as the skill says.
				at := filepath.Join(k.w.Root, KeyApplyingRel)
				mark, before, _ := strings.Cut(k.read(at), "\nclassify: ")
				_, after, _ := strings.Cut(before, "\n")
				put(t, k.w.Root, KeyApplyingRel, strings.Replace(mark, "classify-hashes: 1", "classify-hashes: 0", 1)+"\n"+after)
			}
			k.takesOn([]string{k.b, k.th})
			if text := k.read(filepath.Join(k.w.Root, KeyDecisionsRel)); strings.Contains(text, "an earlier engine") {
				t.Error("this engine wrote the only blocks:", text)
			}
			d := k.decided(c.kind, one)
			if at := strings.Index(d.Evidence, ". Why: "); at < 0 || at > pullCellMax {
				t.Errorf("the pull request cuts a command: %s", d.Evidence)
			}
			if d.Decider != "model" || d.Verdict != c.action || !strings.Contains(d.Evidence, "the reason") || k.committed(one)+"\n" != c.text {
				t.Errorf("%+v, and the commit holds %q", d, k.committed(one))
			}
			if got := k.line("the project's side", d.Evidence, lineOf(t, d.Evidence, "git show ")); got != "one mine\n" {
				t.Errorf("the project's side: %q", got)
			}
			if got := k.line("the release's side", d.Evidence, lineOf(t, d.Evidence, "git --git-dir")); got != "one 2\n" {
				t.Errorf("the release's side: %q", got)
			}
			// Another finish, once the update is committed, keeps the row and its command.
			k.types("another finish", []string{PullFinishVerb, k.b, k.th}, 1)
			again := k.decided(c.kind, one)
			if got := k.line("the project's side, again", again.Evidence, lineOf(t, again.Evidence, "git show ")); got != "one mine\n" {
				t.Errorf("the project's side after another finish: %q", got)
			}
		})
	}

	for side, line := range map[string]string{"ours": "delta, ours\n", "theirs": "delta, now more\n", "blend": "delta, ours and more\n"} {
		t.Run(keyConflictHunk+", "+side, func(t *testing.T) {
			basetest.Beside(t)
			k, short, before := takenMergedKit(t)
			at := filepath.Join(k.w.Root, typedOverride)
			marked := k.read(at)
			put(t, k.w.Root, typedOverride, strings.Replace(before, "delta, ours\n", line, 1))
			k.types("the stamp", k.stamps(short, "readopt"), 0)
			k.takes([]string{k.b, k.th}, nil)
			d := k.decided(keyConflictHunk, typedOverride)
			if d.Verdict != side || !strings.Contains(k.committed(typedOverride)+"\n", line) {
				t.Errorf("%+v, and the commit holds %q", d, k.committed(typedOverride))
			}
			shows := strings.SplitAfter(d.Evidence, "Both sides: ")
			if len(shows) != 2 {
				t.Fatalf("%+v", d)
			}
			both, was, _ := strings.Cut(shows[1], ". The override before")
			if got := k.line("both sides", both, lineOf(t, both, "git show ")); got != marked {
				t.Errorf("both sides: %q, want %q", got, marked)
			}
			if got := k.line("the override before", was, lineOf(t, was, "git show ")); got != before {
				t.Errorf("the override before: %q, want %q", got, before)
			}
		})
	}

	t.Run("a conflict that git tidied away", func(t *testing.T) {
		basetest.Beside(t)
		k, short, before := takenMergedKit(t)
		put(t, k.w.Root, typedOverride, before)
		k.types("the stamp", k.stamps(short, "readopt"), 0)
		git(t, k.w, k.w.Root, "gc", "-q", "--prune=now")
		k.takes([]string{k.b, k.th}, nil)
		if d := k.decided(keyConflictHunk, typedOverride); d.Verdict != "settled" || strings.Contains(d.Evidence, "Both sides") {
			t.Errorf("%+v", d)
		}
	})

	// The steps are those of the skill, at REFUSED deliver-dirty-overlap.
	t.Run("an edit of the operator's own, on the same lines", func(t *testing.T) {
		basetest.Beside(t)
		k := newNewerKit(t)
		k.t = t
		k.at(k.from, k.b)
		put(t, k.w.Root, one, "one mine\n")
		k.commit()
		put(t, k.w.Root, one, "one mine\nown\n")
		k.github()
		pair := []string{k.b, k.th}
		deliver := append([]string{PullDeliverVerb}, pair...)
		k.types("the apply", append([]string{PullApplyVerb}, pair...), 0)
		put(t, k.w.Root, one, "one 2 mine\nown\n")
		k.types("the finish", append([]string{PullFinishVerb}, pair...), 0)
		if text := k.types("with the edit", deliver, 1); !strings.Contains(text, "NOTE deliver-dirty-overlap "+one+" ") {
			t.Fatal(text)
		}
		put(t, k.w.Root, one, "one 2 mine\n")
		k.types("recorded", append(append([]string{PullRecordVerb}, pair...), "--", one), 0)
		k.types("the delivery", append([]string{PullDeliverVerb, "--whole", one}, pair...), 0)
		if got := k.committed(one); got != "one 2 mine" {
			t.Errorf("the commit holds %q", got)
		}
	})

	t.Run("a report with a finding that the first one did not show", func(t *testing.T) {
		basetest.Beside(t)
		k := newNewerKit(t)
		k.t = t
		k.at(k.now, k.th)
		k.github()
		pair := []string{k.th, k.drops}
		const plain = ".claude/skills/ai-dlc/steps/plain.md"
		was := k.read(filepath.Join(k.w.Root, plain))
		put(t, k.w.Root, plain, "drifted\n")
		if said := k.types("the first report, and a HARD row", append([]string{PullApplyVerb}, pair...), 1); !strings.Contains(said, "PENDING apply hard\n") {
			t.Fatal(said)
		}
		put(t, k.w.Root, plain, was)
		put(t, k.w.Root, oldPlace, "mine\n")
		k.commit()
		k.takes(pair, nil)
		if text := k.read(filepath.Join(k.w.Root, KeyDecisionsRel)); !strings.Contains(text, "\nunseen-row\tORPHANED-UNKNOWN") {
			t.Error("no row says that the report changed:", text)
		}
		k.decided(applyUnknownFamily, oldPlace)
	})

	// An engine before this one asked, wrote what it asked into the pull's list, and got no answer.
	t.Run("the questions of an earlier engine", func(t *testing.T) {
		basetest.Beside(t)
		k := newNewerKit(t)
		k.t = t
		k.at(k.now, k.th)
		put(t, k.w.Root, one, "mine\n")
		put(t, k.w.Root, "o.md", "settled\n")
		k.commit()
		k.github()
		for i, r := range []KeyLedgerRow{{Family: keyConflictHunk, Path: "o.md", State: "markers"}, {Family: keyClassifyConflict, Path: "o.md", State: "MISSING"},
			{Family: keyBlend, Path: "o.md", State: "MISSING"}, {Family: applyDropFamily, Path: "scripts/one.sh", State: "MISSING"}} {
			r.Digest, r.Theirs = strings.Repeat(string(rune('a'+i)), 64), k.drops
			_, err := KeyLedgerAdd(k.r.Proj, r)
			must(t, err)
		}
		// The list goes on being this release's where the decisions are.
		put(t, k.gitDir, "ai-dlc-pull/decisions-theirs", k.drops+"\n")
		k.takes([]string{k.th, k.drops}, nil)
		for kind, rel := range map[string]string{keyConflictHunk: "o.md", keyClassifyConflict: "o.md", keyBlend: "o.md", applyDropFamily: one} {
			d := k.decided(kind, rel)
			if kind == keyBlend {
				if got := k.line("the file before", d.Evidence, lineOf(t, d.Evidence, "git show ")); got != "settled\n" {
					t.Errorf("the file before: %q", got)
				}
			}
		}
	})
}
