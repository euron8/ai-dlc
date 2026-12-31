package state

import (
	"bytes"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

const (
	strategyTailLines   = 6  // of what a failing rule printed
	strategyAnchorLines = 3  // of the same, for each story the anchor rule refuses
	strategyKindLines   = 12 // of the Kind check's own
)

// strategyChecks runs checks one after another, printing a line for each.
type strategyChecks struct {
	w     base.World
	tally strategyTally
}

func (c *strategyChecks) print(format string, a ...any) { fmt.Fprintf(c.w.Stdout, format+"\n", a...) }

func (c *strategyChecks) indent(lines []string) {
	for _, l := range lines {
		c.print("            %s", l)
	}
}

func (c *strategyChecks) skip(label, why string) {
	c.print("  SKIPPED %s (%s)", label, why)
	c.tally.NotRun = append(c.tally.NotRun, label)
}

// ok and fail count a check that ran; note stands after its label.
func (c *strategyChecks) ok(label, note string) {
	c.print("  ok      %s%s", label, note)
	c.tally.Ran++
}

func (c *strategyChecks) fail(label, note string) {
	c.print("  FAILED  %s%s", label, note)
	c.tally.Ran++
	c.tally.Failed = append(c.tally.Failed, label)
}

// call runs a rule and keeps what it printed.
func (c *strategyChecks) call(rule strategyCall, args []string) (r base.Result, printed string) {
	var out bytes.Buffer
	w := c.w
	w.Stdout, w.Stderr = &out, &out
	r = rule(w, args)
	return r, out.String()
}

// run is a check that is one call of a rule.
func (c *strategyChecks) run(label string, rule strategyCall, args []string) {
	r, printed := c.call(rule, args)
	switch strategyJudge(r) {
	case strategyCalledOK:
		c.ok(label, strategyPassNote(r))
		return
	case strategyCalledFailed:
		c.fail(label, fmt.Sprintf(" (exit %d)", r.Exit))
	default:
		c.fail(label, " (could not run)")
	}
	c.indent(strategyTail(printed, r.Findings, strategyTailLines))
}

// anchors runs the locked-anchor rule once for each story.
func (c *strategyChecks) anchors(files []strategyFile) {
	const label = "locked-anchor"
	var bad, notRun, reasons []string
	for _, f := range files {
		r, printed := c.call(strategyLockedAnchor, []string{f.Path})
		switch strategyJudge(r) {
		case strategyCalledOK:
			if r.Status != "" {
				reasons = append(reasons, base.ShownName(strategyName(f.Path))+" skip "+r.Reason)
			}
			continue
		case strategyCalledFailed:
			bad = append(bad, base.ShownName(strategyName(f.Path)))
		default:
			notRun = append(notRun, base.ShownName(strategyName(f.Path)))
		}
		c.indent(strategyTail(printed, r.Findings, strategyAnchorLines))
	}
	note := ""
	if len(bad) > 0 {
		note = ": " + strings.Join(bad, " ")
	}
	if len(notRun) > 0 {
		note += " (could not run): " + strings.Join(notRun, " ")
	}
	switch {
	case note != "":
		c.fail(label, note)
	case len(reasons) > 0:
		c.ok(label, " ("+strings.Join(reasons, ", ")+")")
	default:
		c.ok(label, "")
	}
}

// kinds is the check of the Kind cells.
func (c *strategyChecks) kinds(files []strategyFile, handoff bool) {
	const label = "kind-vocabulary"
	judged := 0
	var bad []string
	for _, f := range files {
		is, lines := strategyKindStory(strategyName(f.Path), f.Data, handoff)
		if is {
			judged++
		}
		bad = append(bad, lines...)
	}
	switch {
	case len(bad) > 0:
		c.fail(label, "")
		c.indent(bad[:min(len(bad), strategyKindLines)])
		if more := len(bad) - strategyKindLines; more > 0 {
			c.indent([]string{fmt.Sprintf("and %d more", more)})
		}
	case judged == 0:
		c.tally.Ran++
		c.print("  SKIP pre-era  %s (%d story file(s) carry no `%s` line)", label, len(files), base.EraToken)
	default:
		c.ok(label, fmt.Sprintf(" (%d judged, %d SKIP pre-era)", judged, len(files)-judged))
	}
}

// end prints the verdict as the last line and answers with it. The findings of the rules are printed already
// and none is returned: the runner would print them after the verdict.
func (c *strategyChecks) end() base.Result {
	line, outcome, exit := c.tally.verdict()
	c.print("%s", line)
	return base.Result{Exit: exit, Values: map[string]string{
		"outcome": outcome, "failed": strings.Join(c.tally.Failed, " "), "not_run": strings.Join(c.tally.NotRun, " "),
	}}
}

// strategyName is a path's last name.
func strategyName(p string) string { return p[strings.LastIndex(p, "/")+1:] }

// strategyGiven is the flags of names that were given, each with its value.
func strategyGiven(vals map[string]string, names ...string) (args []string) {
	for _, n := range names {
		if vals[n] != "" {
			args = append(args, n, vals[n])
		}
	}
	return args
}

// StrategySelfCheck is the verb: every check on a sprint's stories, once, with one verdict on the last line.
func StrategySelfCheck(w base.World, args []string) base.Result {
	vals, _, ok := strategyArgs(args, map[string]bool{
		"--sprint": true, "--stories-dir": true, "--spec": false, "--prd": false, "--spine": false, "--spine-lint": false,
		"--locked-requirements": false, "--series": false, "--transcript-dir": false, "--transcript": false,
	}, "")
	if !ok {
		return base.Usage(w, StrategySelfCheckVerb)
	}
	dir := vals["--stories-dir"]
	files, err := strategyListed(w, dir)
	if err != nil {
		return base.Refuse(w, "%s: %v", StrategySelfCheckVerb, base.ShownName(err.Error()))
	}
	passes, err := strategyPasses(w, vals["--series"])
	if err != nil {
		return base.Refuse(w, "%s: --series %s: %v", StrategySelfCheckVerb, base.ShownName(vals["--series"]), base.ShownName(err.Error()))
	}
	c := &strategyChecks{w: w}
	c.print("strategy self-check: sprint %s, stories in %s", vals["--sprint"], base.ShownName(dir))
	if len(files) == 0 {
		c.print("STRATEGY-SELF-CHECK: FAIL -- no story file in %s", base.ShownName(dir))
		return base.Result{Exit: 1, Values: map[string]string{"outcome": StrategyOutcomeNoStory}}
	}
	var paths []string
	for _, f := range files {
		paths = append(paths, f.Path)
	}

	if vals["--spec"] != "" && vals["--prd"] != "" {
		join := strategyGiven(vals, "--spec", "--prd", "--spine", "--spine-lint", "--locked-requirements")
		for _, p := range paths {
			join = append(join, "--story", p)
		}
		c.run("spec-join", strategySpecJoin, join)
	} else {
		c.skip("spec-join", "--spec and --prd not given")
	}

	c.run("check-stories", record.SprintCheck, []string{"--sprint", vals["--sprint"]})
	c.series(vals, passes)
	c.run("ac-falsifiability", strategyFalsify, paths)
	c.anchors(files)
	c.kinds(files, false)
	return c.end()
}

// strategyPasses says whether a pass of a series exists. No series, and a directory that is not there, have none.
func strategyPasses(w base.World, series string) (bool, error) {
	if series == "" {
		return false, nil
	}
	cut := strings.LastIndex(series, "/") + 1
	dir := series[:cut]
	if dir == "" {
		dir = "."
	}
	names, err := w.FS.ReadDir(dir)
	if err != nil && !base.NothingThere(err) {
		return false, err
	}
	return strategySeriesPass(names, series[cut:]), nil
}

// series runs the convergence rule on the series named, once a pass of it exists.
func (c *strategyChecks) series(vals map[string]string, passes bool) {
	const label = "convergence"
	series := vals["--series"]
	switch {
	case series == "":
		c.skip(label, "--series not given")
	case !passes:
		c.skip(label, "no pass of "+base.ShownName(series)+" exists yet")
	default:
		c.run(label, strategyConverge, strategyGiven(vals, "--series", "--transcript-dir", "--transcript"))
	}
}

// StrategyHandoffCheck is the verb: the checks a story owes before its handoff, on that story alone.
func StrategyHandoffCheck(w base.World, args []string) base.Result {
	vals, _, ok := strategyArgs(args, map[string]bool{"--story": true}, "")
	if !ok {
		return base.Usage(w, StrategyHandoffCheckVerb)
	}
	path := vals["--story"]
	in, err := w.FS.Stat(path)
	if err == nil && !in.IsRegular {
		err = fmt.Errorf("%s is not a file", base.ShownName(path))
	}
	var data []byte
	if err == nil {
		data, err = w.FS.ReadFile(path)
	}
	if err != nil {
		return base.Refuse(w, "%s: %v", StrategyHandoffCheckVerb, base.ShownName(err.Error()))
	}
	files := []strategyFile{{Path: path, Data: data}}
	c := &strategyChecks{w: w}
	c.print("strategy handoff-check: story %s alone", base.ShownName(path))
	c.print("  not owed at handoff: spec-join, check-stories, convergence (planning checks; `%s` runs them)", base.Command(StrategySelfCheckVerb, "--sprint", "<N>", "--stories-dir", "<dir>"))
	c.run("ac-falsifiability", strategyFalsify, []string{path})
	c.anchors(files)
	c.kinds(files, true)
	return c.end()
}
