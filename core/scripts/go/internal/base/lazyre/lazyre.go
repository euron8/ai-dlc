// Package lazyre is the standard library's regexp for patterns that a package makes before main starts: such a
// pattern is compiled at its first use, not at every start of every program that links the package. A file
// imports it under the name regexp. Every answer is the standard library's own.
//
// A pattern that does not compile panics where it is first used, no longer at the start. So the patterns made
// before main are listed, and TestEveryPatternCompiles in package jointest compiles each one.
package lazyre

import (
	"regexp"
	"runtime"
	"strings"
	"sync"
)

// Regexp is a pattern that is compiled at its first use. It has those methods of the standard type that the
// module calls. All but Longest may be called from several goroutines.
type Regexp struct {
	text  string
	posix bool
	long  bool // Longest was called
	once  sync.Once
	re    *regexp.Regexp // nil until the first use, and after it when the text does not compile

	maker uintptr // where a listed pattern was made
	next  *Regexp // the pattern listed before it
}

// The list of the patterns made before main, the newest first.
var (
	listMu   sync.Mutex
	listHead *Regexp
	listDone bool
)

// List is the patterns made up to a call of TakeList.
type List struct{ head *Regexp }

// Listed is one of them: the pattern, and the path of the package that made it.
type Listed struct {
	*Regexp
	Package string
}

// TakeList ends the listing and returns what was listed. The runner of a program calls it before the program's
// function runs, so that a pattern made while a program works is not kept.
func TakeList() List {
	listMu.Lock()
	defer listMu.Unlock()
	l := List{listHead}
	listHead, listDone = nil, true
	return l
}

// All returns the patterns of the list with their packages.
func (l List) All() []Listed {
	var out []Listed
	for r := l.head; r != nil; r = r.next {
		f, _ := runtime.CallersFrames([]uintptr{r.maker}).Next()
		slash := strings.LastIndexByte(f.Function, '/') + 1
		pkg, _, _ := strings.Cut(f.Function[slash:], ".")
		out = append(out, Listed{r, f.Function[:slash] + pkg})
	}
	return out
}

// made returns the pattern and lists it while the listing goes on. Only MustCompile and MustCompilePOSIX call
// it: the maker is the caller of its caller.
func made(r *Regexp) *Regexp {
	listMu.Lock()
	defer listMu.Unlock()
	if !listDone {
		var pc [1]uintptr
		runtime.Callers(3, pc[:])
		r.maker, r.next, listHead = pc[0], listHead, r
	}
	return r
}

// MustCompile returns the pattern without compiling it.
func MustCompile(text string) *Regexp { return made(&Regexp{text: text}) }

// MustCompilePOSIX is MustCompile for the standard function of that name.
func MustCompilePOSIX(text string) *Regexp { return made(&Regexp{text: text, posix: true}) }

// Compile compiles at once: its error is an answer.
func Compile(text string) (*Regexp, error) { return compiled(text, false) }

// CompilePOSIX is Compile for the standard function of that name.
func CompilePOSIX(text string) (*Regexp, error) { return compiled(text, true) }

func compiled(text string, posix bool) (*Regexp, error) {
	re, err := standard(text, posix)
	if err != nil {
		return nil, err
	}
	return &Regexp{text: text, posix: posix, re: re}, nil
}

func standard(text string, posix bool) (*regexp.Regexp, error) {
	if posix {
		return regexp.CompilePOSIX(text)
	}
	return regexp.Compile(text)
}

// QuoteMeta is the standard function.
func QuoteMeta(s string) string { return regexp.QuoteMeta(s) }

// std returns the compiled pattern. For a text that does not compile it panics as the standard library does, at
// every use and not only at the first.
func (r *Regexp) std() *regexp.Regexp {
	r.once.Do(func() {
		if r.re != nil {
			return
		}
		re, err := standard(r.text, r.posix)
		if err != nil {
			return
		}
		if r.long {
			re.Longest()
		}
		r.re = re
	})
	if r.re == nil {
		if r.posix {
			return regexp.MustCompilePOSIX(r.text)
		}
		return regexp.MustCompile(r.text)
	}
	return r.re
}

// Longest makes the pattern prefer the longest match, from its first use on or, when it is compiled, from now on.
// As with the standard type, it is not for a pattern that another goroutine can hold.
func (r *Regexp) Longest() {
	r.long = true
	if r.re != nil {
		r.re.Longest()
	}
}

// Copy returns a pattern of its own: Longest on the copy leaves r as it is.
func (r *Regexp) Copy() *Regexp {
	re := *r.std()
	return &Regexp{text: r.text, posix: r.posix, long: r.long, re: &re}
}

// String returns the text and compiles nothing.
func (r *Regexp) String() string { return r.text }

func (r *Regexp) Match(b []byte) bool                  { return r.std().Match(b) }
func (r *Regexp) MatchString(s string) bool            { return r.std().MatchString(s) }
func (r *Regexp) SubexpIndex(name string) int          { return r.std().SubexpIndex(name) }
func (r *Regexp) Split(s string, n int) []string       { return r.std().Split(s, n) }
func (r *Regexp) FindSubmatch(b []byte) [][]byte       { return r.std().FindSubmatch(b) }
func (r *Regexp) FindString(s string) string           { return r.std().FindString(s) }
func (r *Regexp) FindStringIndex(s string) []int       { return r.std().FindStringIndex(s) }
func (r *Regexp) FindStringSubmatch(s string) []string { return r.std().FindStringSubmatch(s) }

func (r *Regexp) FindStringSubmatchIndex(s string) []int { return r.std().FindStringSubmatchIndex(s) }

func (r *Regexp) FindAll(b []byte, n int) [][]byte           { return r.std().FindAll(b, n) }
func (r *Regexp) FindAllIndex(b []byte, n int) [][]int       { return r.std().FindAllIndex(b, n) }
func (r *Regexp) FindAllSubmatch(b []byte, n int) [][][]byte { return r.std().FindAllSubmatch(b, n) }
func (r *Regexp) FindAllString(s string, n int) []string     { return r.std().FindAllString(s, n) }
func (r *Regexp) FindAllStringIndex(s string, n int) [][]int { return r.std().FindAllStringIndex(s, n) }
func (r *Regexp) FindAllStringSubmatch(s string, n int) [][]string {
	return r.std().FindAllStringSubmatch(s, n)
}
func (r *Regexp) FindAllStringSubmatchIndex(s string, n int) [][]int {
	return r.std().FindAllStringSubmatchIndex(s, n)
}

func (r *Regexp) ReplaceAll(src, repl []byte) []byte { return r.std().ReplaceAll(src, repl) }
func (r *Regexp) ReplaceAllFunc(src []byte, repl func([]byte) []byte) []byte {
	return r.std().ReplaceAllFunc(src, repl)
}
func (r *Regexp) ReplaceAllString(src, repl string) string {
	return r.std().ReplaceAllString(src, repl)
}
func (r *Regexp) ReplaceAllLiteralString(src, repl string) string {
	return r.std().ReplaceAllLiteralString(src, repl)
}
func (r *Regexp) ReplaceAllStringFunc(src string, repl func(string) string) string {
	return r.std().ReplaceAllStringFunc(src, repl)
}
