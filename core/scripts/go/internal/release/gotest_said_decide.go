package release

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
)

// goTestEvent is one line of what `go test -json` prints.
type goTestEvent struct {
	Time                             time.Time
	Action, Test, Output, OutputType string
}

// frame is whether go's own test printer wrote the text, as `=== RUN` and `--- PASS`, and not a test.
func (e goTestEvent) frame(begins string) bool {
	return e.OutputType == "frame" && strings.HasPrefix(strings.TrimLeft(e.Output, " "), begins)
}

// goTestOne is what is known of one test.
type goTestOne struct {
	name       string
	end        string          // pass, skip or fail; "" while it has not ended
	waits      bool            // it stands behind the tests that are not parallel, or behind others that are
	line       string          // its closing line
	said, late strings.Builder // what was printed before that line, and after it
}

// goTestSaid is what a go test with -json said.
type goTestSaid struct {
	begun bool   // the test program started
	build string // what go said about the build, and every line that is no event
	whole string // what the program printed, as it came
	own   string // the part of it that is no test's
	tests []*goTestOne
}

// goTestRead reads what go test -json printed. What came after until, if that is a time, does not count for how far a test had come.
func goTestRead(out []byte, until time.Time) *goTestSaid {
	s, by := &goTestSaid{}, map[string]*goTestOne{}
	var build, whole, own strings.Builder
	for _, line := range bytes.SplitAfter(out, []byte("\n")) {
		var e goTestEvent
		if json.Unmarshal(line, &e) != nil || e.Action == "" {
			build.Write(line)
			continue
		}
		if e.Action == "build-output" {
			build.WriteString(e.Output)
			continue
		}
		s.begun = s.begun || e.Action == "start"
		whole.WriteString(e.Output)
		if e.Test == "" {
			own.WriteString(e.Output)
			continue
		}
		t := by[e.Test]
		if t == nil {
			t = &goTestOne{name: e.Test}
			by[e.Test] = t
			s.tests = append(s.tests, t)
		}
		counts := until.IsZero() || !e.Time.After(until)
		switch e.Action {
		case "pause", "cont":
			if counts {
				t.waits = e.Action == "pause"
			}
		case "pass", "skip", "fail":
			if counts {
				t.end = e.Action
			}
		case "output":
			switch {
			case e.frame("=== "):
			case e.frame("--- "):
				t.line = e.Output
			case t.line != "":
				t.late.WriteString(e.Output)
			default:
				t.said.WriteString(e.Output)
			}
		}
	}
	s.build, s.whole, s.own = build.String(), whole.String(), own.String()
	return s
}

// plain is what go test prints without -json: with every, as with -v, all of it; else the closing line of a package that passed, and of
// one that did not what its failed tests said. A test that did not end is among those. Text after the closing line of a test that passed is
// kept too: a panic of a goroutine it left stands there. Of what a test that passed said before it, the lines of its log are left out, which
// begin with four spaces, or with eight or more; a race report has lines with six. The others were printed past the log, and go may have put them down to it though another test wrote them.
func (s *goTestSaid) plain(red, every bool) string {
	if every {
		return s.build + s.whole
	}
	var b strings.Builder
	b.WriteString(s.build)
	if !red {
		for _, l := range strings.SplitAfter(s.own, "\n") {
			if strings.HasPrefix(l, "ok  \t") || strings.HasPrefix(l, "?   \t") {
				b.WriteString(l)
			}
		}
		return b.String()
	}
	bad := func(t *goTestOne) bool {
		return !strings.Contains(t.line, "--- PASS: ") && !strings.Contains(t.line, "--- SKIP: ")
	}
	running, _ := s.running(func(t *goTestOne) bool { return t.line == "" })
	none := !slices.ContainsFunc(s.tests, func(t *goTestOne) bool { return bad(t) || t.late.Len() > 0 }) // then nothing says what was wrong
	for _, t := range s.tests {
		switch {
		case bad(t) && t.line == "" && (t.said.Len() > 0 || slices.Contains(running, t.name)):
			fmt.Fprintf(&b, "--- NOT ENDED: %s\n%s", t.name, t.said.String())
		case bad(t) || none && t.said.Len() > 0:
			b.WriteString(t.line + t.said.String())
		case !bad(t):
			for _, l := range strings.SplitAfter(t.said.String(), "\n") {
				if by := len(l) - len(strings.TrimLeft(l, " ")); by < 8 && by != 4 {
					b.WriteString(l)
				}
			}
		}
		b.WriteString(t.late.String())
	}
	b.WriteString(s.own)
	return b.String()
}

// running is the tests that ran, of those that are open, without the ones of which a subtest ran, and how many waited for
// their turn.
func (s *goTestSaid) running(open func(*goTestOne) bool) (ran []string, waited int) {
	for _, t := range s.tests {
		within := func(o *goTestOne) bool { return open(o) && !o.waits && strings.HasPrefix(o.name, t.name+"/") }
		switch {
		case !open(t) || slices.ContainsFunc(s.tests, within):
		case t.waits:
			waited++
		default:
			ran = append(ran, t.name)
		}
	}
	return ran, waited
}

// stood is how far the tests of a package that was stopped had come. It names each test that ran; ended is what to say when none was open.
func (s *goTestSaid) stood(ended string) string {
	ran, waited := s.running(func(t *goTestOne) bool { return t.end == "" })
	why := ended
	switch {
	case !s.begun:
		why = "its test program had not started"
	case len(ran) > 0:
		why = "not ended: " + strings.Join(ran, ", ")
	case waited > 0:
		why = "no test ran"
	}
	if waited > 0 {
		why += fmt.Sprintf("; %d more waited for their turn", waited)
	}
	return why
}

// silent is the line for a package that was stopped because it wrote nothing for so long.
func (s *goTestSaid) silent(pkg string, limit time.Duration) string {
	return fmt.Sprintf("SILENT: %s wrote nothing for %.0f seconds and was stopped; %s\n", pkg, limit.Seconds(),
		s.stood("every test that it started had ended, so something that a test left running holds its output"))
}

// goTestShows is what the caller's flags of go test ask to see: the events themselves, or all that the tests print.
func goTestShows(flags []string) (events, every bool) {
	for _, f := range flags {
		name, value, _ := strings.Cut(strings.TrimPrefix(strings.TrimLeft(f, "-"), "test."), "=")
		on := !slices.Contains([]string{"0", "f", "F", "false", "FALSE", "False"}, value)
		switch name {
		case "json":
			events = on
		case "v":
			every = on
		case "list", "bench", "fuzz":
			every = true
		}
	}
	return events, every
}

// goTestHanded is the caller's flags that go gets. The two that say what to show are the verb's own (goTestShows): with them go would print
// the end of a subtest only with its parent's, or no line for a test that starts or ends.
func goTestHanded(flags []string) []string {
	return slices.DeleteFunc(slices.Clone(flags), func(f string) bool {
		name, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimLeft(f, "-"), "test."), "=")
		return name == "v" || name == "json"
	})
}
