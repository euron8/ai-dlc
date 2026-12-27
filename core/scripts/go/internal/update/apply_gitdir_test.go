package update

import (
	"maps"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// A caller whose GIT_DIR is not the project's meant another project: nothing is answered and nothing written.
func TestApplyForeignGitDir(t *testing.T) {
	basetest.Beside(t)
	const (
		step = "core/skills/ai-dlc/steps/a.md"
		ovr  = ".claude/skills/ai-dlc/overrides/a.md"
	)
	contract, _ := base.MapToInstalled("core/skills/ai-dlc/layer-contract.yaml")
	w, c, r := classifyPair(t, classifyFiles{step: "## One\nold\n", incomingGo + "/a.go": "package a\n"}, classifyFiles{step: "## One\nnew\n### 25. Core\n"},
		classifyFiles{contract: "provenance:\n", ".claude/skills/ai-dlc/extensions/e.md": "---\nid: e\nkind: check\nhooks: steps/a.md\n---\n### 25. Mine\n"})
	put(t, w.Root, ovr, applyMergeHead(r, "steps/a.md#One")+"\n## One\nmine\n")
	put(t, w.Root, StampRel, "version: 1.0.0\ncommit: "+r.Base+"\n")
	refs := []string{"--dist", r.Dist.Dir(), "--base", r.Base, "--theirs", r.Theirs}
	theirs := []string{"--dist", r.Dist.Dir(), "--theirs", r.Theirs}
	calls := map[string][]string{
		ApplyGatesVerb: refs, ApplyAfterVerb: refs, ApplyRelabelVerb: theirs, IgnoreCheckVerb: nil,
		ApplyReadoptVerb: append(theirs[:4:4], ovr), ApplyReadoptCheckVerb: append(theirs[:4:4], ovr), ApplyReadoptStampVerb: append(theirs[:4:4], ovr, "reaffirm"),
	}
	request := ApplyRequest{Dist: r.Dist, Base: r.Base, Theirs: r.Theirs}
	held := func() map[string]string { return (&applyKit{w: w}).held(t) }
	before := held()
	for at, refused := range map[string]bool{w.Root + "/nowhere": true, r.Dist.Dir() + "/.git": true, w.Root + "/.git": false} {
		open, w := w, inheriting(w, "GIT_DIR="+at)
		for verb, args := range calls {
			if !refused && verb == ApplyReadoptStampVerb {
				continue // it writes
			}
			res, out, said := classifyCall(t, w, c, verb, args...)
			if told := strings.Contains(out+said, "GIT_DIR"); told != refused || refused && res.Exit != 2 {
				t.Errorf("%s with GIT_DIR %s: exit %d\n%s%s", verb, at, res.Exit, out, said)
			}
			if refused {
				continue
			}
			// The release is looked up in the release's repository, whatever a git hook exported.
			if bare, plain, _ := classifyCall(t, open, c, verb, args...); bare.Exit != res.Exit || plain != out || verb == ApplyRelabelVerb && (res.Exit != 1 || !strings.Contains(out, "[ext:e] Mine")) {
				t.Errorf("%s with the project's own GIT_DIR: exit %d\n%swithout: exit %d\n%s", verb, res.Exit, out, bare.Exit, plain)
			}
		}
		if !refused {
			continue
		}
		for name, run := range map[string]func(base.World, ApplyRequest) (ApplyReport, error){"run": ApplyRun, "finish": ApplyFinish, "classify check": ApplyClassifyCheck} {
			if rep, err := run(w, request); err == nil || rep.Wrote || !strings.Contains(err.Error(), "GIT_DIR") {
				t.Errorf("the %s with GIT_DIR %s: %+v, %v", name, at, rep, err)
			}
		}
		if !maps.Equal(held(), before) {
			t.Errorf("with GIT_DIR %s the project changed", at)
		}
	}
}
