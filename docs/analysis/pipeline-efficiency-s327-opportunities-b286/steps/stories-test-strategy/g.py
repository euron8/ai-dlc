import json, glob, os, datetime as dt
def t(s): return dt.datetime.fromisoformat(s.replace('Z','+00:00'))
P=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
ev=[]; seen=set()
for f in glob.glob(P+'*.jsonl'):
    if os.path.getmtime(f)<t('2026-12-15T21:00:00Z').timestamp(): continue
    use={}
    for l in open(f):
        try: d=json.loads(l)
        except: continue
        ts=d.get('timestamp')
        if not ts or ts<'2026-12-15T21:00' or ts>'2026-12-23T06:00': continue
        m=d.get('message') or {}; c=m.get('content')
        sid=os.path.basename(f)[:8]
        if isinstance(c,list):
            for b in c:
                if not isinstance(b,dict): continue
                if b.get('type')=='tool_use' and b.get('name')=='AskUserQuestion': use[b['id']]=(ts,b['input'],sid)
                if b.get('type')=='tool_result' and b.get('tool_use_id') in use and b['tool_use_id'] not in seen:
                    seen.add(b['tool_use_id'])
                    a,inp,s=use[b['tool_use_id']]
                    r=b.get('content'); r=r if isinstance(r,str) else ' '.join(x.get('text','') for x in r if isinstance(x,dict))
                    qs=inp.get('questions',[])
                    ev.append((a,'ASK',s,'->%s %.0fm err=%s nq=%d'%(ts[5:16],(t(ts)-t(a)).total_seconds()/60,bool(b.get('is_error')),len(qs)),
                        ' || '.join('%s [opt1: %s]'%(q.get('question','')[:110],q['options'][0]['label'][:60] if q.get('options') else '') for q in qs), r[:500]))
        if d.get('type')=='user' and isinstance(c,str) and not d.get('isMeta') and not d.get('isSidechain') and not c.startswith(('<command-message>','<local-command','<task-notification','<cross-session','<teammate','This session is being','[Request','<system')):
            ev.append((ts,'HUMAN',sid,'',c[:200].replace('\n',' '),''))
        elif d.get('type')=='user' and isinstance(c,str) and '<command-name>' in c[:300]:
            ev.append((ts,'CMD',sid,'',c.replace('\n',' ')[:160],''))
for a,inp,s in []: pass
ev.sort()
for e in ev:
    print(e[0][5:16],e[1],e[2],e[3]); print('    Q:',e[4].replace('\n',' '))
    if e[5]: print('    A:',e[5].replace('\n',' '))
