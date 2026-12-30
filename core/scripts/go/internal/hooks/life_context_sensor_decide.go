package hooks

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// lifeSensorRules is when the sensor reads again and when it repeats itself.
type lifeSensorRules struct {
	RecurTokens, RecurTurns int64 // the same level is told again after this much growth, or this many readings
	ResetDrop               int64 // a drop larger than this means that the context was cleared or compacted
	ThrottleBytes           int64 // inside a turn the transcript is read again after growing by this much
	RelaxTokens             int64 // this near to the next band, every call reads
	TailBytes               int64 // the first and smallest tail of the transcript that is read
}

// lifeSensorSet is a setting's number, or def when it is not one.
func lifeSensorSet(value string, def int64) int64 {
	if value == "" || strings.Trim(value, "0123456789") != "" {
		return def
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return def
	}
	return n
}

func lifeSensorRulesFrom(env func(string) string) lifeSensorRules {
	set := func(name string, def int64) int64 { return lifeSensorSet(env("AI_DLC_SENSOR_"+name), def) }
	r := lifeSensorRules{
		RecurTokens:   set("RECUR_TOKENS", 50000),
		RecurTurns:    set("RECUR_TURNS", 20),
		ResetDrop:     set("RESET_DROP", 50000),
		ThrottleBytes: set("THROTTLE_BYTES", 512*1024),
		RelaxTokens:   set("RELAX_TOKENS", 90000),
		TailBytes:     set("TAIL_BYTES", 256*1024),
	}
	if r.TailBytes == 0 {
		r.TailBytes = 256 * 1024
	}
	return r
}

// lifeSensorBandsFrom is the bands with each number that the environment sets put in its place.
func lifeSensorBandsFrom(b lifeBands, env func(string) string) lifeBands {
	for name, to := range map[string]*int64{
		"RESERVE":    &b.Reserve,
		"YELLOW_PCT": &b.YellowPct, "YELLOW_MIN_LEAD": &b.YellowMinLead, "YELLOW_MAX_LEAD": &b.YellowMaxLead,
		"RED_PCT": &b.RedPct, "RED_MIN_LEAD": &b.RedMinLead, "RED_MAX_LEAD": &b.RedMaxLead,
		"IMMINENT_PCT": &b.ImminentPct, "IMMINENT_MIN_LEAD": &b.ImminentMinLead, "IMMINENT_MAX_LEAD": &b.ImminentMaxLead,
	} {
		*to = lifeSensorSet(env("AI_DLC_SENSOR_"+name), *to)
	}
	return b
}

// lifeSensorLimits is where the bands begin for one window. A limit of zero or less is a band that is off.
type lifeSensorLimits struct{ Yellow, Red, Imminent, Ceiling int64 }

func lifeSensorLimitsFor(b lifeBands, effective int64) lifeSensorLimits {
	ceiling := effective - b.Reserve
	at := func(pct, minLead, maxLead int64) int64 {
		n := effective/100*pct + effective%100*pct/100
		return max(min(n, ceiling-minLead), ceiling-maxLead)
	}
	return lifeSensorLimits{
		Yellow:   at(b.YellowPct, b.YellowMinLead, b.YellowMaxLead),
		Red:      at(b.RedPct, b.RedMinLead, b.RedMaxLead),
		Imminent: at(b.ImminentPct, b.ImminentMinLead, b.ImminentMaxLead),
		Ceiling:  ceiling,
	}
}

// lifeSensorLevel is the band that a reading stands in. imminent needs a declared window: an assumed one may
// be larger than the real one.
func lifeSensorLevel(l lifeSensorLimits, tokens int64, declared bool) string {
	in := func(limit int64) bool { return limit > 0 && tokens >= limit }
	switch {
	case declared && in(l.Imminent):
		return "imminent"
	case in(l.Red):
		return "red"
	case in(l.Yellow):
		return "yellow"
	}
	return "none"
}

func lifeSensorRank(level string) int {
	return map[string]int{"yellow": 1, "red": 2, "imminent": 3}[level]
}

// lifeSensorSkip says whether a call inside a turn can leave the transcript unread: it has grown little since
// the last reading, and that reading was not near the next band. A smaller file is another transcript, and is read.
func lifeSensorSkip(prev record.StatefileSensor, size int64, b lifeBands, r lifeSensorRules) bool {
	if !prev.LastReadSize.Known || size < prev.LastReadSize.N || size-prev.LastReadSize.N >= r.ThrottleBytes {
		return false
	}
	l := lifeSensorLimitsFor(b, prev.EffectiveWindow.N)
	next := map[string]int64{"none": l.Yellow, "yellow": l.Red, "red": l.Imminent}[prev.LastLevel]
	return next <= 0 || next-prev.LastMeasured.N > r.RelaxTokens
}

// lifeSensorStep takes one reading into the sensor's state and says whether the lead is told. The window
// fields and the size read are the caller's to fill.
func lifeSensorStep(prev record.StatefileSensor, level string, tokens int64, r lifeSensorRules) (next record.StatefileSensor, tell bool) {
	last, at, turn := prev.LastLevel, prev.LastFireTokens.N, prev.LastFireTurn.N
	if tokens < at-r.ResetDrop {
		last, at, turn = "none", 0, 0
	}
	now := prev.TurnCounter.N + 1
	switch {
	case lifeSensorRank(level) > lifeSensorRank(last):
		tell = true
	case level != "none" && level == last:
		tell = tokens-at >= r.RecurTokens || now-turn >= r.RecurTurns
	}
	if tell {
		at, turn = tokens, now
	}
	return record.StatefileSensor{
		LastLevel: level, LastFireTokens: record.StatefileKnown(at), LastFireTurn: record.StatefileKnown(turn),
		TurnCounter: record.StatefileKnown(now), LastMeasured: record.StatefileKnown(tokens),
	}, tell
}

// lifeSensorText is the reminder. It never asks for a handoff: only the operator starts one.
func lifeSensorText(s record.StatefileSensor, l lifeSensorLimits, modelMax int64) string {
	tokens, effective := s.LastMeasured.N, s.EffectiveWindow.N
	var limit int64
	var advice string
	switch s.LastLevel {
	case "imminent":
		limit = l.Imminent
		turns := max((l.Ceiling-tokens)/1200, 1)
		advice = fmt.Sprintf("Auto-compact will fire at ~%d tokens -- roughly %d more turns at the observed growth rate. "+
			"BEFORE your next pipeline action, refresh %s (through %s %s ops such as --set, --line-add and --line-replace, never an "+
			"Edit) so it reflects the CURRENT state: Pipeline Position (current step file), the in-flight sub-step recorded as a "+
			"Recent Activity line with --activity '<text>', Open Items, and any Locked Decisions taken since the last gate. That file "+
			"is what you re-read after compaction, and a stale one is recovered faithfully and is still wrong. A finding the operator "+
			"has not yet been told -- a live-defect relief, an action only they can take -- is not held back by this refresh: record it "+
			"under Open Items AND put it to the operator in the SAME response, as parallel tool calls. Having refreshed it, CONTINUE. "+
			"Rule 2: only path (a) initiates a handoff, and path (a) is the operator asking. A threshold is not a request.",
			l.Ceiling, turns, record.OutputName+"/"+record.SnapshotName, shcmdProgram, record.SnapshotUpdateVerb)
	case "red":
		limit = l.Red
		advice = "Rule 2(c) is a REMINDER, not an instruction to hand off. Finalize the pipeline snapshot so it is not stale, then CONTINUE."
	default:
		limit = l.Yellow
		advice = "Rule 2(b): finish the current sub-step, then continue."
	}
	note := ""
	if !s.WindowDeclared {
		note = fmt.Sprintf(" No context window is declared for the %s model family, so a %d-token default is assumed and the imminent "+
			"band stays off; set env AI_DLC_MODEL_%s_WINDOW in .claude/settings.json to declare it.", s.ModelFamily, modelMax, s.ModelFamily)
	}
	return fmt.Sprintf("[AI/DLC context sensor] Resident context is ~%d tokens (~%d%% of the %d-token effective window), crossing the "+
		"%s threshold (%d). %s This reminder is non-blocking: the pipeline continues and the decision is the user's. Reconcile the "+
		"snapshot Context Reminders fields to this reading at the next gate.%s",
		tokens, tokens*100/max(effective, 1), effective, base.UpperASCII(s.LastLevel), limit, advice, note)
}

// lifeArmRow is the line to append to the log of which model led which sprint, or nil when its last line says
// the same already. tail is the end of the log; a last line with no line end is closed first.
func lifeArmRow(tail []byte, model, sprint, stamp string) []byte {
	if model == "" {
		return nil
	}
	if sprint != "" {
		if sprint = strings.TrimLeft(sprint, "0"); sprint == "" {
			sprint = "0"
		}
	}
	text := strings.TrimSuffix(string(tail), "\n")
	var last map[string]json.RawMessage
	if json.Unmarshal([]byte(text[strings.LastIndexByte(text, '\n')+1:]), &last) == nil {
		var had string
		lastSprint := strings.Trim(string(last["sprint"]), `"`)
		if lastSprint == "null" {
			lastSprint = ""
		}
		if json.Unmarshal(last["lead_model"], &had) == nil && had == model && lastSprint == sprint {
			return nil
		}
	}
	row := struct {
		V      int             `json:"v"`
		TS     string          `json:"ts"`
		Sprint json.RawMessage `json:"sprint"`
		Model  string          `json:"lead_model"`
	}{1, stamp, json.RawMessage("null"), model}
	if sprint != "" {
		row.Sprint = json.RawMessage(sprint)
	}
	var b bytes.Buffer
	if len(tail) > 0 && tail[len(tail)-1] != '\n' {
		b.WriteByte('\n')
	}
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if enc.Encode(row) != nil {
		return nil
	}
	return b.Bytes()
}
