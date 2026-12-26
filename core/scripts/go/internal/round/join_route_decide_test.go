package round

import (
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

func TestJoinRouteResolve(t *testing.T) {
	paths := []string{"st/a/1.md", "st/b/1.md", "st/b/2.md", "st/b/2.md", "2.md"}
	for token, want := range map[string]string{"a/1.md": "st/a/1.md", "1.md": "", "b/2.md": "st/b/2.md", "2.md": "", "/1.md": "", "x1.md": "", "": "", "deep/st/a/1.md": ""} {
		if got, _ := joinRouteResolveOne(paths, token); got != want {
			t.Errorf("%q: %q, want %q", token, got, want)
		}
	}
	if got := joinRouteResolve(paths, []string{"b/2.md", "1.md", "a/1.md", "st/a/1.md"}); !slices.Equal(got, []string{"st/a/1.md", "st/b/2.md"}) {
		t.Error(got)
	}
	if joinRouteDir("st/s3/x-repair-p1.md") != "st/s3/shards/x-repair-p1" || joinRouteDir("x.md") != "./shards/x" {
		t.Error(joinRouteDir("st/s3/x-repair-p1.md"), joinRouteDir("x.md"))
	}
}

func TestJoinRouteOpen(t *testing.T) {
	route := func(keys ...string) record.JoinPartition {
		p := record.JoinPartition{Header: true}
		for _, k := range keys {
			p.Rows = append(p.Rows, record.JoinPartitionRow{Key: k, Files: "-"})
		}
		return p
	}
	first := "# joined\n- source: 1.md#F-1\n<!-- shard: 1.md -->\n- source: 1.md#F-1\n\n<!-- shard: 2.md --> \t\n### e\n- source: 1.md#F-1\n\n"
	last := "### e\n- source: 1.md#F-1\n"
	for _, c := range []struct {
		name   string
		keys   []string
		first  string
		later  string
		unread bool
		open   string
	}{
		{name: "no later record", keys: []string{"1.md#F-1"}, open: "1.md#F-1"},
		{name: "a later record", keys: []string{"1.md#F-1"}, later: "- source: `01.md#F-1`.\n"},
		{name: "another id", keys: []string{"1.md#F-1"}, later: "- source: 1.md#F-10\n", open: "1.md#F-1"},
		{name: "another field", keys: []string{"1.md#F-1"}, later: "- closes: 1.md#F-1\n", open: "1.md#F-1"},
		{name: "another case", keys: []string{"1.md#F-1"}, later: "- Source: 1.md#F-1\n", open: "1.md#F-1"},
		{name: "two on one line", keys: []string{"1.md#F-1", "2.md#G"}, later: "**source**: 1.md#F-1, 2.md#G\n"},
		{name: "appended after the last part", keys: []string{"1.md#F-1"}, first: first + "- source: 1.md#F-1\n"},
		{name: "appended, the last part not read", keys: []string{"1.md#F-1"}, first: first + "- source: 1.md#F-1\n", unread: true, open: "1.md#F-1"},
		{name: "no marker in the first", keys: []string{"1.md#F-1"}, first: "- source: 1.md#F-1\n", open: "1.md#F-1"},
		{name: "a directory, the bare token", keys: []string{"a/1.md#F-1"}, later: "source: 1.md#F-1\n"},
		{name: "two directories, the bare token", keys: []string{"a/1.md#F-1", "b/1.md#F-1"}, later: "source: 1.md#F-1\n", open: "a/1.md#F-1 b/1.md#F-1"},
		{name: "two directories, one token", keys: []string{"a/1.md#F-1", "b/1.md#F-1"}, later: "source: b/01.md#F-1\n", open: "a/1.md#F-1"},
		{name: "a bare key, a directory's token", keys: []string{"1.md#F-1"}, later: "source: b/1.md#F-1\n"},
		{name: "a token past a zero byte", keys: []string{"1.md#F-1", "2.md#G"}, later: "- source: 1.md#F-1 \x00 2.md#G\n", open: "2.md#G"},
		{name: "no row"},
	} {
		if c.first == "" {
			c.first = first
		}
		if got := joinRouteLastShard([]byte(first)); got != "2.md" {
			t.Fatal(got)
		}
		lines, open := joinRouteOpen(joinRouteOpenIn{Route: route(c.keys...), Records: [][]byte{[]byte(c.first), []byte(c.later)}, LastPart: []byte(last), LastPartRead: !c.unread})
		want := ""
		n := 0
		if c.open != "" {
			for _, k := range strings.Split(c.open, " ") {
				want += "CROSS-OPEN: " + k + "\n"
				n++
			}
		}
		want += "CROSS-OPEN-COUNT: " + string(rune('0'+n))
		if strings.Join(lines, "\n") != want || open != n {
			t.Errorf("%s: %q %d, want %q", c.name, lines, open, want)
		}
	}
	if lines, _ := joinRouteOpen(joinRouteOpenIn{}); lines != nil {
		t.Error("another header prints ", lines)
	}
	if lines, _ := joinRouteOpen(joinRouteOpenIn{Empty: true}); len(lines) != 1 || lines[0] != "CROSS-OPEN-COUNT: 0" {
		t.Error("a file of no bytes prints ", lines)
	}
}
