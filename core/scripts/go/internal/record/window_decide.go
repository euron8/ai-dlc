package record

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
)

const (
	// WindowMin and WindowMax bound a model's window that a declaration may give.
	WindowMin = 50000
	WindowMax = 2000000

	windowEnv    = "CLAUDE_CODE_AUTO_COMPACT_WINDOW"
	windowUnset  = "unset (model default)"
	windowMaxAge = 60 // seconds a runtime file is trusted
)

// WindowAnswer is the context window a session compacts at, and what said so. Known is false when nothing
// defines one, and when the first thing that defines one holds a value that is no window ("auto").
type WindowAnswer struct {
	Window   int64
	Known    bool
	Source   string
	ModelMax int64 // the model's own window, from the runtime file only; 0 when it is not known
}

// WindowModelAnswer is the context window of a model. Declared is false when it is only a default.
type WindowModelAnswer struct {
	Window   int64
	Declared bool
	Source   string
}

// WindowSettings are the settings files that may set the window, the first that does winning. "" is none.
type WindowSettings struct{ Local, Project, User string }

var windowNumber = regexp.MustCompile(`^([0-9]+\.?[0-9]*|\.[0-9]+)$`)

// WindowParse reads a window as the harness spells it: "400k", "1m", or a plain number, where 100 to 1000
// means thousands. "auto", nothing, and anything else are no window.
// White space anywhere is dropped, that of a UTF-8 locale as well as the C locale's: a declared window passed over
// for a no-break space in it would give way to a larger default.
// A plain number outside 100 to 1000 that opens with a zero is octal, as the shell's printf reads it.
func WindowParse(raw string) (int64, bool) {
	s := base.LowerASCII(strings.Map(func(r rune) rune {
		switch {
		case base.IsSpaceEither(r):
			return -1
		case r == 0x212A: // the Kelvin sign: a k in lower case, by a UTF-8 locale
			return 0x6B
		}
		return r
	}, raw))
	for suffix, unit := range map[string]float64{"m": 1000000, "k": 1000} {
		if n, ok := strings.CutSuffix(s, suffix); ok {
			if !windowNumber.MatchString(n) {
				return 0, false
			}
			v, err := strconv.ParseFloat(n, 64)
			if err != nil || v*unit >= math.MaxInt64 {
				return 0, false
			}
			return int64(v * unit), true
		}
	}
	n, ok := leaseDigits(s)
	switch {
	case !ok:
		return 0, false
	case n >= 100 && n <= 1000:
		return n * 1000, true
	case s[0] == '0':
		n, err := strconv.ParseInt(s, 8, 64)
		return n, err == nil
	}
	return n, true
}

// WindowInRange says whether a number can be a model's window.
func WindowInRange(n int64) bool { return n >= WindowMin && n <= WindowMax }

// windowAge is how many seconds a runtime file is trusted, from the variable that sets it.
func windowAge(setting string) int64 {
	if n, ok := leaseDigits(setting); ok {
		return n
	}
	return windowMaxAge
}

// windowRuntime reads the runtime file. It answers only for this session, only when its time is within maxAge
// seconds of now, before or after, and only when it holds a target above zero.
func windowRuntime(data []byte, session string, now time.Time, maxAge int64) (WindowAnswer, bool) {
	doc := windowObject(data)
	if id, ok := doc["session_id"].(string); !ok || session == "" || id != session {
		return WindowAnswer{}, false
	}
	ts, ok := windowFloat(doc["ts"])
	if !ok || math.Abs(float64(now.Unix())-ts) > float64(maxAge) {
		return WindowAnswer{}, false
	}
	target := windowTokens(doc["target"])
	if target == 0 {
		return WindowAnswer{}, false
	}
	return WindowAnswer{Window: target, Known: true, Source: "window.json (runtime)", ModelMax: windowTokens(doc["window"])}, true
}

// windowObject reads a JSON object; anything else is nil.
func windowObject(data []byte) map[string]any {
	if !json.Valid(data) {
		return nil
	}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.UseNumber()
	var doc map[string]any
	if dec.Decode(&doc) != nil {
		return nil
	}
	return doc
}

func windowFloat(v any) (float64, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	f, err := n.Float64()
	return f, err == nil
}

// windowTokens is a count of tokens above zero, or 0.
func windowTokens(v any) int64 {
	f, ok := windowFloat(v)
	if !ok || f < 1 || f >= math.MaxInt64 {
		return 0
	}
	return int64(f)
}

// windowText is a setting's value as text, less what the shell's command substitution drops: every NUL and the line
// ends at its end. Null, false and "" do not set it.
func windowText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case bool:
		if x {
			return "true"
		}
		return ""
	case string:
		return strings.TrimRight(strings.ReplaceAll(x, "\x00", ""), "\n")
	case json.Number:
		return x.String()
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// windowDefined is the answer of a layer that sets a value, whether or not the value is a window.
func windowDefined(raw, source string) WindowAnswer {
	n, ok := WindowParse(raw)
	return WindowAnswer{Window: n, Known: ok, Source: source}
}

// WindowFamily is the model family an id or alias belongs to.
func WindowFamily(id string) string {
	id = base.LowerASCII(id)
	for _, f := range []struct{ word, family string }{
		{"fable", "FABLE"}, {"mythos", "FABLE"}, {"opus", "OPUS"}, {"sonnet", "SONNET"}, {"haiku", "HAIKU"},
	} {
		if strings.Contains(id, f.word) {
			return f.family
		}
	}
	return "OTHER"
}

// WindowAliasDefault is the window assumed for a model nothing declares. Only an id that is exactly an alias
// has the large one: a full id without the [1m] suffix is the smaller variant.
func WindowAliasDefault(id string) (int64, string) {
	alias := strings.TrimSuffix(base.LowerASCII(id), "[1m]")
	switch alias {
	case "fable", "opus", "sonnet":
		return 1000000, "bare alias " + alias + " default"
	case "haiku":
		return 200000, "bare alias " + alias + " default"
	}
	return 200000, "not a bare alias: 200000 default"
}

// windowVariable names the declaration of a family; a family that is none of ours is OTHER.
func windowVariable(family string) string {
	switch family {
	case "FABLE", "OPUS", "SONNET", "HAIKU":
	default:
		family = "OTHER"
	}
	return "AI_DLC_MODEL_" + family + "_WINDOW"
}

// windowDeclared is one place a family's window may be declared, with the value found there.
type windowDeclared struct{ file, value string } // file "": the environment

// windowFamily takes the first declaration in range. source names it and every one refused before it; with
// none in range ok is false and source holds the refusals alone.
func windowFamily(variable string, places []windowDeclared) (window int64, source string, ok bool) {
	refused := ""
	for _, p := range places {
		if p.value == "" {
			continue
		}
		where := "env " + variable
		if p.file != "" {
			where = p.file + " " + where
		}
		if n, ok := WindowParse(p.value); ok && WindowInRange(n) {
			return n, where + refused, true
		}
		refused += fmt.Sprintf("; rejected %s=%s (not in %d..%d)", where, p.value, WindowMin, WindowMax)
	}
	return 0, refused, false
}

// windowModel is a model's window from its family's declaration, else its id's suffix, else a default.
func windowModel(id string, declared int64, source string, ok bool) WindowModelAnswer {
	if ok {
		return WindowModelAnswer{Window: declared, Declared: true, Source: source}
	}
	if strings.HasSuffix(id, "[1m]") || strings.HasSuffix(id, "[1M]") {
		return WindowModelAnswer{Window: 1000000, Declared: true, Source: "[1m] suffix" + source}
	}
	n, why := WindowAliasDefault(id)
	return WindowModelAnswer{Window: n, Source: why + source}
}
