package update

import (
	"maps"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// A caller whose GIT_DIR names another repository, or none, meant another project: each verb of an update refuses and writes nothing.
func TestPullForeignGitDir(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	k.at(k.from, k.b)
	pair := []string{k.b, k.th}
	const core = "core/skills/ai-dlc/steps/a.md"
	calls := []struct {
		name string
		args []string
	}{
		{PullResolveVerb, []string{k.th}},
		{PullGateVerb, pair},
		{PullDryRunVerb, pair},
		{PullApplyVerb, pair},
		{PullFinishVerb, pair},
		{PullMergeVerb, append(pair[:2:2], ".claude/skills/ai-dlc/overrides/a.md")},
		{PullRegisterDriftVerb, append(pair[:2:2], core)},
		{PullRecordVerb, pair},
		{PullDeliverVerb, pair},
		{PullPRBodyVerb, nil},
		{PullCutFromVerb, []string{"work"}},
		{PullMergeApprovalVerb, nil},
		{PullUncommittedVerb, nil},
		{ReplacedVerb, nil},
		{ReplacedVerb, []string{"--dist", k.r.Dist.dir}},
		{RereadVerb, []string{"--theirs", k.th, "--dist", k.r.Dist.dir}},
	}
	for _, c := range calls {
		name, args := c.name, c.args
		before := k.held(t) // a control below can write
		run := k.verb(append([]string{name}, args...))
		for _, at := range []string{k.w.Root + "/nowhere", k.r.Dist.dir + "/.git", ""} {
			foreign := func(w base.World) base.Result { return run(basetest.Inherit(w, "GIT_DIR", at)) }
			r, out, said := k.run(foreign)
			if r.Exit != 2 || !strings.Contains(out+said, "GIT_DIR") {
				t.Errorf("%s with GIT_DIR=%q: exit %d\n%s%s", name, at, r.Exit, out, said)
			}
		}
		if !maps.Equal(k.held(t), before) {
			t.Errorf("%s: the project changed", name)
		}
		// The control: the project's own is no reason to refuse.
		if name == PullApplyVerb || name == PullFinishVerb || name == PullDeliverVerb || name == PullRecordVerb || name == PullMergeVerb || name == PullResolveVerb {
			continue // these write, and other tests run them
		}
		own := func(w base.World) base.Result { return run(basetest.Inherit(w, "GIT_DIR", k.w.Root+"/.git")) }
		if _, out, said := k.run(own); strings.Contains(out+said, "GIT_DIR") {
			t.Errorf("%s with the project's own GIT_DIR:\n%s%s", name, out, said)
		}
	}
	// A stamp that names no upstream ends the step before it looks for the clone, whose guard is another one.
	stamp := k.read(k.w.Root + "/" + StampRel)
	put(t, k.w.Root, StampRel, strings.Replace(stamp, "upstream: "+k.r.Dist.dir+"\n", "", 1))
	resolve := k.verb([]string{PullResolveVerb, k.th})
	if r, out, _ := k.run(resolve); r.Exit != 1 || !strings.Contains(out, "PENDING resolve asked") {
		t.Fatalf("the control: exit %d %s", r.Exit, out)
	}
	if r, out, said := k.run(func(w base.World) base.Result { return resolve(basetest.Inherit(w, "GIT_DIR", k.r.Dist.dir+"/.git")) }); r.Exit != 2 || !strings.Contains(out+said, "GIT_DIR") {
		t.Errorf("pull resolve, no upstream: exit %d\n%s%s", r.Exit, out, said)
	}
}
