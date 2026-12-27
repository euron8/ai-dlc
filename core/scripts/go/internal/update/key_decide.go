package update

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"ai-dlc/internal/base"
)

// KeyFamily is one kind of pull decision that the operator is asked about. Source says what Match is read
// against: "bucket", a row of the report's region; "readopt-merge", the outcome of an override's merge;
// "classify-block", a field of a classify block. The two that ask
// to keep or delete a file name the labels Keep and Delete: a timed decision is read by its first word, and for
// delete-consumer-modified the operator's own answer is too.
type KeyFamily struct{ Name, Source, Match, Question string }

// KeyAsk is one row of the report's region that asks. Digest is what an answer quotes.
type KeyAsk struct{ Family, Path, Digest, Row string }

// KeyLedgerRow is one line of the pull's ledger of asks.
type KeyLedgerRow struct{ Family, Path, Digest, State, Theirs string }

// Where a pull keeps its records in the project.
const (
	KeyApplyingRel  = ".claude/.ai-dlc-applying"
	KeyRegisterRel  = "_bmad-output/ai-dlc-update/layer-adjudication-register.jsonl"
	KeyDecisionsRel = "_bmad-output/ai-dlc-update/pull-decisions.tsv"
)

const (
	keyBucket       = "bucket"
	keyConflictHunk = "conflict-hunk"
	keyMarkers      = "markers"
)

var keyFamilies = []KeyFamily{
	{keyConflictHunk, "readopt-merge", "CONFLICT", "readopt-override.sh --merge left a conflict hunk in this override: how should the hunk be resolved?"},
	{"classify-conflict", "classify-block", "bucket: conflict", "Upstream and this consumer changed the same rule incompatibly: which side, or what combination, should the file carry?"},
	{"blend", "classify-block", "confirmation_kind: blend", "This block needs a 3-way blend (part theirs, part ours): confirm the blend?"},
	{"delete-consumer-modified", keyBucket, "^(UPSTREAM-DELETED|ORPHANED-RELOCATED)[+]consumer-modified", "Upstream removed or relocated this file and the consumer modified it: delete it (label: Delete), or keep it (label: Keep, the default; it may become an extension)?"},
	{"orphaned-unknown", keyBucket, "^ORPHANED-UNKNOWN", "This file sits at a relocated path and upstream never shipped it: keep it (label: Keep, the default) or delete it (label: Delete)?"},
}

// KeyFamilies is every family, in the order they are tried.
func KeyFamilies() []KeyFamily { return append([]KeyFamily(nil), keyFamilies...) }

var keyBuckets = func() (out []func(row string) string) {
	for _, f := range keyFamilies {
		if f.Source == keyBucket {
			name, match := f.Name, regexp.MustCompile(f.Match)
			out = append(out, func(row string) string {
				if match.MatchString(row) {
					return name
				}
				return ""
			})
		}
	}
	return out
}()

// keyHash is the sha256 of text in hex.
func keyHash(text []byte) string {
	sum := sha256.Sum256(text)
	return hex.EncodeToString(sum[:])
}

// keyRowDigest is the digest of an asking row from the commit pulled and the committed blob, "-" for none.
func keyRowDigest(row, theirs, blob string) string {
	return keyHash([]byte(row + "\ntheirs " + theirs + "\nblob " + blob + "\n"))
}

// keyRows is the asking rows of a region, their digests still to come: each row with its blanks evened out, once,
// in the order of family and row. The path is what follows the first gap of two blanks, as the report prints it;
// a row with no such gap ends in its path.
func keyRows(region []byte) ([]KeyAsk, error) {
	var out []KeyAsk
	seen := map[string]bool{}
	for _, l := range sectLines(region) {
		line := sectSeen(string(l))
		row := keyEven(line)
		family := ""
		for _, f := range keyBuckets {
			if family = f(row); family != "" {
				break
			}
		}
		if family == "" || seen[row] {
			continue
		}
		seen[row] = true
		path := row[strings.LastIndex(row, " ")+1:]
		if _, after, ok := strings.Cut(line, "  "); ok && base.TrimBlank(after) != "" {
			path = strings.TrimLeft(after, " ")
		}
		if path == "" || path == row {
			return nil, fmt.Errorf("a row of the report's region names no path: %s", base.ShownName(line))
		}
		out = append(out, KeyAsk{Family: family, Path: path, Row: row})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Family+"\t"+out[i].Row < out[j].Family+"\t"+out[j].Row })
	return out, nil
}

// keyEven is s with every run of space made one blank, those at its ends included.
func keyEven(s string) string {
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if !base.IsSpaceC(s[i]) {
			b = append(b, s[i])
		} else if i == 0 || !base.IsSpaceC(s[i-1]) {
			b = append(b, ' ')
		}
	}
	return string(b)
}

// keyConflictText is what the digest of a merge's conflict is made of: the override and every line from each
// opening mark to its closing one. Not ok: the text holds no opening mark.
func keyConflictText(rel string, body []byte) (text []byte, ok bool) {
	text = []byte(keyConflictHunk + "\t" + rel + "\n")
	in := false
	for _, line := range sectLines(body) {
		if bytes.HasPrefix(line, []byte("<<<<<<< ")) {
			in, ok = true, true
		}
		if in {
			text = append(append(text, bytes.TrimSuffix(line, []byte("\n"))...), '\n')
		}
		if bytes.HasPrefix(line, []byte(">>>>>>> ")) {
			in = false
		}
	}
	return text, ok
}

// keyFields cuts a record into its rows of least to most fields. A line of any other shape, or a last line with no end, is an
// error: a half-written record is not a shorter one.
func keyFields(name string, text []byte, least, most int) ([][]string, error) {
	var out [][]string
	for i, line := range sectLines(text) {
		f := strings.Split(strings.TrimSuffix(string(line), "\n"), "\t")
		if line[len(line)-1] != '\n' || len(f) < least || len(f) > most || bytes.IndexByte(line, 0) >= 0 {
			return nil, fmt.Errorf("line %d of %s is not a row of that record", i+1, base.ShownName(name))
		}
		for _, v := range f {
			if v == "" {
				return nil, fmt.Errorf("line %d of %s has an empty field", i+1, base.ShownName(name))
			}
		}
		out = append(out, f)
	}
	return out, nil
}

// keyLine is a record's line of these fields.
func keyLine(fields ...string) (string, error) {
	for _, f := range fields {
		if f == "" || strings.ContainsAny(f, "\t\n\x00") {
			return "", fmt.Errorf("%q cannot be a field of a pull's record", f)
		}
	}
	return strings.Join(fields, "\t") + "\n", nil
}

// keyIsDigest says whether s is a digest an ask can carry.
func keyIsDigest(s string) bool {
	return len(s) == 64 && distIsID(s[:40]) && distIsID(s[24:])
}

var errKeyNoMarks = errors.New("the override holds no conflict mark")
