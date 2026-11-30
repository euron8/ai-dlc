import json,glob,re,collections,sys
D='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-impl-build.xdj9Ov/'
pats={'dispatch-story':r'dispatch-story\.sh','story-transition':r'story-transition\.sh','suite-admission':r'suite-admission\.sh','dev-check':r'validate-handoff-evidence\.sh[^\n]*--dev-check','handoff-validate':r'validate-handoff-evidence','gate-transition':r'gate-transition\.sh','snapshot-update':r'snapshot-update\.sh','record-dispatch':r'record-dispatch','wait-for-deliverable':r'wait-for-deliverable','guarded-merge':r'guarded-merge','git merge':r'git (-C \S+ )?merge','worktree add':r'worktree add','gh auth':r'gh auth','label-source-check':r'label-source-check','NEVER':r'NEVERPRESENT_x9q'}
tot=collections.Counter(); per=collections.defaultdict(collections.Counter)
n=0; err=collections.Counter()
for f in sorted(glob.glob(D+'lead_*.jsonl')):
    s=f.split('lead_')[1][:8]
    for l in open(f):
        r=json.loads(l)
        if r.get('ev'): continue
        n+=1
        if r.get('err'): err[s]+=1
        txt=(r.get('inp') or '')
        if r.get('name')!='Bash': continue
        for k,p in pats.items():
            if re.search(p,txt): tot[k]+=1; per[s][k]+=1
print('lead calls',n,'errors',sum(err.values()))
print(dict(tot))
for s in per: print(s,dict(per[s]))
