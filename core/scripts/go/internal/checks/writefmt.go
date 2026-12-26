package checks

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// WritefmtVerb holds the artifacts that sessions append to, to having a declared entry format that is still where
// the declaration says.
const WritefmtVerb = "check write-format"

func init() {
	base.Register(base.Verb{Name: WritefmtVerb, Usage: "[--report] [--max-undeclared <n>]", Run: WriteFormat})
}

// WriteFormat is the verb. An artifact with no declared format is counted and is a finding only above the ceiling
// --max-undeclared; --report names each. Exit 0; 0 with SKIP pre-adoption where the state paths are not declared
// yet; 1 a finding, a declaration of the state paths that does not say what it must included; 2 a file could not
// be read. Values, each a count: population, declared, undeclared (artifacts), skipped (formats whose part of the
// install is not there).
func WriteFormat(w base.World, args []string) base.Result {
	report, ceiling := false, -1
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--report":
			report = true
		case args[i] == "--max-undeclared" && i+1 < len(args) && writefmtCount(args[i+1]) >= 0:
			i++
			ceiling = writefmtCount(args[i])
		default:
			return base.Usage(w, WritefmtVerb)
		}
	}
	schema, err := record.StatefileSchemaRead(w)
	switch {
	case base.NothingThere(err):
		fmt.Fprintf(w.Stdout, "%s: EXAMINED NOTHING: the state paths are not declared in this tree yet; this is not a pass\n", WritefmtVerb)
		return base.Result{Status: "SKIP", Reason: "pre-adoption"}
	case errors.Is(err, record.StatefileMalformed):
		return base.Result{Exit: 1, Findings: []base.Finding{{Rule: "format-state-paths", Text: err.Error()}}}
	case err != nil:
		return base.Refuse(w, "%s: the state paths cannot be read: %v", WritefmtVerb, err)
	}
	var artifacts []string
	for _, e := range schema.Entries {
		if e.Inside && e.Tracked {
			artifacts = append(artifacts, e.Name)
		}
	}
	states := make([]writefmtState, len(writefmtRows))
	for i, r := range writefmtRows {
		if states[i], err = writefmtLook(w, r); err != nil {
			return base.Refuse(w, "%s: %s cannot be read: %v", WritefmtVerb, r.In, err)
		}
	}
	a := writefmtDecide(artifacts, writefmtRows, states, ceiling)
	fmt.Fprintf(w.Stdout, "%s: %d artifacts are kept and appended to: %d have a declared format that is there, %d have none; %d formats belong to a part of the install that is not there\n",
		WritefmtVerb, len(artifacts), len(a.Declared), len(a.Undeclared), a.Skipped)
	if report {
		for i, r := range writefmtRows {
			fmt.Fprintf(w.Stdout, "  %-10s %s in %s: %s\n", [...]string{"MISSING", "SKIP", "STALE", "declared"}[states[i]], r.Name, r.In, r.Anchor)
		}
		for _, n := range a.Undeclared {
			fmt.Fprintf(w.Stdout, "  %-10s %s\n", "UNDECLARED", base.ShownName(n))
		}
	}
	res := base.Result{Findings: a.Findings, Values: map[string]string{
		"population": strconv.Itoa(len(artifacts)),
		"declared":   strconv.Itoa(len(a.Declared)),
		"undeclared": strconv.Itoa(len(a.Undeclared)),
		"skipped":    strconv.Itoa(a.Skipped),
	}}
	if len(a.Findings) > 0 {
		res.Exit = 1
	}
	return res
}

// writefmtLook reads a row's file, where this layout has it.
func writefmtLook(w base.World, r writefmtRow) (writefmtState, error) {
	at, ok := base.InLayout(w.Layout, r.In)
	if !ok {
		return writefmtMissing, nil
	}
	is := func(p string, want func(base.Info) bool) (bool, error) {
		st, err := w.FS.Stat(w.Root + "/" + p)
		if base.NothingThere(err) {
			return false, nil
		}
		return err == nil && want(st), err
	}
	parts := strings.SplitN(at, "/", 3)
	part, err := is(parts[0]+"/"+parts[1], func(st base.Info) bool { return st.IsDir })
	if err != nil {
		return 0, err
	}
	if own := strings.SplitN(r.In, "/", 3); !part {
		// a project with a directory of the distribution's own name has that part, and not the file
		if part, err = is(own[0]+"/"+own[1], func(st base.Info) bool { return st.IsDir }); err != nil {
			return 0, err
		}
	}
	file, err := is(at, func(st base.Info) bool { return st.IsRegular })
	if err != nil {
		return 0, err
	}
	var body []byte
	if file {
		if body, err = w.FS.ReadFile(w.Root + "/" + at); err != nil {
			return 0, err
		}
	}
	return writefmtJudge(file, part, body, r.Anchor), nil
}

// writefmtCount is a count written in digits alone, or -1.
func writefmtCount(s string) int {
	if s == "" || strings.Trim(s, "0123456789") != "" {
		return -1
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return -1
	}
	return n
}
