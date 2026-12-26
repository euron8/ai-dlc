package checks

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// The context bands' settings, as the context sensor and this rule both use them. A band fires at a percentage
// of the effective window, held between its MIN and MAX lead below the ceiling; the ceiling is the effective
// window less the sensor's reserve.
const (
	WindowSensorReserve   = 31000
	WindowYellowPct       = 60
	WindowRedPct          = 75
	WindowImminentPct     = 90
	WindowYellowMinLead   = 89000
	WindowYellowMaxLead   = 200000
	WindowRedMinLead      = 49000
	WindowRedMaxLead      = 88000
	WindowImminentMinLead = 20000
	WindowImminentMaxLead = 24000

	// WindowCompactReserve is how far below the effective window the harness compacts.
	WindowCompactReserve = 13000
	// WindowMinRunway is the least number of tokens between red and the compaction.
	WindowMinRunway = 20000

	// WindowSettingMin and WindowSettingMax bound the auto-compact window the harness takes from a setting. It
	// drops a value outside them without a word.
	WindowSettingMin = 100000
	WindowSettingMax = 1000000

	windowHeadroom = 60000 // post-compact room under which the rule warns
)

// WindowBands are the band values in force.
type WindowBands struct {
	Reserve                          int64
	YellowPct, RedPct, ImminentPct   int64
	YellowMin, YellowMax             int64
	RedMin, RedMax                   int64
	ImminentMin, ImminentMax, Runway int64
}

// WindowBandsRead reads the band values: each setting that is given, else its default. A setting that is no
// whole number is an error.
func WindowBandsRead(env func(name string) string) (WindowBands, error) {
	var b WindowBands
	for _, s := range []struct {
		to   *int64
		name string
		def  int64
	}{
		{&b.Reserve, "AI_DLC_SENSOR_RESERVE", WindowSensorReserve},
		{&b.YellowPct, "AI_DLC_SENSOR_YELLOW_PCT", WindowYellowPct},
		{&b.RedPct, "AI_DLC_SENSOR_RED_PCT", WindowRedPct},
		{&b.ImminentPct, "AI_DLC_SENSOR_IMMINENT_PCT", WindowImminentPct},
		{&b.YellowMin, "AI_DLC_SENSOR_YELLOW_MIN_LEAD", WindowYellowMinLead},
		{&b.YellowMax, "AI_DLC_SENSOR_YELLOW_MAX_LEAD", WindowYellowMaxLead},
		{&b.RedMin, "AI_DLC_SENSOR_RED_MIN_LEAD", WindowRedMinLead},
		{&b.RedMax, "AI_DLC_SENSOR_RED_MAX_LEAD", WindowRedMaxLead},
		{&b.ImminentMin, "AI_DLC_SENSOR_IMMINENT_MIN_LEAD", WindowImminentMinLead},
		{&b.ImminentMax, "AI_DLC_SENSOR_IMMINENT_MAX_LEAD", WindowImminentMaxLead},
		{&b.Runway, "AI_DLC_COMPACT_MIN_RUNWAY", WindowMinRunway},
	} {
		n, err := windowInteger(s.name, env(s.name), s.def)
		if err != nil {
			return WindowBands{}, err
		}
		*s.to = n
	}
	return b, nil
}

// windowReport judges the bands. known says whether window is a number the harness will use; prefix is the
// session's fixed prefix in tokens, nil when it was not given.
func windowReport(b WindowBands, window int64, known bool, source string, prefix *int64) (lines []string, ok bool) {
	ok = true
	say := func(format string, a ...any) { lines = append(lines, fmt.Sprintf(format, a...)) }
	fail := func(format string, a ...any) { ok = false; say(format, a...) }

	shown := "<model default>"
	if known {
		shown = strconv.FormatInt(window, 10)
	}
	say("auto-compact window : %s  (source: %s)", shown, source)
	say("reserves            : compaction %d, sensor %d", WindowCompactReserve, b.Reserve)
	say("band percentages    : yellow %d%% < red %d%% < imminent %d%%", b.YellowPct, b.RedPct, b.ImminentPct)
	say("clamp leads (min..max below ceiling):")
	say("  yellow   %d..%d", b.YellowMin, b.YellowMax)
	say("  red      %d..%d", b.RedMin, b.RedMax)
	say("  imminent %d..%d", b.ImminentMin, b.ImminentMax)
	say("")

	ranges := true
	for _, r := range []struct {
		label    string
		min, max int64
	}{{"yellow", b.YellowMin, b.YellowMax}, {"red", b.RedMin, b.RedMax}, {"imminent", b.ImminentMin, b.ImminentMax}} {
		if r.min <= 0 || r.max <= r.min {
			ranges = false
			fail("FAIL  %s clamp range invalid: need 0 < MIN_LEAD (%d) < MAX_LEAD (%d).", r.label, r.min, r.max)
		}
	}
	if ranges {
		say("PASS  each clamp range is valid and positive.")
	}

	if b.YellowMin > b.RedMax && b.RedMin > b.ImminentMax {
		say("PASS  clamp ranges ordered and disjoint: yellow_min(%d) > red_max(%d), red_min(%d) > imminent_max(%d).",
			b.YellowMin, b.RedMax, b.RedMin, b.ImminentMax)
	} else {
		fail("FAIL  clamp ranges overlap, so band ordering is not guaranteed. Need")
		say("      YELLOW_MIN_LEAD (%d) > RED_MAX_LEAD (%d) and", b.YellowMin, b.RedMax)
		say("      RED_MIN_LEAD (%d) > IMMINENT_MAX_LEAD (%d).", b.RedMin, b.ImminentMax)
	}

	if b.YellowPct > 0 && b.YellowPct < b.RedPct && b.RedPct < b.ImminentPct && b.ImminentPct <= 100 {
		say("PASS  percentages monotonic: 0 < %d < %d < %d <= 100.", b.YellowPct, b.RedPct, b.ImminentPct)
	} else {
		fail("FAIL  percentages not monotonic. Need 0 < YELLOW_PCT (%d) < RED_PCT (%d) < IMMINENT_PCT (%d) <= 100.",
			b.YellowPct, b.RedPct, b.ImminentPct)
	}

	if gap := b.Reserve + b.RedMin - WindowCompactReserve; gap >= b.Runway {
		say("PASS  red fires at least %d tokens before compaction (>= %d runway).", gap, b.Runway)
	} else {
		fail("FAIL  red's tightest case fires only %d tokens before compaction (want >= %d).", gap, b.Runway)
		say("      Raise AI_DLC_SENSOR_RED_MIN_LEAD so the handoff gets first refusal.")
	}

	if known && prefix != nil {
		if room := window - WindowCompactReserve - *prefix; room < windowHeadroom {
			say("WARN  fixed prefix %d leaves only %d tokens of", *prefix, room)
			say("      post-compact headroom (want >= %d). Expect rapid-refill thrash.", windowHeadroom)
		}
	}
	return lines, ok
}

// windowSettingRefused says whether the harness would drop this window.
func windowSettingRefused(window int64) bool {
	return window < WindowSettingMin || window > WindowSettingMax
}

// windowIsObject says whether a settings file's bytes are one JSON object.
func windowIsObject(data []byte) bool {
	var doc map[string]json.RawMessage
	return json.Unmarshal(data, &doc) == nil && doc != nil
}

const (
	windowEnv      = "CLAUDE_CODE_AUTO_COMPACT_WINDOW"
	windowNotASCII = " holds a character outside ASCII, which some readers pass over and others do not"
	windowNoFigure = " is a number and cannot be read as a number of tokens"
)

// windowUnclear says why a declared window that the resolver takes for no number may still be one to another
// reader; "" for a plain word such as auto. Digits with a leading zero and an 8 or a 9 are one.
func windowUnclear(raw string) string {
	if !textIsASCII(raw) {
		return windowNotASCII
	}
	s := strings.Map(func(r rune) rune { // as the resolver reads it: no NUL and no white space
		if r == 0 || base.IsSpaceEither(r) {
			return -1
		}
		return r
	}, raw)
	if s != "" && strings.Trim(s, "0123456789") == "" {
		return windowNoFigure
	}
	return ""
}

// windowSettingUnclear is windowUnclear of the window a settings file defines. One written as a JSON number is a
// number, however it is spelled.
func windowSettingUnclear(data []byte) string {
	var doc map[string]json.RawMessage
	if json.Unmarshal(data, &doc) != nil {
		return ""
	}
	raw := doc["autoCompactWindow"]
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return windowUnclear(s)
	}
	if len(raw) > 0 && (raw[0] == '-' || base.IsDigitC(raw[0])) {
		return windowNoFigure
	}
	return ""
}

func textIsASCII(s string) bool { return textDropWide(s) == s }

// textDropWide is a text without its bytes outside ASCII.
func textDropWide(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] < 0x80 {
			out = append(out, s[i])
		}
	}
	return string(out)
}
