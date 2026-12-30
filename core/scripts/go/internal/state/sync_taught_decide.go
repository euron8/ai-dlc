package state

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/prov"
)

// The rules sync taught-schema reports under.
const (
	syncTaughtRuleStale    = "sync-taught-stale"
	syncTaughtRuleHand     = "sync-taught-hand-written"
	syncTaughtRuleProfile  = "sync-taught-profile"
	syncTaughtRuleUnclosed = "sync-taught-unclosed"
)

// syncTaughtVerdictFile and syncTaughtVerdictSlug: the second taught schema, which sits beside the
// provenance schema, and the name of its generated regions.
const (
	syncTaughtVerdictFile = "gate-adjudication-verdict.json"
	syncTaughtVerdictSlug = "gate-adjudication-verdict"
)

// syncTaughtField is one field of the provenance schema as an example shows it.
type syncTaughtField struct{ Name, Placeholder, Doc string }

// syncTaughtProfile is one view of the field list.
type syncTaughtProfile struct {
	Fields []string          // in the order shown
	Pin    map[string]string // a value shown in place of the field's placeholder
}

// syncTaughtProv is what the examples are rendered from in the provenance schema.
type syncTaughtProv struct {
	Open, Close, Marker, Slug string
	Fields                    map[string]syncTaughtField
	Profiles                  map[string]syncTaughtProfile
}

// syncTaughtProfileName reports whether a key is a profile's name: lower-case ASCII letters, digits and
// hyphens. Any other key under profiles (a comment) is no profile.
func syncTaughtProfileName(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if c := s[i]; (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return true
}

// syncTaughtText is an object's value for a key as a string. A key that is not there is "": a value that
// is there and is not a string is an error.
func syncTaughtText(v syncJSON, key, at string) (string, error) {
	x, ok := v.get(key)
	if !ok {
		return "", nil
	}
	if x.Kind != syncJSONString {
		return "", fmt.Errorf("%s.%s is not a string but a %s", at, key, x.kindName())
	}
	return x.Text, nil
}

// syncTaughtProvOf reads the provenance schema for rendering. Anything an example could not be rendered
// from as written is an error, never a shorter example.
func syncTaughtProvOf(data []byte) (syncTaughtProv, error) {
	top, err := syncJSONParse(data)
	if err != nil {
		return syncTaughtProv{}, err
	}
	if top.Kind != syncJSONObject {
		return syncTaughtProv{}, errors.New("not a JSON object")
	}
	p := syncTaughtProv{Fields: map[string]syncTaughtField{}, Profiles: map[string]syncTaughtProfile{}}
	env, _ := top.get("envelope")
	if env.Kind != syncJSONObject {
		return syncTaughtProv{}, errors.New("envelope is not an object")
	}
	for _, f := range []struct {
		from syncJSON
		key  string
		to   *string
	}{{env, "open", &p.Open}, {env, "close", &p.Close}, {env, "marker", &p.Marker}, {top, "region_slug", &p.Slug}} {
		s, err := syncTaughtText(f.from, f.key, "the schema")
		if err != nil {
			return syncTaughtProv{}, err
		}
		if s == "" {
			return syncTaughtProv{}, fmt.Errorf("%s is missing or empty", f.key)
		}
		*f.to = s
	}
	fields, _ := top.get("fields")
	if fields.Kind != syncJSONArray {
		return syncTaughtProv{}, errors.New("fields is not a list")
	}
	var order []string
	for i, f := range fields.Items {
		at := fmt.Sprintf("fields[%d]", i)
		if f.Kind != syncJSONObject {
			return syncTaughtProv{}, fmt.Errorf("%s is not an object", at)
		}
		var one syncTaughtField
		for _, g := range []struct {
			key string
			to  *string
		}{{"name", &one.Name}, {"placeholder", &one.Placeholder}, {"doc", &one.Doc}} {
			if *g.to, err = syncTaughtText(f, g.key, at); err != nil {
				return syncTaughtProv{}, err
			}
		}
		if one.Name == "" {
			return syncTaughtProv{}, fmt.Errorf("%s has no name", at)
		}
		if _, twice := p.Fields[one.Name]; twice {
			return syncTaughtProv{}, fmt.Errorf("the field %s is declared twice", one.Name)
		}
		p.Fields[one.Name] = one
		order = append(order, one.Name)
	}
	profiles, _ := top.get("profiles")
	if profiles.Kind != syncJSONObject {
		return syncTaughtProv{}, errors.New("profiles is not an object")
	}
	for _, name := range profiles.Keys {
		if !syncTaughtProfileName(name) {
			continue
		}
		at := "profiles." + name
		raw, _ := profiles.get(name)
		if raw.Kind != syncJSONObject {
			return syncTaughtProv{}, fmt.Errorf("%s is not an object", at)
		}
		prof := syncTaughtProfile{Pin: map[string]string{}}
		list, has := raw.get("fields")
		switch {
		case has && list.Kind == syncJSONString && list.Text == "*":
			prof.Fields = append(prof.Fields, order...)
		case has && list.Kind == syncJSONArray:
			for _, item := range list.Items {
				if _, known := p.Fields[item.Text]; item.Kind != syncJSONString || !known {
					return syncTaughtProv{}, fmt.Errorf("%s.fields names something that is no declared field", at)
				}
				prof.Fields = append(prof.Fields, item.Text)
			}
		default:
			return syncTaughtProv{}, fmt.Errorf("%s.fields is neither \"*\" nor a list of field names", at)
		}
		if pin, has := raw.get("pin"); has {
			if pin.Kind != syncJSONObject {
				return syncTaughtProv{}, fmt.Errorf("%s.pin is not an object", at)
			}
			for _, k := range pin.Keys {
				if prof.Pin[k], err = syncTaughtText(pin, k, at+".pin"); err != nil {
					return syncTaughtProv{}, err
				}
			}
		}
		p.Profiles[name] = prof
	}
	return p, nil
}

// syncTaughtProvRender is the provenance example of one profile: a fence, the opening line, one line a
// field ("name: value", the pinned value before the placeholder), a field's comment after "# " starting at
// column 45 or one space after a longer line, the closing line, the fence.
func syncTaughtProvRender(p syncTaughtProv, profile string) string {
	lines := []string{"```", p.Open}
	prof := p.Profiles[profile]
	for _, name := range prof.Fields {
		f := p.Fields[name]
		value, pinned := prof.Pin[name]
		if !pinned {
			value = f.Placeholder
		}
		line := name + ": " + value
		if f.Doc != "" {
			pad := 44 - utf8.RuneCountInString(line)
			if pad < 1 {
				pad = 1
			}
			line += strings.Repeat(" ", pad) + "# " + f.Doc
		}
		lines = append(lines, line)
	}
	lines = append(lines, p.Close, "```")
	return strings.Join(lines, "\n")
}

// syncTaughtVerdictOf reads the verdict schema: its marker, and its taught example as a fenced JSON text.
func syncTaughtVerdictOf(data []byte) (marker, example string, err error) {
	top, err := syncJSONParse(data)
	if err != nil {
		return "", "", err
	}
	env, _ := top.get("envelope")
	if marker, err = syncTaughtText(env, "marker", "envelope"); err != nil {
		return "", "", err
	}
	if marker == "" {
		return "", "", errors.New("envelope.marker is missing or empty")
	}
	ex, has := top.get("taught_example")
	if !has {
		return "", "", errors.New("taught_example is missing")
	}
	body, err := syncJSONPretty(ex)
	if err != nil {
		return "", "", err
	}
	return marker, "```json\n" + body + "\n```", nil
}

// syncTaughtKind is one taught schema: how its regions are named, what marks its examples, and what each
// profile renders.
type syncTaughtKind struct {
	Slug, Source, Marker string
	Renders              map[string]string // profile -> the example
	begin                *regexp.Regexp
	end                  string
}

// syncTaughtKindOf makes a kind. The line that opens a region names the kind, the profile and the schema
// file; the line that closes one names the kind.
func syncTaughtKindOf(slug, source, marker string, renders map[string]string) syncTaughtKind {
	return syncTaughtKind{Slug: slug, Source: source, Marker: marker, Renders: renders,
		begin: regexp.MustCompile("<!-- BEGIN GENERATED: " + regexp.QuoteMeta(slug) + "/([a-z0-9-]+) — source: " +
			regexp.QuoteMeta(".claude/schemas/"+source) + "; do not edit by hand -->"),
		end: "<!-- END GENERATED: " + slug + " -->"}
}

// syncTaughtKinds is the two kinds, the provenance block first.
func syncTaughtKinds(p syncTaughtProv, source, verdictMarker, verdictExample string) []syncTaughtKind {
	renders := map[string]string{}
	for name := range p.Profiles {
		renders[name] = syncTaughtProvRender(p, name)
	}
	return []syncTaughtKind{
		syncTaughtKindOf(p.Slug, source, p.Marker, renders),
		syncTaughtKindOf(syncTaughtVerdictSlug, syncTaughtVerdictFile, verdictMarker, map[string]string{"example": verdictExample}),
	}
}

func (k syncTaughtKind) known() string {
	names := make([]string, 0, len(k.Renders))
	for n := range k.Renders {
		names = append(names, n)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

// syncTaughtNormal reads a file's bytes as text: UTF-8, with a carriage return and line feed, or a carriage
// return alone, read as one line feed.
func syncTaughtNormal(data []byte) (string, error) {
	if !utf8.Valid(data) {
		return "", errors.New("not UTF-8")
	}
	s := strings.ReplaceAll(string(data), "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n"), nil
}

// syncTaughtNote is one thing found in a file, at a line.
type syncTaughtNote struct {
	Rule string
	Line int
	Text string
}

func syncTaughtLine(content string, at int) int { return strings.Count(content[:at], "\n") + 1 }

// syncTaughtFile is what the regions of one file come to.
type syncTaughtFile struct {
	Next     string           // the text with every region holding what its schema renders now
	Rendered int              // regions seen
	Stale    []syncTaughtNote // regions that held something else
	Broken   []syncTaughtNote // a profile nobody declares, a region never closed: the file is not rewritten
}

// syncTaughtRegions renders every generated region of a text. A region runs from its opening line to the
// next closing line of its kind; what stands between, less the line feeds around it, is compared with the
// example. A region in which another region of either kind opens is not closed. The first broken region
// ends the reading of the file. Every line number is the line in the text as given.
func syncTaughtRegions(content string, kinds []syncTaughtKind) syncTaughtFile {
	f := syncTaughtFile{Next: content}
	type begin struct {
		start, after int
		profile      string
		kind         syncTaughtKind
	}
	var begins []begin
	for _, k := range kinds {
		for _, m := range k.begin.FindAllStringSubmatchIndex(content, -1) {
			begins = append(begins, begin{m[0], m[1], content[m[2]:m[3]], k})
		}
	}
	sort.Slice(begins, func(i, j int) bool { return begins[i].start < begins[j].start })
	var out strings.Builder
	cursor := 0
	for i, b := range begins {
		k, line := b.kind, syncTaughtLine(content, b.start)
		want, known := k.Renders[b.profile]
		if !known {
			f.Broken = append(f.Broken, syncTaughtNote{syncTaughtRuleProfile, line,
				"unknown " + k.Slug + " profile '" + b.profile + "'; known: " + k.known()})
			return f
		}
		end := strings.Index(content[b.after:], k.end)
		if end < 0 || (i+1 < len(begins) && begins[i+1].start < b.after+end) {
			f.Broken = append(f.Broken, syncTaughtNote{syncTaughtRuleUnclosed, line,
				"a generated region for '" + k.Slug + "/" + b.profile + "' is not closed with '" + k.end + "' before the next one opens or the file ends"})
			return f
		}
		end += b.after
		f.Rendered++
		if strings.Trim(content[b.after:end], "\n") != want {
			f.Stale = append(f.Stale, syncTaughtNote{syncTaughtRuleStale, line,
				"the generated '" + k.Slug + "/" + b.profile + "' example is not what schemas/" + k.Source + " renders now; do not edit the region by hand: the schema is the source"})
		}
		out.WriteString(content[cursor:b.after])
		out.WriteString("\n" + want + "\n")
		cursor = end
	}
	out.WriteString(content[cursor:])
	f.Next = out.String()
	return f
}

// syncTaughtFences finds the fenced blocks of a text, in order: a line that starts with three backticks
// opens one, and the next line that starts with three backticks closes it. Each is {where it opens, where
// its body starts, where its body ends}.
func syncTaughtFences(content string) [][3]int {
	next := func(from int) int {
		for from <= len(content) {
			i := strings.Index(content[from:], "```")
			if i < 0 {
				return -1
			}
			i += from
			if i == 0 || content[i-1] == '\n' {
				return i
			}
			from = i + 1
		}
		return -1
	}
	var out [][3]int
	pos := 0
	for {
		open := next(pos)
		if open < 0 {
			return out
		}
		nl := strings.IndexByte(content[open:], '\n')
		if nl < 0 {
			return out
		}
		body := open + nl + 1
		shut := next(body)
		if shut < 0 {
			return out
		}
		out = append(out, [3]int{open, body, shut})
		pos = shut + 3
	}
}

// syncTaughtHand finds every example that was not rendered: a fenced block that holds a kind's marker and
// does not open inside a generated region of any kind.
func syncTaughtHand(content string, kinds []syncTaughtKind) []syncTaughtNote {
	var spans [][2]int
	for _, k := range kinds {
		for _, m := range k.begin.FindAllStringIndex(content, -1) {
			if end := strings.Index(content[m[1]:], k.end); end >= 0 {
				spans = append(spans, [2]int{m[0], m[1] + end + len(k.end)})
			}
		}
	}
	inside := func(pos int) bool {
		for _, s := range spans {
			if s[0] <= pos && pos < s[1] {
				return true
			}
		}
		return false
	}
	fences := syncTaughtFences(content)
	var out []syncTaughtNote
	for _, k := range kinds {
		for _, f := range fences {
			if !strings.Contains(content[f[1]:f[2]], k.Marker) || inside(f[0]) {
				continue
			}
			out = append(out, syncTaughtNote{syncTaughtRuleHand, syncTaughtLine(content, f[0]),
				"a hand-written " + k.Slug + " example; every taught example is rendered from schemas/" + k.Source +
					" into a generated region: replace it with the lines '<!-- BEGIN GENERATED: " + k.Slug +
					"/<profile> — source: .claude/schemas/" + k.Source + "; do not edit by hand -->' and '" + k.end +
					"' and render (profiles: " + k.known() + ")"})
		}
	}
	return out
}

// TaughtSchemas are the two taught schemas, in the distribution's paths: the provenance block's first.
var TaughtSchemas = [2]string{"core/schemas/" + prov.SchemaFile, "core/schemas/" + syncTaughtVerdictFile}

// TaughtDirs are the directories, beside the one of the schemas, whose texts show the examples.
var TaughtDirs = []string{"skills", "team-roles"}

// TaughtRender reads the two schemas and answers the function that renders a text's examples from them, as the
// verb does. That function answers nil for a text it would leave as it is: one whose examples are right, one with
// a region that cannot be rendered, and one that is not UTF-8 or holds a carriage return.
func TaughtRender(provenance, verdict []byte) (func(text []byte) []byte, error) {
	p, err := syncTaughtProvOf(provenance)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", prov.SchemaFile, err)
	}
	marker, example, err := syncTaughtVerdictOf(verdict)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", syncTaughtVerdictFile, err)
	}
	kinds := syncTaughtKinds(p, prov.SchemaFile, marker, example)
	return func(text []byte) []byte {
		s, err := syncTaughtNormal(text)
		if err != nil || s != string(text) {
			return nil
		}
		f := syncTaughtRegions(s, kinds)
		if len(f.Broken) > 0 || len(f.Stale) == 0 {
			return nil
		}
		return []byte(f.Next)
	}, nil
}
