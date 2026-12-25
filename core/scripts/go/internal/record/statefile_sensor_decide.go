package record

import (
	"fmt"
	"strconv"
	"strings"
)

// StatefileCount is a number the sensor recorded. Known is false when the field is absent or not digits, which
// one reader takes as 0 and another as "do not decide from this".
type StatefileCount struct {
	N     int64
	Known bool
}

// StatefileKnown is a count that was read or measured.
func StatefileKnown(n int64) StatefileCount { return StatefileCount{N: n, Known: true} }

// StatefileSensor is what the context sensor left at its last reading.
type StatefileSensor struct {
	LastLevel       string // none, yellow, red or imminent; "" when absent or another word
	LastFireTokens  StatefileCount
	LastFireTurn    StatefileCount
	TurnCounter     StatefileCount
	LastMeasured    StatefileCount
	LastReadSize    StatefileCount
	ModelFamily     string
	WindowDeclared  bool
	EffectiveWindow StatefileCount
	WindowSource    string
}

func statefileLevel(s string) bool {
	return s == "none" || s == "yellow" || s == "red" || s == "imminent"
}

func statefileCount(s string) StatefileCount {
	if s == "" || strings.Trim(s, "0123456789") != "" {
		return StatefileCount{}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return StatefileCount{}
	}
	return StatefileKnown(n)
}

// StatefileSensorParse reads the sensor's file: "key=value" lines, the first of a key counts, and a value may
// hold "=". A value is taken as it stands: one with white space at an end is no level and no count.
func StatefileSensorParse(data []byte) StatefileSensor {
	kv := map[string]string{}
	for _, l := range splitLines(data) {
		k, v, ok := strings.Cut(l, "=")
		if _, have := kv[k]; ok && !have {
			kv[k] = v
		}
	}
	s := StatefileSensor{
		LastFireTokens:  statefileCount(kv["last_fire_tokens"]),
		LastFireTurn:    statefileCount(kv["last_fire_turn"]),
		TurnCounter:     statefileCount(kv["turn_counter"]),
		LastMeasured:    statefileCount(kv["last_measured"]),
		LastReadSize:    statefileCount(kv["last_read_size"]),
		ModelFamily:     kv["model_family"],
		WindowDeclared:  kv["window_declared"] == "1",
		EffectiveWindow: statefileCount(kv["effective_window"]),
		WindowSource:    kv["window_source"],
	}
	if statefileLevel(kv["last_level"]) {
		s.LastLevel = kv["last_level"]
	}
	return s
}

// StatefileSensorRender is the file's bytes: ten lines in the order the sensor has always written them. A
// count that is not known is an empty value, which reads back as not known.
func StatefileSensorRender(s StatefileSensor) ([]byte, error) {
	if !statefileLevel(s.LastLevel) {
		return nil, fmt.Errorf("context sensor: %q is not a level", s.LastLevel)
	}
	if strings.ContainsAny(s.ModelFamily+s.WindowSource, "\r\n") {
		return nil, fmt.Errorf("context sensor: a value holds a line break")
	}
	num := func(c StatefileCount) string {
		if !c.Known {
			return ""
		}
		return strconv.FormatInt(c.N, 10)
	}
	declared := "0"
	if s.WindowDeclared {
		declared = "1"
	}
	var b strings.Builder
	for _, f := range [][2]string{
		{"last_level", s.LastLevel},
		{"last_fire_tokens", num(s.LastFireTokens)},
		{"last_fire_turn", num(s.LastFireTurn)},
		{"turn_counter", num(s.TurnCounter)},
		{"last_measured", num(s.LastMeasured)},
		{"last_read_size", num(s.LastReadSize)},
		{"model_family", s.ModelFamily},
		{"window_declared", declared},
		{"effective_window", num(s.EffectiveWindow)},
		{"window_source", s.WindowSource},
	} {
		b.WriteString(f[0] + "=" + f[1] + "\n")
	}
	return []byte(b.String()), nil
}
