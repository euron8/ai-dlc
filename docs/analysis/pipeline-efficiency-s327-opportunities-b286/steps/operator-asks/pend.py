import json,os,glob,datetime,collections
D=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph')
out=os.path.dirname(os.path.abspath(__file__))
def ts(s): return datetime.datetime.fromisoformat(s.replace('Z','+00:00')).timestamp()
a=json.load(open(out+'/asks.json'))
ex=[x for x in a if x['r_t'] and not x['err']]
tot=0;night=0
def night_ov(s,e):
    # 22:00-07:00 at UTC-5 == 03:00-12:00 UTC
    t=0;d=(int(s)//86400-1)*86400
    while d<e:
        a_,b_=d+3*3600,d+12*3600
        t+=max(0,min(e,b_)-max(s,a_));d+=86400
    return t
d0=1765584000-1765584000%86400
assert night_ov(d0+4*3600,d0+5*3600)==3600 and night_ov(d0+15*3600,d0+16*3600)==0
files={}
for i,x in enumerate(ex):
    f=glob.glob(D+'/'+x['sess']+'*.jsonl')[0]
    if f not in files: files[f]=[json.loads(l) for l in open(f)]
    s,e=ts(x['t']),ts(x['r_t']);w=e-s;n=night_ov(s,e);tot+=w;night+=n
    c=collections.Counter()
    for y in files[f]:
        t=y.get('timestamp')
        if t and s+2<ts(t)<e-2:
            k=y.get('type')
            if k=='assistant': c['assistant']+=1
            elif k=='user': c['user']+=1
            else: c[k+':'+str((y.get('attachment') or {}).get('type') or y.get('subtype') or y.get('operation') or '')]+=1
    sub=0
    for g in glob.glob(f[:-6]+'/subagents/**/*.jsonl',recursive=True):
        ev=[]
        for l in open(g):
            try: t=json.loads(l).get('timestamp')
            except: continue
            if t and s+2<ts(t)<e-2: sub+=1
    print('A%d min=%.1f night=%.1f sublines=%d'%(i+1,w/60,n/60,sub),dict(c.most_common(6)))
print('total_h',tot/3600,'night_h',night/3600)
over=[(i+1,round((ts(x['r_t'])-ts(x['t']))/60)) for i,x in enumerate(ex) if ts(x['r_t'])-ts(x['t'])>1800]
print('over30',len(over),over,'excess_h',sum((ts(x['r_t'])-ts(x['t'])-1800) for x in ex if ts(x['r_t'])-ts(x['t'])>1800)/3600)
names=collections.Counter()
for f,L in files.items():
    for y in L:
        c=(y.get('message') or {}).get('content')
        if y.get('type')=='assistant' and isinstance(c,list):
            for b in c:
                if isinstance(b,dict) and b.get('type')=='tool_use' and b['name'] in('PushNotification','ScheduleWakeup','CronCreate','Monitor','SendUserMessage'): names[b['name']]+=1
                if isinstance(b,dict) and b.get('type')=='tool_use' and b['name']=='Bash': names['Bash']+=1
print(names)
