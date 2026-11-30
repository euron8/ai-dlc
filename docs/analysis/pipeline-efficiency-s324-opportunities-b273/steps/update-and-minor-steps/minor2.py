import json,os,glob,re
S='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
P='/Users/n8/.claude/projects/-Users-n8-git-graph/'
U=[json.loads(l) for l in open(S+'units.jsonl')]
rx=re.compile(r'steps/(discovery|bug-investigation|artifact-consolidation|doc-reconciliation)\.md')
sess=sorted({u['sess'] for u in U if u['kind']=='lead' and u['sprint']==324})
for s in sess:
    for f in glob.glob(P+s+'*.jsonl')+glob.glob(P+s+'*/subagents/*.jsonl'):
        for l in open(f):
            try: d=json.loads(l)
            except: continue
            m=d.get('message')
            if not isinstance(m,dict) or not isinstance(m.get('content'),list): continue
            for b in m['content']:
                if isinstance(b,dict) and b.get('type')=='tool_use':
                    inp=json.dumps(b.get('input',{}))
                    mm=rx.search(inp)
                    if mm:
                        print(s[:8],'sub' if '/subagents/' in f else 'lead',d.get('timestamp','')[:16],b['name'],inp[:260].replace('\\n',' '))
