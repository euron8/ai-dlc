package gate

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
	"ai-dlc/internal/shard"
)

// What gates 1 and 2 ask of the rules and of the records of earlier passes.

// transitionSaid is what a rule said, for a refusal to quote: at most twenty lines, and how many more there were.
func transitionSaid(r ruleRun) string {
	const most = 20
	var out []string
	for _, l := range r.Lines {
		if trimBlanks(l) != "" {
			out = append(out, l)
		}
	}
	if len(out) == 0 {
		return "it said nothing"
	}
	if n := len(out) - most; n > 0 {
		out = append(out[:most], fmt.Sprintf("(%d more line(s))", n))
	}
	return strings.Join(out, "\n")
}

// transitionExit is a rule's exit; a rule that panicked, or that answered with a skip nobody declared, gave no
// answer.
func transitionExit(r ruleRun) int {
	if r.Panic != "" || r.Result.Status != "" {
		return 2
	}
	return r.Result.Exit
}

func transitionFirst(r ruleRun) string { _, text := r.says(); return oneLine(text) }

// handoff runs one rule on what the developer handed over. Its notes that something was not judged, and its
// warnings, go into the plan.
func (t *transitionRun) handoff(check, verb string, rule ruleFunc, args ...string) {
	r := runRule(t.w, rule, append([]string{"-C", t.tree}, args...))
	if exit := transitionExit(r); exit == 1 {
		t.refuse(check, "send the dev these lines as they are; once the dev has handed off again, "+t.again(),
			"%s refused:\n%s", verb, transitionSaid(r))
	} else if exit != 0 {
		t.cannotRun(check, "mend what it names, then "+t.again(), "%s gave no answer:\n%s", verb, transitionSaid(r))
	}
	for _, l := range linesOf(r.Result.Values["notes"]) {
		if strings.HasPrefix(l, "SKIP") || strings.HasPrefix(l, "SMOKE NO-SURFACE") {
			t.log("%s", l)
		}
	}
	for _, l := range linesOf(r.Result.Values["warnings"]) {
		t.log("WARN %s", l)
	}
}

// transitionCaptures lists the captures a story cites.
var transitionCaptures ruleFunc = checks.HandoffCaptures

// listCaptures writes the list of the captures the story cites. Where the list cannot be made nothing is left out
// of a partition on its account, which only widens what is reviewed, and the plan says so.
func (t *transitionRun) listCaptures() {
	path := strings.TrimSuffix(t.path, ".plan") + ".captures"
	r := runRule(t.w, transitionCaptures, []string{"-C", t.tree, t.ask.Story, t.sha})
	var err error
	switch exit := transitionExit(r); {
	case exit == 0:
		text := strings.Join(append(linesOf(r.Result.Values["captures"]), ""), "\n")
		if err = t.w.FS.Mkdir(record.MergePlanDir(t.w, t.ask.Sprint), 0o755); err == nil {
			err = t.w.FS.WriteFile(path, []byte(text), 0o644)
		}
		t.captures = path
		t.plan.Add(record.LookPlanCaptures, path)
	case exit == 2 && r.Panic == "" && r.Result.Status == "":
		err = t.w.FS.Remove(path)
		t.log("%s exit 2, partitioned without the list: %s", checks.HandoffCapturesVerb, transitionFirst(r))
	default:
		t.fail(exit, "list-captures", "mend the story's capture citations at "+transitionShort(t.sha)+", then "+t.again(), "%s ended with exit %d:\n%s",
			checks.HandoffCapturesVerb, exit, transitionSaid(r))
	}
	if err != nil {
		t.cannotRun("list-captures", "mend what it names, then "+t.again(), "the captures list %s: %v", base.ShownName(path), err)
	}
}

// route asks one question about the rework. A rule that panicked answers no word a gate acts on.
func (t *transitionRun) route(ask func(w base.World) shard.PartRouteAnswer) (a shard.PartRouteAnswer) {
	r := runRule(t.w, func(w base.World, _ []string) base.Result { a = ask(w); return base.Result{} }, nil)
	if r.Panic != "" {
		return shard.PartRouteAnswer{Word: shard.PartRouteRefused, Line: "the rule panicked: " + r.Panic}
	}
	a.Line = oneLine(a.Line)
	return a
}

// recordOnly says whether the rework since the prior review changed records alone, and then makes the plan of a
// re-review with no partition.
func (t *transitionRun) recordOnly(prior string) bool {
	a := t.route(func(w base.World) shard.PartRouteAnswer {
		return shard.PartRoute(w, t.tree, prior, t.sha, t.captures)
	})
	if a.Word != shard.PartRouteRoute {
		return false
	}
	t.plan.Route = "record-only " + a.Line
	t.carried(prior)
	return true
}

// carried puts every finding of the prior review into the plan.
func (t *transitionRun) carried(prior string) {
	r := runRule(t.w, checks.CarriedList, []string{prior})
	if exit := transitionExit(r); exit != 0 {
		t.fail(exit, "carried-findings", fmt.Sprintf("repair the findings of %s, then %s", base.ShownName(prior), t.again()), "the findings of %s cannot be carried:\n%s", base.ShownName(prior), transitionSaid(r))
		return
	}
	for _, l := range linesOf(string(r.Result.Printed)) {
		if l != "" {
			t.plan.Add(record.GatePlanCarried, l)
		}
	}
}

// transitionMap makes a partition.
var transitionMap = shard.PartDiffMap

// transitionTry is one way to partition: the base, and the prior review it is narrowed by, "" for none.
type transitionTry struct{ Base, Prior string }

// partition makes the map of the first try that is not refused and records it in the shard directory. narrow is
// what the lead is told of a narrowed map, and only then.
func (t *transitionRun) partition(kind string, narrow []string, tries ...transitionTry) (dir string, parted bool) {
	dir = t.tree + "/" + transitionReviewDir(t.ask.Sprint) + "/shards/" + t.ask.Index + "-" + kind + "-" + transitionShort(t.sha)
	if t.pass > 1 {
		dir += "-p" + t.ask.Pass
	}
	var a shard.PartDiffAnswer
	for i, try := range tries {
		o := shard.PartDiffOptions{Worktree: t.tree, Base: try.Base, Sha: t.sha, ShardDir: dir, Captures: t.captures, CapturesSet: t.captures != "", NarrowFrom: try.Prior}
		r := runRule(t.w, func(w base.World, _ []string) base.Result { a = transitionMap(w, o); return base.Result{} }, nil)
		if r.Panic != "" {
			a = shard.PartDiffAnswer{Refused: "the rule panicked: " + r.Panic, Exit: 2}
		}
		if a.Refused == "" {
			if try.Prior != "" {
				for _, l := range narrow {
					t.plan.Add(record.GatePlanNarrow, oneLine(l))
				}
			}
			switch {
			case a.Serial != "":
				t.plan.Route = "serial SERIAL: " + oneLine(a.Serial)
			case try.Prior != "":
				t.plan.Route = "narrowed"
			default:
				t.plan.Route = "partitioned"
			}
			break
		}
		if i < len(tries)-1 {
			t.log("the map from %s was refused: %s", try.Base, a.Refused)
		}
	}
	switch {
	case a.Refused != "" && a.Exit != 1:
		t.cannotRun("partition", "mend what it names, then "+t.again(), "%s: %s", shard.PartDiffMapVerb, a.Refused)
	case a.Refused != "":
		t.plan.Route = "refused " + oneLine(a.Refused)
		t.log("%s: %s", shard.PartDiffMapVerb, a.Refused)
	case len(a.Rows) > 0:
		t.plan.Map, t.plan.Manifest = a.Rows, record.PartDiffManifestPath(dir)
		t.plan.Add(record.LookPlanShardDir, dir)
		return dir, true
	}
	return dir, false
}

// verdict reads the verdict of a review file as Check 1 does. exit is the reader's; said is its line.
func (t *transitionRun) verdict(path, gate string) (word string, exit int, said string) {
	r := runRule(t.w, func(w base.World, _ []string) base.Result { return round.MergeReadVerdict(w, path, gate) }, nil)
	exit = transitionExit(r)
	if word = r.Result.Values["verdict"]; exit == 0 && word == "" {
		exit = 2
	}
	return word, exit, transitionFirst(r)
}

// found is a review file at its place in the worktree, else in the project's root; "" when neither has it.
func (t *transitionRun) found(name string) (string, error) {
	for _, top := range []string{t.tree, t.w.Root} {
		path := top + "/" + transitionReviewDir(t.ask.Sprint) + "/" + name
		if there, err := transitionFile(t.w, path); err != nil || there {
			return path, err
		}
	}
	return "", nil
}

// prior is the newest earlier review of a kind and the commit it read. A pass whose own plan skipped the gate
// wrote none, so the look goes on below it; any other pass with no file is a refusal. ok is false when the gate
// cannot go on.
func (t *transitionRun) prior(check, kind string) (path, sha string, ok bool) {
	pass := t.pass - 1
	for ; pass >= 1; pass-- {
		var err error
		if path, err = t.found(transitionReviewName(t.ask.Index, kind, pass)); path == "" && err == nil {
			var p record.GatePlan
			p, _, err = record.GatePlanRead(t.w, record.GatePlanPath(t.w, t.ask.Sprint, t.ask.Index, t.ask.Gate, fmt.Sprint(pass)))
			if err == nil && p.Gate == record.GatePlanSkip {
				continue
			}
		}
		if err != nil {
			t.cannotRun(check, "mend what it names, then "+t.again(), "the record of pass %d: %v", pass, err)
			return "", "", false
		}
		break
	}
	if path == "" {
		t.refuse(check, fmt.Sprintf("merge pass %d, then %s", max(pass, 1), t.again()), "no pass %d file %s/%s in %s or %s", max(pass, 1),
			transitionReviewDir(t.ask.Sprint), transitionReviewName(t.ask.Index, kind, max(pass, 1)), base.ShownName(t.tree), base.ShownName(t.w.Root))
		return "", "", false
	}
	if sha, ok = t.reviewed(check, path); ok {
		t.plan.Add(record.LookPlanPrior, path)
	}
	return path, sha, ok
}

// reviewed is the one commit a review file says it read.
func (t *transitionRun) reviewed(check, path string) (sha string, ok bool) {
	data, err := t.w.FS.ReadFile(path)
	if err != nil {
		t.cannotRun(check, "mend what it names, then "+t.again(), "%s cannot be read: %v", base.ShownName(path), err)
		return "", false
	}
	sha, fault := transitionReviewedSha(data)
	if fault != "" {
		t.refuse(check, "every column-0 reviewed-sha line of "+base.ShownName(path)+" (one for each shard of a merged review) names the one whole sha it read; then "+t.again(),
			"%s carries %s", base.ShownName(path), fault)
		return "", false
	}
	return sha, true
}

// gate1Reviews is what the gate-1 review files say, and the newest one's path, "" with none. The first pass's file
// is asked for by its name too, for a disk may open it by another spelling than the one it lists.
func (t *transitionRun) gate1Reviews() (g transitionGate1, path string, err error) {
	var names []string
	for _, top := range []string{t.tree, t.w.Root} {
		dir := top + "/" + transitionReviewDir(t.ask.Sprint)
		in, err := t.w.FS.ReadDir(dir)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return g, "", fmt.Errorf("the reviews in %s cannot be listed: %w", base.ShownName(dir), err)
		}
		names = append(names, in...)
	}
	for _, form := range transitionForms(t.ask.Index) {
		first := transitionReviewName(form, transitionCode, 1)
		there, err := t.found(first)
		if err != nil {
			return g, "", err
		}
		if there != "" {
			names = append(names, first)
		}
	}
	if g, err = transitionScan(t.ask.Index, names); err != nil || g.Pass == 0 {
		return g, "", err
	}
	path, err = t.found(transitionReviewName(g.Index, transitionCode, g.Pass))
	if err == nil && path == "" {
		err = fmt.Errorf("the gate-1 review %s went away while it was looked for", transitionReviewName(g.Index, transitionCode, g.Pass))
	}
	return g, path, err
}

// judged is what the story's newest gate 3 judged, its asides included; Pass 0 when there was none.
func (t *transitionRun) judged() (j transitionJudged, err error) {
	plans, err := record.MergePlanList(t.w, t.ask.Sprint)
	if err != nil {
		return j, err
	}
	asides, err := record.GatePlanAsides(t.w, t.ask.Sprint)
	if err != nil {
		return j, err
	}
	if p, ok := record.MergePlanNewest(plans, t.ask.Index, transitionThree); ok {
		j = transitionJudged{Path: p.Path, Pass: p.Pass}
	}
	for _, a := range asides {
		if a.Index == t.ask.Index && transitionNewer(a, j) {
			j = transitionJudged{Path: a.Path, Pass: a.Pass, Nonce: a.Nonce, Aside: true}
		}
	}
	if j.Pass == 0 {
		return j, nil
	}
	p, there, err := record.GatePlanRead(t.w, j.Path)
	switch {
	case err != nil:
		return j, err
	case !there:
		return j, fmt.Errorf("%s went away while it was read", base.ShownName(j.Path))
	case j.Aside && p.Nonce != j.Nonce:
		return j, fmt.Errorf("%s holds the plan of another nonce, '%s'", base.ShownName(j.Path), p.Nonce)
	}
	j.Sha, j.Nonce = p.Sha, p.Nonce
	return j, nil
}
