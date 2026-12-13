import sys,re
for f in sys.argv[1:]:
    print('==',f)
    for l in open(f):
        p=l.rstrip('\n').split('\t')
        ts,rts,nm,err,key=p[0],p[1],p[2],p[3],p[4]
        if nm=='Agent':
            print(ts[5:19],'AGENT',key[:110])
        elif nm=='AskUserQuestion':
            print(ts[5:19],'ASK',rts[5:19],key[:200])
        elif nm=='Bash' and re.search(r'gate-run|architecture-close|architecture-prenonce|snapshot-update.sh --set current_step_file|verdict\.sh|git push',key):
            print(ts[5:19],'BASH',err,key[:140])
        elif nm=='Skill':
            print(ts[5:19],'SKILL',key[:100])
