package record

import (
	"bytes"
	"strconv"
)

// The joined repair record's writer: the one file every reader of a repair round looks for. The bytes are
// decided here from what the join established; the join writes them once.

// JoinRecordMode is which kind of round was joined.
type JoinRecordMode int

const (
	// JoinRecordFiles: the parts edited files under one artifact path.
	JoinRecordFiles JoinRecordMode = iota
	// JoinRecordDocument: the parts edited section copies, assembled into one document.
	JoinRecordDocument
	// JoinRecordSubject: the parts edited the requirements subject.
	JoinRecordSubject
	// JoinRecordSectionLane: a lane round over the section copies an earlier round kept.
	JoinRecordSectionLane
)

// JoinRecordPart is one part as it goes into the record: its file name and its bytes.
type JoinRecordPart struct {
	Name string
	Data []byte
}

// JoinRecord is everything the record's bytes are made from.
type JoinRecord struct {
	Mode     JoinRecordMode
	Artifact string
	Sprint   string
	Pass     string
	// Program is the writer's name as the header spells it; AssemblerName is the name the assembler's line
	// is printed under.
	Program       string
	AssemblerName string
	ShardDir      string // as the header names it
	Since, Until  string
	// RerunLines, AliasLines and NestLines are whole lines, each closed by a newline; "" for none.
	RerunLines, AliasLines, NestLines string
	// NoLaneLine replaces the one-writer sentence when set (written without its closing mark).
	NoLaneLine string
	APath      string
	ShardRel   string
	RoundsRel  string
	// AssemblerLine is what the assembler answered; one line, or several in subject mode.
	AssemblerLine string
	// ArtifactPath, ShaBefore and ShaAfter are the repair link. In subject mode ShaBefore and ShaAfter are
	// the pair lists, each pair led by one space.
	ArtifactPath, ShaBefore, ShaAfter string
	Parts                             []JoinRecordPart
}

// JoinRecordRender gives the record's bytes.
func JoinRecordRender(r JoinRecord) []byte {
	var b bytes.Buffer
	line := func(s string) { b.WriteString(s); b.WriteByte('\n') }
	line("# " + r.Artifact + " repair — sprint " + r.Sprint + ", pass " + r.Pass + " (joined from " + strconv.Itoa(len(r.Parts)) + " shard records)")
	line("")
	line("Joined by " + r.Program + " from " + r.ShardDir + "; window " + r.Since + " .. " + r.Until + ";")
	in := "in that window"
	if r.RerunLines != "" {
		b.WriteString(r.RerunLines)
		line("one owner per file in its window: a re-run part's cited files from its re-run start, every other file in the window above;")
		line("earlier writes on re-run files are superseded, and the re-run part accounts for the whole section diff against the split slice;")
		in = "in its window"
	}
	b.WriteString(r.AliasLines)
	b.WriteString(r.NestLines)
	owner := func(sentence, mark string) {
		if r.NoLaneLine != "" {
			line(r.NoLaneLine + mark)
			return
		}
		line(sentence + " was written by exactly one agent " + in + mark)
	}
	link := func(sep string) {
		line("")
		line("- artifact: " + r.ArtifactPath)
		line("- artifact_sha_before:" + sep + r.ShaBefore)
		line("- artifact_sha_after:" + sep + r.ShaAfter)
	}
	switch r.Mode {
	case JoinRecordSubject:
		owner("every subject file and section copy", ";")
		for _, l := range joinRecordLines(r.AssemblerLine) {
			line(r.AssemblerName + ": " + l)
		}
		link("")
	case JoinRecordDocument:
		owner("every section under "+r.APath, ";")
		line(r.AssemblerName + ": " + r.AssemblerLine)
		link(" ")
	case JoinRecordSectionLane:
		owner("every section copy written under "+r.APath, ";")
		line(r.AssemblerName + ": " + r.AssemblerLine)
		// An unchanged document is no repair link.
		if r.ShaBefore != r.ShaAfter {
			link(" ")
		}
	default:
		owner("every file under "+r.APath+" outside "+r.ShardRel+"/ and "+r.RoundsRel+"/", ".")
	}
	line("")
	for _, p := range r.Parts {
		line("<!-- shard: " + p.Name + " -->")
		b.Write(p.Data)
		line("")
	}
	return b.Bytes()
}

// joinRecordLines splits on newlines; text with no newline is one line, and "" is one empty line.
func joinRecordLines(s string) []string {
	var out []string
	for {
		i := -1
		for k := 0; k < len(s); k++ {
			if s[k] == '\n' {
				i = k
				break
			}
		}
		if i < 0 {
			return append(out, s)
		}
		out = append(out, s[:i])
		s = s[i+1:]
	}
}
