package state

import (
	"bytes"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// strategyWrite is one story to write: where its bytes are, links followed, and its mode.
type strategyWrite struct {
	Path, At string
	Data     []byte
	Mode     uint32
}

// StrategyBind is the verb: it writes each story's strategy table from its acceptance criteria, Kind and
// Resolves to empty. When the rows of any story cannot be derived, nothing is written. A story whose table
// cannot be written is refused and the others are written. Every write is decided before the first is made,
// and a story whose text would not change is not written.
func StrategyBind(w base.World, args []string) base.Result {
	s, end := strategyOpen(w, StrategyBindVerb, args, "")
	if end == nil {
		end = s.underived()
	}
	if end != nil {
		return *end
	}
	var (
		bad    []base.Finding
		writes []strategyWrite
	)
	for _, st := range s.Stories {
		if no := strategyUnbound(st.Path, st.Table); len(no) > 0 {
			bad = append(bad, no...)
			continue
		}
		old := s.Files[st.Path]
		text := strategyBound(old, st.Text, record.StrategyTableText(strategyDerive(s.Sprint, st, s.Counts)))
		if bytes.Equal(old, text) {
			continue
		}
		wr, err := strategyPlace(w, st.Path)
		if err != nil {
			return base.Refuse(w, "%s: nothing is written: %v", StrategyBindVerb, base.ShownName(err.Error()))
		}
		wr.Data = text
		writes = append(writes, wr)
	}
	var done []string
	for _, wr := range writes {
		if err := w.FS.WriteFile(wr.At, wr.Data, wr.Mode); err != nil {
			fmt.Fprintf(w.Stderr, "%s: %s: %v; written before it: %s\n", StrategyBindVerb, base.ShownName(wr.Path), base.ShownName(err.Error()), strings.Join(strategyShown(done), " "))
			return base.Result{Exit: 2, Findings: bad}
		}
		done = append(done, wr.Path)
	}
	if len(bad) > 0 {
		return *strategyRefused(StrategyOutcomeRefused, bad)
	}
	return base.Result{Values: map[string]string{"outcome": StrategyOutcomeBound}}
}

// strategyPlace finds the file a story's name leads to. One its owner may not write is an error, though a
// rename over it would work, and so is one in a directory its owner may not write, where the rename fails.
func strategyPlace(w base.World, path string) (wr strategyWrite, err error) {
	at, err := base.PhysicalPath(w.FS, w.Cwd, path)
	if err != nil {
		return wr, err
	}
	in, err := w.FS.Stat(at)
	if err != nil {
		return wr, err
	}
	if in.Mode&0o200 == 0 {
		return wr, fmt.Errorf("%s is read-only", base.ShownName(path))
	}
	dir := at[:strings.LastIndex(at, "/")+1]
	if in, err := w.FS.Stat(dir); err != nil {
		return wr, err
	} else if in.Mode&0o200 == 0 {
		return wr, fmt.Errorf("%s is in a read-only directory, %s", base.ShownName(path), base.ShownName(dir))
	}
	return strategyWrite{Path: path, At: at, Mode: in.Mode}, nil
}
