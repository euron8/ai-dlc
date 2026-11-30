import json,re,glob,collections,subprocess
from datetime import datetime,timezone
D='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-impl-build.xdj9Ov/'
def T(s): return datetime.strptime(s[:19],'%Y-%m-%dT%H:%M:%S').replace(tzinfo=timezone.utc)
rows=[]
for f in sorted(glob.glob(D+'lead_*.jsonl')):
    s=f.split('lead_')[1][:8]
    for l in open(f):
        r=json.loads(l); r['sess']=s; rows.append(r)
rows.sort(key=lambda r:r.get('ts',''))
ag=[r for r in rows if r.get('name')=='Agent' and not r.get('err')]
print(len(ag),'agent calls ok;', len([r for r in rows if r.get('name')=='Agent' and r.get('err')]),'errored')
st=collections.defaultdict(lambda:collections.defaultdict(list))
for r in ag:
    d=(r.get('desc') or '')
    m=re.search(r'(?<![\d.])(\d)[.-](\d)(?![\d.])',re.sub(r's?324[- ]','',d))
    if not m: continue
    s=m.group(1)+'.'+m.group(2)
    st[s][r['subtype']].append(r['ts'])
for s in sorted(st):
    print(s, {k:(v[0][5:16],len(v)) for k,v in st[s].items()})
json.dump({s:{k:v for k,v in d.items()} for s,d in st.items()},open(D+'story_agent_calls.json','w'))
