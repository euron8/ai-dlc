import json,datetime
P='/Users/n8/.claude/projects/-Users-n8-git-graph/6192971c-cdf7-4e74-b787-e8870e102d5b.jsonl'
def p(s): return datetime.datetime.fromisoformat(s.replace('Z','+00:00'))
ev=[]
with open(P) as f:
    for l in f:
        d=json.loads(l)
        if d.get('type') in('assistant','user') and 'timestamp' in d:
            n=0
            if d['type']=='assistant' and isinstance(d['message'].get('content'),list):
                n=sum(1 for b in d['message']['content'] if b.get('type')=='tool_use')
            ev.append((d['timestamp'],d['type'],n))
ev.sort()
W=[('0 setup+analyst+chain','15:58','16:39'),('2 readiness+fold','16:39','17:10'),('3 party brief+seats','17:10','17:26'),('4 party repair','17:26','18:10'),
('6 elicitation','18:10','18:34'),('7 elic repair','18:34','18:52'),('9 adv p1','18:52','19:03'),('10 p1 repair','19:03','19:16'),('11 adv p2+repair','19:16','19:38'),
('11c adv p3','19:38','19:49'),('cap ask','19:49','20:09'),('p3 repair+p4','20:09','20:22'),('G1 gate p1','20:22','20:56'),('G2','20:56','21:18'),('G3','21:18','21:36'),('G4','21:36','21:59'),('G5 (incl 46m ask)','21:59','22:59'),('G6 close','22:59','23:16')]
tot=0
for n,a,b in W:
    lo='2026-11-23T'+a; hi='2026-11-23T'+b
    sel=[e for e in ev if lo<=e[0][:16]<hi]
    act=0;prev=None
    for e in sel:
        if prev:
            g=(p(e[0])-p(prev)).total_seconds()
            if g<=300: act+=g
        prev=e[0]
    calls=sum(e[2] for e in sel)
    wall=(p('2026-11-23T'+b+':00Z')-p('2026-11-23T'+a+':00Z')).total_seconds()
    print(f"{n:22} wall {wall/60:5.1f}  lead-active {act/60:5.1f}  idle {(wall-act)/60:5.1f}  tool_calls {calls}")
    tot+=act
print('active total',tot/60)
