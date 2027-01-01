package round

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// Two passes may write one file in two forms, a bare sha256 or its stem in a list. Where everything that a record compares is known (convInside)
// it is judged by the file; where anything is not, it is judged by the text, as the functions beside these do.

// convKnown is an artifact sha value of which everything is known: the shas that it gives each file, by the file's place.
type convKnown map[string]map[string]bool

// convSame says whether two known values are the same files with the same bytes.
func convSame(a, b convKnown) bool {
	return maps.EqualFunc(a, b, maps.Equal[map[string]bool, map[string]bool])
}

// convSharesSha says whether two values hold one sha256 in common.
func convSharesSha(a, b string) bool {
	for _, p := range convCutPairs(a) {
		for _, q := range convCutPairs(b) {
			if p.Sha == q.Sha {
				return true
			}
		}
	}
	return false
}

// convWhole is the words of a value when each of them holds a whole sha256; nil when one does not, and for none.
func convWhole(value string) []mergeAdvDerivePair {
	pairs := convCutPairs(value)
	if len(pairs) != len(base.FieldsAwk(value)) {
		return nil
	}
	return pairs
}

// convCounted says whether a record's count after the change is filled in. Its sha is when it is a value of whole words (convWhole).
func convCounted(f convRecordFacts) bool { return f.BytesAfter != "" && !f.bytesPending() }

// convInsideOf is a record everything of which is known.
type convInsideOf struct {
	After   convKnown         // what it says the artifact became, by its own `artifact:`
	Was     convKnown         // what the resolved pass reviewed
	Next    convKnown         // what the pass that declares it reviewed; nil when none does
	Earlier map[int]convKnown // for a revert: the passes before the resolved one that hold a sha of After
}

// back is the newest pass that a revert goes back to: it reviewed what the record says the artifact became, and other bytes than the
// resolved pass. -1 for none.
func (in convInsideOf) back() int {
	at := -1
	for i, p := range in.Earlier {
		if i > at && convSame(p, in.After) && !convSame(p, in.Was) {
			at = i
		}
	}
	return at
}

// leaves says whether the after value leaves out a file that the resolved pass reviewed. Everything known is there, so that file is too.
func (in convInsideOf) leaves() bool {
	for file := range in.Was {
		if in.After[file] == nil {
			return true
		}
	}
	return false
}

// strange is a file that the after value gives the sha another file had when the resolved pass reviewed it, and that other file, which the
// after value leaves out; "" for none. Where it names both, the one may have been cut down to the bytes of the other.
func (in convInsideOf) strange() (file, other string) {
	for _, file := range convFiles(in.After) {
		for sha := range in.After[file] {
			for _, other := range convFiles(in.Was) {
				if other != file && in.After[other] == nil && in.Was[other][sha] && !in.Was[file][sha] {
					return file, other
				}
			}
		}
	}
	return "", ""
}

// untouched is the files that the after value leaves out, where each that it names has the sha it was reviewed with; nil where one has not. A
// file that was not reviewed is a change of its own, but no cut.
func (in convInsideOf) untouched(kind string) []string {
	for file, shas := range in.After {
		if in.Was[file] == nil && kind == "CUT_SCOPE" {
			continue
		}
		if !maps.Equal(shas, in.Was[file]) {
			return nil
		}
	}
	return slices.DeleteFunc(convFiles(in.Was), func(file string) bool { return in.After[file] != nil })
}

// convUntouched says why a record for the last pass shows no change: no reviewed file that it names has another
// sha, and what it leaves out is as it was reviewed.
func convUntouched(f convRecordFacts, left []string, pass string) string {
	var out []string
	for _, file := range left {
		out = append(out, base.ShownName(file))
	}
	names, what := strings.Join(out, " and "), "make the change"
	if f.Kind == "CUT_SCOPE" {
		what = "make the cut"
	}
	return fmt.Sprintf("it declares %s and nothing changed: no reviewed file that its artifact_sha_after names has another sha than %s reviewed, and it leaves out %s, still there with the bytes reviewed. Fix: %s; then write artifact_sha_after whole from disk, %s too, `<stem>@<sha256>` for each reviewed file that is still there, and its byte count.",
		f.Kind, pass, names, what, names)
}

// convFiles is the files of a value, in order.
func convFiles(v convKnown) []string { return slices.Sorted(maps.Keys(v)) }

// convFilesShown is the files of a value as a message names them.
func convFilesShown(v convKnown) string {
	var out []string
	for _, file := range convFiles(v) {
		out = append(out, base.ShownName(file))
	}
	return strings.Join(out, " and ")
}

// convInsideRefused says why a record that the text takes does not stand by the file; "" when it does. last says that the resolved pass is the
// last one, newest is the name of that, next the name of the pass after the resolved one and dir where that stands.
func convInsideRefused(f convRecordFacts, in convInsideOf, pass, next, dir, newest string, last bool) string {
	unchanged := convSame(in.After, in.Was)
	file, other := in.strange()
	switch {
	case f.Kind == "REVERT_REPAIR" && in.back() < 0 && !unchanged:
		var had []string
		for _, i := range slices.Sorted(maps.Keys(in.Earlier)) {
			had = append(had, convFilesShown(in.Earlier[i]))
		}
		return fmt.Sprintf("it declares REVERT_REPAIR, its `artifact:` line and artifact_sha_after name %s, and the passes before %s that hold that sha reviewed it of %s. A revert gives a file back the bytes an earlier pass reviewed of that same file. Fix: resolve it again in that record as another kind that `"+ConvergeKindsVerb+"` prints as RUNNABLE, with the after fields as they are ("+ConvKindChosen+").",
			convFilesShown(in.After), pass, strings.Join(slices.Compact(had), " and "))
	case f.Kind == "CUT_SCOPE" && unchanged && !last:
		return fmt.Sprintf("it declares CUT_SCOPE and nothing was cut: its artifact_sha_after names the bytes %s itself reviewed. Fix: %sremove the scope, then write the new sha and the byte count; or cut or revert now and record that for %s.", pass, convInsideAside(in, next, dir), newest)
	case f.Kind == "CUT_SCOPE" && other != "" && (in.Next == nil || convSame(in.After, in.Next)):
		// The pass that declares it names the wrong file too, or there is none, so the line alone mends nothing.
		aside := ""
		if in.Next != nil {
			aside = "move " + next + ", whose own `artifact:` line names " + base.ShownName(file) + " too, out of " + dir + "/ into a subdirectory; "
		}
		return fmt.Sprintf("its `artifact:` line names %s, and its artifact_sha_after is the sha of %s as %s reviewed it. Fix: %sremove the scope from each file that %s reviewed and that still holds it; then write artifact_sha_after whole from disk, `<stem>@<sha256>` for each of those files that is still there, and its byte count.",
			base.ShownName(file), base.ShownName(other), pass, aside, pass)
	case unchanged && f.Kind == "REVERT_REPAIR" && !last:
		return fmt.Sprintf("it declares REVERT_REPAIR and restored nothing: its artifact_sha_after names the bytes %s itself reviewed. Fix: %srestore the bytes of an earlier pass that reviewed other ones, or cut, and record that for %s; or do that now and record that for %s.",
			pass, convInsideAside(in, next, dir), pass, newest)
	case unchanged && (convUnchecked(f.Kind) || f.Kind == "REOPEN_AFTER_MET"):
		fix := "change what is under review, then write the new sha"
		if f.Kind == "REOPEN_AFTER_MET" {
			fix = "write the sha of the amended bytes, or drop the record when nothing was amended"
		}
		return fmt.Sprintf("it declares %s and the artifact did not change: its artifact_sha_after names the bytes %s reviewed, in another form (artifact_sha_before=%s, artifact_sha_after=%s). Fix: %s%s.",
			f.Kind, pass, convOr(f.ShaBefore, "<none>"), f.ShaAfter, convInsideAside(in, next, dir), fix)
	case in.Next != nil && !convSame(in.After, in.Next):
		fix := "write `artifact: " + convFilesShown(in.Next) + "` in the record, the file that " + next + " reviewed"
		if len(in.Next) > 1 {
			fix = "write in the record the `artifact:` line that " + next + " has"
		}
		if f.Kind == "CUT_SCOPE" {
			fix += ", and remove the scope from each file that " + pass + " reviewed and that still holds it"
		}
		whose := ""
		if other != "" {
			whose = ", and that sha is the one " + base.ShownName(other) + " had when " + pass + " reviewed it"
		}
		return fmt.Sprintf("%s declares it and reviewed %s, and the record's `artifact:` line and artifact_sha_after name %s%s. Fix: %s.", next, convFilesShown(in.Next), convFilesShown(in.After), whose, fix)
	}
	return ""
}

// convInsideAside is the step that sets the later pass aside where it read the unchanged bytes too; else "".
func convInsideAside(in convInsideOf, next, dir string) string {
	if in.Next == nil || !convSame(in.Next, in.Was) {
		return ""
	}
	return "move " + next + ", which reviewed those bytes too, out of " + dir + "/ into a subdirectory; then "
}

// convAfterAs is a record with its artifact_sha_after written in another form.
func convAfterAs(data []byte, value string) []byte {
	const key = "artifact_sha_after:"
	lines, in := strings.Split(string(data), "\n"), false
	for i, l := range lines {
		if strings.Contains(l, convRecordOpen) {
			in = true
		}
		if in && strings.HasPrefix(l, key) {
			lines[i] = key + " " + value
			break
		}
	}
	return []byte(strings.Join(lines, "\n"))
}
