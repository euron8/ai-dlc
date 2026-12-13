import re,subprocess,json,datetime as dt,collections
def p(t): return dt.datetime.fromisoformat(t.replace('Z','+00:00'))
eng=[(p('2026-11-29T22:01:02Z'),'0.1281.0')]
for l in open('se.out'):
    m=re.match(r'(\d\d)-(\d\d) (\d\d):(\d\d) (\S+)$',l.strip())
    if m and m[5]!='0.1281.0': eng.append((dt.datetime(2026,int(m[1]),int(m[2]),int(m[3]),int(m[4]),tzinfo=dt.timezone.utc),m[5]))
def ev(t):
    r=None
    for a,b in eng:
        if a<=t:r=b
    return r
G='/Users/n8/git/graph'
for sp,sha in((325,'c9ea0c40a'),(326,'afec3a889')):
    fs=subprocess.run(['git','-C',G,'ls-tree','-r','--name-only',sha,f'_bmad-output/implementation-artifacts/s{sp}/gate-adjudication/'],capture_output=True,text=True).stdout.split()
    c=collections.Counter()
    for f in fs:
        if not f.endswith('verdict.json'):continue
        d=json.loads(subprocess.run(['git','-C',G,'show',f'{sha}:{f}'],capture_output=True,text=True).stdout)
        c[(d['gate_type'],ev(p(d['generated_at'])))]+=1
    print(sp,len(fs));
    for k,v in sorted(c.items()):print('  ',k,v)
