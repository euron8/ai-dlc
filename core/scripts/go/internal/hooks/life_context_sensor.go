package hooks

import (
	"fmt"
	"path/filepath"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

func init() {
	Attach("context-sensor", evStop, 1, lifeSensorCheck)
	Attach("context-sensor", evBatch, 1, lifeSensorCheck)
}

// lifeSensorCheck measures how full the lead's context is and tells it once for each band it enters. It never
// blocks, and says nothing when it has no reading.
func lifeSensorCheck(w base.World, p Payload) Answer {
	if p.AgentID != "" || p.TranscriptPath == "" || !lifeRegular(w, record.SnapshotPath(w)) {
		return Answer{}
	}
	st, err := w.FS.Stat(p.TranscriptPath)
	if err != nil || !st.IsRegular {
		return Answer{}
	}
	rules := lifeSensorRulesFrom(w.Env)
	bands, bandsErr := lifeBandValues()
	bands = lifeSensorBandsFrom(bands, w.Env)
	// A state that cannot be read is taken as none: the write below replaces it.
	prev, _, _ := record.StatefileSensorRead(w)
	if p.Event == evBatch && (bandsErr != nil || lifeSensorSkip(prev, st.Size, bands, rules)) {
		return Answer{}
	}
	usage, ok := lifeSensorReading(w, p.TranscriptPath, st.Size, rules.TailBytes)
	if !ok {
		return Answer{}
	}
	lifeArmLog(w, usage.Model)
	if usage.Tokens <= 0 {
		return Answer{}
	}
	if bandsErr != nil {
		fmt.Fprintln(w.Stderr, "ai-dlc-context-sensor: no reminder can be given: "+bandsErr.Error())
		return Answer{}
	}

	effective, modelMax, declared, source := lifeSensorWindow(w, p.SessionID, usage.Model)
	limits := lifeSensorLimitsFor(bands, effective)
	next, tell := lifeSensorStep(prev, lifeSensorLevel(limits, usage.Tokens, declared), usage.Tokens, rules)
	next.LastReadSize = record.StatefileKnown(st.Size)
	next.ModelFamily, next.WindowDeclared = record.WindowFamily(usage.Model), declared
	next.EffectiveWindow, next.WindowSource = record.StatefileKnown(effective), source
	if err := record.StatefileSensorWrite(w, next); err != nil {
		fmt.Fprintln(w.Stderr, "ai-dlc-context-sensor: the state was not written: "+err.Error())
		// Nothing remembers that the lead was told, so it is told at the end of a turn only.
		tell = tell && p.Event == evStop
	}
	if !tell {
		return Answer{}
	}
	text, _ := record.ProvenanceWrap(w, "ai-dlc-context-sensor", p.Event, lifeSensorText(next, limits, modelMax))
	return Answer{Context: text}
}

// lifeRegular says whether a plain file stands at path.
func lifeRegular(w base.World, path string) bool {
	st, err := w.FS.Stat(path)
	return err == nil && st.IsRegular
}

// lifeSensorReading is the newest reading of the lead's own turns, from the shortest tail that holds one. A
// reading that a compaction came after is none.
func lifeSensorReading(w base.World, transcript string, size, first int64) (record.TranscriptUsage, bool) {
	for _, tail := range []int64{first, 1 << 20, 4 << 20} {
		lines, _, err := record.TranscriptRead(w, transcript, record.TranscriptOptions{DropSidechain: true, Tail: tail})
		if err != nil {
			return record.TranscriptUsage{}, false
		}
		if u, ok := record.TranscriptUsageNewest(lines); ok {
			return u, !u.Compacted
		}
		if tail >= size {
			break
		}
	}
	return record.TranscriptUsage{}, false
}

// lifeSensorWindow is the window that the session compacts at: the model's own, or a smaller one that is set.
// declared is false when the model's window is only assumed.
func lifeSensorWindow(w base.World, session, model string) (effective, modelMax int64, declared bool, source string) {
	set := record.WindowSettings{
		Local:   filepath.Join(w.Root, ".claude", "settings.local.json"),
		Project: filepath.Join(w.Root, ".claude", "settings.json"),
	}
	if dir := w.Env("CLAUDE_CONFIG_DIR"); dir != "" {
		set.User = filepath.Join(dir, "settings.json")
	} else if home := w.Env("HOME"); home != "" {
		set.User = filepath.Join(home, ".claude", "settings.json")
	}
	m := record.WindowModelWindow(w, model, set.Local, set.Project)
	a := record.WindowResolve(w, session, set)
	modelMax, declared = m.Window, m.Declared
	if a.ModelMax > 0 {
		modelMax, declared = a.ModelMax, true
	}
	effective = modelMax
	if a.Known && a.Window >= 0 && a.Window < modelMax { // one below nothing is no window
		effective = a.Window
	}
	return effective, modelMax, declared, a.Source
}

// lifeArmLog records which model leads the sprint, once for each change of either.
func lifeArmLog(w base.World, model string) {
	path := record.OutputPath(w, "arm-log.jsonl")
	tail, err := w.FS.ReadTail(path, 64*1024)
	if err != nil && !base.NothingThere(err) {
		fmt.Fprintln(w.Stderr, "ai-dlc-context-sensor: the model log was not read: "+err.Error())
		return
	}
	text, err := w.FS.ReadFile(record.SnapshotPath(w))
	if err != nil {
		// With the sprint not known, a row would name a change that did not happen.
		if !base.NothingThere(err) {
			fmt.Fprintln(w.Stderr, "ai-dlc-context-sensor: the snapshot was not read, so the model log is as it was: "+err.Error())
		}
		return
	}
	sprint, _ := record.SnapshotSprintID(record.SnapshotParse(text))
	row := lifeArmRow(tail, model, sprint, record.StatefileStampTime(w.Now()))
	if row == nil {
		return
	}
	if err := w.FS.Append(path, row, 0o644); err != nil {
		fmt.Fprintln(w.Stderr, "ai-dlc-context-sensor: the model log was not written: "+err.Error())
	}
}

// lifeBandValues is the bands' defaults, as package checks holds them for the context window rule too. It is a
// variable for the tests alone. No setting is read here: lifeSensorBandsFrom reads each one by itself, so that
// one bad setting does not take the other values away.
var lifeBandValues = func() (lifeBands, error) {
	b, err := checks.WindowBandsRead(func(string) string { return "" })
	if err != nil {
		return lifeBands{}, err
	}
	return lifeBands{Reserve: b.Reserve,
		YellowPct: b.YellowPct, YellowMinLead: b.YellowMin, YellowMaxLead: b.YellowMax,
		RedPct: b.RedPct, RedMinLead: b.RedMin, RedMaxLead: b.RedMax,
		ImminentPct: b.ImminentPct, ImminentMinLead: b.ImminentMin, ImminentMaxLead: b.ImminentMax}, nil
}

// lifeBands is the sensor's three bands: a share of the window, held between two distances from the ceiling.
type lifeBands struct {
	Reserve                                    int64
	YellowPct, RedPct, ImminentPct             int64
	YellowMinLead, RedMinLead, ImminentMinLead int64
	YellowMaxLead, RedMaxLead, ImminentMaxLead int64
}
