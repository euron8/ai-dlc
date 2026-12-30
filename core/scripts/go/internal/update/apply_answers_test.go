package update

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const answersWhen = "2030-01-01T00:00:00Z"

var answersDigest = strings.Repeat("a1", 32)

func answersEntry(heading, question, body string) string {
	return record.DecHistFormat(record.DecHistEntry{Heading: heading, After: []string{question}, Body: body})
}

// The word an answer opens with, by the newest answer that quotes the whole digest. An entry about the digest whose answer cannot
// be read leaves no word, and the one before it does not come back.
func TestApplyAnswerVerb(t *testing.T) {
	basetest.Beside(t)
	d, ask := answersDigest, answersWhen+applyAnswerHead
	q := "- Question 1: " + d + "?"
	good := answersEntry(ask, q, "Keep it")
	for _, c := range []struct {
		name, text, verb string
		ok               bool
	}{
		{"an answer", good, "Keep", true},
		{"with the word before it", answersEntry(ask, q, "PULL Delete it"), "Delete", true},
		{"more lines after it", answersEntry(ask, q, "Keep it\nDelete"), "Keep", true},
		{"the word on the second line", answersEntry(ask, q, "No\nKeep"), "No", true},
		{"another entry after it", good + answersEntry(ask, "- Question 1: other", "No"), "Keep", true},
		{"the newer of two", good + answersEntry(ask, q, "Delete"), "Delete", true},
		{"the ask's own words, with their badge", answersEntry(ask, q, "PULL Keep "+d+" (Recommended)"), "Keep", true},
		{"a word that only begins so", answersEntry(ask, q, "Keeping it is wrong"), "Keeping", true},
		{"the newer of a damaged one and a whole one", strings.Replace(answersEntry(ask, q, "Delete it"), "Delete it", "Delete it now", 1) + good, "Keep", true},
		{"a damaged one to another ask after it", good + answersEntry(ask, "- Question 1: "+strings.Repeat("b2", 32)+"\n## x", "Delete it"), "Keep", true},
		{"a typed message that quotes the ask after it", good + answersEntry(answersWhen+" -- USER_PAUSE", q, "Delete it"), "Keep", true},
		{"a no-break space after the word", answersEntry(ask, q, "Keep\u00a0it"), "Keep\u00a0it", true},

		{"a newer one that is blank", good + answersEntry(ask, q, " \t"), "", true},
		{"a newer one that is a CR", good + answersEntry(ask, q, "\r"), "", true},
		{"a newer one with a NUL", good + answersEntry(ask, q, "Delete\x00"), "", true},
		{"a newer one with a NUL in its question", good + answersEntry(ask, "- Question\x00 1: "+d, "Delete"), "", true},
		{"a newer one with the digest in another field", good + answersEntry(ask, "- Header: "+d, "Delete"), "", true},
		{"a newer one whose heading has two words before", good + answersEntry("a b"+applyAnswerHead, q, "Delete"), "", true},
		{"a newer one with a second heading in it", good + answersEntry(ask, q+"\n## x", "Delete"), "", true},
		{"a newer one with no count", good + strings.Replace(answersEntry(ask, q, "Delete"), "- Bytes: 6\n", "", 1), "", true},
		{"a newer one with a count that is too long", good + strings.Replace(answersEntry(ask, q, "Delete"), "- Bytes: 6\n", "- Bytes: 99\n", 1), "", true},
		{"a newer one with a count that is too short", good + strings.Replace(answersEntry(ask, q, "Delete it"), "Delete it", "Delete it now", 1), "", true},

		{"an empty history", "", "", false},
		{"another digest", answersEntry(ask, "- Question 1: "+strings.Repeat("b2", 32), "Keep"), "", false},
		{"the digest inside a longer run", answersEntry(ask, "- Question 1: ab"+d+"cd", "Keep"), "", false},
		{"the digest and one digit more", answersEntry(ask, "- Question 1: "+d+"F", "Keep"), "", false},
		{"the digest in capitals", answersEntry(ask, "- Question 1: "+strings.ToUpper(d), "Keep"), "", false},
		{"the digest cut to 63", answersEntry(ask, "- Question 1: "+d[:63], "Keep"), "", false},
		{"a typed message", answersEntry(answersWhen+" -- USER_PAUSE", q, "Keep"), "", false},
		{"an entry typed inside an answer", answersEntry(ask, "- Question 1: other", "No\n"+strings.TrimSuffix(good, "\n\n")), "", false},
	} {
		if verb, ok, err := applyAnswerVerb(record.DecHistParse([]byte(c.text), nil, true), d); err != nil || verb != c.verb || ok != c.ok {
			t.Errorf("%s: %q, %v, %v", c.name, verb, ok, err)
		}
	}

	// An entry repeated inside an answer is an earlier one's words.
	quoted := record.DecHistList{Whole: true, Entries: []record.DecHistEntry{{Heading: ask, After: []string{q}, Lines: []record.DecHistLine{{Text: "Keep", Quoted: true}}}}}
	if verb, _, _ := applyAnswerVerb(quoted, d); verb != "" {
		t.Errorf("a quoted first line answered %q", verb)
	}
	quoted.Entries[0].Lines[0].Quoted = false
	if verb, _, _ := applyAnswerVerb(quoted, d); verb != "Keep" {
		t.Errorf("the same line, not quoted: %q", verb)
	}
	for _, bad := range []string{"", "UNAVAILABLE", d[:63], d + "a", strings.ToUpper(d)} {
		h := record.DecHistParse([]byte(good+answersEntry(ask, "- Question 1: "+bad, "Keep")), nil, true)
		if verb, ok, err := applyAnswerVerb(h, bad); verb != "" || ok || err != nil {
			t.Errorf("digest %q: %q, %v, %v", bad, verb, ok, err)
		}
	}
	h := record.DecHistList{Entries: record.DecHistParse([]byte(good), nil, true).Entries}
	if verb, ok, err := applyAnswerVerb(h, d); verb != "" || ok || err == nil {
		t.Errorf("a history not read whole: %q, %v, %v", verb, ok, err)
	}
}
