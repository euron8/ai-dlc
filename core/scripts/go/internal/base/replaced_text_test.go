package base

import (
	"fmt"
	"strings"
	"testing"
)

func TestOldFinder(t *testing.T) {
	const (
		one   = "core/scripts/zz-one.sh"
		eng   = "core/skills/ai-dlc-update/reconcile/zz-eng.sh"
		tool  = "scripts/zz-tool.sh"
		initA = "core/scripts/zz_pkg/__init__.py"
		initB = "core/scripts/zz_pkg/sub/__init__.py"
		lib   = "core/scripts/ai_dlc/zz-lib.py"
		libT  = "core/scripts/ai_dlc/tests/zz-libt.py"
		test  = "core/fixtures/zz-test/"
	)
	f := NewOldFinder([]string{one, eng, tool, initA, initB, lib, libT, test})
	inst := strings.Join([]string{"scripts", "ai-dlc", "zz-one.sh"}, "/")
	for _, c := range []struct {
		label, text string
		want        string
	}{
		{"the path", "run " + one + " now", one},
		{"the installed path", "run `" + inst + "`", one},
		{"the installed path under a variable", "bash \"$ROOT/" + inst + "\" --x", one},
		{"the bare name", "zz-one.sh says so", one},
		{"the bare name at a sentence's end", "Run zz-one.sh.", one},
		{"the bare name with a line number", "(zz-one.sh:12)", one},
		{"the bare name after a dash", "-zz-one.sh", one},
		{"some directory in front", "reconcile/zz-eng.sh", eng},
		{"a file whose path is the same in both layouts", "./" + tool, tool},
		{"a longer name in front", "my-zz-one.sh", ""},
		{"a longer name behind", "zz-one.sh.bak zz-one.sh-old", ""},
		{"another case", "ZZ-one.sh", ""},
		{"no extension", "zz-one", ""},
		{"a pattern", "zz-*.sh", ""},
		{"a bare name two files share", "__init__.py", ""},
		{"that name by path", initB, initB},
		{"a library file by its bare name, as any project may call its own", "zz-lib.py zz-libt.py src/zz-lib.py my_ai_dlc/zz-lib.py", ""},
		{"one by its path", lib, lib},
		{"one by the library's directory", "python3 ai_dlc/zz-lib.py", lib},
		{"one of its tests under a variable", "$R/ai_dlc/tests/zz-libt.py", libT},
		{"an old test by its path", "core/fixtures/zz-test/run.sh", test},
		{"by its installed path", "see tests/fixtures/zz-test/", test},
		{"with no closing slash", "core/fixtures/zz-test.", test},
		{"under a variable", "$R/core/fixtures/zz-test/x", test},
		{"an old test's name in prose", "the zz-test case", ""},
		{"a longer test name", "core/fixtures/zz-test-b/run.sh", ""},
		{"another directory's tests", "my-tests/fixtures/zz-test/", ""},
		{"a listed test from fixtures/ on", "see `fixtures/zz-test/`", test},
		{"an unlisted one", "fixtures/own/", ""},
		{"a script under an unlisted one", "fixtures/own/zz-one.sh", one},
		{"with a slash in front", "<root>/fixtures/zz-test/x", test},
		{"a longer directory name", "my-fixtures/zz-test/", ""},
		{"a listed bare name inside an unlisted test", "tests/fixtures/own/zz-one.sh", ""},
		{"the tests' directory itself", "core/fixtures/", ""},
		{"a tab ends a name", "a\tzz-one.sh\tb", one},
		{"a carriage return ends a name", "zz-one.sh\r", one},
		{"a NUL ends a name", "x\x00zz-one.sh\x00", one},
		{"bytes that are no UTF-8 end a name", "\xffzz-one.sh\xfe", one},
		{"a non-ASCII space ends a name", "a\u00a0zz-one.sh\u2003b", one},
		{"a non-ASCII letter ends a name", "\u00e9zz-one.sh\u00e9", one},
		{"a name cut by a line end", "zz-\none.sh", ""},
	} {
		var got []string
		for _, h := range f.Find(c.text) {
			got = append(got, h.Old)
		}
		if strings.Join(got, ",") != c.want {
			t.Errorf("%s: %q found %v, want %q", c.label, c.text, got, c.want)
		}
	}

	// A name that is the caller's own does not hide the old one behind it on the line.
	own := func(name string) bool { return name == "own/zz-one.sh" }
	if hits := f.FindBut("own/zz-one.sh. zz-one.sh\nown/zz-one.sh", own); fmt.Sprint(hits) != fmt.Sprint([]OldHit{{1, one}}) {
		t.Errorf("less the caller's own: %v", hits)
	}

	got := fmt.Sprint(f.Find("zz-one.sh and " + one + "\n\nzz-eng.sh zz-one.sh\n"))
	if want := fmt.Sprint([]OldHit{{1, one}, {3, eng}, {3, one}}); got != want {
		t.Errorf("lines: got %s, want %s", got, want)
	}
	if hits := NewOldFinder(nil).Find("zz-one.sh core/fixtures/zz-test/"); len(hits) != 0 {
		t.Errorf("no old file, yet found %v", hits)
	}
}
