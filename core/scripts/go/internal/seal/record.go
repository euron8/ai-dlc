package seal

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

func init() {
	base.Register(base.Verb{Name: RecordVerb, Usage: "<program> <sha256> <file>", Run: runRecord})
}

// recordPlace is the state directory a row is appended under, or the reason nothing can be recorded there.
func recordPlace(w base.World, state string) (place, Recorded, error) {
	p, err := stateOf(w, state)
	if err != nil {
		return p, Recorded{}, err
	}
	if !p.exists {
		return p, notRecorded("the state directory %s does not exist", state), nil
	}
	dir, err := isDir(w, p.phys+"/"+planningName)
	if err != nil {
		return p, Recorded{}, fault(CauseEnvironment, "the %s directory of %s cannot be looked at: %v", planningName, state, err)
	}
	if !dir {
		return p, notRecorded("%s holds no %s directory, so it is not a pipeline state directory", state, planningName), nil
	}
	return p, Recorded{}, nil
}

// appendRow adds the row. A ledger whose last line has no line end gets one first: the row would otherwise be
// written onto that line, and neither could be read.
func appendRow(p place, row record.ArtifactSeal) (Recorded, error) {
	if odd := oddPath(row.Path); odd != "" {
		return Recorded{}, oddName(row.Path, odd)
	}
	if odd := oddPath(row.Root); odd != "" {
		return Recorded{}, fault(CauseUsage, "the tree %q holds %s, so no seal row can be told to be that tree's; no row was recorded", row.Root, odd)
	}
	path := record.ArtifactLedgerPath(p.world)
	was, err := p.world.FS.ReadFile(path)
	if err != nil && !base.NothingThere(err) {
		return Recorded{}, fault(CauseLedger, "the write ledger %s cannot be read, so no row was appended: %v", path, err)
	}
	if len(was) > 0 && was[len(was)-1] != '\n' {
		if err := p.world.FS.Append(path, []byte("\n"), 0o644); err != nil {
			return Recorded{}, fault(CauseLedger, "the last line of %s has no line end and none could be written: %v", path, err)
		}
	}
	if err := record.ArtifactSealAppend(p.world, row); err != nil {
		return Recorded{}, fault(CauseLedger, "the row could not be appended to %s: %v", record.ArtifactLedgerPath(p.world), err)
	}
	return Recorded{Status: RecordAppended}, nil
}

// Record appends one program row for a file under the state directory, and only when the file's bytes on
// disk ARE the hash given: a program passes the hash of the bytes it wrote, so a write that lands between
// its own write and this row is never sealed as the program's. The file is read once. The file need not be
// in the sealed set: a program's row on its own output is that output's attestation. It starts no command,
// takes no lock and does not sleep, so a caller may use it where an exit function also runs. A review shard
// is outside every state directory: ReviewLocate places it, RecordReview records it.
func Record(w base.World, state, program, sha, file string) (Recorded, error) {
	if err := recordArgs(program, sha); err != nil {
		return Recorded{}, err
	}
	p, rec, err := recordPlace(w, state)
	if err != nil || rec.Status != "" {
		return rec, err
	}
	phys, named, err := physicalNamed(w, file)
	if err != nil {
		return Recorded{}, fault(CauseEnvironment, "%s cannot be placed: %v", file, err)
	}
	// The row carries the names the file was asked for: under the stored ones it would replace a row that
	// refuses the file.
	rel, ok := under(named, p.named)
	if !ok {
		return notRecorded("%s is not under the state directory %s", file, state), nil
	}
	_, have, _, err := hashFile(w, phys)
	if err != nil {
		return Recorded{}, err
	}
	if have != sha {
		return Recorded{Status: RecordMoved, Have: have}, nil
	}
	return appendRow(p, programSeal(p.name+"/"+rel, p.rootAs, program, sha, ""))
}

// RecordReview appends one program row for a review shard that ReviewLocate has placed, under the same rule
// as Record: only when the shard's bytes are the hash given. state must be the main checkout's state
// directory, the one the place names. Like Record it starts no command, takes no lock and does not sleep.
func RecordReview(w base.World, state, program, sha string, loc ReviewPlace) (Recorded, error) {
	if err := recordArgs(program, sha); err != nil {
		return Recorded{}, err
	}
	p, rec, err := recordPlace(w, state)
	if err != nil || rec.Status != "" {
		return rec, err
	}
	if !SealedReview(loc.Rel) || loc.storedOnly {
		return notRecorded("%s is %s under its worktree root, which is no review shard", loc.File, loc.Rel), nil
	}
	_, main, err := base.PhysicalPathAsked(w.FS, w.Cwd, loc.State)
	if err != nil && !base.NothingThere(err) {
		return Recorded{}, fault(CauseEnvironment, "the state directory %s of %s does not resolve: %v", loc.State, loc.File, err)
	}
	if err != nil || main != p.named {
		return Recorded{}, fault(CauseUsage, "%s is a review shard whose ledger is under %s, not under %s; no row was recorded", loc.File, loc.State, state)
	}
	data, have, _, err := hashFile(w, loc.File)
	if err != nil {
		return Recorded{}, err
	}
	if have != sha {
		return Recorded{Status: RecordMoved, Have: have}, nil
	}
	rel, top := loc.asked()
	return appendRow(p, programSeal(rel, top, program, sha, reviewBodyHash(data)))
}

// RecordFor appends one program row for a file that stands outside the state directory and has a row in its
// ledger: a file of another worktree, written by a session of this checkout. like is that row, as NewestRow gave it, and the
// new row names the file as like does, so it is the newest of the same file. Like Record it takes only the bytes
// the hash is of, starts no command, takes no lock and does not sleep. A row that opens another file records nothing.
func RecordFor(w base.World, state, program, sha, file string, like record.ArtifactSeal) (Recorded, error) {
	if err := recordArgs(program, sha); err != nil {
		return Recorded{}, err
	}
	p, rec, err := recordPlace(w, state)
	if err != nil || rec.Status != "" {
		return rec, err
	}
	if !strings.HasPrefix(like.Root, "/") {
		return notRecorded("the row of %s names no tree by its whole path", file), nil
	}
	phys, err := base.PhysicalPath(w.FS, w.Cwd, file)
	if err != nil {
		return Recorded{}, fault(CauseEnvironment, "%s cannot be placed: %v", file, err)
	}
	opens, err := base.PhysicalPath(w.FS, w.Cwd, strings.TrimRight(like.Root, "/")+"/"+like.Path)
	if err != nil {
		return Recorded{}, fault(CauseEnvironment, "the file of the row of %s cannot be placed: %v", file, err)
	}
	if opens != phys {
		return notRecorded("the row given for %s is of another file, %s", file, opens), nil
	}
	_, have, _, err := hashFile(w, phys)
	if err != nil {
		return Recorded{}, err
	}
	if have != sha {
		return Recorded{Status: RecordMoved, Have: have}, nil
	}
	return appendRow(p, programSeal(like.Path, like.Root, program, sha, ""))
}

// RecordTool appends the row for a write an agent's or the session's tool made, when the file is in one of
// the two sealed sets; any other write leaves no row. state is the session's own state directory, which
// need not exist yet. A review shard's row goes into this ledger with the shard's own worktree as its root.
// It never panics, and the only commands it starts are git's two placement questions, each bounded: the
// recording check must not be able to stop or hold a tool call. A file that does not exist leaves no row;
// one that cannot be placed for any other reason is a Fault.
func RecordTool(w base.World, state string, t ToolWrite) (rec Recorded, err error) {
	defer func() {
		if p := recover(); p != nil {
			rec, err = Recorded{}, fault(CauseEnvironment, "the seal row could not be taken: %v", p)
		}
	}()
	if !sealingTool(t.Tool) || t.FilePath == "" {
		return notRecorded("not a write of a file by Write, Edit or MultiEdit"), nil
	}
	p, err := stateOf(w, state)
	if err != nil {
		return Recorded{}, err
	}
	file := t.FilePath
	if strings.HasSuffix(file, "/") {
		return notRecorded("%s names a directory, and no tool writes one", t.FilePath), nil
	}
	if !strings.HasPrefix(file, "/") {
		file = strings.TrimRight(p.rootAs, "/") + "/" + file // the project the state directory resolves into
	}
	// One path decides everything: the file with no link in its directory, which is the file the tool's
	// write reached and the path `seal check` looks a row up by. Its bytes are hashed, the sealed set is
	// judged on it and the row carries it. A path spelled through a link is recorded as the file it is. Every
	// name is taken as it was asked for: a row under the stored names of a file asked for by others would
	// replace one that refuses it.
	phys, named, perr := physicalNamed(w, file)
	if perr != nil {
		if errors.Is(perr, fs.ErrNotExist) {
			return notRecorded("%s cannot be placed: %v", t.FilePath, perr), nil
		}
		return Recorded{}, fault(CauseEnvironment, "%s cannot be placed, so no seal row was taken: %v", t.FilePath, perr)
	}
	if looksReview(phys) || looksReview(named) {
		return recordToolReview(w, p, file, t)
	}
	rel, root, ok := normPath(named, p.name, p.named)
	if !ok || !Sealed(rel[len(p.name)+1:]) {
		return notRecorded("%s is not under seal", t.FilePath), nil
	}
	_, have, _, err := hashFile(w, phys)
	if err != nil {
		return Recorded{}, err
	}
	if have == "" {
		return notRecorded("%s is not a file that is there", phys), nil
	}
	if _, own := under(named, p.named); own {
		root = p.rootAs // the session's own state directory: the root Record gives and Check looks under
	}
	return appendRow(p, toolSeal(rel, toolRoot(root), t, have, ""))
}

func recordToolReview(w base.World, p place, file string, t ToolWrite) (Recorded, error) {
	loc, unresolved, err := reviewLocate(w, file)
	if unresolved {
		return Recorded{}, err
	}
	if err != nil {
		return notRecorded("%v", err), nil
	}
	if !SealedReview(loc.Rel) || loc.storedOnly {
		return notRecorded("%s is not under seal", t.FilePath), nil
	}
	data, have, _, err := hashFile(w, loc.File)
	if err != nil {
		return Recorded{}, err
	}
	if have == "" {
		return notRecorded("%s is not a file that is there", file), nil
	}
	rel, top := loc.asked()
	return appendRow(p, toolSeal(rel, top, t, have, reviewBodyHash(data)))
}

// runRecord is `seal record <program> <sha256> <file>`: exit 0 one row appended, 1 the bytes on disk are
// not that hash (no row), 2 nothing could be recorded.
func runRecord(w base.World, args []string) base.Result {
	if len(args) != 3 {
		res := base.Usage(w, RecordVerb)
		res.Values = map[string]string{"cause": CauseUsage}
		return res
	}
	program, sha, file := args[0], args[1], args[2]
	state := record.OutputDir(w)
	rec, err := Record(w, state, program, sha, file)
	if err == nil && rec.Status == RecordNotRecorded {
		if phys, named, perr := physicalNamed(w, file); perr == nil && (looksReview(phys) || looksReview(named)) {
			var loc ReviewPlace
			if loc, err = ReviewLocate(w, file); err == nil {
				rec, err = RecordReview(w, state, program, sha, loc)
			}
		}
	}
	switch {
	case err != nil:
		return refused(w, err)
	case rec.Status == RecordNotRecorded:
		return refused(w, fault(CauseUsage, "no row was recorded: %s", rec.Reason))
	case rec.Status == RecordMoved:
		return base.Result{Exit: 1, Findings: []base.Finding{{Rule: "seal", Path: file, Text: fmt.Sprintf(
			"is %s on disk, not the %s %s%s wrote; no row was recorded", orWord(rec.Have, "<unreadable>"), sha, ProgramActor, program)}}}
	}
	return base.Result{}
}
