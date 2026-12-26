package checks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// Every row changes one setting. The passing rows stand one step from a refusing one.
func TestWindowBands(t *testing.T) {
	for _, r := range []struct {
		label, name, value string
		exit               int
		says               string
	}{
		{"defaults", "", "", 0, "PASS  red fires at least 67000"},
		{"yellow min one above red max", "AI_DLC_SENSOR_YELLOW_MIN_LEAD", "88001", 0, "ordered and disjoint"},
		{"yellow min equal to red max", "AI_DLC_SENSOR_YELLOW_MIN_LEAD", "88000", 1, "ranges overlap"},
		{"red min one above imminent max", "AI_DLC_SENSOR_RED_MIN_LEAD", "24001", 0, "ordered and disjoint"},
		{"red min equal to imminent max", "AI_DLC_SENSOR_RED_MIN_LEAD", "24000", 1, "ranges overlap"},
		{"max one above min", "AI_DLC_SENSOR_YELLOW_MAX_LEAD", "89001", 0, "valid and positive"},
		{"max equal to min", "AI_DLC_SENSOR_YELLOW_MAX_LEAD", "89000", 1, "yellow clamp range invalid"},
		{"imminent min one", "AI_DLC_SENSOR_IMMINENT_MIN_LEAD", "1", 0, "valid and positive"},
		{"imminent min zero", "AI_DLC_SENSOR_IMMINENT_MIN_LEAD", "0", 1, "imminent clamp range invalid"},
		{"negative", "AI_DLC_SENSOR_IMMINENT_MIN_LEAD", "-5", 1, "imminent clamp range invalid"},
		{"yellow pct below red", "AI_DLC_SENSOR_YELLOW_PCT", "74", 0, "percentages monotonic"},
		{"yellow pct equal to red", "AI_DLC_SENSOR_YELLOW_PCT", "75", 1, "percentages not monotonic"},
		{"red pct equal to imminent", "AI_DLC_SENSOR_RED_PCT", "90", 1, "percentages not monotonic"},
		{"yellow pct zero", "AI_DLC_SENSOR_YELLOW_PCT", "0", 1, "percentages not monotonic"},
		{"imminent pct 100", "AI_DLC_SENSOR_IMMINENT_PCT", "100", 0, "percentages monotonic"},
		{"imminent pct 101", "AI_DLC_SENSOR_IMMINENT_PCT", "101", 1, "percentages not monotonic"},
		{"runway met exactly", "AI_DLC_COMPACT_MIN_RUNWAY", "67000", 0, "red fires at least 67000"},
		{"runway one short", "AI_DLC_COMPACT_MIN_RUNWAY", "67001", 1, "want >= 67001"},
		{"no number", "AI_DLC_SENSOR_RED_PCT", "75%", 2, "whole number"},
		{"leading zero", "AI_DLC_SENSOR_RED_PCT", "075", 2, "whole number"},
		{"a blank", "AI_DLC_SENSOR_RED_PCT", " 75", 2, "whole number"},
		{"at the cap", "AI_DLC_SENSOR_RESERVE", "1000000000000", 0, "red fires at least"},
		{"past the cap", "AI_DLC_SENSOR_RESERVE", "1000000000001", 2, "whole number"},
		{"past every number", "AI_DLC_SENSOR_RESERVE", "9999999999999999999", 2, "whole number"},
		{"fixed prefix with no window", "AI_DLC_FIXED_PREFIX_TOKENS", "999999", 0, "NOTE  autoCompactWindow is unset"},
		{"fixed prefix no number", "AI_DLC_FIXED_PREFIX_TOKENS", "many", 2, "whole number"},
	} {
		t.Run(r.label, func(t *testing.T) {
			basetest.Beside(t)
			w, c := basetest.World(t)
			if r.name != "" {
				c.SetEnv(r.name, r.value)
			}
			if got := Window(w, nil); got.Exit != r.exit || !strings.Contains(c.Stdout()+c.Stderr(), r.says) {
				t.Errorf("exit %d, want %d; no %q in\n%s%s", got.Exit, r.exit, r.says, c.Stdout(), c.Stderr())
			}
		})
	}
}

func TestWindowInForce(t *testing.T) {
	const key = `{"autoCompactWindow":`
	for _, r := range []struct {
		label string
		files map[string]string // under the root; the user's directory is u
		env   string
		args  []string
		exit  int
		says  string
	}{
		{"lowest taken", map[string]string{".claude/settings.json": key + `100000}`}, "", nil, 0, ": 100000  (source: settings.json"},
		{"one below", map[string]string{".claude/settings.json": key + `99999}`}, "", nil, 1, "autoCompactWindow=99999 is outside"},
		{"highest taken", map[string]string{".claude/settings.json": key + `1000000}`}, "", nil, 0, ": 1000000 "},
		{"one above", map[string]string{".claude/settings.json": key + `1000001}`}, "", nil, 1, "autoCompactWindow=1000001 is outside"},
		{"local wins", map[string]string{".claude/settings.json": key + `1}`, ".claude/settings.local.json": key + `400000}`}, "", nil, 0, "settings.local.json"},
		{"local wins over a broken project file", map[string]string{".claude/settings.json": `{`, ".claude/settings.local.json": key + `400000}`}, "", nil, 0, "settings.local.json"},
		{"user's own", map[string]string{"u/settings.json": key + `300000}`}, "", nil, 0, "user settings"},
		{"environment wins over a broken file", map[string]string{".claude/settings.json": `{`}, "400k", nil, 0, ": 400000  (source: env"},
		{"a broken file", map[string]string{".claude/settings.json": `{`}, "", nil, 2, "is not a JSON object"},
		{"null", map[string]string{"u/settings.json": `null`}, "", nil, 2, "is not a JSON object"},
		{"environment wins over a broken local file", map[string]string{".claude/settings.local.json": `{`}, "400k", nil, 0, ": 400000  (source: env"},
		{"an array", map[string]string{"u/settings.json": `[]`}, "", nil, 2, "is not a JSON object"},
		{"a file that sets no window", map[string]string{".claude/settings.json": `{}`}, "", nil, 0, "NOTE  autoCompactWindow is unset"},
		{"defined, no number", map[string]string{".claude/settings.json": key + `"auto"}`}, "", nil, 0, "NOTE  settings.json defines the window with a value that is no number"},
		{"a no-break space behind the figure", map[string]string{".claude/settings.json": key + "\"99999\u00a0\"}"}, "", nil, 1, "autoCompactWindow=99999 is outside"},
		{"a no-break space in the environment", nil, "99999\u00a0", nil, 1, "autoCompactWindow=99999 is outside"},
		{"a zero-width space behind the figure", map[string]string{".claude/settings.json": key + "\"99999\u200b\"}"}, "", nil, 2, "outside ASCII"},
		{"a zero-width space in the environment", nil, "99999\u200b", nil, 2, "outside ASCII"},
		{"past the largest number", nil, "9223372036854775808", nil, 1, "autoCompactWindow=9223372036854775807 is outside"},
		{"thousands past the largest number", nil, "99999999999999999999k", nil, 1, "autoCompactWindow=9223372036854775807 is outside"},
		{"base 8 past the largest number", map[string]string{".claude/settings.json": key + `"0777777777777777777777777"}`}, "", nil, 1, "autoCompactWindow=9223372036854775807 is outside"},
		{"a JSON number past the largest", map[string]string{".claude/settings.json": key + `99999999999999999999}`}, "", nil, 1, "autoCompactWindow=9223372036854775807 is outside"},
		{"a leading zero and an eight", nil, "0800000", nil, 2, "cannot be read as a number of tokens"},
		{"the same with blanks around it and in it", nil, " 0800 000\t", nil, 2, "cannot be read as a number of tokens"},
		{"the same with a NUL behind it", map[string]string{".claude/settings.json": key + `"0800000\u0000"}`}, "", nil, 2, "cannot be read as a number of tokens"},
		{"a leading zero and an eight, in thousands", nil, "0800", nil, 0, ": 800000  (source: env"},
		{"a JSON number below zero", map[string]string{".claude/settings.json": key + `-1}`}, "", nil, 2, "cannot be read as a number of tokens"},
		{"a JSON number with an exponent", map[string]string{".claude/settings.json": key + `4e5}`}, "", nil, 2, "cannot be read as a number of tokens"},
		{"a unit with no figure", nil, "k", nil, 1, "autoCompactWindow=0 is outside"},
		{"a word before the unit", map[string]string{"u/settings.json": key + `"5xM "}`}, "", nil, 1, "autoCompactWindow=5000000 is outside"},
		{"below zero in thousands", nil, "-1k", nil, 1, "autoCompactWindow=-1000 is outside"},
		{"a NUL behind the unit", map[string]string{"u/settings.json": key + `"400k\u0000"}`}, "", nil, 0, ": 400000  (source: user settings"},
		{"a word with no unit", nil, "automatic", nil, 0, "NOTE  env"},
		{"a leading zero", nil, "0400000", nil, 0, ": 131072  (source: env"},
		{"--settings", map[string]string{"s.json": key + `99999}`}, "", []string{"--settings", "s.json"}, 1, "outside"},
		{"--settings alone", nil, "", []string{"--settings"}, 2, "usage:"},
		{"unknown argument", nil, "", []string{"--quiet"}, 2, "usage:"},
	} {
		t.Run(r.label, func(t *testing.T) {
			basetest.Beside(t)
			w, c := basetest.World(t, basetest.Installed())
			c.SetEnv("CLAUDE_CONFIG_DIR", filepath.Join(w.Root, "u"))
			c.SetEnv("CLAUDE_CODE_AUTO_COMPACT_WINDOW", r.env)
			for f, text := range r.files {
				conservePut(t, filepath.Join(w.Root, f), text)
			}
			if got := Window(w, r.args); got.Exit != r.exit || !strings.Contains(c.Stdout()+c.Stderr(), r.says) {
				t.Errorf("exit %d, want %d; no %q in\n%s%s", got.Exit, r.exit, r.says, c.Stdout(), c.Stderr())
			}
		})
	}
}

// The user's directory is the one the system opens: a step up out of a link goes up from where the link leads.
func TestWindowUserDirectoryThroughALink(t *testing.T) {
	basetest.Beside(t)
	for _, r := range []struct{ name, value, file string }{
		{"CLAUDE_CONFIG_DIR", "link/..", "a/settings.json"}, {"HOME", "link/..", "a/.claude/settings.json"},
	} {
		w, c := basetest.World(t, basetest.Installed())
		conservePut(t, filepath.Join(w.Root, r.file), `{"autoCompactWindow":5}`)
		conservePut(t, filepath.Join(w.Root, "a", "b", "x"), "")
		if err := os.Symlink("a/b", filepath.Join(w.Root, "link")); err != nil {
			t.Fatal(err)
		}
		c.SetEnv("CLAUDE_CONFIG_DIR", "")
		c.SetEnv(r.name, w.Root+"/"+r.value)
		if got := Window(w, nil); got.Exit != 1 || !strings.Contains(c.Stderr(), "autoCompactWindow=5 is outside") {
			t.Errorf("%s: exit %d: %s%s", r.name, got.Exit, c.Stdout(), c.Stderr())
		}
	}
}

func TestWindowUnreadableSettings(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t, basetest.Installed())
	if err := os.MkdirAll(filepath.Join(w.Root, ".claude", "settings.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := Window(w, nil); got.Exit != 2 || !strings.Contains(c.Stderr(), "is not a plain file") {
		t.Errorf("exit %d: %s", got.Exit, c.Stderr())
	}
	c.SetEnv("AI_DLC_SESSION_ID", "s1")
	c.SetEnv("AI_DLC_WINDOW_FILE", w.Root)
	if got := Window(w, nil); got.Exit != 2 || !strings.Contains(c.Stderr(), w.Root+" is not a plain file") {
		t.Errorf("runtime file: exit %d: %s", got.Exit, c.Stderr())
	}
}

func TestWindowPrefixWarns(t *testing.T) {
	bands, err := WindowBandsRead(func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	for prefix, warns := range map[int64]bool{127000: false, 127001: true} {
		lines, ok := windowReport(bands, 200000, true, "x", &prefix)
		if got := strings.Contains(strings.Join(lines, "\n"), "WARN"); got != warns || !ok {
			t.Errorf("prefix %d: warns %v, ok %v", prefix, got, ok)
		}
	}
}
