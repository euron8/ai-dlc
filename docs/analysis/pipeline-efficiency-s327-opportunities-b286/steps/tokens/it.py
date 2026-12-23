import json,collections,re,os,datetime
exec(open('sj.py').read().split('for a in (sys.argv[1:]')[0])
G='/Users/n8/git/graph/'
def bp(r):
    for t in r['tools']:
        if t[0]=='Read' and t[5] is False and t[1].endswith('.brief'): return t[1]
b=bp([r for r in S(327) if r['seat']=='adversarial shard' and r['step']=='requirements'][20])
t=open(b).read(); print(b[-40:]); print([l[:200] for l in t.split('\n') if re.search(r'lines?|Subject|shard:|span|section',l,re.I)][:10])
T3=('Read','Bash','mcp__plugin_context-mode_context-mode__ctx_execute')
# stories shards: inside = own Subject story file
g=[0,0,0.0,0.0,0,collections.Counter()]
for r in S(327):
    if r['seat']!='adversarial shard' or r['step']!='stories-test-strategy': continue
    m=re.search(r'Subject: ONE story file, \S*?([\w.-]+\.md)',open(bp(r)).read() if bp(r) else r['brief'])
    if not m: continue
    g[4]+=1
    for t in r['tools']:
        if t[0] not in T3 or t[5] is not False or cls(t[1]) not in SUBJ: continue
        w,c=carried(r,t); inside=m.group(1) in t[1]
        g[0 if inside else 1]+=t[4]; g[2 if inside else 3]+=w+c
        if not inside: g[5][cls(t[1])]+=w+c
print('stories shards n',g[4],'KB in/out',g[0]//1000,g[1]//1000,'$ in/out',round(g[2],1),round(g[3],1),g[5])
