package checks

import (
	"errors"
	"io/fs"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// SpawnOptions says which files the spawn rules read. A relative path is taken from where the caller stands.
type SpawnOptions struct {
	Ledger      string // the ledger of dispatches
	Probe       string // the ledger of teammates that ended
	Settings    string // the project's settings; the role files stand in team-roles beside it
	Escalations string // an escalation file; read by the verb only
	Sprint      int64
}

// SpawnRemediation is one violation a later dispatch cleared.
type SpawnRemediation struct {
	Key   string // the violating row's tool use id, or its name when it has none
	Class string // SpawnClassCite, SpawnClassShard or SpawnClassCover
	By    string // the tool use id of the dispatch that cleared it
}

// SpawnRemediated is every violation of a sprint that a later dispatch cleared, in ledger order of the
// dispatches. An error means it could not be told, and no row is given with it. No file of ended teammates is
// no teammate shown to have run, so nothing is cleared. With no Settings no role is declared and no party seat
// is known.
func SpawnRemediated(w base.World, opts SpawnOptions) ([]SpawnRemediation, error) {
	if opts.Probe == "" {
		return nil, errors.New("no ledger of ended teammates was named: no remedy can be shown to have run")
	}
	rows, absent, err := spawnLedger(w, opts.Ledger)
	if err == nil && absent {
		err = checksErrorf("the ledger %s is not there", opts.Ledger)
	}
	if err != nil {
		return nil, err
	}
	if err := spawnCheckRows(rows, opts.Sprint); err != nil {
		return nil, checksErrorf("%s: %v", opts.Ledger, err)
	}
	stopped, _, err := spawnStopped(w, opts.Probe)
	if err != nil {
		return nil, err
	}
	var settings SpawnSettings
	shardable := SpawnShardRoles()
	if opts.Settings != "" {
		if settings, err = spawnSettings(w, opts.Settings); err != nil {
			return nil, err
		}
		seats, err := SpawnPartySeats(w, spawnSeatDir(opts.Settings))
		if err != nil {
			return nil, err
		}
		shardable = append(shardable, seats...)
	}
	var out []SpawnRemediation
	for _, d := range spawnRemedyJoin(rows, opts.Sprint, settings.Declared(), shardable, spawnRan(stopped)).Done {
		out = append(out, SpawnRemediation{Key: d.Key, Class: d.Class, By: rows[d.R].ToolUseID})
	}
	return out, nil
}

// spawnRan is the tool use ids of the teammates that ended.
func spawnRan(stopped []record.SpawnStoppedRow) map[string]bool {
	ran := map[string]bool{}
	for _, s := range stopped {
		if s.ToolUseID != "" {
			ran[s.ToolUseID] = true
		}
	}
	return ran
}

// SpawnPartySeats is the roles whose file in dir declares a party seat, sorted. No such directory is no seat;
// a directory or a role file that cannot be read is an error, and so is a seat whose name holds a blank, a
// backslash, a control character or a byte that is not UTF-8: no dispatch can name it as one role.
func SpawnPartySeats(w base.World, dir string) ([]string, error) {
	names, err := w.FS.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, checksErrorf("the role files in %s cannot be listed: %v", dir, err)
	}
	var seats []string
	for _, n := range names {
		role, md := strings.CutSuffix(n, ".md")
		if !md || strings.HasPrefix(n, ".") {
			continue
		}
		at := dir + "/" + n
		data, there, err := spawnFile(w, at)
		if err != nil {
			return nil, err
		}
		if there && spawnIsSeat(string(data)) {
			if spawnNoRole(role) != "" || !utf8.ValidString(role) {
				return nil, checksErrorf("the role file %q declares a party seat, and its name is no role", at)
			}
			seats = append(seats, role)
		}
	}
	return seats, nil
}

// spawnDir is the directory part of a path as written: nothing is cleaned, so it is the directory the system
// opens the path in.
func spawnDir(p string) string {
	i := strings.LastIndex(p, "/")
	if i < 0 {
		return "."
	}
	if d := strings.TrimRight(p[:i], "/"); d != "" {
		return d
	}
	return "/"
}

// spawnBase is the last name of a path as written.
func spawnBase(p string) string { return p[strings.LastIndex(p, "/")+1:] }

// spawnSeatDir is where the role files stand for a settings file.
func spawnSeatDir(settings string) string { return spawnDir(settings) + "/team-roles" }

// spawnFile reads a plain file. there is false when nothing is at the path, or a directory is; anything else
// that cannot be read to its end is an error.
func spawnFile(w base.World, p string) (data []byte, there bool, err error) {
	st, err := w.FS.Stat(p)
	if errors.Is(err, fs.ErrNotExist) || err == nil && st.IsDir {
		return nil, false, nil
	}
	if err == nil && !st.IsRegular {
		err = errors.New("it is not a plain file")
	}
	if err == nil {
		data, err = w.FS.ReadFile(p)
	}
	if err != nil {
		return nil, false, checksErrorf("%s cannot be read: %v", p, err)
	}
	return data, true, nil
}

// spawnInput is spawnFile for a file a rule judges: a directory in its place is an error, not an absence, and
// so is a NUL byte in it or a byte that is not UTF-8.
func spawnInput(w base.World, p string) (data []byte, there bool, err error) {
	if p == "" {
		return nil, false, errors.New("no file was named")
	}
	data, there, err = spawnFile(w, p)
	if err == nil && !there {
		if _, lerr := w.FS.Lstat(p); lerr == nil {
			err = checksErrorf("%s is no file that can be read", p)
		} else if !errors.Is(lerr, fs.ErrNotExist) {
			err = checksErrorf("%s cannot be looked at: %v", p, lerr)
		}
	}
	if err == nil && strings.IndexByte(string(data), 0) >= 0 {
		return nil, false, checksErrorf("%s holds a NUL byte", p)
	}
	if err == nil && !utf8.Valid(data) {
		return nil, false, checksErrorf("%s is not UTF-8 text", p)
	}
	return data, there, err
}

// spawnRowCount is how many lines of a ledger hold more than JSON's own blanks.
func spawnRowCount(data []byte) int {
	n := 0
	for _, line := range strings.Split(string(data), "\n") {
		if strings.Trim(line, " \t\r") != "" {
			n++
		}
	}
	return n
}

// spawnLedger reads the ledger of dispatches at a path. A line that is not one JSON object is an error: a
// ledger with a line cut short is not a ledger with fewer dispatches.
func spawnLedger(w base.World, p string) (rows []record.SpawnRow, absent bool, err error) {
	data, there, err := spawnInput(w, p)
	if err != nil {
		return nil, false, checksErrorf("the ledger: %v", err)
	}
	rows, _ = record.SpawnParse(data)
	if n := spawnRowCount(data) - len(rows); n > 0 {
		return nil, false, checksErrorf("the ledger %s: %d line(s) are not one JSON object each", p, n)
	}
	return rows, !there, nil
}

// spawnStopped reads the ledger of ended teammates at a path, on the same terms.
func spawnStopped(w base.World, p string) (rows []record.SpawnStoppedRow, absent bool, err error) {
	data, there, err := spawnInput(w, p)
	if err != nil {
		return nil, false, checksErrorf("the ledger of ended teammates: %v", err)
	}
	rows, _, _ = record.SpawnStoppedParse(data)
	if n := spawnRowCount(data) - len(rows); n > 0 {
		return nil, false, checksErrorf("the ledger of ended teammates %s: %d line(s) are not one JSON object each", p, n)
	}
	for _, r := range rows {
		for _, k := range []string{"tool_use_id", "agent_id"} {
			if _, err := spawnJSONText(r.Fields[k]); err != nil {
				return nil, false, checksErrorf("the ledger of ended teammates %s: line %d cannot be judged: %s %v", p, r.Line, k, err)
			}
		}
	}
	return rows, !there, nil
}

// spawnSettings reads a settings file; one that is not there is an error.
func spawnSettings(w base.World, p string) (SpawnSettings, error) {
	data, there, err := spawnInput(w, p)
	if err == nil && !there {
		err = checksErrorf("%s is not there", p)
	}
	var s SpawnSettings
	if err == nil {
		if s, err = SpawnParseSettings(data); err != nil {
			err = checksErrorf("%s %v", p, err)
		}
	}
	if err != nil {
		return SpawnSettings{}, checksErrorf("the settings: %v", err)
	}
	return s, nil
}
