package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const answersWhen = "2030-01-01T00:00:00Z"

var answersDigest = strings.Repeat("a1", 32)

func answersEntry(heading, question, body string) string {
	return record.DecHistFormat(record.DecHistEntry{Heading: heading, After: []string{question}, Body: body})
}

func TestApplyAnswered(t *testing.T) {
	basetest.Beside(t)
	const label = "Approve this"
	d, ask := answersDigest, answersWhen+applyAnswerHead
	q := "- Question 1: Approve report " + d + "?"
	good := answersEntry(ask, q, label)
	for _, c := range []struct {
		name, text      string
		label           string
		answered, short bool
	}{
		{"the label", good, label, true, false},
		{"the label with its badge", answersEntry(ask, q, label+" (Recommended)"), label, true, false},
		{"more lines after the label", answersEntry(ask, q, label+"\nand more"), label, true, false},
		{"another entry first", answersEntry(ask, "- Question 1: other", "No") + good, label, true, false},
		{"any answer", answersEntry(ask, q, "Keep it"), ApplyAnyAnswer, true, false},

		{"an empty history", "", label, false, false},
		{"more on the label's line", answersEntry(ask, q, label+" -- no wait"), label, false, false},
		{"two badges", answersEntry(ask, q, label+" (Recommended) (Recommended)"), label, false, false},
		{"the label on the second line", answersEntry(ask, q, "No\n"+label), label, false, false},
		{"CR after the label", answersEntry(ask, q, label+"\r"), label, false, false},
		{"a no-break space in the label", answersEntry(ask, q, "Approve\u00a0this"), label, false, false},
		{"no label asked for", good, "", false, false},
		{"any answer, and it is blank", answersEntry(ask, q, " \t"), ApplyAnyAnswer, false, false},
		{"any answer, and it is a CR", answersEntry(ask, q, "\r"), ApplyAnyAnswer, false, false},
		{"another digest", answersEntry(ask, "- Question 1: "+strings.Repeat("b2", 32), label), label, false, false},
		{"the digest inside a longer run", answersEntry(ask, "- Question 1: ab"+d+"cd", label), label, false, false},
		{"the digest and one digit more", answersEntry(ask, "- Question 1: "+d+"F", label), label, false, false},
		{"the digest in capitals", answersEntry(ask, "- Question 1: "+strings.ToUpper(d), label), label, false, false},
		{"the digest cut to 8", answersEntry(ask, "- Question 1: "+d[:8], label), label, false, true},
		{"the digest cut to 63", answersEntry(ask, "- Question 1: "+d[:63], label), label, false, true},
		{"the digest cut to 8, in capitals", answersEntry(ask, "- Question 1: "+strings.ToUpper(d[:8]), label), label, false, true},
		{"the digest cut to 7", answersEntry(ask, "- Question 1: "+d[:7], label), label, false, false},
		{"8 digits from its middle", answersEntry(ask, "- Question 1: "+d[1:9], label), label, false, false},
		{"the digest cut short and no answer", answersEntry(ask, "- Question 1: "+d[:8], ""), label, false, false},
		{"the digest in another field", answersEntry(ask, "- Header: "+d, label), label, false, false},
		{"a NUL in the question", answersEntry(ask, "- Question\x00 1: "+d, label), label, false, false},
		{"a NUL in the answer", answersEntry(ask, q, "Keep\x00"), ApplyAnyAnswer, false, false},
		{"a typed message", answersEntry(answersWhen+" -- USER_PAUSE", q, label), label, false, false},
		{"a heading with no time", answersEntry("AskUserQuestion", q, label), label, false, false},
		{"a heading with two words before", answersEntry("a b"+applyAnswerHead, q, label), label, false, false},
		{"a second heading in the entry", answersEntry(ask, q+"\n## x", label), label, false, false},
		{"an entry typed inside an answer", answersEntry(ask, "- Question 1: other", "No\n"+strings.TrimSuffix(good, "\n\n")), label, false, false},
		{"no count", strings.Replace(good, "- Bytes: 12\n", "", 1), label, false, false},
		{"a count that is too long", strings.Replace(good, "- Bytes: 12\n", "- Bytes: 99\n", 1), label, false, false},
	} {
		h := record.DecHistParse([]byte(c.text), nil, true)
		if got, err := ApplyAnswered(h, d, c.label); err != nil || got != c.answered {
			t.Errorf("%s: answered %v, %v", c.name, got, err)
		}
		if got, err := ApplyShortCited(h, d); err != nil || got != c.short {
			t.Errorf("%s: cited short %v, %v", c.name, got, err)
		}
	}

	// An entry repeated inside an answer is an earlier one's words.
	quoted := record.DecHistList{Whole: true, Entries: []record.DecHistEntry{{Heading: ask, After: []string{q}, Lines: []record.DecHistLine{{Text: label, Quoted: true}}}}}
	if got, _ := ApplyAnswered(quoted, d, label); got {
		t.Error("a quoted first line answered")
	}
	quoted.Entries[0].Lines[0].Quoted = false
	if got, _ := ApplyAnswered(quoted, d, label); !got {
		t.Error("the same line, not quoted, did not answer")
	}
	quoted.Entries[0].Heading = "a b" + applyAnswerHead
	if got, _ := ApplyAnswered(quoted, d, label); got {
		t.Error("a heading with two words before its dash answered")
	}

	for _, bad := range []string{"", "UNAVAILABLE", d[:63], d + "a", strings.ToUpper(d)} {
		h := record.DecHistParse([]byte(good+answersEntry(ask, "- Question 1: "+bad+" "+strings.ToLower(d[:9]), label)), nil, true)
		if got, err := ApplyAnswered(h, bad, label); got || err != nil {
			t.Errorf("digest %q: %v, %v", bad, got, err)
		}
		if got, err := ApplyShortCited(h, bad); got || err != nil {
			t.Errorf("digest %q, cited short: %v, %v", bad, got, err)
		}
	}
	h := record.DecHistList{Entries: record.DecHistParse([]byte(good), nil, true).Entries}
	if got, err := ApplyAnswered(h, d, label); got || err == nil {
		t.Errorf("a history not read whole: %v, %v", got, err)
	}
	if got, err := ApplyShortCited(h, d); got || err == nil {
		t.Errorf("a history not read whole, cited short: %v, %v", got, err)
	}
}

const (
	answersOne  = "# Pending\n\n## one\n**Veto window:** closed - DP-7-1\n"
	answersTwo  = "\n## two\n**Veto window:** closed - DP-8-2\n"
	answersBack = "**Reversed:** by hand\n"
)

func answersPull(verb string) string { return "ask PULL " + verb + " " + answersDigest + " end\n" }

func TestApplyTimedFind(t *testing.T) {
	basetest.Beside(t)
	keep := answersPull("Keep")
	for _, c := range []struct {
		name, text string
		want       applyTimed // no ID: none is found
	}{
		{"one", answersOne + keep, applyTimed{ID: "DP-7-1", Verb: "Keep"}},
		{"no verb", answersOne + "ask " + answersDigest + "\n", applyTimed{ID: "DP-7-1"}},
		{"the newer of two", answersOne + keep + answersTwo + answersPull("Ours"), applyTimed{ID: "DP-8-2", Verb: "Ours"}},
		{"a newer one for another ask", answersOne + keep + answersTwo + "ask PULL Ours b" + answersDigest + "\n", applyTimed{ID: "DP-7-1", Verb: "Keep"}},
		{"an older one that was reversed", answersOne + keep + answersBack + answersTwo + answersPull("Ours"), applyTimed{ID: "DP-8-2", Verb: "Ours"}},
		{"the digest in a part of the entry", answersOne + "\n### part\n" + keep, applyTimed{ID: "DP-7-1", Verb: "Keep"}},
		{"an act that cannot be undone", answersOne + keep + "**Irreversible act:** rm x\n", applyTimed{ID: "DP-7-1", Verb: "Keep", NoUndo: true}},
		{"that act in another entry", answersOne + keep + answersTwo + "**Irreversible act:** rm x\n", applyTimed{ID: "DP-7-1", Verb: "Keep"}},
		{"that act under another decision's id", answersOne + "**Irreversible act:** rm x\n\n### part\n**Veto window:** closed - DP-8-2\n" + keep, applyTimed{ID: "DP-8-2", Verb: "Keep"}},

		{"reversed", answersOne + keep + answersBack, applyTimed{}},
		{"reversed in a part of the entry", answersOne + keep + "\n### part\n" + answersBack, applyTimed{}},
		{"a newer one that was reversed", answersOne + keep + answersTwo + answersPull("Ours") + answersBack, applyTimed{}},
		{"no digest", answersOne, applyTimed{}},
		{"the digest inside a longer run", answersOne + "ask PULL Keep ab" + answersDigest + "\n", applyTimed{}},
		{"the digest in the heading alone", "## PULL Keep " + answersDigest + "\n**Veto window:** closed - DP-7-1\n", applyTimed{}},
		{"no decision's id", "## one\n" + keep, applyTimed{}},
		{"a NUL before the ask", answersOne + "ask\x00 " + answersPull("Keep"), applyTimed{}},
		{"a NUL in a newer one: its line ends there, as the shell reads it", answersOne + keep + answersTwo + "x\x00\n" + answersPull("Ours"), applyTimed{ID: "DP-8-2", Verb: "Ours"}},
		{"nothing", "", applyTimed{}},
	} {
		got, ok := applyTimedFind(record.DecEntriesParse("f", []byte(c.text)), answersDigest)
		if ok != (c.want.ID != "") || ok && got != c.want {
			t.Errorf("%s: %+v, %v", c.name, got, ok)
		}
	}
}

func TestApplyTimedReply(t *testing.T) {
	basetest.Beside(t)
	for reply, want := range map[string]string{
		"Theirs": "Theirs", "PULL Ours": "Ours", "Blend the two": "Blend", "\nDelete\n": "Delete", "Keep": "Keep",
		"": "", "keep": "", "Theirsx": "", " Theirs": "", "Theirs\r": "", "Theirs\tx": "", "Theirs\u00a0x": "", "Theirs\nno": "", "no\nTheirs": "", "Ours\nTheirs": "", "PULL": "", "x\x00": "", "Keep \x00 x": "", "Keep\x00 x": "", "Keep\n\x00": "", "Delete caf\xe9": "",
	} {
		if verb, ok := applyTimedReply(reply); ok != (want != "") || ok && verb != want {
			t.Errorf("%q: %q, %v", reply, verb, ok)
		}
	}
}

func TestApplyAnsweredTimed(t *testing.T) {
	outcome, reply, said, exit, asked := "", "", "", 0, ""
	basetest.Stub(t, record.DecVerifyVerb, func(w base.World, args []string) base.Result {
		asked = strings.Join(args, " ")
		return base.Result{Exit: exit, Values: map[string]string{"outcome": outcome, "reply": reply, "line": said}}
	})
	w, _ := basetest.World(t, basetest.Installed())
	r := w.Root
	for _, n := range []string{"kept", "edited", "gone", "earlier", "again", "ab"} {
		put(t, r, n, n+"\n")
	}
	put(t, r, ".claude/hooks/h.sh", "x\n")
	for _, n := range []string{"gone", "earlier", "edited"} {
		put(t, r, ".claude/hooks/"+n+".sh", n+"\n")
	}
	git(t, w, r, "add", ".")
	git(t, w, r, "commit", "-qm", "a")
	git(t, w, r, "rm", "-q", "earlier", "again", ".claude/hooks/earlier.sh")
	git(t, w, r, "commit", "-qm", "b")
	must(t, os.Remove(filepath.Join(r, "gone")))
	must(t, os.Remove(filepath.Join(r, ".claude/hooks/gone.sh")))
	put(t, r, ".claude/hooks/edited.sh", "more\n")
	put(t, r, "edited", "more\n")
	put(t, r, "never", "x\n")
	put(t, r, "again", "x\n")
	put(t, r, "a*", "x\n")
	at := record.DecPendingPaths(w)[0]
	must(t, os.MkdirAll(filepath.Dir(at), 0o755))
	const by, label = "timed decision DP-7-1", "Approve this"
	del := answersOne + answersPull("Delete")
	keep := answersOne + answersPull("Keep")
	for _, c := range []struct {
		name, text, path, label string
		outcome, reply          string
		exit                    int
		want, asked, fault      string
	}{
		{"a row", keep, "kept", "*", record.DecReleased, "", 0, by + ": Keep", "DP-7-1 --release PULL Keep D", ""},
		{"a label", answersOne + "ask " + answersDigest + "\n", "", label, record.DecReleased, "", 0, by, "DP-7-1 --release DECLARE Approve this D", ""},
		{"a row and no family", keep, "", "*", record.DecReleased, "", 0, "", "", ""},
		{"no label", keep, "kept", "", record.DecReleased, "", 0, "", "", ""},
		{"a verb no question offers", answersOne + answersPull("Maybe"), "kept", "*", record.DecReleased, "", 0, "", "", ""},
		{"refused", keep, "kept", "*", record.DecRefused, "", 1, "", "DP-7-1 --release PULL Keep D", ""},
		{"a label, refused", keep, "", label, record.DecRefused, "", 1, "", "DP-7-1 --release DECLARE Approve this D", ""},
		{"released, with an exit that is not 0", keep, "kept", "*", record.DecReleased, "", 1, "", "DP-7-1 --release PULL Keep D", "could not be checked"},
		{"could not be checked", keep, "kept", "*", record.DecUnverifiable, "", 2, "", "DP-7-1 --release PULL Keep D", "could not be checked"},
		{"an answer of no kind", keep, "kept", "*", "", "", 0, "", "DP-7-1 --release PULL Keep D", "could not be checked"},
		{"the operator typed a verb", keep, "kept", "*", record.DecAnswered, "Theirs please", 1, "operator reply to DP-7-1: Theirs", "DP-7-1 --release PULL Keep D", ""},
		{"the operator typed something else", keep, "kept", "*", record.DecAnswered, "not yet", 1, "", "DP-7-1 --release PULL Keep D", ""},
		{"a label, and the operator typed", keep, "", label, record.DecAnswered, "Keep", 1, "", "DP-7-1 --release DECLARE Approve this D", ""},
		{"the operator typed Delete, no way back", keep, "never", "*", record.DecAnswered, "Delete", 1, "", "DP-7-1 --release PULL Keep D", ""},
		{"the operator typed Delete", keep, "kept", "*", record.DecAnswered, "Delete", 1, "operator reply to DP-7-1: Delete", "DP-7-1 --release PULL Keep D", ""},

		{"Delete, unchanged since HEAD", del, "kept", "*", record.DecReleased, "", 0, by + ": Delete", "-", ""},
		{"Delete, gone and held by HEAD", del, "gone", "*", record.DecReleased, "", 0, by + ": Delete", "-", ""},
		{"Delete, a file core names", del, "core/hooks/h.sh", "*", record.DecReleased, "", 0, by + ": Delete", "-", ""},
		{"Delete, a core file with no place here", del, "core/nowhere/h.sh", "*", record.DecReleased, "", 0, "", "-", ""},
		{"Delete, a dropped file core names, gone and held by HEAD", del, "core/hooks/gone.sh", "*", record.DecReleased, "", 0, by + ": Delete", "-", ""},
		{"Delete, a dropped file core names, gone and held by an earlier commit", del, "core/hooks/earlier.sh", "*", record.DecReleased, "", 0, by + ": Delete", "-", ""},
		{"Delete, a dropped file named without core, gone and held by HEAD", del, "hooks/gone.sh", "*", record.DecReleased, "", 0, by + ": Delete", "-", ""},
		{"Delete, a dropped file named without core, gone and held by an earlier commit", del, "hooks/earlier.sh", "*", record.DecReleased, "", 0, by + ": Delete", "-", ""},
		{"Delete, a dropped file core names, edited", del, "core/hooks/edited.sh", "*", record.DecReleased, "", 0, "", "-", ""},
		{"Delete, a dropped file named without core, edited", del, "hooks/edited.sh", "*", record.DecReleased, "", 0, "", "-", ""},
		{"Delete, a dropped file core names, never there", del, "core/hooks/none.sh", "*", record.DecReleased, "", 0, "", "-", ""},
		{"Delete, gone and held by an earlier commit", del, "earlier", "*", record.DecReleased, "", 0, by + ": Delete", "-", ""},
		{"Delete, edited", del, "edited", "*", record.DecReleased, "", 0, "", "-", ""},
		{"Delete, never committed", del, "never", "*", record.DecReleased, "", 0, "", "-", ""},
		{"Delete, held by an earlier commit and written anew", del, "again", "*", record.DecReleased, "", 0, "", "-", ""},
		{"Delete, never there", del, "none", "*", record.DecReleased, "", 0, "", "-", ""},
		{"Delete, a name that reads as a pattern", del, "a*", "*", record.DecReleased, "", 0, "", "-", ""},
		{"Delete, a gone name that reads as a pattern", del, "earl*", "*", record.DecReleased, "", 0, "", "-", ""},
		{"Delete, no path", del, "", "*", record.DecReleased, "", 0, "", "-", ""},
		{"Delete, a path that climbs", del, "x/../kept", "*", record.DecReleased, "", 0, "", "-", ""},
		{"Delete, never committed, an act that cannot be undone", del + "**Irreversible act:** rm\n", "never", "*", record.DecReleased, "", 0, by + ": Delete", "-", ""},
	} {
		must(t, os.WriteFile(at, []byte(c.text), 0o644))
		outcome, reply, said, exit, asked = c.outcome, c.reply, "TIMED-SAID", c.exit, ""
		family := "fam"
		if strings.Contains(c.name, "a dropped file") {
			family = applyDropFamily
		}
		if strings.Contains(c.name, "no family") {
			family = ""
		}
		ask := ApplyAsk{Family: family, Path: c.path, Digest: answersDigest}
		got, err := applyAnsweredBy(w, ask, c.label)
		if got != c.want || (err != nil) != (c.fault != "") || err != nil && !strings.Contains(err.Error(), c.fault) {
			t.Errorf("%s: %q, %v", c.name, got, err)
		}
		if a := strings.ReplaceAll(asked, answersDigest, "D"); c.asked != "-" && a != c.asked {
			t.Errorf("%s: asked %q", c.name, a)
		}
		if c.label == ApplyAnyAnswer && c.fault == "" {
			if kept, err := (&applyAnswers{w: w}).keeps(ask); err != nil || kept != strings.HasSuffix(c.want, ": Keep") {
				t.Errorf("%s: it is kept: %v %v", c.name, kept, err)
			}
		}
		if ok, _ := ApplyAnsweredTimed(w, ask, c.label); ok != (c.want != "") {
			t.Errorf("%s: ApplyAnsweredTimed says %v", c.name, ok)
		}
	}

	outcome, exit = record.DecReleased, 0
	ask := ApplyAsk{Family: "fam", Path: "kept", Digest: answersDigest[:63]}
	if got, err := applyAnsweredBy(w, ask, "*"); got != "" || err != nil {
		t.Errorf("a digest that is not whole: %q, %v", got, err)
	}
	ask.Digest = answersDigest
	must(t, os.WriteFile(at, []byte(del), 0o644))
	head := filepath.Join(r, ".git", "HEAD")
	aside(t, head, func() {
		if got, err := applyAnsweredBy(w, ask, "*"); got != "" || err == nil {
			t.Errorf("git cannot answer: %q, %v", got, err)
		}
	})
	must(t, os.Remove(at))
	if got, err := applyAnsweredBy(w, ask, "*"); got != "" || err != nil {
		t.Errorf("no file of decisions: %q, %v", got, err)
	}
	if os.Geteuid() != 0 {
		must(t, os.WriteFile(at, []byte(del), 0o000))
		if got, err := applyAnsweredBy(w, ask, "*"); got != "" || err == nil {
			t.Errorf("a file of decisions that may not be read: %q, %v", got, err)
		}
	}
}
