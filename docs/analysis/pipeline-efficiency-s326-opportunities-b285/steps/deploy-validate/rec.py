import sys
f=sys.argv[1]; cps=sys.argv[2:]
rows=[l.rstrip('\n').split('\t') for l in open(f)]
rows=[r for r in rows if len(r)>=7 and r[2]!='-1']
rows.sort(key=lambda r:r[0])
for cp in cps:
    print('== compaction',cp)
    k=0
    for r in rows:
        if r[0]>cp:
            print(r[0][11:],r[3][:28],r[5][:95].replace('\\n',' '))
            k+=1
            if k>=12:break
