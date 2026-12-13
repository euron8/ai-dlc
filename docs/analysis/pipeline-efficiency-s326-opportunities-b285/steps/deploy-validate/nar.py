import sys,re
f,t0,t1,w=sys.argv[1],sys.argv[2],sys.argv[3],int(sys.argv[4])
for l in open(f):
    if l[:4]!='2026': continue
    ts=l[:19]
    if not(t0<=ts<=t1): continue
    if l[20]=='a' and ' USE(' not in l[:40]:
        print(ts[5:16],l[22:22+w].rstrip())
    elif l[20]=='u' and ('AskUserQuestion' in l[:60] or l[22:].startswith('RESULT') and 'answered' in l[22:120]):
        print(ts[5:16],'**',l[22:22+w].rstrip())
