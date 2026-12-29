package gate

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// steps is what a close writes and judges, in order. Each step finds out for itself what an earlier close of the
// same nonce already wrote, so the sequence may be cut after any of them and run again whole. The metrics stand
// before the log: a log that holds the nonce then never hides that they are missing.
func (p *closePass) steps() []func() *closeStop {
	return []func() *closeStop{p.snapshot, p.weigh, p.evidence, p.writeMetrics, p.writeLog, p.writeLedger, p.checkpoint}
}

// closeSaid is all a rule's run said, on one line.
func closeSaid(r ruleRun, between string) string {
	var out []string
	for _, l := range r.Lines {
		if l = trimBlanks(l); l != "" {
			out = append(out, l)
		}
	}
	return clip(oneLine(strings.Join(out, between)), 300)
}

// snapshot records the gate in the snapshot, with the sensor's reading, in one write.
func (p *closePass) snapshot() *closeStop {
	if p.snapped {
		return nil
	}
	r := runRule(p.w, record.SnapshotUpdate, append([]string{"--gate-passed", p.run.Gate, p.run.Nonce, p.run.TS, p.run.Step}, p.reminders...))
	_, exit := closeRunWrong(r)
	if exit == 0 {
		if says := r.Result.Values[record.SnapshotUnrecordedKey]; says != "" {
			fmt.Fprintln(p.w.Stderr, says)
		}
		return nil
	}
	stop := &closeStop{ID: "14", Exit: exit, Why: "snapshot update refused: " + closeSaid(r, " ") + " " + r.Panic, Fix: "repair what it names;"}
	if r.Result.Values[record.SnapshotRefusedKey] == record.SnapshotRefusedBudget {
		stop.Fix = "moving every activity entry that may move would not bring the snapshot under its ceiling: trim other sections with --move-to-history;"
	}
	return stop
}

// weigh has the budget rule judge the snapshot, and keeps what it said for the gate log.
func (p *closePass) weigh() *closeStop {
	r := runRule(p.w, ruleFuncs[ruleBudget], []string{"--only", record.SnapshotName})
	// The rule measures every file of the snapshot's name. The log cites the project's own, and no long path of another
	// pushes its figure out of the cut.
	said, own := r, strings.TrimPrefix(record.SnapshotPath(p.w), p.w.Root+"/")
	said.Lines = slices.DeleteFunc(slices.Clone(r.Lines), func(l string) bool {
		return !slices.ContainsFunc(base.FieldsBlank(l), func(f string) bool { return strings.TrimSuffix(f, ":") == own })
	})
	p.budget = closeSaid(said, " / ")
	if why, exit := closeRunWrong(r); exit != 0 {
		return &closeStop{ID: "14", Exit: exit, Why: "the snapshot did not pass its budget rule: " + why, Fix: "trim the snapshot to its budget;"}
	}
	return nil
}

// evidence makes the gate log's entry and has the evidence rule judge the log as it will stand with it.
func (p *closePass) evidence() *closeStop {
	if p.logged {
		return nil
	}
	data, err := p.w.FS.ReadFile(record.SnapshotPath(p.w))
	if err != nil {
		return closeCannot("the pipeline snapshot cannot be read: %v", err)
	}
	entry := []byte(closeEntry(closeEntryFacts{Run: p.run, Rows: p.rows, Titles: p.titles, Stories: p.stories,
		Snap: record.SnapshotParse(data), Budget: p.budget, Later: p.later}))
	have, _, err := record.GatelogRead(p.w)
	if err != nil {
		return closeCannot("the gate log cannot be read: %v", err)
	}
	add, err := record.GatelogJoin(have, entry)
	if err != nil {
		return closeCannot("%v", err)
	}
	r, err := p.judgeCandidate(append(append([]byte{}, have...), add...))
	if err != nil {
		return closeCannot("the candidate of the gate log: %v", err)
	}
	if why, exit := closeRunWrong(r); exit != 0 {
		return &closeStop{ID: "15", Exit: exit, Why: "the evidence rule did not pass the entry: " + why, Fix: "the snapshot check's row must carry the budget rule's figure;"}
	}
	p.entry = entry
	return nil
}

func closeCannot(format string, a ...any) *closeStop {
	return &closeStop{Exit: 2, Why: fmt.Sprintf(format, a...)}
}

// closeTemp is a file that must be gone when the close ends, by a signal too: once the exit function has removed
// it, it is not written again.
type closeTemp struct {
	mu    sync.Mutex
	ended bool
	path  string
}

func (t *closeTemp) write(w base.World, data []byte) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ended {
		return errors.New("the close was ended by a signal")
	}
	return w.FS.WriteFile(t.path, data, 0o644)
}

func (t *closeTemp) remove(w base.World) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.ended = true
	return w.FS.Remove(t.path)
}

// judgeCandidate has the evidence rule judge a log's bytes in a file of ours beside the log, which no reader of
// gate logs looks for, and removes it.
func (p *closePass) judgeCandidate(data []byte) (r ruleRun, err error) {
	dir := filepath.Dir(record.GatelogPath(p.w))
	if err := p.w.FS.Mkdir(dir, 0o755); err != nil {
		return r, err
	}
	temp := &closeTemp{path: dir + "/.gate-log.candidate." + strconv.Itoa(p.w.Pid)}
	p.w.AtExit(func(x base.World) { _ = temp.remove(x) })
	defer func() { err = errors.Join(err, temp.remove(p.w)) }()
	if err := temp.write(p.w, data); err != nil {
		return r, err
	}
	return runRule(p.w, ruleFuncs[ruleLogEvidence], []string{temp.path}), nil
}

// writeMetrics adds the gate's metrics rows that are not there yet. The look and the write are one step under the
// log's lock, so a gate closed twice at once has its rows once.
func (p *closePass) writeMetrics() *closeStop {
	if err := p.w.FS.Mkdir(filepath.Dir(record.GatelogPath(p.w)), 0o755); err != nil {
		return closeCannot("the gate metrics could not be written: %v", err)
	}
	unlock, err := p.w.Lock(record.GatelogLock(p.w))
	if err != nil {
		return closeCannot("the gate metrics could not be written: %v", err)
	}
	defer unlock()
	have, _, err := record.GatelogMetricsRead(p.w)
	if err == nil {
		err = record.GatelogMetricsAppend(p.w, closeMetricsMissing(p.metrics, have))
	}
	if err != nil {
		return closeCannot("the gate metrics could not be written: %v", err)
	}
	return nil
}

// writeLog adds the gate's entry to the gate log.
func (p *closePass) writeLog() *closeStop {
	if p.logged {
		return nil
	}
	if _, err := record.GatelogAppendOnce(p.w, p.run.Nonce, p.entry); err != nil {
		return closeCannot("the gate log could not be written: %v", err)
	}
	return nil
}

// writeLedger records the rows close and the adjudicator answered.
func (p *closePass) writeLedger() *closeStop {
	ledger, err := record.CheckpointRows(p.w, p.run.Nonce)
	if err != nil {
		return closeCannot("the ledger cannot be read, so no row of it is written: %v", err)
	}
	for _, r := range closeLedgerWants(p.rows, ledger) {
		if _, _, err := record.CheckpointRecord(p.w, p.run.Nonce, r.ID, r.Verdict, r.Note); err != nil {
			return closeCannot("row %s could not be recorded %s in the ledger: %v", r.ID, r.Verdict, err)
		}
	}
	return nil
}

// checkpoint closes the gate.
func (p *closePass) checkpoint() *closeStop {
	if err := record.CheckpointCloseGate(p.w, p.run.Nonce); err != nil {
		return closeCannot("the checkpoint could not be closed: %v", err)
	}
	return nil
}
