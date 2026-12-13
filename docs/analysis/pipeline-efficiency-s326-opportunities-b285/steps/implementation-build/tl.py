import json,re
from datetime import datetime,timezone
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
def T(s): return datetime.strptime(s[:19],'%Y-%m-%dT%H:%M:%S').replace(tzinfo=timezone.utc)
rs=[json.loads(l) for l in open(O+'spawns.jsonl')]
merge={325:{k:'2026-12-06T09:2'+'9' for k in []}}
M325={'1.1':'12-06T09:28:37','1.2':'12-06T09:28:46','1.3':'12-06T09:28:51','2.1':'12-06T09:28:54','2.2':'12-06T09:29:01','2.3':'12-06T09:29:04','3.1':'12-06T09:29:08','3.2':'12-06T09:24:39','3.3':'12-06T09:24:39','3.4':'12-06T09:29:11'}
M326={'1.1':'12-11T04:15:45','1.2':'12-11T03:57:57','1.4':'12-11T04:56:27','1.5':'12-11T10:28:30','1.6':'12-11T06:44:35','1.7':'12-11T09:04:37','1.8':'12-11T12:41:02','1.9':'12-11T21:58:46','1.10':'12-11T21:59:01'}
for SP,M in ((325,M325),(326,M326)):
    st={}
    for r in rs:
        if r['sprint']!=SP or not('implementation' in r['step'] or 'bug-investigation' in r['step']): continue
        d=re.sub(r'(?i)s?%d[- ]'%SP,'',r['description'])
        m=re.search(r'(?<![\d.])(\d)[.-](\d{1,2})(?![\d.])',d)
        if not m or r['role'] in('adversary','analyst','remediator','gate-adjudicator','pm-escalated','architect'): continue
        k=m.group(1)+'.'+m.group(2); st.setdefault(k,[]).append(r)
    t0=min(T(r['start']) for v in st.values() for r in v if r['role'] in('dev','dev-escalated'))
    print('== s%d  t0(first dev dispatch) %s'%(SP,t0.isoformat()[5:16]))
    print('story  disp_h  devend_h  g1first_h  lastcodeseat_end_h  merge_h  | waits: devend->g1first, lastend->merge')
    for k in sorted(st,key=lambda k:tuple(int(a) for a in k.split('.'))):
        v=st[k]; dev=[r for r in v if r['role'] in('dev','dev-escalated')]
        if not dev: continue
        h=lambda t:(t-t0).total_seconds()/3600
        disp=min(T(r['start']) for r in dev); de=min(T(r['end']) for r in dev if True)
        g=[T(r['start']) for r in v if r['role'] in('code-reviewer','code-reviewer-escalated','qa')]
        g1=min(g) if g else None
        last=max(T(r['end']) for r in v if r['role'] in('dev','dev-escalated','code-reviewer','code-reviewer-escalated','qa','pre-reviewer'))
        mg=T('2026-'+M[k]) if k in M else None
        print(k.ljust(5),'%6.1f'%h(disp),'%8.1f'%h(de),'%9.1f'%(h(g1) if g1 else float('nan')),'%14.1f'%h(last),'%9.1f'%(h(mg) if mg else float('nan')))
