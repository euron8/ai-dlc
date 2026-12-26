package checks

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

func init() {
	base.Register(base.Verb{Name: SpecShapeFileVerb, Usage: "<SPEC.md>", Run: SpecShapeFile})
	base.Register(base.Verb{Name: SpecShapeSprintVerb, Usage: "<N> <step.md>", Run: SpecShapeSprint})
}

// specShapeName is the name a specification has inside its directory.
const specShapeName = "SPEC" + ".md"

// specShapeDir is a sprint's specification directory, from the project's root.
func specShapeDir(sprint string) string { return record.OutputName + "/" + "specs" + "/s" + sprint }

// specShapeLint reads one file and prints what its reading gives.
func specShapeLint(w base.World, path string) base.Result {
	st, err := w.FS.Stat(path)
	if err != nil || !st.IsRegular {
		return base.Refuse(w, "ERROR: validate-spec-shape: cannot read %s", base.ShownName(path))
	}
	text, err := anchorText(w, path)
	if err != nil {
		return base.Refuse(w, "ERROR: validate-spec-shape: cannot read %s: %v", base.ShownName(path), err)
	}
	rep := SpecShapeLint(base.ShownName(path), text)
	if rep.Refusal != "" {
		return base.Refuse(w, "%s", rep.Refusal)
	}
	for _, l := range SpecShapeLines(base.ShownName(path), rep) {
		fmt.Fprintln(w.Stdout, l)
	}
	if rep.Findings != nil {
		return base.Result{Exit: 1}
	}
	return base.Result{}
}

// SpecShapeFile is `check spec-shape file <SPEC.md>`: the shape of one specification, named from where the
// caller stands. Exit 0 clean, warnings may print; Exit 1 with the findings; Exit 2 when the file cannot be
// read, a code fence is never closed, or it has no capabilities heading or no capability block.
func SpecShapeFile(w base.World, args []string) base.Result {
	if len(args) != 1 || args[0] == "" || strings.HasPrefix(args[0], "-") {
		return base.Usage(w, SpecShapeFileVerb)
	}
	return specShapeLint(w, args[0])
}

// SpecShapeSprint is `check spec-shape sprint <N> <step.md>`: the shape of the sprint's one specification.
// With no specification directory for the sprint: Exit 0, SKIP `not-yet-authored`, at an opening planning
// step; Exit 1 at any other step. Exit 1 too for a directory holding no specification; Exit 2 for one
// holding more than one, and when the step cannot be classified.
func SpecShapeSprint(w base.World, args []string) base.Result {
	if len(args) != 2 {
		return base.Usage(w, SpecShapeSprintVerb)
	}
	sprint, step := args[0], args[1]
	if !specShapeDigits(sprint) {
		return base.Refuse(w, "ERROR: the sprint must be digits, got: %s", base.ShownName(sprint))
	}
	if !SpecShapeStepName(step) {
		return base.Refuse(w, "ERROR: the gate step must be a step file basename (<name>.md), got: %s", base.ShownName(step))
	}
	specs := w.Root + "/" + specShapeDir(sprint) + "/"

	st, err := w.FS.Stat(strings.TrimSuffix(specs, "/"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return base.Refuse(w, "ERROR: %s could not be looked at: %v", base.ShownName(specs), err)
	}
	if err != nil || !st.IsDir {
		opening, err := CoverageOpeningSteps(w)
		if err != nil {
			return base.Refuse(w, "ERROR: %s is absent and the gate step %s cannot be classified: %v", base.ShownName(specs), step, err)
		}
		for _, o := range opening {
			if o == step {
				fmt.Fprintf(w.Stdout, "NOT-YET-AUTHORED: %s is not owed at the opening planning gate (%s)\n", base.ShownName(specs), step)
				return base.Result{Status: "SKIP", Reason: "not-yet-authored"}
			}
		}
		fmt.Fprintf(w.Stderr, "FAIL: %s is absent at %s, which is not an opening planning step.\n", base.ShownName(specs), step)
		fmt.Fprintln(w.Stderr, "      Author this sprint's kernel with bmad-spec.")
		return base.Result{Exit: 1}
	}

	names, err := w.FS.ReadDir(specs)
	if err != nil {
		return base.Refuse(w, "ERROR: %s could not be listed: %v", base.ShownName(specs), err)
	}
	var found []string
	for _, n := range names {
		if strings.HasPrefix(n, ".") {
			continue
		}
		p := specs + n + "/" + specShapeName
		there, err := specFile(w, p)
		if err != nil {
			return base.Refuse(w, "ERROR: %s could not be looked at: %v", base.ShownName(p), err)
		}
		if there {
			found = append(found, p)
		}
	}
	switch len(found) {
	case 0:
		fmt.Fprintf(w.Stderr, "FAIL: %s holds no */%s at %s. Author this sprint's kernel with bmad-spec.\n", base.ShownName(specs), specShapeName, step)
		return base.Result{Exit: 1}
	case 1:
		return specShapeLint(w, found[0])
	}
	return base.Refuse(w, "ERROR: %s holds %d */%s files; the gate form requires exactly one.", base.ShownName(specs), len(found), specShapeName)
}
