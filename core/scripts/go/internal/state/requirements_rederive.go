package state

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/derive"
)

// RequirementsRederiveVerb rewrites the stale recorded outputs of documents with what their commands print now.
const RequirementsRederiveVerb = "requirements rederive"

// requirementsRederiveLimit is how long each pass over one file may take: the check, the commands, the re-check.
const requirementsRederiveLimit = 120 * time.Second

func init() {
	base.Register(base.Verb{Name: RequirementsRederiveVerb, Usage: "<file>...", Run: RequirementsRederive})
}

// requirementsRederiveFile is one document while it is rewritten. The exit function closes it: from then on the
// verb cannot write it, whatever it does, so the starting bytes the exit function put back stay.
type requirementsRederiveFile struct {
	path  string // with no link in it: the check, every write and the restore use this one path
	start []byte
	mode  uint32

	mu      sync.Mutex
	changed bool // the file may differ from its start
	closed  bool
}

var errRequirementsRederiveClosed = fmt.Errorf("the program is ending, and the file was put back as it was")

// write puts new bytes in the file, unless the exit function has run.
func (f *requirementsRederiveFile) write(fsys base.FS, data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return errRequirementsRederiveClosed
	}
	f.changed = true
	return fsys.WriteFile(f.path, data, f.mode)
}

// restore puts the starting bytes back if the file may have changed. final closes the file to the verb.
func (f *requirementsRederiveFile) restore(fsys base.FS, final bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = f.closed || final
	if !f.changed {
		return nil
	}
	if err := fsys.WriteFile(f.path, f.start, f.mode); err != nil {
		return err
	}
	f.changed = false
	return nil
}

// keep makes the rewrite final: the exit function leaves the file as it stands.
func (f *requirementsRederiveFile) keep() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return errRequirementsRederiveClosed
	}
	f.changed = false
	return nil
}

// RequirementsRederive gives every stale derived block of each file its command's present output, and keeps the
// result only when the whole file then checks; otherwise the file has its starting bytes again. Exit 0 every file
// checks; 1 a file is still stale (Values[RequirementsRederiveStaleKey]); 2 usage, no such file, one that holds a
// NUL byte, or a check or a command that did not run to completion.
func RequirementsRederive(w base.World, args []string) base.Result {
	if len(args) == 0 {
		return base.Usage(w, RequirementsRederiveVerb)
	}
	files := make([]*requirementsRederiveFile, len(args))
	for i, a := range args { // every file is found before any command runs
		path, err := base.PhysicalPath(w.FS, w.Cwd, a)
		if err != nil {
			return storyRefuse(w, "%s: no file %s: %v", RequirementsRederiveVerb, base.ShownName(a), err)
		}
		st, err := w.FS.Stat(path)
		if err != nil || !st.IsRegular {
			return storyRefuse(w, "%s: no file %s", RequirementsRederiveVerb, base.ShownName(a))
		}
		if st.Mode&0o222 == 0 {
			return storyRefuse(w, "%s: %s is not writable", RequirementsRederiveVerb, base.ShownName(a))
		}
		if _, err := requirementsRederiveRead(w, path); err != nil {
			return storyRefuse(w, "%s: %s: %v; nothing run or written", RequirementsRederiveVerb, base.ShownName(a), err)
		}
		files[i] = &requirementsRederiveFile{path: path, mode: st.Mode & 0o777}
	}
	res := base.Result{}
	var stale []string
	for i, f := range files {
		exit := requirementsRederiveOne(w, base.ShownName(args[i]), f)
		if exit == 1 {
			fmt.Fprintf(w.Stderr, "%s %s (restored)\n", RequirementsRederiveStale, base.ShownName(args[i]))
			stale = append(stale, args[i])
		}
		res.Exit = max(res.Exit, exit)
	}
	if len(stale) > 0 {
		res.Values = map[string]string{RequirementsRederiveStaleKey: strings.Join(stale, "\n")}
	}
	return res
}

// requirementsRederiveRead is a document with no NUL byte in it: the check reads past a fence that holds one.
func requirementsRederiveRead(w base.World, path string) ([]byte, error) {
	text, err := w.FS.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot be read: %v", err)
	}
	if bytes.IndexByte(text, 0) >= 0 {
		return nil, errors.New("holds a NUL byte")
	}
	return text, nil
}

// requirementsRederiveOne works on one file, shown to the caller as name, and answers its exit. The file has its
// starting bytes whenever the answer is not 0.
func requirementsRederiveOne(w base.World, name string, f *requirementsRederiveFile) (exit int) {
	fail := func(format string, a ...any) int {
		fmt.Fprintf(w.Stderr, "%s: %s: %s\n", RequirementsRederiveVerb, base.ShownName(name), fmt.Sprintf(format, storyShown(a)...))
		return 2
	}
	defer func() {
		if exit == 0 {
			return
		}
		if err := f.restore(w.FS, false); err != nil {
			exit = fail("the file was rewritten and could not be put back as it was: %v", err)
		}
	}()
	skip := func(line int, why string) {
		fmt.Fprintf(w.Stderr, "%s %s:%d %s\n", RequirementsRederiveSkipped, base.ShownName(name), line, base.ShownName(why))
	}
	check := func() derive.Report {
		return derive.Run(w, derive.Options{Targets: []string{f.path}, Deadline: w.Now().Add(requirementsRederiveLimit)})
	}

	var err error
	if f.start, err = requirementsRederiveRead(w, f.path); err != nil {
		return fail("%v", err)
	}
	rep := check()
	if why := requirementsRederiveUnrun(rep); why != "" {
		return fail("no verdict: %s", why)
	}
	// A block that cannot be read, or a command that may not run, leaves the file stale whatever else is
	// rewritten: each is named, and nothing is run or written.
	fences := requirementsRederiveFences(rep.Derivations)
	stages := map[int][]derive.Segment{}
	blocked := false
	for _, g := range rep.Grammar {
		skip(g.Line, g.Text)
		blocked = true
	}
	for _, fc := range fences {
		a := derive.Admit(w, "", fc.Command)
		switch {
		case a.Unrun != "":
			return fail("no verdict: the command at line %d could not be judged: %s", fc.Line, a.Unrun)
		case !a.Admitted:
			skip(fc.Line, "its command may not be run: "+a.Reason)
			blocked = true
		}
		stages[fc.Line] = a.Segments
	}
	if blocked {
		return 1
	}
	if len(fences) == 0 {
		return 0
	}

	w.AtExit(func(side base.World) {
		if err := f.restore(side.FS, true); err != nil {
			fmt.Fprintf(side.Stderr, "%s: %s: the file was rewritten and could not be put back as it was: %v\n", RequirementsRederiveVerb, base.ShownName(name), base.ShownName(err.Error()))
		}
	})
	deadline := w.Now().Add(requirementsRederiveLimit)
	text := f.start
	for _, fc := range fences {
		ran := derive.RunCommand(w, "", fc.Command, deadline)
		if ran.Unrun != "" {
			return fail("no verdict: the command at line %d did not run to completion: %s", fc.Line, ran.Unrun)
		}
		why := ran.Refused
		if why == "" {
			why = requirementsRederiveFailed(stages[fc.Line], ran.Status)
		}
		var next []byte
		if why == "" {
			next, why = requirementsRederiveRewrite(text, fc, ran.Output)
		}
		if why != "" {
			skip(fc.Line, why)
			blocked = true
		}
		if blocked { // the file stays as it began; the commands left are run only to name what else is wrong
			continue
		}
		if bytes.Equal(next, text) {
			continue
		}
		if err := f.write(w.FS, next); err != nil {
			return fail("cannot be written: %v", err)
		}
		text = next
	}
	if blocked {
		return 1
	}
	rep = check()
	if why := requirementsRederiveUnrun(rep); why != "" {
		return fail("no verdict on the rewritten file, so it was put back as it was: %s", why)
	}
	if rep.Outcome != derive.OutcomeReproduce {
		return 1
	}
	if err := f.keep(); err != nil {
		return fail("%v", err)
	}
	for _, fc := range fences {
		fmt.Fprintf(w.Stdout, "%s %s:%d\n", RequirementsRederiveDone, base.ShownName(name), fc.Line)
	}
	return 0
}
