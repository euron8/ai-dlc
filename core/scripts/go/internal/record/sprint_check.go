package record

import (
	"errors"
	"fmt"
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

// sprintDefersVerb is the rule that owns the grammar of a story file's deferring ACs. It belongs to a later
// unit; until that is built the call answers "not built" and check prints a report line.
const sprintDefersVerb = "check ac-falsifiability"

// sprintDefers asks that rule which AC ids of a story file defer.
func sprintDefers(w base.World, file string) (ids []string, why string) {
	r := base.Call(w, sprintDefersVerb, "--list-defers", file)
	if r.Exit != 0 {
		first := "no message"
		if lines := strings.Split(strings.TrimSpace(string(r.PrintedErr)), "\n"); lines[0] != "" {
			first = lines[0]
		}
		return nil, fmt.Sprintf("exit %d: %s", r.Exit, first)
	}
	for _, id := range strings.Split(r.Values["defer_ids"], "\n") {
		if id = strings.TrimSpace(id); id != "" {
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
	None  bool // no view carries a sprint key and none was named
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
		st.Ask.Sprint, _ = strconv.Atoi(v)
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
				return st, sprintBroken("the lead checkout %s does not resolve: %v", vals["--lead-root"], err)
			}
			if leadKeys, err = sprintSelected(w, st.S, lead, st.Ask.Story, st.Ask.Sprint); err != nil {
				var se *SprintError
				if errors.As(err, &se) {
					se.Msg = "the lead checkout " + lead + ": " + se.Msg
				}
				return st, err
			}
		}
	}
	s, tree := st.S, st.Tree
	st.IO = sprintStoryIO{
		Resolve: func(view string, e SprintEntry, n int) (string, []string) {
			return sprintResolveOn(w, s, tree, view, e, n)
		},
		Read: func(rel string) (string, bool) {
			text, ok := sprintReadSeen(w, seen, sprintUnder(tree, rel))
			return sprintFold(text), ok
		},
		Defers:   func(rel string) ([]string, string) { return sprintDefers(w, sprintUnder(tree, rel)) },
		LeadKeys: func() ([]string, bool, string) { return leadKeys, lead != "", lead },
	}
	return st, nil
}

// sprintReadSeen reads a file as text and records what it held, so the look made before a write covers it.
// ok is false for a file that is not there or cannot be read.
func sprintReadSeen(w base.World, seen *[]sprintSeen, p string) (string, bool) {
	got, err := sprintLook(w, p)
	if err != nil {
		return "", false
	}
	*seen = append(*seen, got)
	return string(got.Data), got.Kind == sprintIsAFile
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
		fmt.Fprintln(w.Stdout, ln)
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
	return sprintAnswer(w, sprintCheckDecide(st.S, st.Views, st.Ask, st.IO))
}

const sprintContractName = "layer-contract.yaml"

// sprintDeclOf reads the project's declared story fields from the tree being read: the contract of the
// installed spelling first, then the distribution's. A contract that is not there, or names no file, or
// names one that is not there, is no declaration.
func sprintDeclOf(w base.World, tree string, seen *[]sprintSeen) sprintDecl {
	d := sprintDecl{State: sprintDeclNone}
	for _, dir := range []string{".claude/skills/ai-dlc", "core/skills/ai-dlc"} {
		p := tree + "/" + dir + "/" + sprintContractName
		contract, ok := sprintReadSeen(w, seen, p)
		if !ok {
			continue
		}
		d.Rel = sprintFieldsFileOf(sprintFold(contract))
		break
	}
	if d.Rel == "" {
		return d
	}
	text, ok := sprintReadSeen(w, seen, tree+"/"+d.Rel)
	if !ok {
		return d
	}
	d.State, d.Names, d.Bad = sprintDeclaredFields(sprintFold(text))
	return d
}

// SprintDerive is the verb. With --check it writes nothing. Otherwise every view's new bytes are decided
// first; then every file read is looked at again and nothing is written if one changed; then the writes.
func SprintDerive(w base.World, args []string) base.Result {
	vals, ok := sprintStoryArgs(args, "--check")
	if !ok {
		return base.Usage(w, SprintDeriveVerb)
	}
	st, err := sprintStorySetupOf(w, vals)
	if err != nil {
		return sprintStoryError(w, SprintDeriveVerb, SprintDeriveRule, st.Tree, err)
	}
	if st.None {
		v := sprintNoSprintVerdict(SprintDeriveVerb, SprintDeriveRule, st.Tree)
		v.Outcome = SprintOutcomeNoStoryFiles
		return sprintAnswer(w, v)
	}
	v, writes := sprintDeriveDecide(st.S, st.Views, st.Ask, st.IO, sprintDeclOf(w, st.Tree, st.Seen), vals["--check"] != "")
	if len(writes) > 0 {
		if linked := sprintAliased(w, []string{SprintViewPath(st.Tree, SprintImplementation), SprintViewPath(st.Tree, SprintPlanning)}); linked != "" {
			fmt.Fprintf(w.Stderr, "sprint derive: %s\n", linked)
			return base.Result{Exit: 1}
		}
		if err := sprintUnchanged(w, *st.Seen); err != nil {
			return sprintResult(w, SprintDeriveVerb, err)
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
					fmt.Fprintf(w.Stderr, "sprint derive: the earlier writes are in place (%s); re-run to complete.\n", strings.Join(written, "; "))
				}
				return res
			}
			written = append(written, wr.Path)
		}
	}
	return sprintAnswer(w, v)
}

func init() {
	base.Register(base.Verb{Name: SprintCheckVerb, Usage: sprintCheckUsage, Run: SprintCheck})
	base.Register(base.Verb{Name: SprintDeriveVerb, Usage: sprintDeriveUsage, Run: SprintDerive})
}
