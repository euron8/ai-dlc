import json,re,datetime
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
def p(s): return datetime.datetime.fromisoformat(s.replace('Z','+00:00'))
sp=[json.loads(l) for l in open(O+'spawns.jsonl')]
r=sorted([x for x in sp if x['sprint']==324 and '2026-11-23T16:55'<=x['start']<='2026-11-23T20:30'],key=lambda x:x['start'])
rounds=[('party repair','17:20','18:10',r'^Repair section|^Adjudicate (lane|fan-in) batch|^Apply lane|^Fan-in writer'),
('elic repair','18:30','18:52',r'^Elicitation repair|^Adjudicate (lane|fanin) b|^Lane writer|^Fanin writer'),
('p1 repair','19:00','19:16',r'^Adv repair|^Adv serial'),
('p2 repair','19:26','19:38',r'^P2 repair|^P2 serial'),
('p3 repair','20:05','20:14',r'^P3 repair|^P3 serial')]
for n,a,b,pat in rounds:
    rs=[x for x in r if re.search(pat,x['description']) and 'T'+a<=x['start'][10:16]<'T'+b]
    parts=[x for x in rs if re.search(r'^(Repair section|Elicitation repair|Adv repair part|P2 repair part|P3 repair part)',x['description'])]
    ser=[x for x in rs if x not in parts]
    t0=min(x['start'] for x in rs); pe=max(x['end'] for x in parts); se=max(x['end'] for x in rs)
    print(f"{n:14} spawns {len(rs):2} (parts {len(parts)}, serial-side {len(ser)})  start {t0[11:16]}  parts-done {pe[11:16]}  round-done {se[11:16]}  parallel {(p(pe)-p(t0)).total_seconds()/60:4.1f} min  serial tail {(p(se)-p(pe)).total_seconds()/60:4.1f} min  serial-side agent-min {sum(x['minutes'] for x in ser):5.1f} ${sum(x['usd'] for x in ser):.1f}")
