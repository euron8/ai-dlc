package record

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

const (
	adjudSubjectsSuffix = ".subjects.tsv"
	adjudMergeSuffix    = ".merge-subjects.tsv"
	adjudCarrySuffix    = ".carry.tsv"
	adjudFileKey        = "@" // the key of a file's row: no check id holds it
	adjudCombinedKey    = "*"
)

// AdjudEmptySubject stands where a hash does for a check whose subject holds no file.
const AdjudEmptySubject = "EMPTY"

// AdjudSubjectFile is one file a check is judged over.
type AdjudSubjectFile struct {
	Path string // from the project root; absolute for a file outside it
	SHA  string
}

// AdjudSubjects is what a pass was judged over: the files with their hashes, and one combined hash for each
// check that may be carried, or AdjudEmptySubject.
type AdjudSubjects struct {
	Files    []AdjudSubjectFile
	Combined map[string]string
}

// AdjudSubjectsPath is the record made before the adjudicator starts.
func AdjudSubjectsPath(w base.World, nonce string) string {
	return AdjudDir(w) + "/" + nonce + adjudSubjectsSuffix
}

// AdjudMergeSubjectsPath is the same record made when the pass's parts are merged.
func AdjudMergeSubjectsPath(w base.World, nonce string) string {
	return AdjudDir(w) + "/" + nonce + adjudMergeSuffix
}

var adjudShaRE = regexp.MustCompile(`^[0-9a-f]{64}$`)

func adjudCell(s string) error {
	if s == "" || strings.ContainsAny(s, "\t\n") {
		return fmt.Errorf("%q cannot stand in a row", s)
	}
	return nil
}

// AdjudSubjectsEncode is the record's text: a row for each file, then a row for each check. A path or an id
// that holds a tab or a line end is an error: it would be read back as other rows.
func AdjudSubjectsEncode(s AdjudSubjects) ([]byte, error) {
	var b strings.Builder
	for _, f := range s.Files {
		if err := adjudCell(f.Path); err != nil {
			return nil, err
		}
		b.WriteString(adjudFileKey + "\t" + f.Path + "\t" + f.SHA + "\n")
	}
	var ids []string
	for c := range s.Combined {
		if err := adjudCell(c); err != nil {
			return nil, err
		}
		ids = append(ids, c)
	}
	AdjudSortIDs(ids)
	for _, c := range ids {
		b.WriteString(c + "\t" + adjudCombinedKey + "\t" + s.Combined[c] + "\n")
	}
	return []byte(b.String()), nil
}

// AdjudSubjectsParse reads the record's bytes. A record whose file rows stand under each check id gives the
// same combined hashes and no files. A line of another shape, a hash that is none and a check with two combined
// rows are errors.
func AdjudSubjectsParse(data []byte) (AdjudSubjects, error) {
	s := AdjudSubjects{Combined: map[string]string{}}
	rows, err := adjudRows(data)
	if err != nil {
		return s, err
	}
	for _, r := range rows {
		switch key, path, sha := r[0], r[1], r[2]; {
		case path == adjudCombinedKey && key != adjudFileKey:
			if _, twice := s.Combined[key]; twice {
				return AdjudSubjects{}, fmt.Errorf("check %s has two combined rows", key)
			}
			if sha != AdjudEmptySubject && !adjudShaRE.MatchString(sha) {
				return AdjudSubjects{}, fmt.Errorf("check %s has no hash", key)
			}
			s.Combined[key] = sha
		case !adjudShaRE.MatchString(sha):
			return AdjudSubjects{}, fmt.Errorf("the file %s has no hash", base.ShownName(path))
		case key == adjudFileKey:
			s.Files = append(s.Files, AdjudSubjectFile{path, sha})
		}
	}
	return s, nil
}

// AdjudSubjectsRead reads the record at a path. A missing file is an error wrapping fs.ErrNotExist.
func AdjudSubjectsRead(w base.World, path string) (AdjudSubjects, error) {
	data, err := adjudRead(w, path)
	if err != nil {
		return AdjudSubjects{}, err
	}
	s, err := AdjudSubjectsParse(data)
	if err != nil {
		return AdjudSubjects{}, fmt.Errorf("%s: %w", base.ShownName(path), err)
	}
	return s, nil
}

// adjudRows is the three cells of every line that is not empty.
func adjudRows(data []byte) ([][3]string, error) {
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("it is not UTF-8 text")
	}
	var out [][3]string
	for i, l := range splitLines(data) {
		if l == "" {
			continue
		}
		c := strings.Split(l, "\t")
		if len(c) != 3 || c[0] == "" || c[1] == "" || c[2] == "" {
			return nil, fmt.Errorf("line %d is not a row of three cells", i+1)
		}
		out = append(out, [3]string{c[0], c[1], c[2]})
	}
	return out, nil
}

// AdjudCarryRow is one check whose PASS at an earlier pass stands.
type AdjudCarryRow struct {
	Check  string
	Origin string // the nonce of the pass that judged it
	SHA    string // the combined hash of what it was judged over
}

// AdjudCarry is a pass's plan of what is carried, at most one row a check.
type AdjudCarry []AdjudCarryRow

// Row is one check's row.
func (c AdjudCarry) Row(check string) (AdjudCarryRow, bool) {
	for _, r := range c {
		if r.Check == check {
			return r, true
		}
	}
	return AdjudCarryRow{}, false
}

// AdjudCarryPath is the carry plan of one pass.
func AdjudCarryPath(w base.World, nonce string) string {
	return AdjudDir(w) + "/" + nonce + adjudCarrySuffix
}

// AdjudCarryEncode is the plan's text, in check order.
func AdjudCarryEncode(c AdjudCarry) ([]byte, error) {
	var ids []string
	for _, r := range c {
		if err := adjudCell(r.Check); err != nil {
			return nil, err
		}
		if err := adjudCell(r.Origin); err != nil {
			return nil, err
		}
		ids = append(ids, r.Check)
	}
	AdjudSortIDs(ids)
	var b strings.Builder
	for _, id := range ids {
		r, _ := c.Row(id)
		b.WriteString(r.Check + "\t" + r.Origin + "\t" + r.SHA + "\n")
	}
	return []byte(b.String()), nil
}

// AdjudCarryParse reads the plan's bytes. A plan with no row, a line of another shape, a hash that is none and
// a check named twice are errors.
func AdjudCarryParse(data []byte) (AdjudCarry, error) {
	rows, err := adjudRows(data)
	if err != nil {
		return nil, err
	}
	var out AdjudCarry
	for _, r := range rows {
		if _, twice := out.Row(r[0]); twice {
			return nil, fmt.Errorf("check %s is named twice", r[0])
		}
		if !adjudShaRE.MatchString(r[2]) {
			return nil, fmt.Errorf("check %s has no hash", r[0])
		}
		out = append(out, AdjudCarryRow{r[0], r[1], r[2]})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("it carries nothing")
	}
	return out, nil
}

// AdjudCarryRead reads the carry plan of one pass. A missing file is an error wrapping fs.ErrNotExist. Whether
// the program itself wrote the file is the caller's to ask.
func AdjudCarryRead(w base.World, nonce string) (AdjudCarry, error) {
	if err := adjudNonceOK(nonce); err != nil {
		return nil, err
	}
	path := AdjudCarryPath(w, nonce)
	data, err := adjudRead(w, path)
	if err != nil {
		return nil, err
	}
	c, err := AdjudCarryParse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", base.ShownName(path), err)
	}
	return c, nil
}
