import subprocess,re
T='/private/tmp/claude-501/s/993211726063/scratchpad/eff'
G='/Users/n8/git/graph'
def g(repo,*a):
    return subprocess.run(['git','-C',repo]+list(a),capture_output=True,text=True,errors='replace').stdout
def inst(p):
    for a,b in [('core/scripts/','scripts/ai-dlc/'),('core/hooks/','.claude/hooks/'),('core/skills/','.claude/skills/'),('core/schemas/','.claude/schemas/'),('core/team-roles/','.claude/team-roles/'),('core/rules/','.claude/rules/')]:
        if p.startswith(a): return b+p[len(a):]
    return None
S='core/scripts/';K='core/skills/ai-dlc/';ST=K+'steps/';H='core/hooks/'
items=[
('972.10',H+'ai-dlc-ask-shape.sh','Recommended)'),
('972.11',K+'rule-bodies/rule-11.md','Proceeds at:'),
('972.11b',K+'SKILL.md','Proceeds at'),
('972.12',K+'SKILL.md','expires=S'),
('972.12r',K+'rule-bodies/rule-11.md','expires=S'),
('972.13',H+'ai-dlc-continue.sh','M3b'),
('972.14',ST+'deploy-validate.md','For Your Information'),
('1186.15',S+'validate-held-stories.sh','UNBLOCKED'),
('1186.16',H+'ai-dlc-continue.sh','gateable'),
('1186.17e',S+'gate-run.sh','GATE_ARM'),
('1186.18',ST+'implementation.md','one gate-3'),
('1186.19',H+'ai-dlc-listagents-poll.sh','ListAgents'),
('819.24',ST+'requirements.md','Check 29'),
('819.26',S+'gen-round-briefs.sh','prd.md FRs'),
('819.27',S+'requirements-bookkeeping.sh','D-(S[0-9]+-)?[0-9]+'),
('819.28',ST+'carry-over-evaluation.md','3a'),
('819.31a',S+'gate_run.py','reminder_ops'),
('819.31b',S+'snapshot-update.sh','--help'),
('819.32',S+'handoff-run.sh','THE PUSH IS NOT HERE'),
('819.33a',ST+'route.md','owed'),
('819.33b',S+'retro-close.sh','pipeline-state-paths.json'),
('1189.14',S+'sprint-integration-check.sh','SUITE-VACUOUS'),
('1189.15',H+'ai-dlc-commit-inflight-guard.sh','inflight'),
('1189.16',S+'validate-held-stories.sh','--gate-population'),
('1189.17a',S+'retro-close.sh','audit-rule-files.sh'),
('1189.17b',S+'retro-close.sh','falsifiers'),
('1189.18b',ST+'deploy-validate.md','beside smoke'),
('1189.18d',S+'deploy-validate-run.sh','pre-roll'),
('1189.18e',S+'deploy-validate-run.sh','merge-tree --write-tree'),
('1189.19',S+'deploy-validate-run.sh','precheck'),
('1187.8',S+'render-agent-definitions.sh','Skill'),
('1187.12',ST+'implementation.md','PERSIST-DEFERRED <gate>'),
('1190.6',ST+'../../ai-dlc-update/SKILL.md','HARD-LAYER-ADJUDICATION-MISSING'),
('1265.19',K+'../../team-roles/dev.md','consult'),
]
for name,path,tok in items:
    path=path.replace(ST+'../../ai-dlc-update/','core/skills/ai-dlc-update/').replace(K+'../../team-roles/','core/team-roles/')
    head=g(T,'show','32812dc6d:'+path).split('\n')
    hits=[i+1 for i,l in enumerate(head) if tok in l]
    first=g(T,'log','--reverse','--format=%h %s','-S'+tok,'32812dc6d','--',path).strip().split('\n')[0][:60]
    ip=inst(path)
    gb=g(G,'show','7b64668ce:'+ip).split('\n') if ip else []
    gh=[i+1 for i,l in enumerate(gb) if tok in l]
    print(name,path.replace('core/',''),'|',repr(tok),'|HEAD',len(hits),hits[:4],'|',first,'|graph7b6 n=%d lines=%d'%(len(gh),len(gb)),gh[:2])
