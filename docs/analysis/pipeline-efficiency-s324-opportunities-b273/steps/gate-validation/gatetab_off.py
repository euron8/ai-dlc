import json,collections,re,sys
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/outoff.yzxEqK/'
P='/Users/n8/.claude/projects/-Users-n8-git-graph/'
wins=[]
for l in open(O+'segs.jsonl'):
    r=json.loads(l)
    if r['kind']=='lead' and r['sprint'] in (321,322,323,324) and r['step'].startswith('gate-validation[') and 'implementation' not in r['step']:
        wins.append(r)
wins.sort(key=lambda r:(r['sprint'],r['first']))
PAT=re.compile(r'(gate-validation\.md|_gate-procedures\.md|extensions/checks/[^/]+\.md)$')
cache={}
def load(u):
    if u in cache: return cache[u]
    rows=[]
    for l in open(P+u+'.jsonl'):
        try: rows.append(json.loads(l))
        except: pass
    cache[u]=rows; return rows
out=[]
for w in wins:
    rows=load(w['unit']); a,b=w['first'],w['last']
    calls=0; tu=0; comp=0; rd=0; rdn=0; bash=0; gt=0; vcalls=0
    uses={}
    ids=set()
    for r in rows:
        ts=r.get('timestamp','')
        if not(a<=ts<=b): continue
        if r.get('isCompactSummary'): comp+=1
        m=r.get('message') or {}
        if r.get('type')=='assistant':
            mid=m.get('id') or r.get('uuid')
            ids.add(mid)
        c=m.get('content')
        if not isinstance(c,list): continue
        for x in c:
            if x.get('type')=='tool_use':
                tu+=1
                nm=x['name']
                if nm=='Bash':
                    bash+=1
                    cmd=x['input'].get('command','')
                    if 'gate-transition' in cmd: gt+=1
                    if re.search(r'validate-[a-z0-9-]+\.sh',cmd): vcalls+=1
                if nm=='Read':
                    fp=x['input'].get('file_path','')
                    if PAT.search(fp): uses[x['id']]=1
            elif x.get('type')=='tool_result' and x.get('tool_use_id') in uses:
                cc=x.get('content'); n=len(cc) if isinstance(cc,str) else sum(len(y.get('text','')) for y in cc if isinstance(y,dict))
                rd+=n; rdn+=1
    out.append((w['sprint'],w['step'][16:-1],a[5:16],b[5:16],round(w['active']/60,1),round(w['op_wait']/60,1),round(w['agent_wait']/60,1),len(ids),tu,bash,gt,vcalls,comp,w['compactions'],rdn,rd//1000))
print('sprint gate first last active_min opwait_min agentwait_min asst_calls tool_uses bash gate-transition-calls validate-calls compact(isCompactSummary) compact(seg) gatefile_reads gatefile_KB')
for o in out: print(*o)
tot=collections.defaultdict(lambda:[0,0,0,0,0])
for o in out:
    t=tot[o[0]]; t[0]+=o[4]; t[1]+=o[7]; t[2]+=o[13]; t[3]+=o[8]; t[4]+=o[15]
print('TOT sprint active_min asst_calls compact tool_uses KB')
for k in sorted(tot): print(k,[round(v,1) for v in tot[k]])
