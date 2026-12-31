package state

import (
	"fmt"

	"ai-dlc/internal/base"
)

// RequirementsMirrorLRVerb copies the slot's locked bullets of a sprint into the PRD.
const RequirementsMirrorLRVerb = "requirements mirror-lr"

func init() {
	base.Register(base.Verb{Name: RequirementsMirrorLRVerb, Usage: "<N>", Run: RequirementsMirrorLR})
}

// RequirementsMirrorLR makes the PRD hold every `- LR-S<N>-<m>` line of the sprint's slot word for word: one
// that differs is replaced where it stands, a missing one goes after the slot bullet before it. The PRD is
// written whole, and only when a bullet changes. Exit 1: the PRD holds no bullet to place them by. Exit 2,
// nothing written: a document or one of its bullets cannot be read as text.
func RequirementsMirrorLR(w base.World, args []string) base.Result {
	sprint, ok := requirementsPrecheckSprint(args)
	if !ok {
		return base.Usage(w, RequirementsMirrorLRVerb)
	}
	prd, slot, err := requirementsPrecheckPair(w, sprint)
	if err != nil {
		return storyRefuse(w, "%s: %v", RequirementsMirrorLRVerb, err)
	}
	for _, d := range []requirementsPrecheckDoc{prd, slot} {
		if line, why := requirementsMirrorUnread(sprint, d.Lines); line != 0 {
			return storyRefuse(w, "%s: %s:%d %s; the PRD is not changed", RequirementsMirrorLRVerb, d.Rel, line, why)
		}
	}
	plan := requirementsMirrorCompare(sprint, slot.Lines, prd.Lines)
	if len(plan.Clashes) > 0 {
		c := plan.Clashes[0]
		return storyRefuse(w, "%s: %s:%d writes %s again with other text than line %d, so which one the PRD must hold is unknown; the PRD is not changed",
			RequirementsMirrorLRVerb, slot.Rel, c.Line, c.ID, c.First)
	}
	if len(plan.Twice) > 0 {
		c := plan.Twice[0]
		return storyRefuse(w, "%s: %s:%d writes %s again with other text than line %d, so which line is the sprint's bullet is unknown; the PRD is not changed",
			RequirementsMirrorLRVerb, prd.Rel, c.Line, c.ID, c.First)
	}
	if len(plan.Pairs) > 0 {
		p, doc := plan.Pairs[0], slot.Rel
		if p.InPRD {
			doc = prd.Rel
		}
		return storyRefuse(w, "%s: %s:%d %s; the PRD is not changed", RequirementsMirrorLRVerb, doc, p.Line, p.Text())
	}
	if !plan.Anchored {
		fmt.Fprintf(w.Stderr, "%s: %s carries no LR-S%s bullet of the slot to anchor on; author the block first\n", RequirementsMirrorLRVerb, base.ShownName(prd.Rel), sprint)
		return base.Result{Exit: 1}
	}
	if len(plan.Changes) > 0 {
		// The write is a rename, so it is made where the file really is: a PRD that is a link stays one.
		path, err := base.PhysicalPath(w.FS, w.Cwd, prd.Path)
		if err != nil {
			return storyRefuse(w, "%s: %s: %v", RequirementsMirrorLRVerb, prd.Rel, err)
		}
		st, err := w.FS.Stat(path)
		if err != nil {
			return storyRefuse(w, "%s: %s: %v", RequirementsMirrorLRVerb, prd.Rel, err)
		}
		if st.Mode&0o222 == 0 {
			return storyRefuse(w, "%s: %s is read-only", RequirementsMirrorLRVerb, prd.Rel)
		}
		if err := w.FS.WriteFile(path, []byte(requirementsMirrorApply(prd.Text, plan)), st.Mode&0o777); err != nil {
			return storyRefuse(w, "%s: %s cannot be written: %v", RequirementsMirrorLRVerb, prd.Rel, err)
		}
	}
	fmt.Fprint(w.Stdout, requirementsMirrorReport(plan.Changes))
	return base.Result{}
}
