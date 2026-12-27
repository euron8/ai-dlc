package gate

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/shard"
)

// transitionWide is code enough for a partition of more than one part.
func transitionWide() (files []string) {
	for i := range 12 {
		files = append(files, fmt.Sprintf("src/p%d/a b.go", i), "package p\n"+strings.Repeat("\nvar _ = 1\n", 120))
	}
	return files
}

// transitionRows is a plan's partition rows as its file holds them.
func transitionRows(t *testing.T, path string) (rows string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range strings.SplitAfter(string(data), "\n") {
		if strings.Contains(l, "\t") {
			rows += l
		}
	}
	return rows
}

// Must-not 24, 26: the plan of a first pass, its rows byte for byte the ones the partition recorded, and the
// gate-state files left alone.
func TestTransitionOneFirst(t *testing.T) {
	b := newTransitionBed(t)
	open := record.CheckpointDir(b.w) + "/OPEN"
	b.put(open, "planning-20300101T000000Z\n")
	p := b.pass(b.args("1", "1")...)
	if !strings.HasPrefix(p.Route, "serial SERIAL: ") || p.Manifest != "none" || len(p.Map) > 0 {
		t.Errorf("a small change: route %q, manifest %q, map %v", p.Route, p.Manifest, p.Map)
	}
	sha := b.commit(transitionWide()...)
	p = b.pass(b.args("1", "1")...)
	dir := b.tree + "/" + transitionReviewDir("7") + "/shards/1-1-code-review-" + sha[:12]
	if p.Route != "partitioned" || p.Manifest != record.PartDiffManifestPath(dir) || len(p.Map) < 2 || p.Gate != "1" || p.Sha != sha || p.Worktree != b.tree || p.Nonce != "" || p.LeadRows != "" {
		t.Errorf("a wide change: %+v", p)
	}
	if want := []record.GatePlanLine{{Key: "base", Value: b.base}, {Key: "story-file", Value: transitionStory}}; p.Inputs[0] != want[0] || p.Inputs[1] != want[1] {
		t.Errorf("inputs %v", p.Inputs)
	}
	manifest, err := os.ReadFile(p.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	if rows := transitionRows(t, b.path("1-1-g1-p1")); rows == "" || strings.ReplaceAll("\n"+strings.TrimSuffix(rows, "\n"), "\n", "\npart\t")+"\n" != transitionParts(string(manifest)) {
		t.Errorf("rows\n%s\nmanifest\n%s", rows, manifest)
	}
	if data, _ := os.ReadFile(p.All("captures")[0]); string(data) != "" {
		t.Errorf("captures %q", data)
	}
	if got, _ := os.ReadFile(open); string(got) != "planning-20300101T000000Z\n" {
		t.Errorf("OPEN is %q", got)
	}
}

func TestTransitionOneRefuses(t *testing.T) {
	b := newTransitionBed(t)
	b.stops("no commit past the base", 1, []string{"REFUSED commit-presence", "remedy: "}, "1-1", "1", "--pass", "1", "-C", b.tree, "--base", b.sha, "--sprint", "7", "--story-file", transitionStory)
	b.stops("a base that is none", 2, []string{"COULD NOT RUN commit-presence"}, "1-1", "1", "--pass", "1", "-C", b.tree, "--base", "nowhere", "--sprint", "7", "--story-file", transitionStory)
	b.stops("no such worktree", 2, []string{"is not a directory"}, "1-1", "1", "--pass", "1", "-C", b.tree+"x", "--base", b.base, "--sprint", "7", "--story-file", transitionStory)
	b.stops("a directory inside one", 2, []string{"not the top"}, "1-1", "1", "--pass", "1", "-C", b.tree+"/src", "--base", b.base, "--sprint", "7", "--story-file", transitionStory)
	b.stops("no prior review", 1, []string{"REFUSED prior-review", "no pass 1 file"}, b.args("1", "2")...)
	b.review("1-1-code-review", "HEAD", "APPROVED", "")
	b.stops("a prior review of no sha", 1, []string{"REFUSED prior-review", "not a hex"}, b.args("1", "2")...)
	b.put(b.tree+"/"+transitionReviewDir("7")+"/1-1-code-review-p2.md/x", "")
	b.stops("a prior review that is no file", 2, []string{"COULD NOT RUN prior-review"}, b.args("1", "3")...)
	b.commit(transitionStory, strings.Replace(transitionStatus, "review", "dev", 1)+transitionDone)
	b.stops("a story not handed off", 1, []string{"REFUSED handoff-evidence"}, b.args("1", "1")...)

	fs := b.w.FS
	b.w.FS = transitionFS{FS: fs, write: transitionNo(".plan")}
	b.commit(transitionStory, transitionStatus+transitionDone+"\n")
	b.stops("a plan that cannot be written", 2, []string{"the plan cannot be written"}, b.args("1", "1")...)
}

// Git that answers one question with an error of its own.
func (b *transitionBed) gitFails(word string) (mend func()) {
	run := b.w.Run
	b.w.Run = func(c base.Cmd) base.Out {
		if strings.Contains(strings.Join(c.Argv, " "), word) {
			return base.Out{Exit: 128, Stderr: []byte("fatal: seeded\n")}
		}
		return run(c)
	}
	return func() { b.w.Run = run }
}

// Must-not 23, 27: a re-review, and after a gate-3 rework the gate that is skipped only when no code changed.
func TestTransitionOneAgain(t *testing.T) {
	b := newTransitionBed(t)
	first := b.commit(transitionWide()...)
	b.pass(b.args("1", "1")...)
	finding := "### Important\n#### One\nClass: EVIDENCE\n"
	prior := b.review("1-1-code-review", first, "APPROVED", finding)
	record1 := b.commit(transitionReviewDir("7")+"/x.md", "x\n")
	p := b.pass(b.args("1", "2")...)
	if !strings.HasPrefix(p.Route, "record-only ") || p.Manifest != "none" || len(p.Map) > 0 || len(p.All("carried")) != 1 || p.All("prior")[0] != prior {
		t.Errorf("records alone: %+v", p)
	}
	b.review("1-1-code-review", first, "NEEDS_REWORK", finding)
	b.commit("src/a.go", "package a\n\nvar A = 2\n", "src/p1/a b.go", "package p\n"+strings.Repeat("\nvar _ = 2\n", 120))
	p = b.pass(b.args("1", "2")...)
	if p.Gate != "1" || !strings.HasPrefix(p.Route, "serial ") || len(p.All("carried")) != 1 {
		t.Errorf("code: %+v", p)
	}

	// Gate 3 judged a commit past the first review.
	ran := b.three("1-1-g3-p1", record1, transitionNonce)
	again := func(name, verdict string, skipped bool, log string) record.GatePlan {
		t.Helper()
		b.review("1-1-code-review", first, verdict, finding)
		p := b.pass(b.args("1", "2")...)
		if (p.Gate == "skip") != skipped || skipped && len(p.Map) > 0 {
			t.Errorf("%s: %+v", name, p)
		}
		if log != "" {
			transitionHas(t, name, p.All("gate-log"), log)
		}
		return p
	}
	again("the rework changes code", "APPROVED", false, "Rule A at gate 1: ")
	git(t, b.w, b.tree, "reset", "-q", "--hard", record1)
	again("the very commit gate 3 judged", "APPROVED", false, "judged the frozen sha")
	b.commit(transitionReviewDir("7")+"/y.md", "y\n")
	p = again("records alone since", "APPROVED", true, "")
	next := Command(TransitionVerb) + " 1-1 2 --pass <next QA pass> -C " + b.tree + " --base " + b.base + " --sprint 7 --story-file " + transitionStory
	if !strings.HasPrefix(p.Route, "skip ") || p.All("next")[0] != next || p.All("rule-a-base")[0] != "gate1 "+first+" "+prior {
		t.Errorf("skipped: %+v", p)
	}
	// The gate skipped wrote no review, so the next pass takes the one before it.
	if q := b.pass(b.args("1", "3")...); q.Gate != "skip" || q.All("prior")[0] != prior {
		t.Errorf("past a skipped pass: %+v", q)
	}
	again("a review that does not approve", "NEEDS_REWORK", false, "not read as APPROVED")
	again("a review of no verdict", "", false, "not read as APPROVED")
	b.three("1-1-g3-p1", b.base, transitionNonce)
	again("a gate 3 before the review", "APPROVED", false, "no gate-3 rework")
	b.three("1-1-g3-p1", strings.Repeat("1", 40), transitionNonce)
	again("a gate 3 of no commit here", "APPROVED", false, "no gate-3 rework")
	os.Remove(ran)
	b.three("1-1-g3-p3", record1, transitionLater)
	os.Rename(b.path("1-1-g3-p3"), b.path("1-1-g3-p3")+"."+transitionLater)
	again("a gate 3 put aside", "APPROVED", true, "")
	os.Rename(b.path("1-1-g3-p3")+"."+transitionLater, b.path("1-1-g3-p3")+"."+transitionNonce)
	b.stops("an aside of another nonce", 2, []string{"another nonce"}, b.args("1", "2")...)
	os.Remove(b.path("1-1-g3-p3") + "." + transitionNonce)
	b.three("1-1-g3-p1", record1, transitionNonce)
	mend := b.gitFails("--is-ancestor " + first + " " + record1)
	b.stops("git that cannot say", 2, []string{"no yes or no"}, b.args("1", "2")...)
	mend()
	b.review("1-1-code-review", strings.Repeat("2", 40), "APPROVED", finding)
	b.stops("a review of no commit here", 1, []string{"names no commit"}, b.args("1", "2")...)
	b.put(b.path("1-1-g3-p1"), "sha: cut")
	b.stops("a damaged gate-3 plan", 2, []string{"cut short"}, b.args("1", "2")...)
	fs := b.w.FS
	b.w.FS = transitionFS{FS: fs, list: func(p string) error {
		if p == record.MergePlanDir(b.w, "7") {
			return os.ErrPermission
		}
		return nil
	}}
	b.stops("plans that cannot be listed", 2, []string{"COULD NOT RUN rule-a", "permission denied"}, b.args("1", "2")...)
}

// transitionParts is a manifest's own rows, after a line end.
func transitionParts(manifest string) string {
	out := "\n"
	for _, l := range strings.SplitAfter(manifest, "\n") {
		if strings.HasPrefix(l, "part\t") {
			out += l
		}
	}
	return out
}

// A map that is refused is tried again on a wider range, and the last answer is the plan's.
func TestTransitionOneMaps(t *testing.T) {
	b := newTransitionBed(t)
	first := b.sha
	prior := b.review("1-1-code-review", first, "NEEDS_REWORK", "### Important\n#### One\nClass: CODE\nFiles: src/a.go\n")
	b.commit("src/a.go", "package a\n\nvar A = 2\n")
	var asked []shard.PartDiffOptions
	var answers []shard.PartDiffAnswer
	was := transitionMap
	basetest.Alone(t)
	t.Cleanup(func() { transitionMap = was })
	transitionMap = func(_ base.World, o shard.PartDiffOptions) shard.PartDiffAnswer {
		asked = append(asked, o)
		return answers[len(asked)-1]
	}
	no := shard.PartDiffAnswer{Refused: "no\nway", Exit: 1}
	cannot := shard.PartDiffAnswer{Refused: "no git", Exit: 2}
	yes := shard.PartDiffAnswer{Rows: []record.PartDiffRow{{Ordinal: "01", Groups: "g", Files: []string{"x"}}}}
	serial := shard.PartDiffAnswer{Serial: "small"}
	for name, c := range map[string]struct {
		answers []shard.PartDiffAnswer
		route   string
		narrow  int
		logs    int // maps refused, on record
	}{
		"narrowed":              {[]shard.PartDiffAnswer{yes}, "narrowed", 2, 0},
		"narrowed, serial":      {[]shard.PartDiffAnswer{serial}, "serial SERIAL: small", 2, 0},
		"from the prior review": {[]shard.PartDiffAnswer{no, yes}, "partitioned", 0, 1},
		"from the base":         {[]shard.PartDiffAnswer{no, cannot, yes}, "partitioned", 0, 2},
		"refused":               {[]shard.PartDiffAnswer{no, no, no}, "refused no way", 0, 3},
		"could not run":         {[]shard.PartDiffAnswer{no, no, cannot}, "", 0, 0},
	} {
		asked, answers = nil, c.answers
		if c.route == "" {
			b.stops(name, 2, []string{"COULD NOT RUN partition", "no git"}, b.args("1", "2")...)
			continue
		}
		p := b.pass(b.args("1", "2")...)
		logs := 0
		for _, l := range p.All("gate-log") {
			if strings.Contains(l, "no way") || strings.Contains(l, "no git") {
				logs++
			}
		}
		if p.Route != c.route || len(p.All("narrow")) != c.narrow || logs != c.logs || len(asked) != len(c.answers) || len(p.All("carried")) != 1 {
			t.Errorf("%s: %d maps, %+v", name, len(asked), p)
		}
		for i, o := range asked {
			want := []shard.PartDiffOptions{{Base: first, NarrowFrom: prior}, {Base: first}, {Base: b.base}}[i]
			if o.Base != want.Base || o.NarrowFrom != want.NarrowFrom {
				t.Errorf("%s: map %d from %s by %q", name, i, o.Base, o.NarrowFrom)
			}
		}
	}
}

// The list of cited captures leaves files out of a partition; one that cannot be made leaves out none.
func TestTransitionCaptures(t *testing.T) {
	b := newTransitionBed(t)
	was, mapped := transitionCaptures, transitionMap
	basetest.Alone(t)
	t.Cleanup(func() { transitionCaptures, transitionMap = was, mapped })
	var asked shard.PartDiffOptions
	transitionMap = func(_ base.World, o shard.PartDiffOptions) shard.PartDiffAnswer {
		asked = o
		return shard.PartDiffAnswer{Serial: "small"}
	}
	says := func(res base.Result) {
		transitionCaptures = func(w base.World, _ []string) base.Result {
			_, _ = w.Stderr.Write([]byte("why\n"))
			return res
		}
	}
	list := strings.TrimSuffix(b.path("1-1-g1-p1"), ".plan") + ".captures"
	says(base.Result{Values: map[string]string{"captures": "ev/a b.txt\nev/c.txt"}})
	p := b.pass(b.args("1", "1")...)
	if data, _ := os.ReadFile(list); string(data) != "ev/a b.txt\nev/c.txt\n" || asked.Captures != list || !asked.CapturesSet || p.All("captures")[0] != list {
		t.Errorf("a list: %q, %+v", data, asked)
	}
	says(base.Result{Exit: 2})
	p = b.pass(b.args("1", "1")...)
	if _, err := os.Lstat(list); !os.IsNotExist(err) || asked.CapturesSet || asked.Captures != "" || len(p.All("captures")) > 0 {
		t.Errorf("no list: %v, %+v", err, asked)
	}
	transitionHas(t, "no list", p.All("gate-log"), "partitioned without the list: why")
	says(base.Result{Exit: 1})
	b.stops("a citation refused", 1, []string{"REFUSED list-captures", "why"}, b.args("1", "1")...)
	transitionCaptures = func(base.World, []string) base.Result { panic("seeded") }
	b.stops("a rule that panics", 2, []string{"COULD NOT RUN list-captures", "seeded"}, b.args("1", "1")...)
}

// A re-review holds the hand-over to its rule once more after the partition was written.
func TestTransitionOneEvidenceAgain(t *testing.T) {
	b := newTransitionBed(t)
	b.review("1-1-code-review", b.sha, "NEEDS_REWORK", "### Important\n#### One\nClass: CODE\nFiles: src/a.go\n")
	b.commit("src/a.go", "package a\n\nvar A = 2\n")
	broken, run := false, b.w.Run
	b.w.Run = func(c base.Cmd) base.Out {
		if broken {
			return base.Out{Exit: 128}
		}
		return run(c)
	}
	was := transitionMap
	basetest.Alone(t)
	t.Cleanup(func() { transitionMap = was })
	transitionMap = func(base.World, shard.PartDiffOptions) shard.PartDiffAnswer {
		broken = true
		return shard.PartDiffAnswer{Serial: "small"}
	}
	b.stops("evidence that cannot be read any more", 2, []string{"COULD NOT RUN handoff-evidence"}, b.args("1", "2")...)
}
