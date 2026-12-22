"""BL-538: index every executed lead Agent call and every depth-2 spawn.
Usage: index_spawns.py OUT  (writes OUT/spawns.json; honours EXTRACT_ROOT and EXTRACT_WIN_END, as the other two do)"""
import json,glob,os,re,collections,sys
R=os.environ.get('EXTRACT_ROOT') or os.path.expanduser('~/.claude/projects/-Users-n8-git-graph')
WIN_END=os.environ.get('EXTRACT_WIN_END') or '2099'
E=[(320,'2026-10-23T10:01:54','2026-10-29T23:39:19'),(321,'2026-10-29T23:39:19','2026-11-08T20:32:04'),(322,'2026-11-08T20:32:04','2026-11-12T13:45:38'),(323,'2026-11-12T13:45:38','2026-11-20T04:17:36'),(324,'2026-11-20T04:17:36','2026-11-29T22:01:02'),(325,'2026-11-29T22:01:02','2026-12-08T00:28:00'),(326,'2026-12-08T00:28:00','2026-12-12T19:46:46'),(327,'2026-12-12T19:46:46','2099')]
def sp(t):
    for n,a,b in E:
        if a<=t<b:return n
    return 0
calls=[];
def scan(path,kind,owner):
    pend={}
    for k,l in enumerate(open(path,encoding='utf-8',errors='replace'),1):
        if '"Agent"' not in l and 'tool_result' not in l and '"Task"' not in l: continue
        try:d=json.loads(l)
        except Exception:continue
        if (d.get('timestamp') or '')>WIN_END:continue
        if kind=='lead' and d.get('isSidechain'):continue
        c=(d.get('message') or {}).get('content')
        if not isinstance(c,list):continue
        for b in c:
            if not isinstance(b,dict):continue
            if b.get('type')=='tool_use' and b.get('name') in('Agent','Task'):
                i=b['input'];pend[b['id']]=dict(kind=kind,owner=owner,line=k,ts=d.get('timestamp',''),desc=i.get('description',''),type=i.get('subagent_type'),name=i.get('name'),bg=i.get('run_in_background'),prompt=i.get('prompt','')[:1500],deliv=(re.search(r'Deliverable:\s*`?([^\s`]+)',i.get('prompt','')) or [None,None])[1],plen=len(i.get('prompt','')),rd=bool(re.search(r'round[- ]dispatcher|dispatcher brief|You are the .{0,30}dispatcher',i.get('prompt','')+i.get('description',''),re.I)),id=b['id'])
            elif b.get('type')=='tool_result' and b.get('tool_use_id') in pend:
                x=pend.pop(b['tool_use_id']);r=b.get('content');r=r if isinstance(r,str) else ' '.join(q.get('text','') for q in r or [] if isinstance(q,dict))
                x['err']=bool(b.get('is_error'));x['res']=r[:500]
                tr=d.get('toolUseResult');x['agent']=tr.get('agentId') if isinstance(tr,dict) else None
                x['sprint']=sp(x['ts']);calls.append(x)
for p in glob.glob(R+'/*.jsonl'): scan(p,'lead',os.path.basename(p)[:-6])
meta={}
for m in glob.glob(R+'/*/subagents/*.meta.json'):
    try:meta[os.path.basename(m)[6:-10]]=dict(json.load(open(m)),path=m[:-10]+'.jsonl',sess=m.split('/')[-3])
    except Exception:pass
par=collections.Counter(d.get('parentAgentId') for d in meta.values() if d.get('spawnDepth')==2)
_ex={c['agent'] for c in calls if c.get('agent') and c['rd']}|set(par)
for a in _ex:
    if a in meta and os.path.exists(meta[a]['path']): scan(meta[a]['path'],'sub',a)
json.dump(dict(calls=calls,meta=meta,par=par),open(os.path.join(sys.argv[1],'spawns.json'),'w'))
L=[c for c in calls if c['kind']=='lead']
print('lead Agent calls',len(L),'errored',sum(c['err'] for c in L),'| nested',len(calls)-len(L),'errored',sum(c['err'] for c in calls if c['kind']!='lead'))
A={c['agent']:c for c in L if c['agent']}
print('depth-2 parents',len(par),'mapped to lead call',sum(a in A for a in par))
for n in range(320,328):
    x=[c for c in L if c['sprint']==n]
    print(n,'lead calls',len(x),'err',sum(c['err'] for c in x),'rd-labelled',sum(c['rd'] and not c['err'] for c in x),'rd err',sum(c['rd'] and c['err'] for c in x),'parents',sum(1 for c in x if c['agent'] in par),'both',sum(1 for c in x if c['agent'] in par and c['rd']))
print('\nERR kinds nested');
for k,v in collections.Counter((c['sprint'],re.sub(r'\d+','N',c['res'])[:110]) for c in calls if c['err'] and c['kind']!='lead').most_common(14):print(v,k)
print('ERR kinds lead')
for k,v in collections.Counter(re.sub(r'\d+','N',c['res'])[:110] for c in L if c['err']).most_common(12):print(v,k)
print('\nRD list')
for c in sorted((c for c in L if (c['rd'] or (c['agent'] in par and (meta.get(c['agent']) or {}).get('agentType')=='general-purpose')) and not c['err']),key=lambda c:c['ts']):
    print(c['sprint'],c['ts'][5:16],c['owner'][:8],c['line'],(c['agent'] or '-')[:9],'m',par.get(c['agent'],0),c['type'],'|',c['desc'][:60])
