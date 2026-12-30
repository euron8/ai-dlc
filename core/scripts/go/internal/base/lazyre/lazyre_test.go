package lazyre

import (
	"fmt"
	"reflect"
	"regexp"
	"sync"
	"testing"
)

// both is what the package and the standard library share: a method missing here is one the module does not call.
type both interface {
	String() string
	Match([]byte) bool
	MatchString(string) bool
	SubexpIndex(string) int
	Split(string, int) []string
	FindSubmatch([]byte) [][]byte
	FindString(string) string
	FindStringIndex(string) []int
	FindStringSubmatch(string) []string
	FindStringSubmatchIndex(string) []int
	FindAll([]byte, int) [][]byte
	FindAllIndex([]byte, int) [][]int
	FindAllSubmatch([]byte, int) [][][]byte
	FindAllString(string, int) []string
	FindAllStringIndex(string, int) [][]int
	FindAllStringSubmatch(string, int) [][]string
	FindAllStringSubmatchIndex(string, int) [][]int
	ReplaceAll([]byte, []byte) []byte
	ReplaceAllFunc([]byte, func([]byte) []byte) []byte
	ReplaceAllString(string, string) string
	ReplaceAllLiteralString(string, string) string
	ReplaceAllStringFunc(string, func(string) string) string
	Longest()
}

// asked is each method's question. Each is put to a pattern of its own, so that each is once the first use.
var asked = map[string]func(r both, text string) any{
	"String":                     func(r both, s string) any { return r.String() },
	"Match":                      func(r both, s string) any { return r.Match([]byte(s)) },
	"MatchString":                func(r both, s string) any { return r.MatchString(s) },
	"SubexpIndex":                func(r both, s string) any { return []int{r.SubexpIndex("n"), r.SubexpIndex("none")} },
	"Split":                      func(r both, s string) any { return r.Split(s, 2) },
	"FindSubmatch":               func(r both, s string) any { return r.FindSubmatch([]byte(s)) },
	"FindString":                 func(r both, s string) any { return r.FindString(s) },
	"FindStringIndex":            func(r both, s string) any { return r.FindStringIndex(s) },
	"FindStringSubmatch":         func(r both, s string) any { return r.FindStringSubmatch(s) },
	"FindStringSubmatchIndex":    func(r both, s string) any { return r.FindStringSubmatchIndex(s) },
	"FindAll":                    func(r both, s string) any { return r.FindAll([]byte(s), 2) },
	"FindAllIndex":               func(r both, s string) any { return r.FindAllIndex([]byte(s), 2) },
	"FindAllSubmatch":            func(r both, s string) any { return r.FindAllSubmatch([]byte(s), 2) },
	"FindAllString":              func(r both, s string) any { return r.FindAllString(s, 2) },
	"FindAllStringIndex":         func(r both, s string) any { return r.FindAllStringIndex(s, 2) },
	"FindAllStringSubmatch":      func(r both, s string) any { return r.FindAllStringSubmatch(s, 2) },
	"FindAllStringSubmatchIndex": func(r both, s string) any { return r.FindAllStringSubmatchIndex(s, 2) },
	"ReplaceAll":                 func(r both, s string) any { return r.ReplaceAll([]byte(s), []byte("<$1>")) },
	"ReplaceAllFunc": func(r both, s string) any {
		return r.ReplaceAllFunc([]byte(s), func(b []byte) []byte { return append(b, '!') })
	},
	"ReplaceAllString":        func(r both, s string) any { return r.ReplaceAllString(s, "<$1>") },
	"ReplaceAllLiteralString": func(r both, s string) any { return r.ReplaceAllLiteralString(s, "<$1>") },
	"ReplaceAllStringFunc": func(r both, s string) any {
		return r.ReplaceAllStringFunc(s, func(m string) string { return m + "!" })
	},
}

// Every method the type has is asked here, or is one of the two that have their own test.
func TestEveryMethodIsAsked(t *testing.T) {
	typ := reflect.TypeFor[*Regexp]()
	for i := range typ.NumMethod() {
		n := typ.Method(i).Name
		if asked[n] == nil && n != "Longest" && n != "Copy" {
			t.Errorf("%s is compared with the standard library nowhere", n)
		}
	}
	if len(asked)+2 != typ.NumMethod() {
		t.Errorf("%d questions and two others for %d methods", len(asked), typ.NumMethod())
	}
}

func TestAnswersAreTheStandardOnes(t *testing.T) {
	std := map[string]func(string) both{
		"MustCompile":      func(p string) both { return regexp.MustCompile(p) },
		"MustCompilePOSIX": func(p string) both { return regexp.MustCompilePOSIX(p) },
		"Compile":          func(p string) both { r, _ := regexp.Compile(p); return r },
		"CompilePOSIX":     func(p string) both { r, _ := regexp.CompilePOSIX(p); return r },
	}
	ours := map[string]func(string) both{
		"MustCompile":      func(p string) both { return MustCompile(p) },
		"MustCompilePOSIX": func(p string) both { return MustCompilePOSIX(p) },
		"Compile":          func(p string) both { r, _ := Compile(p); return r },
		"CompilePOSIX":     func(p string) both { r, _ := CompilePOSIX(p); return r },
	}
	texts := []string{"", "none here", "ab abc abcd", "x=ab, y=abc\nab", "\xffab\x00abc", "\u00e9ab\u00a0abc"}
	differ := false
	for maker := range std {
		patterns := []string{`(a|ab)(c|bcd)?`, `(ab|abc)`, `^ab`, `z*`}
		if maker == "MustCompile" || maker == "Compile" {
			patterns = append(patterns, `(?P<n>a)b\b`, `(?s)a.*?c`)
		}
		for _, p := range patterns {
			for _, longest := range []bool{false, true} {
				for name, ask := range asked {
					for _, text := range texts {
						s, o := std[maker](p), ours[maker](p)
						if longest {
							s.Longest()
							o.Longest()
						}
						want, got := ask(s, text), ask(o, text)
						if !reflect.DeepEqual(got, want) {
							t.Errorf("%s(%q) longest=%v %s(%q): got %q, the standard library %q", maker, p, longest, name, text, got, want)
						}
					}
				}
			}
			a, b := std["MustCompile"](p), std["MustCompile"](p)
			b.Longest()
			differ = differ || a.FindString("abcd") != b.FindString("abcd")
		}
	}
	if !differ {
		t.Error("no pattern here answers otherwise when the longest match is asked for")
	}
	if got, want := QuoteMeta("a.b*[c]"), regexp.QuoteMeta("a.b*[c]"); got != want {
		t.Errorf("QuoteMeta: got %q, want %q", got, want)
	}
}

func TestLongestAfterAUseAndOnACopy(t *testing.T) {
	r := MustCompile(`a|ab`)
	if got := r.FindString("ab"); got != "a" {
		t.Fatalf("before Longest: %q", got)
	}
	long := r.Copy()
	long.Longest()
	if got := long.FindString("ab"); got != "ab" {
		t.Errorf("Longest on a copy: %q", got)
	}
	if got := r.FindString("ab"); got != "a" {
		t.Errorf("the original after Longest on its copy: %q", got)
	}
	if got := long.Copy().FindString("ab"); got != "ab" {
		t.Errorf("a copy of a longest-match pattern: %q", got)
	}
	r.Longest()
	if got := r.FindString("ab"); got != "ab" {
		t.Errorf("Longest after a use: %q", got)
	}
}

func panicOf(f func()) (p any) {
	defer func() { p = recover() }()
	f()
	return nil
}

// A pattern that does not compile is no panic where it is made. It is the standard one at each use.
func TestABadPattern(t *testing.T) {
	const bad, good = `a(b`, `a(b)`
	for name, c := range map[string]struct {
		ours func(string) *Regexp
		std  func(string) *regexp.Regexp
	}{
		"MustCompile":      {MustCompile, regexp.MustCompile},
		"MustCompilePOSIX": {MustCompilePOSIX, regexp.MustCompilePOSIX},
	} {
		want := panicOf(func() { c.std(bad) })
		if want == nil {
			t.Fatalf("%s: the standard library takes %q", name, bad)
		}
		r := c.ours(bad)
		for use := range 2 {
			if got := panicOf(func() { r.MatchString("ab") }); got != want {
				t.Errorf("%s, use %d: panic %v, the standard library's %v", name, use+1, got, want)
			}
		}
		if g := c.ours(good); panicOf(func() { g.MatchString("ab") }) != nil || !g.MatchString("ab") {
			t.Errorf("%s: %q does not match", name, good)
		}
	}
	for name, c := range map[string]struct {
		ours func(string) (*Regexp, error)
		std  func(string) (*regexp.Regexp, error)
	}{"Compile": {Compile, regexp.Compile}, "CompilePOSIX": {CompilePOSIX, regexp.CompilePOSIX}} {
		r, err := c.ours(bad)
		_, want := c.std(bad)
		if r != nil || err == nil || want == nil || err.Error() != want.Error() {
			t.Errorf("%s: got %v, %v; want the error %v", name, r, err, want)
		}
		if g, err := c.ours(good); err != nil || !g.MatchString("ab") {
			t.Errorf("%s: %q: %v", name, good, err)
		}
	}
}

func TestFirstUseFromManyGoroutines(t *testing.T) {
	for range 50 {
		r := MustCompile(`(a|ab)(c|bcd)`)
		r.Longest()
		start := make(chan struct{})
		got := make([]string, 8)
		var wg sync.WaitGroup
		for i := range got {
			wg.Go(func() {
				<-start
				got[i] = r.FindString("abcd")
			})
		}
		close(start)
		wg.Wait()
		for i, g := range got {
			if g != "abcd" {
				t.Fatalf("goroutine %d: %q", i, g)
			}
		}
	}
}

func viaHelper(p string) *Regexp { return MustCompile(p + "$") }

// The one test that reads the list. It ends it, so it first opens it again: another run in the same process ended it before.
func TestTheList(t *testing.T) {
	listMu.Lock()
	listHead, listDone = nil, false
	listMu.Unlock()
	made := []*Regexp{MustCompile(`list-one`), viaHelper(`list-two`), MustCompilePOSIX(`list-three`)}
	if _, err := Compile(`list-not`); err != nil {
		t.Fatal(err)
	}
	listed := map[*Regexp]string{}
	for _, l := range TakeList().All() {
		listed[l.Regexp] = l.Package
		if l.String() == `list-not` {
			t.Error("a pattern compiled at once is listed")
		}
	}
	for _, r := range made {
		if listed[r] != "ai-dlc/internal/base/lazyre" {
			t.Errorf("%s: listed for package %q", r, listed[r])
		}
	}
	after := MustCompile(`list-after`)
	if n := len(TakeList().All()); n != 0 {
		t.Errorf("%d patterns listed after the end", n)
	}
	if !after.MatchString(fmt.Sprint("list-after")) {
		t.Error("a pattern made after the end does not match")
	}
}
