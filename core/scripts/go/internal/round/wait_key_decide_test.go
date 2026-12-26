package round

import "testing"

// The key of a target is what the system's cksum tool gives for the same bytes: the values were taken from
// that tool once and are written here.
func TestWaitKeyIsTheCksumOfTheName(t *testing.T) {
	for _, c := range []struct{ prefix, target, want string }{
		{"", "", "42949672950"},
		{"", "a", "12207047661"},
		{"ignored/", "/abs/path/1.md", "111000683014"},
		{"shards/a/", "1.md", "146772383313"},
		{"", "shards/a/1.md", "146772383313"},
		{"_out/", "x y.md", "356828317611"},
		{"", "\xc3\xa9.md", "748276505"},
	} {
		if got := waitKey(c.prefix, c.target); got != c.want {
			t.Errorf("waitKey(%q, %q) = %q, want %q", c.prefix, c.target, got, c.want)
		}
	}
}

func TestWaitKeyPrefix(t *testing.T) {
	for _, c := range []struct{ cwd, root, want string }{
		{"/r", "/r", ""},
		{"/r/a/b", "/r", "a/b/"},
		{"/rx", "/r", "/rx/"},
		{"/elsewhere", "/r", "/elsewhere/"},
	} {
		if got := waitKeyPrefix(c.cwd, c.root); got != c.want {
			t.Errorf("waitKeyPrefix(%q, %q) = %q, want %q", c.cwd, c.root, got, c.want)
		}
	}
}

func TestWaitStepWord(t *testing.T) {
	for _, c := range []struct{ dir, want string }{
		{"x/shards/arch-repair", "arch"},
		{"x/shards/arch-repair/", "arch"},
		{"x/shards/arch-repair///", "arch"},
		{"arch-repair-p2", "arch"},
		{"arch-repair-p12", "arch"},
		{"arch-repair-p2x", "arch-repair-p2x"},             // not digits after the part letter: as spelled
		{"arch-repair-p", "arch-repair-p"},                 // no digit: no part number, and it does not close with -repair
		{"arch-repair-p1-repair", "arch-repair-p1-repair"}, // a part number is there, what follows the last one is not digits
		{"arch-repair-p1-repair-p", "arch-repair-p1"},
		{"a-repair-p1-repair-p2", "a-repair-p1"},
		{"arch", "arch"},
		{"arch-repaired", "arch-repaired"},
		{"-repair", ""},
		{"arch-REPAIR", "arch-REPAIR"},
		{"arch-repair-p\xd9\xa1", "arch-repair-p\xd9\xa1"}, // an Arabic-Indic digit is no digit
	} {
		if got := WaitStepWord(c.dir); got != c.want {
			t.Errorf("WaitStepWord(%q) = %q, want %q", c.dir, got, c.want)
		}
	}
}

func TestWaitPartWords(t *testing.T) {
	const up = "/r/out/planning-artifacts/s12-x/shards/"
	for _, c := range []struct {
		path, step, shard string
		ok                bool
	}{
		{up + "arch-repair/3.md", "arch", "3", true},
		{up + "arch-repair-p2/cap-1.md", "arch", "cap-1", true},
		{"/r/out/planning-artifacts/s1/deep/er/shards/arch-repair/3.md", "arch", "3", true},
		{up + "arch-repair/.md", "", "", false},
		{up + "arch-repair/3.txt", "", "", false},
		{up + "arch-repair/3.MD", "", "", false},
		{up + "arch/3.md", "", "", false},
		{up + "-repair/3.md", "", "", false},
		{up + "arch-repair-p2x/3.md", "", "", false},
		{"/r/out/planning-artifacts/x12/shards/arch-repair/3.md", "", "", false},
		{"/r/out/planning-artifacts/s/shards/arch-repair/3.md", "", "", false},
		{"/r/out/planning-artifacts/s12/shard/arch-repair/3.md", "", "", false},
		{"/r/out/planning-artifacts/s12/shards/x/arch-repair/3.md", "", "", false},
		{"/r/out/Planning-artifacts/s12/shards/arch-repair/3.md", "", "", false},
		{"/r/out/planning-artifacts/s\xd9\xa1/shards/arch-repair/3.md", "", "", false},
	} {
		step, shard, ok := waitPartWords(c.path)
		if step != c.step || shard != c.shard || ok != c.ok {
			t.Errorf("waitPartWords(%q) = %q, %q, %v; want %q, %q, %v", c.path, step, shard, ok, c.step, c.shard, c.ok)
		}
	}
}

func TestWaitReviewShardKey(t *testing.T) {
	const cr, qa = "x/3-code-review-0123456789ab", "x/3-qa-validation-0123456789ab"
	for _, c := range []struct {
		path, gate, key string
		ok              bool
	}{
		{cr + "/1.md", "code-review", "1", true},
		{cr + "/03.md", "code-review", "03", true},
		{cr + "/cross.md", "code-review", "cross", true},
		{cr + "/cross-02.md", "code-review", "cross-2", true},
		{cr + "-p4/7.md", "code-review", "7", true},
		{qa + "/2.md", "qa", "2", true},
		{qa + "-p12/cross-1.md", "qa", "cross-1", true},
		{cr + "/a.md", "", "", false},
		{cr + "/1.txt", "", "", false},
		{cr + "/cross-.md", "", "", false},
		{cr + "/cross-1a.md", "", "", false},
		{cr + "/1234567890.md", "", "", false}, // ten digits
		{cr + "/123456789.md", "code-review", "123456789", true},
		{cr + "/Cross.md", "", "", false},
		{cr + "/\xd9\xa1.md", "", "", false},
		{"x/3-code-review-0123456789aB/1.md", "code-review", "1", true},
		{"x/3-qa-validation-0123456789AF/1.md", "qa", "1", true},
		{"x/3-code-review-0123456789a\xc3\xa9/1.md", "code-review", "1", true},
		{"x/3-code-review-0123456789ag/1.md", "", "", false},
		{"x/3-code-review-0123456789aG/1.md", "", "", false},
		{"x/3-code-review-0123456789a/1.md", "", "", false}, // eleven
		{"x/3-code-review-0123456789abc/1.md", "", "", false},
		{"x/3-code-review-0123456789ab-px/1.md", "", "", false},
		{"x/3-Code-review-0123456789ab/1.md", "", "", false},
		{"x/3-code_review-0123456789ab/1.md", "", "", false},
		{"1.md", "", "", false},
		{"x/plain/1.md", "", "", false},
		// twelve places that hold a hyphen: what follows the last hyphen is only sha letters
		{"x/3-code-review-abc-defabcde/1.md", "code-review", "1", true},
		// twelve letters, one of them two bytes long, a hyphen after it
		{"x/3-code-review-\xc3\xa9-0123456789/1.md", "code-review", "1", true},
	} {
		gate, key, ok := WaitReviewShardKey(c.path)
		if gate != c.gate || key != c.key || ok != c.ok {
			t.Errorf("WaitReviewShardKey(%q) = %q, %q, %v; want %q, %q, %v", c.path, gate, key, ok, c.gate, c.key, c.ok)
		}
	}
}

func TestWaitReviewKeySame(t *testing.T) {
	for _, c := range []struct {
		typed, key string
		want       bool
	}{
		{"3", "3", true}, {"03", "3", true}, {"003", "03", true}, {"4", "3", false},
		{"cross", "cross", true}, {"cross-1", "cross", false}, {"3", "cross", false},
		{"cross-2", "cross-2", true}, {"cross-02", "cross-2", true}, {"cross-3", "cross-2", false},
		{"cross", "cross-2", false}, {"2", "cross-2", false}, {"", "3", false}, {"3x", "3", false},
		{"0000000003", "3", false}, // ten digits
	} {
		if got := waitReviewKeySame(c.typed, c.key); got != c.want {
			t.Errorf("waitReviewKeySame(%q, %q) = %v, want %v", c.typed, c.key, got, c.want)
		}
	}
}
