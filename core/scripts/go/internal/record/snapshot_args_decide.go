package record

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// snapshotUsageLines is the usage of every operation: a line that opens with an operation's name starts
// its entry, and the deeper-indented lines under it continue it. --help prints from here.
var snapshotUsageLines = []string{
	"--activity <text>            insert `- <text>` as the newest line under Recent Activity",
	"--open-item <text>           insert `- <text>` first under Open Items",
	"--open-item-file <file>      insert every line of <file> first under Open Items, in file order",
	"--close-item <match>         delete the ONE Open Items bullet containing <match>, with its",
	"                             continuation lines",
	"--line-add <section> <text> [--bottom]",
	"                             insert <text> verbatim as the first line of the section, or after",
	"                             its last non-blank line with --bottom. In In-Flight Teammates a",
	"                             table row <text> must carry a member status cell, the header's cell",
	"                             count and no agent id another row carries, as --row-replace requires, and goes",
	"                             under the table's last row with or without --bottom; a --- rule and a",
	"                             header into a section with no header are not judged, and a second",
	"                             header beside one is refused",
	"--line-replace <section> <match> <text>   replace the ONE matching line, and its continuation",
	"                             lines when it is a wrapped bullet, with the one line <text>. In",
	"                             In-Flight Teammates a table row <text> must carry a member status",
	"                             cell (in-flight, delivered-reachable, stopped) and the header's cell",
	"                             count and no agent id another row carries, as --row-replace",
	"                             requires; the header line and a --- rule are not judged. In Open",
	"                             Items a <text> opening `held: ` is written as `- held: ...`, the",
	"                             bullet --open-item adds",
	"--line-delete <section> <match>           delete the ONE matching line and its continuation lines",
	"--move-to-history <section> <match>       append the ONE matching line and its continuation",
	"                             lines to the snapshot's history FIRST, then drop them",
	"--set <key> <value> [<section>]   rewrite the ONE line `- <key>: ...` (a bold `- **key:**`",
	"                             spelling matches and is rewritten canonical). Without <section> the",
	"                             key is resolved across the file and is never created; with it the",
	"                             search is inside that section and a missing key is created there.",
	"                             In Pipeline Position and Sprint Context a create is allowed only for",
	"                             a key a new snapshot carries there or one of the extra list, and a",
	"                             position or sprint id line is never created beside one already in",
	"                             the file",
	"--section-add <heading>      add an absent section: one of the seven, or a name declared in",
	"                             AI_DLC_SNAPSHOT_EXTRA_SECTIONS whose name does not begin with one of",
	"                             the seven. Refused when a heading beginning with",
	"                             that name exists. In-Flight Teammates is written with its table",
	"                             header. One of the seven goes before the first later one of the",
	"                             seven, an extra section before Context Reminders; with none, at the",
	"                             end -- after the last table row when the file ends in In-Flight",
	"                             Teammates (a heading a row swallowed is re-added under that row)",
	"--section-move-to-history <heading>   append the ONE section (heading prefix) and its body to",
	"                             the snapshot's history FIRST, then drop it. Refuses one of the",
	"                             seven, unless that heading occurs more than once: then the LAST",
	"                             occurrence is the one moved",
	"--row-replace <agent> <c1 | c2 | ...>   rewrite the ONE row --row-delete would find, whole;",
	"                             the cell count, status membership and stamp check of --row-add apply,",
	"                             and the new agent cell may carry no id another row carries",
	"--set sub_step <step-file>.md#<anchor> \"Pipeline Position\"   the sub-step of the step the",
	"                             position names; a reader ignores a value whose step file differs",
	"                             from the position. Clear it with --key-delete \"Pipeline Position\" sub_step",
	"--key-delete <section> <key> delete the key line AND its continuation lines; refuses",
	"                             the position key and the sprint id",
	"--set-block <section> <key> <file>   replace the key line and every continuation line with",
	"                             `- <key>: |` plus the lines of <file>, indented key-indent + 4",
	"--row-add <c1 | c2 | ...>    append an In-Flight Teammates row; the cell count must equal the",
	"                             header's (`" + InflightHeader + "`);",
	"                             a no-op when an existing row's agent cell already carries the new",
	"                             row's agentId or toolu_ id AND its cells are the same; the same id",
	"                             with different cells is refused naming --row-replace; writes the",
	"                             header first when the section has none",
	"--row-status <agent> <status>  set the status cell of the ONE row whose agent cell's first word",
	"                             is <agent>; <status> is exactly in-flight, delivered-reachable or stopped",
	"--row-set <agent> <col> <value>  set the cell named <col> (a header name; not `agent`) of that",
	"                             row; a status value takes the same membership test as --row-status",
	"--row-delete <agent>         delete the ONE row whose agent cell's first word is <agent>",
	"--gate-passed <gate-label> <nonce> <utc> <step-basename>   the gate runner's op: set the position",
	"                             to <step-basename> (the step that invoked the gate), the last passed",
	"                             gate to `<gate-label> (<utc>)` and the branch to the current git",
	"                             branch, all in Pipeline Position, plus one Recent Activity entry",
	"                             naming the nonce; every value comes from the arguments. <utc> is",
	"                             YYYY-MM-DDTHH:MM:SSZ, <nonce> is [A-Za-z0-9_-]",
	"--init <step-file> <sprint-id>  render the seven-section skeleton into an EMPTY (or absent)",
	"                             snapshot; <step-file> must be non-empty, <sprint-id> digits",
}

// snapshotCallForm is the form of a call, the first line --help prints.
const snapshotCallForm = "[--snapshot <path>] <op> [<op> ...]   |   --help [<op>]"

// snapshotUsage is one operation's usage lines; nil for a name no line carries.
func snapshotUsage(flag string) []string {
	var out []string
	on := false
	for _, l := range snapshotUsageLines {
		if on && strings.HasPrefix(l, "  ") {
			out = append(out, "  "+l)
			continue
		}
		on = l == flag || strings.HasPrefix(l, flag+" ")
		if on {
			out = append(out, "  "+l)
		}
	}
	return out
}

// snapshotOpNames is every operation's flag, in usage order, each once.
func snapshotOpNames() []string {
	var out []string
	seen := map[string]bool{}
	for _, l := range snapshotUsageLines {
		if !strings.HasPrefix(l, "--") {
			continue
		}
		name := l
		if i := strings.IndexAny(l, " \t"); i >= 0 {
			name = l[:i]
		}
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

// snapshotHelp is what the bare --help prints: the call form and the first usage line of every operation.
func snapshotHelp() []string {
	out := []string{"usage: " + SnapshotUpdateVerb + " " + snapshotCallForm}
	for _, l := range snapshotUsageLines {
		if strings.HasPrefix(l, "--") {
			out = append(out, "  "+l)
		}
	}
	return append(out, SnapshotUpdateVerb+" --help <op> prints that op's usage lines whole.")
}

// snapshotCall is one call's arguments, read.
type snapshotCall struct {
	Snapshot    string // the --snapshot path; "" for the project's own
	Ops         []snapshotOp
	HasActivity bool     // the call carried --activity
	Help        []string // lines to print and leave with exit 0; nil when the call is not a help call
}

// snapshotArgError is a call that cannot be read. Flag is the operation being read when it failed ("" for
// none): its usage is printed with the refusal.
type snapshotArgError struct {
	Msg  string
	Flag string
}

var (
	snapshotSubStepRE = regexp.MustCompile(`^[A-Za-z0-9._-]+\.md#[A-Za-z0-9._-]+$`)
	snapshotNonceRE   = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
	snapshotUTCRE     = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$`)
)

// m1bSpaceAt is how many bytes the white space at the head of s takes, 0 for none, read with the spaces of
// either locale. valid says whether the text is UTF-8.
func m1bSpaceAt(s string, valid bool) int {
	if s == "" {
		return 0
	}
	r, n := rune(s[0]), 1
	if valid {
		r, n = utf8.DecodeRuneInString(s)
	}
	if base.IsSpaceEither(r) {
		return n
	}
	return 0
}

// m1bHasSpace says whether a name holds white space as m1bSpaceAt reads it.
func m1bHasSpace(s string) bool {
	valid := utf8.ValidString(s)
	for s != "" {
		if m1bSpaceAt(s, valid) > 0 {
			return true
		}
		n := 1
		if valid {
			_, n = utf8.DecodeRuneInString(s)
		}
		s = s[n:]
	}
	return false
}

// snapshotOpensHash says whether a text can be taken for a heading, read with the spaces of either locale.
func snapshotOpensHash(s string) bool {
	valid := utf8.ValidString(s)
	for n := m1bSpaceAt(s, valid); n > 0; n = m1bSpaceAt(s, valid) {
		s = s[n:]
	}
	return strings.HasPrefix(s, "#")
}

// snapshotBranchNow is the operation --gate-passed leaves where the current git branch belongs. The caller asks git
// under the snapshot's lock and has snapshotBranchOps put the answer there.
const snapshotBranchNow = "branch-now"

// snapshotBranchOps is the operations with the branch in place; "" is no branch, and writes none.
func snapshotBranchOps(ops []snapshotOp, branch string) (out []snapshotOp) {
	for _, op := range ops {
		if op.Name == snapshotBranchNow {
			if branch == "" {
				continue
			}
			op = snapshotOp{Name: "set-in", A: SnapshotSectionPosition, B: snapshotBranchKey, C: branch}
		}
		out = append(out, op)
	}
	return out
}

// snapshotParseArgs reads a call's arguments into its operations.
func snapshotParseArgs(args []string) (call snapshotCall, bad *snapshotArgError) {
	flag := ""
	fail := func(msg string) { panic(&snapshotArgError{Msg: msg, Flag: flag}) }
	defer func() {
		if p := recover(); p != nil {
			e, ok := p.(*snapshotArgError)
			if !ok {
				panic(p)
			}
			bad = e
		}
	}()
	need := func(n int) {
		if len(args) < n {
			fail(flag + " needs " + strconv.Itoa(n-1) + " argument(s)")
		}
	}
	nonEmpty := func(xs ...string) {
		for _, x := range xs {
			if x == "" {
				fail(flag + " needs non-empty arguments")
			}
		}
	}
	oneLine := func(xs ...string) {
		for _, x := range xs {
			if strings.ContainsAny(x, "\n\x1f") {
				fail(flag + ": an argument carries a newline")
			}
		}
	}
	noHash := func(x string) {
		if snapshotOpensHash(x) {
			fail(flag + ": the text begins with '#', which a reader can take for a section heading")
		}
	}
	rec := func(name string, f ...string) {
		op := snapshotOp{Name: name}
		if len(f) > 0 {
			op.A = f[0]
		}
		if len(f) > 1 {
			op.B = f[1]
		}
		if len(f) > 2 {
			op.C = f[2]
		}
		call.Ops = append(call.Ops, op)
	}
	names := strings.Join(snapshotOpNames(), " ")
	for len(args) > 0 {
		flag = args[0]
		switch flag {
		case "--snapshot":
			if len(args) < 2 {
				fail("--snapshot needs a path")
			}
			call.Snapshot = args[1]
			args = args[2:]
		case "--activity", "--open-item", "--row-add":
			need(2)
			nonEmpty(args[1])
			oneLine(args[1])
			noHash(args[1])
			rec(flag[2:], args[1])
			if flag == "--activity" {
				call.HasActivity = true
			}
			args = args[2:]
		case "--close-item", "--row-delete":
			need(2)
			nonEmpty(args[1])
			oneLine(args[1])
			rec(flag[2:], args[1])
			args = args[2:]
		case "--open-item-file":
			need(2)
			nonEmpty(args[1])
			rec("open-item-file", args[1])
			args = args[2:]
		case "--row-status":
			need(3)
			nonEmpty(args[1], args[2])
			oneLine(args[1], args[2])
			if !SnapshotStatusOK(args[2]) {
				fail("--row-status: '" + args[2] + "' is not " + snapshotStatusWords)
			}
			rec("row-status", args[1], args[2])
			args = args[3:]
		case "--row-set":
			need(4)
			nonEmpty(args[1], args[2], args[3])
			oneLine(args[1], args[2], args[3])
			if args[2] == "agent" {
				fail("--row-set: the agent cell is the row's identity; --row-delete and --row-add replace it")
			}
			if strings.Contains(args[3], "|") {
				fail("--row-set: a cell value cannot carry '|'")
			}
			if args[2] == InflightStatusCell && !SnapshotStatusOK(args[3]) {
				fail("--row-set status: '" + args[3] + "' is not " + snapshotStatusWords)
			}
			rec("row-set", args[1], args[2], args[3])
			args = args[4:]
		case "--set":
			need(3)
			nonEmpty(args[1], args[2])
			oneLine(args[1], args[2])
			if args[1] == snapshotSubKey && !snapshotSubStepRE.MatchString(args[2]) {
				fail("--set " + snapshotSubKey + ": '" + args[2] + "' is not <step-file>.md#<anchor>")
			}
			if len(args) < 4 || args[3] == "" || strings.HasPrefix(args[3], "--") {
				rec("set", args[1], args[2])
				args = args[3:]
			} else {
				oneLine(args[3])
				rec("set-in", args[3], args[1], args[2])
				args = args[4:]
			}
		case "--key-delete":
			need(3)
			nonEmpty(args[1], args[2])
			oneLine(args[1], args[2])
			rec("key-delete", args[1], args[2])
			args = args[3:]
		case "--set-block":
			need(4)
			nonEmpty(args[1], args[2], args[3])
			oneLine(args[1], args[2], args[3])
			rec("set-block", args[1], args[2], args[3])
			args = args[4:]
		case "--section-add", "--section-move-to-history":
			need(2)
			nonEmpty(args[1])
			oneLine(args[1])
			noHash(args[1])
			rec(flag[2:], args[1])
			args = args[2:]
		case "--row-replace":
			need(3)
			nonEmpty(args[1], args[2])
			oneLine(args[1], args[2])
			noHash(args[2])
			rec("row-replace", args[1], args[2])
			args = args[3:]
		case "--line-add":
			need(3)
			nonEmpty(args[1], args[2])
			oneLine(args[1], args[2])
			noHash(args[2])
			if len(args) > 3 && args[3] == "--bottom" {
				rec("line-add", args[1], args[2], "1")
				args = args[4:]
			} else {
				rec("line-add", args[1], args[2], "0")
				args = args[3:]
			}
		case "--line-replace":
			need(4)
			nonEmpty(args[1], args[2], args[3])
			oneLine(args[1], args[2], args[3])
			noHash(args[3])
			rec("line-replace", args[1], args[2], args[3])
			args = args[4:]
		case "--line-delete", "--move-to-history":
			need(3)
			nonEmpty(args[1], args[2])
			oneLine(args[1], args[2])
			rec(flag[2:], args[1], args[2])
			args = args[3:]
		case "--init":
			need(3)
			nonEmpty(args[1], args[2])
			oneLine(args[1], args[2])
			noHash(args[1])
			if m1bHasSpace(args[1]) {
				fail("--init: the step file '" + args[1] + "' carries whitespace")
			}
			if _, ok := snapshotDigits(args[2]); !ok {
				fail("--init: the sprint id '" + args[2] + "' is not digits")
			}
			if len(call.Ops) != 0 {
				fail("--init must be the first op")
			}
			rec("init", args[1], args[2])
			args = args[3:]
		case "--gate-passed":
			need(5)
			label, nonce, utc, step := args[1], args[2], args[3], args[4]
			nonEmpty(label, nonce, utc, step)
			oneLine(label, nonce, utc, step)
			noHash(label)
			noHash(step)
			if m1bHasSpace(step) {
				fail("--gate-passed: the step file '" + step + "' carries whitespace")
			}
			rec("set-in", SnapshotSectionPosition, snapshotPosKey, step)
			if !snapshotNonceRE.MatchString(nonce) {
				fail("--gate-passed: the nonce '" + nonce + "' is not [A-Za-z0-9_-]")
			}
			if !snapshotUTCRE.MatchString(utc) {
				fail("--gate-passed: '" + utc + "' is not a UTC stamp YYYY-MM-DDTHH:MM:SSZ")
			}
			field, entry := snapshotGateLines(label, utc, nonce)
			rec("set-in", SnapshotSectionPosition, snapshotGateKey, strings.TrimPrefix(field, "- "+snapshotGateKey+": "))
			rec(snapshotBranchNow)
			rec("activity", strings.TrimPrefix(entry, "- "))
			args = args[5:]
		case "-h", "--help":
			if len(args) < 2 || args[1] == "" {
				return snapshotCall{Help: snapshotHelp()}, nil
			}
			flag = "--" + strings.TrimPrefix(args[1], "--")
			u := snapshotUsage(flag)
			if u == nil {
				panic(&snapshotArgError{Msg: "--help: no op '" + args[1] + "'; the ops are: " + names})
			}
			return snapshotCall{Help: u}, nil
		default:
			fail("unknown argument '" + flag + "'; the ops are: " + names)
		}
	}
	flag = ""
	if len(call.Ops) == 0 {
		fail("no op given; pass at least one op (see --help)")
	}
	return call, nil
}
