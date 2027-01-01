package round

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// Whether the change a release record claims was made. It is asked of the newest release over the ceiling, and of a CUT_SCOPE or
// REVERT_REPAIR record for the last pass that would resolve a stop.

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

// convTakesPending says whether a record of a kind may be written before its change is made.
func convTakesPending(kind string) bool {
	return kind == "CHANGE_APPROACH" || kind == "CUT_SCOPE" || kind == "REVERT_REPAIR"
}

// convMadePending says whether a record for the last pass stands before its change is made: the word PENDING alone, on a kind that
// takes it.
func convMadePending(f convRecordFacts) bool {
	return convTakesPending(f.Kind) && f.RawAfter == convPending && (f.RawBytesAfter == convPending || !f.bytesPending())
}

// convMadeFile is a file a stem names, as it is on disk.
type convMadeFile struct {
	At    string // its place, one for each file whatever it is called; "" when it is nowhere
	Guess bool   // no earlier pass says that this is the file it reviewed
	There bool
	Bad   string // why it could not be looked for or read
	Fix   string // with Bad: what lifts it, "" for convMadeCorrect
	Sha   string
	Size  int
}

type convMadeIn struct {
	Pass            string // the resolved pass's file name
	Reviewed, After []convMadePair
	Revert          bool   // the record is a revert
	Cut             bool   // the record shows its cut by the two counts
	Was             string // with Cut: the bytes the pass reviewed
}

// convMadePair is one sha of a list with the file its stem names.
type convMadePair struct {
	Stem, Sha string
	File      convMadeFile
}

// key is what the two lists are matched by: the file, for one may be written as a bare sha in one list and under a stem in the other. A
// stem that names no file stands for itself.
func (p convMadePair) key() string {
	if p.File.At != "" {
		return p.File.At
	}
	return p.Stem
}

// convMadeKeys is the shas each file of a list has there: one, but where a list gives a file two.
func convMadeKeys(list []convMadePair) map[string]map[string]bool {
	keys := map[string]map[string]bool{}
	for _, p := range list {
		if keys[p.key()] == nil {
			keys[p.key()] = map[string]bool{}
		}
		keys[p.key()][p.Sha] = true
	}
	return keys
}

// convMadeSize is how many bytes the files of a list hold, each file once however often the list names it.
func convMadeSize(list []convMadePair) (total int) {
	counted := map[string]bool{}
	for _, p := range list {
		if !counted[p.key()] {
			total += p.File.Size
		}
		counted[p.key()] = true
	}
	return total
}

// convMadeAlike says whether two lists name the same files with the same shas, however they are written.
func convMadeAlike(a, b []convMadePair) bool {
	return len(a) > 0 && maps.EqualFunc(convMadeKeys(a), convMadeKeys(b), maps.Equal[map[string]bool, map[string]bool])
}

// convMadeStill says whether the files of after are those that were reviewed, each with a sha it had there, so that nothing changed.
func convMadeStill(reviewed, after []convMadePair) bool {
	return len(after) > 0 && maps.EqualFunc(convMadeKeys(reviewed), convMadeKeys(after), func(was, now map[string]bool) bool {
		for sha := range now {
			if !was[sha] {
				return false
			}
		}
		return true
	})
}

// convMadeUntold says whether a revert leaves a file unsettled: the resolved pass reviewed it, and which file the earlier pass reviewed is
// only a guess, so that the file may be the very one to keep.
func convMadeUntold(in convMadeIn) bool {
	if !in.Revert || !slices.ContainsFunc(in.After, func(p convMadePair) bool { return p.File.Guess }) {
		return false
	}
	after := convMadeKeys(in.After)
	return slices.ContainsFunc(in.Reviewed, func(p convMadePair) bool {
		_, named := after[p.key()]
		return !named && p.File.There
	})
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
// artifact could not be looked at, so that nothing was compared, and where a removal must not be offered.
func convMadeLast(in convMadeIn) (why, fix string) {
	if why, fix = convMadeCompare(in); why != "" && fix == "" && convMadeUntold(in) {
		fix = convMadeKeep
	}
	return why, fix
}

func convMadeCompare(in convMadeIn) (why, fix string) {
	if len(in.After) == 0 {
		return "its artifact_sha_after names no sha256", ""
	}
	named := map[string]bool{}
	for _, p := range in.After {
		f, name := p.File, convMadeName(p.Stem)
		switch {
		case f.Bad != "":
			return name + " cannot be read (" + f.Bad + ")", convOr(f.Fix, convMadeCorrect)
		case !f.There:
			return "no readable file is found for " + name, convMadeCorrect
		case f.Sha != p.Sha:
			return fmt.Sprintf("artifact_sha_after says %s is %s, and on disk it is %s", name, p.Sha, f.Sha), ""
		}
		named[p.key()] = true
	}
	for _, p := range in.Reviewed {
		if named[p.key()] {
			continue
		}
		f, name := p.File, convMadeName(p.Stem)
		if f.Bad != "" {
			return name + ", which artifact_sha_after leaves out, cannot be looked for (" + f.Bad + ")", convOr(f.Fix, convMadeCorrect)
		}
		if f.There {
			return "artifact_sha_after leaves out " + name + ", which " + in.Pass + " reviewed and which is still there", ""
		}
	}
	if convMadeStill(in.Reviewed, in.After) {
		return "the artifact on disk still holds the bytes " + in.Pass + " reviewed", ""
	}
	if in.Cut {
		return convMadeFell(in.Was, convItoa(convMadeSize(in.After))), ""
	}
	return "", ""
}

// convMadeNext is what the pass after the resolved one read, compared by file (convMadeAlike).
type convMadeNext struct {
	After  bool   // what the record says the artifact became
	Before bool   // what the resolved pass reviewed
	Back   string // the artifact sha of a pass before the resolved one that reviewed the same, as that pass writes it; else ""
}

// convMadeEarlier says why the pass after an earlier one did not read what the record for that one says the artifact became. The
// next pass names its sha.
func convMadeEarlier(f convRecordFacts, pass, next convPass, read convMadeNext) string {
	switch {
	case !read.After:
		return fmt.Sprintf("artifact_sha_after is %s, and %s reviewed %s", convOr(f.ShaAfter, "<none>"), convBase(next.File), next.Sha)
	case read.Before && (f.Kind != "REVERT_REPAIR" || f.ShaAfter != next.Sha):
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

// convMadeRestore is the order in which a revert recorded for the last pass is made.
const convMadeRestore = "write PENDING alone in both after fields and dispatch the restore the record authorizes, which also removes a file only where the resolved pass reviewed it and the earlier pass did not; once the files are back, write that pass's whole artifact_sha as artifact_sha_after and the byte count (wc -c) as artifact_bytes_after"

// ConvKindChosen says whose choice a changed kind is, and what the record cites for it.
const ConvKindChosen = "a changed kind is the operator's choice and is settled first: that same record then cites either a new timed decision, under a new id, that recommends that kind, or operator words that name it"

// convMadeOther is the way out that restores nothing, for a revert that cannot hold.
const convMadeOther = "resolve it again in that record as a kind other than REVERT_REPAIR that `" + ConvergeKindsVerb + "` prints as RUNNABLE, with PENDING alone in both after fields where the kind takes it (" + ConvKindChosen + ")"

// ConvRevertStill is the way out for a file that a command of the step writes again after every restore. It stands wherever a restore
// is offered: in the fix below, and in the denial of a stop whose kinds name one.
const ConvRevertStill = "If a file still differs once the restore and the commands the step runs after it are done, " + convMadeOther

// convMadeRevert is the fix for a revert recorded for the last pass.
const convMadeRevert = convMadeRestore + ". " + ConvRevertStill

// convMadeKeep is the fix for a revert where a file may be the very one to keep: it removes nothing.
const convMadeKeep = "remove no file: which file artifact_sha_after stands for cannot be told, for no earlier pass that reviewed that sha names in its `artifact:` a file that is there. Write PENDING alone in both after fields and dispatch the restore of the file that `artifact:` names, with the bytes that pass reviewed; then write both after fields again as they were. Where that cannot be done, " + convMadeOther

// convMadeTwoFiles is the fix for a revert to a sha that two earlier passes reviewed in two files.
const convMadeTwoFiles = "remove no file, and " + convMadeOther

// convMadeNoBefore answers a revert that says nowhere which bytes it starts from, so that nothing could be compared.
func convMadeNoBefore(pass string) (why, fix string) {
	return pass + " names no artifact_sha and the record no artifact_sha_before, so nothing says which bytes the revert starts from",
		"write artifact_sha_before, the sha256 of what " + pass + " reviewed: while the restore has not run, take it from the artifact on disk (`shasum -a 256 <file>`); once it has, from the commit that held those bytes (`git show <commit>:<file> | shasum -a 256`). Where neither holds them, " + convMadeOther
}

// convUnnamed says of a pass that a record rests on that it owes an artifact_sha and names none.
func convUnnamed(p convPass, stamp string) string {
	return fmt.Sprintf("%s names no `artifact_sha`, and it was invoked (%s) once %s was installed (%s), so the record cannot be compared with the bytes that pass reviewed",
		convBase(p.File), p.At, convKNamedRelease, stamp)
}

// convShaOf is the artifact_sha that a map record's files make, in the form the pass takes: one bare sha256 for a document, and a pair for
// each stem of the subject. "" for a record of the other kind, and for one that gives no such value.
func convShaOf(rec record.PartMapRecord, subject bool) string {
	if !subject {
		if rec.Kind != record.PartMapDocument || len(rec.Files) != 1 {
			return ""
		}
		return convKOneSHA(rec.Files[0].SHA256)
	}
	if rec.Kind != record.PartMapSubject || len(rec.Files) < 2 {
		return ""
	}
	var pairs []string
	for _, f := range rec.Files {
		sha := convKOneSHA(f.SHA256)
		if sha == "" || f.Stem == "" {
			return ""
		}
		pairs = append(pairs, f.Stem+"@"+sha)
	}
	return strings.Join(pairs, " ")
}

// The commands that print the sha256 of a reviewed file: as it is on disk, and as a commit holds it.
const (
	convShaOnDisk   = "shasum -a 256 <file> | cut -d' ' -f1"
	convShaInCommit = "git show <commit>:<file> | shasum -a 256 | cut -d' ' -f1"
)

// convUnnamedFix is how a pass comes to name the bytes it reviewed. value is what the map record at says they were when the pass was
// opened, "" for none. Each source stands under its own condition, and where none holds no value is put in.
func convUnnamedFix(pass, value, at string) string {
	shown := base.ShownName(pass)
	sources := "put into the block of " + shown + " the line `artifact_sha: <sha256>`: the value "
	if value != "" {
		sources = "put into the block of " + shown + " the line `artifact_sha: " + value + "`, the sha that " + base.ShownName(at) +
			" names, only if nothing wrote the artifact between the opening of that pass and its review; else the value "
	}
	return sources + "that `" + convShaOnDisk + "` prints, only if nothing has written the file since that pass ran; else the one that `" + convShaInCommit +
		"` prints for the commit that holds the bytes it reviewed (a pass over two or more files takes `<stem>@<sha256>` for each, with a space between). Then run `" +
		WaitCommand(WaitMarkVerb, base.ShellWord(pass), "<step>", "adversary", "none", WaitFindingsField+"<n>") + "` again, for the edit breaks the seal of its closing line. " +
		"A value put in whose condition does not hold is taken out again. Where none of the three holds, put no value in and ask the operator, who alone may choose RESTART_CYCLE: " +
		"the passes of the series go to an archive, the hard block and the count of releases go with them, and no command checks that record afterwards"
}

// convMadeSame answers a revert for the pass at idx that goes back to the very bytes that pass reviewed, which the two lists, before and
// after, may write in two forms: restoring them changes nothing. The fix names the newest earlier pass that reviewed other bytes, where
// there is one.
func convMadeSame(passes []convPass, idx int, before, after string) (why, fix string) {
	why = "the earlier pass it goes back to reviewed the same bytes as " + convBase(passes[idx].File)
	for i := idx - 1; i >= 0; i-- {
		if p := passes[i]; p.Sha != "" && p.Sha != before && p.Sha != after {
			return why, fmt.Sprintf("go back to %s instead, which reviewed other bytes, artifact_sha %s: %s. Or %s", convBase(p.File), p.Sha, convMadeRestore, convMadeOther)
		}
	}
	return why, convMadeOther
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
	case kind == "REVERT_REPAIR":
		return convMadeRevert
	}
	return "resolve it again in that record as CUT_SCOPE, with artifact_bytes_before filled in and PENDING alone in both after fields, and dispatch that cut (" + ConvKindChosen + "); where the change was made, " + again
}

// convCeilingOver says whether a series was released more often than the ceiling, the last pass not closing it.
func convCeilingOver(releases int, ceiling, lastVerdict string) bool {
	return convNumGreater(releases, ceiling) && lastVerdict != convVerdictMet
}
