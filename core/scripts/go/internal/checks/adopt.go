package checks

import (
	"bytes"
	"errors"
	"fmt"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

func init() {
	base.Register(base.Verb{Name: AdoptVerdictVerb, Usage: "<sprint>", Run: AdoptVerdictRun})
	base.Register(base.Verb{Name: AdoptDeclareVerb, Usage: "<sprint> [current <sprint>]", Run: AdoptDeclare})
	base.Register(base.Verb{Name: AdoptReportVerb, Usage: "", Run: AdoptReport})
}

// adoptGitUnset is dropped from the environment of the git that names the commit: a git hook exports these,
// and an inherited one would name another repository.
var adoptGitUnset = []string{
	"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR",
	"GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES",
}

// AdoptAnswer is a project's adoption for one sprint.
type AdoptAnswer struct {
	State   string                   // in force, pre-adoption, undeclared or malformed; "" with Err
	File    record.AdoptFile         // the declaration, for the first two states
	Problem *record.AdoptFileProblem // for malformed
	Err     error                    // the declaration could not be read
}

// AdoptState reads the project's declaration and says which state a sprint is in. sprint is a sprint
// number (record.AdoptFileNumber).
func AdoptState(w base.World, sprint string) AdoptAnswer {
	f, problem, err := record.AdoptFileRead(w)
	switch {
	case errors.Is(err, record.ErrAdoptFileAbsent):
		return AdoptAnswer{State: AdoptUndeclared}
	case err != nil:
		return AdoptAnswer{Err: err}
	case problem != nil:
		return AdoptAnswer{State: AdoptMalformed, Problem: problem}
	}
	return AdoptAnswer{State: AdoptVerdict(f, sprint), File: f}
}

func adoptValues(state, floor string) map[string]string {
	v := map[string]string{"state": state}
	if floor != "" {
		v["floor"] = floor
	}
	return v
}

// AdoptVerdictRun is `check spec-adoption verdict <sprint>`. Exit 0 in force; Exit 0, SKIP `pre-adoption`,
// below the floor; Exit 1 for a declaration that does not read; Exit 2 for none. Values["state"] names
// the state and Values["floor"] the floor where one reads.
func AdoptVerdictRun(w base.World, args []string) base.Result {
	if len(args) != 1 {
		return base.Usage(w, AdoptVerdictVerb)
	}
	sprint := args[0]
	if !record.AdoptFileNumber(sprint) {
		return base.Refuse(w, "%s verdict needs a sprint number, got '%s'", adoptProgram, base.ShownName(sprint))
	}
	a := AdoptState(w, sprint)
	switch {
	case a.Err != nil:
		return base.Refuse(w, "%s: the declaration could not be read: %v", adoptProgram, a.Err)
	case a.State == AdoptUndeclared:
		fmt.Fprintf(w.Stderr, "PENDING spec-layer adoption undeclared; checks 29/30/31 cannot resolve a floor. Run '%s declare <sprint>'.\n", adoptProgram)
		return base.Result{Exit: 2, Values: adoptValues(AdoptUndeclared, "")}
	case a.State == AdoptMalformed:
		fmt.Fprintf(w.Stderr, "%s: %s\n", adoptProgram, AdoptProblemLine(*a.Problem))
		return base.Result{Exit: 1, Values: adoptValues(AdoptMalformed, "")}
	}
	fmt.Fprintln(w.Stdout, AdoptVerdictLine(a.File, sprint))
	if a.State == AdoptPreAdoption {
		return base.Result{Status: "SKIP", Reason: "pre-adoption", Values: adoptValues(AdoptPreAdoption, a.File.Floor)}
	}
	return base.Result{Values: adoptValues(AdoptInForce, a.File.Floor)}
}

// AdoptReport is `check spec-adoption report`: it prints the project's adoption and is Exit 0 whatever it
// finds.
func AdoptReport(w base.World, args []string) base.Result {
	if len(args) != 0 {
		return base.Usage(w, AdoptReportVerb)
	}
	f, problem, err := record.AdoptFileRead(w)
	switch {
	case errors.Is(err, record.ErrAdoptFileAbsent):
		fmt.Fprintf(w.Stdout, "%s: spec-layer adoption UNDECLARED — %s does not exist. The spec checks (29, 30, 31) cannot resolve a floor and will report PENDING at the next planning gate. Declare it with: %s declare <sprint> current <sprint>\n", adoptProgram, record.AdoptFileShown(), adoptProgram)
	case err != nil:
		fmt.Fprintf(w.Stdout, "%s: spec-layer adoption declaration could not be read: %v\n", adoptProgram, err)
	case problem != nil:
		fmt.Fprintf(w.Stderr, "%s: %s\n", adoptProgram, AdoptProblemLine(*problem))
		fmt.Fprintf(w.Stdout, "%s: spec-layer adoption declaration is MALFORMED (see above).\n", adoptProgram)
	default:
		fmt.Fprintf(w.Stdout, "%s: spec layer adopted from sprint %s (declared %s)\n", adoptProgram, f.Floor, f.Sha)
	}
	return base.Result{}
}

// adoptRetros lists the sprints that have a retro on file, in the order their directories sort. No retro
// directory is no retro; one that cannot be listed is an error.
func adoptRetros(w base.World) ([]string, error) {
	dir := w.Root + "/docs" + "/retro"
	st, err := specStat(w, dir)
	if err != nil || !st.IsDir {
		return nil, err
	}
	names, err := w.FS.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var sprints []string
	for _, name := range names {
		n, ok := AdoptRetroSprint(name)
		if !ok || name == n {
			continue
		}
		there, err := specFile(w, dir+"/"+name+"/retro"+".md")
		if err != nil {
			return nil, err
		}
		if there {
			sprints = append(sprints, n)
		}
	}
	return sprints, nil
}

// AdoptDeclare is `check spec-adoption declare <sprint> [current <sprint>]`: it writes the floor. Exit 1
// when the floor may not be declared or the declaration in place does not read; Exit 2 when it could not
// run.
func AdoptDeclare(w base.World, args []string) base.Result {
	if len(args) != 1 && !(len(args) == 3 && args[1] == "current") {
		return base.Usage(w, AdoptDeclareVerb)
	}
	sprint, current := args[0], ""
	if !record.AdoptFileNumber(sprint) {
		return base.Refuse(w, "%s declare needs a sprint number, got '%s'", adoptProgram, base.ShownName(sprint))
	}
	if len(args) == 3 {
		current = args[2]
		if !record.AdoptFileNumber(current) {
			return base.Refuse(w, "%s declare: current needs a sprint number, got '%s'", adoptProgram, base.ShownName(current))
		}
	}
	var prev *record.AdoptFile
	f, problem, err := record.AdoptFileRead(w)
	switch {
	case errors.Is(err, record.ErrAdoptFileAbsent):
	case err != nil:
		return base.Refuse(w, "%s: the declaration in place could not be read: %v", adoptProgram, err)
	case problem != nil:
		// The bound on how far ahead a floor may be set is judged first, as for a project with no declaration.
		if refusal := AdoptDeclareRefusal(sprint, current, nil, nil); refusal != "" {
			fmt.Fprintf(w.Stderr, "%s: REFUSED — %s\n", adoptProgram, refusal)
			return base.Result{Exit: 1}
		}
		fmt.Fprintf(w.Stderr, "%s: %s\n", adoptProgram, AdoptProblemLine(*problem))
		fmt.Fprintf(w.Stderr, "%s: the existing declaration is malformed; fix or delete it before declaring.\n", adoptProgram)
		return base.Result{Exit: 1}
	default:
		prev = &f
	}
	var retros []string
	if prev != nil {
		if retros, err = adoptRetros(w); err != nil {
			return base.Refuse(w, "%s: the retros on file could not be listed: %v", adoptProgram, err)
		}
	}
	if refusal := AdoptDeclareRefusal(sprint, current, prev, retros); refusal != "" {
		fmt.Fprintf(w.Stderr, "%s: REFUSED — %s\n", adoptProgram, refusal)
		return base.Result{Exit: 1}
	}
	sha := "no-git"
	if out := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"git", "rev-parse", "--short", "HEAD"}, Unset: adoptGitUnset}); out.Err == nil && out.Exit == 0 {
		if s := string(bytes.TrimRight(out.Stdout, "\n")); s != "" {
			sha = s
		}
	}
	if err := record.AdoptFileWrite(w, record.AdoptFile{Floor: sprint, Sha: sha, Rationale: AdoptRationale(sprint)}); err != nil {
		return base.Refuse(w, "%s: the declaration could not be written: %v", adoptProgram, err)
	}
	fmt.Fprintf(w.Stdout, "%s: declared — spec layer in force from sprint %s (at %s). Commit %s; the floor is auditable only once it is in history.\n", adoptProgram, sprint, sha, record.AdoptFileShown())
	return base.Result{}
}
