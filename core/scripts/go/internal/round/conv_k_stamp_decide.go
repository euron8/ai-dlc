package round

import (
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// The releases the arms are dated against. A series is held to an arm only when its first pass was opened at or
// after the first commit that installed the arm's release or a later one.
const (
	convKRelease         = "0.663.0" // a review of several files is sharded
	convKSectionsRelease = "0.665.0" // a review of one document with parts is sectioned
	convKSubjectRelease  = "0.735.0" // the requirements series reviews the subject
	convKWideRelease     = "0.738.0" // so does a series of another name over the subject
	convKGroupsRelease   = "0.744.0" // the cross reviewers are one a group
	convKLoneRelease     = "0.952.0" // one cross reviewer reads every part
)

// convKCutoverRelease is the release from which a missing map record is a finding: a pass invoked at or after the
// first install of it, or of a later one, was to be opened by `part dir`, which writes the record.
const convKCutoverRelease = "0.1593.0"

// convKNamedRelease is the release from which a pass that a record rests on owes its `artifact_sha`: a pass invoked at or after the first
// install of it, or of a later one.
const convKNamedRelease = "0.1605.0"

// convKStampRow is one commit that wrote a version into the installed stamp: its committer time in UTC.
type convKStampRow struct{ At, Version string }

// The states of an install history, and of a release looked up in one.
const (
	convKStampOK        = "ok"
	convKStampNoHistory = convWhyNoHistory // no project, no git, or a project in no work tree
	convKStampNoStamp   = convWhyNoStamp   // no commit installed the release or a later one
	convKStampShallow   = "shallow"        // a shallow clone: an earlier install may be out of sight
	convKStampUnread    = "unread"         // the project or its history is there and could not be read: no arm judges on it
)

// convKHistory is the install history of a project.
type convKHistory struct {
	State string // ok, no-history, shallow or unread
	Why   string // why the history is not whole; "" when it is
	Rows  []convKStampRow
}

var convKCommit = regexp.MustCompile(`^C [0-9]+$`)

// convKLogParse reads the history of the version file: a line `C <committer second>` for each commit, and that
// commit's diff after it.
func convKLogParse(log string) []convKStampRow {
	var rows []convKStampRow
	at := ""
	for _, l := range mergeAdvLines([]byte(log)) {
		if convKCommit.MatchString(l) {
			at = ""
			if sec, err := strconv.ParseInt(l[2:], 10, 64); err == nil {
				at = time.Unix(sec, 0).UTC().Format("2006-01-02T15:04:05Z")
			}
			continue
		}
		v, ok := strings.CutPrefix(l, "+version:")
		if !ok || at == "" {
			continue
		}
		if v = convKToken(base.TrimLeftSpaceC(v)); v != "" {
			rows = append(rows, convKStampRow{At: at, Version: v})
		}
	}
	return rows
}

// convKToken is a value up to its first blank.
func convKToken(v string) string {
	for i := 0; i < len(v); i++ {
		if base.IsSpaceC(v[i]) {
			return v[:i]
		}
	}
	return v
}

// convKAtLeast says whether a version is a release or a later one: three numbers, each read from the digits its
// place opens with, a place without any being 0.
func convKAtLeast(version, release string) bool {
	place := func(s string, i int) string {
		parts := strings.Split(s, ".")
		if i >= len(parts) {
			return ""
		}
		n := 0
		for n < len(parts[i]) && base.IsDigitC(parts[i][n]) {
			n++
		}
		return parts[i][:n]
	}
	for i := 0; i < 3; i++ {
		v, r := place(version, i), place(release, i)
		if convNumLess(r, v) {
			return true
		}
		if convNumLess(v, r) {
			return false
		}
	}
	return true
}

// convKFirst is the earliest time a release or a later one was installed; "" when none was.
func convKFirst(rows []convKStampRow, release string) string {
	first := ""
	for _, r := range rows {
		if convKAtLeast(r.Version, release) && (first == "" || r.At < first) {
			first = r.At
		}
	}
	return first
}

var convKTime = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$`)

// convKOpened dates a pass against a stamp: "" when it was invoked at the stamp or after it, else the reason
// word. A time is read in one form, ISO 8601 in UTC to the second.
func convKOpened(at, stamp string) string {
	switch {
	case stamp == "":
		return convWhyNoStamp
	case !convKTime.MatchString(at):
		return convWhyUndated
	case at < stamp:
		return convWhyLegacy
	}
	return ""
}

// convKOwesRecord says whether a pass without a map record was owed one: only a pass invoked at or after the
// cutover's stamp was.
func convKOwesRecord(at, stamp string) bool { return convKOpened(at, stamp) == "" }

// convKLookup is when a history first shows a release or a later one installed, and the state of that answer. A
// shallow history answers with what it shows.
func convKLookup(h convKHistory, release string) (stamp, state string) {
	stamp = convKFirst(h.Rows, release)
	switch {
	case h.State != convKStampOK:
		return stamp, h.State
	case stamp != "":
		return stamp, convKStampOK
	}
	return "", convKStampNoStamp
}
