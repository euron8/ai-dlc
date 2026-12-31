package record

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// The fields whose meaning, not only whose form, the judge knows. Every other name comes from the schema.
const (
	decRulingMatch   = "match"
	decRulingRuling  = "ruling"
	decRulingSource  = "source"
	decRulingStatus  = "status"
	decRulingExpires = "expires"
	decRulingActive  = "active"
)

// decRulingField is what the schema says about one field's value.
type decRulingField struct {
	Name       string   `json:"-"`
	Pattern    string   `json:"pattern"`
	AltPattern string   `json:"alt_pattern"`
	Values     []string `json:"values"`

	pat, alt *regexp.Regexp
}

// decRulingFields is a JSON object of fields in the order the file gives them: findings come out in it.
type decRulingFields []*decRulingField

func (l *decRulingFields) UnmarshalJSON(data []byte) error {
	*l = nil
	if string(data) == "null" {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if tok != json.Delim('{') {
		return errors.New("the fields are not an object")
	}
	for dec.More() {
		if tok, err = dec.Token(); err != nil {
			return err
		}
		f := &decRulingField{}
		if err := dec.Decode(f); err != nil {
			return err
		}
		f.Name, _ = tok.(string)
		*l = append(*l, f)
	}
	return nil
}

type decRulingForbidden struct {
	Name    string `json:"name"`
	Pattern string `json:"pattern"`

	pat *regexp.Regexp
}

// decRulingGrammar is the schema of the record.
type decRulingGrammar struct {
	Record    string   `json:"record_path"`
	Answers   string   `json:"answers_history_path"`
	Requests  string   `json:"requests_history_path"`
	Decisions []string `json:"decision_entry_paths"`
	Marker    struct {
		Prefix      string   `json:"prefix"`
		ClassPrefix string   `json:"class_prefix"`
		Classes     []string `json:"classes"`
		Outside     []string `json:"outside_classes"`
	} `json:"proposal_marker"`
	Heading   string               `json:"row_heading_pattern"`
	Fields    decRulingFields      `json:"fields"`
	Optional  decRulingFields      `json:"optional_fields"`
	Forbidden []decRulingForbidden `json:"forbidden_matches"`

	heading *regexp.Regexp
}

// decRulingCompile compiles a pattern of the schema. They are written for a matcher whose dot also takes a
// line break, and a ruling may hold several lines.
func decRulingCompile(pattern string) (*regexp.Regexp, error) {
	return regexp.Compile("(?s)" + pattern)
}

// decRulingParseGrammar reads the schema and compiles every pattern in it.
func decRulingParseGrammar(data []byte) (*decRulingGrammar, error) {
	g := &decRulingGrammar{}
	if err := json.Unmarshal(data, g); err != nil {
		return nil, err
	}
	for _, need := range []struct{ name, value string }{
		{"record_path", g.Record},
		{"answers_history_path", g.Answers},
		{"requests_history_path", g.Requests},
		{"row_heading_pattern", g.Heading},
		{"proposal_marker.prefix", g.Marker.Prefix},
		{"proposal_marker.class_prefix", g.Marker.ClassPrefix},
	} {
		if need.value == "" {
			return nil, fmt.Errorf("%s is missing", need.name)
		}
	}
	if len(g.Fields) == 0 {
		return nil, errors.New("fields is missing or empty")
	}
	var err error
	if g.heading, err = decRulingCompile(g.Heading); err != nil {
		return nil, fmt.Errorf("row_heading_pattern: %w", err)
	}
	for _, l := range []decRulingFields{g.Fields, g.Optional} {
		for _, f := range l {
			if f.Pattern != "" {
				if f.pat, err = decRulingCompile(f.Pattern); err != nil {
					return nil, fmt.Errorf("the pattern of %s: %w", f.Name, err)
				}
			}
			if f.AltPattern != "" {
				if f.alt, err = decRulingCompile(f.AltPattern); err != nil {
					return nil, fmt.Errorf("the alt_pattern of %s: %w", f.Name, err)
				}
			}
		}
	}
	for i := range g.Forbidden {
		f := &g.Forbidden[i]
		if f.pat, err = decRulingCompile(f.Pattern); err != nil {
			return nil, fmt.Errorf("the forbidden match %s: %w", f.Name, err)
		}
	}
	return g, nil
}

func (g *decRulingGrammar) knows(name string) bool {
	for _, l := range []decRulingFields{g.Fields, g.Optional} {
		for _, f := range l {
			if f.Name == name {
				return true
			}
		}
	}
	return false
}

// takes reports whether a value conforms: to the pattern or the alternative one, else to the list of values.
func (f *decRulingField) takes(v string) bool {
	if f.pat != nil {
		return f.pat.MatchString(v) || f.alt != nil && f.alt.MatchString(v)
	}
	return decRulingHas(f.Values, v)
}

func decRulingHas(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// decRulingLines splits a file into lines; a last line without its newline counts.
func decRulingLines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// decRulingRow is one row of the record as it is written.
type decRulingRow struct {
	ID    string
	Line  int // of its heading
	Value map[string]string
	Count map[string]int
	seen  []base.Finding // found while reading, up to the next row
}

type decRulingRecord struct {
	Rows  []*decRulingRow
	first []base.Finding // found above the first row
}

func (g *decRulingGrammar) finding(id string, line int, format string, a ...any) base.Finding {
	return base.Finding{Rule: "ruling", Path: g.Record, Line: line, Text: id + ": " + fmt.Sprintf(format, a...)}
}

var decRulingFieldLine = regexp.MustCompile(`^- ([a-z_]+): (.*)$`)

// decRulingParse reads the record into rows. A `### ` line that is no row heading is a finding and does not
// end the row it stands in. A ruling goes on over the lines right below it that are indented two spaces.
func decRulingParse(g *decRulingGrammar, data []byte) decRulingRecord {
	var rec decRulingRecord
	var cur *decRulingRow
	last := ""
	ids := map[string]bool{}
	add := func(f base.Finding) {
		if cur == nil {
			rec.first = append(rec.first, f)
		} else {
			cur.seen = append(cur.seen, f)
		}
	}
	for i, line := range decRulingLines(data) {
		if g.heading.MatchString(line) {
			cur = &decRulingRow{ID: strings.TrimPrefix(line, "### "), Line: i + 1, Value: map[string]string{}, Count: map[string]int{}}
			rec.Rows = append(rec.Rows, cur)
			last = ""
			if ids[cur.ID] {
				add(g.finding(cur.ID, cur.Line, "duplicate id"))
			}
			ids[cur.ID] = true
			continue
		}
		if strings.HasPrefix(line, "### ") {
			add(g.finding("(heading)", i+1, "'%s' does not match the row heading pattern", line))
			continue
		}
		if cur == nil {
			continue
		}
		if m := decRulingFieldLine.FindStringSubmatch(line); m != nil {
			last = ""
			if !g.knows(m[1]) {
				add(g.finding(cur.ID, cur.Line, "unknown field '%s'", m[1]))
				continue
			}
			last = m[1]
			cur.Value[last] = m[2]
			cur.Count[last]++
		} else if more, ok := strings.CutPrefix(line, "  "); ok && last == decRulingRuling {
			cur.Value[last] += "\n" + more
		} else {
			last = ""
		}
	}
	return rec
}

// sourced reports whether a row says enough for its source to be looked up, and in which history.
func (g *decRulingGrammar) sourced(r *decRulingRow) (requests, answers bool) {
	if r.Count[decRulingSource] != 1 || r.Count[decRulingRuling] != 1 || r.Value[decRulingRuling] == "" {
		return false, false
	}
	requests = strings.HasPrefix(r.Value[decRulingSource], g.Requests+":")
	return requests, !requests
}

// decRulingNeeds says which histories the rows cite.
func decRulingNeeds(g *decRulingGrammar, rec decRulingRecord) (requests, answers bool) {
	for _, r := range rec.Rows {
		q, a := g.sourced(r)
		requests, answers = requests || q, answers || a
	}
	return requests, answers
}

// decRulingFile is a file as it was read; one that is not there has Present false.
type decRulingFile struct {
	Present bool
	Lines   []string
}

// decRulingHistory is one operator history as it was read; one that is not there has Present false.
type decRulingHistory struct {
	Present bool
	DecHistPlaces
}

// decRulingSources is what a row's source is judged against.
type decRulingSources struct {
	Requests, Answers decRulingHistory
	Decisions         []decRulingFile // in the schema's order
}

// decRulingJudge returns every finding of a record, in the order of its lines and the schema's fields. None:
// every row conforms and is sourced.
func decRulingJudge(g *decRulingGrammar, rec decRulingRecord, src decRulingSources) []base.Finding {
	out := append([]base.Finding(nil), rec.first...)
	for _, r := range rec.Rows {
		out = append(out, r.seen...)
		for _, text := range decRulingJudgeRow(g, r, src) {
			out = append(out, g.finding(r.ID, r.Line, "%s", text))
		}
	}
	return out
}

func decRulingJudgeRow(g *decRulingGrammar, r *decRulingRow, src decRulingSources) []string {
	var out []string
	for _, f := range g.Fields {
		if r.Count[f.Name] == 0 {
			out = append(out, fmt.Sprintf("field '%s' is missing", f.Name))
			continue
		}
		out = append(out, decRulingJudgeField(f, r)...)
	}
	for _, f := range g.Optional {
		if r.Count[f.Name] > 0 {
			out = append(out, decRulingJudgeField(f, r)...)
		}
	}
	match := r.Value[decRulingMatch]
	if match != "" {
		for _, f := range g.Forbidden {
			if f.Name != "" && f.pat.MatchString(match) {
				out = append(out, fmt.Sprintf("match '%s' is a header a program reads back (%s); a row may not decide it", match, f.Name))
			}
		}
	}
	requests, answers := g.sourced(r)
	switch {
	case requests:
		out = append(out, decRulingJudgeRequest(g, r, src)...)
	case answers:
		out = append(out, decRulingJudgeAnswer(g, r, src.Answers)...)
	}
	return out
}

func decRulingJudgeField(f *decRulingField, r *decRulingRow) []string {
	if n := r.Count[f.Name]; n > 1 {
		return []string{fmt.Sprintf("field '%s' appears %d times", f.Name, n)}
	}
	if !f.takes(r.Value[f.Name]) {
		return []string{fmt.Sprintf("field '%s' does not conform to the grammar", f.Name)}
	}
	return nil
}

func decRulingSHA(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

const (
	decRulingSHALine      = "- SHA256: "
	decRulingQuestionLine = "- Question (lead-authored, NOT covered by the hash): "
	decRulingWindowLine   = "**Veto window:**"
	decRulingAskLine      = "**Decision/Question:**"
)

var (
	decRulingAnswerHeading = regexp.MustCompile(`^## [^ ]+ -- AskUserQuestion$`)
	decRulingPendingLine   = regexp.MustCompile(`^- Pending decision: (DP-[0-9]+-[0-9]+)$`)
	decRulingNumber        = regexp.MustCompile(`^[0-9]+$`)
	decRulingClassToken    = regexp.MustCompile(`^[a-z0-9-]*`)
)

// decRulingFieldLines is the lines of an entry that say what it is: those before its body, up to the first that a
// reader by headings would stop at.
func decRulingFieldLines(e decHistPlaced) []string {
	for i, l := range e.before {
		if strings.HasPrefix(l, "## ") {
			return e.before[:i]
		}
	}
	return e.before
}

// decRulingDamaged is why a damaged entry sources nothing.
const decRulingDamaged = "is damaged (no '- Bytes:' count, no text, a count that does not end where its text does, or a '- SHA256:' line that is not its text's): the operator gives the ruling again, and the row cites the new entry"

// decRulingTaken is the refusal of a source that leads into the text of a damaged entry, any line from where its text
// starts to the next entry, with a body or without one, or its lines above the count that are no field lines: what
// stands there can be an entry of its own that the damaged one took in, or words typed in a message.
func decRulingTaken(what string, h decRulingHistory, line int, file string) []string {
	at := h.holder(line).head
	return []string{fmt.Sprintf("unsourced: %s stands in the text of the damaged entry '%s' at line %d of %s", what, h.Lines()[at-1], at, file)}
}

// decRulingLast is what follows prefix on the last line that starts with it.
func decRulingLast(body []string, prefix string) (rest string, ok bool) {
	for _, l := range body {
		if r, has := strings.CutPrefix(l, prefix); has {
			rest, ok = r, true
		}
	}
	return rest, ok
}

// needle is what a proposal for a header carries, just before its class.
func (g *decRulingGrammar) needle(match string) string {
	return g.Marker.Prefix + match + g.Marker.ClassPrefix
}

// decRulingClassAfter finds the needle in a line and returns the class token right after it.
func decRulingClassAfter(line, needle string) (class string, ok bool) {
	_, rest, ok := strings.Cut(line, needle)
	if !ok {
		return "", false
	}
	return decRulingClassToken.FindString(rest), true
}

// judgeClass refuses a class that is not declared, or that no row may decide.
func (g *decRulingGrammar) judgeClass(class string) []string {
	switch {
	case class == "":
		return []string{"unsourced: the proposal names no class"}
	case decRulingHas(g.Marker.Outside, class):
		return []string{fmt.Sprintf("class '%s' is on the sort's Outside list; a row may not decide it", class)}
	case !decRulingHas(g.Marker.Classes, class):
		return []string{fmt.Sprintf("unsourced: the proposal names an unknown class '%s'", class)}
	}
	return nil
}

// decRulingJudgeRequest judges a row whose ruling is a message the operator typed: the source names the
// entry by its heading line, and the entry names the decision the message answered. The first entry with that heading
// decides, unless the heading stands above it in what a damaged entry took in. A heading typed in the text of a sound
// entry opens no entry and is passed over.
func decRulingJudgeRequest(g *decRulingGrammar, r *decRulingRow, src decRulingSources) []string {
	head := strings.TrimPrefix(r.Value[decRulingSource], g.Requests+":")
	if !src.Requests.Present {
		return []string{fmt.Sprintf("unsourced: %s is absent", g.Requests)}
	}
	var entry decHistPlaced
	found := false
	for i, l := range src.Requests.Lines() {
		if l != head {
			continue
		}
		if src.Requests.Place(i+1) == DecHistInDamaged {
			return decRulingTaken("'"+head+"'", src.Requests, i+1, g.Requests)
		}
		if entry, found = src.Requests.entryAt(i + 1); found {
			break
		}
	}
	if !found {
		return []string{fmt.Sprintf("unsourced: no entry headed '%s' in %s", head, g.Requests)}
	}
	none := []string{fmt.Sprintf("unsourced: the entry '%s' carries no SHA256 line", head)}
	if entry.noHash {
		return none
	}
	if entry.damaged {
		return []string{fmt.Sprintf("unsourced: the entry '%s' %s", head, decRulingDamaged)}
	}
	fields := decRulingFieldLines(entry)
	sha := decHistHashAfterCount(fields)
	if sha == "" {
		return none
	}
	decision := ""
	for _, l := range fields {
		if m := decRulingPendingLine.FindStringSubmatch(l); m != nil {
			decision = m[1]
		}
	}
	if decision == "" {
		return []string{fmt.Sprintf("unsourced: the entry '%s' carries no '- Pending decision:' line (the reply answered no decision block)", head)}
	}
	var out []string
	if decRulingSHA(r.Value[decRulingRuling]) != sha {
		out = append(out, fmt.Sprintf("unsourced: sha256(ruling) does not equal the entry's SHA256 ('%s')", head))
	}
	class, ok := decRulingDecisionAsks(src.Decisions, decision, g.needle(r.Value[decRulingMatch]))
	if !ok {
		return append(out, fmt.Sprintf("unsourced: no escalation entry for %s has a Decision/Question line carrying '%s<match>' for the row's match (the reply answered a different decision)", decision, g.Marker.Prefix))
	}
	return append(out, g.judgeClass(class)...)
}

// decRulingDecisionAsks looks for the escalation entry of a decision, open or closed, whose question carries
// the needle, and returns the class after it. The first file with one decides; in a file, the last one.
func decRulingDecisionAsks(files []decRulingFile, decision, needle string) (class string, found bool) {
	for _, f := range files {
		names, asks, asked := false, false, ""
		end := func() {
			if names && asks {
				class, found = asked, true
			}
			names, asks = false, false
		}
		for _, l := range f.Lines {
			switch {
			case strings.HasPrefix(l, "## "):
				end()
			case strings.HasPrefix(l, decRulingWindowLine):
				// DP-1-2 is not named by a line that names DP-1-23
				if _, rest, ok := strings.Cut(l, decision); ok && (rest == "" || rest[0] < '0' || rest[0] > '9') {
					names = true
				}
			case strings.HasPrefix(l, decRulingAskLine):
				if c, ok := decRulingClassAfter(l, needle); ok {
					asks, asked = true, c
				}
			}
		}
		end()
		if found {
			return class, true
		}
	}
	return "", false
}

// decRulingJudgeAnswer judges a row whose ruling is an answer the operator selected: the source ends in the
// line number of the entry's heading, and the entry's question is the proposal.
func decRulingJudgeAnswer(g *decRulingGrammar, r *decRulingRow, hist decRulingHistory) []string {
	source := r.Value[decRulingSource]
	ln := source[strings.LastIndex(source, ":")+1:]
	if !hist.Present {
		return []string{fmt.Sprintf("unsourced: %s is absent", g.Answers)}
	}
	if !decRulingNumber.MatchString(ln) {
		return []string{"unsourced: source line is not a number"}
	}
	n, err := strconv.Atoi(ln)
	inFile := err == nil && n >= 1 && n <= len(hist.Lines())
	if inFile && hist.Place(n) == DecHistInDamaged {
		return decRulingTaken("line "+ln, hist, n, g.Answers)
	}
	entry, found := hist.entryAt(n)
	if !found || !decRulingAnswerHeading.MatchString(hist.Lines()[n-1]) {
		return []string{fmt.Sprintf("unsourced: line %s of %s is not an AskUserQuestion entry heading", ln, g.Answers)}
	}
	none := []string{fmt.Sprintf("unsourced: the entry at line %s carries no SHA256 line", ln)}
	if entry.noHash {
		return none
	}
	if entry.damaged {
		return []string{fmt.Sprintf("unsourced: the entry at line %s %s", ln, decRulingDamaged)}
	}
	fields := decRulingFieldLines(entry)
	sha := decHistHashAfterCount(fields)
	if sha == "" {
		return none
	}
	var out []string
	if decRulingSHA(r.Value[decRulingRuling]) != sha {
		out = append(out, fmt.Sprintf("unsourced: sha256(ruling) does not equal the entry's SHA256 (line %s)", ln))
	}
	question, _ := decRulingLast(fields, decRulingQuestionLine)
	class, ok := decRulingClassAfter(question, g.needle(r.Value[decRulingMatch]))
	if !ok {
		return append(out, fmt.Sprintf("unsourced: the question at line %s does not carry '%s<match>%s<class>' for the row's match (the answer is not to a standing-ruling proposal)", ln, g.Marker.Prefix, g.Marker.ClassPrefix))
	}
	return append(out, g.judgeClass(class)...)
}

// decRulingCandidates is the active rows for exactly this header that name a last sprint. Only when there is
// one does the current sprint matter. The rows must have been judged clean.
func decRulingCandidates(rec decRulingRecord, header string) []*decRulingRow {
	var out []*decRulingRow
	for _, r := range rec.Rows {
		if header != "" && r.Value[decRulingMatch] == header && r.Value[decRulingStatus] == decRulingActive && r.Value[decRulingExpires] != "" {
			out = append(out, r)
		}
	}
	return out
}

// decRulingLive is the first row whose last sprint is the current one or later; nil for none. A row before it
// whose last sprint cannot be read is an error: it could be the first.
func decRulingLive(rows []*decRulingRow, sprint int) (*decRulingRow, error) {
	for _, r := range rows {
		n, err := sprintNumber(strings.TrimPrefix(r.Value[decRulingExpires], "S"))
		if err != nil {
			return nil, fmt.Errorf("%s: expires: %w", r.ID, err)
		}
		if n >= sprint {
			return r, nil
		}
	}
	return nil, nil
}

// decRulingText is a row as lookup prints it, less the last newline: a ruling's further lines stand without
// their indent.
func decRulingText(g *decRulingGrammar, r *decRulingRow) string {
	out := "### " + r.ID
	for _, l := range []decRulingFields{g.Fields, g.Optional} {
		for _, f := range l {
			if r.Count[f.Name] > 0 {
				out += "\n- " + f.Name + ": " + r.Value[f.Name]
			}
		}
	}
	return out
}
