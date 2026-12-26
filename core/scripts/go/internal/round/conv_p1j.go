package round

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// convP1JEra says whether the series opened its present cycle at pass s under the era token; why says what is
// missing. A cycle that opens above pass 1 is a restart, which its own era file must also name. An era file that
// is there and cannot be read is an error.
func (r *convRun) convP1JEra(dir string, s convJ3Subject) (word, why string, err error) {
	at := dir + "shards/" + s.ShardDir() + "/.era"
	f, err := r.convFile(at)
	if err != nil {
		return "", "", err
	}
	if mark := base.EraRestart + " " + s.Pass; s.Pass != "1" && !mergeAdvKeysCarries(f.Data, mark) {
		return convWhyPreEra, "it opens a restarted cycle, and " + at + " does not carry the line `" + mark + "`", nil
	}
	opened, ok, err := base.EraOpenRead(r.w, convDir(dir+"x"), s.Stem, s.Pass)
	if err != nil {
		return "", "", err
	}
	if !ok || convItoa(opened) != s.Pass {
		return convWhyPreEra, "the series did not open at it under the line `" + base.EraToken + "`", nil
	}
	return "", "", nil
}

// convArmP1J joins the opening pass of a carry-over series to the repair records of that pass. A series whose
// cycle did not open under the era token is not judged. The answer is non-nil only when the arm could not run.
func (r *convRun) convArmP1J() *base.Result {
	last, ok := convJ3SubjectOf(convBase(r.passes[r.convLast()].File))
	if !ok || !convP1JSeries(last.Stem) || len(r.passes) < 2 {
		return nil
	}
	p := r.passes[0]
	name := convBase(p.File)
	s, ok := convP1JOpening(name, last.Stem)
	if !ok {
		r.unjudge("P1J", convWhyAmbiguous, name+" stands first and is no pass of the series "+last.Stem+", so its opening pass is not known.")
		return nil
	}
	dir, sprint := r.convJ3Dir(r.passes[r.convLast()].File)
	word, why, err := r.convP1JEra(dir, s)
	if err != nil {
		return r.convJ3Stop("P1J", err)
	}
	if word != "" {
		r.unjudge("P1J", word, name+": "+why+".")
		return nil
	}
	read, err := r.convJ3Records(dir, s)
	if err != nil {
		return r.convJ3Stop("P1J", err)
	}
	var records []convP1JRecord
	for _, rec := range read {
		x := convP1JRecord{Rec: rec.Rec, Parts: map[int]int{}}
		for i, part := range rec.Rec.Shards {
			if rec.Rec.Header == 0 || rec.Rec.Assembled == "" || !convP1JPartFile(part.Name) {
				continue
			}
			f, err := r.convFile(dir + "shards/" + strings.TrimSuffix(rec.Name, ".md") + "/" + part.Name)
			if err != nil {
				return r.convJ3Stop("P1J", err)
			}
			if f.There {
				x.Parts[i+1] = len(mergeAdvLines(f.Data))
			}
		}
		records = append(records, x)
	}
	notarized := convJ3Notarized(ConvBlockField(p.Data, "artifact_sha"), ConvBlockField(p.Data, "part_sha"))
	keys, heads := convJ3Keys(name, p.Data, true)
	var open []string
	for _, k := range convP1JOpen(keys, convJ3KeySet(convP1JTokens(records, notarized), s.ShardDir(), sprint)) {
		open = append(open, k+" is on no linked repair entry of pass "+s.Pass)
	}
	crit := convP1JDeclared(ConvSeverityCount(p.Data, "CRITICAL"), p.Crit)
	major := convP1JDeclared(ConvSeverityCount(p.Data, "MAJOR"), p.Major)
	if n := convJ3Unkeyed(crit+major, heads, len(keys)); n > 0 {
		open = append(open, fmt.Sprintf("%d of findings_critical %d and findings_major %d have no key: under `## Findings` no `### ` heading with an id of its own names them", n, crit, major))
	}
	if len(open) == 0 {
		return nil
	}
	r.fail("P1J", p.File, name+" opened the series at pass "+s.Pass+" with CRITICAL or MAJOR findings its repair never answered: "+strings.Join(open, "; ")+
		". Fix: answer each key in "+s.Stem+"-repair-p"+s.Pass+".md or "+s.Stem+"-serial-repair-p"+s.Pass+".md with an entry whose `source:` is <shard-file>#<id> and whose disposition is `escalated`, or `repaired` under an `artifact_sha_before:` that pass "+s.Pass+" notarized or an earlier linked repair ended at.")
	return nil
}
