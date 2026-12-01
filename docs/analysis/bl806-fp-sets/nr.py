import json,re,sys,datetime as dt
S=sys.argv[1]
sys.stdout=open(S+'/nr.txt','w')
d=json.load(open(S+'/lines.json'));L=d['lines']
def ts(s): return dt.datetime.strptime(s,'%Y-%m-%d').replace(tzinfo=dt.timezone.utc).timestamp()
DATE=re.compile(r'(\d{4}-\d{2}-\d{2})')
BARE=re.compile(r'(?<![0-9T:~])(\d\d):(\d\d)(?::(\d\d))?Z')
DMON=re.compile(r'\d{1,2} (?:Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec)[a-z]* ?$')
RANGE=re.compile(r'(?:[-–→]|to |->)\s*$')
def fires(t,ct,steps):
    out=[]
    if 'CLOCK CORRECTION' in t or 'CLOCK NOTE' in t:
        if 'cc' in steps: return out
    for m in BARE.finditer(t):
        hh,mm=int(m.group(1)),int(m.group(2))
        if hh>23 or mm>59: continue
        pre=t[:m.start()]
        dm=DATE.findall(pre)
        day=dm[-1] if dm else dt.datetime.fromtimestamp(ct,dt.timezone.utc).strftime('%Y-%m-%d')
        v=ts(day)+hh*3600+mm*60+int(m.group(3) or 0)
        if 'roll' in steps and v-ct>43200: v-=86400
        if v-ct<=600: continue
        if 'rng' in steps and RANGE.search(pre): continue
        if 'dmon' in steps and DMON.search(pre): continue
        if 'cap' in steps and v-ct>43200: continue
        out.append((m.group(0),m.start(),round((v-ct)/60)))
    return out
ladder=[[],['mn'],['roll'],['roll','cc'],['roll','cc','rng'],['roll','cc','rng','dmon'],['roll','cc','rng','dmon','cap']]
res={}
for s in ladder:
    r=[(t,h,ct,f) for t,h,ct in L for f in [fires(t,ct,s)] if f]
    print('steps',s,'fire lines',len(r),'tokens',sum(len(x[3]) for x in r))
    res=r
json.dump(res,open(S+'/c1n.json','w'))
print('--- remainder')
for i,(t,h,ct,f) in enumerate(res):
    m=f[0][1]
    print(i,h[:8],[(x[0],x[2]) for x in f],'|',t[max(0,m-100):m+50].replace('\n',' '))
# controls: the motivating row must fire under full ladder with a synthetic commit clock
ct=int(dt.datetime(2026,10,26,7,39,12,tzinfo=dt.timezone.utc).timestamp())
c=fires('| 18/19 delivered at 07:50Z (still out: cross-1 only',ct,ladder[-1])
print('CONTROL motivating row fires:',bool(c),c)
print('CONTROL 99:99Z fires:',bool(fires('x 99:99Z',ct,ladder[-1])))
