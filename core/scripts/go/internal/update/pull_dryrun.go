package update

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// PullDryRun is `pull dry-run <base> <theirs>`: the report is written and verified, and nothing of the release.
func PullDryRun(w base.World, args []string) base.Result {
	if len(args) != 2 {
		return pullUsage(w, PullDryRunVerb, "<base> <theirs>")
	}
	pair, word, err := pullCommits(w, args[0], args[1])
	if word != "" {
		return pullRefuse(w, "dry-run "+word, 2, err)
	}
	p, gitDir, err := pullProject(w)
	if err != nil {
		return pullRefuse(w, "consumer-git-dir", 2, err)
	}
	d := pair.release(w)
	if err := pullStampGate(w, p, gitDir, d, pair, "dry-run"); err != nil {
		return pullStop(w, "dry-run stamp", err)
	}
	r, err := pullBegin(w, false)
	if err != nil {
		return pullStop(w, "dry-run begin", err)
	}
	region, err := pullReport(r, d, pair, false)
	if err != nil {
		return pullStop(w, "report", err)
	}
	pullHardPrint(w, region)
	done := pullPhase(r, "classify-check", "apply classify-check")
	rep, err := ApplyClassifyCheck(w, ApplyRequest{Dist: d, Base: pair.from, Theirs: pair.theirs})
	done()
	if err == nil && rep.Outcome != ApplyClear {
		err = fmt.Errorf("the check answered %q", rep.Outcome)
	}
	if err != nil {
		return pullRefuse(w, "classify-check", 2, err)
	}
	for _, line := range pullChecked(rep.Checks) {
		fmt.Fprintln(w.Stdout, line)
	}
	return base.Result{Values: map[string]string{"outcome": "reported"}}
}

// pullChecked is a line for each file both sides changed: those the session merges first, then those the apply merges itself.
func pullChecked(checks []ApplyCheck) (lines []string) {
	var clean []string
	for _, c := range checks {
		if c.Clean {
			clean = append(clean, pullDecideLine("setup-site-merge", pullCoreShort(c.Core), "script"))
		} else {
			lines = append(lines, pullWorkClassify(c.Core))
		}
	}
	return append(lines, clean...)
}

// pullWorkClassify names the file by its core path, as the session writes it in the report's FILE line: a name without core/
// would key the block's question on a path the project does not have.
func pullWorkClassify(core string) string {
	return "WORK classify " + base.ShownName("core/"+strings.TrimPrefix(core, "core/"))
}

// pullCoreShort is a core file as the session's steps name it, without the directory they all are in.
func pullCoreShort(core string) string { return base.ShownName(strings.TrimPrefix(core, "core/")) }

func pullHardPrint(w base.World, region ReportRegion) []ReportRow {
	rows := ReportHardRows(region.Text)
	for _, row := range rows {
		fmt.Fprintln(w.Stdout, "HARD "+reportFolded(row.Text))
	}
	return rows
}
