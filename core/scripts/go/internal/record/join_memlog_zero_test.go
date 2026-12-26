package record

import "testing"

// A Render row says the SPEC was re-derived only in the text before its first zero byte.
func TestJoinMemlogZeroByte(t *testing.T) {
	for line, want := range map[string]bool{
		"- (event) Render p2: x " + JoinMemlogPhrase + " b":     true,
		"- (event) Render p2: x\x00 " + JoinMemlogPhrase + " b": false,
		"- (event) Render p2: " + JoinMemlogPhrase + " b\x00 x": true,
	} {
		m := JoinMemlogParse([]byte("- (decision) a\n" + line + "\n"))
		if len(m.Rows) != 2 || m.Rows[1].Kind != JoinMemlogRender || m.Rows[1].Through != want {
			t.Errorf("%q: %+v", line, m.Rows)
		}
	}
}
