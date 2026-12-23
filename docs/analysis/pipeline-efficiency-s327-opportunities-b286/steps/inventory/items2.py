import subprocess,re,sys
exec(open('/private/tmp/claude-501/s/993211726063/scratchpad/inventory.lCRGVe/items.py').read().split('items=[')[0])
S='core/scripts/';K='core/skills/ai-dlc/';ST=K+'steps/';H='core/hooks/'
items=[
('972.11h',H+'ai-dlc-continue.sh','**Proceeds at:**'),
('972.12p',K+'rule-bodies/rule-11.md','answered before is decided'),
('972.13',H+'ai-dlc-continue.sh','does not say what you need'),
('972.14',ST+'deploy-validate.md','whose options change nothing'),
('819.24',ST+'requirements.md','adversarial focus'),
('819.24b',ST+'requirements.md','clauses 2, 5 and 8'),
('819.26',S+'gen-round-briefs.sh','carries the same change'),
('819.28',ST+'carry-over-evaluation.md','late answer'),
('819.33a',ST+'route.md','INFO'),
('819.33b',S+'retro-close.sh','aside'),
('819.30a',ST+'requirements.md','TEA'),
('1186.17',S+'gate_run.py','def cmd_arms'),
('1186.17r',ST+'implementation.md','gate-run.sh arms'),
('1186.18rule',ST+'implementation.md','one gate 3 is open'),
('1189.14r',S+'sprint-integration-check.sh','SUITE-NOT-REGISTRY'),
('1189.18bt',ST+'deploy-validate.md','read-only work beside smoke'),
('1189.18bt2',ST+'deploy-validate.md','beside smoke'),
('1187.8t','templates/settings.json.template','"disallowedTools": "Skill, Agent"'),
('1347sp',ST+'implementation.md','snapshot-update.sh'),
('dev-last','core/team-roles/dev.md','handoff check is your LAST'),
]
for name,path,tok in items:
    head=g(T,'show','32812dc6d:'+path).split('\n')
    hits=[i+1 for i,l in enumerate(head) if tok in l]
    first=g(T,'log','--reverse','--format=%h %s','-S'+tok,'32812dc6d','--',path).strip().split('\n')[0]
    first=first[:8]+' '+first[9:18]
    ip=inst(path)
    if path.startswith('templates/'): ip='.claude/settings.json'
    gh=[i+1 for i,l in enumerate(g(G,'show','7b64668ce:'+ip).split('\n')) if tok in l] if ip else []
    print(name,path.split('/')[-1],'|HEAD',len(hits),hits[:3],'|',first,'|graph',len(gh),gh[:2])
