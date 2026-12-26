package state

import (
	"bytes"
	"strings"

	"ai-dlc/internal/record"
)

// Landing on the merged trunk while hooks go on writing their files.

// retroHookOwned is every path a hook writes, from the root: the entries of the state declaration whose
// producer is a hook.
func retroHookOwned(s record.StatefileSchema) map[string]bool {
	out := map[string]bool{}
	for _, e := range s.Entries {
		if e.Inside && strings.HasPrefix(e.Producer, "core/hooks/") {
			out[e.Path] = true
		}
	}
	return out
}

// retroInTheWay is the dirty paths a checkout of the trunk would have to replace, in order.
func retroInTheWay(dirty []string, moving map[string]bool) []string {
	var out []string
	for _, p := range dirty {
		if moving[p] {
			out = append(out, p)
		}
	}
	return out
}

// retroMayAside says whether a hook-written file may be set aside and put back without a loss: the trunk holds
// what HEAD holds, or what HEAD holds opens the working copy, so that the rest can go behind the trunk's text.
func retroMayAside(sameOnTrunk bool, head, working []byte) bool {
	return sameOnTrunk || bytes.HasPrefix(working, head)
}

// retroBack is what a file that was set aside and reset becomes. saved is the working copy as it was; head what HEAD held
// then; trunk what the commit checked out now holds, nil for no such file; now what is on disk, nil for
// nothing. With write false the file stays as it is. note is why a copy was not put back.
func retroBack(saved, head, trunk, now []byte) (text []byte, write bool, how, note string) {
	var grown []byte
	if now != nil && (trunk == nil || !bytes.Equal(now, trunk)) {
		// A hook wrote after the file was reset. What it added is kept; a file it wrote whole is kept as it is.
		if trunk == nil || !bytes.HasPrefix(now, trunk) {
			return nil, false, "kept-current", "a hook rewrote it while it was set aside; that version stays"
		}
		grown = now[len(trunk):]
	}
	switch {
	case trunk != nil && bytes.Equal(trunk, head):
		text, how = saved, "verbatim"
	case trunk != nil && bytes.HasPrefix(saved, head):
		text, how = append(append([]byte(nil), trunk...), saved[len(head):]...), "appended"
	default:
		return nil, false, "not-restored", "main changed it and HEAD's copy is not a prefix of the working copy; main's version stays"
	}
	if len(grown) > 0 {
		how += "+hook-writes"
	}
	return append(append([]byte(nil), text...), grown...), true, how, ""
}
