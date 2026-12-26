package release

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
)

// planCoverage is the verb `plan coverage`.
func planCoverage(w base.World, args []string) base.Result {
	if w.Layout != base.Distribution {
		return base.Refuse(w, "%s: judges the reports of the distribution and this root is not it", planVerbCoverage)
	}
	if len(args) > 0 {
		return base.Usage(w, planVerbCoverage)
	}
	names, err := w.FS.ReadDir(w.Root + "/" + planReportDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return base.Refuse(w, "%s: %v", planVerbCoverage, err)
	}
	var res base.Result
	add := func(path, text string) {
		res.Findings = append(res.Findings, base.Finding{Rule: "PE1", Path: path, Line: 1, Text: text})
	}
	reports, declaring := 0, 0
	for _, n := range names {
		if !strings.HasPrefix(n, planReportHead) || !strings.HasSuffix(n, ".md") {
			continue
		}
		path := planReportDir + "/" + n
		st, err := w.FS.Lstat(w.Root + "/" + path)
		if err != nil {
			return base.Refuse(w, "%s: %v", planVerbCoverage, err)
		}
		if st.IsDir {
			continue
		}
		reports++
		if !st.IsRegular {
			add(path, "is not a plain file")
			continue
		}
		if planOldReports[n] {
			continue
		}
		doc, err := w.FS.ReadFile(w.Root + "/" + path)
		if err != nil {
			return base.Refuse(w, "%s: %v", planVerbCoverage, err)
		}
		if !planDeclares(doc) {
			add(path, "does not link the efficiency runbook in its first 5 lines")
			continue
		}
		declaring++
		steps, where, err := planStepsAt(w, path)
		if err != nil {
			return base.Refuse(w, "%s: %s: %v", planVerbCoverage, base.ShownName(path), err)
		}
		if len(steps) == 0 {
			return base.Refuse(w, "%s: %s: no step file is in %s as of %s", planVerbCoverage, base.ShownName(path), planStepsDir, where)
		}
		covered, bad := planStepsNamed(path, doc)
		res.Findings = append(append(res.Findings, bad...), planUncovered(path, where, steps, covered)...)
	}
	if reports == 0 {
		return base.Result{Status: "SKIP", Reason: "empty"}
	}
	if declaring == 0 {
		add(planReportDir, "holds no report that links the efficiency runbook, so no coverage was judged")
	}
	fmt.Fprintf(w.Stdout, "%s: %d report(s), %d judged, %d finding(s)\n", planVerbCoverage, reports, declaring, len(res.Findings))
	if len(res.Findings) > 0 {
		res.Exit = 1
	}
	return res
}

// planStepsAt lists the step files a report has to cover: those of the commit that first added it, or the
// working tree's when no commit has it.
func planStepsAt(w base.World, report string) (steps []string, where string, err error) {
	git := func(args ...string) (string, int, error) {
		out := base.Git(w, w.Root, append([]string{"--literal-pathspecs"}, args...)...)
		if out.Err != nil {
			return "", 0, out.Err
		}
		if out.Exit != 0 {
			return "", out.Exit, fmt.Errorf("git %s: exit %d: %s", args[0], out.Exit, strings.Trim(string(out.Stderr), "\n"))
		}
		return string(out.Stdout), 0, nil
	}
	added := ""
	if _, exit, err := git("ls-files", "--error-unmatch", "--", report); err == nil {
		// The commits that added this very path, whatever the repository's own settings.
		log, _, err := git("-c", "log.follow=false", "log", "--diff-filter=A", "--format=%H", "--", report)
		if err != nil {
			return nil, "", err
		}
		log = strings.TrimSuffix(log, "\n")
		added = log[strings.LastIndex(log, "\n")+1:]
		if added != "" && !planShaRE.MatchString(added) {
			return nil, "", fmt.Errorf("git log answered no commit: %q", added)
		}
	} else if exit != 1 { // 1 is git's answer for a file it does not track
		return nil, "", err
	}
	if added != "" {
		tree, _, err := git("ls-tree", "-z", "--name-only", added+":"+planStepsDir)
		if err != nil {
			return nil, "", err
		}
		return planStepFiles(strings.Split(tree, "\x00")), "commit " + added[:12], nil
	}
	names, err := w.FS.ReadDir(w.Root + "/" + planStepsDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, "", err
	}
	return planStepFiles(names), "the working tree", nil
}
