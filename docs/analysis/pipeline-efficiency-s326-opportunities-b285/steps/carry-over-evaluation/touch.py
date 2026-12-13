import sys,glob,os,json,datetime
R=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
u,a,b=sys.argv[1:4]
f=glob.glob(R+u+'*.jsonl')[0]
def T(s): return datetime.datetime.fromisoformat(s.replace('Z','+00:00'))
prev=None; prevkind=None; asks={}
tot=0
for l in open(f):
    try:o=json.loads(l)
    except:continue
    t=o.get('timestamp','')
    if not t or t<a or t>b: continue
    ty=o.get('type'); c=(o.get('message') or {}).get('content')
    if ty=='assistant':
        prev=T(t)
        if isinstance(c,list):
            for x in c:
                if x.get('type')=='tool_use' and x['name']=='AskUserQuestion': asks[x['id']]=T(t)
        continue
    if ty=='user':
        if isinstance(c,str):
            if 'task-notification' in c or 'system-reminder' in c or 'no visible output' in c or c.startswith('Stop hook'): continue
            w=(T(t)-prev).total_seconds() if prev else 0
            print(t[11:19],'HUMAN-MSG wait since last agent output %.0fs :'%w,c[:150].replace('\n',' '))
        elif isinstance(c,list):
            for x in c:
                if x.get('type')=='tool_result' and x.get('tool_use_id') in asks:
                    w=(T(t)-asks[x['tool_use_id']]).total_seconds(); tot+=w
                    print(t[11:19],'ASK-ANSWERED after %.0fs'%w)
print('sum ask waits %.0f s'%tot)
