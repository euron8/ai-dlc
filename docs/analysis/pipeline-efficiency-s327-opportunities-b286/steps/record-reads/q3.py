from pop import *
import re, collections, sys
def inv(c, name):
    return re.search(r"(?:^|[;&|\n(]\s*|\$\(\s*|\b(?:then|do)\s+)(?:\w+=\S+\s+)*(?:bash\s+|sh\s+)?[\"']?(?:\$\w+/|\./)?(?:\S*/)?scripts/ai-dlc/" + name + r"\.sh", c)
def act(x):
    n = x['n']; c = cmd(x); fp = str(x['a'].get('file_path') or '')
    if n == 'Agent': return 'dispatch (Agent)'
    if n == 'SendMessage': return 'SendMessage'
    if n == 'AskUserQuestion': return 'AskUserQuestion'
    if n in ('Write', 'Edit'):
        if re.search(r'escalation|pending', fp): return 'escalation/pending write'
        if 'snapshot' in fp: return 'snapshot write'
        if re.search(r'brief|dispatch|focus', fp): return 'brief write (hand)'
        return 'other Write/Edit: ' + re.sub(r'\d+', 'N', fp.split('/')[-1])
    if n == 'Bash':
        if re.search(r'git\b[^\n;&|]*\bcommit\b', c): return 'commit'
        if re.search(r'>>?\s*[\"\']?\S*(pending|escalation)\S*', c): return 'escalation/pending write'
        for nm, lab in (('merge-adversarial-shards', 'merge'), ('join-remediator-shards', 'join'), ('gen-round-briefs', 'brief generation'), ('render-brief', 'brief generation'), ('partition-subject', 'partition'), ('partition-document', 'partition'), ('snapshot-update', 'snapshot row'), ('gate-run', 'gate'), ('wait-for-deliverable', 'wait')):
            if inv(c, nm): return lab
        f = re.findall(r"scripts/ai-dlc/([\w.-]+?)\.sh", c)
        for nm in f:
            if inv(c, nm): return 'script:' + nm
        if re.search(r"(cat|printf)\s*>>?\s*\S+\.(brief|md|txt)|<<\s*'?\w+'?\s*>>?\s*\S+\.(brief|md|txt)|python3[^\n]*gen[-\w]*briefs", c): return 'file write (heredoc)'
    return None
def isread(x):
    return act(x) is None
def fields(x):
    c = cmd(x); a = x['a']
    if x['n'] == 'Read':
        return 'Read %s [%s%s]' % (re.sub(r'.*/s327/', '', c), ('off %s ' % a.get('offset')) if a.get('offset') else '', ('lim %s' % a.get('limit')) if a.get('limit') else ('' if a.get('offset') else 'whole'))
    c = c.replace('/Users/n8/git/graph/', '').replace('_bmad-output/planning-artifacts/', '')
    c = re.sub(r'^cd \S+\s*(&&|;)?\s*', '', c)
    return x['n'][-11:] + ' ' + c.replace('\n', ' ; ')[:190]
ev_all = []
for s, (ev, res) in ses.items():
    for i, (k, ts, x) in enumerate(ev):
        if k != 'tu' or x['n'] != 'Bash' or denied(res, x['id']): continue
        for nm, lab in (('merge-adversarial-shards', 'merge'), ('join-remediator-shards', 'join')):
            if inv(x['a'].get('command', ''), nm): ev_all.append((ts, s, i, lab))
ev_all.sort()
print(collections.Counter(e[3] for e in ev_all))
def follow(s, i, self_lab):
    ev, res = ses[s]; reads = []; inter = []
    for k, ts, x in ev[i + 1:]:
        if k == 'cb': inter.append('(compaction)'); continue
        if k != 'tu' or denied(res, x['id']): continue
        a = act(x)
        if a is None: reads.append(x); continue
        if a == 'wait' or a.startswith('script:'): inter.append(a); continue
        return reads, inter, a, x
    return reads, inter, 'end', None
FLD = {'finding heading/id': r"###|F-", 'severity': r"CRITICAL|MAJOR|MINOR|severity|findings_critical|findings_major", 'verdict/blocking/count': r"verdict|blocking|findings_|count", 'disposition/escalated': r"disposition|escalat|ESCALAT", 'closes/source': r"closes|source", 'sha/bytes': r"sha|bytes", 'location/section': r"section|location|\^## ", 'quote/evidence': r"quote|evidence"}
for lab in ('merge', 'join'):
    E = [e for e in ev_all if e[3] == lab]
    nxt = collections.Counter(); nr = []; fl = collections.Counter(); ran = 0
    for ts, s, i, _ in E:
        reads, inter, a, x = follow(s, i, lab); nxt[a] += 1; nr.append(len(reads))
        own = cmd(ses[s][0][i][2])
        blob = ' '.join(cmd(r) for r in reads)
        for k, rx in FLD.items():
            if re.search(rx, blob): fl[k] += 1
    nr.sort()
    print('==', lab, 'n', len(E), 'next action', nxt.most_common())
    print('reads before next action: total', sum(nr), 'median', nr[len(nr) // 2], 'max', nr[-1], 'zero', sum(1 for v in nr if v == 0))
    print('events whose later reads name field:', fl.most_common())
    picks = [int(a) for a in sys.argv[1:]] or [len(E) // 8, len(E) // 2, len(E) * 7 // 8]
    for p in picks:
        ts, s, i, _ = E[p]
        reads, inter, a, x = follow(s, i, lab)
        print('-- #%d' % p, ts[:16], s, 'cmd:', fields(ses[s][0][i][2])[:400])
        out = ses[s][1][ses[s][0][i][2]['id']][0]
        print('   own output lines', out.count('\n') + 1, 'bytes', len(out))
        for r in reads[:14]: print('   R', fields(r))
        if len(reads) > 14: print('   ... +', len(reads) - 14)
        print('   inter', inter, '=> NEXT', a)
