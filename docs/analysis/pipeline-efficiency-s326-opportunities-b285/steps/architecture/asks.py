import sys,json
for f in sys.argv[1:]:
    for l in open(f):
        p=l.rstrip('\n').split('\t')
        if p[2]=='AskUserQuestion':
            q=json.loads(p[4]) if p[4].endswith('}') else None
            print(p[0][5:19],p[1][5:19],'RES:',p[5][:260])
