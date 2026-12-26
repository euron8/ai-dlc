package record

import (
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestJoinPartitionValidate(t *testing.T) {
	const head = JoinPartitionHeader + "\n"
	badKey := func(k string) string { return "the key '" + k + "' is not <shard file>.md#<id>" }
	badDir := func(k string) string {
		return "the key '" + k + "' has a directory part outside [A-Za-z0-9._/-] or holding '..'"
	}
	member := func(f string) string { return "the files field '" + f + "' has an empty or '-' member" }
	outside := func(f string) string { return "the files field '" + f + "' holds an absolute path or a '..'" }
	const fields = "a route line is exactly three TAB-separated fields: serial, key, files"
	for _, c := range []struct{ line, kind, text string }{
		{"serial\t1.md#F-1\t-", "", ""},
		{"serial\t1.md#F-1\tst/a.md st/b.md", "", ""},
		{"serial\ta-b/c.d/x_1-y.md#9.a_b-", "fields", fields},
		{"serial\ta-b/c.d/x_1-y.md#9.a_b-\tx", "", ""},
		{"", "fields", fields},
		{"serial\t1.md#F-1\tx\ty", "fields", fields},
		{"serial 1.md#F-1 -", "fields", fields},
		{"Serial\t1.md#F-1\t-", "word", "the first field is not 'serial'"},
		{" serial\t1.md#F-1\t-", "word", "the first field is not 'serial'"},
		{"serial\t../1.md#F-1\t-", "dir", badDir("../1.md#F-1")},
		{"serial\ta b/1.md#F-1\t-", "dir", badDir("a b/1.md#F-1")},
		{"serial\té/1.md#F-1\t-", "dir", badDir("é/1.md#F-1")},
		{"serial\t1.txt#F-1\t-", "key", badKey("1.txt#F-1")},
		{"serial\t1.MD#F-1\t-", "key", badKey("1.MD#F-1")},
		{"serial\t.md#F-1\t-", "key", badKey(".md#F-1")},
		{"serial\t-1.md#F-1\t-", "key", badKey("-1.md#F-1")},
		{"serial\t1.2.md#F-1\t-", "key", badKey("1.2.md#F-1")},
		{"serial\té.md#F-1\t-", "key", badKey("é.md#F-1")},
		{"serial\t1.md\t-", "key", badKey("1.md")},
		{"serial\t1.md#\t-", "key", badKey("1.md#")},
		{"serial\t1.md#-1\t-", "key", badKey("1.md#-1")},
		{"serial\t1.md#F 1\t-", "key", badKey("1.md#F 1")},
		{"serial\t1.md#F#1\t-", "key", badKey("1.md#F#1")},
		{"serial\t\t-", "key", badKey("")},
		{"serial\t1.md#F-1\t", "files", "the files field is empty (write - when the files are unknown)"},
		{"serial\t1.md#F-1\ta  b", "files", member("a  b")},
		{"serial\t1.md#F-1\t a", "files", member(" a")},
		{"serial\t1.md#F-1\ta -", "files", member("a -")},
		{"serial\t1.md#F-1\ta-b -c", "", ""},
		{"serial\t1.md#F-1\t/a", "files", outside("/a")},
		{"serial\t1.md#F-1\ta /b", "files", outside("a /b")},
		{"serial\t1.md#F-1\ta/../b", "files", outside("a/../b")},
		{"serial\t1.md#F-1\ta  ..", "files", outside("a  ..")},
		{"serial\t1.md#F-1\ta.md\x00", "fields", fields},
	} {
		rows, faults := JoinPartitionValidate("d/f", []byte(head+c.line+"\n"))
		if c.kind == "" {
			f := strings.Split(c.line, "\t")
			if len(faults) != 0 || len(rows) != 1 || rows[0] != (JoinPartitionRow{f[1], f[2]}) || rows[0].Line() != c.line {
				t.Errorf("%q: %+v %+v", c.line, rows, faults)
			}
			continue
		}
		if rows != nil || len(faults) != 1 || faults[0].Kind != c.kind || faults[0].Line != 2 || faults[0].Text != "d/f:2: "+c.text {
			t.Errorf("%q: %+v %+v, want %s %s", c.line, rows, faults, c.kind, c.text)
		}
	}

	for text, ok := range map[string]bool{head: true, JoinPartitionHeader: true, "": false, "\n": false, "# findings-partition v2\n": false, "# findings-partition v1 \n": false, "# findings-partition v1\r\n": false} {
		_, faults := JoinPartitionValidate("d/f", []byte(text + "x\n")[:len(text)])
		if ok != (len(faults) == 0) || !ok && faults[0].Text != "d/f: line 1 is not exactly '# findings-partition v1'; a malformed route file is never dealt from: fix it, or delete it and brief those findings to the writer by hand" {
			t.Errorf("%q: %+v", text, faults)
		}
	}
	for _, c := range []struct {
		a, b   string
		repeat bool
	}{{"1.md#F-1", "01.md#F-1", true}, {"a/1.md#F-1", "a/001.md#F-1", true}, {"a/1.md#F-1", "b/1.md#F-1", false}, {"1.md#F-1", "a/1.md#F-1", false},
		{"./1.md#F-1", "1.md#F-1", true}, {"0.md#F-1", "00.md#F-1", true}, {"10.md#F-1", "1.md#F-1", false}, {"x1.md#F-1", "x01.md#F-1", false}, {"1.md#F-1", "1.md#f-1", false}} {
		_, faults := JoinPartitionValidate("f", []byte(head+"serial\t"+c.a+"\t-\nserial\t"+c.b+"\t-"))
		if c.repeat != (len(faults) == 1) || c.repeat && (faults[0].Kind != JoinPartitionRepeated || faults[0].Text != "f:3: the key '"+c.b+"' repeats an earlier line (ordinals compare numerically)") {
			t.Errorf("%s %s: %+v", c.a, c.b, faults)
		}
	}
	if p := JoinPartitionParse([]byte(head + "serial\t1.md#a\t-\nserial\tx\nother\t2.md#a\t-\nserial\t3.md#a\ta b")); !p.Header || len(p.Rows) != 2 || !slices.Equal(p.Rows[1].FileList(), []string{"a", "b"}) || p.Rows[0].FileList() != nil {
		t.Errorf("%+v", p)
	}
	if p := JoinPartitionParse([]byte("other\nserial\t1.md#a\t-\n")); p.Header || p.Rows != nil {
		t.Errorf("%+v", p)
	}
}

func TestJoinPartitionAppend(t *testing.T) {
	w, _ := basetest.World(t)
	dir := w.Root + "/st/shards"
	read := func() string {
		data, err := w.FS.ReadFile(JoinPartitionPath(dir))
		if err != nil {
			return "none"
		}
		return string(data)
	}
	if _, _, there, err := JoinPartitionRead(w, dir); there || err != nil {
		t.Fatal(there, err)
	}
	if err := JoinPartitionAppend(w, dir, nil); err != nil || read() != "none" {
		t.Fatal(err, read())
	}
	add := func(keys ...string) error {
		var rows []JoinPartitionRow
		for _, k := range keys {
			rows = append(rows, JoinPartitionRow{k, JoinPartitionNoFiles})
		}
		return JoinPartitionAppend(w, dir, rows)
	}
	if err := add("1.md#a", "2.md#a"); err != nil {
		t.Fatal(err)
	}
	// A last row with no line end keeps its line.
	if err := w.FS.WriteFile(JoinPartitionPath(dir), []byte(strings.TrimSuffix(read(), "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := add("3.md#a"); err != nil {
		t.Fatal(err)
	}
	want := "# findings-partition v1\nserial\t1.md#a\t-\nserial\t2.md#a\t-\nserial\t3.md#a\t-\n"
	if read() != want {
		t.Fatalf("%q", read())
	}
	rows, faults, there, err := JoinPartitionRead(w, dir)
	if len(rows) != 3 || faults != nil || !there || err != nil {
		t.Error(rows, faults, there, err)
	}
	for _, k := range []string{"02.md#a", "x", "4.md#a\t-\nserial\t5.md#a", "4.md#a\x00"} {
		if err := add("6.md#a", k); err == nil || read() != want {
			t.Errorf("%q: %v %q", k, err, read())
		}
	}
	if err := w.FS.WriteFile(JoinPartitionPath(dir), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := add("1.md#a"); err == nil || read() != "" {
		t.Error("a file with no header was added to")
	}
	if err := w.FS.Remove(JoinPartitionPath(dir)); err != nil {
		t.Fatal(err)
	}
	if err := w.FS.Mkdir(JoinPartitionPath(dir), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, there, err := JoinPartitionRead(w, dir); !there || err == nil {
		t.Error("a directory was read as a route file")
	}
}
