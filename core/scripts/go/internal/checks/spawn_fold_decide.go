package checks

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/prov"
	"ai-dlc/internal/record"
)

// The findings of the fold rule.
const (
	SpawnRuleFoldName      = "fold-one-shot-name"     // the one-shot has the old name, which declares no story
	SpawnRuleFoldOneShot   = "fold-one-shot-dispatch" // the one-shot's id is no adversary dispatch of the sprint
	SpawnRuleFoldResidue   = "fold-residue"           // no residue, or one for another story
	SpawnRuleFoldArchitect = "fold-architect"         // the residue's id is no architect dispatch after the one-shot
	SpawnRuleFoldTwice     = "fold-cited-twice"       // another residue cites the same dispatch
	SpawnRuleFoldStamp     = "fold-stamp"             // the story does not carry the one-shot's stamp
)

const (
	spawnOneShotPrefix = "bug-fix-oneshot-"
	spawnOneShotLegacy = "bug-fix-oneshot.md"
	spawnResiduePrefix = "fold-architecture-"
	spawnReviewSkill   = "bmad-review"
)

// spawnField is the value of a `key: value` line at the start of a block's line, its blanks off. It is the
// first such line's; clash is set when a later one says something else.
func spawnField(body, key string) (value string, clash bool) {
	seen := false
	for _, line := range strings.Split(body, "\n") {
		v, ok := strings.CutPrefix(line, key+":")
		if !ok {
			continue
		}
		v = strings.Trim(v, " \t")
		if !seen {
			value, seen = v, true
		} else if v != value {
			clash = true
		}
	}
	return value, clash
}

// spawnRareEnds are the line ends beside the newline that some readers cut a line at.
const spawnRareEnds = "\v\f\x1c\x1d\x1e\u0085\u2028\u2029"

// spawnBlocks is a text's provenance blocks, its lines cut at newlines alone: a block opens on a line that
// holds the schema's whole opening text and closes on the next that holds the first word of the closing text.
// Outside a block nothing is looked at. An error is a block that could be read in two ways: one of its lines
// holds another line end, or the marker without the whole opening text, or its skill is not plain ASCII.
func spawnBlocks(s prov.Schema, text string) ([]prov.Block, error) {
	end, _, _ := strings.Cut(s.Close, " ")
	var out []prov.Block
	var body []string
	open := false
	put := func(closed bool) {
		if open {
			out = append(out, prov.Block{Body: strings.Join(body, "\n"), Closed: closed})
		}
		open, body = false, nil
	}
	for i, line := range strings.Split(text, "\n") {
		opens, marked := strings.Contains(line, s.Open), strings.Contains(line, s.Marker)
		if !open && !marked {
			continue
		}
		if strings.ContainsAny(line, spawnRareEnds) {
			return nil, checksErrorf("line %d, of a provenance block, holds a line end that is no newline", i+1)
		}
		switch {
		case opens:
			put(false)
			open = true
		case !open:
		case marked:
			return nil, checksErrorf("line %d, in a provenance block, holds the block's marker and does not open one", i+1)
		case strings.Contains(line, end):
			put(true)
		default:
			if skill, ok := strings.CutPrefix(line, "skill:"); ok && !spawnPrintable(strings.Trim(skill, " \t")) {
				return nil, checksErrorf("line %d, in a provenance block, gives a skill that is not plain ASCII", i+1)
			}
			body = append(body, line)
		}
	}
	put(false)
	return out, nil
}

// spawnPrintable says whether a text holds only ASCII that prints, blanks included.
func spawnPrintable(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

// spawnPlain is a text without its bytes outside ASCII.
func spawnPlain(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] < 0x80 {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// spawnBreaks says why a file's bytes have no one reading as lines.
func spawnBreaks(data []byte) error {
	for i, c := range data {
		if c == '\r' && (i+1 == len(data) || data[i+1] != '\n') {
			return errors.New("holds a carriage return with no newline after it")
		}
	}
	return nil
}

var spawnTimeRE = regexp.MustCompile(`^([0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2})(:[0-9]{2})?(?:\.[0-9]+)?(?:Z|([+-])([0-9]{2}):?([0-9]{2}))$`)

// spawnEpoch is the second a ledger row's time names; ok is false for a text that is no time.
func spawnEpoch(ts string) (sec int64, ok bool) {
	m := spawnTimeRE.FindStringSubmatch(ts)
	if m == nil {
		return 0, false
	}
	if m[2] == "" {
		m[2] = ":00"
	}
	t, err := time.Parse("2006-01-02T15:04:05", m[1]+m[2])
	if err != nil {
		return 0, false
	}
	sec = t.Unix()
	if m[3] != "" {
		h, _ := strconv.ParseInt(m[4], 10, 64)
		min, _ := strconv.ParseInt(m[5], 10, 64)
		if off := h*3600 + min*60; m[3] == "-" {
			sec += off
		} else {
			sec -= off
		}
	}
	return sec, true
}

// spawnFoldSlug is the slug of a one-shot's file name; why says what the name is instead.
func spawnFoldSlug(name string) (slug, why string) {
	rest, ok := strings.CutPrefix(name, spawnOneShotPrefix)
	if ok {
		slug, ok = strings.CutSuffix(rest, ".md")
	}
	switch {
	case !ok:
		return "", name + " is not a per-bug one-shot (" + spawnOneShotPrefix + "<slug>.md), so it declares no folded story"
	case slug == "":
		return "", name + " has an empty slug"
	}
	return slug, ""
}

// spawnFoldSprint is the sprint of a planning slot's directory name.
func spawnFoldSprint(dir string) (int64, bool) {
	if !strings.HasPrefix(dir, "s") {
		return 0, false
	}
	n, err := spawnSprint(dir)
	return n, err == nil
}

// spawnFoldAnchor is the one-shot's own dispatch in the ledger.
type spawnFoldAnchor struct {
	At      int64
	TS      string
	Skip    string // why nothing can be compared: the ledger is from before its rows carried ids
	Finding string // why the one-shot's id is not its dispatch
}

// spawnFoldHasIDs says how many rows of the sprint carry a tool use id and how many do not.
func spawnFoldHasIDs(rows []record.SpawnRow, sprint int64) (with, without int) {
	for _, r := range rows {
		if !spawnOfSprint(r.Fields, sprint) {
			continue
		}
		if r.ToolUseID != "" {
			with++
		} else {
			without++
		}
	}
	return with, without
}

// spawnFoldOneShot finds the adversary dispatch a one-shot cites. Every architect is ordered against that
// row's time, which the dispatch guard wrote; of two such rows, the later. One of them that gives no time is a
// finding, whatever the others give.
func spawnFoldOneShot(rows []record.SpawnRow, sprint int64, id string) spawnFoldAnchor {
	var a spawnFoldAnchor
	found, untimed := false, false
	var others []string
	for _, r := range rows {
		if id == "" || r.ToolUseID != id {
			continue
		}
		if r.Role != "adversary" {
			others = append(others, fmt.Sprintf("%s (sprint %s)", spawnShown(r.Role), string(r.Fields["sprint"])))
			continue
		}
		if !spawnOfSprint(r.Fields, sprint) {
			continue
		}
		if at, ok := spawnEpoch(r.TS); !ok {
			untimed = true
		} else if !found || at > a.At {
			a.At, a.TS, found = at, r.TS, true
		}
	}
	if found && !untimed {
		return a
	}
	_, without := spawnFoldHasIDs(rows, sprint)
	switch {
	case untimed:
		a.Finding = fmt.Sprintf("the one-shot's adversary row, tool_use_id %s, gives no time to order an architect against", spawnShown(id))
	case len(others) > 0:
		a.Finding = fmt.Sprintf("the one-shot cites tool_use_id %s, which the ledger records as role %s, not adversary", spawnShown(id), strings.Join(others, ", "))
	case without > 0:
		a.Skip = fmt.Sprintf("the one-shot cites tool_use_id %s, which is no adversary row of S%d, and %d row(s) of that sprint carry no id: its own dispatch may be one of them", spawnShown(id), sprint, without)
	default:
		a.Finding = fmt.Sprintf("the one-shot cites tool_use_id %s, and no adversary row of S%d carries it, while every row of that sprint carries an id", spawnShown(id), sprint)
	}
	return a
}

// spawnFoldArchitect says why a residue's id is no architect dispatch of the sprint made at or after the
// one-shot's; "" when it is one. A row of that id whose time is written and is no time makes it none, whatever
// the other rows say.
func spawnFoldArchitect(rows []record.SpawnRow, sprint int64, id string, one spawnFoldAnchor) string {
	if id == "" || id == "NOT_ACCESSIBLE" {
		return "the residue carries no tool_use_id that can be joined (" + spawnShown(id) + ")"
	}
	for _, r := range rows {
		if _, timed := spawnEpoch(r.TS); r.ToolUseID == id && r.TS != "" && !timed {
			return "a ledger row of the residue's tool_use_id " + spawnShown(id) + " gives " + spawnShown(r.TS) + ", which is no time to order it by"
		}
	}
	var why []string
	for _, r := range rows {
		if r.ToolUseID != id {
			continue
		}
		at, timed := spawnEpoch(r.TS)
		switch {
		case r.Role != "architect":
			why = append(why, "role "+spawnShown(r.Role)+" is not architect")
		case !spawnOfSprint(r.Fields, sprint):
			why = append(why, fmt.Sprintf("sprint %s is not S%d", string(r.Fields["sprint"]), sprint))
		case !timed || at < one.At:
			why = append(why, fmt.Sprintf("it was dispatched at %s, before the one-shot (%s)", spawnShown(r.TS), one.TS))
		default:
			return ""
		}
	}
	if why == nil {
		return "the residue's tool_use_id " + spawnShown(id) + " is on no row of the ledger"
	}
	return fmt.Sprintf("the residue's tool_use_id %s is no architect dispatch made in S%d at or after the one-shot: %s", spawnShown(id), sprint, strings.Join(why, "; "))
}

// spawnFoldStamp says why a story does not carry the one-shot's stamp; "" when it does. The stamp is a
// closed block citing the one-shot's skill, and, only when no block cites that name, one of the names the
// skill also goes by. A skill that holds a backslash is the name of none.
func spawnFoldStamp(blocks []prov.Block, skill string, aliases []string, id string) string {
	if strings.Contains(skill, `\`) {
		return "the one-shot's skill " + spawnShown(skill) + " holds a backslash, so no stamp can be told to be its own"
	}
	ids := func(accept []string) []string {
		var out []string
		for _, b := range blocks {
			s, _ := spawnField(b.Body, "skill")
			t, _ := spawnField(b.Body, "tool_use_id")
			if b.Closed && s != "" && spawnHas(accept, s) {
				out = append(out, t)
			}
		}
		return out
	}
	// A block that gives two skills or two ids names no one stamp: which block is the story's stamp
	// cannot be told, and no other block is read in its place.
	for _, b := range blocks {
		_, clash := spawnField(b.Body, "skill")
		_, clash2 := spawnField(b.Body, "tool_use_id")
		if clash || clash2 {
			return "a provenance block of the story gives two different values for its skill or its tool_use_id: which block is the stamp of " + spawnShown(skill) + " cannot be told"
		}
	}
	got := ids([]string{skill})
	if len(got) == 0 {
		got = ids(aliases)
	}
	switch {
	case len(got) == 0:
		return "the story carries no provenance block citing " + spawnShown(skill) + ": it was never stamped from the one-shot"
	case id == "" || !spawnHas(got, id):
		return fmt.Sprintf("the one-shot cites tool_use_id %s and the story's stamp carries %s: one of them moved after the story was stamped", spawnShown(id), strings.Join(got, " "))
	}
	return ""
}

var (
	spawnFenceRE    = regexp.MustCompile("^[ \t]*(```|~~~)")
	spawnListDashRE = regexp.MustCompile(`^[ \t]*-?[ \t]*`)
	spawnRouteHead  = regexp.MustCompile(`^\| *Variant *\| *Pipeline Sequence *\|`)
	spawnRouteRule  = regexp.MustCompile(`^\|[- |]+\|$`)
)

// spawnSnapshotVariant is the first word of the first `pipeline_variant:` line of a snapshot, "" when it has
// none. List dashes, emphasis and backticks are not part of a line; fenced code and comments are not read.
func spawnSnapshotVariant(text string) string {
	comment, fence := false, false
	for _, line := range strings.Split(text, "\n") {
		if comment {
			i := strings.Index(line, "-->")
			if i < 0 {
				continue
			}
			line, comment = line[i+3:], false
		}
		if spawnFenceRE.MatchString(line) {
			fence = !fence
			continue
		}
		if fence {
			continue
		}
		for {
			i := strings.Index(line, "<!--")
			if i < 0 {
				break
			}
			j := strings.Index(line[i+4:], "-->")
			if j < 0 {
				line, comment = line[:i], true
				break
			}
			line = line[:i] + line[i+4+j+3:]
		}
		line = strings.NewReplacer("*", "", "`", "").Replace(line)
		line = line[len(spawnListDashRE.FindString(line)):]
		if v, ok := strings.CutPrefix(line, "pipeline_variant:"); ok {
			v = strings.TrimLeft(v, " \t")
			if i := strings.IndexAny(v, " \t"); i >= 0 {
				v = v[:i]
			}
			return v
		}
	}
	return ""
}

// spawnStatusVariant holds the variant read from a sprint status file to the file's own bytes: exactly one
// top-level line may give it, as the plain or quoted value and nothing more than a comment after it.
func spawnStatusVariant(raw []byte, read string) error {
	var lines []string
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "variant:") {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 && read == "" {
		return nil
	}
	if len(lines) != 1 {
		return checksErrorf("gives its variant on %d lines", len(lines))
	}
	q := regexp.QuoteMeta(read)
	if !regexp.MustCompile(`^variant:[ \t]*(?:` + q + `|"` + q + `"|'` + q + `')(?:[ \t]+#.*)?[ \t\r]*$`).MatchString(lines[0]) {
		return checksErrorf("has a variant line that does not say one thing: %s", spawnShown(strings.TrimRight(lines[0], "\r")))
	}
	return nil
}

// spawnRouteArchitecture reads the variant table of the route step: whether a variant's sequence runs an
// architecture step. known is false when the table has no such row. An error is a variant that holds a
// backslash, a row before the one looked for that cannot be told from it (one number written two ways, or a
// difference only in bytes outside ASCII), or a step that holds the word architecture with such bytes in or
// around it. Other text outside ASCII, such as an arrow between two blanks, is no matter.
func spawnRouteArchitecture(text, variant string) (runs, known bool, err error) {
	if strings.Contains(variant, `\`) {
		return false, false, checksErrorf("the variant %s holds a backslash, so it names no row", spawnShown(variant))
	}
	table := false
	for _, line := range strings.Split(text, "\n") {
		switch {
		case spawnRouteHead.MatchString(line):
			table = true
			continue
		case !table || spawnRouteRule.MatchString(line):
			continue
		case !strings.HasPrefix(line, "|"):
			return false, false, nil
		}
		cells := strings.Split(line, "|")
		if len(cells) < 3 {
			continue
		}
		if row := strings.Trim(cells[1], " "); row != variant {
			if spawnSameWord(row, variant) {
				return false, false, checksErrorf("the variant table has a row %q, which cannot be told from %q", row, variant)
			}
			continue
		}
		near := ""
		for _, word := range strings.FieldsFunc(cells[2], func(r rune) bool { return strings.ContainsRune(" \t[]*()", r) }) {
			if word == "architecture" {
				return true, true, nil
			}
			if plain := spawnPlain(word); plain != word && strings.Contains(plain, "architecture") {
				near = word
			}
		}
		if near != "" {
			return false, false, checksErrorf("the row of variant %s has a step %q, which cannot be told from architecture", spawnShown(variant), near)
		}
		return false, true, nil
	}
	return false, false, nil
}
