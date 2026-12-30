package gate

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// armsSaid is one check's own answer as a rule or a project's arm wrote it, before its row admits it.
type armsSaid struct {
	ID, Result, Examined, Evidence, Message string
}

// armsAdmit is what a row makes of such an answer: a pass that looked at nothing, a skip for a reason the row
// does not declare, and a word that is no result are all FAIL.
func armsAdmit(s armsSaid, skips []string) answer {
	a := answer{Result: s.Result, Examined: s.Examined, Evidence: s.Evidence, Message: clip(oneLine(s.Message), 160)}
	if a.Evidence == "" {
		a.Evidence = "-"
	}
	fail := func(why string) answer {
		a.Result, a.Message = resFail, why
		return a
	}
	if s.Result != resPass && s.Result != resFail && s.Result != resSkip {
		a.Examined, a.Evidence = "-", "-"
		return fail("no-verdict")
	}
	if !isDigits(s.Examined) {
		a.Examined, a.Evidence = "-", "-"
		return fail("no-count")
	}
	if s.Result == resPass && allZero(s.Examined) {
		return fail("examined-nothing")
	}
	if s.Result == resSkip {
		word, ok := strings.CutPrefix(s.Evidence, "reason=")
		if !ok || word == "" {
			return fail("undeclared-skip:none")
		}
		if !contains(skips, word) {
			return fail("undeclared-skip:" + oneWord(word))
		}
	}
	return a
}

var armsNativeRE = regexp.MustCompile(`\A[ \t]*(\S+)[ \t]+(\S+)(?:[ \t]+(.*))?\z`)
var armsCountRE = regexp.MustCompile(`\Aexamined=([0-9]{1,18})(?:[ \t\r]+(.*))?\z`)

// armsNative is what one run of a project's own arm makes of its check. The arm answers with a line
// `GATE-ARM <id> PASS|FAIL|SKIP examined=<n> [<evidence> [<message>]]`. No such line, a line that opens so and is
// not in that form, one that holds a NUL, a line for another check, or an exit other than 0 with no FAIL line is a FAIL; a FAIL line stands
// against any later one. The reason of a SKIP is everything up to the next space: a tab or a carriage return after the word makes it another word.
func armsNative(id string, r ruleRun, stopped string, skips []string) answer {
	if stopped != "" {
		return answer{Result: resFail, Examined: "-", Evidence: r.cite(1), Message: clip(oneLine("arm-error "+stopped), 160)}
	}
	var got *answer
	for n, line := range r.Lines {
		rest, ok := strings.CutPrefix(line, "GATE-ARM ")
		if !ok {
			continue
		}
		if strings.Contains(rest, "\x00") {
			return answer{Result: resFail, Examined: "-", Evidence: r.cite(n + 1), Message: "no-verdict: a GATE-ARM line that holds a NUL"}
		}
		m := armsNativeRE.FindStringSubmatch(strings.TrimLeft(rest, " \t"))
		if m == nil {
			return answer{Result: resFail, Examined: "-", Evidence: r.cite(n + 1), Message: "no-verdict: a GATE-ARM line that is not <id> <result>, blanks or tabs between them"}
		}
		if m[1] != id {
			return answer{Result: resFail, Examined: "-", Evidence: r.cite(n + 1),
				Message: clip(oneLine(fmt.Sprintf("GATE_ARM script emitted GATE-ARM for undeclared id %q; it may emit only %s", m[1], id)), 160)}
		}
		said := armsSaid{ID: id, Result: m[2]}
		if c := armsCountRE.FindStringSubmatch(m[3]); c != nil {
			said.Examined = c[1]
			said.Evidence, said.Message, _ = strings.Cut(c[2], " ")
			if i := strings.IndexAny(said.Evidence, "\t\r"); i >= 0 && said.Result != resSkip {
				said.Evidence, said.Message = said.Evidence[:i], trimBlanks(said.Evidence[i:]+" "+said.Message)
			}
		}
		a := armsAdmit(said, skips)
		a.Evidence, a.Message = oneWord(a.Evidence), oneLine(a.Message)
		if a.Result == resFail && a.Evidence == "-" {
			a.Evidence = r.cite(n + 1)
		}
		if got == nil || got.Result != resFail {
			got = &a
		}
	}
	switch {
	case r.Result.Exit != 0 && (got == nil || got.Result != resFail):
		return answer{Result: resFail, Examined: "-", Evidence: r.cite(1), Message: "arm-error rc=" + strconv.Itoa(r.Result.Exit)}
	case got == nil:
		return answer{Result: resFail, Examined: "-", Evidence: r.cite(1), Message: "no-verdict"}
	}
	return *got
}

// oneWord is s with every blank and control character shown as "?": a cell of a result line is one word.
func oneWord(s string) string { return strings.ReplaceAll(oneLine(s), " ", "?") }

// armsQuoted says whether a quote or a backslash stands inside a placeholder of an arm that asks for stories or
// series: the arm as it is written and its words then differ on whether they ask.
func armsQuoted(arm string, words []string) bool {
	for _, p := range []string{"{STORY}", "{STORIES", "{SERIES}"} {
		in := false
		for _, w := range words {
			in = in || strings.Contains(w, p)
		}
		if in != strings.Contains(arm, p) {
			return true
		}
	}
	return false
}

// armsHidden says whether a path has a name that opens with a dot where the pattern it was found by has none. Both
// are read from their ends, for one of them may be relative.
func armsHidden(pattern, path string) bool {
	want, have := strings.Split(pattern, "/"), strings.Split(path, "/")
	for i := 1; i <= len(want) && i <= len(have); i++ {
		if strings.HasPrefix(have[len(have)-i], ".") && !strings.HasPrefix(want[len(want)-i], ".") {
			return true
		}
	}
	return false
}

// armsFoldNative is the row of a project's arm that ran once for each story or series: a pass counts what every
// passing run looked at.
func armsFoldNative(as []answer) answer {
	out := foldRuns(as, false)
	if len(as) < 2 || out.Result != resPass {
		return out
	}
	total := 0
	for _, a := range as {
		if a.Result != resPass {
			continue
		}
		n, err := strconv.Atoi(a.Examined)
		if err != nil || total+n < total {
			return answer{Result: resFail, Examined: "-", Evidence: a.Evidence, Message: "no-count: " + clip(a.Examined, 40) + " is too large to add"}
		}
		total += n
	}
	out.Examined = strconv.Itoa(total)
	return out
}

// armsShared is the answers of a rule that answers several rows: Values["arms"], one line for each check, its
// five cells apart by tabs. Every row it is asked for gets one; a check none of them is fails them all.
func armsShared(r ruleRun, ids []string, skips map[string][]string) map[string]answer {
	line, text := r.says()
	all := func(why string) map[string]answer {
		out := map[string]answer{}
		for _, id := range ids {
			out[id] = answer{Result: resFail, Examined: "-", Evidence: r.cite(line), Message: clip(oneLine(trimBlanks(why+" "+text)), 160)}
		}
		return out
	}
	if r.Panic != "" {
		return all("the rule panicked: " + r.Panic)
	}
	out, failed := map[string]answer{}, false
	for _, l := range linesOf(r.Result.Values["arms"]) {
		f := strings.SplitN(l, "\t", 5)
		if len(f) != 5 || !contains(ids, f[0]) {
			return all(fmt.Sprintf("the rule answered with a line for no row of its own: %q", l))
		}
		if _, twice := out[f[0]]; twice {
			return all("the rule answered twice for " + f[0])
		}
		a := armsAdmit(armsSaid{f[0], f[1], f[2], f[3], f[4]}, skips[f[0]])
		out[f[0]], failed = a, failed || a.Result == resFail
	}
	switch {
	case r.Result.Exit != 0 && !failed:
		return all("rc=" + strconv.Itoa(r.Result.Exit))
	case r.Result.Exit == 0 && r.Result.Status == resSkip:
		return all("undeclared-skip:" + r.Result.Reason)
	}
	for _, id := range ids {
		if _, ok := out[id]; !ok {
			out[id] = answer{Result: resFail, Examined: "-", Evidence: r.cite(line), Message: "no-verdict"}
		}
	}
	return out
}

// armsExt is one check of the project's own extensions as a row.
type armsExt struct {
	Row   Row     // KindLead when nothing answers it by itself
	Entry string  // the file that defines it, from the skill directory
	Line  int     // the line of its arm there
	Fail  *answer // the answer it has without being run
}

// armsExtensions is the rows the project's extensions add to a gate, in order. refused is a check no gate can
// be run with: one that arms a check of ours. reused is the checks with the number of one of ours and no arm: they
// get no row, and the row of that number stays ours.
func armsExtensions(g GateRows, checks []record.GatesliceExtCheck) (exts []armsExt, reused []record.GatesliceExtCheck, refused string) {
	ours, first := map[string]bool{}, map[string]string{}
	for _, r := range g.Rows {
		ours[r.ID] = true
	}
	for _, id := range g.Beside {
		ours[id] = true
	}
	for _, c := range checks {
		armed := c.Arm != "" || c.ArmError != ""
		if ours[c.ID] {
			if armed {
				return nil, nil, fmt.Sprintf("extension check %s (%s) carries a GATE_ARM line but its id is a core row of %s", c.ID, base.ShownName(c.Entry), g.ID)
			}
			reused = append(reused, c)
			continue
		}
		e := armsExt{Row: Row{ID: c.ID, Kind: KindScript, Skips: c.Skip}, Entry: c.Entry, Line: c.ArmLine}
		at := fmt.Sprintf("%s:%d", base.ShownName(c.Entry), c.ArmLine)
		fail := func(why string) {
			e.Fail = &answer{Result: resFail, Examined: "-", Evidence: at, Message: clip(oneLine(why), 300)}
		}
		if other, twice := first[c.ID]; twice {
			for i := range exts {
				if exts[i].Row.ID == c.ID {
					e = exts[i]
					fail(fmt.Sprintf("two extension entries define this check: %s and %s", base.ShownName(other), base.ShownName(c.Entry)))
					e.Row.Kind = KindScript
					exts[i] = e
				}
			}
			continue
		}
		first[c.ID] = c.Entry
		switch {
		case c.ArmError == "types-indented":
			fail("GATE_TYPES line refused (types-indented); expected <!-- GATE_TYPES: <type>[, <type>] --> at column 0")
		case c.ArmError != "":
			fail("GATE_ARM line refused (" + c.ArmError + "); expected <!-- GATE_ARM: <arm> | native [| skip=<tok>[,<tok>]] -->")
		case !armed:
			e.Row = Row{ID: c.ID, Kind: KindLead}
		default:
			words, ok := cutArm(c.Arm)
			switch {
			case !ok:
				fail("GATE_ARM arm refused: a quote or a backslash is left open")
			case len(words) == 0 || words[0] == "":
				fail("GATE_ARM arm refused: it is empty")
			case strings.ContainsAny(words[0], "/{*") || strings.Contains(words[0], ".."):
				fail(fmt.Sprintf("GATE_ARM arm refused: its first word %q must be a bare script name", words[0]))
			case armsQuoted(c.Arm, words):
				fail("GATE_ARM arm refused: a quote or a backslash stands inside a placeholder")
			default:
				e.Row.Args = words
			}
		}
		exts = append(exts, e)
	}
	return exts, reused, ""
}

// armsDefaultHome is where a project keeps its own arms when no manifest says: the one the shipped manifest names.
const armsDefaultHome = "scripts/ai-dlc" + "-local"

// armsHome is the directory a manifest's consumer_machinery_home names. said is false when it names none.
// A carriage return, alone or before a newline, ends a line there.
var armsHomeRE = regexp.MustCompile(`(?m)^consumer_machinery_home:[ \t]*(\S+)[ \t]*$`)

func armsHome(manifest string) (home string, said bool) {
	manifest = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(manifest)
	if m := armsHomeRE.FindStringSubmatch(manifest); m != nil {
		return strings.TrimSuffix(m[1], "/"), true
	}
	return "", false
}

// armsStarts is how a project's arm is started: a shell file with bash, any other as the file itself, whose
// first line picks its interpreter. refused is why it cannot be.
func armsStarts(path string, info base.Info, args []string) (argv []string, refused string) {
	if !info.IsRegular {
		return nil, "is not a plain file"
	}
	if strings.HasSuffix(path, ".sh") {
		return append([]string{"bash", path}, args...), ""
	}
	if info.Mode&0o111 == 0 {
		return nil, "is not executable: give it an interpreter line (#!) and make it executable"
	}
	return append([]string{path}, args...), ""
}
