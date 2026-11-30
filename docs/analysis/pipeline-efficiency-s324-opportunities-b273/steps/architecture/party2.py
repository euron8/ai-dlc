import subprocess,re,collections
G='/Users/n8/git/graph'; B='ai-dlc/carry-over/base-capital-path'
files=[l.strip() for l in open('/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-architecture.Yfw4eH/party_files.txt')]
files=[f for f in files if re.search(r'architecture-(architect|dev|tea|pm)-',f)]
tot=collections.defaultdict(collections.Counter)
for f in files:
    t=subprocess.run(['git','-C',G,'show',f'{B}:{f}'],capture_output=True,text=True).stdout
    role=re.search(r'architecture-(\w+)-',f).group(1)
    sev=re.findall(r'(?m)^## F-[0-9a-z]+ \((critical|major|minor)\)',t)
    for s in sev: tot[role][s.lower()]+=1
    tot[role]['files']+=1
for r,c in tot.items(): print(r,dict(c))
print(len(files))
