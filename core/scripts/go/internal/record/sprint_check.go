package record

import (
	"errors"
	"fmt"
	"path"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// The two story verbs.
const (
	SprintCheckVerb  = "sprint check"
	SprintDeriveVerb = "sprint derive"
)

const (
	sprintCheckUsage  = "[--require-done] [--sprint <N>] [--story <key|story file|index> [--lead-root <dir>]] [--root <dir>]"
	sprintDeriveUsage = "[--check] [--sprint <N>] [--story <key|story file|index> [--lead-root <dir>]] [--root <dir>]"
)

// sprintDefersVerb is the rule that owns the grammar of a story file's deferring ACs. It belongs to a higher package,
// so it is called by name; when it does not answer 0, check prints a report line.
const sprintDefersVerb = "check ac-falsifiability"

// sprintDefers asks that rule which AC ids of a story file defer.
func sprintDefers(w base.World, file string) (ids []string, why string) {
	r := base.Call(w, sprintDefersVerb, "--list-defers", file)
	if r.Exit != 0 {
		first := "no message"
		if lines := strings.Split(base.TrimSpaceC(string(r.PrintedErr)), "\n"); lines[0] != "" {
			first = lines[0]
		}
		return nil, fmt.Sprintf("exit %d: %s", r.Exit, first)
	}
	for _, id := range strings.Split(r.Values["defer_ids"], "\n") {
		if id = base.TrimSpaceC(id); id != "" {
			ids = append(ids, id)
		}
	}
	return ids, ""
}

// sprintStorySetup is what both story verbs read before deciding.
type sprintStorySetup struct {
	S     *SprintSchema
	Tree  string
	Views []sprintStoryView
	Seen  *[]sprintSeen // every file read for the decision: the views, each story file, the declaration
	Ask   sprintStoryAsk
	IO    sprintStoryIO
	None  bool   // no view carries a sprint key and none was named
	Fault *error // the first look or read that failed while the decision asked: with one there is no verdict
}

func sprintStorySetupOf(w base.World, vals map[string]string) (sprintStorySetup, error) {
	var st sprintStorySetup
	var err error
	if st.S, err = SprintLoadSchema(w); err != nil {
		return st, err
	}
	if st.Tree, err = SprintTree(w, vals["--root"]); err != nil {
		return st, err
	}
	st.Seen = &[]sprintSeen{}
	st.Fault = new(error)
	seen := st.Seen
	for _, name := range SprintViews {
		got, err := sprintLook(w, SprintViewPath(st.Tree, name))
		if err != nil {
			return st, err
		}
		*seen = append(*seen, got)
		vw := sprintStoryView{View: name, Path: got.Path, There: got.Kind == sprintIsAFile}
		if vw.There {
			vw.File = sprintParseFile(st.S, got.Data)
		}
		st.Views = append(st.Views, vw)
	}
	st.Ask = sprintStoryAsk{Tree: st.Tree, Story: vals["--story"], RequireDone: vals["--require-done"] != ""}
	if v, given := vals["--sprint"]; given {
		if st.Ask.Sprint, err = strconv.Atoi(v); err != nil {
			return st, sprintBroken("the sprint number %s is too large", v)
		}
	} else {
		n, has, err := sprintOnDisk(w, st.S, st.Tree)
		if err != nil {
			return st, err
		}
		if !has {
			st.None = true
			return st, nil
		}
		st.Ask.Sprint = n
	}
	var leadKeys []string
	lead := ""
	if st.Ask.Story != "" {
		if st.Ask.Selected, err = sprintSelected(w, st.S, st.Tree, st.Ask.Story, st.Ask.Sprint); err != nil {
			return st, err
		}
		// The lead checkout is asked only when this tree selects nothing. An argument it cannot resolve
		// there, or a view it cannot read, is an error: never "absent from both".
		if len(st.Ask.Selected) == 0 && vals["--lead-root"] != "" {
			if lead, err = base.PhysicalPath(w.FS, w.Cwd, vals["--lead-root"]); err != nil {
				return st, sprintBroken("the lead checkout %s does not resolve: %v", base.ShownName(vals["--lead-root"]), err)
			}
			if leadKeys, err = sprintSelected(w, st.S, lead, st.Ask.Story, st.Ask.Sprint); err != nil {
				var se *SprintError
				if errors.As(err, &se) {
					se.Msg = "the lead checkout " + base.ShownName(lead) + ": " + se.Msg
				}
				return st, err
			}
		}
	}
	s, tree, fault := st.S, st.Tree, st.Fault
	st.IO = sprintStoryIO{
		Resolve: func(view string, e SprintEntry, n int) (string, []string) {
			one, many, err := sprintResolveOn(w, s, tree, view, e, n)
			sprintNote(fault, err)
			return one, many
		},
		Read: func(rel string) (string, bool) {
			text, ok, err := sprintReadSeen(w, seen, sprintUnder(tree, rel))
			sprintNote(fault, err)
			return sprintFold(text), ok
		},
		Defers:   func(rel string) ([]string, string) { return sprintDefers(w, sprintUnder(tree, rel)) },
		LeadKeys: func() ([]string, bool, string) { return leadKeys, lead != "", lead },
	}
	sprint, story := st.Ask.Sprint, st.Ask.Story
	st.IO.Named = func(one string) bool {
		own := sprintUnder(tree, s.StoriesDir(sprint)+"/"+path.Base(story))
		// A --story with a directory in it is the file it names, read from the tree, as `sprint set` reads it.
		if strings.Contains(story, "/") {
			own = sprintUnder(tree, story)
		}
		same := false
		there, err := sprintIsFile(w, own)
		if err == nil && there {
			same, err = w.FS.SameFile(sprintUnder(tree, one), own)
		}
		if err != nil {
			sprintNote(fault, sprintBroken("cannot tell whether %s and %s are one file: %v", base.ShownName(one), base.ShownName(own), err))
		}
		return same && err == nil
	}
	return st, nil
}

// sprintReadSeen reads a file as text and records what it held, so the look made before a write covers it.
// ok is false when no file is there; one that cannot be read is an error.
func sprintReadSeen(w base.World, seen *[]sprintSeen, p string) (text string, ok bool, err error) {
	got, err := sprintLook(w, p)
	if err != nil {
		return "", false, err
	}
	*seen = append(*seen, got)
	return string(got.Data), got.Kind == sprintIsAFile, nil
}

// sprintNote keeps the first error.
func sprintNote(first *error, err error) {
	if *first == nil {
		*first = err
	}
}

// sprintStoryArgs reads the arguments the two story verbs share.
func sprintStoryArgs(args []string, own string) (map[string]string, bool) {
	vals, ok := sprintArgs(args, map[string]bool{own: false, "--sprint": true, "--story": true, "--lead-root": true, "--root": true})
	if !ok {
		return nil, false
	}
	if v, given := vals["--sprint"]; given && !sprintDigits.MatchString(v) {
		return nil, false
	}
	if _, given := vals["--story"]; given && vals["--story"] == "" {
		return nil, false
	}
	if lead, given := vals["--lead-root"]; given && (lead == "" || vals["--story"] == "") {
		return nil, false
	}
	return vals, true
}

// sprintAnswer prints a verdict and turns it into the verb's result.
func sprintAnswer(w base.World, v sprintVerdict) base.Result {
	for _, ln := range v.Lines {
		fmt.Fprintln(w.Stdout, base.ShownName(ln))
	}
	res := base.Result{Findings: v.Findings, Exit: v.Exit, Values: map[string]string{"outcome": v.Outcome}}
	if v.Skip {
		res.Exit, res.Status, res.Reason = 0, "SKIP", SprintOutcomeStoryAbsent
	}
	return res
}

// sprintStoryError answers a setup that failed: views that disagree on the sprint are a finding with their
// own outcome; anything else is the error's own exit.
func sprintStoryError(w base.World, verb, rule, tree string, err error) base.Result {
	var se *SprintError
	if errors.As(err, &se) && se.Outcome == SprintOutcomeViewsDisagree {
		return sprintAnswer(w, sprintDisagreeVerdict(verb, rule, tree, se.Msg))
	}
	return sprintResult(w, verb, err)
}

// SprintCheck is the verb: it writes nothing.
func SprintCheck(w base.World, args []string) base.Result {
	vals, ok := sprintStoryArgs(args, "--require-done")
	if !ok {
		return base.Usage(w, SprintCheckVerb)
	}
	st, err := sprintStorySetupOf(w, vals)
	if err != nil {
		return sprintStoryError(w, SprintCheckVerb, SprintCheckRule, st.Tree, err)
	}
	if st.None {
		return sprintAnswer(w, sprintNoSprintVerdict(SprintCheckVerb, SprintCheckRule, st.Tree))
	}
	if st.Ask.RequireDone {
		if st.Ask.Closing, err = sprintClosingLoad(w, st.Tree); err != nil {
			return sprintResult(w, SprintCheckVerb, err)
		}
	}
	v := sprintCheckDecide(st.S, st.Views, st.Ask, st.IO)
	if *st.Fault != nil {
		return sprintResult(w, SprintCheckVerb, *st.Fault)
	}
	return sprintAnswer(w, v)
}

const sprintContractName = "layer-contract.yaml"

// sprintDeclOf reads the project's declared story fields from the tree being read: the contract of the
// installed spelling first, then the distribution's. A contract that is not there, or names no file, or
// names one that is not there, is no declaration; one that cannot be read is an error.
func sprintDeclOf(w base.World, tree string, seen *[]sprintSeen) (sprintDecl, error) {
	d := sprintDecl{State: sprintDeclNone}
	for _, dir := range []string{".claude/skills/ai-dlc", "core/skills/ai-dlc"} {
		p := tree + "/" + dir + "/" + sprintContractName
		contract, ok, err := sprintReadSeen(w, seen, p)
		if err != nil {
			return d, err
		}
		if !ok {
			continue
		}
		d.Rel = sprintFieldsFileOf(sprintFold(contract))
		break
	}
	if d.Rel == "" {
		return d, nil
	}
	text, ok, err := sprintReadSeen(w, seen, tree+"/"+d.Rel)
	if err != nil {
		return d, err
	}
	if !ok {
		return d, nil
	}
	d.State, d.Names, d.Bad = sprintDeclaredFields(sprintFold(text))
	return d, nil
}

// SprintDerive is the verb. With --check it writes nothing. Otherwise every view's new bytes are decided
// first; then every file read is looked at again and nothing is written if one changed; then the writes.
func SprintDerive(w base.World, args []string) base.Result {
	res, _ := SprintDeriveWrote(w, args)
	return res
}

// SprintDerived is one view a derive wrote: what the file held when the derive read it, and what it wrote there.
type SprintDerived struct{ Path, Was, Data string }

// SprintDeriveWrote is SprintDerive with the views it wrote, in the order of the writes, those before a failure too,
// but not the one whose own write failed. A caller that hands the views on can tell by it what is the derive's from what was
// written beside it.
func SprintDeriveWrote(w base.World, args []string) (res base.Result, wrote []SprintDerived) {
	vals, ok := sprintStoryArgs(args, "--check")
	if !ok {
		return base.Usage(w, SprintDeriveVerb), nil
	}
	st, err := sprintStorySetupOf(w, vals)
	if err != nil {
		return sprintStoryError(w, SprintDeriveVerb, SprintDeriveRule, st.Tree, err), nil
	}
	if st.None {
		v := sprintNoSprintVerdict(SprintDeriveVerb, SprintDeriveRule, st.Tree)
		v.Outcome = SprintOutcomeNoStoryFiles
		return sprintAnswer(w, v), nil
	}
	decl, err := sprintDeclOf(w, st.Tree, st.Seen)
	if err != nil {
		return sprintResult(w, SprintDeriveVerb, err), nil
	}
	v, writes := sprintDeriveDecide(st.S, st.Views, st.Ask, st.IO, decl, vals["--check"] != "")
	if *st.Fault != nil {
		return sprintResult(w, SprintDeriveVerb, *st.Fault), nil
	}
	if len(writes) > 0 {
		if linked := sprintAliased(w, []string{SprintViewPath(st.Tree, SprintImplementation), SprintViewPath(st.Tree, SprintPlanning)}); linked != "" {
			fmt.Fprintf(w.Stderr, "sprint derive: %s\n", base.ShownName(linked))
			return base.Result{Exit: 1}, nil
		}
		if err := sprintUnchanged(w, *st.Seen); err != nil {
			return sprintResult(w, SprintDeriveVerb, err), nil
		}
		var written []string
		for _, wr := range writes {
			err := sprintStill(w, *st.Seen, wr.Path)
			if err == nil {
				err = sprintWrite(w, wr.Path, []byte(wr.Data), wr.View+" derive")
			}
			if err != nil {
				res := sprintResult(w, SprintDeriveVerb, err)
				if len(written) > 0 {
					fmt.Fprintf(w.Stderr, "sprint derive: the earlier writes are in place (%s); re-run to complete.\n", base.ShownName(strings.Join(written, "; ")))
				}
				return res, wrote
			}
			written = append(written, wr.Path)
			wrote = append(wrote, SprintDerived{Path: wr.Path, Was: wr.Was, Data: wr.Data})
		}
	}
	return sprintAnswer(w, v), wrote
}

func init() {
	base.Register(base.Verb{Name: SprintCheckVerb, Usage: sprintCheckUsage, Run: SprintCheck})
	base.Register(base.Verb{Name: SprintDeriveVerb, Usage: sprintDeriveUsage, Run: SprintDerive})
}
