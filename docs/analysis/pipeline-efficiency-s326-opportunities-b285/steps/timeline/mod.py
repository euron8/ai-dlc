import json,glob,os,collections,sys
P=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
U=[json.loads(l) for l in open('../out/units.jsonl')]
for sp in (325,326):
  print('== sprint',sp)
  for u in sorted([u for u in U if u['sprint']==sp and u['kind']=='lead'],key=lambda u:u['first']):
    f=P+u['unit']+'.jsonl'
    runs=[];cnt=collections.Counter()
    for l in open(f):
        try:d=json.loads(l)
        except:continue
        if d.get('type')=='assistant' and 'message' in d:
            m=d['message'].get('model'); t=d.get('timestamp')
            if not m or m=='<synthetic>':continue
            cnt[m]+=1
            if not runs or runs[-1][0]!=m: runs.append([m,t,t])
            else: runs[-1][2]=t
    print(u['unit'][:8],u['first'][5:16],u['last'][5:16],dict(cnt))
    if len(runs)>1: print('   switches:',[(r[0],r[1][5:16],r[2][5:16]) for r in runs][:12],'nruns',len(runs))
