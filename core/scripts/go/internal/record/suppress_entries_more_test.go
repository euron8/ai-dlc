package record

import (
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// The authorization text is the first label's that has any; the time is the first stamp under any label.
func TestSuppressEntriesAuthLabels(t *testing.T) {
	const label = "**Operator authorization:**"
	const early, late = "2028-11-01T00:00:00", "2029-01-01T00:00:00"
	for name, c := range map[string]struct {
		lines      []string
		text, time string
		at         int
	}{
		"an empty label, then a filled one":       {[]string{label, label + " \"q\" " + late + "Z"}, "\"q\" " + late + "Z", late, 2},
		"empty, then text, then text with a time": {[]string{label, label + " \"q\" none", label + " \"r\" " + late}, "\"q\" none", late, 2},
		"two filled labels, the later time first": {[]string{label + " \"q\" " + late, label + " \"r\" " + early}, "\"q\" " + late, late, 2},
		"a time to the minute":                    {[]string{label + " 2029-01-01T00:00Z | \"q\""}, "2029-01-01T00:00Z | \"q\"", "2029-01-01T00:00", 2},
		"a day alone, then a time":                {[]string{label + " 2029-01-01 | \"q\"", label + " " + late}, "2029-01-01 | \"q\"", late, 2},
		"two labels on one line":                  {[]string{label + " \"q\" " + early + " " + label + " \"r\" " + late}, "\"r\" " + late, late, 2},
	} {
		e := suppressDoc(append([]string{"## r"}, c.lines...)...).Records[0]
		if e.AuthLine != c.text || e.AuthTime != c.time || e.AuthLineNo != c.at {
			t.Errorf("%s: %q %q at %d, want %q %q at %d", name, e.AuthLine, e.AuthTime, e.AuthLineNo, c.text, c.time, c.at)
		}
	}
}

// Which blanks stand before a check's number, before an inline entry's status word and after its colon.
func TestSuppressEntriesWhichBlanks(t *testing.T) {
	word := "S" + "tatus:"
	for _, c := range []struct {
		blank string
		is    bool
	}{
		{" ", true}, {"\t", true}, {" \t", true}, {"\u2003", false}, {"\u3000", false}, {"\u202f", false}, {"\u0085", false},
	} {
		if got := suppressDoc("## r", "Check"+c.blank+"5").Records[0].Named; (len(got) == 1) != c.is {
			t.Errorf("%q before a number: named %q", c.blank, got)
		}
		if got := suppressDoc("**[A]**" + c.blank + word + " RESOLVED").Inline; (len(got) == 1) != c.is {
			t.Errorf("%q before the status word: %+v", c.blank, got)
		}
		want := "(none)"
		if c.is {
			want = "RESOLVED"
		}
		if got := suppressDoc("**[A]** " + word + c.blank + "RESOLVED").Inline; len(got) != 1 || got[0].Status != want {
			t.Errorf("%q after the colon: %+v, want %s", c.blank, got, want)
		}
	}
}

// A document whose lines cannot be told apart is refused, naming the line; the nearest document that reads one
// way only is read.
func TestSuppressEntriesRefused(t *testing.T) {
	const nb = "\u00a0"
	word := "S" + "tatus:"
	opener := "**[A]** " + word + " OPEN"
	const auth = "**Operator authorization:**"
	for name, c := range map[string]struct {
		lines []string
		line  int // 0: read
	}{
		"a heading ending in a no-break space":              {[]string{"## a" + nb}, 1},
		"a heading holding one inside":                      {[]string{"## a" + nb + "b"}, 0},
		"one before a check's number":                       {[]string{"## r", "names Check" + nb + "5 here"}, 2},
		"one after a check's number":                        {[]string{"## r", "names Check 5" + nb + "here"}, 0},
		"one in prose":                                      {[]string{"## r", "some" + nb + "prose", opener, "Check 5"}, 0},
		"an inline opener written with one":                 {[]string{"## r", suppressBold + " RESOLVED", "**[A]**" + nb + word + " OPEN"}, 3},
		"one after an inline opener's colon":                {[]string{"## r", "**[A]** " + word + nb + "OPEN"}, 2},
		"a line of only one inside an inline span":          {[]string{"## r", opener, nb, "Check 5"}, 3},
		"a line of only one outside any span":               {[]string{"## r", nb, "Check 5"}, 0},
		"a line of only one closing a span, nothing after":  {[]string{"## r", opener, nb}, 3},
		"an authorization label followed by one":            {[]string{"## r", auth + nb, auth + " \"q\" 2029-01-01T00:00:00"}, 2},
		"an authorization text holding one":                 {[]string{"## r", auth + " \"a" + nb + "b\" 2029-01-01T00:00:00"}, 0},
		"a status label followed by one":                    {[]string{"## r", suppressBold + nb + "OPEN"}, 0},
		"a suppressed check followed by one and a dash":     {[]string{"## r", "**Suppresses:** 7" + nb + "- why"}, 2},
		"a suppressed check, a dash and then one":           {[]string{"## r", "**Suppresses:** 7 -" + nb + "why"}, 2},
		"a suppressed check after a catalog and one":        {[]string{"## r", "**Suppresses:** [cat]" + nb + "7"}, 2},
		"a second doubtful line names the first after it":   {[]string{"## r", "a" + nb + "b", "", "## s", "Check" + nb + "7"}, 5},
		"a byte that is no character":                       {[]string{"## r", "x\xffy"}, 2},
		"a no-break space cut in half":                      {[]string{"## r", "", "Check\xa05"}, 3},
		"a zero byte before a status word":                  {[]string{"## r", suppressBold + " x\x00 OVERRIDDEN"}, 2},
		"a zero byte in a heading":                          {[]string{"## r", "", "## s\x00"}, 3},
		"a zero byte in a lifetime":                         {[]string{"## r", "**Expires after:** \x001"}, 2},
		"a zero byte in an authorization":                   {[]string{"## r", auth + " \"q\x00\" 2029-01-01T00:00:00"}, 2},
		"a zero byte in an inline opener":                   {[]string{"## r", opener + "\x00"}, 2},
		"a unit separator in a heading":                     {[]string{"## r\x1fs"}, 1},
		"a unit separator in an authorization":              {[]string{"## r", auth + " \"q\x1f\" 2029-01-01T00:00:00"}, 2},
		"the control bytes on either side of the blanks":    {[]string{"## r", "a\x08b"}, 2},
		"the one after them":                                {[]string{"## r", "a\x0eb"}, 2},
		"every control byte that is a blank":                {[]string{"## r", "a\tb\vc\fd\re", suppressBold + " x OVERRIDDEN\r"}, 0},
		"a line of only one, then a field, inside the span": {[]string{"## r", opener, nb, "**Suppresses:** 7"}, 3},
	} {
		d, err := SuppressEntriesParse([]byte(strings.Join(c.lines, "\n") + "\n"))
		switch {
		case c.line == 0 && err != nil:
			t.Errorf("%s: refused: %v", name, err)
		case c.line == 0 && len(d.Records) == 0:
			t.Errorf("%s: no record read", name)
		case c.line != 0 && err == nil:
			t.Errorf("%s: read, want line %d refused", name, c.line)
		case c.line != 0 && (!strings.Contains(err.Error(), "line "+strconv.Itoa(c.line)+" ") && !strings.Contains(err.Error(), "line "+strconv.Itoa(c.line)+":")):
			t.Errorf("%s: %v, want line %d named", name, err, c.line)
		case c.line != 0 && (len(d.Records) != 0 || len(d.Lines) != 0 || len(d.Inline) != 0):
			t.Errorf("%s: a refused document still carries entries: %+v", name, d)
		}
	}
}

// The file reader hands the refusal on, with the file's name, and gives no entries with it.
func TestSuppressEntriesReadRefused(t *testing.T) {
	w, _ := basetest.World(t)
	path := w.Root + "/pending-test.md"
	if err := w.FS.WriteFile(path, []byte("## 2026-06-01 x\nCheck\u00a05\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	d, err := SuppressEntriesRead(w, path)
	if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "line 2") || len(d.Records) != 0 {
		t.Fatalf("read: %+v %v", d, err)
	}
}

// An empty inline id owns its opening line and nothing after it; a named one owns the lines after it too.
func TestSuppressEntriesEmptyInlineID(t *testing.T) {
	for id, named := range map[string]int{"": 1, "A": 0} {
		d := suppressDoc("## r", suppressBold+" RESOLVED", "**["+id+"]** S"+"tatus: OPEN", "Check 5")
		if len(d.Inline) != 1 || d.Inline[0].End != 4-named || len(d.Records[0].Named) != named || len(d.Inline[0].Named) != 1-named {
			t.Errorf("id %q: %+v, record names %q", id, d.Inline, d.Records[0].Named)
		}
	}
}

// Only a decision-time field above every heading is a preamble.
func TestSuppressEntriesTimedPreamble(t *testing.T) {
	const veto, at = "**Veto window:** DP-1-2", "**Proceeds at:** 2029-01-01 10:00"
	for _, c := range []struct {
		lines []string
		want  int
	}{
		{[]string{at, "## d"}, 1}, {[]string{"# title", "", veto, "## d"}, 3}, {[]string{at}, 1},
		{[]string{"# title", "## d", veto, at}, 0}, {[]string{"### d", at}, 0}, {[]string{"prose " + at, "## d"}, 0}, {nil, 0},
	} {
		if got := suppressDoc(c.lines...).TimedPreamble(); got != c.want {
			t.Errorf("%q: %d, want %d", c.lines, got, c.want)
		}
	}
}
