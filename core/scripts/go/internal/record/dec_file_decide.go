package record

import (
	"bytes"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// The times of a decision put on the timed route: the entry's time is decFileAhead after the filing, and the beat that
// waits for it sleeps as long.
const decFileAhead = 35 * time.Minute

const decFileDash = "\u2014"

var (
	decFileSprintRe = regexp.MustCompile(`^[Ss]?([1-9][0-9]{0,8})$`)
	decFileIDsRe    = regexp.MustCompile(`DP-([0-9]+)-([0-9]+)`)
	decFileLabelRe  = regexp.MustCompile(`\*\*[^*]+:\*\*`)
)

// decFiling is what the caller says of the decision to file.
type decFiling struct {
	Sprint     string // its digits
	Question   string // the decision, the options weighed and the reason
	Redo       bool   // its work is cheap to redo: no window by the clock
	Act        string // the act that cannot be undone
	Performer  string // of that act: lead or operator
	Reversible string // the command that undoes it
	Ships      string // the value that will reach a live system
}

// decFileParse reads the arguments. bad is the message for a command line that cannot be taken.
func decFileParse(args []string) (f decFiling, bad string) {
	if len(args) == 0 {
		return f, "it takes the sprint, S<N>, directly after it"
	}
	m := decFileSprintRe.FindStringSubmatch(args[0])
	if m == nil {
		return f, "it takes the sprint, S<N>, directly after it (got '" + args[0] + "')"
	}
	f.Sprint = m[1]
	into := map[string]*string{"--question": &f.Question, "--act": &f.Act, "--performer": &f.Performer,
		"--reversible": &f.Reversible, "--ships": &f.Ships}
	given := map[string]bool{}
	for i := 1; i < len(args); i++ {
		flag := args[i]
		p, valued := into[flag]
		switch {
		case !valued && flag != "--redo":
			return f, "unknown argument: " + flag
		case given[flag]:
			return f, flag + " is given twice"
		}
		given[flag] = true
		if !valued {
			f.Redo = true
			continue
		}
		if i++; i == len(args) {
			return f, flag + " needs a value"
		}
		if why := decFileText(args[i]); why != "" {
			return f, flag + " " + why
		}
		*p = args[i]
	}
	switch {
	case f.Question == "":
		return f, "--question needs the decision, the options weighed and a one-line reason"
	case (f.Act == "") != (f.Performer == ""):
		return f, "--act and --performer go together"
	case f.Performer != "" && f.Performer != "lead" && f.Performer != "operator":
		return f, "--performer is lead or operator"
	case f.Act != "" && f.Reversible != "":
		return f, "--act names an act that cannot be undone and --reversible the command that undoes it: give one"
	case strings.Contains(f.Act, "`"):
		return f, "--act holds a backquote, which decision pre-act never matches; write $(...) in its place"
	case f.Redo && (f.Act != "" || f.Ships != ""):
		return f, "--redo is for work that is cheap to redo, never for an act that cannot be undone or a value that ships"
	}
	return f, ""
}

// decFileText says why a value cannot stand as the rest of one line of an entry; "" when it can.
func decFileText(v string) string {
	switch {
	case !utf8.ValidString(v):
		return "is not UTF-8 text"
	case strings.ContainsFunc(v, func(r rune) bool {
		return r < 0x20 || r >= 0x7f && r < 0xa0 || r == 0x2028 || r == 0x2029
	}):
		return "holds a line end or another control character; an entry's field is one line"
	case strings.Contains(v, "\u00a0"):
		return "holds a no-break space, which can make the whole file unreadable to other readers; write a plain blank"
	case decFileLabelRe.MatchString(v):
		return "holds a field's label, `**<name>:**`, which other readers take for a field of the entry; write the name without the asterisks"
	case base.TrimSpaceC(v) == "":
		return "is empty"
	case v != base.TrimSpaceC(v):
		return "opens or ends with a blank"
	case v == "-":
		return "is a bare dash, which reads as nothing"
	}
	return ""
}

// decFileNext is the next free number of a sprint's decisions: one above the highest that any text names, in an entry or
// anywhere else, so no id is given twice. ok is false when a number is too large to count on from.
func decFileNext(sprint string, texts ...[]byte) (n int, ok bool) {
	for _, t := range texts {
		for _, m := range decFileIDsRe.FindAllSubmatch(t, -1) {
			if strings.TrimLeft(string(m[1]), "0") != sprint {
				continue
			}
			k, err := strconv.Atoi(string(m[2]))
			if err != nil || k >= 1<<30 {
				return 0, false
			}
			n = max(n, k)
		}
	}
	return n + 1, true
}

// decFileOwes is what an entry filed at a step has to say and does not; "" when nothing. Every decision filed at deploy
// validation is read as one that cannot be undone unless its entry carries the undo command.
func decFileOwes(f decFiling, step string) string {
	if strings.Contains(step, "deploy-validate") && f.Act == "" && f.Reversible == "" {
		return "a decision filed at " + step + " names the act that cannot be undone, --act '<command>' --performer lead|operator, or the command that undoes it, --reversible '<command>'"
	}
	return ""
}

// decFileEntry is the entry's text.
func decFileEntry(f decFiling, id, step string, now time.Time) string {
	lines := []string{
		"## S" + f.Sprint + " " + id + " lead - " + decISO(now.Unix()),
		decDecidedLine,
		decSourceLine + "; " + f.Question,
		decWindowOpen + id,
	}
	add := func(label, v string) {
		if v != "" {
			lines = append(lines, "**"+label+":** "+v)
		}
	}
	if !f.Redo {
		add("Filed at step", step)
		add("Proceeds at", decISO(now.Add(decFileAhead).Unix()))
	}
	add("Irreversible act", f.Act)
	add("Act performer", f.Performer)
	add("Reversible", f.Reversible)
	add("Ships value", f.Ships)
	return strings.Join(lines, "\n") + "\n"
}

// decFileAdd is a file's text with an entry at its end, a blank line before it. No byte that was there changes.
func decFileAdd(text []byte, entry string) []byte {
	gap := ""
	switch {
	case len(text) == 0 || bytes.HasSuffix(text, []byte("\n\n")):
	case bytes.HasSuffix(text, []byte("\n")):
		gap = "\n"
	default:
		gap = "\n\n"
	}
	return []byte(string(text) + gap + entry)
}

// decFileHeading is the heading line of the block the turn ends on.
func decFileHeading(f decFiling, id string, now time.Time) string {
	head := "DECISION PENDING " + decFileDash + " " + id + " " + decFileDash + " proceeding on (Recommended) "
	if f.Redo {
		return head + "unless you veto"
	}
	return head + "at " + now.Add(decFileAhead).UTC().Format("15:04") + "Z unless you answer"
}
