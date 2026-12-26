package record

import (
	"os"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestCloseWatermarkParse(t *testing.T) {
	for _, c := range []struct {
		label, in string
		want      CloseWatermark
	}{
		{"nothing", "", CloseWatermark{}},
		{"one line", "abc\n", CloseWatermark{true, "abc"}},
		{"no newline, blanks and a return", " \tabc\r", CloseWatermark{true, "abc"}},
		{"only the first line", "abc\ndef\n", CloseWatermark{true, "abc"}},
		{"an empty first line", "\nabc\n", CloseWatermark{true, ""}},
		{"a blank inside stays", "ab c\n", CloseWatermark{true, "ab c"}},
		{"a no-break space stays", "abc\u00a0\n", CloseWatermark{true, "abc\u00a0"}},
	} {
		if got := CloseWatermarkParse([]byte(c.in)); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.label, got, c.want)
		}
	}
}

func TestCloseWatermarkFile(t *testing.T) {
	w, _ := basetest.World(t)
	if wrote, err := CloseWatermarkWrite(w, "abc"); wrote || err != nil {
		t.Errorf("no output directory: wrote %v, %v", wrote, err)
	}
	if _, err := os.Stat(OutputDir(w)); err == nil {
		t.Error("the output directory was made")
	}
	if err := os.Mkdir(OutputDir(w), 0o755); err != nil {
		t.Fatal(err)
	}
	if m, err := CloseWatermarkRead(w); m.Present || err != nil {
		t.Errorf("no file: %+v, %v", m, err)
	}
	if wrote, err := CloseWatermarkWrite(w, "abc"); !wrote || err != nil {
		t.Errorf("wrote %v, %v", wrote, err)
	}
	if m, err := CloseWatermarkRead(w); m.Ref != "abc" || err != nil {
		t.Errorf("read back: %+v, %v", m, err)
	}
	if err := os.Remove(CloseWatermarkPath(w)); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(CloseWatermarkPath(w), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := CloseWatermarkRead(w); err == nil {
		t.Error("a watermark that cannot be read gave no error")
	}
}
