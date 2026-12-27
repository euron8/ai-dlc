package hooks

import (
	"reflect"
	"strings"
	"testing"
)

// What a newest record says: ok is false for one that cannot be judged, and an oddity a lenient reader takes never
// makes it one.
func TestRemedLiveRead(t *testing.T) {
	fail := `{"catalog":"core","verdicts":[{"check_id":"3a","verdict":"FAIL"}]}`
	row := func(id string) string {
		return `{"catalog":"core","verdicts":[{"check_id":` + id + `,"verdict":"FAIL"}]}`
	}
	for name, c := range map[string]struct {
		text string
		want string // failing ids, "|", the catalog; "-" for one that is not judged
	}{
		"plain":                             {fail, "3a|core"},
		"nothing at all":                    {"", "|(malformed-catalog)"},
		"null":                              {"null", "|"},
		"a number":                          {"7", "-"},
		"a list":                            {"[]", "-"},
		"a word":                            {"x", "-"},
		"cut off":                           {fail[:30], "-"},
		"a word after it":                   {fail + " x", "-"},
		"a second value":                    {fail + "\n{}", "3a|(malformed-catalog)"},
		"a list after it":                   {fail + "[]", "-"},
		"a list before it":                  {"[]" + fail, "3a|(malformed-catalog)"},
		"a byte order mark":                 {"\xef\xbb\xbf" + fail, "3a|core"},
		"NULs around it":                    {"\x00" + fail + "\x00", "3a|core"},
		"a tab in a string":                 {`{"x":"a` + "\t" + `b",` + fail[1:], "3a|core"},
		"a tab after a backslash":           {`{"x":"a\` + "\t" + `b",` + fail[1:], "-"},
		"half a pair, first":                {`{"x":"\ud800",` + fail[1:], "3a|core"},
		"half a pair, second":               {`{"x":"\udc00",` + fail[1:], "3a|core"},
		"a whole pair":                      {`{"x":"\ud83d\ude00",` + fail[1:], "3a|core"},
		"half a pair and an escape":         {`{"x":"\ud800\n",` + fail[1:], "3a|core"},
		"half a pair and a letter":          {`{"x":"\ud800a",` + fail[1:], "3a|core"},
		"not a number elsewhere":            {`{"x":NaN,"y":-Infinity,"z":007,` + fail[1:], "3a|core"},
		"an id that is not a number":        {row("nan"), "(malformed-id)|core"},
		"an id with zeros before it":        {row("03"), "(malformed-id)|core"},
		"an id with a power":                {row("3e0"), "(malformed-id)|core"},
		"an id that is a number":            {row("3"), "3|core"},
		"an id that is null":                {row("null"), "null|core"},
		"an empty id":                       {row(`""`), "(malformed-id)|core"},
		"an id with a blank":                {row(`"3 a"`), "(malformed-id)|core"},
		"an id with a line end":             {row(`"3a\n"`), "(malformed-id)|core"},
		"an id with a space outside ASCII":  {row("\"3a\u00a0\""), "3a\u00a0|core"},
		"an id with a letter outside ASCII": {row(`"é"`), "é|core"},
		"rows in an object":                 {`{"verdicts":{"b":{"check_id":"2","verdict":"FAIL"},"a":{"check_id":"1","verdict":"FAIL"}}}`, "1 2|"},
		"a row that is null":                {`{"verdicts":[null]}`, "|"},
		"a row that is text":                {`{"verdicts":["x"]}`, "-"},
		"a verdict in small letters":        {`{"verdicts":[{"check_id":"1","verdict":"fail"}]}`, "|"},
		"a verdict with a blank":            {`{"verdicts":[{"check_id":"1","verdict":"FAIL "}]}`, "|"},
		"a verdict that is a number":        {`{"verdicts":[{"check_id":"1","verdict":7}]}`, "|"},
		"a key in capitals":                 {`{"VERDICTS":[{"check_id":"1","verdict":"FAIL"}]}`, "|"},
		"a key twice, the last counts":      {`{"verdicts":[],` + fail[1:], "3a|core"},
		"a catalog that is false":           {strings.Replace(fail, `"core"`, "false", 1), "3a|"},
		"a catalog with a blank":            {strings.Replace(fail, `"core"`, `"co re"`, 1), "3a|(malformed-catalog)"},
		"deeper than one reader goes":       {`{"x":` + strings.Repeat("[", 400) + strings.Repeat("]", 400) + "," + fail[1:], "3a|core"},
	} {
		got := "-"
		if l, ok := remedLive([]byte(c.text)); ok {
			got = strings.Join(l.Fails.all(), " ") + "|" + l.Catalog
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// What a pass of the convict set says: one that not every reader can read is a failure of its own.
func TestRemedConvictRead(t *testing.T) {
	fail := `{"catalog":"core","verdicts":[{"check_id":"3a","verdict":"FAIL"},{"check_id":"3a","verdict":"FAIL"},{"check_id":"4","verdict":"FAIL_WAIVED"},7]}`
	for name, c := range map[string]struct {
		stem, text string
		read       bool
		want       string
	}{
		"plain":                        {remedPass1, fail, true, "3a 4|core"},
		"clean":                        {remedPass1, `{"catalog":"core"}`, true, "|core"},
		"two values":                   {remedPass1, fail + `{"catalog":"core","verdicts":[{"check_id":"5","verdict":"FAIL"}]}`, true, "3a 5 4|core"},
		"two catalogs":                 {remedPass1, fail + `{"catalog":"ext"}`, true, "3a 4|(malformed-catalog)"},
		"not read":                     {remedPass1, fail, false, "(unreadable)|(unreadable)"},
		"empty":                        {remedPass1, " \n", true, "(unreadable)|(unreadable)"},
		"null":                         {remedPass1, "null", true, "(unreadable)|(unreadable)"},
		"cut off":                      {remedPass1, fail[:20], true, "(unreadable)|(unreadable)"},
		"a NUL":                        {remedPass1, fail + "\x00", true, "(unreadable)|(unreadable)"},
		"a tab in a string":            {remedPass1, `{"x":"` + "\t" + `",` + fail[1:], true, "(unreadable)|(unreadable)"},
		"half a pair, first":           {remedPass1, `{"x":"\ud800",` + fail[1:], true, "(unreadable)|(unreadable)"},
		"half a pair, second":          {remedPass1, `{"x":"\udc00",` + fail[1:], true, "(unreadable)|(unreadable)"},
		"half a pair and an escape":    {remedPass1, `{"x":"\ud800\n",` + fail[1:], true, "(unreadable)|(unreadable)"},
		"half a pair and a letter":     {remedPass1, `{"x":"\ud800a",` + fail[1:], true, "(unreadable)|(unreadable)"},
		"a whole pair":                 {remedPass1, `{"x":"\ud83d\ude00",` + fail[1:], true, "3a 4|core"},
		"deeper than one reader goes":  {remedPass1, `{"x":` + strings.Repeat("[", 250) + strings.Repeat("]", 250) + "," + fail[1:], true, "(unreadable)|(unreadable)"},
		"as deep as every reader goes": {remedPass1, `{"x":` + strings.Repeat("[", 249) + strings.Repeat("]", 249) + "," + fail[1:], true, "3a 4|core"},
		"a name with a blank":          {"a b-20300102T020000Z", fail, true, "(unreadable)|(unreadable)"},
		"a name outside ASCII":         {"é-20300102T020000Z", fail, true, "(unreadable)|(unreadable)"},
		"a name that is an option":     {"-20300102T020000Z", fail, true, "(unreadable)|(unreadable)"},
	} {
		p := remedConvict(c.stem, []byte(c.text), c.read)
		if got := strings.Join(p.ids(), " ") + "|" + p.Catalog; got != c.want || p.Unread != strings.HasPrefix(c.want, "(unr") {
			t.Errorf("%s: %q unread %v, want %q", name, got, p.Unread, c.want)
		}
	}
	if got := remedSafeStem("a\nb é_c.d-1"); got != "a?b???_c.d-1" {
		t.Errorf("a stem as it is shown: %q", got)
	}
}

// The newest pass, and the passes from a bound one on.
func TestRemedOrder(t *testing.T) {
	stems := []string{"a-1", "b-3", "c-3", "d-2", "e"}
	if got := remedNewest(stems[:4]); !reflect.DeepEqual(got, []string{"b-3", "c-3"}) {
		t.Errorf("the newest: %q", got)
	}
	if got := remedNewest([]string{"x-"}); got != nil {
		t.Errorf("a stem with no time: %q", got)
	}
	if got := remedSince(stems[:4], "d-2"); !reflect.DeepEqual(got, []string{"b-3", "c-3", "d-2"}) && !reflect.DeepEqual(got, []string{"c-3", "b-3", "d-2"}) {
		t.Errorf("from the bound one on: %q", got)
	}
	if got := remedSince(stems[:4], ""); len(got) != 4 {
		t.Errorf("with none bound: %q", got)
	}
}

// The path rules on text: a name counts at the start or after a slash, whole.
func TestRemedPathRules(t *testing.T) {
	s := remedState
	for p, want := range map[string]string{ // g guarded, p permitted
		"docs/x": "g", "a/docs/x": "g", "/docs/x": "g", "mydocs/x": "", "docs": "", "Docs/x": "",
		s + "planning-artifacts/x": "g", "/w/" + s + "implementation-artifacts/x": "g", s + "gate-adjudication/x": "g", "x" + s + "gate-adjudication/x": "",
		s + "spawn-ledger.jsonl": "g", "/w/" + s + "subagent-context.jsonl": "g", "spawn-ledger.jsonl": "", "x" + s + "spawn-ledger.jsonl": "",
		"pipeline-snapshot" + ".md": "p", "a/pipeline-snapshot-history" + ".md": "p", "xpipeline-snapshot" + ".md": "",
		"docs/sprint-status.yaml": "gp", "docs/sprint-status.yaml.x": "g", "docs/escalations/x": "gp", "docs/xescalations/x": "g",
		"docs/a-resolution-p1" + ".md": "gp", "docs/a-resolution-p" + ".md": "gp", "docs/a-resolution-1" + ".md": "g", "docs/a-resolution-p1.txt": "g",
		s + "ai-dlc-update/x": "p", "docs/a\nb": "g",
	} {
		got := ""
		if remedGuarded(p) {
			got += "g"
		}
		if remedPermitted(p) {
			got += "p"
		}
		if got != want {
			t.Errorf("%q: %q, want %q", p, got, want)
		}
	}
	for p, want := range map[string]string{"/a/./b//c/../d/": "/a/b/d", "/../a": "/a", "/": "/", "/a/..": "/"} {
		if got := remedCollapse(p); got != want {
			t.Errorf("collapse %q: %q, want %q", p, got, want)
		}
	}
	for _, c := range [][5]string{{"/w/Docs/a", "/w/docs/a", "/w", "Docs/a", "in"}, {"/x/a", "/w/b/c/a", "/w", "x/a", "in"},
		{"/a", "/w/b/c/d/a", "/w", "b/c/d/a", "in"}, {"/w", "/w", "/w", "", ""}, {"/wx/a", "/wx/a", "/w", "", ""}, {"/a/b", "/a/b", "/", "a/b", "in"}} {
		if rel, in := remedTail(c[0], c[1], c[2]); in != (c[4] == "in") || in && c[3] != "x/a" && rel != c[3] {
			t.Errorf("tail of %q: %q %v", c[:3], rel, in)
		}
	}
	for rel, want := range map[string]bool{"src/a": true, "src": true, "srcs/a": false, "a/src/b": false, "": false} {
		if got := remedInRoots(rel, []string{"", "/", "src/", "x"}); got != want {
			t.Errorf("in the roots, %q: %v", rel, got)
		}
	}
	if got := remedLongest("/w/a/b", []string{"/w", "/w/a", "/w/ab", "/w/a/b/c"}); got != "/w/a" {
		t.Errorf("the longest tree: %q", got)
	}
}

// Whose tree a written path is in, and what it is called there.
func TestRemedSubjects(t *testing.T) {
	art := remedState + "planning-artifacts/x"
	for p, want := range map[string]remedSubject{
		"/w/" + art: {art, "/w"}, art: {art, "/w"}, "/o/" + art: {art, "/o"},
		"/w/" + art + "/" + art:         {art + "/" + art, "/w"},
		"/o/" + remedState + "y/" + art: {remedState + "y/" + art, "/o"},
		"/w/" + remedState + "y/" + art: {remedState + "y/" + art, "/w"},
		"/" + art:                       {art, ""},
		"/w/" + remedState + "other":    {}, "x" + art: {}, "/w/x" + art: {}, "": {},
	} {
		got, ok := remedSubjectOf(p, "/w/", false)
		if got != want || ok != (want != remedSubject{}) {
			t.Errorf("%q: %+v %v, want %+v", p, got, ok, want)
		}
	}
	for _, c := range [][5]string{{"/w/docs/a", "/w/_s", "/w", "docs/a", "y"}, {"/w/_s/a", "/w/_s", "/w", remedState + "a", "y"},
		{"/s/a", "/s", "/w", remedState + "a", "y"}, {"/o/a", "/w/_s", "/w", "", ""}, {"/a", "/s", "/", "a", "y"}} {
		if got, ok := remedDocumentPath(c[0], c[1], c[2]); got != c[3] || ok != (c[4] == "y") {
			t.Errorf("a document's name %q: %q %v", c, got, ok)
		}
	}
}

// Which files may be a repair record, and which sprint directories are before the pass's own.
func TestRemedRepairFiles(t *testing.T) {
	for n, want := range map[string]bool{"gate-x-repair-p1" + ".md": true, "gate-x-repair-p12" + ".md": true, "gate-x-repair-p" + ".md": true, "gate-xrepair" + ".md": true, "gate-repair" + ".md": true, "gate-x" + ".md": false,
		"gate-x-repair-p1.txt": false, "xgate-x-repair-p1" + ".md": false, "gate-x-repair" + ".md": true} {
		if got := remedRepairName(n); got != want {
			t.Errorf("%q: %v, want %v", n, got, want)
		}
	}
	for _, c := range []struct {
		dir, sprint string
		want        bool
	}{{"s6", "7", true}, {"s7", "7", false}, {"s10", "7", false}, {"s9", "10", true}, {"s06", "7", true}, {"s6", "", false},
		{"s6x", "7", false}, {"s", "7", false}, {"s99999999999999999999", "7", false}, {"s6", "99999999999999999999", true}} {
		if got := remedOlderSprint(c.dir, c.sprint); got != c.want {
			t.Errorf("%s before sprint %s: %v, want %v", c.dir, c.sprint, got, c.want)
		}
	}
}
