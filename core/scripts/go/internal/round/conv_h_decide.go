package round

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/prov"
	"ai-dlc/internal/record"
)

// Arm H: a pass whose findings fell before the next pass was repaired, and a repair leaves a record named after
// the pass it answers.

// convHRelease is the release from which the record's exact name is owed.
const convHRelease = "0.733.0"

// The labels a structured repair record carries, each at least once.
var convHLabels = []string{"disposition", "edit", "derivation"}

// convHMissing is the labels a record lacks; none when it is structured.
func convHMissing(record []byte) []string {
	var out []string
	for _, l := range convHLabels {
		if !ConvRepairField(l, record) {
			out = append(out, l)
		}
	}
	return out
}

// convHOwes says whether a pass was provably repaired before the next one: it had a CRITICAL or a MAJOR, and
// the next pass counts fewer of either. A next pass that answers a resolution, a pass that hard-blocked and a
// pass without counts are not judged here.
// A next pass that left the taught placeholder in names no resolution. Only this arm asks that: elsewhere the value
// stands as written, for a record is found by the name at its end.
func convHOwes(p, next convPass) bool {
	if next.Resolves != "" && !prov.Unfilled(next.Resolves) || p.Verdict == convVerdictDivergent {
		return false
	}
	if p.Crit == "" || p.Major == "" || next.Crit == "" || next.Major == "" {
		return false
	}
	had := convNumAtLeast(p.Crit, 1) || convNumAtLeast(p.Major, 1)
	return had && (convNumLess(next.Crit, p.Crit) || convNumLess(next.Major, p.Major))
}

var convHStemForm = regexp.MustCompile(`(?s)^(.*)(pass|p)[0-9]+`)

// convHStem is the artifact part of a pass file's name: what stands before its last pass number, less one dash
// and then one `-adversarial`. "" when the name carries no pass number or nothing stands before it.
func convHStem(name string) string {
	m := convHStemForm.FindStringSubmatch(strings.TrimSuffix(name, ".md"))
	if m == nil {
		return ""
	}
	return strings.TrimSuffix(strings.TrimSuffix(m[1], "-"), "-adversarial")
}

// convHName is the name of the record a pass owes.
func convHName(stem, num string) string { return stem + "-repair-p" + num + ".md" }

// convHNamed says whether a file name is a repair record of any series for pass num.
func convHNamed(name, num string) bool {
	return !strings.HasPrefix(name, ".") && strings.HasSuffix(name, convHName("", num))
}

// convHRecord is one repair record read from disk.
type convHRecord struct {
	Name string
	Data []byte
}

// convHBytes says where a file holds bytes that are not UTF-8 text; "" when it holds none.
func convHBytes(data []byte) string {
	for i, l := range strings.Split(string(data), "\n") {
		if !utf8.ValidString(l) {
			return "line " + convItoa(i+1) + " holds bytes that are not UTF-8 text"
		}
	}
	return ""
}

// convHText says why a repair or deferral record cannot be read one way as text; "" when it can. Such a record
// repairs, links and defers nothing.
func convHText(data []byte) string {
	if why := convHBytes(data); why != "" {
		return why
	}
	for i, l := range strings.Split(string(data), "\n") {
		why := ""
		switch {
		case strings.IndexByte(l, 0) >= 0:
			why = "holds a NUL byte"
		case !convASCII(l):
			why = convHLine(l)
		}
		if why != "" {
			return "line " + convItoa(i+1) + " " + why
		}
	}
	return ""
}

// convHWide is a line with each blank outside ASCII made a space.
func convHWide(l string) string {
	return strings.Map(func(c rune) rune {
		if c >= utf8.RuneSelf && base.IsSpaceEither(c) {
			return ' '
		}
		return c
	}, convElicSpaced(l))
}

// convHLine says why a line that a record's reader acts on turns on the locale; "" for every other line, and for
// prose: a blank outside ASCII ahead of a label or a fence, or in a value that is cut at its blanks, and any letter
// outside ASCII in a word long enough to be a sha.
func convHLine(l string) string {
	const blank = "a blank that is no plain space"
	wide := convHWide(l)
	fence := func(s string) bool {
		s = base.TrimLeftSpaceC(s)
		return strings.HasPrefix(s, "```") || strings.HasPrefix(s, "~~~")
	}
	if fence(wide) && !fence(l) {
		return "opens a code fence behind " + blank
	}
	if strings.HasPrefix(l, "<!-- shard:") && wide != l {
		return "holds " + blank + " in its shard marker"
	}
	if _, tail, ok := strings.Cut(l, " sha256="); ok && strings.Contains(l, "ASSEMBLED: ") && !convASCII(tail) {
		return "holds a character outside ASCII beside its sha256"
	}
	for _, label := range []string{"artifact", "artifact_sha_before", "artifact_sha_after", "source", "disposition", "deferred-to", "edit", "derivation"} {
		if _, ok := record.ConvRepairLabel(wide, label); !ok {
			continue
		}
		value, ok := record.ConvRepairLabel(l, label)
		switch {
		case !ok:
			return "holds " + blank + " ahead of `" + label + "`"
		case label == "edit" || label == "derivation":
		case convHWide(value) != value:
			return "holds " + blank + " in `" + label + "`"
		case strings.HasPrefix(label, "artifact_sha") && convShaWordOdd(value):
			return "holds a character outside ASCII in `" + label + "`"
		}
	}
	return ""
}

// convHPick finds the first structured record; without one, unstructured is the last that is not empty.
func convHPick(records []convHRecord) (structured, unstructured *convHRecord) {
	for i := range records {
		if len(records[i].Data) == 0 {
			continue
		}
		if len(convHMissing(records[i].Data)) == 0 && convHText(records[i].Data) == "" {
			return &records[i], nil
		}
		unstructured = &records[i]
	}
	return nil, unstructured
}

// convHRemedy is what to do about a pass whose only structured record carries another name.
func convHRemedy(stem, foreign, owed string) string {
	if stem != "" {
		if strings.HasPrefix(foreign, stem+"-serial-repair-p") {
			return foreign + " is a lane round's record and keeps its name; write or join round one's own record at " + owed
		}
		if strings.HasPrefix(foreign, stem+"-") {
			return "rename " + foreign + " to " + owed + " if it records this series' repair, and otherwise write this series' own record there"
		}
	}
	return "write this series' own record at " + owed + " and leave " + foreign + " its name, which does not open with this series' own"
}

// The states of a release's stamp in the installed version's history.
const (
	convHStampOK        = "ok"
	convHStampNoHistory = "no-history"
	convHStampNone      = "no-stamp"
	convHStampShallow   = "shallow"
)

// convHTime says whether a text is a UTC time to the second, `YYYY-MM-DDTHH:MM:SSZ`, and nothing else.
func convHTime(s string) bool {
	return len(s) == 20 && s[19] == 'Z' && convSeconds.MatchString(s[:19])
}

// convHDated says whether a rule binds a series. Word is why it cannot be judged, Fault why nothing could be
// asked; with both empty the rule binds. Why says it in words.
type convHDated struct{ Word, Why, Fault string }

// convHDate holds the time a series opened against the commit that installed a release. A history cut short
// binds a series only through a stamp it does show, at or before the opening.
func convHDate(release, at, stamp, state string) convHDated {
	switch state {
	case convHStampOK:
		if !convHTime(stamp) {
			return convHDated{Fault: fmt.Sprintf("the stamp of %s reads %q, which is no UTC time", release, stamp)}
		}
	case convHStampShallow:
		if !convHTime(stamp) || !convHTime(at) || at < stamp {
			return convHDated{Word: convWhyNoHistory, Why: "the installed version's history is cut short, so the first install of " + release + " or later cannot be dated"}
		}
	case convHStampNoHistory:
		return convHDated{Word: convWhyNoHistory, Why: "no history of the installed version can be read, so " + release + " is not owed yet"}
	case convKStampUnread:
		return convHDated{Fault: "the installed version's history cannot be read, so " + release + " cannot be dated"}
	case convHStampNone:
		return convHDated{Word: convWhyNoStamp, Why: "no commit installs " + release + " or later, so it is not owed yet"}
	default:
		return convHDated{Fault: fmt.Sprintf("the stamp of %s has the unknown state %q", release, state)}
	}
	if !convHTime(at) {
		return convHDated{Word: convWhyUndated, Why: fmt.Sprintf("the series' first pass has no UTC invoked_at to the second (%q) to hold against %s", at, stamp)}
	}
	if at < stamp {
		return convHDated{Word: convWhyLegacy, Why: "the series opened (" + at + ") before " + release + " was installed (" + stamp + ")"}
	}
	return convHDated{Why: "the series opened (" + at + ") once " + release + " was installed (" + stamp + ")"}
}
