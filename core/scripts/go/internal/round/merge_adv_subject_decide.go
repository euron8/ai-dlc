package round

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/shard"
)

// What a shard says it reviewed, held against what is there: the subject's files, a story, a manifest.

// mergeAdvSubjStem is one file of the requirements subject, by its stem, with its hash on disk.
type mergeAdvSubjStem struct{ Stem, SHA256 string }

// mergeAdvSubjUnit is one story of a multi-file artifact under its ordinal.
type mergeAdvSubjUnit struct{ Ordinal, Name string }

var (
	mergeAdvSubjSep = regexp.MustCompile(shard.PartPairSep)
	mergeAdvSubjHex = regexp.MustCompile(`^[a-f0-9]{64}$`)
)

// mergeAdvSubjFirst is the path on the first `file: ` line of a subject manifest, wherever it stands.
func mergeAdvSubjFirst(manifest []byte) string {
	for _, l := range mergeAdvLines(manifest) {
		if strings.HasPrefix(l, "file: ") {
			if f := base.FieldsBlank(l); len(f) > 2 {
				return f[2]
			}
			return ""
		}
	}
	return ""
}

// mergeAdvSubjListed is the files the manifest's block lists: each stem with its path from the root.
func mergeAdvSubjListed(manifest []byte) (files [][2]string) {
	in := false
	for _, l := range mergeAdvLines(manifest) {
		if strings.Contains(l, "REQUIREMENTS_SUBJECT v1") {
			in = true
			continue
		}
		if strings.Contains(l, "REQUIREMENTS_SUBJECT_END") {
			in = false
		}
		rest, ok := strings.CutPrefix(l, "file: ")
		if !in || !ok {
			continue
		}
		rest = strings.Trim(rest, " \t")
		stem, path := rest, ""
		if i := strings.IndexAny(rest, " \t"); i >= 0 {
			stem, path = rest[:i], strings.TrimLeft(rest[i:], " \t")
		}
		files = append(files, [2]string{stem, path})
	}
	return files
}

// mergeAdvSubjPairs holds a shard's `artifact_sha` list against the subject's files: each pair names a stem
// and carries its hash on disk, and every stem is there once, in any order.
func mergeAdvSubjPairs(file, list string, stems []mergeAdvSubjStem) string {
	if list == "" {
		return file + " declares no artifact_sha; a subject shard notarizes <stem>=<sha> for every subject file"
	}
	words := base.FieldsBlank(list)
	named := map[string]bool{}
	for _, tok := range words {
		// A pair has something before a separator; the first separator parts it.
		if mergeAdvSubjSep.FindStringIndex(tok[1:]) == nil {
			return fmt.Sprintf("%s artifact_sha token '%s' is not <stem>=<sha> or <stem>@<sha>", file, tok)
		}
		i := mergeAdvSubjSep.FindStringIndex(tok)[0]
		stem, sha := tok[:i], base.LowerASCII(tok[i+1:])
		var want []string
		all := ""
		for _, s := range stems {
			all += s.Stem + " "
			if s.Stem == stem {
				want = append(want, s.SHA256)
			}
		}
		if len(want) == 0 {
			return fmt.Sprintf("%s artifact_sha names stem '%s', not a subject stem (%s)", file, stem, all)
		}
		if disk := strings.Join(want, "\n"); sha != disk {
			return fmt.Sprintf("%s notarizes %s=%s but that file is %s on disk; the shard reviewed other bytes", file, stem, sha, disk)
		}
		named[stem] = true
	}
	if len(words) != len(stems) || len(named) != len(stems) {
		return fmt.Sprintf("%s artifact_sha carries %d token(s); a subject shard notarizes each stem of the manifest once", file, len(words))
	}
	return ""
}

// mergeAdvSubjNamed holds a shard's `artifact` against the subject manifest; at is the file it resolves to,
// "" for none.
func mergeAdvSubjNamed(file, artifact, at, manifest string) string {
	if artifact == "" {
		return file + " declares no artifact; a subject shard names the subject manifest"
	}
	if at != manifest {
		return fmt.Sprintf("%s names artifact '%s', which resolves to %s, not the subject manifest %s", file, artifact, mergeAdvHdrOr(at, "nothing"), manifest)
	}
	return ""
}

// mergeAdvSubjCross: a cross shard over stories names the artifact it read.
func mergeAdvSubjCross(file, artifact string) string {
	if artifact == "" {
		return file + " (cross-story) declares no artifact"
	}
	return ""
}

// mergeAdvSubjOneSHA: a story's shard carries one hash.
func mergeAdvSubjOneSHA(file, sha string) string {
	if !mergeAdvSubjHex.MatchString(sha) {
		return fmt.Sprintf("%s artifact_sha '%s' is not one sha256", file, mergeAdvHdrOr(sha, "<none>"))
	}
	return ""
}

// mergeAdvSubjStory holds a story shard's hash against the story's bytes.
func mergeAdvSubjStory(file, sha, story, disk string) string {
	if sha != disk {
		return fmt.Sprintf("%s notarizes %s but %s is %s on disk; the shard reviewed other bytes", file, sha, story, disk)
	}
	return ""
}

// mergeAdvSubjCite: a finding carries one citation line.
func mergeAdvSubjCite(file string, f MergeAdvFinding, cite string) string {
	if f.CiteLines == 1 {
		return ""
	}
	return fmt.Sprintf("%s:%d finding carries %d %s: lines; each finding carries exactly one", file, f.Line, f.CiteLines, cite)
}

// mergeAdvSubjNumber gives the story files their ordinals: the place in the list, from 1, with as many digits
// as the number of files has.
func mergeAdvSubjNumber(names []string) []mergeAdvSubjUnit {
	width := len(fmt.Sprint(len(names)))
	var out []mergeAdvSubjUnit
	for i, n := range names {
		out = append(out, mergeAdvSubjUnit{Ordinal: fmt.Sprintf("%0*d", width, i+1), Name: n})
	}
	return out
}
