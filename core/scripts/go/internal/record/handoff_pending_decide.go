package record

import (
	"encoding/json"
	"strings"
	"time"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// The key that armed a pending handoff.
const (
	HandoffKeyEntryMarker = "entry-marker"
	HandoffKeySnapshot    = "snapshot-section"
	HandoffKeyLogRequest  = "log-request"
)

// HandoffStamp is the completion stamp: when the handoff was found complete, by which session, and every
// record line the snapshot carried then.
type HandoffStamp struct {
	CompletedAt string
	Session     string
	Records     []string
}

var (
	handoffStampAtRE = regexp.MustCompile(`^completed_at: ([0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z)$`)
	handoffTimeRE    = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$`)
)

const handoffStampSession = "session: "

// HandoffStampParse reads a stamp's bytes. ok is false for a stamp whose first line is not
// `completed_at: <UTC time>`: an empty one from an older release, or one that is damaged.
func HandoffStampParse(data []byte) (s HandoffStamp, ok bool) {
	lines := splitLines(data)
	if len(lines) == 0 {
		return HandoffStamp{}, false
	}
	m := handoffStampAtRE.FindStringSubmatch(lines[0])
	if m == nil {
		return HandoffStamp{}, false
	}
	s.CompletedAt = m[1]
	if len(lines) > 1 && strings.HasPrefix(lines[1], handoffStampSession) {
		s.Session = strings.TrimPrefix(lines[1], handoffStampSession)
	}
	if len(lines) > 2 {
		s.Records = lines[2:]
	}
	return s, true
}

// HandoffStampCompose is the stamp's text: the two lines, then the record lines verbatim.
func HandoffStampCompose(completedAt, session string, records []string) []byte {
	var b strings.Builder
	b.WriteString("completed_at: " + completedAt + "\n" + handoffStampSession + session + "\n")
	for _, r := range records {
		b.WriteString(r + "\n")
	}
	return []byte(b.String())
}

// handoffRouting is the part of the pause-routing declaration the pending question reads.
type handoffRouting struct {
	Intent  string `json:"handoff_intent_pattern"`
	Mention string `json:"handoff_mention_exclusion_pattern"`
}

// handoffPatterns compiles the two patterns of the declaration. The intent pattern, whose match holds a
// handoff pending, is read with the spaces and letters of either locale. The mention pattern, whose match
// releases, is read so that a request holds in either reading. ok is false when the declaration is not JSON,
// either pattern is empty or either does not compile.
func handoffPatterns(schema []byte) (intent, mention *regexp.Regexp, ok bool) {
	var r handoffRouting
	if json.Unmarshal(schema, &r) != nil || r.Intent == "" || r.Mention == "" {
		return nil, nil, false
	}
	intent, err1 := regexp.Compile("(?i)" + strings.ReplaceAll(r.Intent, "[[:space:]]", base.SpaceEitherClass))
	mention, err2 := handoffMention(r.Mention)
	if err1 != nil || err2 != nil {
		return nil, nil, false
	}
	return intent, mention, true
}

// handoffNothing matches no text.
var handoffNothing = regexp.MustCompile(`[^\x00-\x{10FFFF}]`)

func handoffMention(expr string) (*regexp.Regexp, error) {
	if _, err := regexp.Compile(expr); err != nil {
		return nil, err
	}
	folded, err := base.FoldASCII(expr)
	if err != nil {
		return handoffNothing, nil
	}
	return regexp.Compile(folded)
}

var (
	handoffPauseHeadRE = regexp.MustCompile(`^##[[:space:]].*--[[:space:]]USER_PAUSE[[:space:]]*$`)
	handoffAnyHeadRE   = regexp.MustCompile(`^##[[:space:]]`)
	handoffSessionRE   = regexp.MustCompile(`^-[[:space:]]+Session:[[:space:]]`)
	handoffProseRE     = regexp.MustCompile(`^-[[:space:]]+(Prompt|Answer)[[:space:]]*\(first[[:space:]]+120[[:space:]]+chars\)[[:space:]]*:`)
	handoffProseCutRE  = regexp.MustCompile(`^[^:]*:[[:space:]]*`)
)

// HandoffLogPauseProse returns, from the flow log's bytes, what the operator wrote in every USER_PAUSE row of
// one session: the value of each row's prompt or answer field, one string per field, in file order. EVERY
// row of the session is read, not the newest. With since set, a row whose own time is a UTC time below it is
// left out; a row whose time does not parse stays in.
func HandoffLogPauseProse(log []byte, session, since string) []string {
	if session == "" {
		return nil // no session is no one's rows, never everyone's
	}
	var out, buf []string
	inb, mine, live := false, false, false
	flush := func() {
		if inb && mine {
			out = append(out, buf...)
		}
	}
	for _, l := range splitLines(log) {
		if handoffPauseHeadRE.MatchString(l) {
			flush()
			inb, mine, buf = true, false, nil
			t := ""
			if f := strings.FieldsFunc(l, func(r rune) bool { return r == ' ' || r == '\t' }); len(f) > 1 {
				t = f[1]
			}
			live = since == "" || !handoffTimeRE.MatchString(t) || t >= since
			continue
		}
		if handoffAnyHeadRE.MatchString(l) {
			flush()
			inb = false
		}
		if !inb {
			continue
		}
		if live && handoffSessionRE.MatchString(l) && strings.Contains(l, session) {
			mine = true
		}
		if handoffProseRE.MatchString(l) {
			buf = append(buf, handoffProseCutRE.ReplaceAllString(l, ""))
		}
	}
	flush()
	return out
}

// handoffRequestRow: one field's text asks for a handoff when IT matches the intent pattern and IT does not
// match the exclusion. Judged per row, never over the session's rows joined.
func handoffRequestRow(row string, intent, mention *regexp.Regexp) bool {
	return row != "" && intent.MatchString(row) && !mention.MatchString(row)
}

// handoffFacts is everything the pending question is decided from. A file that could not be read is given as
// absent: an input that cannot be read never arms a key.
type handoffFacts struct {
	Paused       bool
	Entered      bool
	Snapshot     []byte // nil when the snapshot is absent or cannot be read
	SnapshotRead bool
	SnapshotTime time.Time
	StampThere   bool // a regular file is at the stamp's path
	Stamp        HandoffStamp
	StampOK      bool // the stamp was read and parses
	StampTime    time.Time
	Session      string
	Log          []byte
	LogRead      bool
	Schema       []byte
	SchemaRead   bool
}

// handoffPendingDecide answers whether a handoff is pending and which key armed it. The pause flag is needed
// and never enough. Key 1 is the entry marker. Key 2 is a record line in the snapshot that the stamp does
// not carry; with no stamp that parses, any record line arms it unless the stamp's file is newer than or as
// old as the snapshot. Key 3 is a request among this session's rows of the flow log that the stamp, when it
// names this session, does not date as answered.
func handoffPendingDecide(f handoffFacts) (pending bool, key string) {
	if !f.Paused {
		return false, ""
	}
	if f.Entered {
		return true, HandoffKeyEntryMarker
	}
	if f.SnapshotRead {
		records := HandoffRecordLines(f.Snapshot)
		if f.StampOK {
			done := make(map[string]bool, len(f.Stamp.Records))
			for _, r := range f.Stamp.Records {
				done[r] = true
			}
			for _, r := range records {
				if !done[r] {
					return true, HandoffKeySnapshot
				}
			}
		} else if len(records) > 0 && (!f.StampThere || f.SnapshotTime.After(f.StampTime)) {
			return true, HandoffKeySnapshot
		}
	}
	if f.Session == "" || !f.LogRead || !f.SchemaRead {
		return false, ""
	}
	intent, mention, ok := handoffPatterns(f.Schema)
	if !ok {
		return false, ""
	}
	since := ""
	if f.StampOK && f.Stamp.Session == f.Session {
		since = f.Stamp.CompletedAt
	}
	for _, row := range HandoffLogPauseProse(f.Log, f.Session, since) {
		if handoffRequestRow(row, intent, mention) {
			return true, HandoffKeyLogRequest
		}
	}
	return false, ""
}
