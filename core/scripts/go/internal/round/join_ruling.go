package round

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// joinRulingHistory reads one operator history. A file that is not there holds nothing.
func joinRulingHistory(w base.World, path string) ([]byte, error) {
	st, err := w.FS.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s cannot be read: %w", path, err)
	}
	if !st.IsRegular {
		return nil, fmt.Errorf("%s cannot be read: not a plain file", path)
	}
	b, err := w.FS.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%s cannot be read: %w", path, err)
	}
	return b, nil
}

// joinRulingCheck resolves each cite: a time in the operator requests history, a hash in the operator answers
// history, a DP id with the timed-decision check, which must release this very entry. A history is read as its
// entries, so a line inside a message's body resolves no cite. dir is the absolute
// directory the parts lie in, with no "." or ".." name in it (unused for a record); sprint is the round's, ""
// when none was named. refusals carry no leading `REFUSED: `; notes are whole lines. fault says what could not
// be read or run: then the cites after it are not judged.
func joinRulingCheck(w base.World, cites []joinRulingCite, dir, sprint string) (refusals, notes []string, fault string) {
	read := map[string][]byte{}
	history := func(path string) error {
		if _, ok := read[path]; ok {
			return nil
		}
		b, err := joinRulingHistory(w, path)
		if err == nil {
			read[path] = b
		}
		return err
	}
	requests, answers := record.HistoryRequestsPath(w), record.HistoryAnswersPath(w)
	both := func() error {
		if err := history(requests); err != nil {
			return err
		}
		return history(answers)
	}
	parsed := map[joinRulingForm]record.DecHistList{}
	entries := func(form joinRulingForm) (record.DecHistList, error) {
		if h, ok := parsed[form]; ok {
			return h, nil
		}
		if err := both(); err != nil {
			return record.DecHistList{}, err
		}
		if form == joinRulingRequest {
			parsed[form] = record.DecHistParse(read[requests], read[answers], false)
		} else {
			parsed[form] = record.DecHistParse(read[answers], read[requests], true)
		}
		return parsed[form], nil
	}
	for _, c := range cites {
		head := c.File + ": the " + c.Entry + " entry"
		form, cite := joinRulingRead(c.Cite)
		if c.Entry == "" {
			form = joinRulingNone // an entry with no name carries no cite
		}
		c.Cite = cite
		switch form {
		case joinRulingNone:
			refusals = append(refusals, head+" is dispositioned operator-ruling and carries no '- ruling:' cite; name the operator's answer as '- ruling: <ISO>' (an operator-requests-history.md heading) or '- ruling: <sha256>' (an operator-answers-history.md SHA256 line), or a released decision as '- ruling: DP-<s>-<n>'")
		case joinRulingBad:
			refusals = append(refusals, head+"'s ruling cite '"+cite+"' is neither an ISO stamp nor 64 lowercase hex characters, and is no DP-<s>-<n> id")
		case joinRulingRequest, joinRulingAnswer:
			path := answers
			if form == joinRulingRequest {
				path = requests
			}
			hist, err := entries(form)
			if err != nil {
				return refusals, notes, err.Error()
			}
			switch held, damaged := joinRulingHolds(hist.Entries, form, cite); {
			case held:
			case damaged:
				refusals = append(refusals, head+"'s ruling cite '"+cite+"' names a damaged entry of "+path+" (no byte count, or one that does not match its body), and a damaged entry is not read; the operator gives the ruling again, and the new time or hash is cited")
			default:
				refusals = append(refusals, head+"'s ruling cite '"+cite+"' resolves to nothing in "+path+"; an operator-ruling applies an answer the operator gave, and the cite is how the join finds it")
			}
		case joinRulingTimed:
			where, refusal := joinRulingWhere(c, dir, sprint)
			if refusal != "" {
				refusals = append(refusals, refusal)
				continue
			}
			if err := both(); err != nil {
				return refusals, notes, err.Error()
			}
			refusal, note, bad := joinRulingAsk(w, c, where)
			if bad != "" {
				return refusals, notes, bad
			}
			if refusal != "" {
				refusals = append(refusals, refusal)
			}
			if note != "" {
				notes = append(notes, note)
			}
		}
	}
	return refusals, notes, ""
}

// joinRulingAsk asks the timed-decision check whether the decision releases this entry of the record. Only an
// exit 0 that says released does.
func joinRulingAsk(w base.World, c joinRulingCite, where string) (refusal, note, fault string) {
	var printed bytes.Buffer
	w.Stdout, w.Stderr = io.Discard, &printed
	res := record.DecVerify(w, []string{c.Cite, "--release", "RULING", c.ID, "in", where, "--closed"})
	line := res.Values["line"]
	switch outcome := res.Values["outcome"]; {
	case res.Exit == 0 && outcome == record.DecReleased:
		return "", joinRulingLate(c, res.Values["late"]), ""
	case res.Exit == 1 && outcome == record.DecAnswered:
		return fmt.Sprintf("%s: the %s entry's ruling cite '%s' was answered by the operator; cite that answer's own heading in place of the decision, as '- ruling: <ISO>': %s", c.File, c.Entry, c.Cite, res.Values["heading"]), "", ""
	case res.Exit == 1 && line != "":
		return joinRulingUnreleased(c, where, line), "", ""
	}
	said, _, _ := strings.Cut(printed.String(), "\n")
	if said == "" {
		said = line
	}
	return "", "", fmt.Sprintf("%s: the timed-decision check of %s could not run (exit %d): %s", c.File, c.Cite, res.Exit, said)
}
