package record

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// AdjudPartName is what a part file's name says: the pass, and which of how many shards.
type AdjudPartName struct {
	Nonce string
	Index int
	Count int
}

// AdjudPartRow is one line of a part: one check a shard judged, with the envelope values the merged verdict
// needs. Keys is every key of the line, sorted, so that a rule can refuse a key a part must not carry.
type AdjudPartRow struct {
	Line               int // from 1
	Wrong              error
	Keys               []string
	GateNonce          AdjudValue
	GateSeriesID       AdjudValue
	Catalog            AdjudValue
	AdjudicatorAgentID AdjudValue
	CheckID            AdjudValue
	Verdict            AdjudValue
	WaiverID           AdjudValue
	Evidence           AdjudValue
}

// AdjudPart is one shard's part file.
type AdjudPart struct {
	Path   string
	Name   AdjudPartName
	NameOK bool // false: the file is not named as a part
	Rows   []AdjudPartRow
}

var adjudPartNameRE = regexp.MustCompile(`^(.+)\.part-([1-9][0-9]*)of([1-9][0-9]*)\.jsonl$`)

// AdjudPartNameOf reads a part file's name, its directory left aside.
func AdjudPartNameOf(path string) (AdjudPartName, bool) {
	m := adjudPartNameRE.FindStringSubmatch(path[strings.LastIndexByte(path, '/')+1:])
	if m == nil {
		return AdjudPartName{}, false
	}
	i, ierr := strconv.Atoi(m[2])
	n, nerr := strconv.Atoi(m[3])
	if ierr != nil || nerr != nil {
		return AdjudPartName{}, false
	}
	return AdjudPartName{Nonce: m[1], Index: i, Count: n}, true
}

// AdjudPartParse reads a part's lines. A blank line is no row and is counted in the numbers. A line that is not
// one JSON object is a row whose Wrong says so; so is one holding a character other programs end a line at.
func AdjudPartParse(data []byte) ([]AdjudPartRow, error) {
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("it is not UTF-8 text")
	}
	var out []AdjudPartRow
	for i, line := range splitLines(data) {
		line = strings.TrimSuffix(line, "\r")
		if strings.Trim(line, " \t\r") == "" {
			continue
		}
		r := AdjudPartRow{Line: i + 1}
		f, err := adjudObject([]byte(line))
		switch {
		case strings.ContainsAny(line, "\r\u0085\u2028\u2029"):
			r.Wrong = fmt.Errorf("it holds a line end inside the line")
		case err != nil:
			r.Wrong = err
		default:
			for k := range f {
				r.Keys = append(r.Keys, k)
			}
			sort.Strings(r.Keys)
			r.GateNonce, r.GateSeriesID, r.Catalog = f.get("gate_nonce"), f.get("gate_series_id"), f.get("catalog")
			r.AdjudicatorAgentID, r.CheckID = f.get("adjudicator_agent_id"), f.get("check_id")
			r.Verdict, r.WaiverID, r.Evidence = f.get("verdict"), f.get("waiver_id"), f.get("evidence")
		}
		out = append(out, r)
	}
	return out, nil
}

// AdjudPartRead reads one part file. A missing file is an error wrapping fs.ErrNotExist. A file that is not
// named as a part is read, with NameOK false.
func AdjudPartRead(w base.World, path string) (AdjudPart, error) {
	p := AdjudPart{Path: path}
	p.Name, p.NameOK = AdjudPartNameOf(path)
	data, err := adjudRead(w, path)
	if err != nil {
		return p, err
	}
	if p.Rows, err = AdjudPartParse(data); err != nil {
		return p, fmt.Errorf("%s: %w", base.ShownName(path), err)
	}
	return p, nil
}

// AdjudPartFiles is every file of one pass that is named as a part of it or begins as one, in name order.
func AdjudPartFiles(w base.World, nonce string) ([]string, error) {
	if err := adjudNonceOK(nonce); err != nil {
		return nil, err
	}
	names, err := adjudNames(w, AdjudDir(w))
	var out []string
	for _, n := range names {
		if strings.HasPrefix(n, nonce+".part-") {
			out = append(out, AdjudDir(w)+"/"+n)
		}
	}
	return out, err
}

// AdjudPartsWhole says whether the files are exactly the parts 1 to N of one pass, for one N.
func AdjudPartsWhole(nonce string, files []string) bool {
	seen := map[int]bool{}
	for _, f := range files {
		n, ok := AdjudPartNameOf(f)
		if !ok || n.Nonce != nonce || n.Count != len(files) || n.Index > n.Count || seen[n.Index] {
			return false
		}
		seen[n.Index] = true
	}
	return len(files) > 0
}
