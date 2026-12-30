package checks

import (
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const (
	escCitedMore   = "and paint the fence green too"
	escCitedMoreAt = "2030-01-02T05:00:00Z"
	escCitedGone   = "leave the old label as it is"
	escCitedGoneAt = "2030-01-02T03:00:00Z"
)

// escCitedWorld is escTestWorld where the operator also said escCitedMore, and picked escCitedGone in a session whose
// transcript is gone.
func escCitedWorld(t *testing.T) (w base.World, c *basetest.Control, dir string) {
	t.Helper()
	w, c, dir = escTestWorld(t)
	escTestPut(t, dir+"/later.jsonl", `{"type":"user","timestamp":"`+escCitedMoreAt+`","message":{"role":"user","content":"`+escCitedMore+`"}}`+"\n")
	escTestPut(t, record.HistoryAnswersPath(w), record.DecHistFormat(record.DecHistEntry{Heading: escCitedGoneAt + " -- AskUserQuestion",
		Before: []string{"- Session: 5e55-gone", "- Tool-use: toolu_01AbCdEf"}, Body: escCitedGone}))
	return w, c, dir
}

func TestEscEntryCited(t *testing.T) {
	basetest.Beside(t)
	const label = "**Operator authorization:** "
	pair := func(at, quote string) string { return at + ` | "` + quote + `"` }
	good, more := pair(escTestSaidAt, escTestSaid), pair(escCitedMoreAt, escCitedMore)
	forged := pair(escTestSaidAt, "words nobody ever wrote here")
	resolved := func(fields ...string) string { return escTestEntry("## S50 a", "RESOLVED", fields...) }
	for _, c := range []struct {
		name, pending, archive string
		exit                   int
		rules                  string
		earliest               string
	}{
		{"one citation", resolved(label + good), "", 0, "", escTestSaidAt},
		{"two lines, both said, the earlier last", resolved(label+more, label+good), "", 0, "", escTestSaidAt},
		{"two lines, the second forged", resolved(label+good, label+forged), "", 1, escRuleUnsaid, ""},
		{"two on one line, both said", resolved(label + more + "; " + good), "", 0, "", escTestSaidAt},
		{"two on one line, the second forged", resolved(label + good + "; " + forged), "", 1, escRuleUnsaid, ""},
		{"a second quote with a day alone", resolved(label + good + "; " + pair("2030-01-02", escCitedMore)), "", 1, escRuleSlot, ""},
		{"a second line with nothing on it", resolved(label+good, label), "", 1, escRuleSlot, ""},
		{"a short quote after the bar, a said one in the prose", resolved(label + pair(escTestSaidAt, "yes") + ` to "` + escTestSaid + `"`), "", 1, escRuleShort, ""},
		{"a said quote after the bar, prose behind it", resolved(label + good + ` to "Ship it (Recommended)"`), "", 0, "", escTestSaidAt},
		{"the quote before its time", resolved(label + `"` + escTestSaid + `" ` + escTestSaidAt), "", 1, escRuleSlot, ""},
		{"a day alone", resolved(label + pair("2030-01-02", escTestSaid)), "", 1, escRuleSlot, ""},
		{"to the minute", resolved(label + pair("2030-01-02T01:00Z", escTestSaid)), "", 0, "", "2030-01-02T01:00:00Z"},
		{"to the minute, hours from the words", resolved(label + pair("2030-01-02T09:30Z", escTestSaid)), "", 1, escRuleUnsaid, ""},
		{"an answer whose transcript is gone", resolved(label + pair(escCitedGoneAt, escCitedGone)), "", 0, "", escCitedGoneAt},
		{"a part of that answer", resolved(label + pair(escCitedGoneAt, "leave the old label")), "", 1, escRuleUnsaid, ""},
		{"a waiver", escTestEntry("## S50 a", "SUPPRESSED", label+good), "", 0, "", escTestSaidAt},
		{"in the archive", "", resolved(label + good), 0, "", escTestSaidAt},
		{"after other entries", "# Pending\n\n" + escTestEntry("## S50 c", "DECIDED_AUTONOMOUSLY", label+forged) + "### S50 d\n" + label + forged + "\n\n## S50 e\nno field\n\n" + resolved(label+good) + escTestEntry("## S50 z", "RESOLVED", label+forged), "", 0, "", escTestSaidAt},
		{"under the same heading twice", resolved(label + good), resolved(label + good), 1, escRuleUncited, ""},
		{"no entry", escTestEntry("## S50 ab", "RESOLVED", label+good), "", 1, escRuleUncited, ""},
		{"the lead's own call", escTestEntry("## S50 a", "DECIDED_AUTONOMOUSLY", label+good), "", 1, escRuleUncited, ""},
		{"no authorization", resolved(), "", 1, escRuleUncited, ""},
		{"an authorization read two ways", resolved(label+good, "\u00a0"+label+good), "", 2, "", ""},
	} {
		w, ctl, dir := escCitedWorld(t)
		p := escTestPending(w.Root)
		if c.pending != "" {
			escTestPut(t, p, c.pending)
		}
		if c.archive != "" {
			escTestPut(t, escArchiveBeside(p), c.archive)
		}
		res := EscResolution(w, []string{"entry", "S50 a", "--dir", dir})
		if res.Exit != c.exit || escTestRuleNames(res) != c.rules || res.Values["earliest"] != c.earliest {
			t.Errorf("%s: exit %d rules %q earliest %q; want %d %q %q\n%s%s", c.name, res.Exit, escTestRuleNames(res), res.Values["earliest"], c.exit, c.rules, c.earliest, ctl.Stdout(), ctl.Stderr())
		}
		if (c.exit == 0) != strings.Contains(ctl.Stdout(), "\nEARLIEST "+c.earliest+"\n") {
			t.Errorf("%s: printed %q", c.name, ctl.Stdout())
		}
	}

	// The gate rule passes the entry whose second line is forged: it judges the first alone. And it takes no captured answer.
	w, _, dir := escCitedWorld(t)
	escTestPut(t, escTestPending(w.Root), resolved(label+good, label+forged))
	if res := EscResolution(w, []string{"sprint", "50", "--dir", dir}); res.Exit != 0 {
		t.Errorf("the gate rule over the first line: exit %d", res.Exit)
	}
	escTestPut(t, escTestPending(w.Root), resolved(label+pair(escCitedGoneAt, escCitedGone)))
	if res := EscResolution(w, []string{"sprint", "50", "--dir", dir}); res.Exit != 1 {
		t.Errorf("the gate rule on a captured answer: exit %d", res.Exit)
	}
	res := EscResolution(w, []string{"entry", "## S50 a", "--dir", dir})
	if res.Exit != 0 || res.Values["captured"] != "1" || res.Values["citations"] != "1" {
		t.Errorf("the heading with its marker, a captured answer: %+v", res)
	}
	if res := EscResolution(w, []string{"entry", "S50 a", "--dir", t.TempDir()}); res.Exit != 1 || escTestRuleNames(res) != escRuleNoCorpus {
		t.Errorf("a directory with no transcript: %+v", res)
	}
	for _, args := range [][]string{{"entry"}, {"entry", "S50 a"}, {"entry", "S50 a", "--dir"}, {"entry", "S50 a", "--dir", ""},
		{"entry", "", "--dir", dir}, {"entry", "## ", "--dir", dir}, {"entry", "S50 a", "--transcript", dir}, {"entry", "S50 a", "--dir", dir, "more"}} {
		if res := EscResolution(w, args); res.Exit != 2 {
			t.Errorf("%q: exit %d", args, res.Exit)
		}
	}
}

func TestEscEntryCitedTimed(t *testing.T) {
	const due = "2030-01-02T03:00:00Z"
	decision := "## D\n**S" + "tatus:** DECIDED_AUTONOMOUSLY\n**Decision/Question:** source: recommendation; which way\n**Veto window:** open \u2014 DP-50-1\n" +
		"**Filed at step:** retro.md\n**Proceeds at:** " + due + "\n**Proceeded:** 2030-01-02T03:01:00Z\n\n"
	var answer base.Result
	basetest.Stub(t, record.DecSteeringVerb, func(base.World, []string) base.Result { return answer })
	for _, c := range []struct {
		name, text string
		answer     base.Result
		exit       int
		rules      string
		earliest   string
	}{
		{"released", decision, base.Result{Values: map[string]string{"answer": "MATCH 2030-01-02T02:00:00Z " + due + " 2030-01-02T03:01:00Z"}}, 0, "", due},
		{"not released", decision, base.Result{Exit: 1, Values: map[string]string{"answer": "NOMATCH-EARLY until later"}}, 1, escRuleTimed, ""},
		{"could not be asked", decision, base.Result{Exit: 2}, 2, escRuleUnverifiable, ""},
		{"filed nowhere", "", base.Result{}, 1, escRuleTimed, ""},
	} {
		w, ctl, _ := escTestWorld(t)
		escUpSession(t, w, ctl)
		dir := filepath.Join(record.TranscriptProjectsDir(w), record.TranscriptSlug(w.Root))
		escTestPut(t, escTestPending(w.Root), escTestEntry("## S50 a", "RESOLVED", escTimedLabel+" DP-50-1")+c.text)
		answer = c.answer
		res := EscResolution(w, []string{"entry", "S50 a", "--dir", dir})
		if res.Exit != c.exit || escTestRuleNames(res) != c.rules || res.Values["earliest"] != c.earliest {
			t.Errorf("%s: %+v\n%s%s", c.name, res, ctl.Stdout(), ctl.Stderr())
		}
	}
}
