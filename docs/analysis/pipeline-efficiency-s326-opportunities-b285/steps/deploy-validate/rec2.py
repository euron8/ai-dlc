import sys,re,datetime
def P(t): return datetime.datetime.strptime(t[:19],"%Y-%m-%dT%H:%M:%S")
tt,calls=sys.argv[1],sys.argv[2]; cps=sys.argv[3:]
L=[l for l in open(tt) if l[:4]=='2026']
C=[l.rstrip('\n').split('\t') for l in open(calls)]
C=[r for r in C if len(r)>=7 and r[2]!='-1']
tot=0
for cp in cps:
    # compaction -> next advisor consult result
    adv=[r for r in C if r[3]=='mcp__advisor__consult' and r[0]>cp]
    ack=[l for l in L if l[:19]>cp and l[20]=='a' and re.search(r'ecovery ack|Verification turn|Recovery',l[22:200])]
    # first work call: Edit/Write/Agent/SendMessage after cp
    work=[r for r in C if r[0]>cp and r[3] in('Edit','Write','Agent','SendMessage')]
    a=(P(adv[0][1])-P(cp)).total_seconds() if adv else -1
    k=(P(ack[0][:19])-P(cp)).total_seconds() if ack else -1
    w=(P(work[0][0])-P(cp)).total_seconds() if work else -1
    nR=len([r for r in C if cp<r[0]<=(work[0][0] if work else cp) and r[3]=='Read'])
    print(cp[5:],'ack %ds advisor-done %ds first-work %ds reads-before-work %d'%(k,a,w,nR))
