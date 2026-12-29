package update

import (
	"fmt"
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// keyLockWait is how long one process waits for another that is writing the same record.
const keyLockWait = 60 * time.Second

// keyDir is where a pull keeps its records in the git directory of this worktree.
func keyDir(p Proj) (string, error) {
	dir, err := p.GitDir()
	return dir + "/ai-dlc-pull", err
}

// keyRead is a record's text; a record that is not there is empty.
func keyRead(p Proj, name string) (at string, text []byte, err error) {
	dir, err := keyDir(p)
	if err != nil {
		return "", nil, err
	}
	at = dir + "/" + name
	text, err = p.w.FS.ReadFile(at)
	if base.NothingThere(err) {
		return at, nil, nil
	}
	return at, text, err
}

// keyHold makes the records' directory and takes the lock of one of them.
func keyHold(p Proj, name string) (unlock func(), err error) {
	dir, err := keyDir(p)
	if err != nil {
		return nil, err
	}
	if err := p.w.FS.Mkdir(dir, 0o755); err != nil {
		return nil, err
	}
	return p.w.Lock(base.LockSpec{Dir: dir + "/" + name + ".lock", Wait: keyLockWait})
}

// KeyDigest is the digest of an asking row: the row, the commit pulled and path's committed blob. The row is
// given without its line end and hashed as it stands, tabs and runs of blanks included: only KeyRegionAsks
// evens out blanks, and a change here makes every recorded answer stop matching.
func KeyDigest(d *Dist, theirs string, p Proj, path, row string) (string, error) {
	commit, err := d.Commit(theirs)
	if err != nil {
		return "", err
	}
	blob, present, err := p.Head(path)
	if err != nil {
		return "", err
	}
	if !present {
		blob = "-"
	}
	return keyRowDigest(row, commit, blob), nil
}

// KeyRegionAsks is the asking rows of a report's region, given as text.
func KeyRegionAsks(d *Dist, theirs string, p Proj, region []byte) ([]KeyAsk, error) {
	asks, err := keyRows(region)
	if err != nil {
		return nil, err
	}
	for i := range asks {
		if asks[i].Digest, err = KeyDigest(d, theirs, p, asks[i].Path, asks[i].Row); err != nil {
			return nil, err
		}
	}
	return asks, nil
}

const keyLedger = "asks.tsv"

// KeyLedgerRead is every row of the pull's ledger of asks; no ledger is no rows. A row an engine before 0.1361.0 wrote does
// not say which release it was asked for, and has an empty Theirs.
func KeyLedgerRead(p Proj) ([]KeyLedgerRow, error) {
	at, text, err := keyRead(p, keyLedger)
	if err != nil {
		return nil, err
	}
	rows, err := keyFields(at, text, 4, 5)
	if err != nil {
		return nil, err
	}
	var out []KeyLedgerRow
	for i, f := range rows {
		if !keyIsDigest(f[2]) {
			return nil, fmt.Errorf("line %d of %s holds no digest", i+1, base.ShownName(at))
		}
		out = append(out, KeyLedgerRow{Family: f[0], Path: f[1], Digest: f[2], State: f[3], Theirs: strings.Join(f[4:], "")})
	}
	return out, nil
}

// KeyLedgerAdd adds a row unless one with its digest is there.
func KeyLedgerAdd(p Proj, row KeyLedgerRow) (added bool, err error) {
	line, err := keyLine(row.Family, row.Path, row.Digest, row.State, row.Theirs)
	if err != nil {
		return false, err
	}
	if !keyIsDigest(row.Digest) {
		return false, fmt.Errorf("%q is no digest", row.Digest)
	}
	unlock, err := keyHold(p, "asks")
	if err != nil {
		return false, err
	}
	defer unlock()
	have, err := KeyLedgerRead(p)
	if err != nil {
		return false, err
	}
	for _, h := range have {
		if h.Digest == row.Digest {
			return false, nil
		}
	}
	dir, err := keyDir(p)
	if err != nil {
		return false, err
	}
	err = p.w.FS.Append(dir+"/"+keyLedger, []byte(line), 0o644)
	return err == nil, err
}

// projFile is the project's name for a file given by a path of any kind: the file itself, not what it links to.
func projFile(p Proj, path string) (rel string, err error) {
	at, err := base.PhysicalFile(p.w.FS, p.root, path)
	if err != nil {
		return "", err
	}
	rel, ok := strings.CutPrefix(at, p.root+"/")
	if !ok {
		return "", fmt.Errorf("%s is not in the project", base.ShownName(path))
	}
	return rel, projGuard(rel)
}

// KeyConflictAsk records that a merge of override left a conflict, with the blob of the text that holds both sides, and returns
// the row's digest. Theirs is the full id of the commit pulled.
func KeyConflictAsk(p Proj, override, theirs string) (digest string, err error) {
	if !distIsID(theirs) {
		return "", fmt.Errorf("%s is not the full id of a commit", base.ShownName(theirs))
	}
	rel, err := projFile(p, override)
	if err != nil {
		return "", err
	}
	body, present, err := p.Read(rel)
	if err != nil {
		return "", err
	}
	if !present {
		return "", fmt.Errorf("%s is not there", base.ShownName(rel))
	}
	if strings.IndexByte(string(body), 0) >= 0 {
		return "", fmt.Errorf("%s is not text", base.ShownName(rel))
	}
	text, ok := keyConflictText(rel, body)
	if !ok {
		return "", errKeyNoMarks
	}
	digest = keyHash(text)
	both, err := ovrStore(p, body)
	if err != nil {
		return "", err
	}
	_, err = KeyLedgerAdd(p, KeyLedgerRow{Family: keyConflictHunk, Path: rel, Digest: digest, State: both, Theirs: theirs})
	return digest, err
}
