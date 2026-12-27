package update

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// The project is World.Root. Without --dist the releases are read from the clone the update keeps.
const classifyRefsUsage = "--base <ref> --theirs <ref> [--dist <dir>]"

func init() {
	for _, v := range []base.Verb{
		{Name: ClassifyVerb, Usage: "[--only <detector>] " + classifyRefsUsage, Run: classifyRun},
		{Name: ClassifyBlockersVerb, Usage: "[--check <report>] " + classifyRefsUsage, Run: classifyBlockersRun},
		{Name: ClassifyRegisterVerb, Usage: "<core-path> " + classifyRefsUsage, Run: classifyRegisterRun},
		{Name: ClassifyDiffVerb, Usage: "[--base-root <dir>] [--record-owed [--log-name <name>]] " + classifyRefsUsage, Run: classifyDiffRun},
	} {
		base.Register(v)
	}
}

// classifyShown is what a detector's answer prints: its rows, one a line, its refusals and its notes.
type classifyShown struct {
	rows     []string
	refusals []ClassifyRefusal
	notes    []string
	failing  bool // the answer alone is a failure: asked for by name, the verb ends with 1
}

func classifyShow[R interface{ printed() string }](detector string, a ClassifyAnswer[R]) classifyShown {
	s := classifyShown{refusals: classifyRefusalsOf(detector, a)}
	for _, u := range a.Unjudged {
		s.notes = append(s.notes, "not judged in full: "+u)
	}
	s.notes = append(s.notes, a.Notes...)
	for _, r := range a.Rows {
		s.rows = append(s.rows, r.printed())
	}
	return s
}

// classifyDetectors is every detector `classify` runs, by the name --only takes, in the order they are printed.
var classifyDetectors = []struct {
	name string
	run  func(w base.World, r ClassifyRefs) classifyShown
}{
	{"buckets", classifyDetector("buckets", ClassifyBuckets)},
	{"templates", classifyDetector("templates", ClassifyTemplates)},
	{"untangle", classifyDetector("untangle", ClassifyUntangle)},
	{"core-drift", classifyDetector("core-drift", func(w base.World, r ClassifyRefs) ClassifyAnswer[ClassifyDrift] { return ClassifyCoreDrift(w, r, nil) })},
	{"setup-sites", func(w base.World, r ClassifyRefs) classifyShown {
		a := ClassifySites(w, r)
		s := classifyShow("setup-sites", a)
		s.failing = slices.ContainsFunc(a.Rows, func(x ClassifySite) bool { return x.Failing })
		return s
	}},
	{"layers", classifyDetector("layers", ClassifyLayers)},
	{"adjudicable", classifyDetector("adjudicable", ClassifyAdjudicable)},
	{"retired-names", classifyDetector("retired-names", ClassifyRetiredNames)},
	{"retired-tests", classifyDetector("retired-tests", ClassifyRetiredTests)},
	{"retired-contract", classifyDetector("retired-contract", ClassifyRetiredContract)},
	{"retired-passage", classifyDetector("retired-passage", ClassifyRetiredPassage)},
	{"predicates", classifyDetector("predicates", ClassifyPredicates)},
	{"collisions", classifyDetector("collisions", func(w base.World, r ClassifyRefs) ClassifyAnswer[ClassifyHit] {
		return ClassifyCollisions(w, r, ClassifySides{Installed: true, Theirs: true})
	})},
}

func classifyDetector[R interface{ printed() string }](name string, ask func(base.World, ClassifyRefs) ClassifyAnswer[R]) func(base.World, ClassifyRefs) classifyShown {
	return func(w base.World, r ClassifyRefs) classifyShown { return classifyShow(name, ask(w, r)) }
}

// classifyBegin reads a verb's arguments and opens what they name. A refusal has been printed when ok is false.
func classifyBegin(w base.World, verb string, args []string, valued, plain []string, operands int) (r ClassifyRefs, set map[string]string, rest []string, ok bool) {
	set, rest, why := classifyParse(args, append([]string{"--base", "--theirs", "--dist"}, valued...), plain, operands)
	if why != "" {
		base.Refuse(w, "%s: %s", verb, why)
		base.Usage(w, verb)
		return r, nil, nil, false
	}
	dist := set["--dist"]
	if dist == "" {
		at, there, err := CloneFind(w, w.Root)
		if err != nil {
			base.Refuse(w, "%s: the project's clone of the releases cannot be used: %v", verb, err)
			return r, nil, nil, false
		}
		if !there {
			base.Refuse(w, "%s: the project has no clone of the releases yet. Make it: %s; or name one with --dist <dir>", verb, NextStep(LatestVerb))
			return r, nil, nil, false
		}
		dist = at
	}
	r, err := ClassifyOpen(w, dist, set["--base"], set["--theirs"], w.Root)
	if err == nil {
		_, err = r.Proj.OwnGit()
	}
	if err != nil {
		base.Refuse(w, "%s: %v", verb, err)
		return r, nil, nil, false
	}
	return r, set, rest, true
}

func classifyRefused(outcome string) base.Result {
	return base.Result{Exit: 2, Values: map[string]string{"outcome": outcome}}
}

// classifyRun is `classify`. Exit 0 every detector asked ran to its end; 2 one did not, its true rows still printed,
// or the arguments name nothing that can be asked. After a detector's rows stands one line with its name, how it ended
// and how many rows there are, so that no row is told from no answer. `--only setup-sites` is also a check that is read
// by its exit: 1 when a site drifted or could not be found. `untangle` is about one release, so between two it is
// skipped, and refused when it is asked for by name.
func classifyRun(w base.World, args []string) base.Result {
	r, set, _, ok := classifyBegin(w, ClassifyVerb, args, []string{"--only"}, nil, 0)
	if !ok {
		return classifyRefused("refused")
	}
	only, known := set["--only"], []string(nil)
	var refused []string
	ran, failing := 0, false
	for _, d := range classifyDetectors {
		known = append(known, d.name)
		if only != "" && d.name != only {
			continue
		}
		ran++
		if d.name == "untangle" && only == "" && r.Base != r.Theirs {
			fmt.Fprintln(w.Stdout, classifyRow("DETECTOR", d.name, "skipped", "0 rows"))
			continue
		}
		s := d.run(w, r)
		failing = failing || only != "" && s.failing
		for _, row := range s.rows {
			fmt.Fprintln(w.Stdout, row)
		}
		end := "ran"
		if len(s.refusals) > 0 {
			end, refused = "refused", append(refused, d.name)
		}
		fmt.Fprintln(w.Stdout, classifyRow("DETECTOR", d.name, end, strconv.Itoa(len(s.rows))+" rows"))
		for _, x := range s.refusals {
			base.Refuse(w, "%s: %s: %s: %s", ClassifyVerb, d.name, x.Cause, x.Text)
		}
		for _, n := range s.notes {
			fmt.Fprintln(w.Stderr, "NOTE "+d.name+": "+classifyRow(n))
		}
	}
	switch {
	case ran == 0:
		base.Refuse(w, "%s: there is no detector %q; there are %s", ClassifyVerb, only, strings.Join(known, ", "))
		return classifyRefused("refused")
	case len(refused) > 0:
		res := classifyRefused("refused")
		res.Values["refused"] = strings.Join(refused, ",")
		return res
	case failing:
		return base.Result{Exit: 1, Values: map[string]string{"outcome": "failing"}}
	}
	return base.Result{Values: map[string]string{"outcome": "classified"}}
}

// classifyBlockersRun is `blockers`. Exit 0 nothing stops the pull; 1 something does; 2 a detector could not tell, the
// rows it reached still printed. With --check: 0 the report holds every one of them, 1 it lacks one, 2 it could not
// be told.
func classifyBlockersRun(w base.World, args []string) base.Result {
	r, set, _, ok := classifyBegin(w, ClassifyBlockersVerb, args, []string{"--check"}, nil, 0)
	if !ok {
		return classifyRefused("refused")
	}
	report := set["--check"]
	var text []byte
	if report != "" {
		at, err := base.PhysicalFile(w.FS, w.Cwd, report)
		if err == nil {
			text, err = w.FS.ReadFile(at)
		}
		if err != nil {
			base.Refuse(w, "%s: the report %s cannot be read: %v", ClassifyBlockersVerb, base.ShownName(report), err)
			return classifyRefused("refused")
		}
	}
	a := ClassifyBlockers(w, r, ClassifyBlockersInput{})
	if report == "" {
		fmt.Fprint(w.Stdout, ClassifyBlockersText(a))
	} else {
		for _, n := range a.Notes {
			fmt.Fprintln(w.Stderr, "NOTE "+classifyRow(n))
		}
	}
	if err := a.Err(); err != nil {
		if report != "" {
			base.Refuse(w, "%s: %v; so whether the report names every blocker is not known. This is no fault of the report", ClassifyBlockersVerb, err)
		}
		return classifyRefused("refused")
	}
	word := map[string]string{"outcome": "clear"}
	if report == "" {
		if len(a.Rows) > 0 {
			word["outcome"] = "blocked"
			return base.Result{Exit: 1, Values: word}
		}
		return base.Result{Values: word}
	}
	omitted := classifyOmitted(a.Rows, string(text))
	for _, b := range omitted {
		fmt.Fprintln(w.Stdout, classifyRow("OMITTED", b.Status, base.ShownName(b.Path)))
	}
	if len(omitted) > 0 {
		word["outcome"] = "missing"
		base.Refuse(w, "%s: the report leaves out %d of %d blockers. Who accepts the pull on it would not have seen them; render the report again", ClassifyBlockersVerb, len(omitted), len(a.Rows))
		return base.Result{Exit: 1, Values: word}
	}
	word["outcome"] = "carried"
	fmt.Fprintf(w.Stdout, "%s: the report names every blocker, %d in all\n", ClassifyBlockersVerb, len(a.Rows))
	return base.Result{Values: word}
}

// classifyRegisterRun is `drift register`: what registering one drifted core file would write. It writes nothing. Exit
// 0 it would register; 1 it would not, and why; 2 it could not tell.
func classifyRegisterRun(w base.World, args []string) base.Result {
	r, _, rest, ok := classifyBegin(w, ClassifyRegisterVerb, args, nil, nil, 1)
	if !ok {
		return classifyRefused("refused")
	}
	got, err := ClassifyRegister(w, r, rest[0], false)
	for _, line := range got.Lines {
		fmt.Fprintln(w.Stdout, line)
	}
	if err != nil {
		base.Refuse(w, "%s: %v", ClassifyRegisterVerb, err)
		return classifyRefused("refused")
	}
	res := base.Result{Values: map[string]string{"outcome": got.Outcome}}
	if got.Outcome != ClassifyWouldRegister {
		res.Exit = 1
	}
	return res
}

// classifyDiffRun is `differential derivation`. Exit 0 the pull broke no recorded derivation; 1 it broke one; 2 it could
// not be told, and nothing was recorded.
func classifyDiffRun(w base.World, args []string) base.Result {
	r, set, _, ok := classifyBegin(w, ClassifyDiffVerb, args, []string{"--base-root", "--log-name"}, []string{"--record-owed"}, 0)
	if !ok {
		return classifyRefused(ClassifyDiffRefused)
	}
	if set["--log-name"] != "" && set["--record-owed"] == "" {
		base.Refuse(w, "%s: --log-name names the log of the rows --record-owed writes; give both", ClassifyDiffVerb)
		return classifyRefused(ClassifyDiffRefused)
	}
	rep, err := ClassifyDifferential(w, r, ClassifyDiffOptions{BaseRoot: set["--base-root"], Record: set["--record-owed"] != "", LogName: set["--log-name"]})
	for _, line := range rep.printed() {
		fmt.Fprintln(w.Stdout, line)
	}
	res := base.Result{Exit: 2, Values: map[string]string{"outcome": rep.Outcome}}
	switch {
	case err != nil:
		res.Values["cause"] = rep.Cause
	case rep.Outcome == ClassifyDiffBroken:
		res.Exit = 1
	case rep.Outcome == ClassifyDiffNone:
		res.Exit = 0
	}
	return res
}
