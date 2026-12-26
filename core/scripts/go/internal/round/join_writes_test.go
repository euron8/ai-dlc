package round

import (
	"reflect"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func TestJoinWritesOf(t *testing.T) {
	row := func(agent, path, ts string) joinWritesRow { return joinWritesRow{Agent: agent, Path: path, TS: ts} }
	rows := []joinWritesRow{
		row(`"a1"`, `"out/b.md"`, `"2026-01-02T03:04:05Z"`),
		row(`"a1"`, `"out/a.md"`, `"2026-01-02T03:04:06Z"`),
		row(`"a1"`, `"out/a.md"`, `"2026-01-02T03:04:07Z"`), // a second write of one file
		row(`"a2"`, `"out/c.md"`, `"2026-01-02T03:04:05Z"`), // another agent
		row(`"a1x"`, `"out/d.md"`, `"2026-01-02T03:04:05Z"`),
		row(`""`, `"out/e.md"`, `"2026-01-02T03:04:05Z"`), // the lead
		row(``, `"out/f.md"`, `"2026-01-02T03:04:05Z"`),   // no agent key
		row(`"a1"`, `7`, `"2026-01-02T03:04:05Z"`),        // a path that is no text
		row(`"a1"`, ``, `"2026-01-02T03:04:05Z"`),         // no path key
		row(`"a1"`, `"out/\u00e9.md"`, `"2026-01-02T03:04:05Z"`),
	}
	cases := []struct {
		name, id, since string
		want            []string
	}{
		{"every row of the agent, once, in byte order", "a1", "", []string{"out/a.md", "out/b.md", "out/é.md"}},
		{"at the start is kept", "a1", "2026-01-02T03:04:06Z", []string{"out/a.md"}},
		{"after every row", "a1", "2026-01-02T03:04:08Z", nil},
		{"the other agent", "a2", "", []string{"out/c.md"}},
		{"an id no row carries", "a", "", nil},
	}
	for _, c := range cases {
		if got := joinWritesOf(rows, c.id, c.since); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
	// A row whose time is no text: dropped under --since when it is absent, null or a number.
	for ts, keep := range map[string]bool{``: false, `null`: false, `12`: false, `true`: false, `[1]`: true, `{"a":1}`: true} {
		got := joinWritesOf([]joinWritesRow{row(`"a1"`, `"p"`, ts)}, "a1", "2026-01-02T03:04:05Z")
		if (len(got) == 1) != keep {
			t.Errorf("time %q under --since: kept %v, want %v", ts, len(got) == 1, keep)
		}
		if got := joinWritesOf([]joinWritesRow{row(`"a1"`, `"p"`, ts)}, "a1", ""); len(got) != 1 {
			t.Errorf("time %q with no --since: the row is listed", ts)
		}
	}
}

func TestJoinWritesArgsAndID(t *testing.T) {
	for _, c := range []struct {
		args      []string
		id, since string
		ok        bool
	}{
		{[]string{"a1"}, "a1", "", true},
		{[]string{"a1", "--since", "S"}, "a1", "S", true},
		{[]string{"--since", "S", "a1"}, "a1", "S", true},
		{nil, "", "", false},
		{[]string{"--since", "S"}, "", "S", false},
		{[]string{"a1", "--since"}, "", "", false},
		{[]string{"a1", "--since", ""}, "", "", false},
		{[]string{"a1", "a2"}, "", "", false},
		{[]string{"a1", "--since", "S", "--since", "T"}, "", "", false},
	} {
		id, since, ok := joinWritesArgs(c.args)
		if ok != c.ok || (ok && (id != c.id || since != c.since)) {
			t.Errorf("%q: got %q %q %v", c.args, id, since, ok)
		}
	}
	for id, ok := range map[string]bool{"a1": true, "A_b-9": true, "": false, "a b": false, "a/b": false, "aé": false, "--since": true, "a.b": false} {
		if joinWritesID(id) != ok {
			t.Errorf("id %q: got %v", id, !ok)
		}
	}
}

func TestJoinWritesVerb(t *testing.T) {
	basetest.Beside(t)
	const not = joinWritesNotCovered + "\n"
	const noRow = "no write row for agent a1: it made no write these rows cover, or this is not the id its Agent result returned\n"
	write := func(t *testing.T, w base.World, agent, path, ts string) {
		t.Helper()
		if err := record.ArtifactWriteAppend(w, record.ArtifactWrite{TS: ts, Path: path, AgentID: agent, Tool: "Write"}); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("no ledger: no row for the id", func(t *testing.T) {
		w, c := basetest.World(t)
		res := JoinWrites(w, []string{"a1"})
		if res.Exit != 0 || c.Stdout() != noRow+not || res.Values["paths"] != "0" {
			t.Errorf("exit %d, values %v, out %q", res.Exit, res.Values, c.Stdout())
		}
	})
	t.Run("rows of two agents, and --since", func(t *testing.T) {
		w, c := basetest.World(t)
		write(t, w, "a1", "out/b.md", "2026-01-02T03:04:05Z")
		write(t, w, "a2", "out/c.md", "2026-01-02T03:04:05Z")
		write(t, w, "a1", "out/a.md", "2026-01-02T03:04:09Z")
		res := JoinWrites(w, []string{"a1"})
		if res.Exit != 0 || c.Stdout() != "out/a.md\nout/b.md\n"+not || res.Values["paths"] != "2" {
			t.Errorf("exit %d, values %v, out %q", res.Exit, res.Values, c.Stdout())
		}
		w, c = basetest.World(t)
		write(t, w, "a1", "out/b.md", "2026-01-02T03:04:05Z")
		write(t, w, "a1", "out/a.md", "2026-01-02T03:04:09Z")
		res = JoinWrites(w, []string{"a1", "--since", "2026-01-02T03:04:06Z"})
		if res.Exit != 0 || c.Stdout() != "out/a.md\n"+not {
			t.Errorf("--since: exit %d, out %q", res.Exit, c.Stdout())
		}
	})
	t.Run("an id no row carries is said, a known id with nothing since is not", func(t *testing.T) {
		for _, c := range []struct {
			label, agent, want string
			args               []string
		}{
			{"another agent's rows only", "a2", noRow + not, []string{"a1"}},
			{"a longer id", "a1-0f", noRow + not, []string{"a1"}},
			{"another id, with --since", "a2", noRow + not, []string{"a1", "--since", "2026-01-02T03:04:06Z"}},
			{"its row is before --since", "a1", not, []string{"a1", "--since", "2026-01-02T03:04:06Z"}},
		} {
			w, out := basetest.World(t)
			write(t, w, c.agent, "out/b.md", "2026-01-02T03:04:05Z")
			res := JoinWrites(w, c.args)
			if res.Exit != 0 || out.Stdout() != c.want || res.Values["paths"] != "0" {
				t.Errorf("%s: exit %d, values %v, out %q", c.label, res.Exit, res.Values, out.Stdout())
			}
		}
	})
	t.Run("a row of another kind is no write row", func(t *testing.T) {
		w, c := basetest.World(t)
		joinPartTestPut(t, w, record.ArtifactLedgerPath(w), `{"kind":"content-seal","agent_id":"a1","path":"out/b.md","ts":"2026-01-02T03:04:05Z"}`+"\n")
		if res := JoinWrites(w, []string{"a1"}); res.Exit != 0 || c.Stdout() != noRow+not || res.Values["paths"] != "0" {
			t.Errorf("exit %d, values %v, out %q", res.Exit, res.Values, c.Stdout())
		}
	})
	t.Run("a line that is no JSON object: could not run, nothing listed", func(t *testing.T) {
		w, c := basetest.World(t)
		write(t, w, "a1", "out/b.md", "2026-01-02T03:04:05Z")
		if err := w.FS.Append(record.ArtifactLedgerPath(w), []byte("not json\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		res := JoinWrites(w, []string{"a1"})
		if res.Exit != 2 || c.Stdout() != "" || c.Stderr() == "" {
			t.Errorf("exit %d, out %q, err %q", res.Exit, c.Stdout(), c.Stderr())
		}
	})
	t.Run("a ledger that is a directory: could not run", func(t *testing.T) {
		w, c := basetest.World(t)
		if err := w.FS.Mkdir(record.ArtifactLedgerPath(w), 0o755); err != nil {
			t.Fatal(err)
		}
		res := JoinWrites(w, []string{"a1"})
		if res.Exit != 2 || c.Stdout() != "" {
			t.Errorf("exit %d, out %q", res.Exit, c.Stdout())
		}
	})
	t.Run("a bad id, a bad stamp, no id", func(t *testing.T) {
		for _, args := range [][]string{{"a b"}, {"a1", "--since", "yesterday"}, {}, {"a1", "extra"}} {
			w, c := basetest.World(t)
			write(t, w, "a1", "out/b.md", "2026-01-02T03:04:05Z")
			res := JoinWrites(w, args)
			if res.Exit != 2 || c.Stdout() != "" || c.Stderr() == "" {
				t.Errorf("%q: exit %d, out %q, err %q", args, res.Exit, c.Stdout(), c.Stderr())
			}
		}
	})
	t.Run("from a subdirectory and in the installed layout: one answer", func(t *testing.T) {
		for _, opt := range []basetest.Option{basetest.In("sub/dir"), basetest.Installed()} {
			w, c := basetest.World(t, opt)
			write(t, w, "a1", "out/b.md", "2026-01-02T03:04:05Z")
			res := JoinWrites(w, []string{"a1"})
			if res.Exit != 0 || c.Stdout() != "out/b.md\n"+not {
				t.Errorf("exit %d, out %q", res.Exit, c.Stdout())
			}
		}
	})
}
