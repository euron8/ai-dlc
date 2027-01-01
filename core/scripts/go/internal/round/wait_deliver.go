package round

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// Whether a path is delivered, asked of the files. One body answers the beat, which records what it saw, and
// the status, which writes nothing.

// The records a join keeps beside its counter, `<counter directory>/<key><name>`. None ends in a line end.
const (
	waitJoinedSinceExt     = ".since"     // the join's instant, in seconds
	waitJoinedSettleExt    = ".settle"    // `<sha256 of the file> <seconds it was first seen>`
	waitJoinedRevisedExt   = ".revised"   // how often the content changed after its marker was first seen
	waitJoinedDeliveredExt = ".delivered" // the sha256 of the file a beat consumed
)

// waitDeliverAsk is what a call asks of every path it names.
type waitDeliverAsk struct {
	Token  string       // the closing line a file must end in; "" when none is asked for
	Header string       // the header a shard must carry; "" when none is asked for
	Since  waitJoinTime // the instant the call gives its joins
	Window int64        // the settle window, in seconds
	dir    string       // where the join records are kept
	prefix string       // what stands before a relative target in its key
	Engine string       // record.EngineDir
}

// waitDeliverAskOf judges the options and makes the question of them, with the rows of the dispatches they
// name. An error is a refusal, a waitStatusRefusal. common is what record.TranscriptLocateAgain takes, and so below.
func waitDeliverAskOf(w base.World, o waitOptions, common *string) (waitDeliverAsk, []waitDispatchRow, error) {
	ask, err := waitDeliverAskWords(w, o)
	if err != nil {
		return waitDeliverAsk{}, nil, err
	}
	return waitDeliverAskDispatch(w, o, ask, common)
}

// waitDeliverAskWords is the part of it that the options alone decide: no ledger and no transcript is read.
func waitDeliverAskWords(w base.World, o waitOptions) (waitDeliverAsk, error) {
	refuse := func(word, text string) (waitDeliverAsk, error) {
		return waitDeliverAsk{}, waitStatusRefusal{Word: word, Text: text}
	}
	if why := waitOptionsRefused(o); why != "" {
		return refuse(waitStatusRefusedUsage, why)
	}
	ask := waitDeliverAsk{Header: o.ShardHeader, Window: waitDeliverWindow(w.Env(waitDeliverSettleEnv)), dir: waitCounterDir(w), Engine: record.EngineDir(w)}
	switch {
	case o.Complete:
		ask.Token = WaitSeatToken
	case o.CompleteRepair:
		ask.Token = WaitRepairToken
	}
	cwd, err := base.PhysicalPath(w.FS, w.Cwd, w.Cwd)
	if err != nil {
		return refuse(waitStatusRefusedPlace, "the working directory cannot be placed: "+err.Error())
	}
	root, err := base.PhysicalPath(w.FS, w.Cwd, w.Root)
	if err != nil {
		return refuse(waitStatusRefusedPlace, "the project root cannot be placed: "+err.Error())
	}
	ask.prefix = waitKeyPrefix(cwd, root)
	if o.Since != "" {
		ask.Since.At, ask.Since.Given = waitEpoch(o.Since)
	}
	return ask, nil
}

// waitDeliverAskDispatch is the rest: the dispatches are looked up, and the question takes their time.
func waitDeliverAskDispatch(w base.World, o waitOptions, ask waitDeliverAsk, common *string) (waitDeliverAsk, []waitDispatchRow, error) {
	refuse := func(word, text string) (waitDeliverAsk, []waitDispatchRow, error) {
		return waitDeliverAsk{}, nil, waitStatusRefusal{Word: word, Text: text}
	}
	if len(o.Dispatch) == 0 {
		return ask, nil, nil
	}
	rows, refusal := waitDispatchResolve(w, o.Dispatch, common)
	if refusal == "" && len(rows) != len(o.Dispatch) {
		refusal = "not every dispatch id was answered for."
	}
	if refusal != "" {
		return refuse(waitStatusRefusedDispatch, refusal)
	}
	var at []int64
	for _, r := range rows {
		at = append(at, r.Epoch)
	}
	since, late := waitJoinSince(ask.Since, at)
	if late > 0 {
		return refuse(waitStatusRefusedSince, fmt.Sprintf("%s is %d s after the earliest dispatch it joins: what was written in between would read as older than the join. For the work of that dispatch, leave %s out: %s alone sets the join to the dispatch. For a seat sent back by message since then, leave %s out and give %s the time read just before the message.",
			WaitSinceFlag, late, WaitSinceFlag, WaitDispatchFlag, WaitDispatchFlag, WaitSinceFlag))
	}
	ask.Since = since
	return ask, rows, nil
}

// waitJoined is one path's join, as this process knows it. The instant is settled once, when it is made: a
// beat of another process that delivers the path removes the records, and reading them again would open the
// join anew, after the file's last write.
type waitJoined struct {
	Target   string
	Base     string       // the path of every record of the join, without the record's own name
	Instant  waitJoinTime // not Given: no join is armed
	First    bool         // no instant was stored before this call
	settle   string       // the settle record last seen or written; it stands in for one another beat removed
	consumed string       // the hash of the file a beat consumed in this round; read for a status only

	header waitJoinedRefusal // what the merge's check of the header last refused
	marker waitJoinedRefusal // what the marker's admission last refused
}

// waitJoinedRefusal is the bytes a check refused in this process, and why. The zero value is none.
type waitJoinedRefusal struct{ hash, why string }

// waitJoinedBase is the path every record of a target's join opens with.
func waitJoinedBase(ask waitDeliverAsk, target string) string {
	return ask.dir + "/" + waitKey(ask.prefix, target)
}

// waitJoinedRead is a record without the line ends that close it; "" when there is none that can be read.
func waitJoinedRead(w base.World, path string) string {
	st, err := w.FS.Stat(path)
	if err != nil || !st.IsRegular {
		return ""
	}
	data, err := w.FS.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(data), "\n")
}

// waitJoinedUnread is why a target's join cannot be taken up: one of its records is there and cannot be read, and
// taken for none it would open the join anew or lose what was seen of the file. "" when every one can be.
func waitJoinedUnread(w base.World, at, target string, exts ...string) (refusal string) {
	for _, ext := range exts {
		if _, err := waitBeatWasOf(w, at+ext); err != nil {
			return fmt.Sprintf("a record of the join of %s cannot be read (%s): %v.", base.ShownName(target), base.ShownName(at+ext), err)
		}
	}
	return ""
}

// waitJoinedWrite writes a record. A record that cannot be written costs the record and is said; the call
// goes on.
func waitJoinedWrite(w base.World, path, text string) {
	if err := w.FS.WriteFile(path, []byte(text), 0o644); err != nil {
		fmt.Fprintf(w.Stderr, "WARN: could not write %s: %v\n", base.ShownName(path), err)
	}
}

// waitJoinedDrop removes a record. One that cannot be removed is said.
func waitJoinedDrop(w base.World, path string) {
	if err := w.FS.Remove(path); err != nil {
		fmt.Fprintf(w.Stderr, "WARN: could not remove %s: %v\n", base.ShownName(path), err)
	}
}

// waitDeliverMtime is when a path was last written, in seconds. For a link it is the earlier of the link's
// own time and its target's: a link made fresh over an old file, or an old link, is no fresh delivery.
func waitDeliverMtime(w base.World, path string) (int64, base.Info, error) {
	st, err := w.FS.Stat(path)
	if err != nil {
		return 0, st, err
	}
	at := st.ModTime.Unix()
	own, err := w.FS.Lstat(path)
	if err != nil {
		return 0, st, err
	}
	if t := own.ModTime.Unix(); t < at {
		at = t
	}
	return at, st, nil
}

// waitJoinedStale says whether a record that outlives its delivery was written before the join's instant: it
// then belongs to an earlier round on the same path.
func waitJoinedStale(w base.World, path string, instant waitJoinTime) bool {
	if !instant.Given {
		return false
	}
	at, _, err := waitDeliverMtime(w, path)
	return err == nil && at < instant.At
}

// waitJoinedOpen reads a target's join and writes nothing. It is the status's.
func waitJoinedOpen(w base.World, ask waitDeliverAsk, target string) *waitJoined {
	j := &waitJoined{Target: target, Base: waitJoinedBase(ask, target)}
	var stored waitJoinTime
	stored.At, stored.Given = waitJoinStored(waitJoinedRead(w, j.Base+waitJoinedSinceExt))
	j.First = !stored.Given
	j.Instant = waitJoinInstant(stored, ask.Since, w.Now().Unix())
	if !waitJoinedStale(w, j.Base+waitJoinedDeliveredExt, j.Instant) {
		j.consumed = waitJoinedRead(w, j.Base+waitJoinedDeliveredExt)
	}
	return j
}

// waitJoinedArm arms a target's join, or takes up the one that is armed: it stores the instant, and removes
// the delivered and the revised record of an earlier round. It is the beat's, once per target and process.
func waitJoinedArm(w base.World, ask waitDeliverAsk, target string) *waitJoined {
	if err := w.FS.Mkdir(ask.dir, 0o755); err != nil {
		fmt.Fprintf(w.Stderr, "WARN: could not make %s: %v\n", base.ShownName(ask.dir), err)
	}
	j := &waitJoined{Target: target, Base: waitJoinedBase(ask, target)}
	since := j.Base + waitJoinedSinceExt
	if st, err := w.FS.Stat(since); err != nil || !st.IsRegular {
		j.First = true
	}
	now := w.Now().Unix()
	var stored waitJoinTime
	if stored.At, stored.Given = waitJoinStored(waitJoinedRead(w, since)); !stored.Given {
		stored = waitJoinTime{At: now, Given: true}
	}
	j.Instant = waitJoinInstant(stored, ask.Since, now)
	waitJoinedWrite(w, since, strconv.FormatInt(j.Instant.At, 10))
	for _, ext := range []string{waitJoinedRevisedExt, waitJoinedDeliveredExt} {
		if waitJoinedStale(w, j.Base+ext, j.Instant) {
			waitJoinedDrop(w, j.Base+ext)
		}
	}
	return j
}

// waitJoinedReset removes the records this file keeps for a target. The beat calls it before it arms a join
// it was told to start again.
func waitJoinedReset(w base.World, ask waitDeliverAsk, target string) {
	at := waitJoinedBase(ask, target)
	for _, ext := range []string{waitJoinedSinceExt, waitJoinedSettleExt, waitJoinedRevisedExt, waitJoinedDeliveredExt} {
		waitJoinedDrop(w, at+ext)
	}
}

// waitDelivery is the answer for one path.
type waitDelivery struct {
	Class    string // one of the WaitClass names
	Reason   string // not delivered: one of the waitDeliver reasons
	Why      string // the refusal, on one line, for a refused header or marker; what failed for an unreadable path
	Hash     string // the sha256 of the bytes that were judged; "" when none were read
	Consumed bool   // delivered on the record of the beat that consumed it
}

// waitDeliverLook judges a path and writes nothing.
func waitDeliverLook(w base.World, ask waitDeliverAsk, j *waitJoined) waitDelivery {
	return waitDeliverJudge(w, ask, j, false)
}

// waitDeliverPoll judges a path and records what it saw: the settle window it opens, keeps or closes, and
// each change of a file after its marker was first seen.
func waitDeliverPoll(w base.World, ask waitDeliverAsk, j *waitJoined) waitDelivery {
	return waitDeliverJudge(w, ask, j, true)
}

// waitDeliverJudge is the one answer to "is this path delivered". It reads the file once and judges those
// bytes; every check that could not run refuses.
func waitDeliverJudge(w base.World, ask waitDeliverAsk, j *waitJoined, record bool) waitDelivery {
	waiting := func(reason, why string) waitDelivery {
		return waitDelivery{Class: WaitClassWaiting, Reason: reason, Why: waitDeliverOneLine(why)}
	}
	if !j.Instant.Given && j.consumed == "" {
		return waiting(waitDeliverUnarmed, "")
	}
	mtime, st, err := waitDeliverMtime(w, j.Target)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return waiting(waitDeliverAbsent, "")
	case err != nil:
		return waiting(waitDeliverUnreadable, err.Error())
	case !st.IsRegular:
		return waiting(waitDeliverUnreadable, "it is no plain file")
	}
	if reason := waitDeliverOnTime(st.Size, mtime, j.Instant.At); reason != "" {
		return waiting(reason, "")
	}
	data, err := w.FS.ReadFile(j.Target)
	if err != nil {
		return waiting(waitDeliverUnreadable, err.Error())
	}
	if len(data) == 0 {
		return waiting(waitDeliverAbsent, "")
	}
	hash := seal.Sha(data)
	consumed := j.consumed != "" && j.consumed == hash
	if !j.Instant.Given && !consumed {
		return waiting(waitDeliverUnarmed, "")
	}
	if ask.Token == "" {
		return waitDelivery{Class: WaitClassDelivered, Hash: hash, Consumed: consumed}
	}

	var f waitDeliverClosing
	_, f.Marked = waitMarked(data, ask.Token)
	switch {
	case !f.Marked:
		if record { // a marker seen before is gone: its writer opened the file again
			if waitJoinedSettle(w, j) != "" {
				waitJoinedRevise(w, j)
			}
			waitJoinedUnsettle(w, j)
		}
	case ask.Header != "":
		f.Header = waitDeliverCheck(&j.header, hash, record, func() string {
			return waitDeliverHeaderRefusal(w, j.Target, data, ask.Header)
		})
	}
	if f.Marked && f.Header == "" {
		f.Seal = waitSealOf(data)
		if f.Seal != waitSealBroken {
			f.Refusal = waitDeliverCheck(&j.marker, hash, record, func() string {
				return waitDeliverMarkerRefusal(w, j.Target)
			})
		}
		switch {
		case f.Seal != waitSealLegacy || f.Refusal != "":
			if record {
				waitJoinedUnsettle(w, j)
			}
		case consumed:
			f.Settled = true
		default:
			f.Settled = waitDeliverStill(w, ask, j, hash, record)
		}
	}
	d := waitDelivery{Hash: hash}
	d.Class, d.Reason = waitDeliverClose(f)
	d.Why = f.Header + f.Refusal // never both
	if !waitPlain(data) {
		d.Why = "it is no text: it holds a NUL byte or bytes that are not UTF-8, so no marker closes it; its writer writes it as UTF-8 text"
	}
	if d.Class == WaitClassDelivered {
		// the marker's admission read the file for itself: the answer stands only for the bytes judged here
		if again, err := w.FS.ReadFile(j.Target); err != nil || !bytes.Equal(again, data) {
			return waitDelivery{Class: WaitClassUnsettled, Reason: waitDeliverUnsettled, Hash: hash}
		}
		d.Consumed = consumed
	}
	return d
}

// waitJoinedSettle is the settle record: the one on disk, or the last this process saw when that is gone.
func waitJoinedSettle(w base.World, j *waitJoined) string {
	if rec := waitJoinedRead(w, j.Base+waitJoinedSettleExt); rec != "" {
		return rec
	}
	return j.settle
}

// waitJoinedUnsettle closes the settle window.
func waitJoinedUnsettle(w base.World, j *waitJoined) {
	waitJoinedDrop(w, j.Base+waitJoinedSettleExt)
	j.settle = ""
}

// waitJoinedRevise counts one change of a file after its marker was seen.
func waitJoinedRevise(w base.World, j *waitJoined) {
	path := j.Base + waitJoinedRevisedExt
	n := waitDeliverCount(waitJoinedRead(w, path))
	if n < math.MaxInt {
		n++
	}
	waitJoinedWrite(w, path, strconv.Itoa(n))
}

// waitDeliverStill says whether the file's content has been still for longer than the window. With record it
// keeps the settle record: a new one for new content, and the one another beat removed put back.
func waitDeliverStill(w base.World, ask waitDeliverAsk, j *waitJoined, hash string, record bool) bool {
	now := w.Now().Unix()
	path := j.Base + waitJoinedSettleExt
	rec := waitJoinedSettle(w, j)
	settled, fresh, revised := waitDeliverSettle(rec, hash, now, ask.Window)
	if !record {
		return settled
	}
	if fresh {
		if revised {
			waitJoinedRevise(w, j)
		}
		rec = hash + " " + strconv.FormatInt(now, 10)
	}
	j.settle = rec
	if fresh || waitJoinedRead(w, path) == "" {
		waitJoinedWrite(w, path, rec)
	}
	return settled
}

// waitDeliverCheck asks a check about the bytes of hash and gives why they are not taken; "" when they are.
// With record, bytes the check did not take, because it refused them or could not run, stay refused in this
// process until the file's bytes change: last holds them, and the check is not asked again. A pass is asked again
// every time.
func waitDeliverCheck(last *waitJoinedRefusal, hash string, record bool, check func() string) string {
	if record && last.hash == hash {
		return last.why
	}
	why := check()
	if record {
		*last = waitJoinedRefusal{}
		if why != "" {
			*last = waitJoinedRefusal{hash: hash, why: why}
		}
	}
	return why
}

// waitDeliverHeaderRefusal is why the merge refuses the shard's header; "" when it takes it. The merge's
// check prints its refusal; that text comes back here and is printed nowhere else.
func waitDeliverHeaderRefusal(w base.World, target string, data []byte, axis string) (why string) {
	var out bytes.Buffer
	w.Stdout, w.Stderr = &out, &out
	r := MergeAdvCheckHeader(w, target, data, axis)
	if r.Exit == 0 && r.Status == "" {
		return ""
	}
	if why = r.Values["refused"]; why == "" {
		why = out.String()
	}
	if why = waitDeliverOneLine(why); why == "" {
		why = "the header check gave no reason"
	}
	return why
}

// waitDeliverMarkerRefusal is why the file's marker is not admitted; "" when it is. The file is asked about once, as it
// is spelled: package seal judges the file the system opens for that path, through any link. Asked for by its physical
// path, a file under a state directory that is a link would lie under one of another name, and never be admitted.
func waitDeliverMarkerRefusal(w base.World, target string) string {
	why, err := waitDeliverAdmission(w, target)
	if err != nil {
		return waitDeliverOneLine("the marker's admission could not run: " + err.Error())
	}
	return why
}

// waitDeliverAdmission is waitDeliverMarkerRefusal with a question that could not be answered told apart, as err.
func waitDeliverAdmission(w base.World, target string) (why string, err error) {
	got, err := seal.AdmitMarker(w, []string{target})
	if err != nil {
		return "", err
	}
	if len(got) != 1 {
		return "the marker's admission did not answer for the file", nil
	}
	if got[0].Admitted {
		return "", nil
	}
	if why = waitDeliverOneLine(got[0].Text); why == "" {
		why = "the marker's admission gave no reason"
	}
	return why, nil
}

// waitDeliverOneLine is text on one line, quoted when it holds a byte a terminal could act on.
func waitDeliverOneLine(text string) string {
	return base.ShownName(strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(strings.TrimRight(text, "\n"), "\r", " "), "\n", " "), "\t", " "))
}

// waitJoinedConsume records that a beat consumed the file d says is delivered, and ends the join: the hash of
// the bytes that were judged is written first, then the instant and the settle record go. The count of
// changes stays. The beat's own records of the join are the beat's to remove.
func waitJoinedConsume(w base.World, j *waitJoined, d waitDelivery) {
	if d.Class != WaitClassDelivered || d.Hash == "" {
		return
	}
	waitJoinedWrite(w, j.Base+waitJoinedDeliveredExt, d.Hash)
	waitJoinedDrop(w, j.Base+waitJoinedSinceExt)
	waitJoinedUnsettle(w, j)
}

// waitDeliverTokenName is the marker as a line names it.
func waitDeliverTokenName(ask waitDeliverAsk) string {
	if ask.Token == "" {
		return strings.TrimSuffix(WaitSeatToken, " ")
	}
	return strings.TrimSuffix(ask.Token, " ")
}

// waitDeliverLine is the line that says a path's answer, opening with the word of its class.
func waitDeliverLine(ask waitDeliverAsk, target string, d waitDelivery) string {
	name, shown := waitDeliverTokenName(ask), base.ShownName(target)
	waiting := WaitWordWaiting + "   " + shown + " -- "
	unfinished := WaitWordUnfinished + " " + shown + " -- "
	switch d.Reason {
	case "":
		if d.Consumed {
			return WaitWordDelivered + " " + shown + " -- consumed by a beat, unchanged since"
		}
		return WaitWordDelivered + " " + shown
	case waitDeliverUnarmed:
		return waiting + "no join armed on this path (no stored instant and no " + WaitSinceFlag + ")"
	case waitDeliverAbsent:
		return waiting + "absent or empty"
	case waitDeliverUnchanged:
		return waiting + "last written before this join armed"
	case waitDeliverUnfinished:
		if d.Why != "" {
			return unfinished + d.Why
		}
		return unfinished + "present, last non-blank line is not " + name
	case waitDeliverHeader:
		return unfinished + "ends in " + name + " but the merge would refuse it: " + d.Why
	case waitDeliverSealBroken:
		again := base.EngineCommand(ask.Engine, WaitMarkVerb, waitBeatWord(target), "<step>", "<seat>", "<shard>...", WaitFindingsField+"<n>")
		if ask.Token == WaitRepairToken {
			again = base.EngineCommand(ask.Engine, WaitMarkRepairVerb, waitBeatWord(target), "<pass>")
		}
		return unfinished + "its " + name + " line carries sha= but the file changed after it was marked; its writer marks it again with: " + again
	case waitDeliverRefused:
		return unfinished + "ends in " + name + " but its marker is not admitted: " + d.Why
	case waitDeliverUnsettled:
		return fmt.Sprintf("%s %s -- marker present, settle pending (a beat must see its content unchanged for more than %ds)", WaitWordUnsettled, shown, ask.Window)
	}
	return waiting + "it cannot be read: " + d.Why
}

// waitDeliverRevisedLine is the line under a path whose content changed after its marker was first seen; ""
// when it did not, or when the count is an earlier round's.
func waitDeliverRevisedLine(w base.World, ask waitDeliverAsk, j *waitJoined) string {
	path := j.Base + waitJoinedRevisedExt
	n := waitDeliverCount(waitJoinedRead(w, path))
	if n < 1 || waitJoinedStale(w, path, j.Instant) {
		return ""
	}
	return fmt.Sprintf("%s %d %s -- its content changed %d time(s) after its %s line was first seen: its writer edited a file it had declared final, so read its findings again.",
		WaitWordRevised, n, base.ShownName(j.Target), n, waitDeliverTokenName(ask))
}
