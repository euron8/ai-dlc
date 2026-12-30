package steer

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// pipedHistory is a World in which one history is a pipe. opened is the pipes that were opened.
func pipedHistory(t *testing.T, path func(base.World) string) (w base.World, ctl *basetest.Control, log string, opened func() []string) {
	t.Helper()
	w, ctl = world(t)
	log = path(w)
	basetest.Pipe(t, log)
	w, opened = basetest.PlainOnly(w)
	return w, ctl, log, opened
}

// The check for a pruned transcript opens no pipe: a history that is one was not read, the note says so, and the answer
// stays the plain no.
func TestPrunedCheckPipe(t *testing.T) {
	dir := oneFile(t, userText(5, "good morning to you all"))
	cite := func(w base.World) (int, string, []string) {
		a := cited(w, dir, "never said by anyone at all")
		return a.Exit, a.Answer, a.Notes
	}
	timed := func(w base.World) (int, string, []string) {
		a := Timed(w, TimedQuery{Corpus: Corpus{Dir: dir}, ID: dp})
		return a.Exit, a.Answer, a.Notes
	}
	for _, c := range []struct {
		name string
		path func(base.World) string
		ask  func(base.World) (int, string, []string)
		want string
		note string
	}{
		{"cite, the answers history", record.HistoryAnswersPath, cite, CiteNoMatch, "cite: the check for a pruned transcript was not made: "},
		{"timed, the answers history", record.HistoryAnswersPath, timed, TimedNoHeading, "timed: the check for a pruned transcript did not read a history: "},
		{"timed, the requests history", record.HistoryRequestsPath, timed, TimedNoHeading, "timed: the check for a pruned transcript did not read a history: "},
	} {
		w, _, log, opened := pipedHistory(t, c.path)
		exit, answer, notes := c.ask(w)
		if all := strings.Join(notes, "\n"); exit != 1 || answer != c.want || !strings.Contains(all, c.note+log+" ") {
			t.Errorf("%s: exit %d %q, %q", c.name, exit, answer, all)
		}
		if got := opened(); len(got) != 0 {
			t.Errorf("%s: opened %q", c.name, got)
		}
	}
}

// The accepted-capture route opens no pipe: with one for the requests history the captured answer is not accepted, and the
// note says why. With a plain requests history, or none, it is.
func TestCapturedPipedHistory(t *testing.T) {
	stamp := strings.Replace(at(10), ".000Z", "Z", 1)
	for _, c := range []struct {
		name  string
		lay   func(t *testing.T, log string)
		taken bool
	}{
		{"a pipe", basetest.Pipe, false},
		{"a plain file", func(t *testing.T, log string) { put(t, log, []byte(typedEntry(5, "something else entirely"))) }, true},
		{"none", func(*testing.T, string) {}, true},
	} {
		w, _ := world(t)
		log := record.HistoryRequestsPath(w)
		c.lay(t, log)
		history(t, w, pickedEntry(10, "5e55-gone", quote))
		w, opened := basetest.PlainOnly(w)
		a := Cite(w, CiteQuery{Corpus: Corpus{Dir: oneFile(t, userText(5, "good morning to you all"))}, Quote: quote, AuthorizedAt: at(10), AcceptCaptured: true})
		notes := strings.Join(a.Notes, "\n")
		if c.taken && (a.Exit != 0 || a.Answer != CiteMatch+" "+stamp || a.Route != RouteCaptured) {
			t.Errorf("%s: %+v", c.name, a)
		}
		if !c.taken && (a.Exit != 1 || a.Answer != CiteNoMatch || a.Route != "" || !strings.Contains(notes, "cite: the captured answer was not accepted: "+log+" cannot be read: ")) {
			t.Errorf("%s: %+v", c.name, a)
		}
		if got := opened(); len(got) != 0 {
			t.Errorf("%s: opened %q", c.name, got)
		}
	}
}

// A message that names another decision over a heading line may be the operator's answer over a quoted entry. With a pipe
// for a history that cannot be told; with a plain file it is.
func TestTimedPipedHistory(t *testing.T) {
	for _, c := range []struct {
		name, held string
		path       func(base.World) string
	}{
		{"the requests history", typedEntry(-60, "take B for DP-9-2"), record.HistoryRequestsPath},
		{"the answers history", pickedEntry(-60, pasteOwner, "take B for DP-9-2"), record.HistoryAnswersPath},
	} {
		ask := timedCase{lines: []any{theBlock, userText(900, "no, stop that\n"+c.held), theAct}, pending: thePend}
		w, ctl, log, opened := pipedHistory(t, c.path)
		a := timedIn(t, w, ctl, ask)
		if note := log + " cannot be read, and a message at " + at(900) + " may answer " + dp; a.Exit != 2 || !a.Damaged || a.Answer != "" || len(a.Notes) != 1 || !strings.Contains(a.Notes[0], note) {
			t.Errorf("%s, a pipe: %+v", c.name, a)
		}
		if got := opened(); len(got) != 0 {
			t.Errorf("%s: opened %q", c.name, got)
		}
		w, ctl = world(t)
		put(t, c.path(w), []byte(c.held))
		if a := timedIn(t, w, ctl, ask); a.Exit != 1 || a.Damaged || a.Answer != TimedOperatorSpoke+" "+at(900) {
			t.Errorf("%s, a plain file: %+v", c.name, a)
		}
	}
}
