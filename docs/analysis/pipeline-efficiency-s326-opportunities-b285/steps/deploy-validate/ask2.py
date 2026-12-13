import json,sys
f,t0,t1=sys.argv[1:4]
use={}
for l in open(f):
    try:d=json.loads(l)
    except: continue
    ts=d.get('timestamp','');m=d.get('message') or {};c=m.get('content')
    if not isinstance(c,list): continue
    for b in c:
        if not isinstance(b,dict):continue
        if b.get('type')=='tool_use' and b['name']=='AskUserQuestion' and t0<=ts[:16]<=t1:
            print('=====',ts[:19])
            for q in b['input'].get('questions',[]):
                print('Q:',q.get('question','')[:900].replace('\n',' '))
                for o in q.get('options',[]): print('   -',o.get('label','')[:110],'|',o.get('description','')[:160].replace('\n',' '))
        if b.get('type')=='tool_result':
            pass
