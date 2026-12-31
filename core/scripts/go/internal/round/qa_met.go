package round

import (
	"errors"
	"fmt"
	"strconv"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// QAMetAt reads that verdict in a tree. The story is tied to its review index by the gate-2 plans of the tree: the
// newest plan of an index names its story file, and its pass is the verdict's. It never goes by the story file's
// name. story is the story file's path; w is the engine's own World, which gives the rule a verdict is read by. An error is
// something that is there and could not be read.
func QAMetAt(w base.World, tree string, sprint int, story, id string) (m QAMet, err error) {
	at := w
	at.Root = tree
	no := func(format string, a ...any) (QAMet, error) {
		m.Why = fmt.Sprintf(format, a...)
		return m, nil
	}
	number := strconv.Itoa(sprint)
	plans, err := record.MergePlanList(at, number)
	if err != nil {
		return m, fmt.Errorf("the gate-transition plans of sprint %d cannot be read: %w", sprint, err)
	}
	var mine []record.MergePlan
	var text []byte
	for _, idx := range mergeGate3Indexes(plans) {
		two, _ := record.MergePlanNewest(plans, idx, "2")
		data, err := mergeFreezePlanText(at, two)
		if err != nil {
			return m, err
		}
		named := record.MergePlanGet(data, record.MergePlanStoryFile)
		if named == "" {
			continue
		}
		same, err := w.FS.SameFile(tree+"/"+named, story)
		if err != nil && !base.NothingThere(err) {
			return m, fmt.Errorf("the story file of the plan %s cannot be looked at: %w", base.ShownName(two.Path), err)
		}
		if err == nil && same {
			mine, text = append(mine, two), data
		}
	}
	switch {
	case len(mine) == 0:
		m.NoPlan = true
		return no("no gate-2 plan of sprint %d in %s names that story file", sprint, tree)
	case len(mine) > 1:
		return no("the gate-2 plans %s and %s name that story file under two indexes", mine[0].Path, mine[1].Path)
	}
	two := mine[0]
	m.Read = append(m.Read, QARead{two.Path, text})
	if two.Pass < 1 {
		return no("the name of the plan %s gives no pass", two.Path)
	}
	if record.MergePlanGet(text, record.MergePlanGate) == record.GatePlanSkip {
		return no("the newest gate-2 plan, %s, skipped the gate, so its pass has no verdict", two.Path)
	}
	m.Rel = mergeFreezeRecordRel(number, two.Index, "qa-validation", two.Pass)
	names, err := w.FS.ReadDir(tree + "/" + mergePathReviews + "s" + number)
	if err != nil && !base.NothingThere(err) {
		return m, fmt.Errorf("the review files of sprint %d cannot be listed: %w", sprint, err)
	}
	for _, n := range names {
		pass, err := qaMetPass(n, two.Index)
		if err != nil {
			return m, err
		}
		if pass > two.Pass {
			return no("%s is of a later pass than the newest gate-2 plan, %s, and no plan names it", mergePathReviews+"s"+number+"/"+n, two.Path)
		}
	}
	data, there, err := mergeReviewReadable(w, tree+"/"+m.Rel)
	if err != nil {
		return m, err
	}
	if !there {
		return no("the verdict file %s of the newest gate-2 plan is not there", m.Rel)
	}
	m.Read = append(m.Read, QARead{tree + "/" + m.Rel, data})
	text = qaMetUnix(data)
	pat, r := mergeGate3Lift(w)
	if r != nil {
		return m, errors.New(r.Reason)
	}
	c, r := mergeReviewCheck1Read(pat, text, m.Rel)
	switch {
	case r != nil && r.Exit == 2:
		return m, errors.New(r.Reason)
	case r != nil:
		return no("%s", r.Reason)
	case c.Doubt != "":
		return m, fmt.Errorf("%s %s", m.Rel, c.Doubt)
	case c.Distinct != 1 || c.First != "PASS":
		return no("the verdict of %s is not PASS (%s)", m.Rel, mergeReviewDash(c.List()))
	}
	line, why := qaMetText(text, id)
	if why != "" {
		return no("%s: %s", m.Rel, why)
	}
	m.Line = line
	return m, nil
}
