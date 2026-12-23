exec(open(__file__.replace('anw.py','lead.py')).read().split("bound = [c[0]")[0])
n=a=f=0
for k,(err,t) in results.items():
    if 'ANSWERED' in t: a+=1
    if 'requirements-bookkeeping' in t or 'PRECHECK' in t: n+=1
for ts,uses,s,d in events:
    for u in uses:
        t=results.get(u['id'],(0,''))[1]
        if 'requirements-bookkeeping' in json.dumps(u['input']):
            f+=1
            for l in t.split('\n'):
                if 'ANSWERED' in l or 'STALE' in l: print(ts.strftime('%d %H:%M'), l[:200])
print('bookkeeping calls',f,'results with PRECHECK',n,'with ANSWERED',a)
