package round

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
)

var joinContractTestKeyRe = regexp.MustCompile("^([[:space:]-]*[*_`]*disposition|[[:space:]]*-[[:space:]]*[*_`]*[Dd]isposition)[*_`]*:")

func joinContractTestKey(line string) bool { return joinContractTestKeyRe.MatchString(line) }

func joinContractTestFile(name, text string) joinFile {
	return joinFile{Name: name, Path: "/r/" + name, Data: []byte(text)}
}

// joinContractTestRows writes rows one a line: the kind, then what the kind carries, a tab between.
func joinContractTestRows(c joinContractRows) string {
	var out []string
	for _, r := range c.Rows {
		f := []string{string(r.Kind)}
		switch r.Kind {
		case joinContractOpen, joinContractClosed, joinContractSup:
			f = append(f, r.Part, r.Entry)
		case joinContractChain, joinContractChOpen:
			f = append(f, r.Entry, r.Value)
		case joinContractAside:
			f = append(f, r.File, r.Entry, fmt.Sprint(r.Line))
		case joinContractNoDisp:
			f = append(f, r.File, r.Entry)
		default:
			f = append(f, r.File, r.Entry, r.Value)
			if r.Kind == joinContractRuling && strings.HasPrefix(r.Value, "DP-") {
				f = append(f, r.Part, r.ID, r.Other)
			}
		}
		out = append(out, strings.TrimRight(strings.Join(f, "\t"), "\t"))
	}
	return strings.Join(append(out, fmt.Sprintf("N\t%d\t%d", c.Entries, c.Edited)), "\n")
}

const joinContractTestSup = "<!-- shard: 01.md -->\n### F-1\n- disposition: escalated\n- edit: n/a\n\n### S-1\n- disposition: escalated\n- supersedes: 01.md F-1\n- edit: n/a\n\n### A-1\n- disposition: repaired\n- closes: 01.md S-1\n- edit: n/a\n\n### S-2\n- disposition: escalated\n- supersedes: 01.md S-3\n- edit: n/a\n\n### S-3\n- disposition: escalated\n- edit: n/a\n"

const joinContractTestClose = "<!-- shard: 01.md -->\n### F-6 — MAJOR\n- disposition: repaired\n- edit: n/a (no edit)\n- closes: 01.md F-6 — MAJOR\n\n### F-1 — MAJOR\n- source: s-1.md#F-1\n- disposition: escalated\n- edit: n/a\n\n### F-6 — MAJOR\n- disposition: escalated\n- edit: n/a\n\n<!-- shard: 02.md -->\n### F-1 — MAJOR\n- source: s-1.md#F-1\n- disposition: escalated\n- edit: n/a\n\n### serial F-1 by token — MAJOR\n- source: s-1.md#F-1\n- disposition: repaired\n- edit: n/a (no edit)\n\n### serial F-1 — MAJOR\n- disposition: repaired\n- edit: n/a (no edit)\n- **closes:** `01.md F-1 — MAJOR`\n"

func TestJoinContractCheck(t *testing.T) {
	major := func(claim string) string {
		return "### F-1 — MAJOR\n- disposition: repaired\n- edit: a.md\n- claim now asserted: " + claim + "\n"
	}
	entry := func(lines string) string { return "### F-1\n" + lines }
	for _, c := range []struct {
		label  string
		record bool
		text   string
		want   string
	}{
		{"blocks of another field are plain entries", false,
			"### F-7 — MINOR\n- disposition: repaired\n- edit: s1/stories/a.md:3\n- siblings: checked\n\n### F-8 — MINOR\n- disposition: repaired\n- edit: s1/stories/a.md:4\n- **siblings:**\n\n```text\n$ grep -rn -F 'old' s1/stories/a.md\n1\n```\n\n### F-9 — MINOR\n- disposition: repaired\n- edit: s1/stories/a.md:5\n- siblings:\n\n```derived\n$ grep -c -F 'new' s1/stories/a.md\n1\n```\n",
			"N\t3\t3"},
		{"a set-aside", false,
			"### F-1 — MAJOR\n- disposition: repaired\n- edit: s1/stories/a.md:3\n- siblings: n/a (insertion)\n- claim now asserted: X. Y is outside this shard and is not required.\n",
			"SETASIDE\tf.md\tF-1 — MAJOR\t1\nN\t1\t1"},
		{"a remainder handed off in a second entry", true,
			"### F-1 — MAJOR\n- source: x/s-1.md#F-1\n- disposition: repaired\n- edit: s1/stories/a.md:3\n- siblings: n/a (insertion)\n- claim now asserted: X. Y is outside this shard; escalated below.\n\n### F-1 (remainder) — MAJOR\n- source: s-1.md#F-1\n- disposition: escalated\n- edit: n/a\n",
			"E\tf.md\tF-1 (remainder) — MAJOR\nN\t2\t1"},
		{"closure is by name, by a later entry", true, joinContractTestClose,
			"X\t01.md\tF-1 — MAJOR\nE\t01.md\tF-6 — MAJOR\nE\t02.md\tF-1 — MAJOR\nN\t6\t0"},
		{"parts close nothing", false, joinContractTestClose,
			"E\t01.md\tF-1 — MAJOR\nE\t01.md\tF-6 — MAJOR\nE\t02.md\tF-1 — MAJOR\nN\t6\t0"},
		{"the key and its five words", false,
			"# preamble\n\n### F-1\n- outcome: done\n- edit: n/a\n\n### F-2\n- disposition: done\n- edit: n/a\n\n### F-3\n- disposition: not-reproduced\n- edit: n/a\n\n### F-4\n- disposition: operator-ruling\n- edit: n/a\n- ruling: 2026-01-01T00:00:00Z\n",
			"NODISP\tf.md\tF-1\nBADDISP\tf.md\tF-2\tdone\nRULING\tf.md\tF-4\t2026-01-01T00:00:00Z\nN\t3\t0"},
		{"a gap fill, and an escalated entry with the same words", false,
			"### F-4\n- disposition: repaired\n- edit: n/a\n- claim now asserted: one pool down makes the total unavailable. This is a gap fill; the lead may veto it.\n\n### F-5\n- disposition: escalated\n- edit: n/a\n- claim now asserted: a gap fill the operator decides.\n",
			"GAPFILL\tf.md\tF-4\nE\tf.md\tF-5\nN\t2\t0"},
		{"a chain, its closed member, and a link to a later escalation", true, joinContractTestSup,
			"DANGLING\tf.md\tS-2\t01.md S-3\nCHAIN\t01.md S-1\t01.md F-1\nCHOPEN\t01.md S-1\t01.md F-1\nE\t01.md\tF-1\nX\t01.md\tS-1\nE\t01.md\tS-2\nE\t01.md\tS-3\nN\t5\t0"},
		{"the same record with no links", true, regexp.MustCompile("(?m)^- supersedes:.*\n").ReplaceAllString(joinContractTestSup, ""),
			"E\t01.md\tF-1\nX\t01.md\tS-1\nE\t01.md\tS-2\nE\t01.md\tS-3\nN\t5\t0"},
		{"parts read no links", false, joinContractTestSup,
			"E\t01.md\tF-1\nE\t01.md\tS-1\nE\t01.md\tS-2\nE\t01.md\tS-3\nN\t5\t0"},

		{"a set-aside runs on to the next line", false, major("X.\n  Y is outside the section."), "SETASIDE\tf.md\tF-1 — MAJOR\t1\nN\t1\t1"},
		{"a claim ends at a blank line", false, major("X.\n\nY is outside the section."), "N\t1\t1"},
		{"a claim ends at the next field", false, major("X.\n- note: outside the section.\n  not required"), "N\t1\t1"},
		{"a claim ends at a fence", false, major("X.\n```\na\n```\nnot required"), "N\t1\t1"},
		{"outside the scope is not outside the shard", false, major("Y is outside this scope."), "N\t1\t1"},
		{"handed to the serial remediator", false, major("Y is outside this part; the serial remediator has it."), "N\t1\t1"},
		{"a minor entry sets aside", false, strings.Replace(major("not required"), "MAJOR", "MINOR", 1), "N\t1\t1"},
		{"a word that only holds MAJOR", false, strings.Replace(major("not required"), "MAJOR", "MAJORITY", 1), "N\t1\t1"},
		{"a critical one, in small letters", false, strings.Replace(major("NOT REQUIRED"), "MAJOR", "(critical)", 1), "SETASIDE\tf.md\tF-1 — (critical)\t1\nN\t1\t1"},
		{"a ruling that edits is held to it too", false, strings.Replace(major("not required"), "repaired", "operator-ruling\n- ruling: x", 1),
			"SETASIDE\tf.md\tF-1 — MAJOR\t1\nRULING\tf.md\tF-1 — MAJOR\tx\nN\t1\t1"},
		{"a ruling is never a gap fill", false, entry("- disposition: operator-ruling\n- ruling: x\n- claim now asserted: a gap-fill\n"), "RULING\tf.md\tF-1\tx\nN\t1\t0"},
		{"a gap fill with its cite", false, entry("- disposition: repaired\n- edit: `art/a.md:12` and more\n- claim now asserted: gapfill\n"), "GAPFILL\tf.md\tF-1\tart/a.md:12\nN\t1\t1"},
		{"the longest extension is taken", false, entry("- disposition: repaired\n- edit: a.jsonl:7\n- claim now asserted: veto\n"), "GAPFILL\tf.md\tF-1\ta.jsonl:7\nN\t1\t1"},

		{"a word with a tail", false, entry("- disposition: repaired-later\n"), "BADDISP\tf.md\tF-1\trepaired-later\nN\t1\t0"},
		{"a word, then a remark", false, entry("- **Disposition:** `Repaired` (see below)\n"), "N\t1\t0"},
		{"a word outside the five in a record", true, entry("- disposition: done\n"), "BADDISP\tf.md\tF-1\tdone\nN\t1\t0"},
		{"a value that opens with no letter", false, entry("- disposition: 1 repaired\n"), "BADDISP\tf.md\tF-1\t1 repaired\nN\t0\t0"},
		{"a value that opens with a letter of another alphabet", false, entry("- disposition: \u0440epaired\n"), "BADDISP\tf.md\tF-1\t\u0440epaired\nN\t0\t0"},
		{"an empty value over an edit", false, entry("- disposition:\n- edit: a.md\n"), "NODISP\tf.md\tF-1\nN\t0\t0"},
		{"a count above the first heading", false, "- disposition: 4 repaired\n", "N\t0\t0"},
		{"a heading with neither line", false, "### notes\ntext\n", "N\t0\t0"},
		{"an edit label in capitals is no edit line", false, entry("- Edit: a.md\n"), "N\t0\t0"},
		{"lines in a fence are not read", false, entry("```\n- edit: a.md\n### F-2\n```\n"), "N\t0\t0"},
		{"a shorter run does not close a fence", false, entry("````\n```\n- edit: a.md\n````\n- edit: b.md\n"), "NODISP\tf.md\tF-1\nN\t0\t0"},

		{"a timed cite names its entry by id", false, "### F-1 — MAJOR\n- disposition: operator-ruling\n- ruling: `DP-7-1`\n", "RULING\tf.md\tF-1 — MAJOR\tDP-7-1\tf.md\tF-1\nN\t1\t0"},
		{"a second entry with the id follows", false, "### F-1 — MAJOR\n- disposition: operator-ruling\n- ruling: DP-7-1\n### F-1 -- more\n- disposition: skipped\n",
			"RULING\tf.md\tF-1 — MAJOR\tDP-7-1\tf.md\tF-1\tF-1 -- more\nN\t2\t0"},
		{"the id stands in another part", true, "### F-1 — MAJOR\n- disposition: operator-ruling\n- ruling: DP-7-1\n<!-- shard: 02.md -->\n### F-1\n- disposition: skipped\n",
			"RULING\tf.md\tF-1 — MAJOR\tDP-7-1\tf.md\tF-1\nN\t2\t0"},
		{"a ruling with no cite", false, entry("- disposition: operator-ruling\n"), "RULING\tf.md\tF-1\nN\t1\t0"},

		{"a chain of three is counted once, under its latest", true,
			"### A\n- disposition: escalated\n### B\n- disposition: escalated\n- supersedes: f.md A\n### C\n- disposition: escalated\n- **supersedes:** `f.md B`\n",
			"SUP\tf.md\tA\nSUP\tf.md\tB\nCHAIN\tf.md C\tf.md A ; f.md B\nE\tf.md\tA\nE\tf.md\tB\nE\tf.md\tC\nN\t3\t0"},
		{"a chain whose members are all closed", true,
			"### A\n- disposition: escalated\n### B\n- disposition: escalated\n- supersedes: f.md A\n### C\n- disposition: repaired\n- closes: f.md A\n- closes: f.md B\n",
			"CHAIN\tf.md B\tf.md A\nX\tf.md\tA\nX\tf.md\tB\nN\t3\t0"},
	} {
		got := joinContractTestRows(joinContractCheck([]joinFile{joinContractTestFile("f.md", c.text)}, c.record, joinContractTestKey))
		if got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.label, got, c.want)
		}
	}
}

// Closure is positional over the records in the order given.
func TestJoinContractAcrossRecords(t *testing.T) {
	one := joinContractTestFile("r.md", "<!-- shard: 01.md -->\n### F-1\n- disposition: escalated\n")
	two := joinContractTestFile("r-serial.md", "### F-1\n- disposition: repaired\n- closes: 01.md F-1\n")
	got := joinContractTestRows(joinContractCheck([]joinFile{one, {Name: "empty.md"}, two}, true, joinContractTestKey))
	if want := "X\t01.md\tF-1\nN\t2\t0"; got != want {
		t.Errorf("in order: %q", got)
	}
	got = joinContractTestRows(joinContractCheck([]joinFile{two, one}, true, joinContractTestKey))
	if want := "E\t01.md\tF-1\nN\t2\t0"; got != want {
		t.Errorf("the closing record first: %q", got)
	}
	// A fence left open ends with its file.
	open := joinContractTestFile("a.md", "```\n")
	got = joinContractTestRows(joinContractCheck([]joinFile{open, joinContractTestFile("b.md", "### F-1\n- edit: a.md\n")}, false, joinContractTestKey))
	if want := "NODISP\tb.md\tF-1\nN\t0\t0"; got != want {
		t.Errorf("after an open fence: %q", got)
	}
}
