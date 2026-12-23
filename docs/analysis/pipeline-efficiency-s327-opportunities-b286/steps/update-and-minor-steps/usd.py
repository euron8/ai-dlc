import json
S=['3b0d6a60','fd75c98a','a7434904','5887f9ab','5f81c28a','27964268','7b562f0e','81b2c807','6611cc51','123d82dd']
P={'opus':(4,20,.2,8),'sonnet':(2,10,.1,4)}
tot={}
for l in open('/private/tmp/claude-501/s/993211726063/scratchpad/out/units.jsonl'):
    d=json.loads(l); s=d['sess'][:8]
    if s not in S: continue
    for k,v in d['tok'].items():
        inn,cw,cr,out,calls=v[:5]
        fam='opus' if 'opus' in k else 'sonnet' if 'sonnet' in k else 'local'
        for tag,q in (('asSonnet','sonnet'),('asOpus','opus')):
            i,o,c,w=P[q]
            u1=(inn*i+out*o+cr*c+cw*w)/1e6; u5=(inn*i+out*o+cr*c+cw*1.25*i)/1e6
            if fam!='local' and q!=fam: continue
            key=(s,d['kind'],fam,q)
            a=tot.setdefault(key,[0,0,0,0]); a[0]+=u1;a[1]+=u5;a[2]+=calls;a[3]+=cr
T={}
for k,v in sorted(tot.items()):
    print(k,'1h %.2f 5m %.2f msgs %d cr %.1fM'%(v[0],v[1],v[2],v[3]/1e6))
    if k[0]!='123d82dd':
        t=T.setdefault((k[2],k[3]),[0,0]); t[0]+=v[0]; t[1]+=v[1]
for k,v in T.items(): print('TOTAL',k,'1h %.1f 5m %.1f'%tuple(v))
