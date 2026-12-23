import re,sys
L=open(sys.argv[1]).read().splitlines()
a,b=int(sys.argv[2]),int(sys.argv[3])
out=[]
for i,l in enumerate(L[a-1:b],a):
    if re.search(r' AskUserQuestion |QUEUED|COMPACT|git commit|label-source',l): w=200
    elif re.search(r'^\S+ ERR ',l): w=150
    elif re.search(r'^\S+ USER (?!<task-notif|<system)|^\S+ UTXT',l): w=200
    elif re.search(r'gate-run\.sh|gate-checkpoint',l): w=300
    elif re.search(r'^\S+ \S*Agent |-\S+ Agent ',l): w=110
    else: continue
    out.append('%d %s'%(i,l[:w]))
print('\n'.join(out))
