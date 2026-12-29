package update

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// selfupGoDir is the Go tree's place in the distribution. It is written whole or not at all, so no file of it
// is ever planned, or carried, by itself.
const selfupGoDir = incomingGo + "/"

// selfupPlan is what the self-update does with the machinery files the range touches, the Go tree apart. Write
// are files that take the incoming content; Carried are files that wait for the apply; Texts are the project's own
// texts whose examples the schemas in Write change.
type selfupPlan struct {
	Write, Carried []ClassifyFile
	Texts          []selfupText
}

// selfupPlanMake sorts the classifier's rows. A bucket it does not know is an error: it may stand for a file the
// project changed.
func selfupPlanMake(rows []ClassifyFile, machinery []string) (selfupPlan, error) {
	var p selfupPlan
	in := map[string]bool{}
	for _, m := range machinery {
		in[m] = true
	}
	for _, r := range rows {
		if !in[r.Core] || strings.HasPrefix(r.Core, selfupGoDir) {
			continue
		}
		if ClassifyCarried(r, machinery) {
			p.Carried = append(p.Carried, r)
			continue
		}
		switch r.Bucket {
		case ClassifyUpstreamOnly, ClassifyUpstreamAdd:
			p.Write = append(p.Write, r)
		case ClassifyUpstreamAddTokens, ClassifyRelocateMove, ClassifyOrphanedRelocated:
			// The apply fills in setup's values and moves files; written here the file would be half done.
			p.Carried = append(p.Carried, r)
		case ClassifyAtTheirs, ClassifyAlreadyPresent, ClassifyUpstreamDeletedNoop, ClassifyPreRelocationNoop,
			ClassifyDistOnly, ClassifyConsumerMissing:
		case ClassifyUpstreamDeleted:
			// The self-update deletes nothing outside the Go tree: the apply does.
		default:
			return selfupPlan{}, fmt.Errorf("%s is in the bucket %s, which the self-update does not know", base.ShownName(r.Core), base.ShownName(r.Bucket))
		}
	}
	return p, nil
}

// selfupHookWhy: which of the pre-push file's steps refused, from its output: the heads (`── <step>`) that a
// `   FAIL` line follows, or the last line that is not blank.
func selfupHookWhy(output []byte) string {
	head, last := "", ""
	var failed []string
	for _, l := range strings.Split(string(output), "\n") {
		if h, ok := strings.CutPrefix(l, "── "); ok {
			head = h
		}
		if strings.HasPrefix(l, "   FAIL") {
			failed = append(failed, head)
		}
		if base.TrimSpaceC(l) != "" {
			last = l
		}
	}
	why := strings.Join(failed, "; ")
	if why == "" {
		why = last
	}
	if why == "" {
		return "<no output>"
	}
	return strings.NewReplacer("\t", " ", "\r", " ").Replace(why)
}

// selfupProbeText is a push record: a head, one line on the command, and the last 60 lines of its output.
func selfupProbeText(head, probe string, output []byte) []byte {
	var lines []string
	if len(output) > 0 {
		lines = strings.Split(strings.TrimSuffix(string(output), "\n"), "\n")
	}
	if len(lines) > 60 {
		lines = lines[len(lines)-60:]
	}
	var b strings.Builder
	b.WriteString("# ai-dlc-update step-2 self-update — push wrapper record (" + head + ")\n")
	for _, l := range append([]string{strings.TrimSuffix(probe, "\n")}, lines...) {
		b.WriteString("# probe: " + strings.NewReplacer("\t", " ", "\n", " ").Replace(l) + "\n")
	}
	return []byte(b.String())
}
