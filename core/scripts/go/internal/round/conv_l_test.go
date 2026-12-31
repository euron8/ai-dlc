package round

import (
	"fmt"
	"io/fs"
	"os"
	"strings"
	"syscall"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func TestConvElicNames(t *testing.T) {
	for name, want := range map[string]bool{
		"stories-adversarial-p1.md": true, "stories-adversarial-p3-x.md": true,
		"stories-adversarial-p.md": false, "stories-adversarial-px.md": false, "stories-adversarial-p1.txt": false,
		"Stories-adversarial-p1.md": false, "coe-adversarial-p1.md": false, "stories-adversarial-pé1.md": false,
	} {
		if got := convElicSeries(name); got != want {
			t.Errorf("series %s: %v", name, got)
		}
	}
	for name, want := range map[string]string{"s19": "19", "s": "", "19": "", "s19a": "", "S19": "", "s19\v": "", "s\u00a019": "", "sé": ""} {
		if n, ok := convElicSprint(name); ok != (want != "") || (ok && n != want) {
			t.Errorf("sprint %q: %q %v", name, n, ok)
		}
	}
	for name, want := range map[string]string{
		"01.md": "1", "1.md": "1", "00.md": "0", "cross.md": "cross", "cross-02.md": "cross-2", "cross-.md": "", "cross-a.md": "",
		".md": "", "a.md": "", "1": "", "1.MD": "", "1 .md": "", "é1.md": "", "1\u00a0.md": "", "Cross.md": "", "cross": "",
	} {
		if got := convElicKey(name); got != want {
			t.Errorf("key %q: %q, want %q", name, got, want)
		}
	}
	for k, want := range map[int]string{1: "", 2: "cross", 3: "cross-1 cross-2 cross-3", 4: "cross-1 cross-2 cross-3 cross-4 cross-5 cross-6"} {
		if got := strings.Join(convElicCross(k), " "); got != want {
			t.Errorf("cross shards of %d: %q", k, got)
		}
	}
}

func TestConvElicSnapshot(t *testing.T) {
	for _, c := range []struct{ name, text, want string }{
		{"plain", "- sprint_id: 19\n- validation_intensity: full\n- pipeline_variant: carry-over\n", "19|full|carry-over"},
		{"bold and quoted", "* **sprint_id**: `19`\n- **validation_intensity:** \"full\" (kept)\n- pipeline_variant: *bugfix*\n", "19|full|bugfix"},
		{"the first with a value", "- sprint_id: s19\n- sprint_id: 20\n- sprint_id: 21\n- validation_intensity:\n- validation_intensity: full\n- validation_intensity: standard\n", "20|full|"},
		{"indented", "  - sprint_id: 19\n", "||"},
		{"no bullet", "sprint_id: 19\n", "||"},
		{"another key", "- old_sprint_id: 19\n- Sprint_id: 19\n- sprint_idé: 19\n- sprint_id\u00a0: 19\n", "||"},
		{"odd blanks", "-\vsprint_id\f:\v\f19\r\n- validation_intensity:\u00a0full\n", "19||"},
		{"a word ends at a letter outside a to z", "- validation_intensity: fullé\n- pipeline_variant: É\n", "|full|"},
		{"no colon", "- sprint_id 19\n", "||"},
	} {
		n, i, v := convElicSnapshot(record.SnapshotParse([]byte(c.text)).Lines)
		if got := n + "|" + i + "|" + v; got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestConvElicOdd(t *testing.T) {
	const nb = "\u00a0"
	for _, c := range []struct{ name, text, want string }{
		{"plain", "- sprint_id: 9\n- validation_intensity: full\n", ""},
		{"a dash after the value", "- sprint_id: 9\n- validation_intensity: full — revised\n", ""},
		{"a dash for a value", "- sprint_id: 9\n- validation_intensity: —\n- pipeline_variant: –\n", ""},
		{"ASCII blanks and emphasis", "-\vsprint_id\f:\v**9**\r\n- **validation_intensity:** `full`\r\n", ""},
		{"a no-break space before", "- sprint_id: 9\n- validation_intensity:" + nb + "full\n", "- validation_intensity:" + nb + "full"},
		{"an em space and a space before", "- sprint_id: 9\n- validation_intensity:\u2003 full\n", "- validation_intensity:\u2003 full"},
		{"a no-break space after", "- sprint_id: 9\n- validation_intensity: full" + nb + "\n", "- validation_intensity: full" + nb},
		{"a letter", "- sprint_id: 9\n- validation_intensity: fullé\n", "- validation_intensity: fullé"},
		{"a control byte", "- sprint_id: 9\n- validation_intensity: full\x01\n", "- validation_intensity: full\x01"},
		{"a byte of no letter", "- sprint_id: 9\n- validation_intensity: \xa0full\n", "- validation_intensity: \xa0full"},
		{"the sprint", "- sprint_id:" + nb + "9\n- validation_intensity: full\n", "- sprint_id:" + nb + "9"},
		{"the sprint below", "- validation_intensity:" + nb + "full\n- sprint_id: 9\n", "- validation_intensity:" + nb + "full"},
		{"the variant", "- sprint_id: 9\n- pipeline_variant:" + nb + "greenfield\n", "- pipeline_variant:" + nb + "greenfield"},
		{"the name", "- sprint_id: 9\n-" + nb + "validation_intensity: full\n", "-" + nb + "validation_intensity: full"},
		{"a letter in the name", "- sprint_id: 9\n- validation_intensityé: full\n", ""},
		{"another key", "- sprint_id: 9\n- note: é\n", ""},
		{"no bullet", "- sprint_id: 9\nvalidation_intensity:" + nb + "full\n", ""},
		{"another sprint", "- sprint_id: 8\n- validation_intensity:" + nb + "full\n", ""},
		{"another sprint, odd", "- sprint_id:" + nb + "8\n", ""},
		{"no sprint", "- validation_intensity:" + nb + "full\n", ""},
		{"a plain line above it", "- sprint_id: 9\n- validation_intensity: full\n- validation_intensity:" + nb + "full\n", ""},
		{"a plain line below it", "- sprint_id: 9\n- validation_intensity:" + nb + "full\n- validation_intensity: full\n", "- validation_intensity:" + nb + "full"},
		{"the first of two", "- sprint_id:" + nb + "9\n- validation_intensity:" + nb + "full\n", "- sprint_id:" + nb + "9"},
	} {
		if got := convElicOdd(record.SnapshotParse([]byte(c.text)).Lines, "9"); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	if got := convElicOddFinding("9", "- x:"+nb+"y"); strings.Count(got, "Fix:") != 1 || !strings.Contains(got, `"- x:\u00a0y"`) {
		t.Error(got)
	}
}

func TestConvElicRevision(t *testing.T) {
	for _, c := range []struct {
		k       int
		variant string
		want    []string
	}{
		{2, "", nil}, {2, "none", nil}, {2, "carry-over", nil},
		{3, "carry-over", []string{"with 3 story files"}},
		{1, "greenfield", []string{"on pipeline_variant greenfield"}},
		{1, "Carry-over", []string{"on pipeline_variant Carry-over"}},
		{3, "greenfield", []string{"with 3 story files", "on pipeline_variant greenfield"}},
	} {
		got := convElicRevision("9", c.k, "st/s9/stories", c.variant)
		if len(got) != len(c.want) {
			t.Errorf("%d %q: %q", c.k, c.variant, got)
			continue
		}
		for i := range got {
			if !strings.Contains(got[i], c.want[i]) || strings.Count(got[i], "Fix:") != 1 {
				t.Errorf("%d %q: %q", c.k, c.variant, got[i])
			}
		}
	}
}

func TestConvElicShardK(t *testing.T) {
	for text, want := range map[string]string{
		"shard: 1/5":                             "5",
		"x\nshard:\t03/021 the third\n":          "21",
		"shard: cross/7":                         "7",
		"shard: cross-2/7\t":                     "7",
		"shard: 1/0":                             "0",
		"shard: 1/2\nshard: 1/3":                 "2",
		"shard: 1/2x\nshard: 1/3":                "3",
		"shard: cross-/7":                        "",
		"shard: crossé/7":                        "",
		"shard: é/7":                             "",
		"shard: 1/7\r":                           "",
		"shard: 1/7\v":                           "",
		"shard:\u00a01/7":                        "",
		"shard: 1/7\u00a0x":                      "",
		"shard: 1/":                              "",
		"shard: 7":                               "",
		" shard: 1/7":                            "",
		"Shard: 1/7":                             "",
		"```\nshard: 1/7\n```":                   "",
		"```\nshard: 1/7\n```\nshard: 1/8":       "8",
		" ~~~ md\nshard: 1/7\n ~~~ \nshard: 1/8": "8",
		"````\n```\nshard: 1/7\n````":            "",
		"```\n~~~\nshard: 1/7":                   "",
		"```\n``` x\nshard: 1/7":                 "",
		"``` a`b\nshard: 1/7":                    "7",
		"```\n```\r\nshard: 1/7":                 "7",
		"```\n```\r\r\nshard: 1/7":               "",
		"```\r\nshard: 1/7":                      "",
		"``\nshard: 1/7":                         "7",
	} {
		if got := convElicShardK([]byte(text)); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}

// convElicTestDir is a shard directory: `<name>` or `<name>|<K>|<artifact>|<artifact_sha>` an entry, a name that
// ends in / being a directory.
func convElicTestDir(entries ...string) (out []convElicFile) {
	for _, e := range entries {
		f := append(strings.Split(e, "|"), "", "", "")
		text := ""
		if f[1] != "" {
			text = "shard: 1/" + f[1] + "\n"
		}
		out = append(out, convElicFile{Name: strings.TrimSuffix(f[0], "/"), File: !strings.HasSuffix(f[0], "/"),
			Data: []byte(text + convTestBlock("artifact: "+f[2], "artifact_sha: "+f[3]))})
	}
	return out
}

func TestConvElicRecorded(t *testing.T) {
	for _, c := range []struct {
		entries string
		k       int
		bad     bool
	}{
		{"1.md", 0, false}, {"1.md|5 2.md|5 3.md", 5, false}, {"1.md|999", 999, false}, {"1.md|005", 5, false},
		{"1.md|1000", 0, true}, {"1.md|0", 0, true}, {"1.md|5 2.md|6", 0, true}, {"1.md 2.md|5 notes.txt|6 3.md/|6", 5, false},
	} {
		if k, bad := convElicRecorded(convElicTestDir(base.FieldsAwk(c.entries)...)); k != c.k || (bad != "") != c.bad {
			t.Errorf("%s: %d %q", c.entries, k, bad)
		}
	}
	for name, bad := range map[string]bool{"c d.md": true, "c\td.md": true, "c\u00a0d.md": false} {
		if _, why := convElicRecorded(convElicTestDir(name + "|3")); strings.Contains(why, "holds a blank") != bad {
			t.Errorf("%q: %q", name, why)
		}
	}
	if _, why := convElicRecorded(convElicTestDir("c d.md")); why != "" {
		t.Errorf("a name with a blank that records no K: %q", why)
	}
}

func TestConvElicShape(t *testing.T) {
	for _, c := range []struct {
		k             int
		entries, want string
	}{
		{1, "01.md", ""},
		{1, "1.md cross.md", "wrong names present: cross.md"},
		{2, "1.md 2.md cross.md", ""},
		{2, "1.md 2.md", "cross shards short: 0 of 1 (owed: cross.md, or all of cross.md)"},
		{2, "1.md 2.md cross-1.md", "cross shards short: 0 of 1 (owed: cross.md, or all of cross.md), found instead: cross-1.md"},
		{3, "1.md 2.md 3.md cross.md", ""},
		{3, "01.md 002.md 3.md cross-1.md cross-02.md cross-3.md", ""},
		{3, "1.md 2.md 3.md cross-1.md cross-2.md cross-3.md cross.md", "wrong names present: cross.md"},
		{3, "1.md 2.md 3.md cross-1.md cross.md", "cross shards short: 1 of 3 (owed: cross.md, or all of cross-1.md cross-2.md cross-3.md), found instead: cross.md"},
		{3, "1.md 2.md 3.md cross-9.md cross.md", "cross shards short: 0 of 3 (owed: cross.md, or all of cross-1.md cross-2.md cross-3.md), found instead: cross-9.md cross.md"},
		{3, "1.md 3.md cross.md", "ordinals missing: 2.md"},
		{10, "01.md 03.md 04.md 05.md 06.md 07.md 08.md 09.md 10.md cross.md", "ordinals missing: 02.md"},
		{2, "1.md 2.md 3.md cross.md", "wrong names present: 3.md"},
		{2, "1.md 01.md 2.md cross.md", "wrong names present: 01.md (duplicate)"},
		{2, "1.md 2.md cross.md notes.md é.md 1\u00a0.md 0.md", "wrong names present: notes.md é.md 1\u00a0.md 0.md"},
		{2, "1.md 2.md/ cross.md", "ordinals missing: 2.md; wrong names present: 2.md (no plain file)"},
		{2, "", "ordinals missing: 1.md 2.md; cross shards short: 0 of 1 (owed: cross.md, or all of cross.md)"},
	} {
		if got := convElicShape(convElicTestDir(base.FieldsAwk(c.entries)...), c.k); got != c.want {
			t.Errorf("%d: %s:\n got %q\nwant %q", c.k, c.entries, got, c.want)
		}
	}
}

func TestConvElicNamed(t *testing.T) {
	list := func(m map[string]bool) string {
		var out []string
		for _, s := range []string{"a", "b", "c", "aé"} {
			if m[s] {
				out = append(out, s)
			}
		}
		return strings.Join(out, " ")
	}
	for _, c := range []struct{ entry, named, own string }{
		{"1.md||s9/stories/a.md", "a", "a"},
		{"1.md||/r/st/s9/stories/a.md \v", "a", "a"},
		{"cross.md||s9/stories/a.md", "a", ""},
		{"cross-1.md||s9/stories/a.md", "a", ""},
		{"1.md||s19/stories/a.md", "", ""},
		{"1.md||xs9/stories/a.md", "", ""},
		{"1.md||S9/stories/a.md", "", ""},
		{"1.md||s9/stories/x/a.md", "", ""},
		{"1.md||s9/stories/a.md\u00a0", "", ""},
		{"1.md||s9/stories/aé.md", "aé", "aé"},
		{"cross.md||/r/s9/stories/|a=1 b@2 =c c", "a b", ""},
		{"1.md||/r/s9/stories/|a=1", "a", ""},
		{"cross.md||/r/s9/stories|a=1", "", ""},
		{"cross.md||/r/s8/stories/|a=1", "", ""},
		{"cross.txt||/r/s9/stories/|a=1", "", ""},
		{"1.txt||s9/stories/a.md", "", ""},
	} {
		dir := convElicTestDir(c.entry)
		if named, own := list(convElicNamed(dir, "s9/stories")), list(convElicOwn(dir, "s9/stories")); named != c.named || own != c.own {
			t.Errorf("%q: named %q own %q", c.entry, named, own)
		}
	}
}

// convElicTestShards is a complete directory over stories, each shard recording k ("" for none), with one
// cross.md that names them all.
func convElicTestShards(k string, stories ...string) (out []string) {
	pairs := ""
	for i, s := range stories {
		out = append(out, convItoa(i+1)+".md|"+k+"|s9/stories/"+s+".md")
		pairs += s + "=1 "
	}
	return append(out, "cross.md|"+k+"|s9/stories/|"+pairs)
}

// Must-not: a single voice over two or more stories passes; a sharded elicitation fails because stories went
// away; a single-voice directory is acquitted by the smaller count it records or by a cross shard's names; a
// delta completes an incomplete elicitation.
func TestConvElicJudge(t *testing.T) {
	full := func(stories ...string) convElicIn {
		return convElicIn{Sprint: "9", Place: "s9/stories", Intensity: convElicFull, Stories: stories}
	}
	dir := func(in convElicIn, entries ...string) convElicIn {
		in.HasDir, in.Dir = true, convElicTestDir(entries...)
		return in
	}
	delta := func(in convElicIn, entries ...string) convElicIn {
		in.HasDelta, in.Delta = true, convElicTestDir(entries...)
		return in
	}
	recorded := func(in convElicIn) convElicIn { in.Record = true; return in }
	at := func(in convElicIn, intensity string) convElicIn { in.Intensity = intensity; return in }
	abcd := convElicTestShards("4", "a", "b", "c", "d")
	all := []string{"a", "b", "c", "d"}
	grown := []string{"a", "b", "c", "d", "e"}
	single := "1.md|1|s9/stories/|a=1 b=1"
	for _, c := range []struct {
		name      string
		in        convElicIn
		verdict   string
		why, owed string
	}{
		{"standard", at(full("a", "b"), "standard"), convElicNotOwed, "", ""},
		{"lightweight", at(full("a", "b"), "lightweight"), convElicNotOwed, "", ""},
		{"carry-over-single", at(full("a", "b"), convElicSingle), convElicNotOwed, "", ""},
		{"another case", at(full("a", "b"), "Full"), convElicUnknown, `"Full"`, ""},
		{"a letter more", at(full("a", "b"), "fullé"), convElicUnknown, "", ""},
		{"nothing at all", full("a"), convElicFail, "no stories-elicitation record", ""},
		{"one voice, one story", recorded(full("a")), convElicNotOwed, "one story", ""},
		{"one voice, two stories", recorded(full("a", "b")), convElicFail, "a single voice", ""},
		{"one story sharded", dir(full("a"), "01.md|1|s9/stories/a.md"), convElicPass, "", ""},
		{"complete", dir(full(all...), abcd...), convElicPass, "", ""},
		{"complete, with a record", recorded(dir(full(all...), abcd...)), convElicPass, "", ""},
		{"complete, no count recorded", dir(full("a", "b"), convElicTestShards("", "a", "b")...), convElicPass, "", ""},
		{"empty", dir(full("a", "b")), convElicFail, "ordinals missing: 1.md 2.md", ""},

		{"stories gone since", dir(full("a", "c"), abcd...), convElicMoved, "record 4 stories and hold exactly the set those owed, and stories/ holds 2", ""},
		{"down to one", dir(full("c"), abcd...), convElicMoved, "", ""},
		{"stories gone, incomplete before", dir(full("a", "c"), abcd[1:]...), convElicFail, "ordinals missing: 1.md; judged against the 4 stories", ""},
		{"one gone, another come", dir(full("a", "e"), abcd...), convElicFail, "but they never name e.md", "stories e.md and cross.md (or all of cross.md)"},
		{"a larger count, no names", dir(full("a", "b"), "1.md|3", "2.md|3", "cross.md|3"), convElicFail, "but the shards name no story", ""},

		{"one voice in a directory", dir(full("a", "b"), single), convElicFail, "the shards record 1 stories, fewer than the 2", ""},
		{"counts that differ", dir(full("a", "b"), "1.md|2|s9/stories/a.md", "2.md|3|s9/stories/b.md", "cross.md|2"), convElicFail, "do not record one K", ""},

		{"a story more", dir(full(grown...), abcd...), convElicFail, "ordinals missing: 5.md; the shards record 4 stories, fewer than the 5", "stories e.md and cross.md (or all of cross-3.md cross-5.md cross-6.md)"},
		{"its delta", delta(dir(full(grown...), abcd...), "e.md|5|s9/stories/e.md", "cross.md|5"), convElicPass, "complete for its 4 stories", ""},
		{"its delta by groups", delta(dir(full(grown...), abcd...), "e.md||s9/stories/e.md", "cross-3.md", "cross-5.md", "cross-6.md"), convElicPass, "", ""},
		{"a delta over nothing owed", delta(dir(full(all...), abcd...), "junk"), convElicPass, "exactly the owed set", ""},
		{"a delta over an incomplete one", delta(dir(full(grown...), abcd[1:]...), "e.md|5|s9/stories/e.md", "cross.md|5"), convElicFail, "not a complete elicitation: ordinals missing: 1.md, judged as an elicitation of 4", ""},
		{"a delta over one voice", delta(dir(full("a", "b"), single), "a.md|2|s9/stories/a.md", "b.md|2|s9/stories/b.md", "cross.md|2"), convElicFail, "no ordinal shard in it names one story file", ""},
		{"a delta over counts that differ", delta(dir(full("a", "b"), "1.md|2", "2.md|3"), "a.md"), convElicFail, "do not record one K", ""},
		{"a delta over nothing", delta(dir(full("a", "b"), "notes.md", "3.md/"), "a.md"), convElicFail, "it holds no ordinal shard", ""},
		{"a delta over a count of its files", delta(dir(full("a", "b", "c"), convElicTestShards("", "a", "b")...), "c.md||s9/stories/c.md", "cross.md"), convElicPass, "complete for its 2 stories", ""},
	} {
		got := convElicJudge(c.in)
		if strings.Contains(got.Why, "record 0 ") {
			t.Errorf("%s: %s", c.name, got.Why)
		}
		if got.Verdict != c.verdict || !strings.Contains(got.Why, c.why) || got.Owed != c.owed {
			t.Errorf("%s: %+v\nwant %s %q owed %q", c.name, got, c.verdict, c.why, c.owed)
		}
	}
}

func TestConvElicDelta(t *testing.T) {
	in := convElicIn{Sprint: "9", Place: "s9/stories", Stories: []string{"a", "b", "c"}}
	owed := convElicOwed{K: 2, Stories: []string{"c", "cross-x"}, Cross: []string{"cross-2", "cross-3"}}
	owed.Stories = owed.Stories[:1]
	for _, c := range []struct{ entries, want string }{
		{"c.md||s9/stories/c.md cross.md", ""},
		{"c.md||s9/stories/c.md cross-2.md cross-3.md", ""},
		{"c.md||s9/stories/c.md cross-2.md", "delta cross shard missing: cross.md (or every owed group's; missing cross-3.md)"},
		{"c.md||s9/stories/c.md", "delta cross shard missing: cross.md (or every owed group's; missing cross-2.md cross-3.md)"},
		{"cross.md", "delta stories missing: c.md"},
		{"c.md||s9/stories/c.md cross.md a.md||s9/stories/a.md", "wrong names present in the delta: a.md"},
		{"c.md||s9/stories/c.md cross.md cross-1.md", "wrong names present in the delta: cross-1.md"},
		{"c.md||s9/stories/c.md cross.md c.txt", "wrong names present in the delta: c.txt"},
		{"c.md||s8/stories/c.md cross.md", "delta stories missing: c.md; wrong names present in the delta: c.md (artifact: s8/stories/c.md)"},
		{"c.md||s9/stories/ cross.md", "delta stories missing: c.md; wrong names present in the delta: c.md (artifact: s9/stories/)"},
		{"c.md cross.md", "delta stories missing: c.md; wrong names present in the delta: c.md (artifact: none)"},
		{"c.md/ cross.md", "delta stories missing: c.md; wrong names present in the delta: c.md"},
		{"c.md|3|s9/stories/c.md cross.md|3", ""},
		{"c.md|2|s9/stories/c.md cross.md", "the delta's `shard:` lines record K=2, not today's 3"},
		{"c.md|2|s9/stories/c.md cross.md|3", "in the delta, the `shard:` lines do not record one K from 1 to 999: c.md=2 cross.md=3"},
	} {
		in.Delta = convElicTestDir(base.FieldsAwk(c.entries)...)
		if got := convElicDelta(in, owed); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.entries, got, c.want)
		}
	}
	// A story whose name is a cross shard's is no cross shard, and no cross shard stands for it.
	in.Delta = convElicTestDir("cross-x.md||s9/stories/cross-x.md", "cross.md")
	if got := convElicDelta(in, convElicOwed{Stories: []string{"cross-x"}, Cross: []string{"cross-1"}}); !strings.Contains(got, "delta stories missing: cross-x.md") {
		t.Errorf("a story named as a cross shard: %q", got)
	}
	in.Delta = convElicTestDir("cross.md")
	if got := convElicDelta(in, convElicOwed{Stories: []string{"cross"}, Cross: []string{"cross-1"}}); !strings.Contains(got, "delta stories missing: cross.md") {
		t.Errorf("a story named cross: %q", got)
	}
}

func TestConvElicDating(t *testing.T) {
	for want, values := range map[string][]string{
		"2029-01-01T00:00:00Z":  {"2029-01-02T00:00:00Z", "2029-01-01T00:00:00Z (UTC)", "none", ""},
		"2029-01-01T00:00:00.5": {"2029-01-01T00:00:00.5"},
		"2029-01-01T00:00:00":   {"2029-01-01T00:00:00Z", "2029-01-01T00:00:00.5Z", "2029-01-01T00:00:00", "2029-01-01T00:00:01"},
		"":                      {"2029-01-01", "é029-01-01T00:00:00Z", "\v2029-01-01T00:00:00Z", "\u00a02029-01-01T00:00:00Z", "2029-01-01t00:00:00Z"},
	} {
		if got := convElicEarliest(values); got != want {
			t.Errorf("%q: %q, want %q", values, got, want)
		}
	}
	const stamp = "2029-01-01T00:00:00Z"
	for _, c := range []struct {
		at, stamp, state, word string
		ok                     bool
	}{
		{"2029-01-01T00:00:00Z", stamp, "ok", "", true},
		{"2029-01-01T00:00:00.5Z", stamp, "ok", convWhyPreEra, true},
		{"2029-01-01T00:00:00", stamp, "ok", convWhyPreEra, true},
		{"2029-01-01T00:00:00+00:00", stamp, "ok", convWhyPreEra, true},
		{"2029-01-01T00:00:01", stamp, "ok", "", true},
		{"2028-12-31T23:59:59Z", stamp, "ok", convWhyPreEra, true},
		{"", stamp, "ok", convWhyUndated, true},
		{"2029-01-01T00:00:00Z", "", "no-stamp", convWhyNoStamp, true},
		{"2029-01-01T00:00:00Z", "", "no-history", convWhyNoHistory, true},
		{"2029-01-01T00:00:00Z", "", "shallow", convWhyNoHistory, true},
		{"2029-01-01T00:00:00Z", "", "ok", "", false},
		{"2029-01-01T00:00:00Z", stamp, "", "", false},
		{"2029-01-01T00:00:00Z", stamp, "OK", "", false},
	} {
		if word, why, ok := convElicEra(c.at, "x", c.stamp, c.state); word != c.word || ok != c.ok || (why != "") != (word != "") {
			t.Errorf("%+v: %q %q %v", c, word, why, ok)
		}
	}
}

func TestConvElicFinding(t *testing.T) {
	for _, c := range []struct {
		stories, owed, want string
	}{
		{"a", "", "at `shard: 1/1` that writes s9/shards/stories-elicitation/01.md."},
		{"a b", "", "one adversary for each story ordinal of 1 to 2"},
		{"a b c", "stories c.md and cross.md", "elicit only the delta, stories c.md and cross.md, one adversary a story and one across them, each at `shard: <i>/3`, into s9/shards/stories-elicitation-delta-k3/."},
	} {
		got := convElicFinding(convElicIn{Sprint: "9", Stories: base.FieldsAwk(c.stories)}, convElicOut{Why: "bad", Owed: c.owed}, "T1", "from", "T0")
		if !strings.Contains(got, c.want) || strings.Count(got, "Fix:") != 1 || !strings.Contains(got, "not the sharded shape: bad. It is dated T1 (from), after 0.782.0 was installed (T0).") {
			t.Errorf("%s: %s", c.stories, got)
		}
	}
}

// convElicTestScene is a project with a stories series of sprint 9 and the given files below its sprint
// directory, `<path>` to text; a path that opens with / is below the project.
type convElicTestScene struct {
	t    *testing.T
	w    base.World
	base string
}

func convElicTestNew(t *testing.T, stories int, opts ...basetest.Option) convElicTestScene {
	w, _ := basetest.World(t, opts...)
	return convElicTestOver(t, w, stories)
}

// convElicTestNewToChange is convElicTestNew for a test that then commits to the project.
func convElicTestNewToChange(t *testing.T, why basetest.WhyChange, stories int, opts ...basetest.Option) convElicTestScene {
	w, _ := basetest.WorldToChange(t, why, opts...)
	return convElicTestOver(t, w, stories)
}

func convElicTestOver(t *testing.T, w base.World, stories int) convElicTestScene {
	schema, _ := base.InLayout(w.Layout, "core/schemas/sprint-status.json")
	convTestPut(t, w, schema, mergeReviewBindTestSchema(t))
	s := convElicTestScene{t, w, record.OutputName + "/planning-artifacts/s9/"}
	s.put("stories-adversarial-p1.md", convTestPass("verdict: EXIT_CONDITION_MET", "invoked_at: 2029-03-01T00:00:00Z"))
	for i := 0; i < stories; i++ {
		s.put("stories/"+string(rune('a'+i))+".md", "story\n")
	}
	return s
}

func (s convElicTestScene) put(rel, text string) {
	if strings.HasPrefix(rel, "/") {
		convTestPut(s.t, s.w, rel[1:], text)
		return
	}
	convTestPut(s.t, s.w, s.base+rel, text)
}

// convElicTestStatus is the path of one sprint status, below the project.
func convElicTestStatus(view string) string { return record.SprintViewPath("", view) }

func (s convElicTestScene) status(intensity string) {
	s.put(convElicTestStatus(record.SprintPlanning), "sprint: 9\nvalidation_intensity: "+intensity+"\n")
}

func (s convElicTestScene) shards(dir, at string, entries ...string) {
	for _, f := range convElicTestDir(entries...) {
		s.put("shards/"+dir+"/"+f.Name, "invoked_at: 2001-01-01T00:00:00Z\n"+strings.Replace(string(f.Data), "artifact:", "invoked_at: "+at+"\nartifact:", 1))
	}
}

// run judges the scene; the install is stamped at 2029-02-01 unless stamp says otherwise.
func (s convElicTestScene) run(change func(r *convRun)) (*convRun, *base.Result) {
	s.t.Helper()
	r := convTestOpen(s.t, s.w, convModeFull, "--series", s.w.Root+"/"+s.base+"stories-adversarial-p")
	r.unjudged = nil
	r.elic.stamp = func(release string) (string, string) {
		if release != "0.782.0" {
			s.t.Errorf("asked about %s", release)
		}
		return "2029-02-01T00:00:00Z", "ok"
	}
	if change != nil {
		change(r)
	}
	return r, r.convArmL()
}

func (s convElicTestScene) want(name string, change func(r *convRun), rule, text, unjudged string) {
	s.t.Helper()
	r, res := s.run(change)
	if res != nil {
		s.t.Errorf("%s: %+v", name, *res)
	}
	if got := strings.Join(r.unjudged, " "); got != unjudged {
		s.t.Errorf("%s: not judged %q, want %q", name, got, unjudged)
	}
	if rule == "" && len(r.findings) == 0 {
		return
	}
	if len(r.findings) != 1 || r.findings[0].Rule != rule || !strings.Contains(r.findings[0].Text, text) {
		s.t.Errorf("%s: %+v, want %s %q", name, r.findings, rule, text)
	}
}

const (
	convElicTestAfter  = "2029-02-01T00:00:00Z"
	convElicTestBefore = "2029-01-31T23:59:59Z"
)

func TestConvArmLShape(t *testing.T) {
	basetest.Beside(t)
	for _, opts := range [][]basetest.Option{nil, {basetest.Installed(), basetest.In("sub/dir")}} {
		s := convElicTestNew(t, 3, opts...)
		s.want("nothing records an intensity", nil, "", "", "L\tno-record")
		s.status("full")
		s.want("no elicitation", nil, "converge-l", "It is dated 2029-03-01T00:00:00Z (the series' first pass stories-adversarial-p1.md)", "")
		s.put("stories-elicitation-repair-1.md", convTestPass("invoked_at: "+convElicTestBefore))
		s.want("a repair record is none", nil, "converge-l", "no stories-elicitation record", "")
		s.put("stories-elicitation-p1.md", convTestPass("invoked_at: "+convElicTestAfter))
		s.want("one voice", nil, "converge-l", "a single voice", "")
		s.put("stories-elicitation.md", convTestPass("invoked_at: "+convElicTestBefore))
		s.want("one voice, before the release", nil, "", "", "L\tpre-era")
		s.want("no history", func(r *convRun) { r.elic.stamp = func(string) (string, string) { return "", "no-history" } }, "", "", "L\tno-history")
		s.want("no stamp", func(r *convRun) { r.elic.stamp = func(string) (string, string) { return "", "no-stamp" } }, "", "", "L\tno-stamp")
		if _, res := s.run(func(r *convRun) { r.elic.stamp = nil }); res == nil || res.Exit != 2 {
			t.Errorf("no reader: %+v", res)
		}
		if _, res := s.run(func(r *convRun) { r.elic.stamp = func(string) (string, string) { return "", "" } }); res == nil || res.Exit != 2 {
			t.Errorf("no state: %+v", res)
		}
	}

	s := convElicTestNew(t, 3)
	s.status("full")
	s.shards("stories-elicitation", convElicTestAfter, convElicTestShards("3", "a", "b", "c")...)
	s.want("sharded", nil, "", "", "")
	link := func(rel string) string {
		at := s.w.Root + "/" + s.base + rel
		if err := os.Symlink("nowhere", at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	link("stories/zz.md")
	link("shards/stories-elicitation/zz.txt")
	s.want("links to nowhere that are no shard", nil, "", "", "")
	at := link("shards/stories-elicitation/zz.md")
	s.want("a shard that is a link to nowhere", nil, "converge-l", "zz.md (no plain file)", "")
	if err := os.Remove(at); err != nil {
		t.Fatal(err)
	}
	s.put("stories/d.md", "story\n")
	s.want("a story more", nil, "converge-l", "elicit only the delta, stories d.md and cross.md (or all of cross-3.md cross-5.md cross-6.md)", "")
	s.shards("stories-elicitation-delta-k5", convElicTestAfter, "d.md|4|s9/stories/d.md", "cross.md|4")
	s.want("a delta of another count", nil, "converge-l", "elicit only the delta", "")
	s.shards("stories-elicitation-delta-k4", convElicTestAfter, "d.md|4|s9/stories/d.md", "cross.md|4")
	s.want("its delta", nil, "", "", "")
	link("shards/stories-elicitation-delta-k4/zz.md")
	s.want("a delta shard that is a link to nowhere", nil, "converge-l", "wrong names present in the delta: zz.md", "")

	s = convElicTestNew(t, 2)
	s.status("full")
	s.shards("stories-elicitation", convElicTestAfter, convElicTestShards("3", "a", "b", "c")...)
	s.want("a story less", nil, "", "", "L\tsubject-moved")
	s.want("a story less, before the release", func(r *convRun) { r.elic.stamp = func(string) (string, string) { return "", "no-stamp" } }, "", "", "L\tsubject-moved")

	s = convElicTestNew(t, 2)
	s.status("full")
	s.shards("stories-elicitation", "yesterday", "1.md|1|s9/stories/|a=1 b=1")
	s.want("undated", nil, "", "", "L\tundated")
	s.shards("stories-elicitation", convElicTestAfter, "1.md|1|s9/stories/|a=1 b=1")
	s.want("one voice in a directory", nil, "converge-l", "record 1 stories, fewer than the 2", "")
	s.put("shards/stories-elicitation/.hidden.md", "x\n")
	s.put("stories/.hidden.md", "x\n")
	s.want("hidden files are not counted", nil, "converge-l", "over 2 stories", "")
	s.status("standard")
	s.want("standard", nil, "", "", "")
	s.status("fullest")
	s.want("no such intensity", nil, "", "", "L\tunreadable")

	s = convElicTestNew(t, 0)
	s.status("full")
	s.want("no stories", nil, "", "", "")
	s.put("stories/notes.txt", "x\n")
	s.want("no story among them", nil, "", "", "")
	s = convElicTestNew(t, 2)
	s.status("full")
	s.put("stories/z.md/x", "x\n")
	s.shards("stories-elicitation", convElicTestAfter, "1.md")
	s.want("a story that is a directory", nil, "", "", "L\trefused")
}

func TestConvArmLSubject(t *testing.T) {
	basetest.Beside(t)
	s := convElicTestNew(t, 2)
	s.status("full")
	for _, dir := range []string{"s9x", "x9"} {
		at := s
		at.base = record.OutputName + "/planning-artifacts/" + dir + "/"
		at.put("stories-adversarial-p1.md", "x\n")
		at.put("stories/a.md", "x\n")
		at.want(dir, nil, "", "", "")
	}
	s.put("coe-adversarial-p1.md", "x\n")
	r := convTestOpen(t, s.w, convModeFull, "--series", s.w.Root+"/"+s.base+"coe-adversarial-p")
	if res := r.convArmL(); res != nil || len(r.findings) != 0 {
		t.Errorf("another series: %+v %+v", res, r.findings)
	}
}

func TestConvArmLIntensity(t *testing.T) {
	basetest.Beside(t)
	snapshot := func(sprint, intensity, variant string) string {
		return "## Sprint Context\n- sprint_id: " + sprint + "\n- validation_intensity: " + intensity + "\n- pipeline_variant: " + variant + "\n"
	}
	const at = "/" + record.OutputName + "/" + record.SnapshotName
	s := convElicTestNew(t, 3)
	s.status("full")
	s.put(at, snapshot("9", "standard", "none"))
	s.want("the snapshot's", nil, "", "", "")
	s.put(at, snapshot("8", "standard", "none"))
	s.want("another sprint's snapshot", nil, "converge-l", "no stories-elicitation record", "")
	s.put(at, snapshot("9", "none", "none"))
	s.want("a snapshot with none", nil, "converge-l", "no stories-elicitation record", "")
	s.put(at, snapshot("9", convElicSingle, "carry-over"))
	s.want("past two stories", nil, "converge-l-intensity", "with 3 story files", "")
	s.put(at, snapshot("8", convElicSingle, "greenfield"))
	s.status(convElicSingle)
	s.want("another sprint is not revised", nil, "", "", "")
	s.put(at, snapshot("9", "none", "none"))
	s.want("the status's, in this sprint", nil, "converge-l-intensity", "with 3 story files", "")

	s = convElicTestNew(t, 2)
	s.put(at, snapshot("9", convElicSingle, "greenfield"))
	s.want("a variant", nil, "converge-l-intensity", "greenfield", "")
	s.put(at, snapshot("9", convElicSingle, "carry-over"))
	s.want("two stories", nil, "", "", "")

	s = convElicTestNew(t, 2)
	for _, c := range []struct{ name, text, rule, unjudged string }{
		{"quoted", "sprint: 9\nvalidation_intensity: \"full\"\t# why\n", "converge-l", ""},
		{"a comment", "sprint: 9\nvalidation_intensity: full # why\n", "converge-l", ""},
		{"a comment after a tab", "sprint: 9\nvalidation_intensity: full\t# why\n", "converge-l", ""},
		{"the sprint, quoted", "sprint: \"9\"\nvalidation_intensity: full\n", "", "L\tunreadable"},
		{"the sprint, quoted, above another", "sprint: \"9\"\nsprint: 8\nvalidation_intensity: full\n", "", "L\tno-record"},
		{"an empty quoted sprint above a quoted one", "sprint: \"\"\nsprint: \"9\"\nvalidation_intensity: full\n", "", "L\tno-record"},
		{"an empty quoted sprint above a word", "sprint: \"\"\nsprint: nine\nvalidation_intensity: full\n", "", "L\tno-record"},
		{"a form feed for a sprint", "sprint:\f\nvalidation_intensity: full\n", "", "L\tno-record"},
		{"a carriage return before an intensity above it", "sprint: 9\nname: x\rvalidation_intensity: standard\nvalidation_intensity: full\n", "", ""},
		{"a carriage return before another sprint above it", "name: x\rsprint: 8\nsprint: 9\nvalidation_intensity: full\n", "", "L\tno-record"},
		{"a quote that nothing opens", "sprint: 9\nvalidation_intensity: full\"\n", "", "L\tunreadable"},
		{"an empty value in single quotes", "sprint: 9\nvalidation_intensity: ''\n", "", "L\tno-record"},
		{"a form feed for a value", "sprint: 9\nvalidation_intensity:\f\n", "", "L\tno-record"},
		{"another sprint", "sprint: 8\nvalidation_intensity: full\n", "", "L\tno-record"},
		{"another sprint, quoted", "sprint: \"8\"\nvalidation_intensity: full\n", "", "L\tunreadable"},
		{"no value", "sprint: 9\n", "", "L\tno-record"},
		{"an empty quoted value above a filled one", "sprint: 9\nvalidation_intensity: \"\"\nvalidation_intensity: full\n", "", "L\tno-record"},
		{"words after it", "sprint: 9 of 12\nvalidation_intensity: full\n", "", "L\tunreadable"},
		{"a letter after it", "sprint: 9é\nvalidation_intensity: full\n", "", "L\tunreadable"},
		{"a no-break space before the sprint", "sprint:\u00a09\nvalidation_intensity: full\n", "", "L\tunreadable"},
		{"a word above the sprint", "sprint: nine\nsprint: 9\nvalidation_intensity: full\n", "converge-l", ""},
		{"a zero before the sprint", "sprint: 09\nvalidation_intensity: full\n", "converge-l", ""},
		{"carriage returns", "sprint: 9\r\nvalidation_intensity: full\r\n", "converge-l", ""},
		{"a lone carriage return", "name: x\rsprint: 9\nvalidation_intensity: full\n", "converge-l", ""},
		{"a no-break space before the value", "sprint: 9\nvalidation_intensity:\u00a0full\n", "converge-l", ""},
		{"an em space after the value", "sprint: 9\nvalidation_intensity: full\u2003\n", "converge-l", ""},
		{"a form feed before the value", "sprint: 9\nvalidation_intensity:\ffull\n", "converge-l", ""},
		{"a letter after the value", "sprint: 9\nvalidation_intensity: fullé\n", "", "L\tunreadable"},
		{"a value in single quotes", "sprint: 9\nvalidation_intensity: 'full'\n", "converge-l", ""},
		{"text after the closing quote", "sprint: 9\nvalidation_intensity: \"full\" of it\n", "converge-l", ""},
		{"a word cut by its quotes", "sprint: 9\nvalidation_intensity: \"fu\"ll\n", "", "L\tunreadable"},
		{"a quote inside the word", "sprint: 9\nvalidation_intensity: fu\"ll\n", "", "L\tunreadable"},
		{"a backslash in the quotes", "sprint: 9\nvalidation_intensity: \"fu\\ll\"\n", "converge-l", ""},
		{"a comment in the quotes", "sprint: 9\nvalidation_intensity: \"full # why\"\n", "", "L\tunreadable"},
		{"a blank in the quotes", "sprint: 9\nvalidation_intensity: \"full \"\n", "", "L\tunreadable"},
	} {
		for _, file := range []string{convBase(convElicTestStatus(record.SprintPlanning)), convElicTestStatus(record.SprintPlanning), convElicTestStatus(record.SprintImplementation)} {
			s.put(file, c.text)
			s.want(c.name+" "+file, nil, c.rule, "no stories-elicitation record", c.unjudged)
			s.put(file, "x\n")
		}
	}
}

// A NUL byte in any of the three places stops the arm.
func TestConvArmLNulStatus(t *testing.T) {
	basetest.Beside(t)
	for _, text := range []string{"sprint: 9\x00\nvalidation_intensity: full\n", "sprint: 9\nvalidation_intensity: full\x00\n"} {
		s := convElicTestNew(t, 2)
		for _, file := range []string{convBase(convElicTestStatus(record.SprintPlanning)), convElicTestStatus(record.SprintPlanning), convElicTestStatus(record.SprintImplementation)} {
			s.put(file, text)
			s.stops(fmt.Sprintf("%q in %s", text, file))
			s.put(file, "x\n")
		}
	}
}

// stops holds that the arm could not run over a status file with a NUL byte.
func (s convElicTestScene) stops(name string) {
	s.t.Helper()
	if r, res := s.run(nil); res == nil || res.Exit != 2 || len(r.findings)+len(r.unjudged) != 0 {
		s.t.Errorf("%s: %+v %+v %q", name, res, r.findings, r.unjudged)
	}
}

// A snapshot of this sprint that names what it owes outside ASCII is a finding, whatever the history says; the
// same words in ASCII are judged as they stand.
func TestConvArmLOddSnapshot(t *testing.T) {
	basetest.Beside(t)
	const at = "/" + record.OutputName + "/" + record.SnapshotName
	early := func(r *convRun) { r.elic.stamp = func(string) (string, string) { return "", "no-stamp" } }
	for _, blank := range []string{"\u00a0", "\u2003"} {
		s := convElicTestNew(t, 3)
		s.put("stories-elicitation.md", convTestPass("invoked_at: "+convElicTestAfter))
		for _, c := range []struct{ name, text, rule, want string }{
			{"past two stories", "- sprint_id: 9\n- validation_intensity:%" + convElicSingle + "\n", "converge-l-intensity", "with 3 story files"},
			{"one voice", "- sprint_id: 9\n- validation_intensity:%full\n", "converge-l", "a single voice"},
			{"the sprint", "- sprint_id:%9\n- validation_intensity: full\n", "converge-l", "a single voice"},
			{"the variant", "- sprint_id: 9\n- validation_intensity: carry-over-single\n- pipeline_variant:%greenfield\n", "", ""},
		} {
			s.put(at, strings.Replace(c.text, "%", blank, 1))
			s.want(c.name, early, "converge-l", "outside printable ASCII", "")
			s.put(at, strings.Replace(c.text, "%", "\v", 1))
			if c.rule != "" {
				s.want(c.name+", in ASCII", nil, c.rule, c.want, "")
			}
		}
		s.put(at, "- sprint_id: 8\n- validation_intensity:"+blank+"full\n")
		s.want("another sprint's", nil, "", "", "L\tno-record")
	}
	s := convElicTestNew(t, 0)
	s.put(at, "- sprint_id: 9\n- validation_intensity:\u00a0full\n")
	s.want("no stories", nil, "", "", "")
}

// convElicTestFS answers an error when one path is looked at.
type convElicTestFS struct {
	base.FS
	bad string
}

func (f convElicTestFS) Stat(p string) (base.Info, error) {
	if p == f.bad {
		return base.Info{}, fs.ErrPermission
	}
	return f.FS.Stat(p)
}

// What is there and cannot be read or looked at is no answer.
func TestConvArmLUnreadable(t *testing.T) {
	basetest.Beside(t)
	s := convElicTestNew(t, 2)
	s.status("full")
	s.put("/"+record.OutputName+"/"+record.SnapshotName, "- sprint_id: 9\n")
	s.put("stories-elicitation.md", convTestPass("invoked_at: "+convElicTestAfter))
	s.shards("stories-elicitation", convElicTestAfter, "1.md|1")
	s.shards("stories-elicitation-delta-k2", convElicTestAfter, "a.md")
	s.want("all of it can be read", nil, "converge-l", "not a complete elicitation", "")
	s.put("shards/stories-elicitation/notes.txt", "x\n")
	s.want("a file that is no shard is not read", func(r *convRun) {
		r.w.FS = convNTestFS{s.w.FS, s.w.Root + "/" + s.base + "shards/stories-elicitation/notes.txt"}
	}, "converge-l", "notes.txt", "")
	dir := s.w.Root + "/" + s.base
	out := s.w.Root + "/" + record.OutputName + "/"
	for _, p := range []string{
		dir + "stories", out + record.SnapshotName, dir + "stories-elicitation.md",
		dir + "shards/stories-elicitation", dir + "shards/stories-elicitation/1.md", dir + "shards/stories-elicitation-delta-k2/a.md", dir[:len(dir)-1],
	} {
		if r, res := s.run(func(r *convRun) { r.w.FS = convNTestFS{s.w.FS, p} }); res == nil || res.Exit != 2 || len(r.findings) != 0 {
			t.Errorf("read %s: %+v %+v", p, res, r.findings)
		}
	}
	for _, p := range []string{dir + "stories", dir + "stories/b.md", out + record.SnapshotName, dir + "shards/stories-elicitation"} {
		if r, res := s.run(func(r *convRun) { r.w.FS = convElicTestFS{s.w.FS, p} }); res == nil || res.Exit != 2 || len(r.findings) != 0 {
			t.Errorf("look at %s: %+v %+v", p, res, r.findings)
		}
	}
	// The status is read beside the sprint directory, whatever the directories above it are called.
	s.base = "st/planning-artifacts/s9/"
	s.put("stories-adversarial-p1.md", convTestPass("invoked_at: "+convElicTestAfter))
	s.put("stories/a.md", "x\n")
	s.want("outside", nil, "", "", "L\tno-record")
	for _, p := range []string{"", "../", "../../implementation-artifacts/"} {
		p += convBase(convElicTestStatus(record.SprintPlanning))
		s.put(p, "sprint: 9\nvalidation_intensity: full\n")
		s.want("outside, with "+p, nil, "converge-l", "no stories-elicitation record", "")
		if err := s.w.FS.Remove(s.w.Root + "/" + s.base + p); err != nil {
			t.Fatal(err)
		}
	}
	s.put("/st/"+record.SnapshotName, "- sprint_id: 9\n- validation_intensity: full\n")
	s.want("outside, with a snapshot", nil, "converge-l", "no stories-elicitation record", "")
}

// The sprint statuses are asked in order, up to the first that is the sprint's; one that is asked and cannot be
// read stops the arm.
func TestConvArmLStatusOrder(t *testing.T) {
	basetest.Beside(t)
	s := convElicTestNew(t, 2)
	slot, planning, building := convBase(convElicTestStatus(record.SprintPlanning)), convElicTestStatus(record.SprintPlanning), convElicTestStatus(record.SprintImplementation)
	bad := func(p string) func(r *convRun) {
		return func(r *convRun) { r.w.FS = convNTestFS{s.w.FS, s.w.Root + p} }
	}
	s.put(planning, "sprint: 9\nvalidation_intensity: full\n")
	stops := func(name string) {
		t.Helper()
		if r, res := s.run(bad(planning)); res == nil || res.Exit != 2 || len(r.findings)+len(r.unjudged) != 0 {
			t.Errorf("%s: %+v %+v", name, res, r.findings)
		}
	}
	stops("the one that is there cannot be read")
	s.put(building, "sprint: 9\nvalidation_intensity: full\n")
	stops("the same, with another after it")
	s.put(slot, "sprint: 9\nvalidation_intensity: standard\n")
	s.want("the same, with one before it", bad(planning), "", "", "")
	s.put(slot, "x\n")
	for text, name := range map[string]string{"sprint: \"9\"\n": "the sprint in quotes", "sprint: 9 of 12\n": "words after the sprint", "sprint: 8\n": "another sprint"} {
		s.put(planning, text+"validation_intensity: standard\n")
		s.want(name+": the next one answers", nil, "converge-l", "no stories-elicitation record", "")
	}
	s.put(planning, "sprint: 09\nvalidation_intensity: standard\n")
	s.want("a zero before the sprint: it answers itself", nil, "", "", "")
	s.put(planning, "sprint: 9\n")
	s.want("the sprint's own without an intensity ends the search", nil, "", "", "L\tno-record")
	s.put(planning, "sprint: 9\nvalidation_intensity: standard\n")
	s.want("the first one answers", nil, "", "", "")
	s.put(slot, "sprint: \"9\"\nvalidation_intensity: full\n")
	s.want("the sprint in quotes, before the others: the next one answers", nil, "", "", "")
	s.put(slot, "validation_intensity: full\n")
	s.want("one that names no sprint", nil, "", "", "")
	s.put(planning, "sprint: 9\nvalidation_intensity: full\n")
	s.put(slot, "sprint: 9\r\nvalidation_intensity: standard\r\n")
	s.want("one with carriage returns ends the search", nil, "", "", "")
	s.put(planning, "sprint: 9\nvalidation_intensity: standard\n")
	s.put(slot, "sprint: 9\x00\nvalidation_intensity: full\n")
	s.stops("a NUL after the sprint: no other file answers in its place")

	// A freeze under another path is not the sprint's own.
	s = convElicTestNew(t, 2)
	s.put("../sprint-status/sprint-9.yaml", "sprint: 9\nvalidation_intensity: standard\n")
	s.want("a freeze elsewhere", nil, "", "", "L\tno-record")
	schema, _ := base.InLayout(s.w.Layout, "core/schemas/sprint-status.json")
	if err := s.w.FS.Remove(s.w.Root + "/" + schema); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"no schema, no record", "no schema"} { // where the stories lie is not known
		if r, res := s.run(nil); res == nil || res.Exit != 2 || len(r.findings)+len(r.unjudged) != 0 {
			t.Errorf("%s: %+v %+v", name, res, r.findings)
		}
		s.status("full")
	}
}

// A status file that names no sprint is not sprint 0's.
func TestConvArmLNoSprint(t *testing.T) {
	basetest.Beside(t)
	s := convElicTestNew(t, 2)
	s.base = record.OutputName + "/planning-artifacts/s0/"
	s.put("stories-adversarial-p1.md", convTestPass("invoked_at: "+convElicTestAfter))
	s.put("stories/a.md", "x\n")
	s.put(convElicTestStatus(record.SprintPlanning), "validation_intensity: full\n")
	s.want("no sprint", nil, "", "", "L\tno-record")
	s.put(convElicTestStatus(record.SprintPlanning), "sprint: 0\nvalidation_intensity: full\n")
	s.want("sprint 0", nil, "converge-l", "no stories-elicitation record", "")
}

// The zeros before the sprint of a directory's name count for nothing.
func TestConvArmLZeros(t *testing.T) {
	basetest.Beside(t)
	s := convElicTestNew(t, 2)
	s.base = record.OutputName + "/planning-artifacts/s09/"
	s.put("stories-adversarial-p1.md", convTestPass("invoked_at: "+convElicTestAfter))
	s.put("stories/a.md", "x\n")
	for _, sprint := range []string{"9", "09"} {
		s.put(convElicTestStatus(record.SprintPlanning), "sprint: "+sprint+"\nvalidation_intensity: full\n")
		s.want(sprint, nil, "converge-l", "no stories-elicitation record", "")
	}
	s.put(convElicTestStatus(record.SprintPlanning), "sprint: 90\nvalidation_intensity: full\n")
	s.want("90", nil, "", "", "L\tno-record")
}

// A status that is there and gives no reading stops the arm, unless one asked before it is the sprint's.
func TestConvArmLStatusStops(t *testing.T) {
	basetest.Beside(t)
	for name, spoil := range map[string]func(p string) error{
		"a number too large": func(p string) error {
			return os.WriteFile(p, []byte("sprint: 9223372036854775807\nvalidation_intensity: full\n"), 0o644)
		},
		"a pipe":          func(p string) error { return syscall.Mkfifo(p, 0o644) },
		"a loop of links": func(p string) error { return os.Symlink(p, p) },
	} {
		s := convElicTestNew(t, 2)
		planning := convElicTestStatus(record.SprintPlanning)
		s.put(convElicTestStatus(record.SprintImplementation), "sprint: 9\nvalidation_intensity: full\n")
		s.want(name+", not there yet", nil, "converge-l", "no stories-elicitation record", "")
		if err := spoil(s.w.Root + planning); err != nil {
			t.Fatal(err)
		}
		if r, res := s.run(nil); res == nil || res.Exit != 2 || len(r.findings)+len(r.unjudged) != 0 {
			t.Errorf("%s: %+v %+v %q", name, res, r.findings, r.unjudged)
		}
		s.put(convBase(planning), "sprint: 9\nvalidation_intensity: standard\n")
		s.want(name+", with one before it", nil, "", "", "")
	}
}
