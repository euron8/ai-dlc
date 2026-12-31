package update

import (
	"bytes"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// ApplyReadoptMerge merges what theirs changed in the shadowed sections into the override. The result stands
// beside an error: Wrote says that the file was changed.
func ApplyReadoptMerge(w base.World, r ApplyRequest, override string) (ApplyMerge, error) {
	p, err := applyProj(w, Proj{})
	if err != nil {
		return ApplyMerge{}, err
	}
	o, err := applyReadoptLoad(r.Dist, p, r.Theirs, override)
	if err != nil {
		return ApplyMerge{}, err
	}
	refused := func(outcome string, lines []string) (ApplyMerge, error) {
		m := ApplyMerge{Outcome: outcome}
		for _, l := range lines {
			m.Rows = append(m.Rows, ApplyRow{Kind: ApplyDecide, Code: "override-readopt", Subject: base.ShownName(o.Rel), Detail: base.ShownName(base.TrimSpaceC(l))})
		}
		return m, nil
	}
	if len(o.Stub) > 0 {
		return refused(ApplyStub, applyStubLines(o, "REFUSED"))
	}
	if len(o.Unresolved) > 0 {
		return refused(ApplyRefused, append([]string{"it cannot be merged with core."}, applyUnresolvedLines(o)...))
	}
	if at := applyConflictLines(o.Text); len(at) > 0 {
		return refused(ApplyRefused, []string{fmt.Sprintf("the conflict marks of an earlier merge are still on line(s) %s. Settle each, then: %s",
			strings.Trim(fmt.Sprint(at), "[]"), applyStampStep(o, "readopt"))})
	}
	parts, missed, why := applyMergePlan(o)
	if why != "" {
		return refused(ApplyRefused, []string{why + ". Put the heading of each section it replaces into its body, or keep it as it is with a reason: " +
			applyStampStep(o, "reaffirm", "--note", applyReadoptWhy)})
	}
	labels := [3]string{"override (yours)", "core@" + o.Override.BaseSHA, "core@" + o.Short}
	body, conflicts, err := applyMergeBody(o.Override.Body, parts, func(ours, was, now []byte) ([]byte, bool, error) {
		return OvrMergeText(p, ours, was, now, labels)
	})
	if err != nil {
		return ApplyMerge{}, fmt.Errorf("%s: %w", base.ShownName(o.Rel), err)
	}
	text := append(bytes.Clone(o.Override.Head), body...)
	m := ApplyMerge{Outcome: ApplyMerged}
	for _, a := range missed {
		m.Rows = append(m.Rows, ApplyRow{Kind: ApplyWorklist, Code: "override-readopt", Advisory: true, Subject: base.ShownName(o.Rel),
			Detail: "core changed #" + base.ShownName(a) + " and the body has no such heading, so that change is not merged. See it with " +
				applyRun(ApplyReadoptVerb, "--theirs", o.Short, o.Rel)})
	}
	if m.Blob, err = ovrStore(p, text); err != nil {
		return ApplyMerge{}, err
	}
	if m.Wrote, err = applyOverrideWrite(p, o, OvrMerge, text); err != nil {
		return m, err
	}
	if len(conflicts) > 0 {
		m.Outcome, m.Blob, m.Line = ApplyConflict, "", applyMarkLines(text, nil)[0]
		full, err := r.Dist.Commit(r.Theirs)
		if err != nil {
			return m, err
		}
		if m.Digest, err = KeyConflictAsk(p, o.Rel, full); err != nil {
			return m, fmt.Errorf("%s holds conflict marks, and they were not recorded: %w", base.ShownName(o.Rel), err)
		}
	}
	return m, nil
}
