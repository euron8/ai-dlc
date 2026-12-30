package update

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// The one table of families, each with what finds it. An earlier engine's ledger names them so.
func TestKeyFamilies(t *testing.T) {
	want := []KeyFamily{
		{"conflict-hunk", "readopt-merge", "CONFLICT"},
		{"classify-conflict", "classify-block", "bucket: conflict"},
		{"blend", "classify-block", "confirmation_kind: blend"},
		{"delete-consumer-modified", "bucket", `^(UPSTREAM-DELETED|ORPHANED-RELOCATED)[+]consumer-modified`},
		{"orphaned-unknown", "bucket", "^ORPHANED-UNKNOWN"},
	}
	got := KeyFamilies()
	if !slices.Equal(got, want) {
		t.Fatalf("%q, want %q", got, want)
	}
	got[0].Name = "changed"
	if KeyFamilies()[0].Name == "changed" {
		t.Error("a caller can change the table")
	}
}

// keyBuild makes the one commit of a project with one commit, in root.
func keyBuild(t testing.TB, root string, add, commit func()) {
	put(t, root, "core/gone.md", "committed here")
	put(t, root, "core/a b.md", "a name with a blank")
	put(t, root, "o.md", "one\ntwo\n")
	add()
	commit()
}

// keyCommitted is that project, made once.
var keyCommitted = basetest.Prepare(func(m *basetest.Making) error {
	root := m.World.Root
	keyBuild(preparing{}, root, func() { gitMade(m.World, root, "add", "-A") }, func() { gitMade(dated(m.World), root, "commit", "-qm", "one") })
	return nil
}, basetest.Installed())

// keyOver opens the project of w and a reader of it as a release, and gives its commit.
func keyOver(t *testing.T, w base.World) (base.World, Proj, *Dist, string) {
	t.Helper()
	p, err := ProjOpen(w, w.Root)
	must(t, err)
	return w, p, DistOpen(w, p.Root()), git(t, w, p.Root(), "rev-parse", "HEAD")
}

// A project with one commit: a copy of the prepared one.
func keyWorld(t *testing.T) (base.World, Proj, *Dist, string) {
	t.Helper()
	w, _, _ := keyCommitted.Copy(t)
	return keyOver(t, w)
}

// The shell's side is pull-key.sh's pk_region_asks <region file> ask-families.tsv <project> <release> <project>, and
// for the digest the row and pk_ask_ctx <project> <release> <project> <path>, through pk_sha256.
func TestKeyRegionAsksAgainstTheShell(t *testing.T) {
	both(t, 4, func(t *testing.T, calls *basetest.KeptCalls) {
		_, p, d, theirs := keyWorld(t)
		region := strings.Join([]string{
			"**Per-file buckets (STATUS  path):**",
			"UPSTREAM-DELETED+consumer-modified->CLASSIFY  core/gone.md",
			"UPSTREAM-DELETED+consumer-modified->CLASSIFY   core/gone.md",
			"ORPHANED-RELOCATED+consumer-modified->CLASSIFY -> now at x/y.md  core/none.md",
			"ORPHANED-UNKNOWN->CLASSIFY -> now at é.md  core/é.md",
			"ORPHANED-UNKNOWN core/one-blank.md",
			"UPSTREAM-DELETED  core/not-modified.md", " ORPHANED-UNKNOWN  core/indented.md", "xORPHANED-UNKNOWN  core/x.md",
			"orphaned-unknown  core/small.md", "ORPHANED-RELOCATED  core/not.md", "",
		}, "\n") + "\n"
		out := calls.Answer(region)
		asks, err := KeyRegionAsks(d, "HEAD", p, []byte(region))
		var got strings.Builder
		for _, a := range asks {
			got.WriteString(strings.Join([]string{a.Family, a.Path, a.Digest, a.Row}, "\t") + "\n")
		}
		if err != nil || out.Exit != 0 || got.String() != out.Out || len(asks) != 4 {
			t.Errorf("%v; %d asks:\n%s\nthe shell (exit %d):\n%s", err, len(asks), got.String(), out.Exit, out.Out)
		}
		row := "classify\tcore/gone.md\tid 1\tblend"
		out = calls.Answer(row)
		if got, err := KeyDigest(d, theirs, p, "core/gone.md", row); err != nil || out.Exit != 0 || got != strings.TrimSpace(out.Out) {
			t.Errorf("the digest of a row with tabs: %s %v, the shell says %s", got, err, out.Out)
		}
	})
}

func TestKeyRegionAsksRefuses(t *testing.T) {
	basetest.Beside(t)
	// The project is this test's own: the last case moves one of its objects.
	w, _ := basetest.WorldToChange(t, basetest.OtherChange("a refusal is tried by moving one loose object of the project, and a prepared copy holds its objects packed"), basetest.Installed())
	keyBuild(t, w.Root, func() { git(t, w, w.Root, "add", "-A") }, func() { git(t, dated(w), w.Root, "commit", "-qm", "one") })
	_, p, d, _ := keyOver(t, w)
	asks, err := KeyRegionAsks(d, "HEAD", p, []byte("ORPHANED-UNKNOWN->CLASSIFY  core/a b.md\n"))
	if err != nil || len(asks) != 1 || asks[0].Path != "core/a b.md" {
		t.Fatalf("a path with a blank: %+v, %v", asks, err)
	}
	if blob := git(t, w, p.Root(), "rev-parse", "HEAD:core/a b.md"); asks[0].Digest != keyRowDigest(asks[0].Row, git(t, w, p.Root(), "rev-parse", "HEAD"), blob) {
		t.Error("the digest of a path with a blank is not made of that path's blob")
	}
	if _, err := KeyRegionAsks(d, "nope", p, []byte("ORPHANED-UNKNOWN  core/x\n")); err == nil {
		t.Error("a release that does not resolve was hashed")
	}
	if asks, err := KeyRegionAsks(d, "nope", p, []byte("nothing asks\n")); err != nil || asks != nil {
		t.Errorf("a region with no ask: %v %v", asks, err)
	}
	for _, bad := range []string{"ORPHANED-UNKNOWN", "ORPHANED-UNKNOWN  ", "ORPHANED-UNKNOWN  ../x", "ORPHANED-UNKNOWN  /x"} {
		if asks, err := KeyRegionAsks(d, "HEAD", p, []byte(bad+"\n")); err == nil {
			t.Errorf("%q asked for %+v", bad, asks)
		}
	}
	aside(t, object(p.Root(), git(t, w, p.Root(), "rev-parse", "HEAD:core/gone.md")), func() {
		if _, err := KeyDigest(d, "HEAD", p, "core/gone.md", "row"); err == nil {
			t.Error("a committed file that cannot be read was hashed as none")
		}
	})
}

// The shell's side is pull-key.sh's pk_conflict_ledger <project> <file> <release>: what it printed, and the ledger it left.
func TestKeyConflictAskAgainstTheShell(t *testing.T) {
	both(t, 30, func(t *testing.T, calls *basetest.KeptCalls) {
		_, p, _, theirs := keyWorld(t)
		calls.Token("{ROOT}", p.Root())
		ledger := filepath.Join(p.Root(), ".git/ai-dlc-pull/asks.tsv")
		must(t, os.Symlink("o", filepath.Join(p.Root(), "ln")))
		for _, c := range [][2]string{
			{"one", "a\n<<<<<<< ours\nx\n=======\ny\n>>>>>>> theirs\nz\n"}, {"two, no end", "<<<<<<< o\nx\n>>>>>>> t\nmid\n<<<<<<< o\ny"},
			{"a carriage return", "<<<<<<< o\r\nx\r\n>>>>>>> t\r\n"}, {"a mark that is none", "<<<<<<<\n <<<<<<< x\n"}, {"none", "plain\n"},
		} {
			name, body := c[0], c[1]
			for _, at := range []string{"o/v é.md", p.Root() + "/o/v é.md", "ln/v é.md"} {
				put(t, p.Root(), "o/v é.md", body)
				must(t, os.RemoveAll(ledger))
				out := calls.Answer(at, body)
				printed, want, _ := strings.Cut(out.Out, "asks.tsv:\n")
				digest, err := KeyConflictAsk(p, at, theirs)
				got, _ := os.ReadFile(ledger)
				// The shell's row holds a word there; this one the marked text, by its blob.
				want = strings.Replace(want, "\tmarkers\t", "\t"+git(t, p.w, p.Root(), "hash-object", "--no-filters", "o/v é.md")+"\t", 1)
				if (err == nil) != (out.Exit == 0) || digest != strings.TrimSpace(printed) || string(got) != want {
					t.Errorf("%s at %s: %q %v\n%s\nthe shell (exit %d): %s\n%s", name, at, digest, err, got, out.Exit, printed, want)
				}
				if (err == nil) != (len(got) > 0) {
					t.Errorf("%s: %v, and the ledger holds %q", name, err, got)
				}
			}
		}
		put(t, p.Root(), "o/v é.md", "<<<<<<< o\nx\x00\n>>>>>>> t\n")
		for _, bad := range []string{"o/v é.md", "nope", "/etc/hosts", "o", "../x"} {
			if _, err := KeyConflictAsk(p, bad, theirs); err == nil {
				t.Errorf("%s was recorded", bad)
			}
		}
		put(t, p.Root(), "o/v é.md", "<<<<<<< o\nx\n>>>>>>> t\n")
		if _, err := KeyConflictAsk(p, "o/v é.md", theirs[:12]); err == nil {
			t.Error("a short commit was recorded")
		}
	})
}

func TestKeyLedger(t *testing.T) {
	basetest.Beside(t)
	_, p, _, theirs := keyWorld(t)
	ledger := filepath.Join(p.Root(), ".git/ai-dlc-pull/asks.tsv")
	if rows, err := KeyLedgerRead(p); err != nil || rows != nil {
		t.Errorf("no ledger: %v %v", rows, err)
	}
	row := func(c string) KeyLedgerRow {
		return KeyLedgerRow{"blend", "a b.md", strings.Repeat(c, 64), "-", theirs}
	}
	// Many at once, each digest given twice: none is lost and none is written twice.
	var wait sync.WaitGroup
	for _, c := range strings.Split("0123abcd0123abcd", "") {
		wait.Add(1)
		go func() {
			defer wait.Done()
			q := p
			q.w.Lock = base.OSLock(os.Getpid(), base.OSAlive)
			if _, err := KeyLedgerAdd(q, row(c)); err != nil {
				t.Errorf("%s: %v", c, err)
			}
		}()
	}
	wait.Wait()
	rows, err := KeyLedgerRead(p)
	seen := map[KeyLedgerRow]bool{}
	for _, r := range rows {
		seen[r] = true
	}
	if err != nil || len(rows) != 8 || len(seen) != 8 {
		t.Errorf("%d rows, %d different, %v; want 8", len(rows), len(seen), err)
	}
	if added, err := KeyLedgerAdd(p, KeyLedgerRow{"other", "x", strings.Repeat("a", 64), "s", theirs}); err != nil || added {
		t.Errorf("a digest that is there was added: %v %v", added, err)
	}
	for _, bad := range []KeyLedgerRow{{"", "x", strings.Repeat("b", 64), "s", "t"}, {"f", "x\ty", strings.Repeat("b", 64), "s", "t"}, {"f", "x\ny", strings.Repeat("b", 64), "s", "t"}, {"f", "x", "short", "s", "t"}} {
		if _, err := KeyLedgerAdd(p, bad); err == nil {
			t.Errorf("added %+v", bad)
		}
	}
	good, _ := os.ReadFile(ledger)
	for name, text := range map[string]string{"half a line": string(good) + "blend\tx", "a whole row with no end": string(good) + "a\tb\t" + strings.Repeat("a", 64) + "\td\te", "six fields": string(good) + "a\tb\t" + strings.Repeat("a", 64) + "\td\te\tf\n", "four fields": string(good) + "a\tb\tc\td\n", "a blank line": string(good) + "\n",
		"no digest": string(good) + "a\tb\tc\td\te\n", "an empty field": string(good) + "a\t\t" + strings.Repeat("a", 64) + "\td\te\n"} {
		must(t, os.WriteFile(ledger, []byte(text), 0o644))
		if rows, err := KeyLedgerRead(p); err == nil {
			t.Errorf("%s: read as %d rows", name, len(rows))
		}
		if _, err := KeyLedgerAdd(p, row("a")); err == nil {
			t.Errorf("%s: added to", name)
		}
	}
	must(t, os.Remove(ledger))
	must(t, os.Mkdir(ledger, 0o755))
	if _, err := KeyLedgerRead(p); err == nil {
		t.Error("a directory was read as an empty ledger")
	}
}

// An engine before 0.1361.0 wrote asks with no release in them, and the shell of today keeps such a row.
func TestKeyLedgerRowOfAnOlderEngine(t *testing.T) {
	basetest.Beside(t)
	_, p := openProj(t)
	old, digest := "blend\ta/b\t"+strings.Repeat("a", 64)+"\tasked\n", strings.Repeat("b", 64)
	put(t, p.Root(), ".git/ai-dlc-pull/asks.tsv", old)
	if added, err := KeyLedgerAdd(p, KeyLedgerRow{Family: "blend", Path: "c", Digest: digest, State: "asked", Theirs: "d"}); err != nil || !added {
		t.Fatalf("a row beside it: %v %v", added, err)
	}
	rows, err := KeyLedgerRead(p)
	if err != nil || len(rows) != 2 || rows[0].Theirs != "" || rows[0].State != "asked" || rows[1].Theirs != "d" {
		t.Errorf("%+v %v", rows, err)
	}
	if text, _, err := p.Read(".git/ai-dlc-pull/asks.tsv"); err != nil || string(text) != old+"blend\tc\t"+digest+"\tasked\td\n" {
		t.Errorf("%q %v", text, err)
	}
}
