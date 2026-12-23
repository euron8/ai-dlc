import json, glob, os, collections, re, statistics as st
S='/private/tmp/claude-501/s/993211726063/scratchpad/out/'
sp=[json.loads(l) for l in open(S+'spawns.jsonl')]
W={'p1':('12-15T23:43','12-15T23:45'),'p2':('12-16T00:17','12-16T00:20'),'p3':('12-17T02:18','12-17T02:25'),'p4':('12-18T19:59','12-18T20:05'),'p5':('12-20T23:00','12-20T23:40'),'p6':('12-22T11:10','12-22T11:34'),'p7':('12-22T14:40','12-22T15:00')}
def files(a):
    f=glob.glob(os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/*/subagents/%s.jsonl'%a['unit']))[0]
    first=None;use={};rd=collections.Counter()
    for l in open(f):
        d=json.loads(l);m=d.get('message') or {};c=m.get('content')
        u=m.get('usage')
        if first is None and u: first=u.get('input_tokens',0)+u.get('cache_read_input_tokens',0)+u.get('cache_creation_input_tokens',0)
        if isinstance(c,list):
            for b in c:
                if not isinstance(b,dict):continue
                if b.get('type')=='tool_use' and b['name']=='Read': use[b['id']]=b['input'].get('file_path','')
                if b.get('type')=='tool_result' and b.get('tool_use_id') in use and not b.get('is_error'):
                    r=b.get('content');r=r if isinstance(r,str) else ' '.join(x.get('text','') for x in r if isinstance(x,dict))
                    p=use[b['tool_use_id']]
                    k='own/other story' if '/stories/' in p else 'SPEC' if '/specs/' in p and 'SPINE' not in p else 'spine' if 'SPINE' in p else 'architecture' if 'architecture' in p and 'docs/' in p else 'prior passes/repairs' if re.search(r'stories-(adversarial|repair|serial|resolution)|/rounds/|/shards/',p) else 'rules/roles' if '.claude/' in p else 'other'
                    rd[k]+=len(r)
    return first,rd
for k,(a0,a1) in W.items():
    c=[a for a in sp if a['sprint']==327 and a0<=a['start'][5:16]<=a1 and a['role'] in('adversary',) ]
    part=[a for a in c if 'cross' not in a['description'].lower()]; cr=[a for a in c if 'cross' in a['description'].lower()]
    agg=collections.Counter();fi=[]
    for a in c:
        f,rd=files(a);fi.append(f);agg.update(rd)
    n=len(c)
    print(k,'n=%d part$=%.1f (mean %.2f) cross$=%.1f firstctx=%dk calls=%.0f tok=%.1fM'%(n,sum(a['usd'] for a in part),sum(a['usd'] for a in part)/len(part),sum(a['usd'] for a in cr),st.median(fi)/1000,st.mean([a['calls'] for a in c]),sum(a['tok'] for a in c)/1e6),
      'readKB/shard',{kk:round(v/n/1024) for kk,v in agg.most_common()})
