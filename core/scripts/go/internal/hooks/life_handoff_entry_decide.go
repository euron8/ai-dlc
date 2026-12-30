package hooks

import (
	"encoding/json"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// The handoff-entry check: what a finished Read says about where the lead is. It never refuses a Read.

// lifeIntent is a record of a protected file that was asked for whole, or that the lead reads in chunks.
type lifeIntent struct {
	Open   bool // the line that opens the record is there
	Chunk  bool // opened by the lead's own first chunk: it gives no hint
	Ranges []lifeIntentRange
}

type lifeIntentRange struct {
	lifeSpan
	Total int // the file's lines when the range was read
}

// lifeIntentRead reads a record. A range in front of the opening line is left from a record that was
// completed, and does not count.
func lifeIntentRead(data []byte) (r lifeIntent) {
	for _, l := range strings.Split(string(data), "\n") {
		switch {
		case strings.HasPrefix(l, lifeIntentHead):
			r.Open = true
		case !r.Open:
		case l == lifeIntentChunk:
			r.Chunk = true
		default:
			f := base.FieldsAwk(l)
			if len(f) != 3 {
				continue
			}
			from, ok1 := lifeCount(f[0])
			to, ok2 := lifeCount(f[1])
			total, ok3 := lifeCount(f[2])
			if ok1 && ok2 && ok3 && from <= to {
				r.Ranges = append(r.Ranges, lifeIntentRange{lifeSpan{from, to}, total})
			}
		}
	}
	return r
}

func lifeIntentLine(p lifeFilePart) []byte {
	return []byte(fmt.Sprintf("%d %d %d\n", p.Start, p.Start+p.Lines-1, p.Total))
}

// lifeIntentCover is what the record's ranges of a file of total lines cover: the first line that is missing,
// and whether none is. A last line that is empty may be missing.
func lifeIntentCover(r lifeIntent, total int) (spans []lifeSpan, next int, whole bool) {
	for _, g := range r.Ranges {
		if g.Total == total {
			spans = append(spans, g.lifeSpan)
		}
	}
	next = lifeOpenLine(spans, 1)
	return spans, next, next >= total
}

func lifeIntentHint(norm string, total int, spans []lifeSpan, next, limit int) string {
	read := "none"
	for i, s := range spans {
		if i == 0 {
			read = ""
		} else {
			read += ", "
		}
		read += fmt.Sprintf("%d-%d", s.From, s.To)
	}
	return fmt.Sprintf("AI/DLC: %s is %d lines; read so far %s. Your whole Read of it did not complete (refused for size, or "+
		"truncated); continue with Read offset=%d limit=%d until the end before relying on it.", lifeOneLine(norm), total, read, next, limit)
}

func lifeEntryBareText(path string) string {
	return "AI/DLC: this Read of " + lifeOneLine(path) + " carried no offset, so its result may be a short stub and not the file. " +
		"Read it again with offset=1 before relying on it."
}

// lifeEntryRead is one finished Read.
type lifeEntryRead struct {
	Path     string
	Bare     bool // it named neither an offset nor a limit
	Whole    bool // it asked for the file from its first line with no limit, and the response does not say that a part came
	Part     lifeFilePart
	PartOK   bool // the response gives the lines it delivered
	hasRange bool
}

// lifeEntryReadOf reads the call and its response. stubbed says whether a bare Read of the path may have been
// answered with a stub, which the response given here does not show; such a Read is not whole.
func lifeEntryReadOf(input, response json.RawMessage, stubbed func(path string) bool) (r lifeEntryRead, ok bool) {
	var in, out map[string]json.RawMessage
	if json.Unmarshal(input, &in) != nil || json.Unmarshal(in["file_path"], &r.Path) != nil || r.Path == "" {
		return r, false
	}
	given := func(key string) bool { v := string(in[key]); return v != "" && v != "null" }
	_, hasOff := in["offset"]
	_, hasLim := in["limit"]
	r.Bare, r.hasRange = !given("offset") && !given("limit"), hasOff || hasLim
	answered := json.Unmarshal(response, &out) == nil && out != nil
	if file := out["file"]; len(file) > 0 && string(file) != "null" {
		response = file
	}
	r.Part, r.PartOK = lifeFilePartOf(response)
	var off float64
	fromOne := !hasOff && !stubbed(r.Path) || hasOff && json.Unmarshal(in["offset"], &off) == nil && off == 1
	r.Whole = answered && !hasLim && fromOne && !(r.PartOK && r.Part.Start+r.Part.Lines < r.Part.Total)
	return r, true
}

var lifeEntryStepRe = regexp.MustCompile(`skills/ai-dlc(-update)?/steps/([A-Za-z0-9_.-]+)\.md$`)

// lifeEntryStep is the step a path names, "" for a file that is no step file.
func lifeEntryStep(path string) string {
	if m := lifeEntryStepRe.FindStringSubmatch(path); m != nil {
		return m[2]
	}
	return ""
}

// lifeEntryAside says whether a step is read from inside a gate or before any work, in any letter case: it
// never leaves a gate and is never the lead's position.
func lifeEntryAside(step string) bool {
	s := base.LowerASCII(step)
	return s == "gate-validation" || s == "route" || s == "handoff" || strings.HasPrefix(s, "_")
}

// lifeEntryNames says whether one of the spellings of a mark's step file is one of the steps'.
func lifeEntryNames(stepFiles []string, steps ...string) bool {
	for _, f := range stepFiles {
		for _, s := range steps {
			if s != "" && strings.HasSuffix("/"+f, "/steps/"+s+".md") {
				return true
			}
		}
	}
	return false
}

// lifeEntryMove is what the lead's Read of a step file does to the gate's record.
type lifeEntryMove struct {
	Step  string // the step to record for the session, "" for none
	Leave bool   // the open gate was left for the step that was read
}

// lifeEntryGate decides it. A read the recovery asked for is no entry: with a gate open it only binds the
// gate's step to the session. Only a whole read of another step by the gate's own session leaves the gate.
func lifeEntryGate(step, session string, forced, whole bool, open string, now record.CheckpointStepMark) lifeEntryMove {
	switch {
	case step == "" || session == "":
	case forced && open != "":
		return lifeEntryMove{Step: now.Step}
	case lifeEntryAside(step):
	case open == "":
		return lifeEntryMove{Step: step}
	case now.Step == "" || !whole || forced:
	case now.Step == step:
		return lifeEntryMove{Step: step}
	case now.Session == session:
		return lifeEntryMove{Leave: true}
	}
	return lifeEntryMove{}
}

// lifeEntryLeftText is the note for a gate that was closed; program is the command as it is run from the root.
func lifeEntryLeftText(program, nonce, step string) string {
	return "Gate `" + nonce + "` was closed: this session left it at its whole Read of `" + step + ".md` without closing it. If it " +
		"is unfinished, `" + program + " " + record.CheckpointPutVerb + " --nonce " + nonce + " <id> <verdict>` or `" +
		program + " " + record.CheckpointDoneVerb + " --nonce " + nonce + "` re-opens it."
}

// lifeEntryDeclares says whether a step file tells the lead to set the snapshot's step to itself.
func lifeEntryDeclares(text []byte, step string) bool {
	return strings.Contains(string(text), "set "+lifeEntryStepKey+" "+step+".md")
}

const lifeEntryStepKey = "current_step_file"

// lifeEntryPending is the step the lead entered last whose file declares itself.
func lifeEntryPending(step, session string) []byte { return []byte(step + "\t" + session + "\n") }

func lifeEntryPendingOf(data []byte) (step, session string) {
	line, _, _ := strings.Cut(string(data), "\n")
	step, session, _ = strings.Cut(line, "\t")
	return step, session
}

// lifeEntryPosition is the snapshot's step file as the log says it; there is false for a snapshot that is not
// there, and err one that could not be read.
func lifeEntryPosition(snapshot []byte, there bool, err error) string {
	if err != nil {
		return "<unreadable>"
	}
	r := record.SnapshotStepFile(record.SnapshotParse(snapshot))
	switch {
	case !there || r.Name == "" && len(r.Names) == 0:
		return "<none>"
	case r.Name == "":
		return strings.Join(r.Names, ",")
	}
	return r.Name
}

func lifeEntryMismatch(at, session, entered, position, next string) []byte {
	return []byte(at + "\t" + lifeOneLine(session) + "\tentered=" + entered + ".md\t" + lifeEntryStepKey + "=" + position + "\tnext_read=" + next + ".md\n")
}
