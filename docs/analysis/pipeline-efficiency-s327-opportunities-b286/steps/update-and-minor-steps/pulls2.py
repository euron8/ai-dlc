import json,os,re,collections,datetime,sys
D=os.path.dirname(os.path.abspath(__file__))
P=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
O='/private/tmp/claude-501/s/993211726063/scratchpad/out/'
HI='2026-12-23T06:00'
S=['3b0d6a60','fd75c98a','a7434904','5887f9ab','5f81c28a','27964268','7b562f0e','81b2c807','6611cc51']
def p(x): return datetime.datetime.fromisoformat(x.replace('Z','+00:00'))
import glob
files={s:glob.glob(P+s+'*.jsonl')[0] for s in S}
tl=open(D+'/timeline.txt','w')
res=[]
for s,f in files.items():
    recs=[]
    for line in open(f,errors='replace'):
        try:r=json.loads(line)
        except:continue
        if r.get('timestamp') and r['timestamp']<HI: recs.append(r)
    uses={};results={};texts=[];notes={};humans=[];usage={};models=collections.Counter()
    for r in recs:
        t=r['timestamp'];m=r.get('message') or {};c=m.get('content')
        if r.get('type')=='assistant' and m.get('usage'):
            usage[m.get('id')]=(m.get('model'),m['usage']); models[m.get('model')]+=1
        if isinstance(c,str): c=[{'type':'text','text':c}]
        if r.get('type')=='queue-operation':
            x=r.get('content') or ''
            for tid in re.findall(r'<tool-use-id>([^<]+)</tool-use-id>',x): notes.setdefault(tid,t)
        if not isinstance(c,list): continue
        for b in c:
            if not isinstance(b,dict): continue
            if b.get('type')=='tool_use': uses[b['id']]=(t,b['name'],b.get('input') or {})
            elif b.get('type')=='tool_result':
                x=b.get('content')
                if isinstance(x,list): x=' '.join(y.get('text','') for y in x if isinstance(y,dict))
                results[b['tool_use_id']]=(t,bool(b.get('is_error')),x or '')
            elif b.get('type')=='text':
                if r.get('type')=='user' and not r.get('isMeta'):
                    for tid in re.findall(r'<tool-use-id>([^<]+)</tool-use-id>',b['text']): notes.setdefault(tid,t)
                    humans.append((t,b['text']))
                elif r.get('type')=='assistant': texts.append((t,b['text']))
    ok={i:u for i,u in uses.items() if i in results and not results[i][1]}
    def cmd(u): return u[2].get('command','') or u[2].get('code','') or ''
    sub=collections.Counter(); cat=collections.defaultdict(lambda:[0,0.0])
    merge=None
    for i,u in sorted(uses.items(),key=lambda kv:kv[1][0]):
        t,n,inp=u; c=cmd(u)
        rt=results.get(i,(None,None,''))
        end=notes.get(i) or rt[0]
        dur=(p(end)-p(t)).total_seconds()/60 if end else 0
        desc=(c or json.dumps(inp))[:220].replace('\n',' ')
        tl.write(f'{s} {t[5:19]} {dur:6.1f} {"ERR " if rt[1] else ""}{n} {"BG " if inp.get("run_in_background") else ""}{desc}\n')
        if n=='AskUserQuestion':
            sub['ask']+=1
            tl.write('    ANS '+rt[2][:600].replace('\n',' ')+'\n')
        if i not in ok: sub['err_or_denied']+=1; continue
        for k in re.findall(r'pull\.sh"?\s+(resolve|gate|dry-run|apply|finish|deliver|[a-z-]+)',c): sub['pull '+k]+=1
        if re.search(r'self-update-push\.sh',c): sub['self-update-push']+=1
        if 'push-drain' in c: sub['push-drain']+=1
        if 'readopt-override' in c: sub['readopt']+=1
        if re.search(r'git (-C \S+ )?push',c): sub['gitpush']+=1
        if re.search(r'git (-C \S+ )?commit',c): sub['gitcommit']+=1
        if 'gh pr create' in c: sub['prcreate']+=1
        if 'gh pr merge' in c: sub['prmerge']+=1; merge=end
        if 'pull-decisions' in c and re.search(r'>>|printf|open\(',c): sub['decisions_write']+=1
    # time split
    ev=[]
    for r in recs:
        m=r.get('message') or {};c=m.get('content')
        if r.get('type') in('assistant','user'):
            kind=r['type']
            if kind=='user':
                if isinstance(c,list) and any(isinstance(b,dict) and b.get('type')=='tool_result' for b in c): kind='result'
                else:
                    tx=c if isinstance(c,str) else json.dumps(c)
                    if r.get('isMeta'): kind='meta'
                    elif '<task-notification>' in tx[:400]: kind='note'
                    else: kind='human'
            ev.append((r['timestamp'],kind))
    ev.sort()
    if merge: ev=[e for e in ev if e[0]<=merge]
    gaps=[]
    split=collections.Counter()
    for (a,ka),(b,kb) in zip(ev,ev[1:]):
        d=(p(b)-p(a)).total_seconds()/60
        k={'assistant':'model','result':'tool','note':'bgwait','human':'operator','meta':'model'}[kb]
        if kb=='result' and ka in('result',): k='tool'
        split[k]+=d
        if d>=3 and k in('operator','bgwait','tool','model'): gaps.append(f'{a[11:19]}-{b[11:19]} {k} {d:.1f}')
    print(s,'GAPS',gaps)
    hs=[(t[11:19],x[:100].replace(chr(10),' ')) for t,x in humans if '<task-notification>' not in x]
    print('  H',hs)
    first=ev[0][0];last=ev[-1][0]
    sp=[json.loads(x) for x in open(O+'spawns.jsonl') if s in x[:200]]
    sp=[x for x in sp if x['sess'].startswith(s)]
    res.append(dict(s=s,first=first[5:19],last=last[5:19],merge=(merge or '')[5:19],span=(p(last)-p(first)).total_seconds()/60,
        tomerge=(p(merge)-p(first)).total_seconds()/60 if merge else None,split={k:round(v,1) for k,v in split.items()},
        calls=len(ok),asks=sub['ask'],spawns=len(sp),sp_min=round(sum(x['minutes'] for x in sp),1),sp_usd=round(sum(x['usd'] for x in sp),2),
        sp_roles=dict(collections.Counter(x['role'] for x in sp)),models=dict(models),sub=dict(sub),
        usage=[(m,u) for m,u in usage.values()]))
json.dump(res,open(D+'/pulls.json','w'))
for r in res:
    print(r['s'],r['first'],r['last'],'merge',r['merge'],'span %.0f tomerge %s'%(r['span'],r['tomerge'] and round(r['tomerge'])),r['split'],'calls',r['calls'],'sp',r['spawns'],r['sp_min'],r['sp_usd'],r['sp_roles'],r['models'])
    print('    ',r['sub'])
