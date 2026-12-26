package checks

import (
	"slices"
	"strings"
)

// The keys below are read off their own lines too, by readers that look for one form. Each is therefore written in
// that form alone, and what its line says must be what the map says.

// adjudMapInner is what stands between the brackets of a value that is whole on its key's line, with nothing
// after it.
func adjudMapInner(line, key, open, end string) (string, bool) {
	s, ok := strings.CutPrefix(line, key+":")
	s = adjudStrip(s)
	if !ok || len(s) < 2 || !strings.HasPrefix(s, open) || !strings.HasSuffix(s, end) {
		return "", false
	}
	return s[1 : len(s)-1], true
}

func adjudMapUnquote(s string) string { return strings.Trim(adjudStrip(s), `"'`) }

// adjudMapListLine judges a list. bare: its items are not quoted either.
func adjudMapListLine(n AdjudMapNode, lines []string, key string, bare bool) error {
	if n.Kind == AdjudMapNull {
		return nil
	}
	inner, ok := adjudMapInner(lines[n.Line-1], key, "[", "]")
	var got, want []string
	for _, item := range strings.Split(inner, ",") {
		if item = adjudStrip(item); item == "" {
			continue
		}
		if !bare {
			item = adjudMapUnquote(item)
		}
		got = append(got, item)
	}
	for _, item := range n.List {
		want = append(want, item.Scalar)
	}
	if !ok || n.Kind != AdjudMapList || !slices.Equal(got, want) {
		form := "with no comma or quote inside an item"
		if bare {
			form = "with no item quoted"
		}
		return adjudMapErr(n.Line, "%s is written `[a, b]`, whole on its key's line, %s and nothing after it, a comment included", adjudStrip(key), form)
	}
	return nil
}

// adjudMapRowLines judges the keys of one check.
func adjudMapRowLines(fields map[string]AdjudMapNode, lines []string) error {
	for _, key := range []string{"gate_types", "carry_by_gate"} {
		if n, ok := fields[key]; ok {
			if err := adjudMapListLine(n, lines, "    "+key, true); err != nil {
				return err
			}
		}
	}
	if n := fields["adjudication"]; n.Kind == AdjudMapScalar {
		rest := strings.TrimLeft(strings.TrimPrefix(lines[n.Line-1], "    adjudication:"), " ")
		end := 0
		for end < len(rest) && (rest[end] >= 'a' && rest[end] <= 'z' || rest[end] >= 'A' && rest[end] <= 'Z' ||
			rest[end] >= '0' && rest[end] <= '9' || rest[end] == '_') {
			end++
		}
		if end == 0 || rest[:end] != n.Scalar {
			return adjudMapErr(n.Line, "adjudication is one word on its key's line, not quoted")
		}
	}
	n := fields["adjudication_by_gate"]
	if n.Kind != AdjudMapMap {
		return nil
	}
	inner, ok := adjudMapInner(lines[n.Line-1], "    adjudication_by_gate", "{", "}")
	items := strings.Split(inner, ",")
	ok = ok && len(items) == len(n.Keys)
	for i, k := range n.Keys {
		if !ok {
			break
		}
		name, class, _ := strings.Cut(items[i], ":")
		ok = adjudMapUnquote(name) == k && adjudMapUnquote(class) == n.Map[k].Scalar
	}
	if !ok {
		return adjudMapErr(n.Line, "adjudication_by_gate is written `{a: b}`, whole on its key's line, with nothing after it, a comment included")
	}
	return nil
}

// adjudMapRootLines judges read_roots: one list a line, two spaces in, and no comment that is indented among them.
func adjudMapRootLines(n AdjudMapNode, lines []string) error {
	if n.Kind != AdjudMapMap {
		return nil
	}
	if strings.TrimRight(lines[n.Line-1], " ") != "read_roots:" {
		return adjudMapErr(n.Line, "read_roots opens with its key alone on the line, a comment included")
	}
	last := n.Line
	for _, k := range n.Keys {
		v := n.Map[k]
		if v.Kind == AdjudMapNull {
			return adjudMapErr(v.Line, "read_roots.%s is not a list", k)
		}
		if err := adjudMapListLine(v, lines, "  "+k, false); err != nil {
			return err
		}
		last = v.Line
	}
	for i := n.Line; i < last; i++ {
		if l := strings.TrimLeft(lines[i], " "); l != "" && l[0] == '#' && l != lines[i] {
			return adjudMapErr(i+1, "a comment among the read_roots is not indented")
		}
	}
	return nil
}

// adjudMapSections judges the lines the sections open with and the order they stand in. Between the checks and the
// units no other key holds a line that reads as a check's, and what is read of the map stands before the units.
func adjudMapSections(top AdjudMapNode, lines []string) error {
	started, ended := false, false
	for i, key := range top.Keys {
		n := top.Map[key]
		bare := strings.TrimRight(lines[n.Line-1], " ") == key+":"
		switch {
		case key == "checks" || key == "non_catalog_units" && len(n.List) > 0:
			if !bare {
				return adjudMapErr(n.Line, "%s opens with its key alone on the line, a comment included", key)
			}
			if ended {
				return adjudMapErr(n.Line, "%s stands after non_catalog_units", key)
			}
			started, ended = true, key != "checks"
			continue
		case ended && (key == "read_roots" || key == "carry_exclude"):
			return adjudMapErr(n.Line, "%s stands after non_catalog_units", key)
		case !started || ended:
			continue
		}
		end := len(lines)
		if i+1 < len(top.Keys) {
			end = top.Map[top.Keys[i+1]].Line - 1
		}
		for j := n.Line; j < end; j++ {
			for _, p := range []string{"  - id:", "    adjudication:", "    adjudication_by_gate:", "    carry_by_gate:", "    gate_types:"} {
				if strings.HasPrefix(lines[j], p) {
					return adjudMapErr(j+1, "a line that reads as a check's stands under %s, after the checks", key)
				}
			}
		}
	}
	return nil
}

// adjudMapOwnLines judges every key of the map that is read off its own line.
func adjudMapOwnLines(top AdjudMapNode, checks []AdjudMapNode, lines []string) error {
	err := adjudMapSections(top, lines)
	if n, ok := top.Map["carry_exclude"]; ok && err == nil {
		err = adjudMapListLine(n, lines, "carry_exclude", false)
	}
	if n, ok := top.Map["read_roots"]; ok && err == nil {
		err = adjudMapRootLines(n, lines)
	}
	for _, c := range checks {
		if err == nil {
			err = adjudMapRowLines(c.Map, lines)
		}
	}
	return err
}
