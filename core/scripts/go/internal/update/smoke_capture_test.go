package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const (
	smokeSiteLine = "{smoke_test_command} 2>&1 | tee test-results/smoke-test-output.txt\n```\n"
	smokeCapture  = "\n**Each smoke run records its own capture file.** `mktemp` makes this\n" +
		"run's path from `_bmad-output/implementation-artifacts/s<N>/smoke-test-output-rXXXXXX`,\n" +
		"replacing the Xs with a name not used before; copy the tee'd capture to\n" +
		"that path and print it before any other smoke run starts, and record the\n" +
		"printed path.\n\n" +
		"```bash\n" +
		`d="_bmad-output/implementation-artifacts/s<N>" && mkdir -p "$d" && f="$(mktemp "$d/smoke-test-output-rXXXXXX")" && cp test-results/smoke-test-output.txt "$f" && echo "$f"` +
		"\n```\n"
	smokeBefore = "**A read-only read a story's acceptance criterion requires after §2b and\n" +
		"before smoke is taken by the `ops` seat, not beside smoke.** The lead holds\n" +
		"§3's smoke run until the read is recorded under `deferred_ac_discharge` in\n" +
		"the sprint's `## Gate Log: Sprint <N>` section as `pre_smoke: <story> <AC id>\n" +
		"unit=<deployable unit> at=<UTC ISO-8601 the read captured> epoch=<epoch>\n" +
		"<command> -> <verbatim output>`; after any later roll the read is taken\n" +
		"again before the next smoke run, and, where §4b owes that AC a row, its\n" +
		"`discharge:` row cites that capture after smoke is green.\n\n"
)

// The step has each smoke run keep a capture of its own, and has the read that comes before smoke taken and recorded. A project that
// filled the step in gets both by the apply itself and keeps its commands; one that changed a line outside them is asked.
func TestSmokeCaptureFilledPull(t *testing.T) {
	basetest.Beside(t)
	text, err := os.ReadFile("../../../../skills/ai-dlc/steps/deploy-validate.md")
	must(t, err)
	theirs := string(text)
	for _, want := range []string{"\n```bash\n" + smokeSiteLine + smokeCapture, "\n\n" + smokeBefore + "**§3b's and §4b's read-only work is dispatched beside smoke"} {
		if strings.Count(theirs, want) != 1 {
			t.Fatalf("the step does not hold once:\n%s", want)
		}
	}
	cond, err := os.ReadFile("../../../../skills/ai-dlc/steps/_deploy-validate-conditional.md")
	must(t, err)
	for _, want := range []string{"`docs/escalations/pending.md` carrying the smoke run's output path and\n", "\nHARD_BLOCK id, the recorded disposition, the smoke run's output path, and the\n"} {
		if strings.Count(string(cond), want) != 1 {
			t.Errorf("the conditional step does not hold once:\n%s", want)
		}
	}
	if strings.Contains(string(cond), "tee'd") {
		t.Error("the conditional step still names a tee'd path")
	}
	// The release before: the same step without the two, and with the old name of the output.
	from := strings.NewReplacer(smokeCapture, "", smokeBefore, "", "(the smoke run's output path", "(the tee'd output path",
		"the re-run's output path", "the tee'd output path of the re-run",
		"the action, the output paths of the run", "the action, the tee'd output paths of the run").Replace(theirs)
	if strings.Contains(from, "smoke run's output path") || strings.Count(from, "tee'd output path") != 3 || !strings.Contains(from, smokeSiteLine) {
		t.Fatal("the text of the release before is not made")
	}
	at, _ := base.MapToInstalled(siteDeploy)
	fill := strings.NewReplacer("\n{deploy_command}\n", "\nmake one\nmake two\n", "{deploy_command}", "make one", "{smoke_test_command}", "make smoke").Replace
	kit := func(t *testing.T, ours string) (*newerKit, []string) {
		k := newNewerKit(t)
		tree := siteTree()
		tree[siteDeploy] = from
		k.at(k.typedRelease(tree, classifyFiles{siteDeploy: theirs}), k.b)
		put(t, k.w.Root, at, ours)
		// The other files that setup fills in are filled too, or the finish would be held for them.
		roles := strings.Replace(siteDevText, "{own_paths}", "src", 1)
		for core, text := range map[string]string{siteImpl: strings.Replace(siteImplText, "{smoke_command}", "make smoke", 1), siteDev: roles, siteQA: roles} {
			to, _ := base.MapToInstalled(core)
			put(t, k.w.Root, to, text)
		}
		k.commit()
		return k, []string{k.b, k.th}
	}
	dry := func(w base.World, args []string, _ pullArtifacts) base.Result { return PullDryRun(w, args) }
	work, merge := "WORK classify "+siteDeploy, "DECIDE setup-site-merge "

	t.Run("filled", func(t *testing.T) {
		k, pair := kit(t, fill(from))
		k.step("dry run", dry, 0, false, pair, []string{merge + pullCoreShort(siteDeploy) + " script\n"}, []string{work})
		k.step("apply", pullApply, 0, false, pair, []string{merge + at + " "}, []string{work})
		now := k.read(filepath.Join(k.w.Root, at))
		if now != fill(theirs) {
			t.Errorf("the apply left:\n%s", now)
		}
		for _, want := range []string{"\nmake one\nmake two\n", "\nmake smoke 2>&1 | tee test-results/smoke-test-output.txt\n```\n" + smokeCapture, smokeBefore} {
			if strings.Count(now, want) != 1 {
				t.Errorf("the merged step does not hold once:\n%s", want)
			}
		}
		if strings.Contains(now, "<<<<<<<") || strings.Contains(now, ">>>>>>>") {
			t.Error("the merged step holds marks of a conflict")
		}
		k.step("finish", pullFinish, 0, false, pair, nil, []string{"finish-filled"})
		if stamp := k.read(filepath.Join(k.w.Root, StampRel)); !strings.Contains(stamp, "\ncommit: "+k.th[:7]) {
			t.Errorf("it is not stamped: %s", stamp)
		}
		if r := base.Call(k.w, ApplyGatesVerb, "--base", k.b, "--theirs", k.th, "--dist", k.r.Dist.dir); r.Values[applyGateSites] != "PASS" {
			t.Errorf("the gate says %q of the merged step\n%s", r.Values[applyGateSites], r.Printed)
		}
	})

	t.Run("edited outside", func(t *testing.T) {
		const line = "\n**The `make one` that merges the sprint PR writes the sprint-merge record.**"
		mine := strings.Replace(fill(from), line, line+" And mine.", 1)
		if mine == fill(from) {
			t.Fatal("the line to edit is not there")
		}
		k, pair := kit(t, mine)
		k.step("dry run", dry, 0, false, pair, []string{work + "\n"}, []string{merge + pullCoreShort(siteDeploy)})
		k.step("apply", pullApply, 0, false, pair, []string{work + "\n"}, []string{merge + at})
		if now := k.read(filepath.Join(k.w.Root, at)); now != mine {
			t.Errorf("the apply wrote:\n%s", now)
		}
	})
}
