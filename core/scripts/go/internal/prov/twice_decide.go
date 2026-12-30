package prov

import (
	"fmt"
	"slices"
	"strings"
)

// The rules for a key that a file gives with more than one value: twice in one block, or in two blocks that differ.
// Some readers of a file take the first line of a key and some the last, so two values let one pass say one thing to
// the check and another to convergence.

// shardIDs is a field that the merge writes and convergence reads. The schema does not hold it. It is the one such
// field that is asked for its values here.
const shardIDs = "shard_tool_use_ids"

// counts says whether a key is asked for its values: the schema's fields and the merge's list of shard ids. Any
// other key is a note.
func counts(s Schema, key string) bool {
	_, known := s.Field(key)
	return known || key == shardIDs
}

// Clash is a key that one block gives with two different values: its first, and the first later one that differs.
type Clash struct{ Key, First, Later string }

// String says the clash; what is to be done about it is the caller's to say.
func (c Clash) String() string {
	return fmt.Sprintf("`%s` is given twice with different values, %q and %q, and one reader takes the first where another takes the last", c.Key, c.First, c.Later)
}

// Clashes is every key of a block's body with two different values, in the order the keys stand. The same value
// twice is none.
func Clashes(s Schema, body string) []Clash {
	var out []Clash
	for _, c := range clashes(s, body) {
		if counts(s, c.Key) {
			out = append(out, c)
		}
	}
	return out
}

func clashes(s Schema, body string) []Clash {
	all, _, _ := fieldLines(s, body)
	first, told := map[string]string{}, map[string]bool{}
	var out []Clash
	for _, l := range all {
		was, seen := first[l.key]
		switch {
		case !seen:
			first[l.key] = l.bare
		case l.bare != was && !told[l.key]:
			told[l.key] = true
			out = append(out, Clash{l.key, was, l.bare})
		}
	}
	return out
}

// bodiesIn is the body of every block among a file's lines that holds a line, as a reader with BlockScan's blocks
// sees them.
func bodiesIn(lines []string) []string {
	var bodies, body []string
	scan := BlockScan()
	put := func() {
		if len(body) > 0 {
			bodies, body = append(bodies, strings.Join(body, "\n")), nil
		}
	}
	for _, l := range lines {
		if scan.Next(l) == Inside {
			body = append(body, l)
			continue
		}
		put()
	}
	put()
	return bodies
}

// ClashesIn is the clashes of every block among a file's lines. The schema is asked for only when some key is given
// twice with two values, so a file without one never needs it. That first question is put without the schema, where a
// comment that opens a required value counts as text: two lines that are told apart by such a comment and its indented
// line alone can read as one value there, and are then no clash.
func ClashesIn(lines []string, schema func() (Schema, error)) ([]Clash, error) {
	bodies := bodiesIn(lines)
	if !slices.ContainsFunc(bodies, func(b string) bool { return len(clashes(Schema{}, b)) > 0 }) {
		return nil, nil
	}
	s, err := schema()
	if err != nil {
		return nil, err
	}
	var out []Clash
	for _, b := range bodies {
		out = append(out, Clashes(s, b)...)
	}
	return out, nil
}

// differing is every key that counts takes and that the bodies do not all give alike, in the order the keys first stand.
// A body with none of those keys is no block and is left out: prose that only names the marker opens one. The rest
// differ in a key when one gives it and another does not, or when its values are not the same. A value given again
// directly after itself counts once, for no reader can tell.
func differing(s Schema, bodies []string) []string {
	var keys, out []string
	var blocks []map[string][]string
	for _, body := range bodies {
		values := map[string][]string{}
		all, _, _ := fieldLines(s, body)
		for _, l := range all {
			if !counts(s, l.key) {
				continue
			}
			if !slices.Contains(keys, l.key) {
				keys = append(keys, l.key)
			}
			if v := values[l.key]; len(v) == 0 || v[len(v)-1] != l.bare {
				values[l.key] = append(v, l.bare)
			}
		}
		if len(values) > 0 {
			blocks = append(blocks, values)
		}
	}
	for _, k := range keys {
		if slices.ContainsFunc(blocks, func(b map[string][]string) bool { return !slices.Equal(b[k], blocks[0][k]) }) {
			out = append(out, k)
		}
	}
	return out
}

// Differing is every key in which the whole blocks of one file differ. The keys asked are those of Clashes.
func Differing(s Schema, blocks []Block) []string {
	var bodies []string
	for _, b := range blocks {
		bodies = append(bodies, b.Body)
	}
	return differing(s, bodies)
}

// oneText says whether all bodies that hold any key line are the same lines, whatever ends the lines. Such bodies are
// alike under every schema.
func oneText(bodies []string) bool {
	var first []string
	for _, body := range bodies {
		if keys, _, _ := fieldLines(Schema{}, body); len(keys) == 0 {
			continue
		}
		text := lines(body)
		if first == nil {
			first = text
		}
		if !slices.Equal(text, first) {
			return false
		}
	}
	return true
}

// DifferingIn is Differing for the blocks that a reader with BlockScan sees among a file's lines. The schema is asked
// for unless all bodies with any key line are the same text: which part of a value is a comment is the schema's to say.
// So a file with one block, or with a mention of the marker that has no key line under it, never needs it.
func DifferingIn(lines []string, schema func() (Schema, error)) ([]string, error) {
	bodies := bodiesIn(lines)
	if oneText(bodies) {
		return nil, nil
	}
	s, err := schema()
	if err != nil {
		return nil, err
	}
	return differing(s, bodies), nil
}

// DifferingText says which keys the blocks of a file differ in; what is to be done about it is the caller's to say.
func DifferingText(keys []string) string {
	return "the provenance blocks of the file differ in `" + strings.Join(keys, "`, `") + "`, and one reader takes the first block where another takes the last"
}
