package prov

import (
	"fmt"
	"strings"
)

// The rule for a key that one block gives twice. Some readers of a block take the first line of a key and some the
// last, so two lines with different values let one pass say one thing to the check and another to convergence.

// shardIDs is the one field that a merge writes and convergence reads and that the schema does not hold.
const shardIDs = "shard_tool_use_ids"

// Clash is a key that one block gives with two different values: its first, and the first later one that differs.
type Clash struct{ Key, First, Later string }

// String says the clash; what is to be done about it is the caller's to say.
func (c Clash) String() string {
	return fmt.Sprintf("`%s` is given twice with different values, %q and %q, and one reader takes the first where another takes the last", c.Key, c.First, c.Later)
}

// Clashes is every key of a block's body with two different values, in the order the keys stand. The same value
// twice is none. Only the schema's fields and the merge's list of shard ids are asked: any other key is a note.
func Clashes(s Schema, body string) []Clash {
	var out []Clash
	for _, c := range clashes(s, body) {
		if _, known := s.Field(c.Key); known || c.Key == shardIDs {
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

// ClashesIn is the clashes of every block among a file's lines, as a reader with BlockScan's blocks sees them. The
// schema is asked for only when some key is given twice with two values, so a file without one never needs it.
func ClashesIn(lines []string, schema func() (Schema, error)) ([]Clash, error) {
	var bodies []string
	var body []string
	scan, any := BlockScan(), false
	put := func() {
		if len(body) > 0 {
			text := strings.Join(body, "\n")
			bodies, body = append(bodies, text), nil
			any = any || len(clashes(Schema{}, text)) > 0
		}
	}
	for _, l := range lines {
		if scan.Next(l) == Inside {
			body = append(body, l)
			continue
		}
		put()
	}
	if put(); !any {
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
