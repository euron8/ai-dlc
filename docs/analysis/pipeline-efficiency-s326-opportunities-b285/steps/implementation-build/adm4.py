import json,glob,os,sys,collections,re
H=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
res={}
for SPR in (324,325,326):
    sess=set(); meta={}
    for l in open(O+'spawns.jsonl'):
        r=json.loads(l)
        if r['sprint']==SPR: sess.add(r['sess']); meta[r['unit']]=r
    files=[]
    for s in sess:
        files+=glob.glob(H+s+'*/subagents/agent-*.jsonl')
    files+=[f for f in glob.glob(H+'*.jsonl') if f.split('/')[-1][:8] in {x[:8] for x in sess}]
    pat=re.compile(r'admission|pytest_admission|memory predicate|GiB',re.I)
    c=collections.Counter(); ctrl=0; pyt=0; n=0
    for f in files:
        for l in open(f):
            if '"tool_result"' not in l: continue
            n+=1
            if pat.search(l):
                c['admission-ish']+=1
                if 'admission: REFUSED' in l: c['REFUSED']+=1
                if 'admission: ADMITTED' in l: c['ADMITTED']+=1
                if 'scripts/pytest-admission.sh' in l or 'pytest_admission.py' in l: c['file-mention']+=1
            if 'pytest' in l and ('passed' in l and 'in ' in l): pyt+=1
    print(SPR,'files',len(files),'tool_result lines',n,dict(c),'pytest-summary-ish',pyt)
