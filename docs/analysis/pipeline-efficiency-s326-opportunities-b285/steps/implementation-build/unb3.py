import json,glob,os,re,collections
H=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
for SPR in (324,325,326):
    sess=set()
    for l in open(O+'spawns.jsonl'):
        r=json.loads(l)
        if r['sprint']==SPR: sess.add(r['sess'])
    files=[f for f in glob.glob(H+'*.jsonl') if f.split('/')[-1][:8] in {x[:8] for x in sess}]
    c=collections.Counter()
    for f in files:
        for l in open(f):
            if '"tool_result"' not in l: continue
            if re.search(r'UNBLOCKED story-\d+',l): c['UNBLOCKED story-N']+=1
            if re.search(r'AGED-HOLD story-\d+',l): c['AGED-HOLD story-N (control)']+=1
            if 'NEVERPRESENT_x9q' in l: c['never']+=1
            if re.search(r'held-stories: (OK|FAIL)',l): c['validator verdict lines']+=1
    print(SPR,len(files),'lead files',dict(c))
