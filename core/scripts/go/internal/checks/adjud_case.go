package checks

import (
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// The files a caller may name in place of the project's own.
const (
	adjudSchemaEnv      = "AI_DLC_VERDICT_SCHEMA"
	adjudMapEnv         = "AI_DLC_ENFORCEMENT_MAP"
	adjudEscalationsEnv = "AI_DLC_ESCALATIONS"
	adjudMetricsEnv     = "AI_DLC_GATE_METRICS"
)

// The programs whose seal rows attest the records beside a verdict.
const (
	adjudSealSubjects = "gate-adjudication-subjects"
	adjudSealMerge    = "gate-adjudication-merge-subjects"
	adjudSealCarry    = "gate-adjudication-carry"
	adjudSealVerdict  = "validate-gate-adjudication"
)

// adjudCase is one gate type's question: the project, its map and schema, the checks that are escalated, and
// the tree whose records are read.
type adjudCase struct {
	w        base.World // the project
	state    base.World // rooted at the tree the pass's own records are in
	schema   record.AdjudSchema
	m        AdjudMap
	gate     string
	expected []string
}

func adjudOpenMap(w base.World) (record.AdjudSchema, AdjudMap, error) {
	s, err := record.AdjudSchemaRead(w, w.Env(adjudSchemaEnv))
	if err != nil {
		return s, AdjudMap{}, checksErrorf("the verdict schema cannot be read, and there is no built-in copy: %w", err)
	}
	m, err := AdjudReadMap(w, w.Env(adjudMapEnv))
	return s, m, err
}

func adjudOpen(w base.World, gateType string) (*adjudCase, error) {
	s, m, err := adjudOpenMap(w)
	if err != nil {
		return nil, err
	}
	c := &adjudCase{w: w, state: w, schema: s, m: m, gate: gateType}
	c.expected, err = AdjudEscalated(m, s, gateType)
	return c, err
}

// place roots the pass's records in the tree the verdict's path is in, and gives that path with its directory's
// links resolved. A verdict that is not directly in a tree's adjudication directory is an error: the ledgers
// that bind it are found from there, and none would read as "nothing was ever recorded". So is one whose path names a
// directory in one tree that is in another by a link, the adjudication directory's own or the state directory's: a
// row of a ledger is of one tree, and which tree the pass is of cannot be told.
func (c *adjudCase) place(path string) (string, error) {
	i := strings.LastIndexByte(path, '/')
	dir, name := path[:i+1], path[i+1:]
	if dir == "" {
		dir = "."
	}
	phys, err := checksAsked(c.w, c.w.Cwd, dir)
	if err != nil {
		return "", checksErrorf("the directory of %s cannot be read: %v", path, err)
	}
	if st, err := c.w.FS.Stat(phys); err != nil || !st.IsDir {
		return "", checksErrorf("the directory of %s is not there", path)
	}
	state := c.w
	state.Root = ""
	root, ok := strings.CutSuffix(phys, record.AdjudDir(state))
	if !ok || root == "" {
		return "", checksErrorf("%s is not directly in a project's %s", path, strings.TrimPrefix(record.AdjudDir(state), "/"))
	}
	asked := dir
	if asked[0] != '/' { // from the directory the caller stands in, whatever name it came there by
		here, err := base.PhysicalPath(c.w.FS, c.w.Cwd, ".")
		if err != nil {
			return "", checksErrorf("the working directory cannot be read: %v", err)
		}
		asked = here + "/" + asked
	}
	names := adjudClimbed(asked)
	for i, is := range []string{phys[:strings.LastIndexByte(phys, '/')], root} { // the state directory, and the tree
		above := "/" + strings.Join(names[:max(len(names)-1-i, 0)], "/")
		if same, err := c.w.FS.SameFile(above, is); err != nil || !same {
			return "", checksErrorf("the directory of %s is a link into another tree, %s", path, root)
		}
	}
	c.state.Root = root
	return phys + "/" + name, nil
}

func (c *adjudCase) stateDir() string { return record.OutputDir(c.state) }

// attested says whether the newest row a program left for a file records the bytes that are there now.
func (c *adjudCase) attested(program, path string) (ok bool, ts string, err error) {
	a, err := seal.ProgramRow(c.state, c.stateDir(), program, []string{path})
	if err != nil {
		return false, "", err
	}
	return len(a) == 1 && a[0].Status == seal.AttestAttested, a[0].Row.TS, nil
}

// seals leaves the program's row for the bytes it wrote. A row that could not be left is a note: the file then
// does not read as attested, and nothing is ever carried from it.
func (c *adjudCase) seals(program, path string, data []byte) {
	r, err := seal.Record(c.state, c.stateDir(), program, seal.Sha(data), path)
	if err == nil && r.Status == seal.RecordAppended {
		return
	}
	why := r.Reason
	switch {
	case err != nil:
		why = err.Error()
	case r.Status == seal.RecordMoved:
		why = "its bytes are no longer the ones written"
	}
	checksSay(c.w.Stderr, "NOTE: the program seal row for %s was not appended (%s); it will not read as attested\n", path, why)
}

// writeOnce writes one of the pass's records and leaves its seal row.
func (c *adjudCase) writeOnce(program, path string, data []byte) error {
	if err := record.AdjudWriteOnce(c.state, path, data); err != nil {
		return err
	}
	c.seals(program, path, data)
	return nil
}

// subject reads what the checks are judged over, for the sprint of a run record.
func (c *adjudCase) subject(sprint string, soft bool) *adjudSubject {
	return &adjudSubject{w: c.w, m: c.m, schema: c.schema.Path, gate: c.gate, sprint: sprint, soft: soft}
}

func (c *adjudCase) declared() []string { return adjudDeclared(c.m, c.expected, c.gate) }
