import json,glob,os,re,collections,sys
root=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
# (label, prev sprint, window start, window end, exclude none)
W=[('s325 reading s324 outputs','324','2026-11-29T22:01:03','2026-12-07T22:29:54'),
   ('s326 reading s325 outputs (before s326 retro)','325','2026-12-08T00:28:01','2026-12-12T17:42:48'),
   ('s326 retro reading s325 outputs','325','2026-12-12T17:42:48','2026-12-12T19:46:46'),
   ('s327 (open) reading s326 outputs','326','2026-12-12T19:46:47','2026-12-13T23:59:59')]
files=[f for f in glob.glob(root+'*.jsonl')]
for lab,prev,a,b in W:
    PATS=collections.OrderedDict([('retro doc',r'docs/retro/s%s\b'%prev),('retro-artifacts',r'retro-artifacts/s%s'%prev),('party transcript',r'party-mode-transcripts/s%s'%prev),('next-inputs',r'next-inputs'),('handoff prompt/continuation',r'next-sprint-prompt|retro-handoff'),('push-candidate-ledger',r'push-candidate-ledger'),('audit-anchors',r'audit-anchors')])
    q=re.compile('|'.join(PATS.values()))
    hits={k:collections.Counter() for k in PATS}
    for f in files:
        uses={};res={}
        sid=os.path.basename(f)[:8]
        for l in open(f):
            if '"tool_use' not in l and '"tool_result' not in l: continue
            try:d=json.loads(l)
            except:continue
            ts=d.get('timestamp','')[:19]
            if not(a<=ts<=b) : continue
            c=(d.get('message') or {}).get('content')
            if not isinstance(c,list):continue
            for x in c:
                if not isinstance(x,dict):continue
                if x.get('type')=='tool_use':
                    s=json.dumps(x.get('input',{}))
                    if q.search(s) and x['name'] not in('Write','Edit'): uses[x['id']]=s
                elif x.get('type')=='tool_result': res[x['tool_use_id']]=bool(x.get('is_error'))
        for i,s in uses.items():
            if i in res and not res[i]:
                for k,rx in PATS.items():
                    if re.search(rx,s): hits[k][sid]+=1
    print('==',lab)
    for k in PATS: print('  %-28s total %3d sessions %d %s'%(k,sum(hits[k].values()),len(hits[k]),dict(hits[k]) if sum(hits[k].values())<40 else ''))
