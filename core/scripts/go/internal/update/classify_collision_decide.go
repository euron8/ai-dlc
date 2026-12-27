package update

import (
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
)

// classifyCollisionField is a frontmatter value of an extension, read through what an editor may have put around it:
// a byte order mark before the text, a carriage return before each line's end, a pair of quotes. The frontmatter may
// begin below the first line: the shell takes any lines between two "---", and so does this.
func classifyCollisionField(text, key string) string {
	text = strings.ReplaceAll(strings.TrimPrefix(text, "\ufeff"), "\r\n", "\n")
	in := false
	for _, l := range strings.Split(text, "\n") {
		if l == "---" {
			in = !in
		} else if v, is := strings.CutPrefix(l, key+":"); in && is {
			return base.TrimSpaceC(checks.LayerUnquote(base.TrimSpaceC(v)))
		}
	}
	return ""
}

func classifyCollisionHook(text string) string {
	if f := base.FieldsAwk(strings.TrimLeftFunc(classifyCollisionField(text, "hooks"), base.IsSpaceEither)); len(f) > 0 {
		return f[0]
	}
	return ""
}

// classifyCollisionHits is every heading of an extension that defines a number one of the given copies of its core
// file defines too, in order. The first copy that has the number says what core calls it; was is that file at the
// pull's base.
func classifyCollisionHits(entry, text string, copies []string, was string) []ClassifyHit {
	kind, id := classifyCollisionField(text, "kind"), classifyCollisionField(text, "id")
	var core []map[string]classifyLayerHead
	numbers := func(text string) map[string]classifyLayerHead {
		out := map[string]classifyLayerHead{}
		heads := classifyLayerHeads(text)
		for _, space := range []string{ClassifySpaceCheck, ClassifySpaceRule} {
			for n, h := range classifyLayerFirst(heads, space) {
				out[space+" "+n] = h
			}
		}
		return out
	}
	for _, c := range copies {
		core = append(core, numbers(c))
	}
	before := numbers(was)
	var out []ClassifyHit
	for _, h := range classifyLayerHeads(text) {
		key := h.Space + " " + h.ID
		i := slices.IndexFunc(core, func(c map[string]classifyLayerHead) bool { return c[key].Line > 0 })
		if i < 0 {
			continue
		}
		c := core[i][key]
		_, had := before[key]
		out = append(out, ClassifyHit{Entry: entry, Kind: kind, Line: h.Line, Space: h.Space, Number: h.ID, Heading: h.Raw, CoreHeading: c.Raw,
			Relabelled: classifyCollisionLabel(h, kind, id), SameTitle: checks.LayerSameTitle(h.Title, c.Title), Labelled: h.Labelled, NewThisPull: !had})
	}
	return out
}

// classifyCollisionLabel is the heading with its catalog named in it, nothing else of it changed; "" where no
// label can be put, or where the one it would get is not read back.
func classifyCollisionLabel(h classifyLayerHead, kind, id string) string {
	label := "[ext:" + id + "]"
	if h.Prefix == "" || h.Labelled || strings.Contains(h.Raw, "[ext:") || kind != "check" && kind != "step-domain" ||
		classifyLayerLabel.FindString(label) != label {
		return ""
	}
	return h.Prefix + label + " " + h.Raw[len(h.Prefix):]
}
