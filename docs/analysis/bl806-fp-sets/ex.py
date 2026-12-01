# usage: ex.py <out lines.json> <graph repo path> [<rev, default --all>]
import subprocess,sys,json
out=subprocess.run(['git','-C',sys.argv[2],'log',(sys.argv[3] if len(sys.argv)>3 else '--all'),'--no-merges','--format=#C#%H %ct','-p','-U0','--','_bmad-output/pipeline-snapshot.md'],capture_output=True,text=True,errors='replace').stdout
seen={};n=0;cur=None
for l in out.split('\n'):
    if l.startswith('#C#'):
        h,ct=l[3:].split();cur=(h,int(ct));n+=1;continue
    if l.startswith('+') and not l.startswith('+++'):
        t=l[1:]
        if t not in seen or cur[1]<seen[t][1]: seen[t]=cur
json.dump({'n':n,'lines':[[t,c[0],c[1]] for t,c in seen.items()]},open(sys.argv[1],'w'))
print(n,len(seen))
