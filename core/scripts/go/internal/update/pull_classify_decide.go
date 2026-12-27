package update

import (
	"errors"
	"strings"

	"ai-dlc/internal/base"
)

// pullBlock is a statement about one file that the session wrote into the report. Kind is a family of question, or
// pullJudgment: the session decided it alone.
type pullBlock struct{ Kind, File, ID string }

const pullJudgment = "judgment"

// pullBlocks reads the blocks beside the report's generated region.
func pullBlocks(report []byte) ([]pullBlock, error) {
	var out []pullBlock
	var file, id string
	in := false
	for _, l := range strings.Split(string(report), "\n") {
		l = strings.TrimSuffix(l, "\r")
		in = in || strings.Contains(l, reportBegin)
		if strings.Contains(l, reportEnd) {
			in = false
			continue
		}
		if in {
			continue
		}
		if strings.HasPrefix(l, "FILE: ") {
			file, id = "", ""
			if f := base.FieldsAwk(l); len(f) > 1 {
				file = f[1]
			}
			continue
		}
		t := base.TrimLeftSpaceC(l)
		if v, ok := strings.CutPrefix(t, "- id: "); ok {
			id = v
			continue
		}
		if file == "" {
			continue
		}
		for _, k := range []struct{ line, kind string }{{"bucket: conflict", "classify-conflict"}, {"confirmation_kind: blend", "blend"}, {"confirmation_kind: judgment", pullJudgment}} {
			if strings.HasPrefix(t, k.line) {
				out = append(out, pullBlock{k.kind, file, id})
			}
		}
	}
	if in {
		return nil, errors.New("its generated region does not end")
	}
	return out, nil
}

// at is the block's file where the project holds it.
func (b pullBlock) at() string {
	if at, ok := base.MapToInstalled(b.File); ok {
		return at
	}
	return b.File
}

// decided is the decision a judgment block states.
func (b pullBlock) decided() ApplyDecision {
	return ApplyDecision{Kind: pullJudgment, Path: b.at(), Digest: "-", Decider: "model", Verdict: "decided", Evidence: "classify block " + b.ID + " (confirmation_kind: judgment)"}
}

// row is what the digest of a block's question is made of. A change here asks every answered question again.
func (b pullBlock) row() string { return "classify\t" + b.File + "\t" + b.ID + "\t" + b.Kind }
