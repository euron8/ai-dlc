package round

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// convKindsAnswer is the kinds verb's answer once the series is judged: one line per kind, Exit 0. It says
// which arm would refuse a record of the kind for the last pass, not whether the change a record authorizes
// will pass.
func (r *convRun) convKindsAnswer() base.Result {
	c, at := &r.core, r.convLast()
	last := r.passes[at]
	in := convKindsIn{Last: convBase(last.File), Met: last.Verdict == convVerdictMet, Releases: c.Releases}
	in.Ceiling, _ = convReleaseCeiling(r.w)
	if c.ReleaseLast != at { // a record for the last pass that is counted already is replaced, not added
		in.Releases++
	}
	now := []string{last.Sha}
	if !strings.Contains(last.Sha, "=") {
		here, above, err := r.convArtifactNow(last)
		if err != nil {
			return convCouldNotRun(r.w, r.mode, "%s: %v", ConvergeKindsVerb, err)
		}
		if here.There {
			now[0] = convSha(here.Data)
		}
		if above.There {
			now = append(now, convSha(above.Data))
		}
	}
	in.OtherBytes = convOtherBytes(r.passes, now)
	for _, p := range r.passes {
		in.AnyMet = in.AnyMet || p.Verdict == convVerdictMet
	}
	var lines []string
	for _, k := range convKindsDecide(in) {
		if k.Arm == "" {
			fmt.Fprintf(r.w.Stdout, "KIND %s RUNNABLE\n", k.Kind)
			lines = append(lines, k.Kind+"\tRUNNABLE")
			continue
		}
		fmt.Fprintf(r.w.Stdout, "KIND %s REFUSED %s: %s\n", k.Kind, k.Arm, base.ShownName(k.Why))
		lines = append(lines, k.Kind+"\tREFUSED\t"+k.Arm+"\t"+k.Why)
	}
	r.set(ConvValueKinds, strings.Join(lines, "\n"))
	r.convSetLists()
	return r.result(0)
}

// convArtifactNow reads the artifact a pass names as it stands on disk: from where the caller stands, and from
// the pass's directory and those above it.
func (r *convRun) convArtifactNow(p convPass) (here, above convRecordFile, err error) {
	token := convFirstWord(ConvBlockField(p.Data, "artifact"))
	if token == "" {
		return here, above, nil
	}
	if here, err = r.convFile(token); err != nil {
		return here, above, err
	}
	at, err := r.convArtifactAt(p, token)
	if err == nil && at != "" {
		above, err = r.convFile(at)
	}
	return here, above, err
}
