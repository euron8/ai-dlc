package record

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// GatesliceRequest is what a read plan is asked for.
type GatesliceRequest struct {
	Type string   // the declared gate type
	Root string   // "": the project root
	File string   // the gate file; "": the step file under Root, the installed one first
	Done []string // ids with a recorded verdict; ids of another gate type are ignored with a warning
}

// GatesliceRead is one Read of the gate file. Checks is empty for a window that holds only the preamble.
type GatesliceRead struct {
	Offset int      `json:"offset"` // 1-based first line
	Limit  int      `json:"limit"`  // number of lines; the file's last window counts one line past its end
	Checks []string `json:"checks"`
}

// GatesliceExtLoad is one extension entry the gate type selects: a separate file to load.
type GatesliceExtLoad struct {
	Entry  string   `json:"entry"` // from the skill directory
	Checks []string `json:"checks"`
}

// GatesliceExtCheck is one check of an extension entry. Arm is set for a check that runs as a script row,
// ArmError for one whose arm or types line was refused, neither for a check the lead makes.
type GatesliceExtCheck struct {
	ID, Entry string
	Arm       string
	Skip      []string // the skip reasons an armed check declares
	ArmLine   int      // 1-based line in Entry of the arm line, or of the refused line
	ArmError  string   // "types-indented", "indented", "no-match", "count" or "order"
}

// GateslicePlanResult is the read plan.
type GateslicePlanResult struct {
	File, GateType  string
	ManifestSource  string   // "core", or the path of the override that replaces core's table
	Required        []string // universal's ids, then the type's own
	Omitted         []string // the done list as given, blanks dropped
	Planned         []string // Required less Omitted
	Reads           []GatesliceRead
	FileSize        int // in characters, one more for each line
	PlannedSize     int
	ExtensionLoads  []GatesliceExtLoad
	ExtensionChecks []GatesliceExtCheck
	Warnings        []string
}

// gatesliceLayer is one *.md file under extensions/ or overrides/.
type gatesliceLayer struct {
	Path  string // as the plan's messages print it
	Entry string // from the skill directory
	Text  string
}

const (
	gatesliceBegin     = "GATE_MANIFEST v1"
	gatesliceEnd       = "GATE_MANIFEST_END"
	gatesliceUniversal = "universal"
)

var (
	// A whole line: the gate file's prose shows the same comment inline as an example.
	gatesliceAnchor  = regexp.MustCompile(`^<!-- CHECK_LOADED: (\S+) -->[ \t]*$`)
	gatesliceHeading = regexp.MustCompile(`^#{1,6}[ \t]+`)
	gatesliceRow     = regexp.MustCompile(`(?m)^\|[ ]*([a-z][a-z-]*)[ ]*\|([^|]*)\|`)
	gatesliceTypes   = regexp.MustCompile(`^<!-- GATE_TYPES:([^>]*)-->[ \t]*$`)
	gatesliceArm     = regexp.MustCompile(`^<!-- GATE_ARM:[ \t]*([^|]*?)[ \t]*\|[ \t]*(\S+)[ \t]*` +
		`(?:\|[ \t]*skip=([A-Za-z0-9_,-]+)[ \t]*)?-->[ \t]*$`)
	gatesliceKey = map[string]*regexp.Regexp{
		"hooks":      regexp.MustCompile(`(?m)^hooks:[ \t]*(.*)$`),
		"shadows":    regexp.MustCompile(`(?m)^shadows:[ \t]*(.*)$`),
		"gate_types": regexp.MustCompile(`(?m)^gate_types:[ \t]*(.*)$`),
	}
)

var errGatesliceHelp = errors.New("help")

// gatesliceArgs reads the verb's arguments. A value is always the next word; a later option replaces an
// earlier one.
func gatesliceArgs(args []string) (req GatesliceRequest, format string, err error) {
	format = "plan"
	for i := 0; i < len(args); i += 2 {
		opt := args[i]
		switch opt {
		case "--type", "--root", "--file", "--done", "--format":
		case "-h", "--help":
			return req, format, errGatesliceHelp
		default:
			return req, format, fmt.Errorf("gate-slice: unknown argument: %s", opt)
		}
		if i+1 == len(args) {
			return req, format, fmt.Errorf("gate-slice: %s needs a value", opt)
		}
		v := args[i+1]
		switch opt {
		case "--type":
			req.Type = v
		case "--root":
			req.Root = v
		case "--file":
			req.File = v
		case "--done":
			req.Done = gatesliceList(v)
		case "--format":
			format = v
		}
	}
	return req, format, nil
}

func gatesliceTypeGiven(gateType string) error {
	if gateType != "" {
		return nil
	}
	return errors.New("gate-slice: FAIL -- --type is required. The declared gate type is the step's\n" +
		"  already-known phase, never a computation this script may guess at: guessing it\n" +
		"  would emit a plausible plan for the wrong gate.")
}

func gatesliceFormatKnown(format string) error {
	if format == "plan" || format == "json" {
		return nil
	}
	return errors.New("gate-slice: FAIL -- --format must be plan or json.")
}

// gatesliceDirname is the directory part of a path as written: nothing is cleaned, because the layers' paths
// are printed as they were given.
func gatesliceDirname(p string) string {
	t := strings.TrimRight(p, "/")
	if t == "" {
		if p == "" {
			return "."
		}
		return "/"
	}
	i := strings.LastIndexByte(t, '/')
	if i < 0 {
		return "."
	}
	if t = strings.TrimRight(t[:i], "/"); t == "" {
		return "/"
	}
	return t
}

func gatesliceJoin(dir, name string) string {
	if strings.HasSuffix(dir, "/") {
		return dir + name
	}
	return dir + "/" + name
}

// gatesliceText is a file's text with every line end a newline and every byte that is not UTF-8 replaced.
func gatesliceText(data []byte) string {
	s := string([]rune(string(data)))
	return strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(s)
}

// gatesliceList splits a comma list, dropping blanks.
func gatesliceList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = sprintStrip(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func gatesliceManifest(text string) (string, bool) {
	a, b := strings.Index(text, gatesliceBegin), strings.Index(text, gatesliceEnd)
	if a < 0 || b <= a {
		return "", false
	}
	return text[a:b], true
}

func gatesliceField(text, key string) string {
	if m := gatesliceKey[key].FindStringSubmatch(text); m != nil {
		return sprintStrip(m[1])
	}
	return ""
}

// gatesliceTarget is the file a hooks: or shadows: value names, without its section.
func gatesliceTarget(value string) string {
	value, _, _ = strings.Cut(value, "#")
	value, _, _ = strings.Cut(strings.ReplaceAll(value, " ", ""), ",")
	return value
}

func gatesliceEntryTypes(text string) []string {
	v := gatesliceField(text, "gate_types")
	if len(v) >= 2 && v[0] == v[len(v)-1] && (v[0] == '"' || v[0] == '\'') {
		v = sprintStrip(v[1 : len(v)-1])
	}
	if len(v) >= 2 && strings.HasPrefix(v, "[") && strings.HasSuffix(v, "]") {
		v = v[1 : len(v)-1]
	}
	return gatesliceList(v)
}

type gatesliceSpan struct{ first, last int } // 1-based, both inclusive

// gatesliceSpans gives each anchored check its lines, from its own heading (which carries its title and
// scope) to the line before the next anchored check's heading, and the preamble's last line.
func gatesliceSpans(lines []string) (spans map[string]gatesliceSpan, preamble int) {
	type anchor struct {
		heading int // 0-based; the anchor's own line when no heading is above it
		id      string
	}
	var anchors []anchor
	for i, l := range lines {
		m := gatesliceAnchor.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		h := i
		for h >= 0 && !gatesliceHeading.MatchString(lines[h]) {
			h--
		}
		if h < 0 {
			h = i
		}
		anchors = append(anchors, anchor{h, m[1]})
	}
	if len(anchors) == 0 {
		return nil, 0
	}
	spans = map[string]gatesliceSpan{}
	for k, a := range anchors {
		last := len(lines) // one past a file that ends in a newline
		if k+1 < len(anchors) {
			last = anchors[k+1].heading
		}
		spans[a.id] = gatesliceSpan{a.heading + 1, last}
	}
	return spans, anchors[0].heading
}

// gatesliceExtension reads one extension entry: the gate types that select each of its checks, and each
// check's arm line. A malformed line refuses its own check only, at the gate types that select it.
func gatesliceExtension(layer gatesliceLayer) (types map[string][]string, arms map[string]GatesliceExtCheck) {
	types, arms = map[string][]string{}, map[string]GatesliceExtCheck{}
	entryTypes := gatesliceEntryTypes(layer.Text)
	lines := strings.Split(layer.Text, "\n")
	for i, l := range lines {
		m := gatesliceAnchor.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		id := m[1]
		types[id] = entryTypes
		// The first three lines after the anchor that are not blank: types, arm, and what follows the arm.
		var next []string
		var at []int
		for j := i + 1; j < len(lines) && len(next) < 3; j++ {
			if sprintStrip(lines[j]) != "" {
				next, at = append(next, lines[j]), append(at, j+1)
			}
		}
		k := 0
		if len(next) > 0 {
			bare := gatesliceUnindent(next[0])
			if tm := gatesliceTypes.FindStringSubmatch(bare); tm != nil {
				types[id] = gatesliceList(tm[1])
				k = 1
				if bare != next[0] {
					arms[id] = GatesliceExtCheck{ArmError: "types-indented", ArmLine: at[0]}
					continue
				}
			}
		}
		if len(next) <= k || !strings.HasPrefix(gatesliceUnindent(next[k]), "<!-- GATE_ARM") {
			continue
		}
		after := ""
		if len(next) > k+1 {
			after = next[k+1]
		}
		c := gatesliceArmLine(next[k], after)
		c.ArmLine = at[k]
		arms[id] = c
	}
	return types, arms
}

func gatesliceArmLine(line, after string) GatesliceExtCheck {
	m := gatesliceWord(gatesliceArm.FindStringSubmatch(line), 2)
	switch {
	case line != gatesliceUnindent(line):
		return GatesliceExtCheck{ArmError: "indented"}
	case m == nil || m[1] == "":
		return GatesliceExtCheck{ArmError: "no-match"}
	case m[2] != "native":
		return GatesliceExtCheck{ArmError: "count"}
	case strings.HasPrefix(after, "<!-- GATE_TYPES"):
		return GatesliceExtCheck{ArmError: "order"}
	}
	c := GatesliceExtCheck{Arm: m[1]}
	if m[3] != "" {
		c.Skip = strings.Split(m[3], ",")
	}
	return c
}

// gatesliceWord is the match m, or none when its group i holds white space the pattern's own class for a word
// lets through: white space here is what sprintIsSpace says, in a word as at a line's ends. No other cut of the
// line could match then, since the text around the word takes blanks and tabs alone.
func gatesliceWord(m []string, i int) []string {
	if m == nil || strings.ContainsFunc(m[i], sprintIsSpace) {
		return nil
	}
	return m
}

func gatesliceUnindent(s string) string { return sprintLStrip(s) }

// gateslicePlan makes the plan from the gate file's text and the layer files beside it, or refuses. It never
// answers with a plan that leaves out a required check.
func gateslicePlan(file, text, gateType string, doneIDs []string, extensions, overrides []gatesliceLayer) (GateslicePlanResult, error) {
	none := GateslicePlanResult{}
	lines := strings.Split(text, "\n")
	spans, preamble := gatesliceSpans(lines)
	if len(spans) == 0 {
		return none, fmt.Errorf("gate-slice: FAIL -- no standalone '<!-- CHECK_LOADED: <id> -->' anchor lines in\n"+
			"  %s.\n"+
			"  Every required id would resolve to no span and the plan would be the preamble\n"+
			"  alone, which reads as a working narrow slice.", base.ShownName(file))
	}
	block, ok := gatesliceManifest(text)
	if !ok {
		return none, fmt.Errorf("gate-slice: FAIL -- no 'GATE_MANIFEST v1' ... 'GATE_MANIFEST_END' region in %s.\n"+
			"  The required set is unresolvable; a plan built without it would be a guess.", base.ShownName(file))
	}
	p := GateslicePlanResult{File: file, GateType: gateType, ManifestSource: "core"}
	step := "steps/" + file[strings.LastIndexByte(file, '/')+1:]

	bearing := ""
	bearers := 0
	for _, o := range overrides {
		if gatesliceTarget(gatesliceField(o.Text, "shadows")) != step {
			continue
		}
		if b, has := gatesliceManifest(o.Text); has {
			bearers++
			bearing += "    " + base.ShownName(o.Path) + "\n"
			block, p.ManifestSource = b, o.Path
		}
	}
	if bearers > 1 {
		return none, errors.New("gate-slice: FAIL -- two or more overrides/ entries each carry a GATE_MANIFEST\n" +
			"  region:\n" + bearing +
			"  Precedence between two shadows of one section is undefined, so the effective\n" +
			"  required set is undecidable. Picking one would make this plan unattributable.")
	}

	table := map[string][]string{}
	for _, m := range gatesliceRow.FindAllStringSubmatch(block, -1) {
		table[m[1]] = gatesliceList(m[2])
	}
	if len(table) == 0 {
		return none, fmt.Errorf("gate-slice: FAIL -- GATE_MANIFEST parsed zero rows from %s. The required set\n"+
			"  would be empty and the plan would cover the preamble alone.", base.ShownName(p.ManifestSource))
	}
	if _, has := table[gatesliceUniversal]; !has {
		return none, errors.New("gate-slice: FAIL -- GATE_MANIFEST has no 'universal' row. The always-loaded set\n" +
			"  would be unreadable and every universal check would be omitted from the plan.")
	}
	if _, has := table[gateType]; !has || gateType == gatesliceUniversal {
		var declared []string
		for t := range table {
			if t != gatesliceUniversal {
				declared = append(declared, t)
			}
		}
		sort.Strings(declared)
		return none, fmt.Errorf("gate-slice: FAIL -- unknown gate type %s.\n"+
			"  The rendered manifest at %s declares: %s\n"+
			"  ('universal' is the always-loaded row, never a declarable type.)",
			gatesliceQuote(gateType), base.ShownName(p.ManifestSource), strings.Join(declared, ", "))
	}
	for _, id := range append(slices.Clone(table[gatesliceUniversal]), table[gateType]...) {
		if !slices.Contains(p.Required, id) {
			p.Required = append(p.Required, id)
		}
	}

	// An extension's checks live in its own file, so they are a separate load and never a window here.
	for _, e := range extensions {
		if gatesliceTarget(gatesliceField(e.Text, "hooks")) != step {
			continue
		}
		types, arms := gatesliceExtension(e)
		var ids []string
		for id, ts := range types {
			if slices.Contains(ts, gateType) || slices.Contains(ts, gatesliceUniversal) {
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 {
			continue
		}
		sort.Strings(ids)
		p.ExtensionLoads = append(p.ExtensionLoads, GatesliceExtLoad{e.Entry, ids})
		for _, id := range ids {
			c := arms[id]
			c.ID, c.Entry = id, e.Entry
			p.ExtensionChecks = append(p.ExtensionChecks, c)
		}
	}

	var missing []string
	for _, id := range p.Required {
		if _, has := spans[id]; !has {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		return none, fmt.Errorf("gate-slice: FAIL -- %d required check(s) for gate type %s have no\n"+
			"  '<!-- CHECK_LOADED: <id> -->' anchor in %s: %s\n"+
			"  This is H1's FAIL condition at derivation time. A plan omitting them would be\n"+
			"  rejected by H1 one step later and the failure would be attributed to the\n"+
			"  loader instead of to the manifest.",
			len(missing), gatesliceQuote(gateType), base.ShownName(file), strings.Join(missing, ", "))
	}

	p.Omitted = gatesliceList(strings.Join(doneIDs, ","))
	for _, id := range p.Required {
		if !slices.Contains(p.Omitted, id) {
			p.Planned = append(p.Planned, id)
		}
	}
	// A planned check whose anchor has no line of its own (a second anchor under one heading, or an anchor
	// with no heading and no body) would be planned and never read.
	var empty []string
	for _, id := range p.Planned {
		if s := spans[id]; s.last < s.first {
			empty = append(empty, id)
		}
	}
	if len(empty) > 0 {
		return none, fmt.Errorf("gate-slice: FAIL -- %d planned check(s) have an anchor with no lines of its own in %s: %s\n"+
			"  A plan would list them and read none of their text. Give each check its own heading.",
			len(empty), base.ShownName(file), strings.Join(empty, ", "))
	}

	// Ids of another gate type are what a changed gate type looks like on a resume: said, never fatal.
	var ignored []string
	for _, id := range p.Omitted {
		if !slices.Contains(p.Required, id) {
			ignored = append(ignored, id)
		}
	}
	if len(ignored) > 0 {
		p.Warnings = append(p.Warnings, fmt.Sprintf("%d --done id(s) are not required at this gate type and were "+
			"ignored: %s. A checkpoint from another gate type cannot narrow this plan.",
			len(ignored), strings.Join(ignored, ", ")))
	}

	p.FileSize = gatesliceSize(lines)
	for _, s := range gatesliceMerge(preamble, p.Planned, spans) {
		r := GatesliceRead{Offset: s.first, Limit: s.last - s.first + 1}
		for _, id := range p.Planned {
			if at := spans[id].first; s.first <= at && at < s.last {
				r.Checks = append(r.Checks, id)
			}
		}
		p.Reads = append(p.Reads, r)
		p.PlannedSize += gatesliceSize(lines[s.first-1 : max(s.first-1, s.last)])
	}
	return p, nil
}

// gatesliceMerge joins the preamble, always first, and the planned checks' lines into the fewest windows.
func gatesliceMerge(preamble int, planned []string, spans map[string]gatesliceSpan) []gatesliceSpan {
	var all []gatesliceSpan
	for _, id := range planned {
		all = append(all, spans[id])
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].first != all[j].first {
			return all[i].first < all[j].first
		}
		return all[i].last < all[j].last
	})
	out := []gatesliceSpan{{1, preamble}}
	for _, s := range all {
		if top := &out[len(out)-1]; s.first <= top.last+1 {
			top.last = max(top.last, s.last)
		} else {
			out = append(out, s)
		}
	}
	return out
}

func gatesliceSize(lines []string) int {
	n := 0
	for _, l := range lines {
		n += utf8.RuneCountInString(l) + 1
	}
	return n
}

// gatesliceQuote prints a name in single quotes, or in double quotes when it holds a single one.
func gatesliceQuote(s string) string {
	q := "'"
	if strings.Contains(s, "'") && !strings.Contains(s, `"`) {
		q = `"`
	}
	s = strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\r", `\r`, "\t", `\t`).Replace(s)
	if q == "'" {
		s = strings.ReplaceAll(s, "'", `\'`)
	}
	return q + s + q
}

// gatesliceRows is the plan form: offset, limit and the checks, one Read a line.
func gatesliceRows(p GateslicePlanResult) string {
	var b strings.Builder
	for _, r := range p.Reads {
		ids := strings.Join(r.Checks, ",")
		if ids == "" {
			ids = "-"
		}
		fmt.Fprintf(&b, "%d\t%d\t%s\n", r.Offset, r.Limit, ids)
	}
	return b.String()
}

// gatesliceNotes is what is said beside the plan, in either form.
func gatesliceNotes(p GateslicePlanResult) string {
	var b strings.Builder
	pct := 0.0
	if p.FileSize > 0 {
		pct = 100 * float64(p.PlannedSize) / float64(p.FileSize)
	}
	fmt.Fprintf(&b, "gate-slice: %s gate, manifest from %s -- %d required, %d planned in %d Read call(s), %d of %d bytes (%.0f%%)\n",
		p.GateType, base.ShownName(p.ManifestSource), len(p.Required), len(p.Planned), len(p.Reads), p.PlannedSize, p.FileSize, pct)
	if len(p.Omitted) > 0 {
		fmt.Fprintf(&b, "gate-slice: omitted as already verdicted at this nonce: %s\n", strings.Join(p.Omitted, ", "))
	}
	for _, warning := range p.Warnings {
		fmt.Fprintf(&b, "gate-slice: WARNING -- %s\n", base.ShownName(warning))
	}
	for _, e := range p.ExtensionLoads {
		fmt.Fprintf(&b, "gate-slice: ALSO LOAD (extension, separate file): %s -- checks %s\n", base.ShownName(e.Entry), base.ShownName(strings.Join(e.Checks, ",")))
	}
	return b.String()
}

type gatesliceExtJSON struct {
	ID       string    `json:"id"`
	Entry    string    `json:"entry"`
	Arm      string    `json:"arm,omitempty"`
	Count    string    `json:"count,omitempty"`
	Skip     *[]string `json:"skip,omitempty"` // present, and possibly empty, on an armed check only
	ArmError string    `json:"arm_error,omitempty"`
	ArmLine  int       `json:"arm_line,omitempty"`
}

type gatesliceJSON struct {
	File            string             `json:"file"`
	GateType        string             `json:"gate_type"`
	ManifestSource  string             `json:"manifest_source"`
	Required        []string           `json:"required"`
	Omitted         []string           `json:"already_verdicted"`
	Planned         []string           `json:"planned"`
	Reads           []GatesliceRead    `json:"reads"`
	FileSize        int                `json:"file_bytes"`
	PlannedSize     int                `json:"planned_bytes"`
	ExtensionLoads  []GatesliceExtLoad `json:"extension_loads"`
	ExtensionChecks []gatesliceExtJSON `json:"extension_checks"`
}

// gatesliceEncode is the json form: two spaces a level, everything outside ASCII escaped, no null.
func gatesliceEncode(p GateslicePlanResult) (string, error) {
	list := func(s []string) []string { return append([]string{}, s...) }
	out := gatesliceJSON{
		File: p.File, GateType: p.GateType, ManifestSource: p.ManifestSource,
		Required: list(p.Required), Omitted: list(p.Omitted), Planned: list(p.Planned),
		Reads: []GatesliceRead{}, FileSize: p.FileSize, PlannedSize: p.PlannedSize,
		ExtensionLoads: append([]GatesliceExtLoad{}, p.ExtensionLoads...), ExtensionChecks: []gatesliceExtJSON{},
	}
	for _, r := range p.Reads {
		r.Checks = list(r.Checks)
		out.Reads = append(out.Reads, r)
	}
	for _, c := range p.ExtensionChecks {
		e := gatesliceExtJSON{ID: c.ID, Entry: c.Entry, Arm: c.Arm, ArmError: c.ArmError, ArmLine: c.ArmLine}
		if c.Arm != "" {
			skip := list(c.Skip)
			e.Count, e.Skip = "native", &skip
		}
		out.ExtensionChecks = append(out.ExtensionChecks, e)
	}
	var raw bytes.Buffer
	enc := json.NewEncoder(&raw)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		return "", err
	}
	var b strings.Builder
	for _, r := range raw.String() {
		switch {
		case r < 0x7f:
			b.WriteRune(r)
		case r <= 0xffff:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			r -= 0x10000
			fmt.Fprintf(&b, `\u%04x\u%04x`, 0xd800+(r>>10), 0xdc00+(r&0x3ff))
		}
	}
	return b.String(), nil
}
