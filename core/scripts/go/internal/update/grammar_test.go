package update

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// both runs f with what the shell engine answered under each of the two locales it is started in, count answers in
// all. The answers were recorded from bash with LC_ALL set to the locale; each test says what was run.
func both(t *testing.T, count int, f func(t *testing.T, calls *basetest.KeptCalls)) {
	kept := basetest.Kept(t, count)
	for _, locale := range []string{"C", "en_US.UTF-8"} {
		t.Run(locale, func(t *testing.T) {
			basetest.Beside(t)
			f(t, kept.Calls(t))
		})
	}
}

// grammarLines is every close word in every place a line can hold it, and the bytes that lie near.
func grammarLines() []string {
	var out []string
	words := []string{"ADOPTED UPSTREAM (v1.2.3)", "WITHDRAWN", "CLOSED AS REJECTED", "Withdrawn", "ADOPTED  UPSTREAM", "ADOPTED\u00a0UPSTREAM", "nothing"}
	for _, before := range []string{"", "  ", "\t", "\u00a0", "\u3000", "\ufeff", "<br>", "<br/>", " <br /> ", "<BR>", "- ", "- **PC-A — ", "## PC-A — **", "**",
		"** ", "***", "**a `b` ", "**a ", "`**", "`x` **", "said **a** ", "x ", "**\u00e9 ", "é", "\x01", "**\x00", "x\x00"} {
		for _, word := range words {
			for _, after := range []string{"", "**", "\r", " (original text, retained for the record)"} {
				out = append(out, before+word+after)
			}
		}
	}
	return append(out, "", " ", "- PC-A (original text, retained for the record) — x", "(original text, retained  for the record)", "\xffWITHDRAWN", "**\xff WITHDRAWN**", "WITHDRAWN\xff")
}

// The four line rules, compared with the awk the shell engine built from its own text: lib.sh's ledger_close_awk,
// ledger_entry_line_close_awk and ledger_archive_awk, and a rule that prints the four answers for each line.
func TestGrammarAgainstTheShell(t *testing.T) {
	both(t, 8, func(t *testing.T, calls *basetest.KeptCalls) {
		lines, closed, archived, held := grammarLines(), 0, 0, 0
		for _, line := range lines {
			got := bits(GrammarBodyCloses(line), GrammarEntryCloses(line), GrammarBodyArchives(line), GrammarEntryArchives(line))
			if got[2] == '1' && got[0] != '1' || got[3] == '1' && got[1] != '1' {
				t.Errorf("%q archives and does not close: %s", line, got)
			}
			switch {
			case got[3] == '1':
				archived++
			case got[1] == '1':
				closed++
			default:
				held++
			}
		}
		if closed == 0 || archived == 0 || held == 0 {
			t.Fatalf("the lines do not tell the answers apart: %d, %d, %d", closed, archived, held)
		}
		// One awk for all the lines that are valid text; one each for the few that are not, as awk ends at them.
		var valid, odd []string
		for _, line := range lines {
			if strings.Contains(line, "\xff") {
				odd = append(odd, line)
			} else {
				valid = append(valid, line)
			}
		}
		for _, batch := range append([][]string{valid}, single(odd)...) {
			out := calls.Answer(strings.Join(batch, "\n") + "\n")
			got := strings.Fields(out.Out)
			if out.Exit != 0 && len(batch) == 1 {
				t.Logf("awk could not read %q (exit %d): the Go decides it by its bytes", batch[0], out.Exit)
				continue
			}
			if out.Exit != 0 || len(got) != len(batch) {
				t.Fatalf("the shell's awk: exit %d, %d answers for %d lines", out.Exit, len(got), len(batch))
			}
			for i, line := range batch {
				if mine := bits(GrammarBodyCloses(line), GrammarEntryCloses(line), GrammarBodyArchives(line), GrammarEntryArchives(line)); mine != got[i] {
					t.Errorf("%q: %s, the shell says %s (body closes, entry closes, body archives, entry archives)", line, mine, got[i])
				}
			}
		}
	})
}

func bits(b ...bool) string {
	out := ""
	for _, v := range b {
		out += map[bool]string{false: "0", true: "1"}[v]
	}
	return out
}

func single(lines []string) (out [][]string) {
	for _, l := range lines {
		out = append(out, []string{l})
	}
	return out
}

// The title join over made-up entries, each compared with the shell's: lib.sh's ledger_archive_awk, with
// ledger_title_arm on the lines that start with = and ledger_title_join on the others.
func TestGrammarTitleAgainstTheShell(t *testing.T) {
	entries := [][]string{
		{"- **PC-A —", "  ADOPTED UPSTREAM (v1)** — x", "after **b"},
		{"- **PC-A —", "", "  ADOPTED UPSTREAM** — x"},
		{"- **PC-A —", " \t", "x**"},
		{"- **PC-A —", "\u00a0", "x**"},
		{"- **PC-A —", "\r", "x**"},
		{"- **PC-A** done", "  WITHDRAWN**"},
		{"- **a** and **b", "\t\tc", "d **e** f", "g** h", "i**"},
		{"## ****", "x**"}, {"## ***", "x**"}, {"## **é", "é ***", "y"}, {"plain", "**"}, {"- **a\x00**", "b**"}, {"- **a", "b\x00c", "d**"},
	}
	both(t, 2, func(t *testing.T, calls *basetest.KeptCalls) {
		joins := 0
		var in, want strings.Builder
		for _, e := range entries {
			in.WriteString("=" + e[0] + "\n" + strings.Join(e[1:], "\n") + "\n")
			var title GrammarTitle
			title.Arm(e[0])
			for _, line := range e[1:] {
				joined, ok := title.Next(line)
				if ok {
					joins++
				}
				fmt.Fprintf(&want, "[%s]\n", joined)
			}
		}
		out := calls.Answer(in.String())
		if out.Exit != 0 || out.Out != want.String() {
			t.Errorf("exit %d\nthe Go:\n%s\nthe shell:\n%s", out.Exit, want.String(), out.Out)
		}
		if joins < 4 {
			t.Errorf("only %d titles joined: the entries test nothing", joins)
		}
	})
}

const sectDoc = "# One\nintro\n## Step 4 — `The` *Gate*\na\n### Inner part\nb\n#### Deep\nc\n### Next inner\nd\n##\tTabbed  heading\ne\n##No blank\n" +
	"## ab\nshort\n####### seven\n## caf\xe9 latin\nf\n## café utf\ng\n## A long heading with many words\nh\n## nul\x00hidden\ni\n## \u00a0Wide\u00a0blank\nj\r\n## Carriage\r\nk"

// The shell's side is lib.sh's span_of <heading>, the document on stdin; a document is recorded by its digest.
func TestSectSpanAgainstTheShell(t *testing.T) {
	wants := []string{"The Gate", "step 4", "Inner", "Inner part", "Deep", "Tabbed heading", "No blank", "ab", "xx ab yy", "seven", "latin", "utf", "a long heading with many words and more",
		"long heading", "hidden", "nul", "wide blank", "Carriage", "One", "", "***", "—", "nope", "next", "é", "A", "caf"}
	both(t, 70, func(t *testing.T, calls *basetest.KeptCalls) {
		found := 0
		for _, doc := range []string{sectDoc, sectDoc + "\n", "", "\n", "## the gate"} {
			for _, want := range wants {
				if doc != sectDoc && want != "The Gate" && want != "Carriage" {
					continue
				}
				out := calls.Answer(keyHash([]byte(doc)), want)
				first, last, ok := SectSpan([]byte(doc), want)
				got := ""
				if ok {
					got = strconv.Itoa(first) + " " + strconv.Itoa(last)
					found++
				}
				if out.Exit != 0 || got != strings.TrimSpace(out.Out) {
					t.Errorf("the section %q is at %q, the shell says %q (exit %d)", want, got, out.Out, out.Exit)
				}
			}
		}
		if found < 10 {
			t.Errorf("only %d sections were found: the document tests nothing", found)
		}
	})
	got, ok := SectText([]byte(sectDoc), "Carriage")
	if !ok || string(got) != "## Carriage\r\nk" {
		t.Errorf("SectText: %q %v", got, ok)
	}
	if got, ok := SectText([]byte(sectDoc), "nope"); ok || got != nil {
		t.Errorf("SectText of no section: %q", got)
	}
}

// Two lines the shell makes equal are equal here, in either locale, and there is one line for each line. The shell's
// side is lib.sh's norm_lines, the text on stdin.
func TestSectLinesAgainstTheShell(t *testing.T) {
	texts := []string{"- Élan must *hold*.", "7. élan  must hold ...", "+ x", "+x", "-", "- ", "12) a", "12)a", "1.", "* * twice", "- 3. both", "3. - both", "a_b `c` **d**", "", "   ",
		". . .", "end. ", "tab\there", "wide\u00a0blank", "caf\xe9 X", "CAF\xc9", "\u212a", "k", "\u0130", "i", "cr\r", "Σ", "σ", "ς", "x \u3000", "\ufeffmark", "A\x0bB"}
	both(t, 4, func(t *testing.T, calls *basetest.KeptCalls) {
		var all [][]string // valid text at once, as the shell folds by the whole stream; then with the rest
		var valid []string
		for _, s := range texts {
			if strings.ToValidUTF8(s, "") == s {
				valid = append(valid, s)
			}
		}
		all = append(all, valid, texts)
		for _, lines := range all {
			text := []byte(strings.Join(lines, "\n") + "\n")
			out := calls.Answer(string(text))
			shell := strings.Split(strings.TrimSuffix(out.Out, "\n"), "\n")
			mine := SectLines(text)
			if out.Exit != 0 || len(shell) != len(lines) || len(mine) != len(lines) {
				t.Fatalf("exit %d: %d lines, the shell gives %d and the Go %d", out.Exit, len(lines), len(shell), len(mine))
			}
			pairs := 0
			for i := range lines {
				if base.LowerText(shell[i]) != mine[i] {
					t.Errorf("%q: %q, the shell says %q", lines[i], mine[i], shell[i])
				}
				for j := range lines[:i] {
					if shell[i] == shell[j] {
						if pairs++; mine[i] != mine[j] {
							t.Errorf("%q and %q are one line to the shell and two here", lines[i], lines[j])
						}
					}
				}
			}
			if pairs == 0 {
				t.Error("no two lines were equal: the comparison tests nothing")
			}
		}
	})
	if got := len(SectLines(nil)); got != 0 {
		t.Errorf("no text has %d lines", got)
	}
	if got := len(SectLines([]byte("\n\nx"))); got != 3 {
		t.Errorf("three lines were read as %d", got)
	}
}
