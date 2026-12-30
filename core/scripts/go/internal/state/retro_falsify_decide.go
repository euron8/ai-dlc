package state

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/checks"
)

// A deferral may carry one line that says how to test whether it still holds: after its Status line, the label
// Falsifier, a colon, and one command in backticks.

var (
	retroFalseRe  = regexp.MustCompile(`^[[:space:]]*(- )?(\*\*)?falsifier(:\*\*|\*\*:|:)`)
	retroNearRe   = regexp.MustCompile(`^` + base.SpaceEitherClass + `*(-` + base.SpaceEitherClass + `)?[*_]*falsifiers?[*_]*` + base.SpaceEitherClass + `*[*_]*:`)
	retroSpanRe   = regexp.MustCompile("^`[^`]+`$")
	retroStatusRe = regexp.MustCompile(`\*\*[Ss]tatus:\*\*`)
)

// retroFalseField reads one line: "ok" with the command, "bad" for the label with another value, "near" for a
// line shaped like the field that is not it, "" for any other line.
func retroFalseField(line string) (kind, command string) {
	low := base.LowerASCII(line)
	at := retroFalseRe.FindStringIndex(low)
	if at == nil {
		if retroNearRe.MatchString(base.FoldEither(line)) {
			return "near", ""
		}
		return "", ""
	}
	v := base.TrimSpaceC(line[at[1]:])
	switch {
	case strings.HasPrefix(v, "``") && len(v) > 4 && strings.HasSuffix(v, "``"):
		command = v[2 : len(v)-2]
		if len(command) > 1 && command[0] == ' ' && command[len(command)-1] == ' ' {
			command = command[1 : len(command)-1]
		}
		if strings.Contains(command, "``") {
			return "bad", ""
		}
	case retroSpanRe.MatchString(v):
		command = v[1 : len(v)-1]
	default:
		return "bad", ""
	}
	if base.TrimSpaceC(command) == "" {
		return "bad", ""
	}
	return "ok", command
}

// What becomes of one entry's field.
const (
	retroFalseRun     = "RUN"
	retroFalseNotRun  = "NOT-RUN"
	retroFalseClosed  = "SKIPPED-CLOSED"
	retroFalseBad     = "MALFORMED"
	retroFalseUnknown = "UNCLASSIFIED"
)

// retroFalsifier is one entry that carries a field, or a field outside every entry.
type retroFalsifier struct{ Kind, At, ID, Detail, Command string }

// retroFalseEntry is an entry of either file. Status is the line of its Status, 0 for none; Class is open,
// closed, or anything else for a status outside both.
type retroFalseEntry struct {
	First, Last, Status int
	Token, Class, ID    string
}

// retroFalsifiers finds the fields of a file. Each line belongs to the narrowest entry that holds it.
func retroFalsifiers(file, text string, entries []retroFalseEntry) []retroFalsifier {
	type field struct {
		line          int
		kind, command string
	}
	fields := make([][]field, len(entries))
	var out []retroFalsifier
	for i, l := range retroLines(text) {
		kind, command := retroFalseField(l)
		if kind == "" {
			continue
		}
		best := -1
		for j, e := range entries {
			if i+1 >= e.First && i+1 <= e.Last && (best < 0 || e.Last-e.First < entries[best].Last-entries[best].First) {
				best = j
			}
		}
		if best < 0 {
			out = append(out, retroFalsifier{Kind: retroFalseUnknown, At: fmt.Sprintf("%s:%d", file, i+1), ID: "(no entry)", Detail: "outside any entry"})
			continue
		}
		fields[best] = append(fields[best], field{i + 1, kind, command})
	}
	for j, fs := range fields {
		if len(fs) == 0 {
			continue
		}
		e, f := entries[j], fs[0]
		r := retroFalsifier{At: fmt.Sprintf("%s:%d", file, f.line), ID: e.ID, Command: f.command}
		switch {
		case len(fs) > 1:
			r.Kind, r.At, r.Command = retroFalseBad, fmt.Sprintf("%s:%d", file, fs[1].line), ""
			r.Detail = fmt.Sprintf("a second Falsifier line in one entry (the first is line %d)", f.line)
		case f.kind == "near":
			r.Kind, r.Detail = retroFalseBad, "a field-shaped line that is not Falsifier: followed by one backtick span"
		case f.kind == "bad":
			r.Kind, r.Detail = retroFalseBad, "the value is not one backtick span"
		case e.Status == 0:
			r.Kind, r.Detail = retroFalseUnknown, "the entry has no Status line"
		case f.line <= e.Status:
			r.Kind, r.Command = retroFalseBad, ""
			r.Detail = fmt.Sprintf("the Falsifier line is not after the entry Status line (line %d)", e.Status)
		case e.Class == "open":
			r.Kind, r.Detail = retroFalseRun, "status "+e.Token
		case e.Class == "closed":
			r.Kind, r.Detail = retroFalseClosed, "status "+e.Token
		default:
			r.Kind, r.Detail = retroFalseUnknown, "status "+e.Token+" is outside the open and closed sets"
		}
		out = append(out, r)
	}
	return out
}

// retroFalseBacklog is the items of the backlog as entries.
func retroFalseBacklog(items []RetroLabelEntry, lines int) []retroFalseEntry {
	var out []retroFalseEntry
	for i, it := range items {
		e := retroFalseEntry{First: it.Heading, Last: lines, Status: it.Status, Token: it.Token, ID: it.ID}
		if i+1 < len(items) {
			e.Last = items[i+1].Heading - 1
		}
		switch it.Token {
		case "OPEN", "IN-SPRINT", "PARTIAL", "DEFERRED":
			e.Class = "open"
		case "CLOSED":
			e.Class = "closed"
		}
		out = append(out, e)
	}
	return out
}

// retroFalsePending is the entries of the escalation file. An entry that is one bold line carries its Status on
// that line; of any other, the first Status line that is in no narrower entry is its own.
func retroFalsePending(rows []checks.EscRow, text string) []retroFalseEntry {
	out := make([]retroFalseEntry, len(rows))
	for i, r := range rows {
		out[i] = retroFalseEntry{First: r.First, Last: r.Last, Token: r.Status, Class: r.Class,
			ID: strings.TrimLeft(strings.TrimLeft(r.Header, "#"), " ")}
		if r.Inline {
			out[i].Status = r.First
		}
	}
	for i, l := range retroLines(text) {
		if !retroStatusRe.MatchString(l) {
			continue
		}
		best := -1
		for j, r := range rows {
			if i+1 >= r.First && i+1 <= r.Last && (best < 0 || r.Last-r.First < rows[best].Last-rows[best].First) {
				best = j
			}
		}
		if best >= 0 && out[best].Status == 0 {
			out[best].Status = i + 1
		}
	}
	return out
}

// retroFalseCount is how many entries the rows are: an inline id counts once, however many lines it is written on.
func retroFalseCount(rows []checks.EscRow) int {
	n, seen := 0, map[string]bool{}
	for _, r := range rows {
		if !r.Inline || !seen[r.Header] {
			n++
		}
		if r.Inline {
			seen[r.Header] = true
		}
	}
	return n
}

const (
	retroFalseLines = 40
	retroFalseWidth = 200
)

// retroFalseBody is a command's output as the report shows it: capped, and never empty.
func retroFalseBody(output []byte) string {
	lines := retroLines(strings.TrimRight(string(output), "\n"))
	if len(lines) == 0 {
		return "(no output)"
	}
	more := len(lines) - retroFalseLines
	if more > 0 {
		lines = lines[:retroFalseLines]
	}
	for i, l := range lines {
		if cut := retroCut(l, retroFalseWidth); cut != l {
			lines[i] = cut + " [truncated]"
		}
	}
	body := strings.Join(lines, "\n")
	if more > 0 {
		body += fmt.Sprintf("\n[truncated: %d more line(s)]", more)
	}
	return body
}

// retroFalseFence is a run of backticks longer than any in the text.
func retroFalseFence(text string) string {
	longest, run := 3, 0
	for i := 0; i < len(text); i++ {
		if text[i] != '`' {
			run = 0
		} else if run++; run > longest {
			longest = run
		}
	}
	return strings.Repeat("`", longest+1)
}

func retroFalseSpan(command string) string {
	if strings.Contains(command, "`") {
		return "`` " + command + " ``"
	}
	return "`" + command + "`"
}

// retroFalseSection is one entry's part of the report. exit and body are those of a command that ran.
func retroFalseSection(f retroFalsifier, exit int, body string) string {
	if f.Kind == retroFalseRun {
		fence := retroFalseFence(body)
		return fmt.Sprintf("\n## FALSIFIER %s (%s)\n\n- command: %s\n- exit: %d\n- output:\n\n%stext\n%s\n%s\n",
			f.ID, f.At, retroFalseSpan(f.Command), exit, fence, body, fence)
	}
	s := fmt.Sprintf("\n## %s %s (%s)\n\n- %s\n", f.Kind, f.ID, f.At, f.Detail)
	if f.Command != "" {
		s += "- command: " + retroFalseSpan(f.Command) + "\n"
	}
	return s
}
