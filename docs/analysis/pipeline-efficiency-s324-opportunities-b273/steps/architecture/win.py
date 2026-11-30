import sys
lo,hi,w=sys.argv[1],sys.argv[2],int(sys.argv[3])
for l in open(sys.argv[4]):
    r=l.rstrip('\n').split('\t')
    if lo<=r[0][11:19]<=hi and r[0].startswith('2026-11-23'):
        print(r[0][11:19],r[2][:6],r[3][0],r[4][:w].replace('\\n',' '))
