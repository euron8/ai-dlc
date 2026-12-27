package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const stampWhole = "version: 0.10.0\ncommit: aaaa111\nskill_version: 0.11.0\nskill_commit: bbbb222\ninstalled_at: 2026-01-02T03:04:05Z\nupstream: https://example.invalid/r\n"

func TestStampParse(t *testing.T) {
	line := func(name, with string) string { // stampWhole with one line put in another's place
		var out []string
		for _, l := range strings.SplitAfter(stampWhole, "\n") {
			if strings.HasPrefix(l, name+":") {
				l = with
			}
			out = append(out, l)
		}
		return strings.Join(out, "")
	}
	for _, row := range []struct{ name, text, machinery string }{
		{"whole", stampWhole, "bbbb222"},
		{"no tool commit line", line("skill_commit", ""), "aaaa111"},
		{"a tool commit line that names nothing", line("skill_commit", "skill_commit:\n"), "?"},
		{"the same with blanks", line("skill_commit", "skill_commit: \t \n"), "?"},
		{"no blank after the colon", line("skill_commit", "skill_commit:cccc333\n"), "cccc333"},
		{"the same line twice", stampWhole + "commit: aaaa111\n", "bbbb222"},
		{"a line it does not know", "note: two words\n" + stampWhole, "bbbb222"},
		{"one line", "0.9.0 @ abc1234\n", "abc1234"},
		{"one line and no end", "0.9.0 @ abc1234", "abc1234"},
	} {
		s, err := StampParse([]byte(row.text))
		if err != nil {
			t.Errorf("%s: %v", row.name, err)
			continue
		}
		got, err := s.Machinery()
		if err != nil {
			got = "?"
		}
		if got != row.machinery {
			t.Errorf("%s: the tool is at %q, want %q", row.name, got, row.machinery)
		}
		if s.Legacy != strings.HasPrefix(row.name, "one line") {
			t.Errorf("%s: Legacy is %v", row.name, s.Legacy)
		}
	}
	for name, text := range map[string]string{
		"empty": "", "a line end": "\n", "no commit line": line("commit", ""), "a commit line that names nothing": line("commit", "commit:\n"),
		"two commits": stampWhole + "commit: cccc333\n", "two words": line("commit", "commit: aaaa111 bbbb222\n"),
		"a carriage return": line("commit", "commit: aaaa111\r\n"), "a no-break space": line("commit", "commit: aaaa\u00a0111\n"),
		"a NUL": line("commit", "commit: aaaa\x00111\n"), "bytes that are not UTF-8": line("commit", "commit: aaaa\xff111\n"),
		"an escape": line("upstream", "upstream: a\x1bb\n"), "a mark before the one line": "\ufeff0.9.0 @ abc1234\n",
		"one line and more words": "0.9.0 @ abc1234 dirty\n", "one line, no commit": "0.9.0 @ main\n", "one line, two numbers": "0.9 @ abc1234\n",
		"any other text": "hello abc1234\n", "one line indented": " 0.9.0 @ abc1234\n", "wider numbers": "０.9.0 @ abc1234\n",
	} {
		if s, err := StampParse([]byte(text)); err == nil {
			t.Errorf("%s was read as %+v", name, s)
		}
	}
}

func TestStampWrite(t *testing.T) {
	basetest.Beside(t)
	_, p := openProj(t)
	at := filepath.Join(p.Root(), StampRel)
	rule, tool := &StampPair{"1.0.0", "1111aaa"}, &StampPair{"2.0.0", "2222bbb"}
	if _, present, err := StampRead(p); err != nil || present {
		t.Errorf("no stamp: %v %v", present, err)
	}
	if StampWrite(p, rule, nil) == nil {
		t.Error("a stamp that is not there was written")
	}
	for _, row := range []struct {
		name, text  string
		rule, skill *StampPair
		want        string // "" for a refusal
	}{
		{"both", "x: y z\n" + stampWhole, rule, tool, "x: y z\nversion: 1.0.0\ncommit: 1111aaa\nskill_version: 2.0.0\nskill_commit: 2222bbb\ninstalled_at: 2026-01-02T03:04:05Z\nupstream: https://example.invalid/r\n"},
		{"the rulebook's", stampWhole, rule, nil, "version: 1.0.0\ncommit: 1111aaa\nskill_version: 0.11.0\nskill_commit: bbbb222\ninstalled_at: 2026-01-02T03:04:05Z\nupstream: https://example.invalid/r\n"},
		{"the tool's", stampWhole, nil, tool, "version: 0.10.0\ncommit: aaaa111\nskill_version: 2.0.0\nskill_commit: 2222bbb\ninstalled_at: 2026-01-02T03:04:05Z\nupstream: https://example.invalid/r\n"},
		{"neither", stampWhole, nil, nil, stampWhole},
		{"no tool lines", "version: 0.1.0\ncommit: aaaa111\nupstream: u", nil, tool, "version: 0.1.0\ncommit: aaaa111\nskill_version: 2.0.0\nskill_commit: 2222bbb\nupstream: u"},
		{"one tool line, ahead", "skill_version: 9.9.9\nversion: 0.1.0\ncommit: aaaa111\n", rule, tool, "version: 1.0.0\ncommit: 1111aaa\nskill_version: 2.0.0\nskill_commit: 2222bbb\n"},
		{"one tool line, after", "version: 0.1.0\ncommit: aaaa111\nskill_commit:\n", nil, tool, "version: 0.1.0\ncommit: aaaa111\nskill_version: 2.0.0\nskill_commit: 2222bbb\n"},
		{"no tool lines, the rulebook's", "version: 0.1.0\ncommit: aaaa111\n", rule, nil, "version: 1.0.0\ncommit: 1111aaa\nskill_version: 0.1.0\nskill_commit: aaaa111\n"},
		{"the tool's version alone, the rulebook's", "version: 0.1.0\ncommit: aaaa111\nskill_version: 0.2.0\n", rule, nil, "version: 1.0.0\ncommit: 1111aaa\nskill_version: 0.2.0\nskill_commit: aaaa111\n"},
		{"the commit twice, both", "version: 0.1.0\ncommit: aaaa111\ncommit: aaaa111\n", rule, rule, "version: 1.0.0\ncommit: 1111aaa\nskill_version: 1.0.0\nskill_commit: 1111aaa\ncommit: 1111aaa\n"},
		{"a tool line that names nothing, the rulebook's", "version: 0.1.0\ncommit: aaaa111\nskill_commit:\n", rule, nil, "version: 1.0.0\ncommit: 1111aaa\nskill_commit:\n"},
		{"one line", "0.9.0 @ abc1234\n", rule, tool, ""},
		{"no version line", "commit: aaaa111\n", rule, nil, ""},
		{"half a pair", stampWhole, &StampPair{"1.0.0", ""}, nil, ""},
		{"a pair with a line end", stampWhole, &StampPair{"1.0.0", "1111aaa\nx"}, nil, ""},
	} {
		must(t, os.WriteFile(at, []byte(row.text), 0o640))
		err := StampWrite(p, row.rule, row.skill)
		got, _ := os.ReadFile(at)
		want := row.want
		if want == "" {
			want = row.text
		}
		if (err != nil) != (row.want == "") || string(got) != want {
			t.Errorf("%s: %v, and the stamp reads\n%s", row.name, err, got)
		}
		if info, _ := os.Stat(at); info.Mode().Perm() != 0o640 {
			t.Errorf("%s: the stamp's mode is now %v", row.name, info.Mode())
		}
	}
	must(t, os.Rename(at, at+".far"))
	must(t, os.Symlink(at+".far", at))
	if StampWrite(p, rule, nil) == nil {
		t.Error("a stamp that is a link was written through or replaced")
	}
}

// forgetful is a disk that says yes to a write and keeps nothing.
type forgetful struct{ base.FS }

func (forgetful) WriteFile(string, []byte, uint32) error { return nil }

func TestStampWriteReadsBack(t *testing.T) {
	basetest.Beside(t)
	w, p := openProj(t)
	put(t, w.Root, StampRel, "version: 1.0.0\ncommit: 1111aaa\n")
	w.FS = forgetful{w.FS}
	lying, err := ProjOpen(w, p.Root())
	must(t, err)
	if err := StampWrite(lying, &StampPair{Version: "2.0.0", Commit: "2222bbb"}, nil); err == nil || !strings.Contains(err.Error(), "does not read back") {
		t.Errorf("a write that did nothing: %v", err)
	}
}
