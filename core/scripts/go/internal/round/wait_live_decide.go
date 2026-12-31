package round

import (
	"bytes"
	"math"
	"strconv"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// What a teammate's transcript says about the teammate: working, quiet, not answered by the model, failed or
// finished. Every rule and every threshold of those readings is in this file. The lines are read as raw bytes,
// not through a JSON parse: a line cut off in the middle of a write still counts for what it already says.
//
// A TURN is an assistant or user line. A SEND is the small api-request line the harness adds for every request
// it makes, answered or not; the api-request-blob and api-request-shape lines are neither. The file's own
// write time is used only when no turn carries a stamp, because sends and attachments keep it fresh.

const (
	waitLiveStallGap      = 120  // seconds between two sends from which the gap counts as slow
	waitLiveStallGaps     = 5    // slow gaps in a row, at the end of an open run, that make a transcript stalled
	waitLiveOpenRequest   = 1200 // seconds the newest send may stay open before its agent is called failed
	waitLiveHungTool      = 1200 // seconds a review seat's last tool use may go without a result
	waitLiveIdleBeats     = 2    // idle seconds are this many beats
	waitLiveScanEvery     = 60   // seconds between two scans inside one beat, unless the poll is slower
	waitLiveSummaryLength = 120  // bytes of the harness's summary that a report keeps
)

// waitLiveBounds is the thresholds one reading is judged with, in seconds, StallGaps being a count. Start from
// waitLiveDefaults: a zero bound is a real bound and is reached at once.
type waitLiveBounds struct {
	Beat        int64 // younger than this, the joined agent's newest turn is live
	Idle        int64 // at this age a silence is reported
	OpenRequest int64
	HungTool    int64
	StallGap    int64
	StallGaps   int
}

// waitLiveDefaults is the bounds for a beat of that many seconds.
func waitLiveDefaults(beat int64) waitLiveBounds {
	return waitLiveBounds{Beat: beat, Idle: beat * waitLiveIdleBeats, OpenRequest: waitLiveOpenRequest,
		HungTool: waitLiveHungTool, StallGap: waitLiveStallGap, StallGaps: waitLiveStallGaps}
}

// waitLiveBoundOr is a bound as a setting spells it: ASCII digits only, and def for anything else. A number too
// large to hold is a bound that is never reached.
func waitLiveBoundOr(setting string, def int64) int64 {
	if !waitDigits(setting) {
		return def
	}
	n, err := strconv.ParseInt(setting, 10, 64)
	if err != nil {
		return math.MaxInt64
	}
	return n
}

// waitLiveScanDue says whether a scan made at last is too old to be used at now, with that many seconds
// between two polls.
func waitLiveScanDue(last, now, poll int64) bool {
	every := int64(waitLiveScanEvery)
	if poll > every {
		every = poll
	}
	return now-last >= every
}

// waitLiveText is what one transcript's lines say. A stamp is "" when there is none.
type waitLiveText struct {
	Turn string // the newest turn's stamp, by the largest stamp and not by place, 2006-01-02T15:04:05
	Open string // the newest send of the open run, same form; "" when that send has no stamp
	Runs int    // sends since the last turn
	Slow int    // slow gaps in a row that end the open run

	Newest   string // the largest stamp anywhere in the file, as written
	LastSend string // the stamp of the newest stamped send with no turn after it, as written

	SeatTurn string // the last stamped turn by place
	SeatOpen bool   // that turn is an assistant line that uses a tool
	SeatTool string // the tool's name; "tool" when the line gives none
}

var (
	waitLiveSendHead   = []byte(`{"type":"api-request"`)
	waitLiveAPIHead    = []byte(`{"type":"api-request`)
	waitLiveQueueHead  = []byte(`{"type":"queue-operation"`)
	waitLiveUserTurn   = []byte(`"type":"user","message":{"role":"user"`)
	waitLiveAssistant  = []byte(`"type":"assistant"`)
	waitLiveUser       = []byte(`"type":"user"`)
	waitLiveToolUse    = []byte(`"type":"tool_use"`)
	waitLiveStampKey   = []byte(`"timestamp":"`)
	waitLiveNameKey    = []byte(`"name":"`)
	waitLiveTaskOpen   = []byte(`<task-id>`)
	waitLiveStatusOpen = []byte(`<status>`)
)

// waitLiveEachLine calls f with every line of a transcript, each up to its first NUL: what stands behind one is not
// read, and what stands before it counts as a line cut off there does.
func waitLiveEachLine(data []byte, f func(line []byte)) {
	record.TranscriptEachLine(data, func(_ int, line []byte) {
		f(waitLiveCut(line))
	})
}

// waitLiveCut is a line up to its first NUL.
func waitLiveCut(line []byte) []byte {
	if i := bytes.IndexByte(line, 0); i >= 0 {
		line = line[:i]
	}
	return line
}

// waitLiveFirst is a transcript's first line, the brief its agent was sent, as every other line is read.
func waitLiveFirst(data []byte) string {
	if i := bytes.IndexByte(data, '\n'); i >= 0 {
		data = data[:i]
	}
	return string(waitLiveCut(data))
}

// waitLiveRead reads one transcript's bytes in one pass. gap is the slow-gap bound in seconds.
func waitLiveRead(data []byte, gap int64) waitLiveText {
	x := waitLiveText{SeatTool: "tool"}
	waitLiveEachLine(data, func(line []byte) {
		first, stamped := "", false
		for i, v := range waitLiveValues(line) {
			if i == 0 {
				first, stamped = v, true
			}
			if v > x.Newest {
				x.Newest = v
			}
		}
		stamp := waitLiveStamp(line)
		send, api := bytes.HasPrefix(line, waitLiveSendHead), bytes.HasPrefix(line, waitLiveAPIHead)
		assistant := bytes.Contains(line, waitLiveAssistant)
		turn := !send && (assistant || bytes.Contains(line, waitLiveUser))
		if send {
			if stamp != "" && x.Open != "" && waitLiveSeconds(stamp)-waitLiveSeconds(x.Open) >= gap {
				x.Slow++
			} else {
				x.Slow = 0
			}
			x.Open = stamp
			x.Runs++
			if stamped {
				x.LastSend = first
			}
		}
		if turn && !api {
			x.Open, x.Runs, x.Slow, x.LastSend = "", 0, 0, ""
			if stamp > x.Turn {
				x.Turn = stamp
			}
		}
		if turn && stamp != "" {
			// A blob line that copies a turn is one here, and a tool use inside the copy is as open as any other.
			x.SeatTurn, x.SeatOpen, x.SeatTool = stamp, false, "tool"
			if at := bytes.Index(line, waitLiveToolUse); at >= 0 && assistant {
				x.SeatOpen = true
				if name := waitLiveValue(line[at:], waitLiveNameKey); name != "" {
					x.SeatTool = name
				}
			}
		}
	})
	return x
}

// waitLiveValues is the text after each "timestamp" key of a line, up to its closing quote; "" for one with no
// closing quote.
func waitLiveValues(line []byte) []string {
	var out []string
	for {
		i := bytes.Index(line, waitLiveStampKey)
		if i < 0 {
			return out
		}
		line = line[i+len(waitLiveStampKey):]
		part := line
		if next := bytes.Index(line, waitLiveStampKey); next >= 0 {
			part = line[:next]
		}
		v := ""
		if q := bytes.IndexByte(part, '"'); q >= 0 {
			v = string(part[:q])
		}
		out = append(out, v)
	}
}

// waitLiveValue is the text after the first key, up to its closing quote; "" when there is none.
func waitLiveValue(line, key []byte) string {
	i := bytes.Index(line, key)
	if i < 0 {
		return ""
	}
	rest := line[i+len(key):]
	q := bytes.IndexByte(rest, '"')
	if q < 0 {
		return ""
	}
	return string(rest[:q])
}

// waitLiveStamp is the first timestamp of a line that opens as 2006-01-02T15:04:05 does, those 19 bytes.
func waitLiveStamp(line []byte) string {
	const form = "0000-00-00T00:00:00"
	for {
		i := bytes.Index(line, waitLiveStampKey)
		if i < 0 {
			return ""
		}
		line = line[i+len(waitLiveStampKey):]
		if len(line) < len(form) {
			return ""
		}
		if waitLiveStampForm(string(line[:len(form)])) {
			return string(line[:len(form)])
		}
	}
}

// waitLiveStampForm says whether s is 2006-01-02T15:04:05 by its places: digits and separators, any numbers.
func waitLiveStampForm(s string) bool {
	const form = "0000-00-00T00:00:00"
	if len(s) != len(form) {
		return false
	}
	for k := 0; k < len(form); k++ {
		if digit := form[k] == '0'; digit && (s[k] < '0' || s[k] > '9') || !digit && s[k] != form[k] {
			return false
		}
	}
	return true
}

// waitLiveInstant is the instant of a 19-byte stamp. A day its month does not have, 00 to 31, is counted on into
// the month beside it, and second 60 into the next minute: a request sent then is as open as any other. ok is false
// for any other number out of its range.
func waitLiveInstant(stamp string) (at int64, ok bool) {
	if at, ok = waitEpoch(stamp + "Z"); ok {
		return at, true
	}
	if !waitLiveStampForm(stamp) || stamp[5:7] < "01" || stamp[5:7] > "12" || stamp[8:10] > "31" ||
		stamp[11:13] > "23" || stamp[14:16] > "59" || stamp[17:] > "60" {
		return 0, false
	}
	return waitLiveSeconds(stamp) - waitLiveSeconds("1970-01-01T00:00:00"), true
}

// waitLiveSeconds counts seconds to a 19-byte stamp of digits. It is used for the gap between two stamps only,
// and takes a day that is not in the calendar without refusing it.
func waitLiveSeconds(s string) int64 {
	n := func(from, to int) int64 {
		var v int64
		for _, c := range []byte(s[from:to]) {
			v = v*10 + int64(c-'0')
		}
		return v
	}
	// the year starts in March, so that a leap day is its last
	y, m := n(0, 4), n(5, 7)
	if m < 3 {
		y, m = y-1, m+12
	}
	days := 365*y + y/4 - y/100 + y/400 + (153*(m-3)+2)/5 + n(8, 10)
	return days*86400 + n(11, 13)*3600 + n(14, 16)*60 + n(17, 19)
}

// waitLiveStalled says whether the model is not answering this transcript's agent: the open run ends in enough
// slow gaps.
func waitLiveStalled(x waitLiveText, b waitLiveBounds) bool { return x.Slow >= b.StallGaps }

// waitLiveAt is the instant of a 19-byte stamp, else mtime; 0 when neither gives one after 1970.
func waitLiveAt(stamp string, mtime int64) int64 {
	at := mtime
	if e, ok := waitLiveInstant(stamp); ok {
		at = e
	}
	if at < 0 {
		return 0
	}
	return at
}

// waitLiveAge is the seconds from at to now, 0 for an instant ahead of now.
func waitLiveAge(now, at int64) int64 {
	if at > now {
		return 0
	}
	return now - at
}

// waitLiveIDOK: an agent id is ASCII letters, digits, underscores and hyphens, and not empty.
func waitLiveIDOK(id string) bool {
	for i := 0; i < len(id); i++ {
		c := id[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			return false
		}
	}
	return id != ""
}

// The two words of a harness notice that end an agent.
const (
	waitLiveStatusFailed    = "failed"
	waitLiveStatusCompleted = "completed"
)

// waitLiveNotice is the last notice the harness wrote about one agent into the lead's transcript.
type waitLiveNotice struct {
	Status  string // "" when there is no notice, or it gives no status
	At      string // its stamp, as written
	Summary string
}

// waitLiveNotices reads the last notice of each id from the lead's transcript.
func waitLiveNotices(lead []byte, ids []string) map[string]waitLiveNotice {
	out := map[string]waitLiveNotice{}
	waitLiveEachLine(lead, func(line []byte) {
		if bytes.HasPrefix(line, waitLiveAPIHead) || !bytes.Contains(line, waitLiveTaskOpen) ||
			!bytes.HasPrefix(line, waitLiveQueueHead) && !bytes.Contains(line, waitLiveUserTurn) {
			return
		}
		for _, id := range ids {
			at := bytes.Index(line, []byte("<task-id>"+id+"</task-id>"))
			if at < 0 {
				continue
			}
			seg := line[at:]
			if end := bytes.Index(seg, []byte("</task-notification>")); end >= 0 {
				seg = seg[:end]
			}
			out[id] = waitLiveNotice{Status: waitLiveStatus(seg), At: waitLiveValue(line, waitLiveStampKey),
				Summary: waitLiveSummary(seg)}
		}
	})
	return out
}

// waitLiveStatus is the first status element that holds only a to z and underscores; "" when there is none.
func waitLiveStatus(seg []byte) string {
	for {
		i := bytes.Index(seg, waitLiveStatusOpen)
		if i < 0 {
			return ""
		}
		seg = seg[i+len(waitLiveStatusOpen):]
		n := 0
		for n < len(seg) && (seg[n] >= 'a' && seg[n] <= 'z' || seg[n] == '_') {
			n++
		}
		if bytes.HasPrefix(seg[n:], []byte("</status>")) {
			return string(seg[:n])
		}
	}
}

// waitLiveSummary is the notice's summary on one line, cut to waitLiveSummaryLength bytes.
func waitLiveSummary(seg []byte) string {
	const open = "<summary>"
	i := bytes.Index(seg, []byte(open))
	if i < 0 {
		return ""
	}
	s := seg[i+len(open):]
	if end := bytes.Index(s, []byte("</summary>")); end >= 0 {
		s = s[:end]
	}
	s = bytes.ReplaceAll(s, []byte(`\"`), []byte(`"`))
	s = bytes.ReplaceAll(s, []byte(`\n`), []byte(" "))
	s = bytes.ReplaceAll(s, []byte("\t"), []byte(" "))
	if len(s) > waitLiveSummaryLength {
		s = s[:waitLiveSummaryLength]
	}
	return string(s)
}

// waitLiveNoticeNewest says whether nothing in the agent's transcript is newer than the notice: an agent that
// was resumed after it is neither failed nor finished. newest is waitLiveText.Newest.
func waitLiveNoticeNewest(newest, at string) bool {
	if _, last, found := waitCutLast(newest, " "); found {
		newest = last
	}
	return newest <= at
}

// waitLiveOpenFor is how long the newest send has had no turn after it. ok is false when no send is open, or
// its stamp is no instant.
func waitLiveOpenFor(lastSend string, now int64) (seconds int64, ok bool) {
	if i := waitIndex(lastSend, " "); i >= 0 {
		lastSend = lastSend[:i]
	}
	if len(lastSend) > len("2006-01-02T15:04:05") {
		lastSend = lastSend[:len("2006-01-02T15:04:05")]
	}
	at, ok := waitLiveInstant(lastSend)
	if !ok {
		return 0, false
	}
	return waitLiveAge(now, at), true
}

// What the evidence says one agent's end is.
const (
	waitLiveEndNone      = ""          // no evidence that it ended
	waitLiveEndFailed    = "failed"    // the harness said so, or its request has been open past the bound
	waitLiveEndCompleted = "completed" // the harness said so. Whether that is reported: waitLiveFinished
	// waitLiveEndUnplaced: the harness said failed or completed and gave no time, and waitLiveNoticeNewest does
	// not take it for the newest thing said. It is reported as neither, extends no wait, and its turns are still told.
	waitLiveEndUnplaced = "unplaced"
	// waitLiveEndUnread: its transcript or the lead's cannot be read. It is reported as nothing, and never as live.
	waitLiveEndUnread = "unread"
)

// waitLiveAgent is everything read about one dispatched agent.
type waitLiveAgent struct {
	ID          string
	Path        string // its transcript
	Description string // from its meta file; "" when that gives none
	HasFile     bool   // the transcript is there; without it Text and Mtime are empty
	Text        waitLiveText
	Mtime       int64
	Notice      waitLiveNotice

	End          string // one of the waitLiveEnd names
	NoticeFailed bool   // failed: the harness's notice says so
	OpenPast     bool   // failed: the newest send has been open for OpenFor seconds, past the bound
	OpenFor      int64
}

// waitLiveJudge fills in how the agent ended. An open request past the bound is a failure even beside a notice
// of completion.
func waitLiveJudge(a waitLiveAgent, now int64, b waitLiveBounds) waitLiveAgent {
	a.End, a.NoticeFailed, a.OpenPast, a.OpenFor = waitLiveEndNone, false, false, 0
	if open, ok := waitLiveOpenFor(a.Text.LastSend, now); ok && open >= b.OpenRequest {
		a.OpenPast, a.OpenFor = true, open
	}
	completed, unplaced := false, false
	if a.Notice.Status == waitLiveStatusFailed || a.Notice.Status == waitLiveStatusCompleted {
		// a notice with no time is placed by its summary, which opens with a letter and so stands after every stamp
		at := a.Notice.At
		if at == "" {
			at = a.Notice.Summary
		}
		switch {
		case !waitLiveNoticeNewest(a.Text.Newest, at) || at == "" && a.Notice.Status == waitLiveStatusCompleted:
			unplaced = a.Notice.At == ""
		case a.Notice.Status == waitLiveStatusFailed:
			a.NoticeFailed = true
		default:
			completed = true
		}
	}
	switch {
	case a.OpenPast || a.NoticeFailed:
		a.End = waitLiveEndFailed
	case unplaced:
		a.End = waitLiveEndUnplaced
	case completed:
		a.End = waitLiveEndCompleted
	}
	return a
}

// waitLiveSiblingRunning says whether a completed agent may not be reported finished because the join is not
// all ended: joined is every agent of the join, empty when a dispatch id gave no agent, and each must have
// failed or completed.
func waitLiveSiblingRunning(agents []waitLiveAgent, joined []string) bool {
	for _, id := range joined {
		ended := false
		for _, a := range agents {
			if a.ID == id && (a.End == waitLiveEndFailed || a.End == waitLiveEndCompleted) {
				ended = true
			}
		}
		if !ended {
			return true
		}
	}
	return len(joined) == 0
}

// waitLiveFinished says whether an agent finished without closing its record. repairLine: the record already
// has a line that opens as a serial repair's marker, sound or not. siblingRunning: waitLiveSiblingRunning, or
// true in a wait that is not for a serial repair record.
func waitLiveFinished(a waitLiveAgent, repairLine, siblingRunning bool) bool {
	return a.End == waitLiveEndCompleted && !repairLine && !siblingRunning
}

// waitLiveRepairLine says whether any line of a record opens as a serial repair's marker.
func waitLiveRepairLine(data []byte) bool {
	return bytes.HasPrefix(data, []byte(WaitRepairToken)) || bytes.Contains(data, []byte("\n"+WaitRepairToken))
}

// waitLiveHushed is the agents the session-wide reading does not call stalled, because they failed or cannot
// be read.
func waitLiveHushed(agents []waitLiveAgent) []string {
	var out []string
	for _, a := range agents {
		if a.End == waitLiveEndFailed || a.End == waitLiveEndUnread {
			out = append(out, a.ID)
		}
	}
	return out
}

// The answers of the reading that decides what a spent wait tells its caller. Only waitLiveLive is evidence for
// more waiting.
const (
	waitLiveNone    = "none"    // no single joined agent, no transcript, or an agent that failed: nothing to say
	waitLiveLive    = "live"    // it took a turn inside the last beat
	waitLiveRecent  = "recent"  // no turn inside the beat, but it may still be writing
	waitLiveStopped = "stopped" // silent past the idle bound, or finished
	waitLiveWedged  = "stalled" // the model is not answering it
)

// waitLiveDispatch is that reading of the one joined agent.
type waitLiveDispatch struct {
	Class   string // one of the five names above; with waitLiveNone nothing else is set
	Agent   string
	Path    string // its transcript
	Turn    int64  // the instant of its newest turn. A send never moves it
	Age     int64  // seconds since that turn
	HasSent bool   // recent only because a request sent Sent seconds ago is still open
	Sent    int64
	// Unplaced: a notice with no time says that it ended (waitLiveEndUnplaced). The class is then never waitLiveLive.
	Unplaced bool
}

// waitLiveDispatchOf classes one judged agent. finished is waitLiveFinished without regard to the record's
// marker line.
func waitLiveDispatchOf(a waitLiveAgent, finished bool, now int64, b waitLiveBounds) waitLiveDispatch {
	none := waitLiveDispatch{Class: waitLiveNone}
	if !a.HasFile || a.End == waitLiveEndFailed || a.End == waitLiveEndUnread {
		return none
	}
	turn := waitLiveAt(a.Text.Turn, a.Mtime)
	if turn <= 0 {
		return none
	}
	d := waitLiveDispatch{Agent: a.ID, Path: a.Path, Turn: turn, Age: waitLiveAge(now, turn), Unplaced: a.End == waitLiveEndUnplaced}
	switch {
	case finished:
		d.Class = waitLiveStopped
	case waitLiveStalled(a.Text, b):
		d.Class = waitLiveWedged
	case d.Age < b.Beat && !d.Unplaced:
		d.Class = waitLiveLive
	case d.Age < b.Idle:
		d.Class = waitLiveRecent
	default:
		d.Class = waitLiveStopped
		if at, ok := waitLiveInstant(a.Text.Open); ok && waitLiveAge(now, at) < b.Idle {
			d.Class, d.HasSent, d.Sent = waitLiveRecent, true, waitLiveAge(now, at)
		}
	}
	return d
}

// waitLiveAdvanced says whether the joined agent took a turn after the instant since: live, and its newest turn
// strictly later. A wait goes on in the same call only on this.
func waitLiveAdvanced(d waitLiveDispatch, since int64) bool {
	return d.Class == waitLiveLive && d.Turn > since
}

// waitLiveStall is one transcript whose agent the model is not answering.
type waitLiveStall struct {
	File string // the transcript's file name
	Runs int    // sends with no reply
	Slow int    // slow gaps that end the run
}

// waitLiveSession is the reading over a session's transcripts. Known false is no signal, which is neither a
// live teammate nor an idle one: the other fields then say nothing.
type waitLiveSession struct {
	Known   bool
	Quiet   int64 // seconds since the newest turn of any transcript read
	Stalled []waitLiveStall
	Unread  []waitUnread // the transcripts that cannot be read: one of them may hold a newer turn
}

// waitLiveIdle says whether the silence is long enough to be reported.
func waitLiveIdle(s waitLiveSession, b waitLiveBounds) bool {
	return s.Known && s.Quiet >= b.Idle && len(s.Unread) == 0
}

// waitLiveFile is one transcript as the session-wide readings take it.
type waitLiveFile struct {
	Name  string // file name
	First string // its first line, where a dispatch's brief stands
	Text  waitLiveText
	Mtime int64
}

// waitLiveFileAgent is the agent id in a transcript's file name; "" when it is no agent's.
func waitLiveFileAgent(name string) string {
	const head, tail = "agent-", ".jsonl"
	if len(name) < len(head)+len(tail) || !waitHasPrefix(name, head) || !waitHasSuffix(name, tail) {
		return ""
	}
	return name[len(head) : len(name)-len(tail)]
}

// waitLiveSessionOf reads the transcripts together. scope, when it is not empty, is the only agents read: the
// newest turn of another teammate would hide that a joined one is silent. hushed is waitLiveHushed.
func waitLiveSessionOf(files []waitLiveFile, scope, hushed []string, now int64, b waitLiveBounds) waitLiveSession {
	has := func(list []string, id string) bool {
		for _, s := range list {
			if s == id && id != "" {
				return true
			}
		}
		return false
	}
	var s waitLiveSession
	for _, f := range files {
		id := waitLiveFileAgent(f.Name)
		if len(scope) > 0 && !has(scope, id) {
			continue
		}
		at := waitLiveAt(f.Text.Turn, f.Mtime)
		if at <= 0 {
			continue
		}
		if waitLiveStalled(f.Text, b) && !has(hushed, id) {
			s.Stalled = append(s.Stalled, waitLiveStall{File: f.Name, Runs: f.Text.Runs, Slow: f.Text.Slow})
		}
		if age := waitLiveAge(now, at); !s.Known || age < s.Quiet {
			s.Known, s.Quiet = true, age
		}
	}
	return s
}

// waitLiveSeat is what the transcripts say about the seat that reviews one file.
type waitLiveSeat struct {
	Target string // the file, as the caller gave it
	Unread bool   // a transcript that may be its seat's cannot be read: nothing below is set
	Named  int    // transcripts whose first line names it. 0: its silence cannot be read
	Agent  string // the agent of the one written last
	Silent int64  // seconds since that agent's last turn
	Hung   bool   // that turn is a tool use with no result, for longer than the bound
	Tool   string
}

// waitLiveSeatOf finds the seat of target: rel and abs are its two spellings, from the root and in full.
func waitLiveSeatOf(files []waitLiveFile, target, rel, abs string, now int64, b waitLiveBounds) waitLiveSeat {
	s := waitLiveSeat{Target: target}
	if rel == "" || abs == "" {
		return s
	}
	var best waitLiveFile
	for _, f := range files {
		if waitLiveFileAgent(f.Name) == "" || waitIndex(f.First, rel) < 0 && waitIndex(f.First, abs) < 0 {
			continue
		}
		if s.Named++; s.Named == 1 || f.Mtime > best.Mtime {
			best = f
		}
	}
	if s.Named == 0 {
		return s
	}
	s.Agent, s.Tool = waitLiveFileAgent(best.Name), best.Text.SeatTool
	s.Silent = waitLiveAge(now, waitLiveAt(best.Text.SeatTurn, best.Mtime))
	s.Hung = best.Text.SeatOpen && s.Silent >= b.HungTool
	return s
}

// The words a line of these readings opens with.
const (
	waitLiveWordLiveness  = "LIVENESS"
	waitLiveWordStalled   = "TEAMMATE STALLED"
	waitLiveWordIdle      = "TEAMMATE IDLE, DELIVERABLE ABSENT"
	waitLiveWordFailed    = "DISPATCH FAILED"
	waitLiveWordFinished  = "DISPATCH FINISHED"
	waitLiveWordLiveOne   = "LIVE DISPATCH"
	waitLiveWordStopOne   = "STOPPED DISPATCH"
	waitLiveWordStallOne  = "STALLED DISPATCH"
	waitLiveWordShard     = "REVIEW SHARD"
	waitLiveWordShards    = "REVIEW SHARDS"
	waitLiveWordHung      = "REVIEW SEAT HUNG"
	waitLiveNoDescription = "no meta.json"
)

func waitLiveNum(n int64) string { return strconv.FormatInt(n, 10) }

// waitLiveOneLine puts a text on one line: every control byte is a space.
func waitLiveOneLine(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c < ' ' || c == 0x7f {
			b[i] = ' '
		}
	}
	return string(b)
}

func waitLiveDescribed(a waitLiveAgent) string {
	if a.Description == "" {
		return waitLiveNoDescription
	}
	return waitLiveOneLine(a.Description)
}

// waitLiveLivenessLines says whether the session shows any life at all. A quiet wait may leave these out.
// With waitLiveIdle the answer is waitLiveIdleLines instead.
func waitLiveLivenessLines(s waitLiveSession) []string {
	if len(s.Unread) > 0 {
		return []string{waitLiveWordLiveness + "  not judged: a teammate's transcript cannot be read, and it may hold the newest turn."}
	}
	if !s.Known {
		return []string{waitLiveWordLiveness + "  unavailable (no teammate transcripts for this session) -- this beat",
			"  cannot tell a working teammate from one that finished and delivered elsewhere."}
	}
	return []string{waitLiveWordLiveness + "  a teammate in this session took a turn " + waitHumanAge(s.Quiet) + " ago."}
}

// waitLiveStalledLines is said for each stalled transcript, in a quiet wait too.
func waitLiveStalledLines(st waitLiveStall, b waitLiveBounds) []string {
	return []string{
		waitLiveWordStalled + " " + base.ShownName(st.File) + " -- its last " + strconv.Itoa(st.Runs) + " requests have had no reply, and the last " +
			strconv.Itoa(st.Slow) + " gaps",
		"  between them were each " + waitLiveNum(b.StallGap) + "s or longer: the model is not answering this teammate (account",
		"  usage limit, auth or network), and it is not thinking. Beating again cannot fix that. Tell the operator now: only the",
		"  operator can switch accounts, and a re-dispatch on the same account wedges again. Stop the",
		"  teammate only on the operator's word, or when the next beat reports it STALLED again.",
	}
}

// waitLiveIdleLines is said when waitLiveIdle holds, in a quiet wait too.
func waitLiveIdleLines(s waitLiveSession) []string {
	return []string{
		waitLiveWordIdle + " -- no teammate in this session has taken a",
		"  turn for " + waitHumanAge(s.Quiet) + ", and the path(s) above are still absent. A teammate that",
		"  finished and wrote its answer to a path this join is NOT watching looks exactly",
		"  like one still working, and beating again cannot resolve a diverged path.",
		"  Check that what you are joining is the path the teammate was told to write,",
		"  and read the teammate's own last message before you beat or re-dispatch.",
	}
}

// waitLiveNoticeAt is a notice's time as a line gives it.
func waitLiveNoticeAt(n waitLiveNotice) string {
	if n.At == "" {
		return "a time it does not give"
	}
	return waitLiveOneLine(n.At)
}

// waitLiveFailedLines reports one failed agent. claimed is the deliverable its In-Flight row names, "" for
// none; waiting is the paths not delivered.
func waitLiveFailedLines(a waitLiveAgent, claimed string, waiting []string, b waitLiveBounds) []string {
	why := "its last request has had no reply past the bound"
	switch {
	case a.NoticeFailed && a.OpenPast:
		why = "the harness reported it failed, and its last request has had no reply past the bound"
	case a.NoticeFailed:
		why = "the harness reported it failed, and it has written nothing since"
	}
	out := []string{waitLiveWordFailed + " agent-" + base.ShownName(a.ID) + " (" + waitLiveDescribed(a) + ") -- " + why}
	if a.NoticeFailed {
		out = append(out, "  the harness reported it failed at "+waitLiveNoticeAt(a.Notice)+": "+waitLiveOneLine(a.Notice.Summary))
	}
	if a.OpenPast {
		out = append(out, "  its last request was sent "+waitLiveNum(a.OpenFor)+"s ago and has no reply (bound "+waitLiveNum(b.OpenRequest)+"s)")
	}
	if claimed == "" {
		claimed = "none"
	}
	list := ""
	for _, p := range waiting {
		list += " " + base.ShownName(p)
	}
	out = append(out, "  In-Flight row claims deliverable: "+waitLiveOneLine(claimed)+"   (the row is the lead's claim; check it against the description)",
		"  Not delivered:"+list)
	if a.NoticeFailed {
		return append(out, "  Resume THIS agent by id, or re-dispatch its deliverable.")
	}
	return append(out, "  Resume THIS agent by id (SendMessage to "+base.ShownName(a.ID)+").")
}

// waitLiveFinishedLines reports one agent that finished without closing target. seatBriefed: its dispatch is on
// record as briefed to close that record with a seat's mark.
func waitLiveFinishedLines(engine string, a waitLiveAgent, target string, seatBriefed bool) []string {
	mark := base.EngineCommand(engine, WaitMarkVerb, WaitMarkRepairFlag, waitBeatWord(target), "<pass>")
	shown := base.ShownName(target)
	out := []string{
		waitLiveWordFinished + " agent-" + base.ShownName(a.ID) + " (" + waitLiveDescribed(a) + ") -- the harness reported it completed at " +
			waitLiveNoticeAt(a.Notice) + ", and",
		"  " + shown + " has no `" + WaitRepairToken + "` line",
	}
	if seatBriefed {
		out = append(out, "  its brief told it to close this record with a seat's mark, which does not close a serial record")
	}
	return append(out,
		"  Read "+shown+" first: if another writer or the lead is sealing it, beat again. Otherwise resume THIS",
		"  agent by id (SendMessage to "+base.ShownName(a.ID)+") with this line:",
		"    "+mark)
}

// waitLiveDispatchLines says what a spent wait's caller does about the one joined agent; nil when the reading
// says nothing. repair: the wait is for a serial repair record. again is the caller's own command line, from
// WaitCommand, with WaitResetFlag. A stopped agent's lines are for a path that is absent.
func waitLiveDispatchLines(d waitLiveDispatch, repair bool, again string) []string {
	age := waitLiveNum(d.Age) + "s ago:"
	path := "    " + base.ShownName(d.Path)
	if d.Unplaced {
		path += "\n  A notice with no time says that this teammate ended; nothing shows whether that turn came after it."
	}
	switch d.Class {
	case waitLiveLive, waitLiveRecent:
		head := "its own transcript took a turn " + age
		if d.HasSent {
			head = "it is waiting on the model: last turn " + waitLiveNum(d.Age) + "s ago, request re-sent " +
				waitLiveNum(d.Sent) + "s ago:"
		}
		why := "No turn inside the last beat, but a teammate inside one long tool call is silent exactly like this."
		switch {
		case d.Class == waitLiveLive && repair:
			why = "That teammate is still writing, and every extension of this wait is spent."
		case d.Class == waitLiveLive:
			why = "That teammate is still working. A turn in its transcript extends no wait outside " + WaitCompleteRepairFlag + "."
		case d.Unplaced && !d.HasSent:
			why = "It may still be working."
		case d.HasSent:
			why = "No turn inside the last beat, but its request is still open: it goes on when the model answers."
		}
		return []string{"  " + waitLiveWordLiveOne + " agent-" + d.Agent + " -- " + head, path,
			"  " + why,
			"  A re-dispatch now would put two writers on one piece of work. Read that teammate's last turns, then either",
			"  beat again with the line below, or STOP that teammate first, re-dispatch it ONCE and run the same line;",
			"  if it fails again, HARD_BLOCK.",
			"    " + again}
	case waitLiveWedged:
		return []string{"  " + waitLiveWordStallOne + " agent-" + d.Agent + " -- the model is not answering it; last turn " + age, path,
			"  Tell the operator now: only the operator can switch accounts. Do not re-dispatch it: a new agent on the",
			"  same account wedges too. Stop that teammate only on the operator's word, or when the next beat reports it",
			"  STALLED again. Once the operator says the account is restored, beat again with:",
			"    " + again}
	case waitLiveStopped:
		return []string{"  " + waitLiveWordStopOne + " agent-" + d.Agent + " -- its own transcript last took a turn " + age, path,
			"  An absent path and a silent transcript are what a FINISHED teammate looks like too: it may have written its",
			"  work elsewhere. Read that transcript's last message before any re-dispatch. If it reports the work done,",
			"  verify the work where it says it wrote it. Only if it did not finish, re-dispatch ONCE and run the line",
			"  below; if it fails again, HARD_BLOCK.",
			"    " + again}
	}
	return nil
}

// waitLiveSeatsUnavailable is said once, for no transcripts at all.
func waitLiveSeatsUnavailable() string {
	return waitLiveWordShards + "  silence ages unavailable (no teammate transcripts for this session)"
}

// waitLiveSeatLines reports the seat of one file that is not delivered, and that it is hung when it is.
func waitLiveSeatLines(s waitLiveSeat, b waitLiveBounds) []string {
	if s.Unread {
		return []string{waitLiveWordShard + " " + base.ShownName(s.Target) +
			" -- not delivered; a teammate's transcript cannot be read, so its seat's silence is not judged"}
	}
	if s.Named == 0 {
		return []string{waitLiveWordShard + " " + base.ShownName(s.Target) +
			" -- not delivered; no agent transcript's brief names this path, so its silence cannot be read"}
	}
	line := waitLiveWordShard + " " + base.ShownName(s.Target) + " -- not delivered; agent-" + base.ShownName(s.Agent) + " silent " + waitHumanAge(s.Silent)
	if s.Named > 1 {
		line += " (" + strconv.Itoa(s.Named) + " transcripts name it)"
	}
	if !s.Hung {
		return []string{line}
	}
	return []string{line,
		waitLiveWordHung + " agent-" + base.ShownName(s.Agent) + " (" + base.ShownName(s.Target) + ") -- its transcript ends in a " + waitLiveOneLine(s.Tool) +
			" tool_use with no result for " + waitHumanAge(s.Silent) + " (bound " + waitLiveNum(b.HungTool) + "s)",
		"  Stop that agent (TaskStop agent-" + base.ShownName(s.Agent) + "), then re-dispatch that shard. Do not keep beating on it."}
}
