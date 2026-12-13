import sys
for f in sys.argv[1:]:
    for l in open(f):
        p=l.rstrip('\n').split('\t')
        if p[2]=='AskUserQuestion': print(p[0][5:19]); print(p[5][-280:] if len(p[5])>280 else p[5])
