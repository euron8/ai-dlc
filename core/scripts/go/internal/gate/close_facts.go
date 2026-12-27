package gate

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

// closeStepDist is the gates' step file; the project's own entries are named from the directory above its own.
const closeStepDist = "core/skills/ai-dlc/steps/gate-validation.md"

// facts reads what the writes need, before the first of them. Anything that cannot be read stops the close.
func (p *closePass) facts() *closeStop {
	w, run := p.w, p.run

	data, err := w.FS.ReadFile(record.SnapshotPath(w))
	if errors.Is(err, fs.ErrNotExist) {
		return &closeStop{ID: "14", Exit: 1, Why: "there is no pipeline snapshot at " + base.ShownName(record.SnapshotPath(w)),
			Fix: "put it back, or start one with " + Command(record.SnapshotUpdateVerb, "--init", "<step file>", "<sprint>") + ";"}
	}
	if err != nil {
		return closeCannot("the pipeline snapshot cannot be read: %v", err)
	}
	snap := record.SnapshotParse(data)
	log, _, err := record.GatelogRead(w)
	if err != nil {
		return closeCannot("the gate log cannot be read: %v", err)
	}
	ledger, err := w.FS.ReadFile(record.GatelogMetricsPath(w))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return closeCannot("the gate metrics cannot be read: %v", err)
	}
	have, _ := record.GatelogMetricsParse(ledger)
	sensor, there, err := record.StatefileSensorRead(w)
	if err != nil {
		return closeCannot("the context sensor's state cannot be read: %v", err)
	}
	p.reminders = closeReminders(sensor, there, snap)

	m, err := checks.AdjudReadMap(w, "")
	if err != nil {
		return closeCannot("%v", err)
	}
	p.titles = map[string]string{}
	for _, u := range m.NonCatalogUnits {
		p.titles[u.ID] = u.Title
	}
	for _, c := range m.Checks {
		p.titles[c.ID] = c.Title
	}

	head := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"git", "rev-parse", "--verify", "HEAD"}, Unset: base.GitVars()})
	sha := strings.TrimSuffix(string(head.Stdout), "\n")
	if head.Err != nil || head.Exit != 0 || !closeIsSha(sha) {
		return closeCannot("the project's commit cannot be read (git exit %d, %v): %s", head.Exit, head.Err, oneLine(string(head.Stderr)))
	}
	sizes, err := p.sizes()
	if err != nil {
		return closeCannot("%v", err)
	}
	if p.stories, err = p.storyStates(); err != nil {
		return closeCannot("%v", err)
	}
	p.metrics = closeMetrics(run, p.rows, p.titles, sizes, sha)

	// The snapshot is written first, so a log or metrics that hold this gate say that it was written, and a
	// second write would set the position back when another gate has passed since.
	logged, wrong := closeLogged(log, run.Nonce)
	if wrong != "" {
		return closeCannot("the gate log %s: %s", base.ShownName(record.GatelogPath(w)), wrong)
	}
	p.logged = logged
	recorded := p.logged || len(closeMetricsMissing(p.metrics, have)) < len(p.metrics) ||
		record.SnapshotGateRecorded(snap, run.Gate, run.TS, run.Nonce)
	p.later = !recorded && closePassedSince(snap, run.TS, w.Now().UTC().Format("2006-01-02T15:04:05Z"))
	p.snapped = recorded || p.later
	return nil
}

// sizes is the size of each check's text: its span of the step file in characters, or its entry in bytes.
func (p *closePass) sizes() (map[string]int, error) {
	rel, ok := base.InLayout(p.w.Layout, closeStepDist)
	if !ok {
		return nil, errors.New("the gates' step file has no place in this layout")
	}
	file := p.w.Root + "/" + rel
	text, err := p.w.FS.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("the gates' step file cannot be read: %w", err)
	}
	sizes := closeSpanSizes(string(text))
	for _, e := range p.run.Ext {
		st, err := p.w.FS.Stat(strings.TrimSuffix(file, "steps/gate-validation.md") + e.Entry)
		if err != nil {
			return nil, fmt.Errorf("the entry of the project's own check %s cannot be read: %w", e.ID, err)
		}
		sizes[e.ID] = int(st.Size)
	}
	return sizes, nil
}

// storyStates is the status of each of the gate's stories. A story whose file is gone is left out.
func (p *closePass) storyStates() (out []record.GatelogStory, err error) {
	for _, path := range p.run.Stories {
		data, err := p.w.FS.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("the story %s cannot be read: %w", base.ShownName(path), err)
		}
		state, _, ok, err := record.SprintStoryFileStatus(p.w, string(data))
		if err != nil {
			return nil, fmt.Errorf("the story %s cannot be judged: %w", base.ShownName(path), err)
		}
		if !ok {
			state = "absent"
		}
		out = append(out, record.GatelogStory{Story: strings.TrimSuffix(path[strings.LastIndexByte(path, '/')+1:], ".md"), State: state})
	}
	return out, nil
}
