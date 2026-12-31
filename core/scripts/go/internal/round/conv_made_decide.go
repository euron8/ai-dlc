package round

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// Whether the change a release record claims was made. It is asked of the newest release over the ceiling, and of a CUT_SCOPE record for
// the last pass that would resolve a stop.

// convRelease is one record as it is counted.
type convRelease struct {
	Rec string
	At  int // the pass it resolves
	A   convRecordAnswer
}

// convNewest is the releases that can decide the ceiling: those for the newest pass that has one, a record refused though a looser
// reading takes it among them.
func convNewest(all []convRelease) []convRelease {
	var out []convRelease
	for _, one := range all {
		if len(out) > 0 && one.At < out[0].At {
			continue
		}
		if len(out) > 0 && one.At > out[0].At {
			out = nil
		}
		out = append(out, one)
	}
	return out
}

// convMadePending says whether a record for the last pass stands before its change is made: the word PENDING alone, on a kind that
// takes it.
func convMadePending(f convRecordFacts) bool {
	return (f.Kind == "CHANGE_APPROACH" || f.Kind == "CUT_SCOPE") && f.RawAfter == convPending && (f.RawBytesAfter == convPending || !f.bytesPending())
}

// convMadeFile is a file a stem names, as it is on disk.
type convMadeFile struct {
	There bool
	Bad   string // why it could not be looked for or read
	Fix   string // with Bad: what lifts it, "" for convMadeCorrect
	Sha   string
	Size  int
}

type convMadeIn struct {
	Pass            string // the resolved pass's file name
	Reviewed, After []mergeAdvDerivePair
	Disk            map[string]convMadeFile // each stem of either list
	Cut             bool                    // the record shows its cut by the two counts
	Was             string                  // with Cut: the bytes the pass reviewed
}

func convMadeName(stem string) string {
	if stem == "-" {
		return "the artifact"
	}
	return base.ShownName(stem)
}

const convMadeCorrect = "correct `artifact:` in the record so that it names what is under review, or make the file readable"

// convMadeRefused cuts why a record is refused into the reason and its fix.
func convMadeRefused(rec, why string) (reason, fix string) {
	reason, fix, _ = strings.Cut(strings.TrimPrefix(why, rec+": "), ". Fix: ")
	return "the record is refused as it is written, for " + reason, strings.TrimSuffix(fix, ".")
}

// convMadeLast says why the artifact on disk is not what a record for the last pass says it became; "" when it is. fix is set where the
// artifact could not be looked at, so that nothing was compared.
func convMadeLast(in convMadeIn) (why, fix string) {
	if len(in.After) == 0 {
		return "its artifact_sha_after names no sha256", ""
	}
	was, named, total := map[string]string{}, map[string]bool{}, 0
	for _, p := range in.Reviewed {
		was[p.Stem] = p.Sha
	}
	moved := len(in.Reviewed) == 0
	for _, p := range in.After {
		f, name := in.Disk[p.Stem], convMadeName(p.Stem)
		switch {
		case f.Bad != "":
			return name + " cannot be read (" + f.Bad + ")", convOr(f.Fix, convMadeCorrect)
		case !f.There:
			return "no readable file is found for " + name, convMadeCorrect
		case f.Sha != p.Sha:
			return fmt.Sprintf("artifact_sha_after says %s is %s, and on disk it is %s", name, p.Sha, f.Sha), ""
		}
		if !named[p.Stem] {
			total += f.Size
		}
		named[p.Stem] = true
		moved = moved || was[p.Stem] != p.Sha
	}
	for _, p := range in.Reviewed {
		if named[p.Stem] {
			continue
		}
		f, name := in.Disk[p.Stem], convMadeName(p.Stem)
		if f.Bad != "" {
			return name + ", which artifact_sha_after leaves out, cannot be looked for (" + f.Bad + ")", convOr(f.Fix, convMadeCorrect)
		}
		if f.There {
			return "artifact_sha_after leaves out " + name + ", which " + in.Pass + " reviewed and which is still there", ""
		}
		moved = true
	}
	if !moved {
		return "the artifact on disk still holds the bytes " + in.Pass + " reviewed", ""
	}
	if in.Cut {
		return convMadeFell(in.Was, convItoa(total)), ""
	}
	return "", ""
}

// convMadeEarlier says why the pass after an earlier one did not read what the record for that one says the artifact became. A next
// pass with no sha is not compared.
func convMadeEarlier(f convRecordFacts, pass, next convPass) string {
	switch {
	case next.Sha == "":
	case f.ShaAfter != next.Sha:
		return fmt.Sprintf("artifact_sha_after is %s, and %s reviewed %s", convOr(f.ShaAfter, "<none>"), convBase(next.File), next.Sha)
	case f.Kind != "REVERT_REPAIR" && next.Sha == pass.Sha:
		return fmt.Sprintf("%s reviewed the same bytes as %s", convBase(next.File), convBase(pass.File))
	}
	return ""
}

// convMadeFell says why a cut's bytes did not fall; "" when they did.
func convMadeFell(was, now string) string {
	if convNumLess(now, was) {
		return ""
	}
	return fmt.Sprintf("the artifact is %s bytes after the change and was %s bytes before it", now, was)
}

// convMadeFix is what is to be done about a newest release whose change was not made. last is the last pass's file name; next is the
// pass after the resolved one, "" when that is the last.
func convMadeFix(kind, pass, next, last string) string {
	const again = "write artifact_sha_after and artifact_bytes_after again from the files on disk"
	switch {
	case next != "":
		return fmt.Sprintf("where the artifact changed between %s and %s as the record says, write in the record the artifact_sha of %s as artifact_sha_after, and the byte count of what it reviewed; else cut or revert now and record that for %s", pass, next, next, last)
	case kind == "CUT_SCOPE":
		return "write PENDING alone in both after fields and dispatch the cut the record authorizes, or make the cut; where the artifact moved after the record was filled in, " + again
	}
	return "resolve it again in that record as CUT_SCOPE, with artifact_bytes_before filled in and PENDING alone in both after fields, and dispatch that cut (a decision that `timed_decision:` cites must then recommend CUT_SCOPE); where the change was made, " + again
}

// convCeilingOver says whether a series was released more often than the ceiling, the last pass not closing it.
func convCeilingOver(releases int, ceiling, lastVerdict string) bool {
	return convNumGreater(releases, ceiling) && lastVerdict != convVerdictMet
}
