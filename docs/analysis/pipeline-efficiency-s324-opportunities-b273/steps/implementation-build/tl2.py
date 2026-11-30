import json,re
from datetime import datetime,timezone
D='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-impl-build.xdj9Ov/'
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
def T(s): return datetime.strptime(s[:19],'%Y-%m-%dT%H:%M:%S').replace(tzinfo=timezone.utc)
merge={'1.1':'11-26T19:27','1.2':'11-27T02:09','1.3':'11-27T17:11','1.4':'11-28T23:49','2.1':'11-26T19:48','2.2':'11-26T21:02','2.3':'11-26T03:54','3.1':'11-25T03:59','3.2':'11-28T15:20','4.1':'11-28T23:11','5.1':'11-26T19:07','5.2':'11-26T04:58','5.3':'11-25T18:46','5.4':'11-28T23:58','5.5':'11-25T06:16','5.6':'11-26T20:38','5.7':'11-25T06:16','5.8':'11-27T17:52','5.9':'11-27T20:33'}
ac=json.load(open(D+'story_agent_calls.json'))
dev={}
for l in open(O+'spawns.jsonl'):
    r=json.loads(l)
    if r['sprint']==324 and r['role'] in('dev','dev-escalated') and r['step'] in('implementation','gate-validation[implementation]'):
        m=re.search(r'(?<![\d.])(\d)[.-](\d)(?![\d.])',re.sub(r's?324[- ]','',r['description']))
        if m:
            k=m.group(1)+'.'+m.group(2)
            if k not in dev or r['start']<dev[k]['start']: dev[k]=r
t0=T('2026-11-24T21:24:00')
def H(a,b): return (T('2026-'+b+':00')-T('2026-'+a+':00')).total_seconds()/3600
print('story  disp(UTC)   late_h  devdone  dev_min  g1first   dev->g1_h  merge   disp->merge_h  g1->merge_h')
for k in sorted(merge):
    d=dev[k]; disp=d['start'][5:16]; end=d['end'][5:16]
    g1s=[ac.get(k,{}).get(x,[''])[0] for x in ('code-reviewer','code-reviewer-escalated') if ac.get(k,{}).get(x)]
    g1=min(g1s)[5:16] if g1s else '-'
    # g1 before first dev spawn (misattributed) guard
    late=H('11-24T21:24',disp)
    dg=H(end,g1) if g1!='-' else float('nan')
    gm=H(g1,merge[k]) if g1!='-' else float('nan')
    print(k.ljust(5),disp,'%6.1f'%late,end,'%6.0f'%d['minutes'],g1,'%8.1f'%dg,merge[k],'%10.1f'%H(disp,merge[k]),'%10.1f'%gm)
