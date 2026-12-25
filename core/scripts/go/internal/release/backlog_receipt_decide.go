package release

import (
	"strings"
	"unicode/utf8"
)

// What a `verify:` line asks for and what its answer means. Everything here takes text and returns data.

// BacklogRow is the reading of one entry's receipt.
type BacklogRow struct {
	Class  string // one of the Backlog… class words
	Label  string
	Detail string
}

// The classes of a BacklogRow.
const (
	BacklogCloseCandidate = "CLOSE-CANDIDATE" // the receipt says the fix is present
	BacklogStillLive      = "STILL-LIVE"      // the receipt still reproduces
	BacklogHandReview     = "HAND-REVIEW"     // the entry declares `verify: manual`
	BacklogNeedsReview    = "NEEDS-REVIEW"    // the receipt itself is at fault and measured nothing
	BacklogAlreadyClosed  = "ALREADY-CLOSED"  // a close line, waiting to be rotated
	BacklogPending        = "PENDING"         // a close line whose release is not out yet
)

// backlogReceiptName is the name a receipt's shell runs under: its own messages open with it.
const backlogReceiptName = "ai-dlc-receipt"

// backlogReceiptKind is what a receipt asks the caller to do.
type backlogReceiptKind int

const (
	backlogReceiptDone  backlogReceiptKind = iota // decided from the text alone: Row is the answer
	backlogReceiptShell                           // run Text as a shell one-liner
	backlogReceiptHas                             // Path must hold Anchor
	backlogReceiptLacks                           // Path must not hold Anchor
)

// backlogReceiptPlan is a receipt read.
type backlogReceiptPlan struct {
	Kind         backlogReceiptKind
	Row          BacklogRow
	Text         string // the shell one-liner
	Path, Anchor string
}

// backlogUnquote takes one matching pair of quotes off a value that both opens and closes with it.
func backlogUnquote(s string) string {
	if len(s) >= 2 && ((s[0] == '\'' && s[len(s)-1] == '\'') || (s[0] == '"' && s[len(s)-1] == '"')) {
		return s[1 : len(s)-1]
	}
	return s
}

// backlogReceiptRead reads an entry's receipt. The word runs to the first space; the rest follows it.
func backlogReceiptRead(e backlogEntry) backlogReceiptPlan {
	review := func(detail string) backlogReceiptPlan {
		return backlogReceiptPlan{Row: BacklogRow{Class: BacklogNeedsReview, Label: e.Label, Detail: detail}}
	}
	if e.ReceiptShadowed {
		return review("unresolved: a `verify:` line inside a fenced block stands before the entry's receipt, or is its only one; take it out of the fence or reword it")
	}
	if !e.HasReceipt {
		return review("unresolved: the entry carries no `verify:` receipt")
	}
	word, rest := e.Receipt, ""
	if i := strings.IndexByte(e.Receipt, ' '); i >= 0 {
		word, rest = e.Receipt[:i], e.Receipt[i+1:]
	}
	switch word {
	case "manual":
		return backlogReceiptPlan{Row: BacklogRow{Class: BacklogHandReview, Label: e.Label, Detail: "declares `verify: manual`: no mechanical test by design"}}
	case "sh":
		if rest == "" {
			return review("unresolved: `verify: sh` with an empty one-liner, which would exit 0 and close itself")
		}
		return backlogReceiptPlan{Kind: backlogReceiptShell, Text: rest}
	case "has", "lacks":
		path, anchor := rest, backlogUnquote(rest)
		if i := strings.IndexByte(rest, ' '); i >= 0 {
			path, anchor = rest[:i], backlogUnquote(rest[i+1:])
		}
		switch {
		case strings.Contains(rest, "\t"):
			return review("unresolved: the receipt holds a tab, which this grammar does not interpret; write the path, one space and the text")
		case strings.Contains(anchor, "\\"):
			return review("unresolved: the anchor holds a backslash, which this grammar does not interpret; anchor on text that needs no escaping")
		case path == "" || path == rest:
			return review("unresolved: `" + word + "` needs a path and a quoted piece of text")
		case anchor == "":
			return review("vacuous predicate: an empty piece of text is in every file")
		case path == backlogDocs+"/backlog"+backlogMD || path == backlogDocs+"/backlog.archive"+backlogMD:
			return review("unresolved: the receipt searches the ledger itself, so it measures how the entry is worded")
		case backlogDotDot(path) || strings.HasPrefix(path, "/"):
			return review("unresolved: the receipt's path leaves the tree")
		}
		kind := backlogReceiptHas
		if word == "lacks" {
			kind = backlogReceiptLacks
		}
		return backlogReceiptPlan{Kind: kind, Path: path, Anchor: anchor}
	}
	return review("unresolved: unknown word `" + word + "`; a receipt is sh, has, lacks or manual")
}

// backlogDotDot says whether a path has a ".." part.
func backlogDotDot(p string) bool {
	for _, part := range strings.Split(p, "/") {
		if part == ".." {
			return true
		}
	}
	return false
}

// backlogShellWrap is the text put to the shell's parser before a receipt runs: the one-liner inside a
// group whose closer stands on its own line, so a one-liner that is only the first line of a longer
// command does not parse.
func backlogShellWrap(text string) string {
	return "{ " + text + "\n}"
}

// BacklogCantMeasure reads what a receipt's own shell wrote, and answers why the receipt measured nothing,
// or "" when it measured. Only an exit of 1, 2 or 127 is read, and only lines that open with the shell's own
// name, a colon and a space (the shell writes `<name>: <what>`, `<name>: line N: <what>` or `<name>: eval:
// line N: <what>`): a line ending `: command not found` or `: No such file or directory`, or holding
// `syntax error`. A last line with no newline is not a line.
func BacklogCantMeasure(exit int, stderr []byte, name string) string {
	if exit != 1 && exit != 2 && exit != 127 {
		return ""
	}
	lines := strings.Split(string(stderr), "\n")
	lines = lines[:len(lines)-1]
	for _, line := range lines {
		if !strings.HasPrefix(line, name+": ") {
			continue
		}
		if strings.HasSuffix(line, ": command not found") || strings.Contains(line, "syntax error") || strings.HasSuffix(line, ": No such file or directory") {
			msg := strings.ReplaceAll(line[len(name)+2:], "\t", " ")
			return "its own shell reported '" + backlogFirst(msg, 200) + "'"
		}
	}
	return ""
}

// backlogFirst returns the first n characters of s; a byte that is no character counts as one.
func backlogFirst(s string, n int) string {
	i := 0
	for k := 0; k < n && i < len(s); k++ {
		_, size := utf8.DecodeRuneInString(s[i:])
		i += size
	}
	return s[:i]
}

// backlogShellRow is the reading of a shell receipt that ran: its exit and what its shell wrote.
func backlogShellRow(label string, exit int, stderr []byte) BacklogRow {
	switch {
	case exit == 0:
		return BacklogRow{Class: BacklogCloseCandidate, Label: label, Detail: "the sh receipt exited 0: the fix is present"}
	case exit == 9:
		return BacklogRow{Class: BacklogNeedsReview, Label: label, Detail: "unresolved: the sh receipt exited 9, its own word for being unable to measure; repair the receipt"}
	}
	if why := BacklogCantMeasure(exit, stderr, backlogReceiptName); why != "" {
		return BacklogRow{Class: BacklogNeedsReview, Label: label, Detail: "unresolved: the sh receipt measured nothing: " + why + "; repair the receipt"}
	}
	return BacklogRow{Class: BacklogStillLive, Label: label, Detail: "the sh receipt exited non-zero: still reproduces here"}
}

// backlogAnchorRow is the reading of a has or lacks receipt, given whether the file holds the anchor.
func backlogAnchorRow(label string, kind backlogReceiptKind, path string, found bool) BacklogRow {
	switch {
	case kind == backlogReceiptHas && found:
		return BacklogRow{Class: BacklogCloseCandidate, Label: label, Detail: "'" + path + "' now holds the anchor: the fix is present"}
	case kind == backlogReceiptHas:
		return BacklogRow{Class: BacklogStillLive, Label: label, Detail: "'" + path + "' still lacks the anchor"}
	case found:
		return BacklogRow{Class: BacklogStillLive, Label: label, Detail: "'" + path + "' still holds the anchor"}
	}
	return BacklogRow{Class: BacklogCloseCandidate, Label: label, Detail: "'" + path + "' no longer holds the anchor: the fix is present"}
}
