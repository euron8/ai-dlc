package checks

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/prov"
	"ai-dlc/internal/record"
)

// The floor a retro's transcript stands on.
const (
	closeRetroMinChars    = 2000
	closeRetroMinPersonas = 4
	closeRetroMinPhases   = 3
)

// closeRetroPersonas is the closed set of persona markers: seven icons (the third is two code points) and
// seven name prefixes. Each is matched as these exact code points.
var closeRetroPersonas = []string{
	"\U0001F3C3", "\U0001F4BB", "\U0001F3D7\uFE0F", "\U0001F4CB", "\U0001F9EA", "\U0001F9D9", "\U0001F52C",
	"Bob (SM):", "Amelia (Dev):", "Winston (Architect):",
	"Quinn (TEA):", "Mary (CIS):", "Murat (TEA):", "John (PM):",
}

// closeRetroPhases is the closed set of phase labels.
var closeRetroPhases = []string{"Phase 1", "Phase 2", "Phase 3", "Phase 4", "Phase 5"}

// The failure codes, each the Rule of one finding.
const (
	closeRetroBranchMissing     = "BRANCH_MISSING"
	closeRetroDocMissing        = "RETRO_DOC_MISSING"
	closeRetroCitationMissing   = "CITATION_MISSING"
	closeRetroTranscriptMissing = "TRANSCRIPT_MISSING"
	closeRetroTranscriptEmpty   = "TRANSCRIPT_EMPTY"
	closeRetroFloorChars        = "FLOOR_CHARS"
	closeRetroFloorPersonas     = "FLOOR_PERSONAS"
	closeRetroFloorPhases       = "FLOOR_PHASES"
	closeRetroShaMissing        = "SHA_MISSING"
	closeRetroShaMismatch       = "SHA_MISMATCH"
	closeRetroShaCheck          = "SHA_CHECK"
	closeRetroBlockCitation     = "BLOCK_CITATION"
)

// closeRetroSprintOK reports whether s is a positive whole number in the ten ASCII digits.
func closeRetroSprintOK(s string) bool {
	return record.CloseTextAllDigits(s) && strings.Trim(s, "0") != ""
}

// closeRetroRefs is the names a branch is looked for under, in order: as given, then as pushed. An
// empty name, one that starts with a dash (git would read it as an option) and one that is not UTF-8 text name
// no branch: there is nothing to look for.
func closeRetroRefs(branch string) []string {
	const pushed = "origin/"
	if branch == "" || strings.HasPrefix(branch, "-") || !record.CloseTextValid([]byte(branch)) {
		return nil
	}
	if strings.HasPrefix(branch, pushed) {
		return []string{branch}
	}
	return []string{branch, pushed + branch}
}

// closeRetroCitation is where doc cites the transcript at path: the first line that names it (0 for none),
// and the sha of the first citation that has one. A sha is 7 to 40 lowercase hexadecimal digits with no letter,
// digit or underscore after them; a first citation that runs on past its sha answers "", whatever follows it.
func closeRetroCitation(doc, path string) (line int, sha string) {
	cited := regexp.MustCompile(regexp.QuoteMeta(path) + `@([a-f0-9]{7,40})([\p{L}\p{N}_]?)`)
	for i, l := range record.CloseTextLines(record.CloseTextUniversal(doc)) {
		if !strings.Contains(l, path) {
			continue
		}
		if line == 0 {
			line = i + 1
		}
		if m := cited.FindStringSubmatch(l); m != nil {
			if m[2] != "" {
				return line, ""
			}
			return line, m[1]
		}
	}
	return line, ""
}

// closeRetroEntry is the blob a tree listing holds for path, "" when it lists no plain file of that name.
func closeRetroEntry(listing, path string) string {
	for _, l := range record.CloseTextLines(listing) {
		meta, name, ok := strings.Cut(l, "\t")
		f := strings.Split(meta, " ")
		if ok && name == path && len(f) == 3 && f[1] == "blob" && (f[0] == "100644" || f[0] == "100755") {
			return f[2]
		}
	}
	return ""
}

// closeRetroSize is what the floor is judged on.
type closeRetroSize struct {
	Chars            int
	Personas, Phases []string
}

// closeRetroMeasure counts a transcript: its characters are code points, a carriage return with its newline
// being one; its markers and labels are the distinct members of the two closed sets it holds.
func closeRetroMeasure(text string) closeRetroSize {
	text = record.CloseTextUniversal(text)
	s := closeRetroSize{Chars: utf8.RuneCountInString(text)}
	for _, m := range closeRetroPersonas {
		if strings.Contains(text, m) {
			s.Personas = append(s.Personas, m)
		}
	}
	for _, p := range closeRetroPhases {
		// A longer number is another phase's label: "Phase 12" is not "Phase 1".
		if regexp.MustCompile(regexp.QuoteMeta(p) + `(?:[^\p{Nd}]|$)`).MatchString(text) {
			s.Phases = append(s.Phases, p)
		}
	}
	return s
}

// closeRetroFacts is all the verdict is made from.
type closeRetroFacts struct {
	Sprint, Ref, MergeBase string
	DocPath, Path          string // the retro document and the transcript, from the project root
	DocPresent             bool
	CiteLine               int    // 0: the document does not name the transcript
	CiteSha                string // "": it names it with no sha
	BranchBlob             string // "": not committed on the branch
	Text                   string // as it is on disk
	CitedBlob, HeadBlob    string // "": git could not resolve it; the two errors say why
	CitedErr, HeadErr      string
	Cited                  string            // the transcript's bytes at the cited sha
	Blocks                 []closeRetroBlock // the document's party-mode blocks that name a transcript
}

// closeRetroBlock is one party-mode block; Same says that it cites the transcript the document cites.
type closeRetroBlock struct {
	prov.PartyCitation
	Same bool
}

var closeRetroShaRE = regexp.MustCompile(`^[a-f0-9]{7,40}$`)

// closeRetroBlockSha is the sha a block cites the transcript at path by, "" when it cites another file or no sha.
func closeRetroBlockSha(value, path string) string {
	sha, ok := strings.CutPrefix(strings.TrimPrefix(value, "./"), path+"@")
	if !ok || !closeRetroShaRE.MatchString(sha) {
		return ""
	}
	return sha
}

// closeRetroShaJudge is the citation's verdict: "" and "" when the cited sha holds the transcript as it is at
// HEAD, on the branch and on disk, or when nothing is cited; otherwise the code and what is wrong.
func closeRetroShaJudge(f closeRetroFacts) (code, detail string) {
	switch {
	case f.CiteLine == 0:
		return "", ""
	case f.CiteSha == "":
		return closeRetroShaMissing, "missing SHA in transcript citation: the retro document must cite the transcript path with an @<sha> suffix (" + f.Path + "@<sha>)"
	case f.CitedBlob == "":
		return closeRetroShaCheck, "the cited SHA " + f.CiteSha + " does not resolve to the transcript path in the repo: " + f.CitedErr
	case f.HeadBlob == "":
		return closeRetroShaCheck, "HEAD does not hold the transcript: " + f.HeadErr
	case f.CitedBlob != f.HeadBlob:
		return closeRetroShaMismatch, closeRetroEdited(f, "HEAD blob ("+closeRetroShort(f.HeadBlob)+")")
	case f.BranchBlob != "" && f.CitedBlob != f.BranchBlob:
		return closeRetroShaMismatch, closeRetroEdited(f, "the blob on "+f.Ref+" ("+closeRetroShort(f.BranchBlob)+")")
	case f.Text != "" && record.CloseTextUniversal(f.Text) != record.CloseTextUniversal(f.Cited):
		return closeRetroShaMismatch, closeRetroEdited(f, "the file on disk")
	}
	return "", ""
}

func closeRetroEdited(f closeRetroFacts, other string) string {
	return "transcript edited after citation: cited SHA " + f.CiteSha + " blob (" + closeRetroShort(f.CitedBlob) + ") is not " + other
}

func closeRetroShort(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

// closeRetroJudge is every failure, one finding a code, in the order they are reported.
func closeRetroJudge(f closeRetroFacts, size closeRetroSize) []base.Finding {
	var out []base.Finding
	add := func(code, path string, line int, text string) {
		out = append(out, base.Finding{Rule: code, Path: path, Line: line, Text: text})
	}
	if !f.DocPresent {
		add(closeRetroDocMissing, f.DocPath, 0, f.DocPath+" does not exist. The retro document is composed from the declared sprint, never searched for.")
	} else if f.CiteLine == 0 {
		add(closeRetroCitationMissing, f.DocPath, 0, f.DocPath+" does not cite "+f.Path)
	}
	if f.BranchBlob == "" {
		add(closeRetroTranscriptMissing, f.Path, 0, f.Path+" not committed to "+f.Ref)
	}
	if size.Chars == 0 {
		add(closeRetroTranscriptEmpty, f.Path, 0, f.Path+" is absent or empty")
	} else {
		if size.Chars < closeRetroMinChars {
			add(closeRetroFloorChars, f.Path, 0, fmt.Sprintf("transcript char count %d < %d", size.Chars, closeRetroMinChars))
		}
		// Both floors count over a closed set, so the text names the whole set, from the list itself.
		if n := len(size.Personas); n < closeRetroMinPersonas {
			add(closeRetroFloorPersonas, f.Path, 0, fmt.Sprintf("distinct persona markers %d < %d (found: [%s]). The count is over a FIXED set. Accepted markers: %s",
				n, closeRetroMinPersonas, strings.Join(size.Personas, ", "), strings.Join(closeRetroPersonas, ", ")))
		}
		if n := len(size.Phases); n < closeRetroMinPhases {
			add(closeRetroFloorPhases, f.Path, 0, fmt.Sprintf("distinct phase labels %d < %d (found: [%s]). The count is over a FIXED set. Accepted labels: %s",
				n, closeRetroMinPhases, strings.Join(size.Phases, ", "), strings.Join(closeRetroPhases, ", ")))
		}
	}
	if code, detail := closeRetroShaJudge(f); code != "" {
		add(code, f.DocPath, f.CiteLine, detail)
	}
	for _, b := range f.Blocks {
		if !b.Same {
			add(closeRetroBlockCitation, f.DocPath, b.Line, "the party-mode block cites "+b.Value+" as its transcript_path, and the document cites "+f.Path+"@"+f.CiteSha+": write that citation into the block")
		}
	}
	return out
}

// closeRetroReport is what a person reads: the verdict word, then each marker and floor.
func closeRetroReport(f closeRetroFacts, size closeRetroSize, failed bool) []string {
	mark := func(ok bool) string {
		if ok {
			return "OK"
		}
		return "FAIL"
	}
	verdict, mb, sha := "PASS", closeRetroShort(f.MergeBase), "(skipped: no retro doc citation)"
	if failed {
		verdict = "FAIL"
	}
	if mb == "" {
		mb = "(missing)"
	}
	if code, _ := closeRetroShaJudge(f); code != "" {
		sha = "FAIL"
	} else if f.CiteLine != 0 {
		sha = "OK (cited " + closeRetroShort(f.CiteSha) + ", blob " + closeRetroShort(f.CitedBlob) + ")"
	}
	return []string{
		closeRetroVerdict(verdict),
		"  Sprint " + f.Sprint + " / " + base.ShownName(f.Ref),
		"  merge-base: " + mb,
		fmt.Sprintf("  retro doc citation (%s): %s line %d", f.DocPath, mark(f.CiteLine != 0), f.CiteLine),
		"  transcript committed (" + f.Path + "): " + mark(f.BranchBlob != ""),
		"  transcript non-empty: " + mark(size.Chars > 0),
		"  transcript SHA citation: " + sha,
		"  non-triviality floor:",
		fmt.Sprintf("    chars:    %d of %d %s", size.Chars, closeRetroMinChars, mark(size.Chars >= closeRetroMinChars)),
		fmt.Sprintf("    personas: %d of %d %s", len(size.Personas), closeRetroMinPersonas, mark(len(size.Personas) >= closeRetroMinPersonas)),
		fmt.Sprintf("    phases:   %d of %d %s", len(size.Phases), closeRetroMinPhases, mark(len(size.Phases) >= closeRetroMinPhases)),
	}
}

// closeRetroVerdict is the line a caller finds the verdict on.
func closeRetroVerdict(word string) string { return "VALIDATE-RETRO-EVIDENCE: " + word }
