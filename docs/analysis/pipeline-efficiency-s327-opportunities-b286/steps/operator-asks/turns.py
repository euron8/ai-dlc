import json,glob,os,collections,datetime
D=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph')
out=os.path.dirname(os.path.abspath(__file__))
def ts(s): return datetime.datetime.fromisoformat(s.replace('Z','+00:00')).timestamp()
c=collections.Counter()
humans=[];rows=[]
for f in sorted(glob.glob(D+'/*.jsonl')):
    L=[]
    for line in open(f):
        y=json.loads(line)
        if y.get('type') in('user','assistant') and y.get('timestamp') and '2026-12-12T19:47'<=y['timestamp']<'2026-12-23T06:00': L.append(y)
    if not L: continue
    s=os.path.basename(f)[:8]
    last_a=None  # last assistant (time, stop, text, had tool)
    for y in L:
        m=y['message'];cn=m.get('content')
        if y['type']=='assistant':
            txt=' '.join(b.get('text','') for b in cn if isinstance(b,dict) and b.get('type')=='text')
            if last_a is None or last_a['mid']!=m.get('id'): last_a={'mid':m.get('id'),'t':y['timestamp'],'text':'','tool':False,'stop':None}
            last_a['t']=y['timestamp'];last_a['text']+=txt;last_a['stop']=m.get('stop_reason')
            if any(isinstance(b,dict) and b.get('type')=='tool_use' for b in cn): last_a['tool']=True
            continue
        if isinstance(cn,list) and any(isinstance(b,dict) and b.get('type')=='tool_result' for b in cn): continue
        text=cn if isinstance(cn,str) else ' '.join(b.get('text','') for b in cn if isinstance(b,dict))
        o=(y.get('origin') or {}).get('kind') if isinstance(y.get('origin'),dict) else y.get('origin')
        to=y.get('turnOrigin')
        to=to.get('kind') if isinstance(to,dict) else to
        meta=bool(y.get('isMeta')) or bool(y.get('isCompactSummary'))
        c[(o,str(to),meta,y.get('userType'))]+=1
        human = not meta and not text.startswith(('<task-notification>','<teammate-message','[SYSTEM NOTIFICATION','Another Claude session','<local-command','Caveat:')) and (o in (None,'human'))
        if human and last_a and not last_a['tool']:
            w=(ts(y['timestamp'])-ts(last_a['t']))/60
            rows.append(dict(sess=s,a=last_a['t'],u=y['timestamp'],min=w,atext=last_a['text'][-700:],utext=text[:200],o=o,to=to))
        if human: last_a=None
json.dump(rows,open(out+'/pauses.json','w'))
print(c)
print(len(rows),sum(r['min'] for r in rows)/60)
for i,r in enumerate(rows):
    print(i,r['sess'],r['a'][5:19],r['u'][5:19],round(r['min'],1),'| U:',r['utext'][:70].replace('\n',' '))
