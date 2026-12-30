package checks

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// The rule word of every finding about the gate manifest.
const (
	ManifestRuleMissing   = "manifest-missing" // an id the manifest names that no anchor carries
	ManifestRuleOrphan    = "manifest-orphan"  // an anchor no manifest row and no gate_types: claims
	ManifestRuleGM1       = "GM1"              // a check an extension defines as a heading, with no anchor and no row
	ManifestRuleGM2       = "GM2"              // a gate_types: declaration no gate can act on
	ManifestRuleGM4       = "GM4"              // a carry_by_gate: or read_roots: declaration that cannot carry
	ManifestRuleCarryBind = "CARRY-BIND"       // carry_exclude and the transient paths disagree
)

const (
	manifestBegin     = "GATE_MANIFEST v1"
	manifestEnd       = "GATE_MANIFEST_END"
	manifestUniversal = "universal"
)

type manifestInput struct {
	Path       string // the gate file as named
	Text       string
	Located    bool // the layers beside the file could be looked for
	Extensions []manifestLayer
	Overrides  []manifestLayer
}

// manifestLayer is one *.md file under extensions/ or overrides/.
type manifestLayer struct {
	Entry string // from the skill directory
	Raw   string
	Text  string
}

type manifestAnswer struct {
	Refused                     string // why there is no verdict; nothing else is set beside it
	Path, Source                string
	Located                     bool
	Core, Extension, Override   int // distinct anchors by layer
	Anchors, IDs                int
	Types                       []string // the manifest's rows
	Declared                    []string // "<id>-><type>|<type>"
	Missing, Orphan, Unloadable []string
	Unactable                   []string // entries whose gate_types: no gate can act on
	Findings                    []base.Finding
}

var (
	manifestHeading = regexp.MustCompile(`^#{1,6}[ \t]+(.*?)[ \t]*$`)
	manifestRow     = regexp.MustCompile(`(?m)^\|[ ]*([a-z][a-z-]*)[ ]*\|([^|]*)\|`)
	manifestTypes   = regexp.MustCompile(`^<!-- GATE_TYPES:([^>]*)-->[ \t]*$`)
)

// manifestText is a file's text with every line end a newline and every byte that is not UTF-8 replaced.
func manifestText(data []byte) string {
	return strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(string([]rune(string(data))))
}

// manifestSpace is every character that separates or pads a value: ASCII's, the four file separators, and the
// spaces and line ends outside ASCII.
func manifestSpace(r rune) bool {
	switch {
	case r >= 0x09 && r <= 0x0d, r >= 0x1c && r <= 0x20, r >= 0x2000 && r <= 0x200a:
		return true
	}
	switch r {
	case 0x85, 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000:
		return true
	}
	return false
}

func manifestTrim(s string) string { return strings.TrimFunc(s, manifestSpace) }

// manifestList splits a comma list, dropping blanks.
func manifestList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = manifestTrim(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// manifestAnchor is the check id of an anchor line: the whole line, with nothing before or after it.
func manifestAnchor(line string) (string, bool) {
	id, ok := strings.CutPrefix(line, "<!-- CHECK_LOADED: ")
	if ok {
		id, ok = strings.CutSuffix(id, " -->")
	}
	if !ok || id == "" || strings.IndexFunc(id, manifestSpace) >= 0 {
		return "", false
	}
	return id, true
}

// manifestAnchors is every anchor of a text and the line it is first on.
func manifestAnchors(text string) map[string]int {
	out := map[string]int{}
	for i, l := range strings.Split(text, "\n") {
		if id, ok := manifestAnchor(l); ok && out[id] == 0 {
			out[id] = i + 1
		}
	}
	return out
}

func manifestRegion(text string) (string, bool) {
	a, b := strings.Index(text, manifestBegin), strings.Index(text, manifestEnd)
	if a < 0 || b <= a {
		return "", false
	}
	return text[a:b], true
}

// manifestField is the value of the first line that opens with `key:`.
func manifestField(text, key string) (value string, line int) {
	for i, l := range strings.Split(text, "\n") {
		if v, ok := strings.CutPrefix(l, key+":"); ok {
			return manifestTrim(v), i + 1
		}
	}
	return "", 0
}

func manifestUnquote(v string) string {
	if v = manifestTrim(v); len(v) >= 2 && v[0] == v[len(v)-1] && (v[0] == '"' || v[0] == '\'') {
		return manifestTrim(v[1 : len(v)-1])
	}
	return v
}

// manifestTarget is the file a hooks: or shadows: value names first, without its section.
func manifestTarget(value string) string {
	value, _, _ = strings.Cut(value, "#")
	value, _, _ = strings.Cut(strings.ReplaceAll(value, " ", ""), ",")
	return value
}

func manifestEntryTypes(text string) []string {
	v, _ := manifestField(text, "gate_types")
	v = manifestUnquote(v)
	if len(v) >= 2 && v[0] == '[' && v[len(v)-1] == ']' {
		v = v[1 : len(v)-1]
	}
	return manifestList(v)
}

// manifestCheckTypes gives each anchored check of an entry its gate types: those of a GATE_TYPES line directly
// after its anchor, blank lines aside, else the entry's.
func manifestCheckTypes(text string, entry []string) map[string][]string {
	out, lines := map[string][]string{}, strings.Split(text, "\n")
	for i, l := range lines {
		id, ok := manifestAnchor(l)
		if !ok {
			continue
		}
		out[id] = entry
		for _, next := range lines[i+1:] {
			if next = strings.TrimLeftFunc(next, manifestSpace); next == "" {
				continue
			}
			if m := manifestTypes.FindStringSubmatch(next); m != nil {
				out[id] = manifestList(m[1])
			}
			break
		}
	}
	return out
}

// manifestHeadings is every heading's text, in order.
func manifestHeadings(text string) []string {
	var out []string
	for _, l := range strings.Split(text, "\n") {
		if m := manifestHeading.FindStringSubmatch(l); m != nil {
			out = append(out, m[1])
		}
	}
	return out
}

// manifestLetters is every letter whose lower-case form is more than one letter, each followed by that form.
var manifestLetters = func() []string {
	out := []string{"\u00df", "ss", "\u1e9e", "ss", "\u0130", "i\u0307", "\u0149", "\u02bcn", "\u01f0", "j\u030c",
		"\u1e96", "h\u0331", "\u1e97", "t\u0308", "\u1e98", "w\u030a", "\u1e99", "y\u030a", "\u1e9a", "a\u02be",
		"\ufb00", "ff", "\ufb01", "fi", "\ufb02", "fl", "\ufb03", "ffi", "\ufb04", "ffl", "\ufb05", "st", "\ufb06", "st",
		"\u0587", "\u0565\u0582", "\ufb13", "\u0574\u0576", "\ufb14", "\u0574\u0565", "\ufb15", "\u0574\u056b",
		"\ufb16", "\u057e\u0576", "\ufb17", "\u0574\u056d",
		"\u0390", "\u03b9\u0308\u0301", "\u03b0", "\u03c5\u0308\u0301",
		"\u1f50", "\u03c5\u0313", "\u1f52", "\u03c5\u0313\u0300", "\u1f54", "\u03c5\u0313\u0301", "\u1f56", "\u03c5\u0313\u0342",
		"\u1fb2", "\u1f70\u03b9", "\u1fb3", "\u03b1\u03b9", "\u1fb4", "\u03ac\u03b9", "\u1fb6", "\u03b1\u0342",
		"\u1fb7", "\u03b1\u0342\u03b9", "\u1fbc", "\u03b1\u03b9",
		"\u1fc2", "\u1f74\u03b9", "\u1fc3", "\u03b7\u03b9", "\u1fc4", "\u03ae\u03b9", "\u1fc6", "\u03b7\u0342",
		"\u1fc7", "\u03b7\u0342\u03b9", "\u1fcc", "\u03b7\u03b9",
		"\u1fd2", "\u03b9\u0308\u0300", "\u1fd3", "\u03b9\u0308\u0301", "\u1fd6", "\u03b9\u0342", "\u1fd7", "\u03b9\u0308\u0342",
		"\u1fe2", "\u03c5\u0308\u0300", "\u1fe3", "\u03c5\u0308\u0301", "\u1fe4", "\u03c1\u0313", "\u1fe6", "\u03c5\u0342",
		"\u1fe7", "\u03c5\u0308\u0342",
		"\u1ff2", "\u1f7c\u03b9", "\u1ff3", "\u03c9\u03b9", "\u1ff4", "\u03ce\u03b9", "\u1ff6", "\u03c9\u0342",
		"\u1ff7", "\u03c9\u0342\u03b9", "\u1ffc", "\u03c9\u03b9"}
	for i := rune(0); i < 48; i++ { // the Greek vowels with a breathing and an iota below
		out = append(out, string(0x1f80+i), string([]rune{0x1f00, 0x1f20, 0x1f60}[i/16]+i%8)+"\u03b9")
	}
	return out
}()

var manifestLonger = strings.NewReplacer(manifestLetters...)

// manifestNorm is a heading's text for comparing: no marks before it, one space between words, A to Z as a to
// z, every other character as it is.
func manifestNorm(s string) string {
	s = manifestTrim(strings.TrimLeft(manifestTrim(s), "#"))
	b := []byte(strings.Join(strings.FieldsFunc(s, manifestSpace), " "))
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// manifestOther stands in manifestWider's text for any character outside ASCII that is held to be a letter.
const manifestOther = '\u00e9'

// manifestWider is manifestNorm with every letter outside ASCII that some reader takes for ASCII ones written as
// those, and every other made one and the same. It never says that two headings are the same, only that they might
// be: which letters outside ASCII differ in case alone is not asked. Kept as they
// are: what stands below U+00C0 but for the three letters there, the signs U+00D7 and U+00F7, and the blocks U+2000 to
// U+206F and U+3000 to U+303F. Every other character outside ASCII is held to be a letter, an arrow too.
func manifestWider(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\u017f':
			return 's'
		case r == '\u212a':
			return 'k'
		case r < 0xc0 && r != 0xaa && r != 0xb5 && r != 0xba, r == 0xd7, r == 0xf7, r >= 0x2000 && r <= 0x206f, r >= 0x3000 && r <= 0x303f:
			return r
		}
		return manifestOther
	}, manifestLonger.Replace(manifestNorm(s)))
}

// manifestClaim says whether an override replaces the manifest's section.
type manifestClaim int

const (
	manifestClaimNo manifestClaim = iota
	manifestClaimYes
	manifestClaimUnsure // it does only if characters outside ASCII that differ are taken as the same
)

// manifestShadows says whether a shadows: value replaces the manifest's section of the gate file. The value is a
// comma list of `file#section`; a part with no file has the file of the part before it, and a part with no section
// is the whole file. above is the headings before the manifest, the last of them its own.
func manifestShadows(value, step string, above []string) manifestClaim {
	value = manifestUnquote(value)
	claim := manifestClaimNo
	take := func(section string) {
		if got := manifestSection(manifestTrim(section), above); claim != manifestClaimYes && got != manifestClaimNo {
			claim = got
		}
	}
	// The whole value after the first mark too: a heading may hold a comma.
	if _, section, _ := strings.Cut(value, "#"); manifestTarget(value) == step {
		take(section)
	}
	file := ""
	for _, part := range manifestList(value) {
		name, section, _ := strings.Cut(part, "#")
		if name = strings.ReplaceAll(manifestTrim(name), " ", ""); name != "" {
			file = name
		}
		if file == step {
			take(section)
		}
	}
	return claim
}

// manifestSection says whether a section is the last heading of above: it is that heading's text, or the last is
// the first heading that holds it. Where letters outside ASCII decide which heading that is, the answer is unsure;
// between texts that are ASCII throughout it never is.
func manifestSection(section string, above []string) manifestClaim {
	if section == "" {
		return manifestClaimYes
	}
	if len(above) == 0 {
		return manifestClaimNo
	}
	own, earlier := above[len(above)-1], above[:len(above)-1]
	want, wide := manifestNorm(section), manifestWider(section)
	holds := func(h string) bool { return strings.Contains(manifestNorm(h), want) }
	might := func(h string) bool { return holds(h) || strings.Contains(manifestWider(h), wide) }
	switch {
	case want == manifestNorm(own):
		return manifestClaimYes
	case wide == manifestWider(own):
		return manifestClaimUnsure
	case want == "" || !might(own) || slices.ContainsFunc(earlier, holds):
		return manifestClaimNo
	case !holds(own) || slices.ContainsFunc(earlier, might):
		return manifestClaimUnsure
	}
	return manifestClaimYes
}

func manifestDecide(in manifestInput) manifestAnswer {
	no := func(format string, a ...any) manifestAnswer {
		return manifestAnswer{Refused: fmt.Sprintf(format, a...)}
	}
	core := manifestAnchors(in.Text)
	if len(core) == 0 {
		return no("no '<!-- CHECK_LOADED: <id> -->' anchors in %s; the resolve would compare against an empty set", in.Path)
	}
	block, ok := manifestRegion(in.Text)
	if !ok {
		return no("no '%s' … '%s' region in %s", manifestBegin, manifestEnd, in.Path)
	}
	above := manifestHeadings(in.Text[:strings.Index(in.Text, manifestBegin)])
	step := "steps/" + in.Path[strings.LastIndexByte(in.Path, '/')+1:]

	a := manifestAnswer{Path: in.Path, Source: "core", Located: in.Located, Core: len(core)}
	type place struct {
		path string
		line int
	}
	anchors := map[string]place{}
	add := func(path string, found map[string]int) {
		for id, line := range found {
			if _, has := anchors[id]; !has {
				anchors[id] = place{path, line}
			}
		}
	}
	add(in.Path, core)

	// Which table the lead loads.
	var bearing, empty, hidden, unsure []string
	fromOverrides := map[string]bool{}
	for _, o := range in.Overrides {
		value, _ := manifestField(o.Text, "shadows")
		first := manifestTarget(value) == step
		region, has := manifestRegion(o.Text)
		claim := manifestShadows(value, step, above)
		switch shadows := claim == manifestClaimYes; {
		case claim == manifestClaimUnsure:
			unsure = append(unsure, fmt.Sprintf("%s (shadows: %s)", o.Entry, value))
		case shadows && !has:
			empty = append(empty, o.Entry)
		case shadows && !first:
			hidden = append(hidden, o.Entry)
		case first && has:
			bearing = append(bearing, o.Entry)
			block = region
		}
		if first {
			found := manifestAnchors(o.Text)
			for id := range found {
				fromOverrides[id] = true
			}
			add(o.Entry, found)
		}
	}
	switch {
	case len(unsure) > 0:
		return no("whether an overrides/ entry replaces the manifest section '%s' cannot be told, because the heading it names differs from that one in characters outside ASCII: %s. Write the heading as it is in %s",
			above[len(above)-1], strings.Join(unsure, ", "), step)
	case len(empty) > 0:
		return no("an overrides/ entry replaces the manifest section and carries no '%s' … '%s' region: %s. The lead would load no row at all",
			manifestBegin, manifestEnd, strings.Join(empty, ", "))
	case len(hidden) > 0:
		return no("an overrides/ entry replaces the manifest section and its shadows: value does not open with %s, so the gate's read plan does not see it: %s. Name that file first, unquoted",
			step, strings.Join(hidden, ", "))
	case len(bearing) > 1:
		return no("two or more overrides/ entries each carry a GATE_MANIFEST region: %s. Which one the lead loads is undecided",
			strings.Join(bearing, ", "))
	case len(bearing) == 1:
		a.Source = bearing[0]
	}
	manifestPath := in.Path
	if a.Source != "core" {
		manifestPath = a.Source
	}

	ids := map[string]bool{}
	for _, m := range manifestRow.FindAllStringSubmatch(block, -1) {
		a.Types = append(a.Types, m[1])
		for _, id := range manifestList(m[2]) {
			ids[id] = true
		}
	}
	if len(a.Types) == 0 {
		return no("the GATE_MANIFEST region of %s holds no row; the resolve would compare nothing", a.Source)
	}
	if !slices.Contains(a.Types, manifestUniversal) {
		return no("the GATE_MANIFEST region of %s has no '%s' row, the set every gate loads", a.Source, manifestUniversal)
	}

	// What the extensions add. A gate_types: declaration claims a check only at a type the manifest has a row for.
	unactable := func(e manifestLayer, line int, format string, v ...any) {
		a.Unactable = append(a.Unactable, e.Entry)
		a.Findings = append(a.Findings, base.Finding{Rule: ManifestRuleGM2, Path: e.Entry, Line: line,
			Text: "a gate_types: declaration that cannot load: " + fmt.Sprintf(format, v...)})
	}
	fromExtensions := map[string]bool{}
	declared := map[string][]string{}
	type head struct {
		id string
		place
	}
	var heads []head
	for _, e := range in.Extensions {
		entry := manifestEntryTypes(e.Text)
		_, typesLine := manifestField(e.Text, "gate_types")
		hooks, _ := manifestField(e.Text, "hooks")
		if manifestTarget(hooks) != step {
			declares := len(entry) > 0
			for _, types := range manifestCheckTypes(e.Text, nil) {
				declares = declares || len(types) > 0
			}
			if declares {
				unactable(e, typesLine, "the entry hooks '%s', not '%s', where the manifest is", manifestTarget(hooks), step)
			}
			continue
		}
		found := manifestAnchors(e.Text)
		for id := range found {
			fromExtensions[id] = true
		}
		add(e.Entry, found)
		if len(entry) > 0 && len(found) == 0 {
			unactable(e, typesLine, "%s is declared and the entry carries no '<!-- CHECK_LOADED: <id> -->' anchor, so there is no check to load",
				strings.Join(entry, ","))
		}
		unknown := map[string]bool{}
		note := func(types []string) (known []string) {
			for _, t := range types {
				if slices.Contains(a.Types, t) {
					known = append(known, t)
				} else {
					unknown[t] = true
				}
			}
			return known
		}
		if len(found) > 0 {
			note(entry)
		}
		for id, types := range manifestCheckTypes(e.Text, entry) {
			if known := note(types); len(known) > 0 {
				declared[id] = known
			}
		}
		if len(unknown) > 0 {
			unactable(e, typesLine, "no manifest row for %s (rows: %s)", strings.Join(manifestSorted(unknown), ", "), strings.Join(a.Types, " "))
		}
		// Headings are looked for in the lines as they are in the file and as every reader of the text ends them.
		for _, text := range []string{e.Text, e.Raw} {
			for i, l := range strings.Split(text, "\n") {
				if id, ok := ManifestCheckHeadID(l); ok {
					heads = append(heads, head{id, place{e.Entry, i + 1}})
				}
			}
		}
	}
	for _, id := range manifestSorted(declared) {
		ids[id] = true
		a.Declared = append(a.Declared, id+"->"+strings.Join(declared[id], "|"))
	}

	for _, id := range manifestSorted(ids) {
		if _, has := anchors[id]; !has {
			a.Missing = append(a.Missing, id)
			a.Findings = append(a.Findings, base.Finding{Rule: ManifestRuleMissing, Path: manifestPath,
				Text: fmt.Sprintf("the manifest names %s and no '<!-- CHECK_LOADED: %s -->' anchor exists", id, id)})
		}
	}
	for _, id := range manifestSorted(anchors) {
		if !ids[id] {
			a.Orphan = append(a.Orphan, id)
			a.Findings = append(a.Findings, base.Finding{Rule: ManifestRuleOrphan, Path: anchors[id].path, Line: anchors[id].line,
				Text: fmt.Sprintf("the anchor of %s is claimed by no manifest row and no gate_types: declaration, so no gate loads it", id)})
		}
	}
	unloadable := map[string]place{}
	for _, h := range heads {
		if _, has := anchors[h.id]; has || ids[h.id] {
			continue
		}
		if _, has := unloadable[h.id]; !has {
			unloadable[h.id] = h.place
		}
	}
	for _, id := range manifestSorted(unloadable) {
		a.Unloadable = append(a.Unloadable, id)
		a.Findings = append(a.Findings, base.Finding{Rule: ManifestRuleGM1, Path: unloadable[id].path, Line: unloadable[id].line,
			Text: fmt.Sprintf("check %s is defined as a heading, has no anchor and is named by no manifest row, so no gate loads it. "+
				"Give it an anchor and its entry a gate_types: in one change, or delete it if it is retired", id)})
	}
	a.Extension, a.Override = len(fromExtensions), len(fromOverrides)
	a.Anchors, a.IDs = len(anchors), len(ids)
	return a
}

func manifestSorted[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func manifestReport(a manifestAnswer) string {
	list := func(ids []string) string {
		if len(ids) == 0 {
			return "none"
		}
		return strings.Join(ids, " ")
	}
	var b strings.Builder
	if !a.Located {
		fmt.Fprintf(&b, "layers: NOT RESOLVED — '%s' is not <…>/%s%s, so the overrides/ and extensions/ beside it cannot be located\n",
			base.ShownName(a.Path), manifestSkill, manifestStepName)
	}
	fmt.Fprintf(&b, "manifest source: %s\n", base.ShownName(a.Source))
	fmt.Fprintf(&b, "anchor sources: core(%d) + extensions(%d) + overrides(%d) = %d unique\n", a.Core, a.Extension, a.Override, a.Anchors)
	fmt.Fprintf(&b, "rows: %s\n", strings.Join(a.Types, " "))
	fmt.Fprintf(&b, "manifest ids: %d   anchors: %d\n", a.IDs, a.Anchors)
	fmt.Fprintf(&b, "extension gate_types: %s\n", list(a.Declared))
	fmt.Fprintf(&b, "MISSING (manifest id, no anchor): %s\n", list(a.Missing))
	fmt.Fprintf(&b, "ORPHAN  (anchor, no manifest claim): %s\n", list(a.Orphan))
	fmt.Fprintf(&b, "UNLOADABLE (check heading, no anchor and no row): %s\n", list(a.Unloadable))
	if len(a.Findings) == 0 {
		fmt.Fprintf(&b, "%s: PASS — both directions resolve\n", ManifestVerb)
	}
	return b.String()
}

// manifestValues is the answer for a Go caller; a list is one item a line.
func manifestValues(a manifestAnswer) map[string]string {
	layers := "resolved"
	if !a.Located {
		layers = "not-resolved"
	}
	lines := func(s []string) string { return strings.Join(s, "\n") }
	return map[string]string{
		"layers": layers, "manifest_source": a.Source, "rows": lines(a.Types),
		"manifest_ids": strconv.Itoa(a.IDs), "anchors": strconv.Itoa(a.Anchors),
		"missing": lines(a.Missing), "orphan": lines(a.Orphan), "unloadable": lines(a.Unloadable),
		"gate_types": lines(a.Declared), "gate_types_refused": lines(a.Unactable),
	}
}
