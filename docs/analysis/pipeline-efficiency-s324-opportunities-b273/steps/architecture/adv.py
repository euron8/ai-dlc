import datetime
def p(s): return datetime.datetime.fromisoformat(s.replace('Z','+00:00'))
rows=[l.rstrip('\n').split('\t') for l in open('/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-architecture.Yfw4eH/lead_arch.tsv')]
w=[r for r in rows if '2026-11-23T15:58'<=r[0][:16]<='2026-11-23T23:16' and r[2]=='mcp__advisor__consult']
ok=[r for r in w if r[3]=='False']
t=sum((p(r[1])-p(r[0])).total_seconds() for r in ok if r[1])
cyc=[r for r in ok if r[0][11:16]<'20:22']; gate=[r for r in ok if r[0][11:16]>='20:22']
f=lambda L: round(sum((p(r[1])-p(r[0])).total_seconds() for r in L)/60,1)
print('consults',len(w),'executed',len(ok),'wall min',round(t/60,1),'cycle',len(cyc),f(cyc),'gate',len(gate),f(gate))
