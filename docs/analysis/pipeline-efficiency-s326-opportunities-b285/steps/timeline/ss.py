import sys,re,subprocess
sha,path=sys.argv[1],sys.argv[2]
t=subprocess.run(['git','-C','/Users/n8/git/graph','show',f'{sha}:{path}'],capture_output=True,text=True).stdout
cur=None
for l in t.splitlines():
    m=re.match(r'  (story-\d+-\d+):',l)
    if m: cur=[m[1],'','']; print_=None; rows=globals().setdefault('rows',[]); rows.append(cur); continue
    if cur:
        m=re.match(r'    status: (.*)',l)
        if m: cur[1]=m[1]
        m=re.match(r'    deferred_acs: (.*)',l)
        if m: cur[2]=m[1]
        m=re.match(r'    title: "(.{0,80})',l)
        if m: cur.append(m[1])
for r in rows: print(r)
print([l for l in t.splitlines() if not l.startswith(' ')][:12])
