package state

import (
	"fmt"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// RequirementsSealVerb records a seal row for each file the requirements bookkeeping rewrote.
const RequirementsSealVerb = "requirements seal"

// requirementsSealProgram is the program the rows name.
const requirementsSealProgram = "requirements-bookkeeping"

func init() {
	base.Register(base.Verb{Name: RequirementsSealVerb, Usage: "<file>...", Run: RequirementsSeal})
}

// RequirementsSeal reads each file once and records one row for the bytes it read. Every file is read before the
// first row is written, and each prints one line. Exit 0 a row for every file; 1 a file's bytes changed between
// the read and its row, and it has none; 2 usage, a file that cannot be read, or a row that was not recorded.
func RequirementsSeal(w base.World, args []string) base.Result {
	if len(args) == 0 {
		return base.Usage(w, RequirementsSealVerb)
	}
	shas := make([]string, len(args))
	for i, a := range args {
		path, err := base.PhysicalFile(w.FS, w.Cwd, a)
		if err != nil {
			return storyRefuse(w, "%s: no file %s: %v", RequirementsSealVerb, base.ShownName(a), err)
		}
		if st, err := w.FS.Stat(path); err != nil || !st.IsRegular {
			return storyRefuse(w, "%s: no file %s", RequirementsSealVerb, base.ShownName(a))
		}
		data, err := w.FS.ReadFile(path)
		if err != nil {
			return storyRefuse(w, "%s: %s cannot be read: %v", RequirementsSealVerb, base.ShownName(a), err)
		}
		shas[i] = seal.Sha(data)
	}
	res := base.Result{}
	for i, a := range args {
		// The file goes on under the name it was given: under the stored one the row would replace a row that refuses it.
		rec, err := seal.Record(w, record.OutputDir(w), requirementsSealProgram, shas[i], a)
		line, exit := requirementsSealAnswer(base.ShownName(a), shas[i], rec, err)
		out := w.Stdout
		if exit != 0 {
			out = w.Stderr
		}
		fmt.Fprintln(out, line)
		res.Exit = max(res.Exit, exit)
	}
	return res
}
