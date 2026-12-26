package round

import (
	"bytes"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// mergeFenceCases are hand inputs: want marks each line `x` for fenced and `.` for not; open is the open line.
var mergeFenceCases = []struct {
	name, data, want string
	open             int
}{
	{"empty", "", "", 0},
	{"one empty line", "\n", ".", 0},
	{"backticks", "a\n```\nb\n```\nc\n", ".xxx.", 0},
	{"tildes", "a\n~~~\nb\n~~~\nc\n", ".xxx.", 0},
	{"two characters are no fence", "``\na\n~~\n", "...", 0},
	{"longer closer", "```\na\n`````\nb\n", "xxx.", 0},
	{"shorter closer", "````\na\n```\nb\n", "xxxx", 1},
	{"closer with info string", "```\na\n``` go\nb\n", "xxxx", 1},
	{"closer with blanks after it", "```\na\n``` \t\nb\n", "xxx.", 0},
	{"closer with a no-break space after it", "```\na\n```\u00a0\nb\n", "xxxx", 1},
	{"info string", "```go x\na\n```\nb\n", "xxx.", 0},
	{"indented", "      ```\na\n\t\t```\nb\n", "xxx.", 0},
	{"backtick in a backtick info string", "```a`b\nc\n", "..", 0},
	{"backticks in a tilde info string", "~~~ ```\na\n```\n~~~\nb\n", "xxxx.", 0},
	{"other character does not close", "```\n~~~\n```\nb\n", "xxx.", 0},
	{"nested", "````\n```\na\n```\n````\nb\n", "xxxxx.", 0},
	{"text before the run", "a ```\nb\n", "..", 0},
	{"unclosed", "a\n```\nb\n", ".xx", 2},
	{"second fence unclosed", "```\n```\na\n~~~\nb\n", "xx.xx", 4},
	{"CRLF does not close", "```\r\na\r\n```\r\nb\r\n", "xxxx", 1},
	{"CRLF opener, LF closer", "```\r\na\r\n```\nb\n", "xxx.", 0},
	{"lone CR ends no line", "a\r```\nb\n", "..", 0},
	{"no final newline", "```\na\n```", "xxx", 0},
	{"no final newline, unclosed", "a\n```", ".x", 2},
	{"NUL ends the line's text", "```\x00`\na\n```\x00x\nb\n", "xxx.", 0},
	{"NUL before the run", "\x00```\na\n", "..", 0},
	{"non-UTF-8 byte", "```\xff\n\xfe\n```\nb\n", "xxx.", 0},
	{"non-UTF-8 byte after a closer", "```\n```\xff\nb\n", "xxx", 1},
}

func mergeFenceShow(fenced []bool) string {
	var b strings.Builder
	for _, in := range fenced {
		if in {
			b.WriteByte('x')
		} else {
			b.WriteByte('.')
		}
	}
	return b.String()
}

// mergeFencePrefixes is the data up to and with each of the first n lines, the empty prefix first.
func mergeFencePrefixes(data []byte, n int) [][]byte {
	out := [][]byte{nil}
	at := 0
	for range n {
		if nl := bytes.IndexByte(data[at:], '\n'); nl >= 0 {
			at += nl + 1
			out = append(out, data[:at:at])
		} else {
			at = len(data)
			out = append(out, append(data[:at:at], '\n'))
		}
	}
	return out
}

// mergeFenceAdvReader derives the answer from what MergeAdvFindings reports. After each line a block end and a
// finding are appended: the finding is counted only when no fence is open there. A provenance key appended
// instead is kept only when a block is open there.
func mergeFenceAdvReader(data []byte) (fenced []bool, open int) {
	fenceAfter := func(pre []byte) bool {
		p := MergeAdvFindings(append(pre[:len(pre):len(pre)], mergeAdvBlockClose+"\n## Findings\n### MAJOR X-1\n"...), "stories", "")
		return len(p.Findings) == 0 || p.Findings[len(p.Findings)-1].Line != bytes.Count(pre, []byte("\n"))+3
	}
	blockAfter := func(pre []byte) (bool, int) {
		p := MergeAdvFindings(append(pre[:len(pre):len(pre)], "probe_key: 1\n"...), "stories", "")
		_, in := p.Field("probe_key")
		return in, p.Starts + p.Ends
	}
	prefixes := mergeFencePrefixes(data, len(mergeAdvLines(data)))
	was, wasBlock, marks := false, false, 0
	for _, pre := range prefixes[1:] {
		is := fenceAfter(pre)
		isBlock, n := blockAfter(pre)
		fenced = append(fenced, (was || is) && !wasBlock && !isBlock && n == marks)
		was, wasBlock, marks = is, isBlock, n
	}
	return fenced, MergeAdvFindings(data, "stories", "").OpenFence
}

// mergeFenceReviewReader does the same with the finding count of mergeReviewParse.
func mergeFenceReviewReader(data []byte) (fenced []bool, open int) {
	was := false
	for i, pre := range mergeFencePrefixes(data, len(mergeReviewLines(data)))[1:] {
		s := mergeReviewParse(append(pre[:len(pre):len(pre)], "## Findings\n#### X\n"...), "", "")
		is := len(s.Findings) == 0 || s.Findings[len(s.Findings)-1].Line != i+3
		fenced = append(fenced, was || is)
		if !is {
			open = 0
		} else if !was {
			open = i + 1
		}
		was = is
	}
	return fenced, open
}

// mergeFenceWalk is mergeReviewFence over the lines, as mergeReviewParse walks them.
func mergeFenceWalk(data []byte) (fenced []bool) {
	var fence mergeReviewFence
	for _, line := range mergeReviewLines(data) {
		fenced = append(fenced, fence.Skip(line))
	}
	return fenced
}

func mergeFenceCheckAdv(t *testing.T, data []byte) {
	t.Helper()
	got, open := MergeAdvFenceLines(data)
	want, wantOpen := mergeFenceAdvReader(data)
	if !slices.Equal(got, want) || open != wantOpen {
		t.Fatalf("%q: MergeAdvFenceLines %s open %d, the reader %s open %d", data, mergeFenceShow(got), open, mergeFenceShow(want), wantOpen)
	}
}

func mergeFenceCheckReview(t *testing.T, data []byte) {
	t.Helper()
	got, open := MergeReviewFenceLines(data)
	want, wantOpen := mergeFenceReviewReader(data)
	if !slices.Equal(got, want) || open != wantOpen {
		t.Fatalf("%q: MergeReviewFenceLines %s open %d, the reader %s open %d", data, mergeFenceShow(got), open, mergeFenceShow(want), wantOpen)
	}
	if walk := mergeFenceWalk(data); !slices.Equal(got, walk) {
		t.Fatalf("%q: MergeReviewFenceLines %s, the walk %s", data, mergeFenceShow(got), mergeFenceShow(walk))
	}
}

func TestMergeFenceLinesCases(t *testing.T) {
	for _, c := range mergeFenceCases {
		t.Run(c.name, func(t *testing.T) {
			for name, read := range map[string]func([]byte) ([]bool, int){"adversarial": MergeAdvFenceLines, "review": MergeReviewFenceLines} {
				if got, open := read([]byte(c.data)); mergeFenceShow(got) != c.want || open != c.open {
					t.Errorf("%s: %s open %d, want %s open %d", name, mergeFenceShow(got), open, c.want, c.open)
				}
			}
			mergeFenceCheckAdv(t, []byte(c.data))
			mergeFenceCheckReview(t, []byte(c.data))
		})
	}
}

// TestMergeFenceLinesPart holds the inputs on which the two readings part.
func TestMergeFenceLinesPart(t *testing.T) {
	for _, c := range []struct {
		name, data, adv, review string
		advOpen, reviewOpen     int
	}{
		{"closer inside a block", "```\n" + mergeAdvBlockOpen + "\n```\n" + mergeAdvBlockClose + "\na\n", "x...x", "xxx..", 1, 0},
		{"opener inside a block", mergeAdvBlockOpen + "\n```\n" + mergeAdvBlockClose + "\na\n", "....", ".xxx", 0, 2},
		{"block of plain lines inside a fence", "```\n" + mergeAdvBlockOpen + "\nk: v\n" + mergeAdvBlockClose + "\n```\na\n", "x...x.", "xxxxx.", 0, 0},
		{"marker line that is a fence line", "``` " + mergeAdvBlockOpen + "\na\n", "..", "xx", 0, 1},
		{"block never closed", mergeAdvBlockOpen + "\n```\na\n", "...", ".xx", 0, 2},
		{"both markers on one line open a block", mergeAdvBlockOpen + " " + mergeAdvBlockClose + "\n```\na\n", "...", ".xx", 0, 2},
		{"last line opens with a NUL", "a\n\x00", "..", ".", 0, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := []byte(c.data)
			if got, open := MergeAdvFenceLines(data); mergeFenceShow(got) != c.adv || open != c.advOpen {
				t.Errorf("adversarial: %s open %d, want %s open %d", mergeFenceShow(got), open, c.adv, c.advOpen)
			}
			if got, open := MergeReviewFenceLines(data); mergeFenceShow(got) != c.review || open != c.reviewOpen {
				t.Errorf("review: %s open %d, want %s open %d", mergeFenceShow(got), open, c.review, c.reviewOpen)
			}
			mergeFenceCheckAdv(t, data)
			mergeFenceCheckReview(t, data)
		})
	}
}

// TestMergeFenceLinesGenerated compares both functions with their readers on generated bytes, and with each other
// where no block line was put in.
func TestMergeFenceLinesGenerated(t *testing.T) {
	basetest.Beside(t)
	rnd := rand.New(rand.NewSource(1))
	const alphabet = "`~ \t#a\r\n"
	var closed, unclosed, parted int
	for n := range 6000 {
		blocks := n%3 == 0
		var b strings.Builder
		for range rnd.Intn(24) {
			if blocks && rnd.Intn(6) == 0 {
				b.WriteString([]string{mergeAdvBlockOpen, mergeAdvBlockClose}[rnd.Intn(2)])
			}
			c := alphabet[rnd.Intn(len(alphabet))]
			switch run := 1 + rnd.Intn(5); {
			case c == '`' || c == '~':
				b.WriteString(strings.Repeat(string(c), run))
			default:
				b.WriteByte(c)
			}
			if rnd.Intn(3) == 0 {
				b.WriteByte('\n')
			}
		}
		data := []byte(b.String())
		mergeFenceCheckAdv(t, data)
		mergeFenceCheckReview(t, data)
		adv, advOpen := MergeAdvFenceLines(data)
		review, reviewOpen := MergeReviewFenceLines(data)
		same := slices.Equal(adv, review) && advOpen == reviewOpen
		switch {
		case !same && !blocks:
			t.Fatalf("%q: adversarial %s open %d, review %s open %d", data, mergeFenceShow(adv), advOpen, mergeFenceShow(review), reviewOpen)
		case !same:
			parted++
		}
		if reviewOpen != 0 {
			unclosed++
		} else if slices.Contains(review, true) {
			closed++
		}
	}
	if closed < 100 || unclosed < 100 || parted < 100 {
		t.Fatalf("inputs with only closed fences %d, with an open one %d, parting the readings %d: too few of one kind", closed, unclosed, parted)
	}
}
