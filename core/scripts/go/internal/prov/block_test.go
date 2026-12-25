package prov

import (
	"strings"
	"testing"
)

func TestTextTranslatesNewlinesAndRefusesBadBytes(t *testing.T) {
	got, ok := Text([]byte("a\r\nb\rc\n\r\n"))
	if !ok || got != "a\nb\nc\n\n" {
		t.Errorf("Text = %q, %v", got, ok)
	}
	if _, ok := Text([]byte("a\xffb")); ok {
		t.Error("a byte that is no UTF-8 was accepted")
	}
	if got, ok := Text([]byte("caf\u00e9 \u2028")); !ok || got != "caf\u00e9 \u2028" {
		t.Errorf("valid text changed: %q, %v", got, ok)
	}
}

func TestWhitespaceSet(t *testing.T) {
	for _, r := range []rune{'\t', '\n', '\v', '\f', '\r', 0x1c, 0x1d, 0x1e, 0x1f, ' ', 0x85, 0xa0, 0x1680, 0x2000, 0x200a, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000} {
		if !isSpace(r) {
			t.Errorf("U+%04X is not in the set", r)
		}
	}
	for _, r := range []rune{'a', 0x1b, 0x200b, 0x180e, 0xfeff, 0x2060} {
		if isSpace(r) {
			t.Errorf("U+%04X is in the set", r)
		}
	}
	if got := trimRight("x \u00a0\x1f\n"); got != "x" {
		t.Errorf("trimRight = %q", got)
	}
}

func TestLinesSplitsWhereTheShellDid(t *testing.T) {
	got := lines("a\nb\vc\fd\x1ce\x1df\x1eg\u0085h\u2028i\u2029j\n")
	if strings.Join(got, "|") != "a|b|c|d|e|f|g|h|i|j" {
		t.Errorf("lines = %q", got)
	}
	if got := lines("a\n\nb"); strings.Join(got, "|") != "a||b" {
		t.Errorf("lines = %q", got)
	}
	if got := lines(""); len(got) != 0 {
		t.Errorf("lines of nothing = %q", got)
	}
}

func TestWidenSpace(t *testing.T) {
	s := tSchema(t, nil)
	re := s.Patterns["transcript_citation"]
	for v, want := range map[string]bool{
		"a.jsonl@abcdef1": true, "a b@abcdef1": false, "a\u00a0b@abcdef1": false, "a\u2003b@abcdef1": false, "a\x1fb@abcdef1": false,
	} {
		if matchWhole(re, v) != want {
			t.Errorf("citation %q: %v, want %v", v, !want, want)
		}
	}
	if got := widenSpace(`a\sb[^\s@]\d\\s[]\s]`); strings.Count(got, `\x{a0}`) != 3 || !strings.Contains(got, `\d\\s[]`) {
		t.Errorf("widenSpace = %q", got)
	}
}

// Must-not 38: the two readings stay two, and each gives the field of the block it names.
func TestStrictAndLooseReaders(t *testing.T) {
	s := tSchema(t, nil)
	a, b := skillBlock("bmad-prd"), skillBlock("bmad-party-mode")
	text := doc(a.block(), b.block())
	strict := Blocks(s, text)
	if len(strict) != 2 {
		t.Fatalf("strict reader found %d blocks, want 2", len(strict))
	}
	for i, want := range []string{"bmad-prd", "bmad-party-mode"} {
		f, _, ok := Fields(s, strict[i].Body)
		if !ok || f.Get("skill") != want {
			t.Errorf("strict block %d cites %q, want %q", i, f.Get("skill"), want)
		}
		if text[strict[i].Start:strict[i].End] != []kv{a, b}[i].block() {
			t.Errorf("strict block %d's offsets do not span its envelope", i)
		}
	}
	if strict[0].Line != 5 || strict[1].Line != 16 {
		t.Errorf("strict lines %d, %d, want 5, 16", strict[0].Line, strict[1].Line)
	}

	// The loose reading opens on a line that merely holds the marker and need not close; the strict
	// reading takes neither.
	odd := "intro\nsee " + tMarker + " here\nskill: bmad-party-mode\nmore\n"
	if got := Blocks(s, odd); len(got) != 0 {
		t.Errorf("strict reader took a marker line as a block: %d", len(got))
	}
	loose := LooseBlocks(s, odd)
	if len(loose) != 1 || loose[0].Closed || loose[0].Line != 2 || !strings.Contains(loose[0].Body, "skill: bmad-party-mode") {
		t.Fatalf("loose reader: %+v", loose)
	}
	// A second marker line while a block is open starts a new block.
	two := tOpen + "\nskill: one\n" + tOpen + "\nskill: two\n" + tClose + "\nafter\n"
	loose = LooseBlocks(s, two)
	if len(loose) != 2 || loose[0].Closed || !loose[1].Closed || strings.Contains(loose[1].Body, "after") || !strings.Contains(loose[1].Body, "skill: two") {
		t.Fatalf("loose reader on a block opened twice: %+v", loose)
	}
	// On well-formed text both agree on what each block holds.
	loose = LooseBlocks(s, text)
	if len(loose) != 2 || loose[0].Line != 5 || loose[1].Line != 16 {
		t.Fatalf("loose reader on well-formed text: %+v", loose)
	}
	f, _, _ := Fields(s, loose[1].Body)
	if f.Get("skill") != "bmad-party-mode" || f.Get("mode") != "subagent" {
		t.Errorf("loose block 2 fields: %+v", f)
	}
}

// BL-1390, pinned at parity: an envelope quoted inside a code fence is read as a block by both readers.
// The build that changes this has these two places to change.
func TestFencedEnvelopeIsReadStrict(t *testing.T) {
	s := tSchema(t, nil)
	text := "# T\n\n```\n" + skillBlock("bmad-prd").block() + "\n```\n"
	if got := Blocks(s, text); len(got) != 1 {
		t.Errorf("strict reader: %d blocks in a fence, pinned at 1", len(got))
	}
	// So it meets a pin, and a stamp removes it from the story's body.
	wantPass(t, "a fenced block meets the pin", judge(t, s, text, require("bmad-prd")))
	if strings.Contains(storyBody(s, text), "skill:") {
		t.Error("the body keeps a fenced block's fields, pinned as removed")
	}
}

func TestFencedEnvelopeIsReadLoose(t *testing.T) {
	s := tSchema(t, nil)
	text := "# T\n\n```\n" + skillBlock("bmad-party-mode").block() + "\n```\n"
	if got := LooseBlocks(s, text); len(got) != 1 {
		t.Errorf("loose reader: %d blocks in a fence, pinned at 1", len(got))
	}
	if _, _, hit := strayIn(s, text); !hit {
		t.Error("the stray decision does not report a fenced party-mode block, pinned as reported")
	}
}

func TestFieldsRules(t *testing.T) {
	s := tSchema(t, nil)
	f, _, ok := Fields(s, "skill: a\nlead_role: # nothing\nnote: # kept\nmode: x  # why\nskill: b\nwrapped: one\n\ttwo\n")
	if !ok {
		t.Fatal("a readable body was refused")
	}
	for k, want := range map[string]string{"skill": "b", "lead_role": "", "note": "# kept", "mode": "x", "wrapped": "one two"} {
		if f.Get(k) != want {
			t.Errorf("%s = %q, want %q", k, f.Get(k), want)
		}
	}
	if strings.Join(f.Keys, ",") != "skill,lead_role,note,mode,wrapped" {
		t.Errorf("keys %v", f.Keys)
	}
	if _, bad, ok := Fields(s, "skill: a\n- a list item\n"); ok || bad != "- a list item" {
		t.Errorf("a line that is no field: ok %v, bad %q", ok, bad)
	}
	if _, _, ok := Fields(s, "Skill: a\n"); ok {
		t.Error("an upper-case key was read as a field")
	}
}

// Must-not 30: the hash is the one the shell wrote for the same bytes. Each row's hash was written by the
// shipping stamper, run once by hand on these bytes in a scratch directory; the nine shapes share a body
// where the shell's rules say they do.
func TestBodyShaIsTheShellsHash(t *testing.T) {
	s := tSchema(t, nil)
	b := native().block()
	const plain = "6d6b1f9506ede67e603e31ab0c6cf18aabd9672566f4fc4771bc7fc606b26418"
	for _, row := range []struct{ name, raw, sha string }{
		{"newlines", "# Story\n\nBody line.\n", plain},
		{"carriage return and newline", "# Story\r\n\r\nBody line.\r\n", plain},
		{"lone carriage returns", "# Story\r\rBody line.\r", plain},
		{"no final newline", "# Story\n\nBody line.", plain},
		{"a no-break space at the end", "# Story\n\nBody line.\u00a0\n", plain},
		{"a unit separator at the end", "# Story\n\nBody line.\x1f\n", plain},
		{"a block mid-file", "# Story\n\n" + b + "\n\nAfter the block.\n", "0b3b755fd8ff7520360023bc552ec4dc48314a574575e78c1d710c74c25aad3f"},
		{"two blocks", "# Story\n\n" + b + "\nBetween.\n" + b + "\n", "3cec8ec5ba779ae56dc5a83c57d8e0057cc597ba029db672080e911b1607161e"},
		{"a fenced envelope", "# Story\n\n```\n" + b + "\n```\n\nTail.\n", "40c1f797f974be615c72d7443aefc7f8c4b3bec1b44f98fdee7d449993e39973"},
	} {
		text, ok := Text([]byte(row.raw))
		if !ok {
			t.Fatalf("%s: not text", row.name)
		}
		if got := BodySha(s, text); got != row.sha {
			t.Errorf("%s: BodySha %s, the shell wrote %s", row.name, got, row.sha)
		}
	}
	// The hash does not cover the block: stamping does not move it.
	text := "# Story\n\nBody line.\n"
	if BodySha(s, text+"\n"+b+"\n") != plain {
		t.Error("the hash of a stamped story differs from the hash of its body")
	}
	if BodySha(s, "# Story\n\nBody line!\n") == plain {
		t.Error("a changed body kept its hash")
	}
}
