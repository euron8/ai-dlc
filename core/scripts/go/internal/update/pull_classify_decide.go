package update

import (
	"errors"
	"strings"

	"ai-dlc/internal/base"
)

// pullBlock is a statement about one file that the session wrote into the report: what it decided about one rule there, and why.
// Kind is a family, or pullJudgment.
type pullBlock struct{ Kind, File, ID, Action, Note string }

const pullJudgment = "judgment"

// pullBlocks reads the blocks beside the report's generated region.
func pullBlocks(report []byte) ([]pullBlock, error) {
	var out []pullBlock
	var b pullBlock
	conflict := false
	end := func() {
		if conflict {
			b.Kind = keyClassifyConflict
		}
		if b.File != "" && b.Kind != "" {
			out = append(out, b)
		}
		b, conflict = pullBlock{File: b.File}, false
	}
	in := false
	for _, l := range strings.Split(string(report), "\n") {
		l = strings.TrimSuffix(l, "\r")
		in = in || strings.Contains(l, reportBegin)
		if strings.Contains(l, reportEnd) {
			in = false
			continue
		}
		if in {
			continue
		}
		if strings.HasPrefix(l, "FILE: ") {
			end()
			b.File = ""
			if f := base.FieldsAwk(l); len(f) > 1 {
				b.File = f[1]
			}
			continue
		}
		t := base.TrimLeftSpaceC(l)
		if v, ok := strings.CutPrefix(t, "- id: "); ok {
			end()
			b.ID = v
			continue
		}
		if b.File == "" {
			continue
		}
		switch {
		case strings.HasPrefix(t, "bucket: conflict"):
			conflict = true
		case strings.HasPrefix(t, "confirmation_kind: blend"):
			b.Kind = keyBlend
		case strings.HasPrefix(t, "confirmation_kind: judgment"):
			b.Kind = pullJudgment
		case strings.HasPrefix(t, "action: "):
			if f := base.FieldsAwk(t); len(f) > 1 {
				b.Action = f[1]
			}
		case strings.HasPrefix(t, "note: "):
			b.Note = base.TrimSpaceC(strings.TrimPrefix(t, "note: "))
		}
	}
	end()
	if in {
		return nil, errors.New("its generated region does not end")
	}
	return out, nil
}

// at is the block's file where the project holds it.
func (b pullBlock) at() string {
	if at, ok := base.MapToInstalled(b.File); ok {
		return at
	}
	return b.File
}

// unnamed says that the block leaves open which side the file takes: the one who wrote it has to say.
func (b pullBlock) unnamed() bool {
	return b.Kind != pullJudgment && !pullSides[b.Action]
}

// pullSides is the actions of a block that say which side its file takes.
var pullSides = pullSet([]string{"take-theirs", "apply-theirs", "keep-ours", "keep+layer", "keep+flag-push", "blend"})

// decided is the decision the block states. was is the blob of the file before the update, theirs the release, each "" where it has
// none.
func (b pullBlock) decided(digest, was, theirs string) ApplyDecision {
	took := b.Action
	if took == "" {
		took = "decided"
	}
	say := pullBlockSay + b.ID + ". " // the note last: the pull request cuts a long cell at its end
	if was != "" {
		say += "The file before this update: `git show " + was + "`" + pullBlobKept + ". "
	}
	if theirs == "" {
		say += "The release has no such file"
	} else {
		say += "The release's: `git --git-dir=\"$(git rev-parse --git-common-dir)/ai-dlc-dist\" show " + nextQuote(theirs+":"+b.core()) + "`"
	}
	if note := pullOneLine(b.Note); note != "" {
		say += ". Why: " + note
	}
	return ApplyDecision{Kind: b.Kind, Path: base.ShownName(b.at()), Digest: digest, Decider: "model", Verdict: took, Evidence: say}
}

// pullBlockSay opens the evidence of a block's row.
const pullBlockSay = "classify block "

// pullBlobKept follows a version of a file that a decision names by its blob.
const pullBlobKept = " (in this clone)"

// core is the block's file by its name in the release.
func (b pullBlock) core() string { return "core/" + strings.TrimPrefix(b.File, "core/") }

// pullOneLine is a text of the session's with each byte that no row can hold made a blank.
func pullOneLine(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c < ' ' || c == 0x7f {
			b[i] = ' '
		}
	}
	return string(b)
}

// row is what the digest of a block is made of.
func (b pullBlock) row() string { return "classify\t" + b.File + "\t" + b.ID + "\t" + b.Kind }
