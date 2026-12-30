package record

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strconv"

	"ai-dlc/internal/base"
)

// DecFileVerb files a decision that waits for the operator's veto.
const DecFileVerb = "decision file"

const decFileUsage = "S<N> --question '<decision, options weighed, reason>' [--redo] [--act '<command>' --performer lead|operator | --reversible '<undo command>'] [--ships '<literal>']"

func init() {
	base.Register(base.Verb{Name: DecFileVerb, Run: DecFile, Usage: decFileUsage})
}

// decFileWait is the file whose text ends the beat that waits for a decision's time, as a command names it.
func decFileWait(id string) string { return OutputName + "/.dp/" + id + ".closed" }

// DecFile files the entry of a decision the lead puts to the operator with a recommendation. The id is the sprint's next
// free one over both escalation files, the step is the snapshot's and the time is the World's clock. It prints the id, the
// heading of the block to end the turn on and, for the timed route, the command of the beat that waits.
//
// There is no lock, as with every write of the escalation file: the file is read again directly before the write, and
// the id and the entry are made anew when it changed. An edit between that read and the rename is lost.
func DecFile(w base.World, args []string) base.Result {
	f, bad := decFileParse(args)
	if bad != "" {
		return decUsage(w, DecFileVerb, bad)
	}
	refuse := func(why string) base.Result {
		return base.Refuse(w, "%s: %s; nothing was filed", DecFileVerb, base.ShownName(why))
	}
	step := ""
	snap, err := decHistOptional(w, SnapshotPath(w))
	if err != nil {
		return refuse(err.Error())
	}
	if snap != nil {
		inC, inUTF8 := AgentStepNames(SnapshotParse(snap))
		if inC == inUTF8 {
			step = inC
		}
	}
	if step == "" {
		return refuse("the snapshot " + SnapshotPath(w) + " names no one " + snapshotPosKey + ", and the entry has to say at which step it was filed")
	}
	if owed := decFileOwes(f, step); owed != "" {
		fmt.Fprintf(w.Stdout, "TIMED-INCOMPLETE %s; nothing was filed\n", base.ShownName(owed))
		return base.Result{Exit: 1, Values: map[string]string{"outcome": DecRefused, "id": ""}}
	}
	files := DecPendingPaths(w)
	pending, archive := files[0], files[1]
	for attempt := 0; attempt < 3; attempt++ {
		was, there, err := decFileRead(w, pending)
		if err != nil {
			return refuse(err.Error())
		}
		old, _, err := decFileRead(w, archive)
		if err != nil {
			return refuse(err.Error())
		}
		n, ok := decFileNext(f.Sprint, was, old)
		if !ok {
			return refuse("a decision of sprint " + f.Sprint + " has a number too large to count on from")
		}
		id := "DP-" + f.Sprint + "-" + strconv.Itoa(n)
		now := w.Now()
		out := decFileAdd(was, decFileEntry(f, id, step, now))
		// The readers of the file have the last word: what they would not take as this open decision is not written.
		if e, hits := decOne(DecEntriesParse(pending, out), id); hits != 1 || !DecEntryOpen(e) || e.OpenID != id {
			return refuse("the entry of " + id + " would not read as an open decision")
		}
		again, still, err := decFileRead(w, pending)
		if err != nil {
			return refuse(err.Error())
		}
		if still != there || !bytes.Equal(again, was) {
			continue
		}
		if err := decFilePut(w, pending, out, there); err != nil {
			return refuse(pending + " could not be written: " + err.Error())
		}
		return decFiled(w, f, id, step, pending, decFileHeading(f, id, now))
	}
	return refuse(pending + ": " + ErrDecCrossed.Error())
}

func decFiled(w base.World, f decFiling, id, step, pending, heading string) base.Result {
	fmt.Fprintf(w.Stdout, "FILED %s at %s in %s\nHEADING %s\n", id, base.ShownName(step), base.ShownName(pending), heading)
	values := map[string]string{"outcome": "filed", "id": id, "step": step, "heading": heading, "beat": ""}
	if !f.Redo {
		values["beat"] = fmt.Sprintf("AI_DLC_WAIT_BEAT_SECS=%d scripts/ai-dlc/go/ai-dlc round wait %s", int(decFileAhead.Seconds()), decFileWait(id))
		fmt.Fprintf(w.Stdout, "BEAT %s\n", values["beat"])
	}
	return base.Result{Values: values}
}

// decFileRead reads an escalation file. One that is not there has no text; a name that is there and is no plain file that
// can be read is an error.
func decFileRead(w base.World, path string) (text []byte, there bool, err error) {
	if _, err := w.FS.Lstat(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("%s could not be read", path)
	}
	st, err := w.FS.Stat(path)
	if err == nil && st.IsRegular {
		if text, err = w.FS.ReadFile(path); err == nil {
			return text, true, nil
		}
	}
	return nil, false, fmt.Errorf("%s is there and cannot be read as a plain file", path)
}

// decFilePut writes the file at the path it really is, so a linked file stays a link.
func decFilePut(w base.World, path string, text []byte, there bool) error {
	if !there {
		if err := w.FS.Mkdir(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		return w.FS.WriteFile(path, text, 0o644)
	}
	mode := uint32(0o644)
	if st, err := w.FS.Stat(path); err == nil && st.Mode&0o777 != 0 {
		mode = st.Mode & 0o777
	}
	target, err := base.PhysicalPath(w.FS, w.Cwd, path)
	if err != nil {
		return err
	}
	return w.FS.WriteFile(target, text, mode)
}
