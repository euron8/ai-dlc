package hooks

import (
	"encoding/json"

	"ai-dlc/internal/base"
)

// shcmdCommand is the command text of a Bash call: tool_input.command when it is a string. ok is false for
// any other tool input, which no shell-command check judges.
func shcmdCommand(p Payload) (command string, ok bool) {
	var in map[string]json.RawMessage
	if json.Unmarshal(p.ToolInput, &in) != nil || in == nil {
		return "", false
	}
	raw, has := in["command"]
	if !has || json.Unmarshal(raw, &command) != nil {
		return "", false
	}
	return command, true
}

// shcmdRead is a command line read once for the checks of this file's unit: the shared reader's segments,
// and after them the commands in the quoted text that follows an option cluster ending in c behind a program
// the shared reader does not open (flock's own -c, runuser, script). Those added segments have InC set.
// unread is true when some text was not read as commands, so "no such command" must not be taken from segs.
func shcmdRead(command string) (cmd FrameShellCmd, segs []FrameShellSeg, unread bool) {
	cmd = FrameShell(command)
	segs = append(segs, cmd.Segs...)
	unread = cmd.Unread
	spent := 0
	for _, s := range cmd.Segs {
		for i := 1; i < len(s.Words); i++ {
			if !shcmdCFlag(s.Words[i-1].Text) || !s.Words[i].Quoted {
				continue
			}
			body := s.Words[i].Text
			spent += len(body)
			if spent > 8*len(command)+65536 {
				unread = true
				continue
			}
			inner := FrameShell(body)
			unread = unread || inner.Unread
			for _, is := range inner.Segs {
				is.InC = true
				is.Depth += s.Depth + 1
				segs = append(segs, is)
			}
		}
	}
	return cmd, segs, unread
}

// shcmdCFlag says whether a word ends in an option cluster that ends in c: a dash, then letters only up to
// the word's end, the last of them c. The dash need not open the word: `-c`, `-lc`, `--exec` and `x-c` all
// end in such a cluster.
func shcmdCFlag(w string) bool {
	if len(w) < 2 || w[len(w)-1] != 'c' {
		return false
	}
	i := len(w) - 1
	for i >= 0 && base.IsAlphaC(w[i]) {
		i--
	}
	return i >= 0 && w[i] == '-'
}

// shcmdVerb says whether a segment runs one of our verbs: its program is the entry file behind any
// directory, and the words after it are the verb's words, whole and in order. args are the words after them.
func shcmdVerb(s FrameShellSeg, verb string) (args []FrameShellWord, ok bool) {
	return FrameShellRuns(s, shcmdEntry, base.FieldsBlank(verb)...)
}

// shcmdOld says whether a segment runs an old script by its file name, behind any directory.
func shcmdOld(s FrameShellSeg, script string) (args []FrameShellWord, ok bool) {
	return FrameShellRuns(s, script)
}

// shcmdHas says whether one of the words is exactly flag.
func shcmdHas(args []FrameShellWord, flag string) bool {
	for _, a := range args {
		if a.Text == flag {
			return true
		}
	}
	return false
}

// shcmdSurrogateReason refuses a call whose payload does not say what would run.
const shcmdSurrogateReason = "the payload of this Bash call holds a \\u escape that is half of a surrogate pair with no " +
	"partner, so the command read from it is not the text that would run, and the call is refused. Issue the " +
	"command again without that character."

// shcmdLoneSurrogate says whether a JSON text holds a \u escape in D800 to DFFF that is no half of a pair: a
// high half not followed at once by a low one, or a low half with no high one before it. A backslash that is
// itself escaped starts no escape.
func shcmdLoneSurrogate(raw []byte) bool {
	half := func(i int) (code int, ok bool) {
		if i+6 > len(raw) || raw[i] != '\\' || raw[i+1] != 'u' {
			return 0, false
		}
		for _, c := range raw[i+2 : i+6] {
			switch {
			case base.IsDigitC(c):
				code = code<<4 | int(c-'0')
			case c >= 'a' && c <= 'f':
				code = code<<4 | int(c-'a'+10)
			case c >= 'A' && c <= 'F':
				code = code<<4 | int(c-'A'+10)
			default:
				return 0, false
			}
		}
		return code, true
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] != '\\' {
			continue
		}
		code, ok := half(i)
		if !ok {
			i++ // another escape: its second byte starts nothing
			continue
		}
		switch {
		case code >= 0xd800 && code <= 0xdbff:
			if low, ok := half(i + 6); !ok || low < 0xdc00 || low > 0xdfff {
				return true
			}
			i += 11
		case code >= 0xdc00 && code <= 0xdfff:
			return true
		default:
			i += 5
		}
	}
	return false
}

// shcmdPatternTakers are the programs that take an option ending in c which counts or selects: the quoted text
// after it is a pattern to look for, not a text a shell runs. Every reading of a command asks this one list.
var shcmdPatternTakers = map[string]bool{"grep": true, "egrep": true, "fgrep": true, "zgrep": true, "ugrep": true, "rg": true, "pgrep": true}

// shcmdGitUnset is the one fixed list of variables taken out of the environment of every git a guard starts:
// the ones that point git at a repository other than the directory's own. No variable that carries
// configuration is on it: the git a guard asks must be allowed what the caller's own git is allowed.
var shcmdGitUnset = []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY",
	"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_NAMESPACE", "GIT_PREFIX", "GIT_CEILING_DIRECTORIES",
	"GIT_DISCOVERY_ACROSS_FILESYSTEM", "GIT_IMPLICIT_WORK_TREE"}

// shcmdAdvGitUnset is what the advisor guard's own questions to git (a branch's name, a push's outgoing paths)
// run without: the shared list, and the variables that change what git prints for them.
var shcmdAdvGitUnset = append(append([]string(nil), shcmdGitUnset...), "GIT_CONFIG", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT",
	"GIT_EXTERNAL_DIFF", "GIT_DIFF_OPTS", "GIT_SHALLOW_FILE", "GIT_GRAFT_FILE", "GIT_REPLACE_REF_BASE",
	"GIT_NO_REPLACE_OBJECTS", "GIT_TRACE")
