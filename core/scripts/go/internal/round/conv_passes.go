package round

import (
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/seal"
)

// convSha is the sha256 of bytes, as the write ledger records one.
func convSha(data []byte) string { return seal.Sha(data) }

const convPlanning = "/" + "planning-artifacts" + "/"

// convStateDir is the state directory a pass is under: what stands before the first planning directory in
// its path; "" when its path names none.
func convStateDir(pass string) string {
	i := strings.Index(pass, convPlanning)
	if i < 0 {
		return ""
	}
	return pass[:i]
}

// convLedger is the write ledger of a state directory.
func convLedger(state string) string {
	return state + convPlanning + "." + "artifact-writes" + ".jsonl"
}

// convStem is a pass file's name up to the last `-adversarial-p` in it; the whole name when it has none.
func convStem(name string) string {
	if i := strings.LastIndex(name, "-adversarial-p"); i >= 0 {
		return name[:i]
	}
	return name
}

// convRecovered is what the bytes the merge wrote for a pass say, when history still holds them.
type convRecovered struct {
	Crit, Major string
	H           convHeader
	BadLine     string // as convPass.BadLine
}

// convAttest is the attestation of the series: per pass whether the merge's newest row in the write ledger
// records the bytes on disk; for a pass whose bytes differ, the counts of the bytes the row records when
// history holds them, and the findings the body on disk heads.
type convAttest struct {
	Status    []string
	Recovered map[int]convRecovered
	Body      map[int]MergeAdvBodyCount
	Unread    bool // a write ledger is there and is not one JSON object a line: no pass is attested, and Status is AttestDiffers or AttestNone
}

// attest asks the write ledger about every pass. With no state directory above the passes, or no ledger in
// it, no pass has a row. An error is a ledger that is there and cannot be opened.
func (r *convRun) attest() (convAttest, error) {
	a := convAttest{Status: make([]string, len(r.ord.Files)), Recovered: map[int]convRecovered{}, Body: map[int]MergeAdvBodyCount{}}
	for i := range a.Status {
		a.Status[i] = seal.AttestNone
	}
	if r.stateDir == "" {
		return a, nil
	}
	ledger := convLedger(r.stateDir)
	st, err := r.w.FS.Stat(ledger)
	if mergePathGone(err) || (err == nil && !st.IsRegular) {
		return a, nil
	}
	var data []byte
	if err == nil {
		data, err = r.w.FS.ReadFile(ledger)
	}
	if err != nil {
		return a, fmt.Errorf("the write ledger cannot be opened: %w", err)
	}
	rows, err := seal.ProgramRow(r.w, r.stateDir, mergeAdvOutProgram, r.ord.Files)
	if err != nil || len(rows) != len(r.ord.Files) {
		a.Unread = true
		why := ""
		if err != nil {
			why = " (" + err.Error() + ")"
		}
		r.unjudge("ATTESTATION", convWhyUnreadable, "the write ledger "+ledger+" attests no pass"+why+", and the counts a merge takes off are believed only from bytes it wrote that history still holds")
		if rows, err = r.attestStream(data); err != nil {
			return a, err
		}
	}
	var differ []string
	var at []int
	for i, row := range rows {
		if !a.Unread || row.Status == seal.AttestDiffers {
			a.Status[i] = row.Status
		}
		if row.Status != seal.AttestDiffers {
			continue
		}
		differ = append(differ, r.ord.Files[i])
		at = append(at, i)
		if !row.HasRow {
			continue
		}
		data, ok, err := convRecover(r.w, r.ord.Files[i], row.Row.SHA256)
		if err != nil && !convBlind(r.w) {
			return a, err
		}
		if ok {
			// Only the counts of these bytes are read, so its other values are not asked about.
			bad, _ := convBadBytes(data, mergeAdvBlockOpen, mergeAdvBlockClose)
			if bad != "" {
				bad += convNotUTF8
			}
			a.Recovered[i] = convRecovered{Crit: ConvSeverityCount(data, "CRITICAL"), Major: ConvSeverityCount(data, "MAJOR"), H: convHeaderRead(data), BadLine: bad}
		}
	}
	if len(differ) > 0 {
		counts, err := MergeAdvBodyCounts(r.w, differ)
		if err != nil {
			return a, err
		}
		for k, c := range counts {
			a.Body[at[k]] = c
		}
	}
	return a, nil
}

// attestStream says per pass whether its bytes are those of the merge's newest row, in a ledger that is not one
// JSON object a line. A ledger that is a run of JSON values is read as that run. Any other is read line by
// line: a line that is no run of JSON values gives no row, and when such a line names a pass the ledger cannot
// be read for it, which is an error. No answer when a pass's directory is gone.
func (r *convRun) attestStream(ledger []byte) ([]seal.Attest, error) {
	rows, ok := convLedgerStream(ledger)
	var lost [][]byte
	if !ok {
		rows, lost = convLedgerLines(ledger)
	}
	place := func(dir string) (string, error) {
		at, err := mergePhysical(r.w, dir)
		if err != nil {
			err = fmt.Errorf("the directory %s cannot be held against the write ledger: %w", base.ShownName(dir), err)
		}
		return at, err
	}
	top, err := place(r.stateDir + "/")
	if mergePathGone(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := make([]seal.Attest, len(r.ord.Files))
	for i, f := range r.ord.Files {
		out[i] = seal.Attest{File: f, Status: seal.AttestNone}
		dir, err := place(convDir(f) + "/")
		if mergePathGone(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		rel := strings.TrimPrefix(dir+"/", top+"/")
		sha, has := rows[convBase(r.stateDir)+"/"+rel+convBase(f)]
		if convLedgerNames(lost, convBase(f)) {
			return nil, fmt.Errorf("the write ledger %s holds a line that cannot be read and names %s; repair the ledger so that each line is one JSON object", base.ShownName(convLedger(r.stateDir)), base.ShownName(convBase(f)))
		}
		if !has {
			continue
		}
		out[i].HasRow, out[i].Row.SHA256, out[i].Status = true, sha, seal.AttestDiffers
		if data, err := r.w.FS.ReadFile(f); err == nil && convSha(data) == sha {
			out[i].Status = seal.AttestAttested
		}
	}
	return out, nil
}

// convOr is s, or other when s is empty.
func convOr(s, other string) string {
	if s == "" {
		return other
	}
	return s
}

// convNumGreater says whether the number n is above the digit string s.
func convNumGreater(n int, s string) bool { return convNumLess(s, convItoa(n)) }

func convItoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

// readPasses reads every pass of the ordered series and settles its counts against the attestation. An error
// names a pass or a ledger that cannot be read: the rule could not run.
func (r *convRun) readPasses() error {
	if len(r.ord.Files) > 0 {
		r.stateDir = convStateDir(r.ord.Files[0])
	}
	att, err := r.attest()
	if err != nil && convBlind(r.w) {
		att, err = convAttest{Status: slices.Repeat([]string{seal.AttestNone}, len(r.ord.Files))}, nil
	}
	if err != nil {
		return err
	}
	prov, provShape := false, false
	for i, f := range r.ord.Files {
		data, err := r.w.FS.ReadFile(f)
		if err != nil {
			return err
		}
		p := convPass{File: f, Data: data, Key: r.ord.Keys[i], Num: convBare(r.ord.Keys[i]), Att: att.Status[i], Unsure: att.Unread}
		p.RawVerdict = ConvBlockField(data, "verdict")
		p.Verdict = convNormalizeVerdict(p.RawVerdict)
		crit, major := ConvSeverityCount(data, "CRITICAL"), ConvSeverityCount(data, "MAJOR")
		h := convHeaderRead(data)
		underived := convOr(h.Underived, "0")
		p.RepairLine = convOr(h.Repair, "-")
		p.HasRepair = h.HasRepair && h.Merged
		repair := "0"
		if h.Repair != "" && h.Merged {
			repair = h.Repair
		}
		p.SaidUnderived, p.SaidRepair = underived, repair
		badLine, badBody := convBadPass(data)
		if r.full() {
			p.BadBody = badBody
		}
		merged, measure, paired := h.Merged, convOr(h.Measure, "-"), h.Paired
		if !merged {
			paired = "0"
		}
		if att.Unread && h.Merged && p.Att == seal.AttestNone {
			if underived != "0" || repair != "0" {
				r.say("NOTE (ATTESTATION): %s cannot be held against the write ledger %s, for the reason given above, so its findings_major_underived=%s and findings_major_repair_introduced=%s are not believed and read 0: every MAJOR blocks. Fix: lift that reason; a ledger holds one JSON object on each line.", f, convLedger(r.stateDir), underived, repair)
			}
			underived, repair, paired = "0", "0", "0"
		}
		if p.Att == seal.AttestNone && h.Merged && convNumAtLeast(p.Key, 2) && (underived != "0" || repair != "0") {
			opened := convNumHuge(p.Key) // no opening can be asked for such a pass, so its discounts are not believed
			if r.stateDir != "" && !opened {
				if convBlind(r.w) { // looked at one by one, so that a directory that cannot be listed holds them
					for _, k := range r.ord.Keys[:i+1] {
						_, _ = r.w.FS.Stat(convDir(f) + "/shards/" + convStem(convBase(f)) + "-p" + convBare(k))
					}
				}
				if _, opened, err = base.EraOpenRead(r.w, convDir(f), convStem(convBase(f)), convOr(p.Num, "0")); err != nil {
					return fmt.Errorf("the opening of the series of %s cannot be read: %w", base.ShownName(f), err)
				}
			}
			if opened {
				r.say("NOTE (ATTESTATION): %s has no row of the merge in a readable write ledger, and its series opened under the era token, where the merge writes one for every pass it writes; its findings_major_underived=%s and findings_major_repair_introduced=%s are not believed and read 0: every MAJOR blocks. Fix: move the file aside and merge the pass again from its shards with `ai-dlc %s`.", f, underived, repair, MergeAdversarialVerb)
				underived, repair = "0", "0"
			} else {
				r.unjudge("ATTESTATION", convWhyUnattested, f+" has no row of the merge in the write ledger (merged before the merge wrote one, or no ledger), so its findings_major_underived="+underived+" and findings_major_repair_introduced="+repair+" are believed as recorded")
			}
		}
		if p.Att == seal.AttestDiffers {
			rec, has := att.Recovered[i]
			if has {
				r.say("NOTE (ATTESTATION): %s is not attested (the merge's newest row for it records other bytes); those bytes were recovered from history and their header counts are read: findings_critical=%s findings_major=%s findings_major_underived=%s findings_major_repair_introduced=%s.", f, convOr(rec.Crit, "-"), convOr(rec.Major, "-"), convOr(rec.H.Underived, "-"), convOr(rec.H.Repair, "-"))
				crit, major = rec.Crit, rec.Major
				badLine = convOr(badLine, rec.BadLine)
				underived, repair = convOr(rec.H.Underived, "0"), convOr(rec.H.Repair, "0")
				if !rec.H.Merged {
					underived, repair = "0", "0"
				}
				merged, measure, paired = rec.H.Merged, convOr(rec.H.Measure, "-"), rec.H.Paired
				if !merged {
					paired = "0"
				}
			} else {
				if underived != "0" || repair != "0" {
					r.say("NOTE (ATTESTATION): %s is not attested (the merge's newest row for it in the write ledger records other bytes), so its findings_major_underived=%s and findings_major_repair_introduced=%s are not believed and read 0: every MAJOR blocks. Fix: move the file aside and merge the pass again from its shards with `ai-dlc %s`, or restore the bytes the merge wrote.", f, underived, repair, MergeAdversarialVerb)
				}
				underived, repair, paired = "0", "0", "0"
			}
			if body, ok := att.Body[i]; ok {
				bc, bm := body.Critical, body.Major
				// The body heads each paired CRITICAL twice.
				if !convNumLess(convItoa(bc), paired) {
					bc -= convAtoi(paired)
				}
				if (crit != "" && convNumGreater(bc, crit)) || (major != "" && convNumGreater(bm, major)) {
					r.say("NOTE (ATTESTATION): %s is not attested and its body heads %d CRITICAL / %d MAJOR findings, more than its header's findings_critical=%s / findings_major=%s; the larger counts are read.", f, bc, bm, crit, major)
					if crit != "" && convNumGreater(bc, crit) {
						crit = convItoa(bc)
					}
					if major != "" && convNumGreater(bm, major) {
						major = convItoa(bm)
					}
				}
			}
		}
		if badLine != "" {
			crit, major, p.BadLine = "", "", badLine
		}
		p.Crit, p.Major, p.Underived, p.Repair = crit, major, underived, repair
		p.Merged, p.Measure, p.Paired = merged, measure, paired
		p.Blocking, _ = ConvBlockingMajor(major, underived, repair)
		p.At = ConvBlockField(data, "invoked_at")
		p.Sha = convShaKey(ConvBlockField(data, "artifact_sha"))
		p.Resolves = ConvBlockField(data, "resolves_divergence")
		prov, provShape = false, false
		if is, _ := ConvProvisionalPass(ConvMajorExitCeiling, ConvPassHeader{Merged: merged, Attestation: convAttested, Measure: measure, Verdict: p.Verdict, Critical: crit, Major: major, Underived: underived, Repair: repair}); is {
			provShape = true
			prov = p.Att == seal.AttestAttested
		}
		p.Prov, p.ProvShape = prov, provShape
		r.passes = append(r.passes, p)
		if r.full() {
			r.say("  %s", f)
			r.say("    verdict=%s critical=%s major=%s", convOr(p.Verdict, "<none>"), convOr(crit, "<unparseable>"), convOr(major, "<unparseable>"))
		}
	}
	return nil
}

// convAtoi is the number a short digit string writes; a string too long to count is the largest number.
func convAtoi(s string) int {
	s = strings.TrimLeft(s, "0")
	if len(s) > 9 {
		return 1<<31 - 1
	}
	n := 0
	for i := 0; i < len(s); i++ {
		n = n*10 + int(s[i]-'0')
	}
	return n
}
