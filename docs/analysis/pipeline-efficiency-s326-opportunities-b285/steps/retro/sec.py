import sys,re
for sp in (324,325,326):
    t=open(f'/Users/n8/git/graph/docs/retro/s{sp}/retro.md').read()
    parts=re.split(r'(?m)^(?=#{1,3} )',t)
    print('s%d total %d bytes, %d lines'%(sp,len(t.encode()),t.count('\n')))
    big=sorted(((len(p.encode()),p.split('\n')[0][:70]) for p in parts),reverse=True)[:6]
    for b,h in big: print('   %6d %s'%(b,h))
