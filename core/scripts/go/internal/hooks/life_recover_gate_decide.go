package hooks

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The read half of the recover gate: which lines a Read asks for, what they cover, and the answer to a call
// that is made while a recovery still owes its two reads.

// lifeReadLines is how many lines a Read with no limit loads.
const lifeReadLines = 2000

// lifeSpan is a run of lines, both ends included.
type lifeSpan struct{ From, To int }

// lifeLineSizes is the bytes of each line of a file, a line end counted for every line.
func lifeLineSizes(data []byte) []int {
	if len(data) == 0 {
		return nil
	}
	var sizes []int
	for _, l := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		sizes = append(sizes, len(l)+1)
	}
	return sizes
}

func lifeSpanBytes(sizes []int, s lifeSpan) int {
	n := 0
	for i := max(s.From, 1); i <= min(s.To, len(sizes)); i++ {
		n += sizes[i-1]
	}
	return n
}

// lifeChunkOf is the chunk to read next: from line next on, or with next 0 the last chunk of within. It holds
// at most lifeReadChunk bytes and lifeReadLines lines, never less than one line, and stays inside within. The
// zero within is the whole file.
func lifeChunkOf(sizes []int, next int, within lifeSpan) (offset, limit int) {
	last, first := len(sizes), max(within.From, 1)
	if last == 0 {
		return 1, 1
	}
	if within.To > 0 {
		last = min(last, within.To)
	}
	if first > last {
		first = 1
	}
	step, at := 1, min(next, last)
	if next <= 0 {
		step, at = -1, last
	}
	offset = at
	for size := 0; at >= first && at <= last; at += step {
		size += sizes[at-1]
		if size > lifeReadChunk || limit >= lifeReadLines {
			break
		}
		limit++
		offset = min(offset, at)
	}
	return offset, max(limit, 1)
}

// lifeOpenLine is the first line at or after from that no span covers.
func lifeOpenLine(spans []lifeSpan, from int) int {
	sorted := append([]lifeSpan(nil), spans...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].From < sorted[j].From })
	for _, s := range sorted {
		if s.From <= from && s.To >= from {
			from = s.To + 1
		}
	}
	return from
}

// lifeCount reads a count of at most nine digits. ok is false for anything else and for 0.
func lifeCount(s string) (n int, ok bool) {
	if s == "" || len(s) > 9 || strings.IndexFunc(s, func(r rune) bool { return r < '0' || r > '9' }) >= 0 {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	return n, err == nil && n >= 1
}

// lifeGateCreditText is one credit file: the lines one call loads and the file they are of.
func lifeGateCreditText(s lifeSpan, id string) []byte {
	return []byte(fmt.Sprintf("%d %d %s\n", s.From, s.To, id))
}

// lifeGateCreditOf reads a credit file. ok is false when it is of another file than id, or of the same file
// before it changed.
func lifeGateCreditOf(data []byte, id string) (s lifeSpan, ok bool) {
	line, more, _ := strings.Cut(string(data), "\n")
	f := base.FieldsAwk(line)
	if len(f) != 3 || f[2] != id || more != "" {
		return s, false
	}
	from, ok1 := lifeCount(f[0])
	to, ok2 := lifeCount(f[1])
	return lifeSpan{from, to}, ok1 && ok2 && from <= to
}

// lifeGateRanges are the line ranges of the step file the lead owes. named is false when it owes the whole
// file: the marker names no range, took them from another state of the file, or names one the file has not.
func lifeGateRanges(m lifeMarker, id string, lines int) (owed []lifeSpan, named bool) {
	whole := []lifeSpan{{1, lines}}
	fields := base.FieldsAwk(m.StepRanges)
	if len(fields) == 0 || m.StepRangesID != id {
		return whole, false
	}
	for _, f := range fields {
		a, b, _ := strings.Cut(f, "-")
		from, ok1 := lifeCount(a)
		to, ok2 := lifeCount(b)
		if !ok1 || !ok2 || from > to || to > lines {
			return whole, false
		}
		owed = append(owed, lifeSpan{from, to})
	}
	return owed, true
}

// lifeGateNext is the first owed line that is not covered and the range it is in. next is 0 when every range
// is covered; within is then the last one.
func lifeGateNext(spans, owed []lifeSpan) (next int, within lifeSpan) {
	for _, within = range owed {
		if at := lifeOpenLine(spans, within.From); at <= within.To {
			return at, within
		}
	}
	return 0, within
}

// lifeGateRead is a Read as it was asked for. The zero value is any other call.
type lifeGateRead struct {
	Path           string
	Ranged         bool // it names an offset or a limit
	HasOff, HasLim bool
	Off, Lim       int
	Odd            bool // an offset or a limit that is no line count, or pages: it loads nothing that can be counted
}

func lifeGateReadOf(tool string, input json.RawMessage) lifeGateRead {
	var in map[string]json.RawMessage
	var r lifeGateRead
	if tool != "Read" || json.Unmarshal(input, &in) != nil || json.Unmarshal(in["file_path"], &r.Path) != nil {
		return lifeGateRead{}
	}
	number := func(key string) (n int, has bool) {
		raw := string(in[key])
		if raw == "" || raw == "null" || raw == "false" {
			return 0, false
		}
		var text string
		if json.Unmarshal(in[key], &text) != nil {
			text = raw
		}
		n, ok := lifeCount(text)
		r.Odd = r.Odd || !ok
		return n, true
	}
	r.Off, r.HasOff = number("offset")
	r.Lim, r.HasLim = number("limit")
	r.Ranged = r.HasOff || r.HasLim
	if pages := string(in["pages"]); pages != "" && pages != "null" && pages != `""` {
		r.Odd = true
	}
	return r
}

// lifeGateRewrite is the input a bare Read is given instead: the same one with offset 1, which returns the
// whole file and is not answered with a stub. ok is false for a Read that names anything beside its file, and
// for a file that may be answered in any way.
func lifeGateRewrite(tool string, input json.RawMessage, set record.ProtectedSet) (rewritten json.RawMessage, ok bool) {
	var in map[string]json.RawMessage
	var path string
	if tool != "Read" || json.Unmarshal(input, &in) != nil || len(in) != 1 ||
		json.Unmarshal(in["file_path"], &path) != nil || path == "" || !set.WholeRead(path) {
		return nil, false
	}
	return json.RawMessage(`{"file_path":` + string(in["file_path"]) + `,"offset":1}`), true
}

// lifeGateInside is a path under one of the root's spellings as named from the root, and any other path as it
// is. Repeated slashes and "." names are taken out; every other name stays as it was written.
func lifeGateInside(path string, roots []string) string {
	plain := func(p string) string {
		var names []string
		for _, n := range strings.Split(p, "/") {
			if n != "" && n != "." {
				names = append(names, n)
			}
		}
		return strings.Join(names, "/")
	}
	if !strings.HasPrefix(path, "/") {
		return plain(path)
	}
	for _, r := range roots {
		if in, ok := strings.CutPrefix(plain(path), plain(r)+"/"); ok {
			return in
		}
	}
	return "/" + plain(path)
}

// lifeNoNul takes the NUL bytes out: a value with one in it is held as the same value without it.
func lifeNoNul(data []byte) []byte { return bytes.ReplaceAll(data, []byte{0}, nil) }

// lifeGatePayload is the payload with no NUL in the values that could release a call. An agent id of nothing
// but line ends is none.
func lifeGatePayload(p Payload) Payload {
	for _, v := range []*string{&p.SessionID, &p.AgentID, &p.TranscriptPath, &p.ToolUseID} {
		*v = string(lifeNoNul([]byte(*v)))
	}
	p.AgentID = strings.TrimRight(p.AgentID, "\n")
	return p
}

// lifeGateOn is what the file a call reads is to a recovery. One file can be several of these.
type lifeGateOn int

const (
	lifeGateOther  lifeGateOn = 0         // any other call, or a Read of any other file
	lifeGateSnap   lifeGateOn = 1 << iota // the snapshot
	lifeGateStep                          // the step file
	lifeGateDigest                        // the digest: allowed and not counted
	lifeGateSlice                         // the snapshot without its recent activity
)

// lifeGateFile is one of the files a recovery names.
type lifeGateFile struct {
	Name  string // as a Read made from where the caller stands names it
	ID    string
	Sizes []int
}

// lifeGateFacts is one call and the recovery it is judged against.
type lifeGateFacts struct {
	Read        lifeGateRead
	On          lifeGateOn
	Snap, Step  lifeGateFile
	Digest      lifeGateFile // set when On has lifeGateDigest
	Slice       string       // the slice's name when one Read of it would count now
	SliceLines  int
	Rewritten   bool // the second phase gives this Read offset 1
	Handoff     bool // the step file is the handoff procedure's
	Owed        []lifeSpan
	OwedNamed   bool
	SnapCovered bool // the snapshot was covered before this call
}

// has says whether the file is any of these.
func (on lifeGateOn) has(any lifeGateOn) bool { return on&any != 0 }

// unbounded says whether the call is a Read that is refused because it names no lines.
func (f lifeGateFacts) unbounded() bool {
	return f.On.has(lifeGateSnap|lifeGateStep|lifeGateDigest) && !f.Read.Ranged
}

// early says whether the call reads the handoff step while the snapshot is owed. It is refused, and a refused
// call loads nothing.
func (f lifeGateFacts) early() bool {
	return f.On.has(lifeGateStep) && f.Handoff && !f.SnapCovered
}

// lifeGateCredits are the lines a call adds to the coverage of the snapshot and of the step file; the zero span
// is none. A file that is both adds to both.
func lifeGateCredits(f lifeGateFacts) (snap, step lifeSpan) {
	r := f.Read
	if r.Odd || f.unbounded() {
		return snap, step
	}
	if f.On.has(lifeGateSnap) {
		snap = lifeGateLoads(r, f.Snap.Sizes)
	}
	if f.On.has(lifeGateStep) && !f.early() {
		step = lifeGateLoads(r, f.Step.Sizes)
	}
	whole := (r.HasOff && r.Off == 1 || f.Rewritten) && (!r.HasLim || r.Lim >= f.SliceLines)
	if f.On.has(lifeGateSlice) && f.Slice != "" && whole && len(f.Snap.Sizes) > 0 {
		snap = lifeSpan{1, len(f.Snap.Sizes)}
	}
	return snap, step
}

// lifeGateLoads are the lines of a file that a Read loads, the zero span when they are none or too many to
// count.
func lifeGateLoads(r lifeGateRead, sizes []int) lifeSpan {
	lines, limit := lifeSpan{From: 1}, lifeReadLines
	if r.HasOff {
		lines.From = r.Off
	}
	if r.HasLim {
		limit = r.Lim
	}
	lines.To = min(lines.From+limit-1, len(sizes))
	if lines.From > lines.To || lines.To > lines.From && lifeSpanBytes(sizes, lines) > lifeReadChunk {
		return lifeSpan{}
	}
	return lines
}

// lifeGateVerdict is the answer to a call made during a recovery. With Deny "" and Satisfied false it goes
// through and the recovery stays open.
type lifeGateVerdict struct {
	Deny, Context string
	Satisfied     bool
}

// lifeGateJudge answers a call from the coverage as it stands with the call's own credit in it.
func lifeGateJudge(f lifeGateFacts, snap, step []lifeSpan) lifeGateVerdict {
	snapNext, snapAll := lifeGateNext(snap, []lifeSpan{{1, len(f.Snap.Sizes)}})
	stepNext, stepIn := lifeGateNext(step, f.Owed)
	readOf := func(file lifeGateFile, next int, within lifeSpan) string {
		offset, limit := lifeChunkOf(file.Sizes, next, within)
		return fmt.Sprintf("`Read %s offset=%d limit=%d`", file.Name, offset, limit)
	}
	stepRead := readOf(f.Step, stepNext, stepIn)
	owed := readOf(f.Snap, snapNext, snapAll)
	if snapNext == 0 {
		owed = stepRead
	}
	if f.unbounded() {
		switch {
		case f.On.has(lifeGateSnap):
		case f.On.has(lifeGateStep) && !f.Handoff:
			owed = stepRead
		case f.On.has(lifeGateDigest) && snapNext != 0:
			owed = readOf(f.Digest, 1, lifeSpan{})
		}
		return lifeGateVerdict{Deny: lifeGateBareText(f.Read.Path, owed), Context: lifeGateBareContext}
	}
	switch {
	case f.early():
	case f.On.has(lifeGateStep):
		return lifeGateVerdict{Satisfied: snapNext == 0 && stepNext == 0}
	case f.On != lifeGateOther:
		return lifeGateVerdict{}
	}
	if snapNext != 0 {
		return lifeGateVerdict{Deny: lifeGateFirstText(f, owed), Context: lifeGateFirstContext(f)}
	}
	return lifeGateVerdict{Deny: lifeGateSecondText(f, owed), Context: lifeGateSecondContext(f)}
}

// The texts of the read half. Each names a Read that is accepted and counted.

var lifeGateChunkText = strconv.Itoa(lifeReadChunk)

func lifeGateBareText(path, next string) string {
	return "AI/DLC post-compact recovery: an unbounded Read of `" + lifeOneLine(path) + "` is refused -- a Read with neither " +
		"`offset` nor `limit` can be answered with a search pointer in place of the file, so it can load nothing. Read in " +
		"consecutive chunks of at most " + lifeGateChunkText + " bytes, next: " + next + "."
}

const lifeGateBareContext = "Use the native Read tool with offset and limit, never a `ctx_*` tool. The chunk is named above; each " +
	"later chunk starts at the line after the previous one's last. This call counted for nothing."

func lifeGateFirstText(f lifeGateFacts, next string) string {
	s := "AI/DLC post-compact recovery: your FIRST tool call must be `Read " + f.Snap.Name + "` in full. This conversation was " +
		"compacted and the summary is not the authoritative pipeline state. Next chunk: " + next + "."
	if f.Slice != "" {
		s += " The snapshot without its Recent Activity section is written to a file of its own; one `Read " + f.Slice +
			" offset=1` of it covers the snapshot instead."
	}
	return s
}

func lifeGateFirstContext(f lifeGateFacts) string {
	return "The snapshot is a verbatim-load file: it replaces reconstructing the state from the summary. Read it with the native " +
		"Read tool, in consecutive offset/limit chunks of at most " + lifeGateChunkText + " bytes covering line 1 to the end -- " +
		"never a `ctx_*` tool. Then `Read " + f.Step.Name + "`" + lifeGateOwedText(f, " in full", " (lines ", " only)") + " the same " +
		"way. Both files are there, and the chunk above is always allowed, so you can comply on the next call."
}

func lifeGateSecondText(f lifeGateFacts, next string) string {
	return "AI/DLC post-compact recovery: your SECOND tool call must be `Read " + f.Step.Name + "`" +
		lifeGateOwedText(f, " in full", " (lines ", " only)") + ". Compaction cleared the harness's record of every file previously " +
		"read, so the step file is not loaded no matter how recently you read it. Next chunk: " + next + "."
}

func lifeGateSecondContext(f lifeGateFacts) string {
	return "Read it with the native Read tool in consecutive offset/limit chunks of at most " + lifeGateChunkText + " bytes " +
		lifeGateOwedText(f, "covering line 1 to the end", "covering lines ", "") + ". Stopping partway because the remainder looks " +
		"duplicative is a judgment made from inside the state the Read exists to replace; the gate stays armed until every line " +
		"is covered. The chunk above is always allowed."
}

// lifeGateOwedText is whole, or the ranges of the step file that are owed between open and end.
func lifeGateOwedText(f lifeGateFacts, whole, open, end string) string {
	if !f.OwedNamed {
		return whole
	}
	var list []string
	for _, s := range f.Owed {
		list = append(list, fmt.Sprintf("%d-%d", s.From, s.To))
	}
	return open + strings.Join(list, " and ") + end
}

// lifeFilePart is what a Read's response says it delivered. ok is false when a number is missing or is none.
type lifeFilePart struct {
	Path                string
	Start, Lines, Total int
}

func lifeFilePartOf(raw json.RawMessage) (part lifeFilePart, ok bool) {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return part, false
	}
	for key, to := range map[string]*int{"startLine": &part.Start, "numLines": &part.Lines, "totalLines": &part.Total} {
		var n *float64
		if json.Unmarshal(m[key], &n) != nil || n == nil || math.Abs(*n) > 1e9 {
			return part, false
		}
		*to = int(math.Floor(*n))
	}
	if json.Unmarshal(m["filePath"], &part.Path) != nil {
		part.Path = ""
	}
	return part, true
}

// lifeGateIntentText opens an intent record. Only lines after it count.
func lifeGateIntentText(norm string, chunk bool) []byte {
	s := lifeIntentHead + lifeOneLine(norm) + "\n"
	if chunk {
		s += lifeIntentChunk + "\n"
	}
	return []byte(s)
}

const (
	lifeIntentHead  = "path="
	lifeIntentChunk = "armed=chunk"
)

// lifeIntentName is an intent record's file name: the session, the agent or "lead", and the path.
func lifeIntentName(session, agent, norm string) string {
	if agent == "" {
		agent = "lead"
	}
	return lifeIntentPrefix(session) + lifeIntentSafe(agent) + "__" + lifeIntentSafe(norm)
}

func lifeIntentPrefix(session string) string { return lifeIntentSafe(session) + "__" }

func lifeIntentSafe(s string) string {
	b := []byte(s)
	for i, c := range b {
		if !base.IsAlnumC(c) && c != '.' && c != '_' && c != '-' {
			b[i] = '_'
		}
	}
	return string(b)
}

// lifeMarkerOwns says whether the recovery's own reads cover the path: its snapshot, its step file, the digest.
func lifeMarkerOwns(m lifeMarker, set record.ProtectedSet, norm string) bool {
	if norm == lifeDigestName || strings.HasSuffix(norm, "/"+lifeDigestName) {
		return true
	}
	for _, named := range []string{m.SnapshotPath, m.StepFile} {
		if named == "" {
			continue
		}
		n := set.Normalize(named).Norm
		if norm == n || strings.HasSuffix(norm, "/"+n) || strings.HasSuffix(n, "/"+norm) {
			return true
		}
	}
	return false
}

const lifeDigestName = "postcompact-digest.md"

// lifeNamesHandoff says whether a path is the handoff procedure's step file, in any letter case.
func lifeNamesHandoff(path string) bool {
	return strings.HasSuffix("/"+base.LowerASCII(path), "/steps/handoff.md")
}
