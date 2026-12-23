"""s327 calendar 2026-12-12T19:47Z..pin from lead transcript records.
Each gap between consecutive records of a session is labelled: ask (inside an AskUserQuestion), handoff (gap
ended by /restart or /ai-dlc resume), active (<=300 s), oper (ended by another human prompt), agent (other >300 s).
Sessions are unioned by priority active>agent>ask>oper>handoff; uncovered time = between sessions.
Outputs totals, per round window, and pipeline-free calendar days."""
import json,glob,os,datetime as dt,collections
D=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
def ts(s): return dt.datetime.fromisoformat(s.replace('Z','+00:00')).timestamp()
W0=ts('2026-12-12T19:47:00Z'); W1=ts('2026-12-23T06:00:00Z')
PIPE={'fb59fa3a','4eb4a9a3','3616ea71','41f7cec6','e295338f'}
PRI={'active':5,'agent':4,'ask':3,'oper':2,'handoff':1}
ivs=[]
for f in glob.glob(D+'*.jsonl'):
    sid=os.path.basename(f)[:8]; R=[]; asks={}; asked=[]
    for l in open(f):
        try: r=json.loads(l)
        except: continue
        if not r.get('timestamp') or r.get('type') not in ('user','assistant','system','queue-operation'): continue
        t=ts(r['timestamp'])
        if not W0<=t<W1: continue
        c=(r.get('message') or {}).get('content'); s=c if isinstance(c,str) else ''
        if isinstance(c,list):
            for b in c:
                if isinstance(b,dict):
                    if b.get('type')=='tool_use' and b.get('name')=='AskUserQuestion': asks[b['id']]=t
                    if b.get('type')=='tool_result' and b.get('tool_use_id') in asks and not b.get('is_error'):
                        asked.append((asks[b['tool_use_id']],t))
                    if b.get('type')=='text': s+=b.get('text','')
        if r['type']=='system': s=str(r.get('content') or '')
        human = r['type']=='user' and not r.get('isMeta') and not r.get('isCompactSummary') and isinstance(c,str) and '<task-notification>' not in s and '<teammate-message' not in s
        cmd = '<command-name>/restart' in s or ('<command-name>/ai-dlc<' in s and 'resume' in s)
        R.append((t,human,cmd))
    hi=None
    for t,human,cmd in R:
        if hi is not None and t>hi:
            g=t-hi
            if any(a<=hi+1 and t<=b+1 for a,b in asked): k='ask'
            elif cmd: k='handoff'
            elif g<=300: k='active'
            elif human: k='oper'
            else: k='agent'
            ivs.append((hi,t,k,sid))
        hi=t if hi is None else max(hi,t)
def union(sel,a,b):
    ev=sorted({a,b}|{x for i in sel for x in i[:2] if a<x<b})
    out=collections.Counter()
    for x,y in zip(ev,ev[1:]):
        m=(x+y)/2; ks=[i[2] for i in sel if i[0]<=m<i[1]]
        out[max(ks,key=PRI.get) if ks else 'nosession']+=(y-x)/3600
    return out
def fmt(c): return ' '.join('%s=%.1f'%(k,c[k]) for k in ['active','agent','ask','oper','handoff','nosession'])+' tot=%.1f'%sum(c.values())
P=[i for i in ivs if i[3] in PIPE]; U=[i for i in ivs if i[3] not in PIPE]
print('ALL   ',fmt(union(ivs,W0,W1)))
print('PIPE  ',fmt(union(P,W0,W1)))
print('UPDATE',fmt(union(U,W0,W1)))
print('\n# per update session')
for s in sorted({i[3] for i in U}):
    x=[i for i in U if i[3]==s]; a=min(i[0] for i in x); b=max(i[1] for i in x); c=union(x,a,b)
    f=lambda t:dt.datetime.fromtimestamp(t,dt.timezone.utc).strftime('%m-%d %H:%M')
    print(s,f(a),f(b),'insess=%.2f ask=%.2f oper=%.2f'%(c['active']+c['agent'],c['ask'],c['oper']))
print('\n# UTC day: pipeline active+agent h | update active+agent h | pipeline operator-wait h')
d=dt.datetime(2026,12,12,tzinfo=dt.timezone.utc)
while d.timestamp()<W1:
    a=max(W0,d.timestamp()); b=min(W1,d.timestamp()+86400); p=union(P,a,b); u=union(U,a,b)
    print(d.strftime('%m-%d'),'pipe %.2f upd %.2f opwait %.2f'%(p['active']+p['agent'],u['active']+u['agent'],p['ask']+p['oper'])); d+=dt.timedelta(1)
def T(s): return ts('2026-12-'+s[:2]+'T'+s[3:]+':00Z')
print('\n# rounds')
bounds=[('CO draft(route..draft commit)','13 06:59','13 07:31'),('CO party','13 07:31','13 07:42'),('CO party repair+adjud','13 07:42','13 10:36'),('CO elicitation','13 10:36','13 11:15'),('CO adv p1','13 11:15','13 11:38'),('CO adv p2 (MET)','13 11:38','13 11:58'),('CO gate (first+PASS)','13 11:58','13 13:16'),
('REQ digest+author','13 13:16','13 14:04'),('REQ party+repair','13 14:04','13 17:13'),('REQ elicit+repair','13 17:13','13 17:58'),('REQ p1','13 17:58','13 20:28'),('REQ p2','13 20:28','13 21:14'),('REQ p3 (cap)','13 21:14','13 21:53'),('REQ p3 cap ruling+p4','13 21:53','13 23:53'),('REQ p4 CUT','13 23:53','14 23:09'),('REQ p5 (DIVERGENT)','14 23:09','14 23:29'),('REQ p5 CUT','14 23:29','15 12:41'),('REQ p5 CUT record fixes','15 12:41','15 13:11'),('REQ p6','15 13:11','15 13:36'),('REQ p6 CUT','15 13:36','15 14:21'),('REQ p7 (MET)+repair','15 14:21','15 15:09'),
('ARCH party+repair','15 15:09','15 17:05'),('ARCH elicit+repair','15 17:05','15 17:42'),('ARCH p1+repair','15 17:42','15 18:52'),('ARCH p2+repair','15 18:52','15 19:38'),('ARCH p3+J3 (MET)','15 19:38','15 20:04'),('ARCH changelog+gate','15 20:04','15 21:14'),
('ST stories+party+repair','15 21:14','15 22:42'),('ST elicit+repair','15 22:42','15 23:41'),('ST p1','15 23:41','15 23:54'),('ST p1 repair','15 23:54','16 00:15'),('ST p2 (merge dead)','16 00:15','16 00:52'),('ST test strategy+spec join','16 00:52','16 01:26'),('ST wait: restart ruling','16 01:26','17 02:19'),('ST p3 (merged, cap)','17 02:19','18 04:36'),('ST p3 ruling+repair','18 04:36','18 19:57'),('ST p4 verify','18 19:57','20 22:35'),('ST p4 repair','20 22:35','20 22:56'),('ST p5 (DIVERGENT)','20 22:56','20 23:40'),('ST p5 ruling+handoffs+repair','20 23:40','22 11:10'),('ST p6 (NOT_MET)','22 11:10','22 11:36'),('ST p6 ruling+repair','22 11:36','22 14:41'),('ST p7 (NOT_MET)','22 14:41','22 15:00'),('ST p7 repair','22 15:00','22 15:18')]
for n,a,b in bounds:
    c=union(P,T(a),T(b))
    print('%-32s %s -> %s cal=%.2f insess=%.2f (act %.2f ag %.2f) opwait=%.2f idle=%.2f'%(n,a,b,(T(b)-T(a))/3600,c['active']+c['agent'],c['active'],c['agent'],c['ask']+c['oper'],c['handoff']+c['nosession']))
