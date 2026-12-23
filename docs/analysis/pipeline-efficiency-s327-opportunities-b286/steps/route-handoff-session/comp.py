import json,glob,collections,re,statistics as S,datetime
R='/Users/n8/.claude/projects/-Users-n8-git-graph/'
O='/private/tmp/claude-501/s/993211726063/scratchpad/route-handoff.Ri0965/'
T=lambda s: datetime.datetime.fromisoformat(s.replace('Z','+00:00')).timestamp()
ses=[json.loads(l) for l in open(O+'ev.jsonl')]
RO=re.compile(r'^\s*(cd [^;&\n]+\s*(;|&&)\s*)?(cat|ls|head|tail|wc|grep|git (status|log|diff|branch|rev-parse|show)|date|sed -n|echo|stat|find|awk|jq|printf|\{)')
def prod(e):
    n,a=e[2],e[3]
    if n=='Agent': return True
    if n in('Edit','Write') and 'pipeline-snapshot' not in a and '/scratchpad/' not in a and '/tmp/' not in a: return True
    if n=='Bash' and not re.search(r'snapshot-update|pause|resume-preflight|compaction-log|pipeline-continuation',a) and re.search(r'git (commit|push)|gate-run|render-|wait-for-deliverable|\.sh (--merge|merge|generate|join)|dispatch',a) and not RO.match(a): return True
    return False
for sp in (324,325,326,327):
    dur=[]; trig=[]; P=[]; Pc=[]; calls=[]; cdur=[]
    per=[]
    for s in ses:
        if s['sprint']!=sp or 'ai-dlc' not in s['skills']: continue
        for l in open(glob.glob(R+s['sess']+'.jsonl')[0]):
            r=json.loads(l)
            if r.get('subtype')=='compact_boundary':
                m=r.get('compactMetadata') or {};
                if m.get('durationMs'): cdur.append(m['durationMs']/1000)
        ev=s['events']
        n=0
        for i,e in enumerate(ev):
            if e[1]!='cb': continue
            k=0;t=None
            for x in ev[i+1:]:
                if x[1]=='cb': break
                if x[1]!='tu': continue
                k+=1
                if prod(x): t=x[0]-e[0]; break
            if t is not None: P.append(t); calls.append(k)
            n+=1
        per.append((s['sess'][:8],n))
    c=[p for p in P if p<=1200]
    print('s%d cmp %d compact duration n %d med %.0fs sum %.2fh | to first productive: n %d (<=1200s %d) med %.0fs mean %.0fs sum %.2fh; calls med %s mean %.1f'%(sp,sum(n for _,n in per),len(cdur),S.median(cdur) if cdur else 0,sum(cdur)/3600,len(P),len(c),S.median(c),S.mean(c),sum(c)/3600,S.median(calls),S.mean(calls)))
    if sp==327: print(per)
