package base

import (
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"unicode"
)

// The bytes and characters the library helpers take and the shell programs do not, each beside a plain
// control: CR, VT, FF, U+0085, U+00A0, U+2003 for space; U+017F, U+212A, U+0130, U+0131 for letters.
var (
	wideSpaces  = []string{"\r", "\v", "\f", "\u0085", "\u00a0", "\u2003"}
	wideLetters = []string{"\u017f", "\u212a", "\u0130", "\u0131"}
)

func TestLowerUpperASCII(t *testing.T) {
	for _, c := range []struct{ in, lower, upper string }{
		{"Status", "status", "STATUS"},
		{"", "", ""},
		{"abc", "abc", "ABC"},
		{"ABC", "abc", "ABC"},
		{"a1_Z-é", "a1_z-é", "A1_Z-é"},
		{"É", "É", "É"},
		{"\u017ftatus", "\u017ftatus", "\u017fTATUS"},
		{"\u212a", "\u212a", "\u212a"},
		{"F\u0130LE", "f\u0130le", "F\u0130LE"},
		{"vo\u0131d", "vo\u0131d", "VO\u0131D"},
		{"\xff\xfeA", "\xff\xfea", "\xff\xfeA"},
	} {
		if got := LowerASCII(c.in); got != c.lower {
			t.Errorf("LowerASCII(%q) = %q, want %q", c.in, got, c.lower)
		}
		if got := UpperASCII(c.in); got != c.upper {
			t.Errorf("UpperASCII(%q) = %q, want %q", c.in, got, c.upper)
		}
		if len(LowerASCII(c.in)) != len(c.in) || len(UpperASCII(c.in)) != len(c.in) {
			t.Errorf("%q: the length moved", c.in)
		}
	}
	// The library call is the wider one on these, which is what the helpers exist for.
	for _, w := range []string{"\u212a", "\u0130"} {
		if strings.ToLower(w) == w {
			t.Errorf("the library no longer lowers %q: the rows above prove nothing", w)
		}
		if LowerASCII(w) != w {
			t.Errorf("LowerASCII changed %q", w)
		}
	}
	for _, w := range []string{"\u017f", "\u0131"} {
		if strings.ToUpper(w) == w {
			t.Errorf("the library no longer raises %q: the rows above prove nothing", w)
		}
		if UpperASCII(w) != w {
			t.Errorf("UpperASCII changed %q", w)
		}
	}
}

func TestEqualFoldASCII(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"status", "STATUS", true},
		{"Result", "result", true},
		{"", "", true},
		{"a", "b", false},
		{"ab", "a", false},
		{"é", "É", false},
		{"é", "é", true},
		{"re\u017fult", "result", false},
		{"\u212a", "k", false},
		{"\u212a", "K", false},
		{"[", "{", false},
		{"@", "`", false},
	} {
		if got := EqualFoldASCII(c.a, c.b); got != c.want {
			t.Errorf("EqualFoldASCII(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
		if got := EqualFoldASCII(c.b, c.a); got != c.want {
			t.Errorf("EqualFoldASCII(%q, %q) = %v, want %v", c.b, c.a, got, c.want)
		}
	}
	if !strings.EqualFold("re\u017fult", "result") || !strings.EqualFold("\u212a", "k") {
		t.Error("the library no longer folds U+017F and U+212A: the rows above prove nothing")
	}
}

// Every class against its definition over all 256 bytes.
func TestClassesC(t *testing.T) {
	in := func(set string, c byte) bool { return strings.IndexByte(set, c) >= 0 }
	const upper, lower, digit = "ABCDEFGHIJKLMNOPQRSTUVWXYZ", "abcdefghijklmnopqrstuvwxyz", "0123456789"
	const punct = "!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~"
	for i := 0; i < 256; i++ {
		c := byte(i)
		for _, k := range []struct {
			name string
			got  bool
			want bool
		}{
			{"blank", IsBlank(c), c == ' ' || c == '\t'},
			{"space", IsSpaceC(c), in(" \t\n\v\f\r", c)},
			{"upper", IsUpperC(c), in(upper, c)},
			{"lower", IsLowerC(c), in(lower, c)},
			{"alpha", IsAlphaC(c), in(upper+lower, c)},
			{"digit", IsDigitC(c), in(digit, c)},
			{"alnum", IsAlnumC(c), in(upper+lower+digit, c)},
			{"xdigit", IsXDigitC(c), in(digit+"abcdefABCDEF", c)},
			{"cntrl", IsCntrlC(c), i < 32 || i == 127},
			{"print", IsPrintC(c), i >= 32 && i < 127},
			{"graph", IsGraphC(c), i > 32 && i < 127},
			{"punct", IsPunctC(c), in(punct, c)},
		} {
			if k.got != k.want {
				t.Errorf("%s(0x%02x) = %v, want %v", k.name, i, k.got, k.want)
			}
		}
	}
	if len(punct) != 32 {
		t.Fatalf("the punctuation list holds %d characters, want 32", len(punct))
	}
}

// IsSpaceEither against the library's set: the same but for U+0085, which no locale's class holds.
func TestIsSpaceEither(t *testing.T) {
	n := 0
	for r := rune(0); r <= 0x10FFFF; r++ {
		want := unicode.IsSpace(r) && r != 0x85
		if IsSpaceEither(r) != want {
			t.Errorf("IsSpaceEither(U+%04X) = %v, want %v", r, !want, want)
		}
		if want {
			n++
		}
	}
	if n != 24 {
		t.Errorf("%d characters are space, want 24", n)
	}
	if IsSpaceEither(0x85) || !IsSpaceEither(0xA0) || !IsSpaceEither(0x2003) || !IsSpaceEither('\v') || IsSpaceEither(0x1C) {
		t.Error("the named rows moved")
	}
}

func TestTrimsC(t *testing.T) {
	for _, w := range append([]string{"\u0085", "\u00a0", "\u2003", "\u017f"}, "\x1c", "\x1f", "\x00") {
		s := w + "x" + w
		if TrimSpaceC(s) != s || TrimLeftSpaceC(s) != s || TrimRightSpaceC(s) != s || TrimBlank(s) != s {
			t.Errorf("%q: a trim took a byte outside its set", s)
		}
	}
	for _, w := range []string{"\u0085", "\u00a0", "\u2003"} {
		if strings.TrimSpace(w+"x"+w) != "x" {
			t.Errorf("the library no longer trims %q: the rows above prove nothing", w)
		}
	}
	if got := TrimSpaceC(" \t\n\v\f\rx y\r\f\v\n\t "); got != "x y" {
		t.Errorf("TrimSpaceC = %q", got)
	}
	if got := TrimLeftSpaceC(" \rx \r"); got != "x \r" {
		t.Errorf("TrimLeftSpaceC = %q", got)
	}
	if got := TrimRightSpaceC(" \rx \r"); got != " \rx" {
		t.Errorf("TrimRightSpaceC = %q", got)
	}
	if got := TrimBlank(" \tx\r \t"); got != "x\r" {
		t.Errorf("TrimBlank = %q", got)
	}
	for _, w := range []string{"\n", "\r", "\v", "\f"} {
		if got := TrimBlank(w + "x" + w); got != w+"x"+w {
			t.Errorf("TrimBlank took %q", w)
		}
	}
}

func TestFields(t *testing.T) {
	for _, c := range []struct {
		in         string
		awk, blank []string
	}{
		{"", nil, nil},
		{" \t\n", nil, []string{"\n"}},
		{"a b", []string{"a", "b"}, []string{"a", "b"}},
		{"  a \t b\t", []string{"a", "b"}, []string{"a", "b"}},
		{"a\nb", []string{"a", "b"}, []string{"a\nb"}},
		{"route.md\r", []string{"route.md\r"}, []string{"route.md\r"}},
		{"1 2\r", []string{"1", "2\r"}, []string{"1", "2\r"}},
	} {
		if got := FieldsAwk(c.in); !reflect.DeepEqual(got, c.awk) && !(len(got) == 0 && len(c.awk) == 0) {
			t.Errorf("FieldsAwk(%q) = %q, want %q", c.in, got, c.awk)
		}
		if got := FieldsBlank(c.in); !reflect.DeepEqual(got, c.blank) && !(len(got) == 0 && len(c.blank) == 0) {
			t.Errorf("FieldsBlank(%q) = %q, want %q", c.in, got, c.blank)
		}
	}
	// Each wide separator stays inside the word; the library call splits there.
	for _, w := range wideSpaces {
		s := "a1" + w + "note"
		if got := FieldsAwk(s); len(got) != 1 || got[0] != s {
			t.Errorf("FieldsAwk(%q) = %q, want the one word", s, got)
		}
		if got := FieldsBlank(s); len(got) != 1 || got[0] != s {
			t.Errorf("FieldsBlank(%q) = %q, want the one word", s, got)
		}
		if len(strings.Fields(s)) != 2 {
			t.Errorf("the library no longer splits at %q: the rows above prove nothing", w)
		}
	}
}

// foldSubjects is every subject the fold test tries a pattern on: ASCII words in three cases with marks
// around them, and the same words with a wide letter in place of an s, a k or an i.
func foldSubjects() []string {
	words := []string{"result", "status", "kick", "hand off this", "work", "skis", "a", "z", "m", "ok", "x1", "", "s", "k", "i", "[", "^", "-", "]", "{", "`", "@"}
	var out []string
	for _, w := range words {
		title := w
		if w != "" {
			title = strings.ToUpper(w[:1]) + w[1:]
		}
		out = append(out, w, strings.ToUpper(w), title, " "+w+" ", w+"\n")
	}
	return out
}

func TestFoldASCII(t *testing.T) {
	patterns := []string{
		`result|verdict|status|outcome`,
		`^(result|status)$`,
		`hand ?off`,
		`[a-c]x?`,
		`[^a-c]`,
		`[^s]tatus`,
		`[^k]`,
		`[X-c]`,
		`[0-z]`,
		`[A-z]+`,
		`[s]`,
		`[^S]`,
		`[[:upper:]]+`,
		`[^[:lower:]]`,
		`[[:space:]]k[[:digit:]]?`,
		`\bkick\b`,
		`\x6b`,
		`[\x6b-\x6d]`,
		`[\x{6b}]`,
		`(?P<word>work)|(?:ok)`,
		`(?s)k.`,
		`k{1,2}`,
		`s\.k`,
		`\Skis`,
		`[\w-]s`,
		`[]s]`,
		`[^]k]`,
		`[a\]k]`,
		`\pLs`,
		`\p{Latin}k`,
		`[\d-]k`,
		`i`,
	}
	subjects := foldSubjects()
	for _, p := range patterns {
		folded, err := FoldASCII(p)
		if err != nil {
			t.Errorf("FoldASCII(%q): %v", p, err)
			continue
		}
		got, err := regexp.Compile(folded)
		if err != nil {
			t.Errorf("FoldASCII(%q) = %q, which does not compile: %v", p, folded, err)
			continue
		}
		want := regexp.MustCompile("(?i)" + p)
		for _, s := range subjects {
			// On ASCII the rewrite and the language's own flag give one answer, place included.
			if g, w := got.FindStringIndex(s), want.FindStringIndex(s); !reflect.DeepEqual(g, w) {
				t.Errorf("%q rewritten as %q on %q: %v, the flag gives %v", p, folded, s, g, w)
			}
			// With a wide letter in place of its ASCII one, the rewrite answers as the pattern without any
			// fold answers on the wide letter, and as itself on the rest.
			for _, sw := range []struct{ ascii, wide string }{{"s", "\u017f"}, {"S", "\u017f"}, {"k", "\u212a"}, {"K", "\u212a"}, {"i", "\u0130"}, {"I", "\u0131"}} {
				if !strings.Contains(s, sw.ascii) {
					continue
				}
				ws := strings.ReplaceAll(s, sw.ascii, sw.wide)
				g := got.MatchString(ws)
				// The same subject with a letter no pattern here names in place of the wide one: a wide letter
				// is matched exactly as any other non-ASCII letter is.
				if o := got.MatchString(strings.ReplaceAll(s, sw.ascii, "\u00e9")); g != o {
					t.Errorf("%q rewritten as %q: %q gives %v and the same with another letter %v", p, folded, ws, g, o)
				}
			}
		}
	}
	// The flag is wider on these, the rewrite is not: the defect, and its negated and range forms.
	for _, c := range []struct {
		p, s       string
		flag, want bool
	}{
		{`^(result|status)$`, "re\u017fult", true, false},
		{`^(result|status)$`, "Result", true, true},
		{`work`, "wor\u212a", true, false},
		{`work`, "WORK", true, true},
		{`^[^s]$`, "\u017f", false, true},
		{`^[^s]$`, "S", false, false},
		{`^[^k]$`, "\u212a", false, true},
		{`^[^k]$`, "K", false, false},
		{`^[j-l]$`, "\u212a", true, false},
		{`^[j-l]$`, "K", true, true},
		{`^[R-t]$`, "\u017f", true, false},
		{`^[R-t]$`, "r", true, true},
		{`^[R-t]$`, "T", true, true},
		{`^[X-c]$`, "x", true, true},
		{`^[X-c]$`, "C", true, true},
		{`^[X-c]$`, "d", false, false},
		{`^[X-c]$`, "W", false, false},
		{`^[^X-c]$`, "x", false, false},
		{`^[^X-c]$`, "d", true, true},
		{`^[[:lower:]]$`, "\u212a", true, false},
		{`^[[:lower:]]$`, "K", true, true},
		{`^[^[:upper:]]$`, "k", false, false},
	} {
		if got := regexp.MustCompile("(?i)" + c.p).MatchString(c.s); got != c.flag {
			t.Errorf("the flag on %q, %q = %v, written here as %v: the row proves nothing", c.p, c.s, got, c.flag)
		}
		folded, err := FoldASCII(c.p)
		if err != nil {
			t.Errorf("FoldASCII(%q): %v", c.p, err)
			continue
		}
		if got := regexp.MustCompile(folded).MatchString(c.s); got != c.want {
			t.Errorf("%q rewritten as %q on %q = %v, want %v", c.p, folded, c.s, got, c.want)
		}
	}
	for _, p := range []string{`\Qa.b\E`, `(?i)x`, `(?si:x)`, `(?-i:x)`, `[a-\d]`, `[a`, `[a-\101]`, `(?P<n`, `\p{L`, `[[:alpha:`, `(?`} {
		if out, err := FoldASCII(p); !errors.Is(err, ErrFoldRefused) {
			t.Errorf("FoldASCII(%q) = %q, %v, want it refused", p, out, err)
		}
	}
	if got, _ := FoldASCII(`a[b-d]\d\x41`); got != `[Aa][b-dB-D]\d[Aa]` {
		t.Errorf("the rewrite's text moved: %q", got)
	}
}

func TestSpaceEitherClassIsTheFunction(t *testing.T) {
	re := regexp.MustCompile(`^` + SpaceEitherClass + `$`)
	n := 0
	for r := rune(0); r <= 0x3100; r++ {
		if r >= 0xD800 && r <= 0xDFFF {
			continue
		}
		if got, want := re.MatchString(string(r)), IsSpaceEither(r); got != want {
			t.Errorf("U+%04X: the class %v, the function %v", r, got, want)
		} else if got {
			n++
		}
	}
	if n != 24 {
		t.Errorf("%d runes are space, want 24", n)
	}
}

func TestFoldEither(t *testing.T) {
	for in, want := range map[string]string{"In-Flight": "in-flight", "\u0130N-FL\u0130GHT": "in-flight", "\u212aey": "key", "\u017ft\u0131": "\u017ft\u0131", "\u00c9": "\u00c9"} {
		if got := FoldEither(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestFoldASCIIRefuses(t *testing.T) {
	for _, p := range []string{"abc\\", `\101`, `x\153`, `[\101]`, "[[:^upper:]]", "[[:^lower:]]", "[ka---]", `[k\d---]`, "[k0-9---]", "[X-c---]", "[^A-Z---]", "[][:lower:]---]", `[k\d--K-]`, "[a-z-]", "[-a]", "[k-]", "[[:]k[a]", "[a[:]k[b]", "a(b", `\Qx\E`, "(?i)x", "(?i:x)", "(?s-i:x)"} {
		if out, err := FoldASCII(p); !errors.Is(err, ErrFoldRefused) {
			t.Errorf("%q: %q, %v, want it refused", p, out, err)
		}
	}
	for p, subjects := range map[string]string{
		"[ -]x": " x|-x|-X|ax", "[-.]": "-|.|a", "[0-9-]k": "5k|-K|ak", `a\.b`: "A.B|a.b|axb", `[\x41-\x43]`: "a|B|d|D",
		"[^a-c]": "A|b|d|D|_", "[k.]": "K|.|-", "[[:alpha:]]k": "ak|ZK|1k", "[^[:digit:]k]": "K|a|1", "[X-c]": "x|C|d|W|_", "k[[:upper:]]": "Kk|kK|k\u212a|\u212aK", `\bk\b`: "K|k|\u212a",
	} {
		out, err := FoldASCII(p)
		if err != nil {
			t.Errorf("%q: %v", p, err)
			continue
		}
		got, wide := regexp.MustCompile("^(?:"+out+")$"), regexp.MustCompile("(?i)^(?:"+p+")$")
		for _, s := range strings.Split(subjects, "|") {
			want := wide.MatchString(s) && strings.IndexFunc(s, func(r rune) bool { return r >= 0x80 }) < 0
			if got.MatchString(s) != want {
				t.Errorf("%q rewritten %q against %q: %v, want %v", p, out, s, !want, want)
			}
		}
	}
}
