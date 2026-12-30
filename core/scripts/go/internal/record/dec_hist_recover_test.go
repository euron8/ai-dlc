package record

import (
	"strconv"
	"strings"
	"testing"
)

const decRecoverFrom = "2030-01-02T02:00:00Z"

// decRecoverTagged is a typed request after the window's start that is tagged to the decision.
func decRecoverTagged(id string) string {
	return DecHistFormat(decReqEntry("2030-01-02T02:30:00Z", "(typed)", "stop", "- Pending decision: "+id))
}

// decRecoverCut is a request dated before the window that was cut off in the middle of its body's line.
func decRecoverCut(t *testing.T) string {
	t.Helper()
	return decHistCut(t, DecHistFormat(decReqEntry("2030-01-02T01:00:00Z", "(typed)", "one two")), "two")
}

// decRecoverWordless fails unless the replies are one, of the later time, with no words.
func decRecoverWordless(t *testing.T, name string, got []decReply) {
	t.Helper()
	if len(got) != 1 || !strings.HasPrefix(got[0].Heading, "2030-01-02T02:30:00Z -- ") || len(got[0].Body) != 0 {
		t.Errorf("%s: %+v", name, got)
	}
}

// An entry that a cut entry took into its body holds the decision its tag names, with no words of it listed.
func TestDecRecoverHolds(t *testing.T) {
	lost := decHistCut(t, DecHistFormat(decReqEntry("2030-01-02T01:00:00Z", "(typed)", "x")), "\n"+decTestFence)
	for name, text := range map[string]string{
		"a heading in mid-line":     decRecoverCut(t) + decRecoverTagged("DP-7-1"),
		"a lost closing fence":      lost + "\n" + decRecoverTagged("DP-7-1"),
		"a NUL before the tag's id": decRecoverCut(t) + decRecoverTagged("\x00DP-7-1"),
	} {
		h := decHistsOf([]byte(text), nil)
		for _, newest := range []bool{false, true} {
			decRecoverWordless(t, name, decHistory(h, "DP-7-1", decRecoverFrom, "", newest))
		}
		if got := decHistory(h, "DP-7-2", decRecoverFrom, "", false); len(got) != 0 {
			t.Errorf("%s: another decision: %+v", name, got)
		}
	}
	if got := decHistory(decHistsOf([]byte(decRecoverCut(t)), nil), "DP-7-1", "", "", false); len(got) != 0 {
		t.Errorf("the cut entry alone: %+v", got)
	}
}

// The answers history is recovered the same way, by its question line.
func TestDecRecoverAnswer(t *testing.T) {
	cut := decHistCut(t, DecHistFormat(decAnsEntry("2030-01-02T01:00:00Z", "which?", "one two")), "two")
	h := decHistsOf(nil, []byte(cut+DecHistFormat(decAnsEntry("2030-01-02T02:30:00Z", "DP-7-1 which way?", "left"))))
	decRecoverWordless(t, "the question names it", decHistory(h, "DP-7-1", decRecoverFrom, "", false))
	if got := decHistory(h, "DP-7-2", decRecoverFrom, "", false); len(got) != 0 {
		t.Errorf("another decision: %+v", got)
	}
}

// A pasted or copied entry that is on record holds nothing a second time, and neither does a heading typed into a
// body that the hash shows whole.
func TestDecRecoverNoCopy(t *testing.T) {
	recorded := decRecoverTagged("DP-7-1")
	damaged := recorded + decRecoverCut(t) + "\n"
	changed := strings.Replace(recorded, "\nstop\n", "\nstop now\n", 1)
	typed := "x\n## 2030-01-02T02:40:00Z -- (typed)\n- Pending decision: DP-7-1\ny"
	short := strings.Replace(DecHistFormat(decReqEntry("2030-01-02T02:35:00Z", "(typed)", typed)),
		"- Bytes: "+strconv.Itoa(len(typed))+"\n", "- Bytes: 1\n", 1)
	// The count is right; only the reading that cuts a line at the NUL takes the body for damaged.
	cut := DecHistFormat(decReqEntry("2030-01-02T02:35:00Z", "(typed)", "\x00"+typed))
	// The twins of the two rows that want nothing: the same bodies with a wrong count and a hash that matches nothing.
	unhashed := func(text string, was int) string {
		text = strings.Replace(text, "- Bytes: "+strconv.Itoa(was)+"\n", "- Bytes: 1\n", 1)
		at := strings.Index(text, decHistHash) + len(decHistHash)
		return text[:at] + strings.Repeat("0", 64) + text[at+64:]
	}
	for _, c := range []struct {
		name, text string
		want       int
	}{
		{"a heading typed in a body that holds a NUL", cut, 0},
		{"the same with a hash that matches nothing", unhashed(cut, len(typed)+1), 1},
		{"a pasted entry, quoted", damaged + recorded, 1},
		{"a copy with other words", damaged + changed, 1},
		{"a copy of another session", damaged + strings.Replace(changed, "- Session: s-1", "- Session: s-2", 1), 2},
		{"a heading typed in a body with a wrong count", short, 0},
		{"the same with a hash that matches nothing", unhashed(short, 1), 1},
		{"the same with a second body behind it", short + decTestOpen + "\nz\n" + decTestFence + "\n", 0},
	} {
		if got := decHistory(decHistsOf([]byte(c.text), nil), "DP-7-1", decRecoverFrom, "", false); len(got) != c.want {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
}

// A count that ends on a later entry's closing fence does not hide that entry's tag.
func TestDecCountPastTheNextEntry(t *testing.T) {
	two := DecHistFormat(decReqEntry("2030-01-02T01:00:00Z", "(typed)", "a")) + decRecoverTagged("DP-7-1")
	long := strings.Replace(two, "- Bytes: 1\n",
		"- Bytes: "+strconv.Itoa(strings.LastIndex(two, "\n"+decTestFence)-strings.Index(two, decTestOpen+"\n")-len(decTestOpen+"\n"))+"\n", 1)
	got := decHistory(decHistsOf([]byte(long), nil), "DP-7-1", decRecoverFrom, "", false)
	if len(got) != 1 || strings.Join(got[0].Body, "|") != "stop" {
		t.Errorf("%+v", got)
	}
}

// A recovered entry never counts towards a confirmation; its tag can take one back.
func TestDecRecoverConfirmation(t *testing.T) {
	confirm := DecHistFormat(decReqEntry(decRecoverFrom, "(typed)", "Confirm scope S4", DecScopeTag+"DP-7-1", DecSharedTag+"DP-7-3"))
	entry := DecHistParse([]byte(confirm), nil, false).Entries[0]
	copied := entry
	copied.recovered, copied.Lines = true, nil
	for _, c := range []struct {
		name      string
		byBytes   DecHistEntry
		confirmed bool
	}{
		{"found by both readings", entry, true},
		{"the second only recovered", copied, false},
	} {
		h := decHists{Requests: []DecHistEntry{entry}, RequestsByBytes: []DecHistEntry{c.byBytes}}
		if key, _, _ := decConfirmation(h, "DP-7-1", nil); (key != "") != c.confirmed {
			t.Errorf("%s: %q", c.name, key)
		}
	}
	known := []string{"DP-7-1", "DP-7-3"}
	for _, c := range []struct {
		tag       string
		confirmed bool
	}{{"DP-7-1", false}, {"DP-7-3", true}} {
		h := decHistsOf([]byte(decRecoverCut(t)+decRecoverTagged(c.tag)+confirm), nil)
		key, _, loose := decConfirmation(h, "DP-7-1", known)
		if (key != "") != c.confirmed || len(loose) != 0 {
			t.Errorf("a recovered tag of %s: %q, loose %+v", c.tag, key, loose)
		}
	}
}

// Where a fence typed in the cut entry ends its body, or the cut stands before its body, the entry it took in stands
// in its field lines, and holds from there.
func TestDecRecoverFromFields(t *testing.T) {
	fenced := decHistCut(t, DecHistFormat(decReqEntry("2030-01-02T01:00:00Z", "(typed)", "look\n"+decTestFence+"\ncode two")), "two")
	early := decHistCut(t, DecHistFormat(decReqEntry("2030-01-02T01:00:00Z", "(typed)", "x")), "s-1")
	for name, text := range map[string]string{
		"behind a fence typed in the cut entry": fenced + decRecoverTagged("DP-7-1"),
		"cut before its body":                   early + decRecoverTagged("DP-7-1"),
		"cut inside its heading line":           "## 2030-01-02T01:00:00Z -- (ty" + decRecoverTagged("DP-7-1"),
	} {
		h := decHistsOf([]byte(text), nil)
		for _, newest := range []bool{false, true} {
			decRecoverWordless(t, name, decHistory(h, "DP-7-1", decRecoverFrom, "", newest))
		}
		if got := decHistory(h, "DP-7-2", decRecoverFrom, "", false); len(got) != 0 {
			t.Errorf("%s: another decision: %+v", name, got)
		}
	}
	cut := decHistCut(t, DecHistFormat(decAnsEntry("2030-01-02T01:00:00Z", "which?", "x")), "tu-1")
	answers := cut + DecHistFormat(decAnsEntry("2030-01-02T02:30:00Z", "DP-7-1 which way?", "left"))
	decRecoverWordless(t, "an answer cut before its body", decHistory(decHistsOf(nil, []byte(answers)), "DP-7-1", decRecoverFrom, "", false))

	cut = decHistCut(t, DecHistFormat(decAnsEntry("2030-01-02T01:00:00Z", "which one?", "x")), " one?")
	answers = cut + DecHistFormat(decAnsEntry("2030-01-02T02:30:00Z", "DP-7-1 which way?", "left"))
	decRecoverWordless(t, "an answer cut inside its question", decHistory(decHistsOf(nil, []byte(answers)), "DP-7-1", decRecoverFrom, "", false))

	// In an entry that is not damaged, a question's own text starts nothing, and neither does a heading with no full time.
	for _, c := range []struct {
		line string
		want int
	}{
		{"- Note: why ## 2030-01-02T02:30:00Z -- x", 1},
		{"- Question: why ## 2030-01-02T02:30:00Z -- x", 0},
		{"- Question: why ## 2030-01-02T02:30:00Z -- AskUserQuestion", 0},
		{"- Note: why ## 2030-01-02 -- x", 0},
	} {
		text := DecHistFormat(DecHistEntry{Heading: "2030-01-02T01:00:00Z -- (typed)", Before: []string{"- Session: s-1", c.line},
			After: []string{"- Pending decision: DP-7-1"}, Body: "w"})
		if got := decHistory(decHistsOf([]byte(text), nil), "DP-7-1", decRecoverFrom, "", false); len(got) != c.want {
			t.Errorf("%q: %+v", c.line, got)
		}
	}
}

// An entry read only inside a body that its hash shows whole does not make a later entry of the same bytes a quote:
// that one is listed and holds. Alone, the one inside the body is typed text and holds nothing.
func TestDecRecoverEntryAfterItsBody(t *testing.T) {
	inner := decRecoverTagged("DP-7-1")
	body := "go\n" + decTestFence + "\n\n" + inner + "end"
	outer := strings.Replace(DecHistFormat(decReqEntry("2030-01-02T02:35:00Z", "(typed)", body)),
		"- Bytes: "+strconv.Itoa(len(body))+"\n", "- Bytes: 2\n", 1)
	got := decHistory(decHistsOf([]byte(outer+inner), nil), "DP-7-1", decRecoverFrom, "", false)
	if len(got) != 1 || strings.Join(got[0].Body, "|") != "stop" {
		t.Errorf("the entry after the body: %+v", got)
	}
	if got := decHistory(decHistsOf([]byte(outer), nil), "DP-7-1", decRecoverFrom, "", false); len(got) != 0 {
		t.Errorf("the body alone: %+v", got)
	}
}

// A body over the cap is not hashed to its end and stands on its count; at the cap it is.
func TestDecHistProvenCap(t *testing.T) {
	const head = "go\n" + decTestFence + "\n"
	for _, c := range []struct {
		size      int
		malformed bool
	}{{decHistProvenCap, true}, {decHistProvenCap + 1, false}} {
		body := head + strings.Repeat("x", c.size-len(head))
		text := strings.Replace(DecHistFormat(decReqEntry("2030-01-02T02:00:00Z", "(typed)", body)),
			"- Bytes: "+strconv.Itoa(len(body))+"\n", "- Bytes: 2\n", 1)
		got := DecHistParse([]byte(text), nil, false).Entries
		if len(got) != 1 || got[0].Malformed != c.malformed || !c.malformed && got[0].Body != "go" {
			t.Errorf("a body of %d bytes: %d entries, malformed %v", c.size, len(got), got[0].Malformed)
		}
	}
}

// The hash is over the lines as they stand, a CR at a line's end included.
func TestDecHistProvenCRLF(t *testing.T) {
	body := "go\r\n" + decTestFence + "\nbut\r\nnot yet"
	text := strings.Replace(DecHistFormat(decReqEntry("2030-01-02T02:00:00Z", "(typed)", body)),
		"- Bytes: "+strconv.Itoa(len(body))+"\n", "- Bytes: 3\n", 1)
	got := DecHistParse([]byte(text), nil, false).Entries
	if len(got) != 1 || !got[0].Malformed || got[0].Body != body {
		t.Errorf("%+v", got)
	}
}
