package round

import (
	"slices"
	"sort"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/prov"
	"ai-dlc/internal/record"
)

// convKManifestName is the requirements subject's manifest, in a sprint's directory.
const convKManifestName = "requirements-subject" + ".md"

// convKMapName is the directory a pass was opened in, below its sprint's shard directory: the artifact's name and
// the pass file's number, read as decimal. "" for a file whose name carries no number.
func convKMapName(artifact, pass string) string {
	all := convPassToken.FindAllString(strings.TrimSuffix(pass, ".md"), -1)
	if len(all) == 0 {
		return ""
	}
	n := "-p" + mergeAdvNumber(strings.TrimLeft(all[len(all)-1], "pas"))
	name := strings.TrimSuffix(artifact, ".md")
	switch name {
	case strings.TrimSuffix(convKManifestName, ".md"):
		name = "requirements"
	case "carry-over-evaluation":
		name = "coe"
	}
	return name + n
}

// convKIDKeys is the keys of a shard id list, numbers without leading zeros, each once, sorted: a word counts
// when what stands between its first `=` and the next opens as a dispatch id does and goes on.
func convKIDKeys(ids string) []string {
	seen := map[string]bool{}
	var keys []string
	for _, word := range base.FieldsAwk(ids) {
		key, id, ok := strings.Cut(word, "=")
		if !ok {
			continue
		}
		id, _, _ = strings.Cut(id, "=")
		for _, p := range ConvDispatchIDPrefixes {
			if len(id) > len(p) && strings.HasPrefix(id, p) {
				if convDigits(key) {
					key = mergeAdvNumber(key)
				}
				if !seen[key] {
					seen[key] = true
					keys = append(keys, key)
				}
				break
			}
		}
	}
	sort.Strings(keys)
	return keys
}

// convKHasIDs says whether a pass carries a shard's dispatch id under a key.
func convKHasIDs(ids string) bool {
	for _, k := range convKIDKeys(ids) {
		if k != "" {
			return true
		}
	}
	return false
}

// convKOneSHA is the sha256 a value's first word is, A to F lowered; "" when it is none.
func convKOneSHA(v string) string {
	if v = base.LowerASCII(convKToken(v)); mergeAdvSubjHex.MatchString(v) {
		return v
	}
	return ""
}

// convKPairs is a pass's `<stem>=<sha>` list, the separator `=` or `@`; a stem named twice keeps its first sha.
func convKPairs(v string) map[string]string {
	pairs := map[string]string{}
	for _, word := range base.FieldsAwk(v) {
		i := strings.IndexAny(word, "=@")
		if i < 0 {
			continue
		}
		stem, sha := word[:i], base.LowerASCII(word[i+1:])
		if j := strings.IndexAny(sha, "=@"); j >= 0 {
			sha = sha[:j]
		}
		if _, twice := pairs[stem]; !twice {
			pairs[stem] = sha
		}
	}
	return pairs
}

// convKOrdinal is the number a map row or a cross group opens with, without leading zeros.
func convKOrdinal(line string) (string, bool) {
	n, _, ok := strings.Cut(line, "\t")
	if !ok || !convDigits(n) {
		return "", false
	}
	return mergeAdvNumber(n), true
}

// convKRecordFault says what makes a parsed map record no record of a map: a map or a serial answer names the
// files it was made from, each with its sha256, and a subject's map numbers its parts and its groups.
func convKRecordFault(rec record.PartMapRecord) string {
	if rec.Answer != record.PartMapSerial && rec.Answer != record.PartMapMapped {
		return ""
	}
	if len(rec.Files) == 0 || (rec.Kind == record.PartMapDocument && len(rec.Files) != 1) {
		return "it names " + convItoa(len(rec.Files)) + " files for a " + rec.Kind + "'s map"
	}
	for _, f := range rec.Files {
		if !mergeAdvSubjHex.MatchString(f.SHA256) {
			return "it gives no sha256 for " + convOr(f.Path, "a file")
		}
		if rec.Kind == record.PartMapSubject && f.Stem == "" {
			return "it gives no stem for " + convOr(f.Path, "a file")
		}
	}
	if rec.Kind != record.PartMapSubject {
		return ""
	}
	for _, l := range append(append([]string(nil), rec.Rows...), rec.Cross...) {
		if _, ok := convKOrdinal(l); !ok {
			return "a row opens with no ordinal: '" + l + "'"
		}
	}
	return ""
}

// convKRecordSkip says why a sound map record cannot be set against a pass: a reason word and the sentence, ""
// when it can. kind is what the pass reviewed; sha is the pass's artifact_sha value.
func convKRecordSkip(rec record.PartMapRecord, kind, sha string) (word, why string) {
	switch {
	case rec.Kind != kind:
		return convWhyAmbiguous, "its map record is about a " + rec.Kind + " and the pass reviewed a " + kind
	case rec.Answer == record.PartMapUnmapped:
		return convWhyUnreadable, "the subject had no manifest when the pass was opened, so no map was made"
	case rec.Answer == record.PartMapUnread:
		return convWhyUnreadable, "the artifact could not be mapped when the pass was opened (" + rec.Reason + ")"
	case kind == record.PartMapDocument:
		one := convKOneSHA(sha)
		if one == "" {
			return convWhyUnreadable, "its artifact_sha ('" + sha + "') is not one sha256, so the bytes it reviewed cannot be named"
		}
		if one != rec.Files[0].SHA256 {
			return convWhyBytesMoved, "the pass was opened over " + rec.Files[0].SHA256 + " and notarized " + one
		}
		return "", ""
	}
	pairs, moved := convKPairs(sha), ""
	for _, f := range rec.Files {
		if pairs[f.Stem] != f.SHA256 {
			moved += " " + f.Stem
		}
	}
	if moved != "" {
		return convWhyBytesMoved, "the bytes the pass notarized are not those it was opened over, for" + moved
	}
	return "", ""
}

// convKShape is how a subject pass's shard keys stand to the subject's map.
type convKShape int

const (
	convKShapeRight  convKShape = iota
	convKShapeSerial            // the subject is one part and the pass carries shard ids
	convKShapeLone              // the parts and one cross reviewer, where the map has several groups
	convKShapeOther             // any other set
)

// convKShapeOf sets the keys of a pass's shard ids against a subject's map: every part, and `cross` where the
// parts make one group or `cross-1` to `cross-<G>` where they make G. want is the set it was held to.
func convKShapeOf(rec record.PartMapRecord, keys []string) (shape convKShape, want []string) {
	if rec.Answer == record.PartMapSerial {
		if len(keys) > 0 {
			return convKShapeSerial, nil
		}
		return convKShapeRight, nil
	}
	set := func(cross ...string) []string {
		seen := map[string]bool{}
		var out []string
		for _, l := range rec.Rows {
			if n, ok := convKOrdinal(l); ok && !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
		out = append(out, cross...)
		sort.Strings(out)
		return out
	}
	lone := set("cross")
	want = lone
	if len(rec.Cross) != 1 {
		var cross []string
		for i := range rec.Cross {
			cross = append(cross, "cross-"+convItoa(i+1))
		}
		want = set(cross...)
	}
	switch have := strings.Join(keys, "\n"); have {
	case strings.Join(want, "\n"):
		return convKShapeRight, want
	case strings.Join(lone, "\n"):
		return convKShapeLone, want
	}
	return convKShapeOther, want
}

var (
	convKOwnSeries  = regexp.MustCompile(`(?s)^requirements-adversarial-p[0-9].*\.md$`)
	convKWideSeries = regexp.MustCompile(`(?s)-adversarial-p[0-9].*\.md$`)
	convKSprint     = regexp.MustCompile(`^s[0-9]`)
	convKCarryOver  = regexp.MustCompile(`^coe-adversarial-p([0-9]+)\.md$`)
)

// convKCarryOverLater says whether a pass file is the carry-over evaluation's pass 2 or a later one, which one
// adversary writes.
func convKCarryOverLater(name string) bool {
	m := convKCarryOver.FindStringSubmatch(name)
	return m != nil && convNumAtLeast(m[1], 2)
}

// convKArtifactWords is the words of the first line that names what a pass reviewed, passing over lines that name
// none. The first is the artifact: a name ends at a space, so what follows is another name or a remark.
func convKArtifactWords(data []byte) []string {
	scan := prov.BlockScan()
	for _, l := range mergeAdvLines(data) {
		place := scan.Next(l)
		v, ok := strings.CutPrefix(l, "artifact:")
		if !ok || place != prov.Inside {
			continue
		}
		var words []string
		v = base.TrimLeftSpaceC(v)
		for word := convKToken(v); word != ""; word = convKToken(v) {
			words = append(words, word)
			v = base.TrimLeftSpaceC(v[len(word):])
		}
		if len(words) > 0 {
			return words
		}
	}
	return nil
}

// convKFirstArtifact is the first artifact a pass's block names.
func convKFirstArtifact(data []byte) string {
	if words := convKArtifactWords(data); len(words) > 0 {
		return words[0]
	}
	return ""
}

// convKOtherArtifacts is the words behind the first that are written as a document's path, up to a comment. A word
// without a slash that does not end in .md is a remark, also where a file has that name.
func convKOtherArtifacts(words []string) []string {
	var paths []string
	for i, word := range words {
		if word[0] == '#' {
			break
		}
		if i > 0 && (strings.Contains(word, "/") || strings.HasSuffix(word, ".md")) {
			paths = append(paths, word)
		}
	}
	return paths
}

// convKForDirectory says whether a pass may have been opened for a directory that holds its artifact: above, the
// artifact's own directory with no link and no dots in it, is or lies below one of the name of the pass file's series.
func convKForDirectory(above, pass string) (series string, ok bool) {
	series, _, ok = strings.Cut(convBase(pass), "-adversarial-p")
	return series, ok && series != "" && slices.Contains(strings.Split(above, "/"), series)
}

// convKReviewedAs says whether a pass over a document was reviewed as its map record answers: a serial document by one
// adversary, a mapped one in shards. ids is the pass's shard_tool_use_ids.
func convKReviewedAs(answer, ids string) bool {
	switch answer {
	case record.PartMapSerial:
		return !convKHasIDs(ids)
	case record.PartMapMapped:
		return convKHasIDs(ids)
	}
	return false
}

// convKListed is the paths a subject manifest's `file:` lines give, from the project root, wherever they stand.
func convKListed(manifest []byte) []string {
	var paths []string
	for _, l := range mergeAdvLines(manifest) {
		f := base.FieldsAwk(l)
		if len(f) < 3 || f[0] != "file:" {
			continue
		}
		rest := strings.TrimLeft(strings.Trim(l, " \t")[len("file:"):], " \t")
		paths = append(paths, strings.TrimLeft(rest[len(f[1]):], " \t"))
	}
	return paths
}
