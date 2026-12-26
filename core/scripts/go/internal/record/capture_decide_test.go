package record

import (
	"strings"
	"testing"
)

// Each command-line form is one; the nearest spelling that is not one is none.
func TestCaptureCommandLine(t *testing.T) {
	for _, l := range []string{
		"$ pytest -q", "$ ", "command: make test", "# command: make", "command:x", "cmd=go",
		"sha=0123abc cmd=go test", "sha=0123456789abcdef0123456789abcdef01234567\tcmd=x", "mutation-red replay",
	} {
		if !CaptureCommandLine(l) {
			t.Errorf("%q is not read as a command line", l)
		}
	}
	for _, l := range []string{
		"$pytest", " $ pytest", "command:", "command:   ", "## command: x", "Command: make", "cmd=", "cmd= x",
		"sha=0123ab cmd=x", "sha=0123abc cmd=", "sha=0123ABC cmd=x", "mutation-red replay ", "mutation-red replay\r",
		"mutation-red  replay", "x $ pytest", "command:\u00a0", "",
	} {
		if CaptureCommandLine(l) {
			t.Errorf("%q is read as a command line", l)
		}
	}
}

// As a capture is judged, a label names a command only when what follows is no blank of any kind and the
// line is valid text; as it is shown, the line is read byte for byte.
func TestCaptureBlanks(t *testing.T) {
	for _, l := range []string{
		"command:\u00a0", "cmd=\u00a0x", "cmd=\u3000", "sha=0123abc cmd=\u2003x", "# command: \u1680", "command:\u2028x",
		"command:\xa0x", "cmd=\xffx", "$ \xa0", "$ run \xff", "sha=0123abc\u00a0cmd=x",
	} {
		if CaptureCommandLine(l) {
			t.Errorf("%q is judged a command line", l)
		}
		if _, ok := CaptureParseRaw([]byte(l + "\n")); ok {
			t.Errorf("%q: a judged capture has a command", l)
		}
	}
	// Nearest misses: these name a command.
	for _, l := range []string{"command:\u200bx", "cmd=\u0085", "command: caf\u00e9", "$ \u00a0", "cmd=x\u00a0"} {
		if !CaptureCommandLine(l) {
			t.Errorf("%q is not judged a command line", l)
		}
	}
	// Shown, the bytes stand.
	if c, ok := CaptureParse([]byte("command:\u00a0\n")); !ok || c.Command != "command:\u00a0" {
		t.Errorf("shown: %+v %v", c, ok)
	}
}

// A zero byte is dropped before a capture is read.
func TestCaptureZeroByte(t *testing.T) {
	if _, ok := CaptureParseRaw([]byte("command:\x00\n")); ok {
		t.Error("a label followed by a zero byte alone names a command")
	}
	c, ok := CaptureParseRaw([]byte("\x00$ x\x00y\nmutation-red\x00 replay\nhead: 0123\x00456\n"))
	if !ok || c.Command != "$ xy" || !c.Replay || c.DollarLine != 1 || c.Head != "0123456" {
		t.Errorf("%+v %v", c, ok)
	}
}

func TestCaptureParse(t *testing.T) {
	replay := "$ tool check 'a b'\nmutation-red replay\n  head:       0123456789abcdef0123456789abcdef01234567\n  cwd: /x\n"
	c, ok := CaptureParse([]byte(replay))
	if !ok || c.Command != "$ tool check 'a b'" || !c.Replay || c.ReplayLine != 2 || c.DollarLine != 1 ||
		c.Head != "0123456789abcdef0123456789abcdef01234567" || c.Dirty {
		t.Errorf("replay head: %+v %v", c, ok)
	}
	// The replay's own head line wins over one above it; with no head after the replay, the first anywhere.
	c, _ = CaptureParse([]byte("head: aaaaaaa\n$ x\nmutation-red replay\nhead: bbbbbbb (+dirty)\n"))
	if c.Head != "bbbbbbb" || !c.Dirty || c.DollarLine != 2 || c.ReplayLine != 3 {
		t.Errorf("head after the replay line: %+v", c)
	}
	c, _ = CaptureParse([]byte("head: aaaaaaa\nmutation-red replay\nno head here\n"))
	if c.Head != "aaaaaaa" || c.DollarLine != 0 {
		t.Errorf("head above the replay line: %+v", c)
	}
	// A `$ ` line under the replay line is not the one above it.
	c, _ = CaptureParse([]byte("mutation-red replay\n$ later\n"))
	if c.DollarLine != 0 || c.Command != "mutation-red replay" {
		t.Errorf("dollar line under the replay: %+v", c)
	}
	// Head forms: short of seven digits, capitals, and a missing label are no head.
	for text, want := range map[string]string{
		"$ x\nhead: 012345\n": "", "$ x\nhead: 0123ABC\n": "", "$ x\n0123456789\n": "", "$ x\nhead:0123456\n": "0123456",
		"$ x\nthe head:\t0123456789 rest\n": "0123456789", "$ x\nHead: 0123456\n": "",
	} {
		if c, _ := CaptureParse([]byte(text)); c.Head != want {
			t.Errorf("%q: head %q, want %q", text, c.Head, want)
		}
	}
	// Only the first 25 lines are the head.
	late := strings.Repeat("filler\n", CaptureHeadLines) + "$ late\nhead: 0123456\n"
	if c, ok := CaptureParse([]byte(late)); ok || c.Head != "" || len(c.Lines) != CaptureHeadLines {
		t.Errorf("line 26 is read: %+v %v", c, ok)
	}
	edge := strings.Repeat("filler\n", CaptureHeadLines-1) + "$ last\n"
	if c, ok := CaptureParse([]byte(edge)); !ok || c.Command != "$ last" || c.DollarLine != CaptureHeadLines {
		t.Errorf("line 25 is not read: %+v %v", c, ok)
	}
	if c, ok := CaptureParse(nil); ok || c.Command != "" || c.Head != "" {
		t.Errorf("an empty capture: %+v %v", c, ok)
	}
	// Trailing blanks leave the command.
	if c, _ := CaptureParse([]byte("$ run \t \n")); c.Command != "$ run" {
		t.Errorf("command %q", c.Command)
	}
}

// Carriage returns: taken out for showing, kept for judging.
func TestCaptureParseRaw(t *testing.T) {
	text := []byte("$ x\r\nmutation-red replay\r\nhead: 0123456\r\n")
	shown, _ := CaptureParse(text)
	raw, ok := CaptureParseRaw(text)
	if !shown.Replay || shown.Command != "$ x" {
		t.Errorf("shown: %+v", shown)
	}
	if raw.Replay || !ok || raw.Command != "$ x" || raw.Head != "0123456" {
		t.Errorf("raw: %+v %v", raw, ok)
	}
	if _, ok := CaptureParseRaw([]byte("mutation-red replay\r\n")); ok {
		t.Error("a replay line ending in a carriage return is a command line")
	}
	if _, ok := CaptureParse([]byte("mutation-red replay\r\n")); !ok {
		t.Error("shown without its carriage return, the replay line is not a command line")
	}
}

func TestCaptureFormat(t *testing.T) {
	for _, in := range []Capture{
		{Command: "$ tool check a\\ b", Head: "0123456789abcdef0123456789abcdef01234567"},
		{Command: "tool x", Head: "abcdef0", Dirty: true},
		{Command: "$ tool"},
	} {
		text := CaptureFormat(in)
		got, ok := CaptureParseRaw(text)
		want := in.Command
		if !strings.HasPrefix(want, "$ ") {
			want = "$ " + want
		}
		if !ok || got.Command != want || got.Head != in.Head || got.Dirty != in.Dirty || got.ReplayLine != 2 || got.DollarLine != 1 {
			t.Errorf("%+v came back as %+v from %q", in, got, text)
		}
	}
	if got := string(CaptureFormat(Capture{Command: "$ t"})); got != "$ t\nmutation-red replay\n  head:       (not a git work tree)\n" {
		t.Errorf("no head: %q", got)
	}
}
