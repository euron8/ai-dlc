import json,os,glob
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
sp=[json.loads(l) for l in open(O+'spawns.jsonl')]
inw=[x for x in sp if x['sess']=='02774920' and '2026-11-23T12:08'<=x['start']<='2026-11-23T12:36']
print('spawns.jsonl in window 12:08-12:36:',len(inw))
for x in inw: print(x['start'][11:16],x['step'],x['role'],x['description'][:50],x['minutes'])
D=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/02774920-7a5f-42fc-bc47-c4fc97db1c6f/subagents/')
fs=sorted(glob.glob(D+'*.jsonl'))
print('subagent files',len(fs))
n=0
for f in fs:
    with open(f) as fh:
        for l in fh:
            try:o=json.loads(l)
            except: continue
            ts=o.get('timestamp')
            if ts:
                if '2026-11-23T12:08'<=ts<='2026-11-23T12:36':
                    n+=1; print(os.path.basename(f)[:24],ts[11:19],os.path.getsize(f))
                break
print('files first-ts in window',n)
ids=set(x['unit'] for x in sp)
miss=[os.path.basename(f)[:-6] for f in fs if os.path.basename(f)[:-6] not in ids]
print('subagent files not in spawns.jsonl:',len(miss),miss[:5])
