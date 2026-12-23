from pop import *
import re, collections, datetime as dt
exec(open(D + '/q3.py').read().split('ev_all = []')[0].split('from pop import *')[1])
def T(t): return dt.datetime.fromisoformat(t.replace('Z', '+00:00')).timestamp()
W = []; drop = 0; noend = 0
for s, (ev, res) in ses.items():
    for i, (k, ts, x) in enumerate(ev):
        if k != 'cb': continue
        calls = []; end = None
        for k2, t2, y in ev[i + 1:]:
            if k2 == 'cb': break
            if k2 != 'tu' or denied(res, y['id']): continue
            n = y['n']; c = cmd(y)
            prod = n == 'Agent' or (n in ('Edit', 'Write') and 'snapshot' not in str(y['a'].get('file_path'))) or (n == 'Bash' and (re.search(r'git\b[^\n;&|]*\b(commit|push)\b', c) or inv(c, 'gate-run') or inv(c, 'merge-adversarial-shards') or inv(c, 'join-remediator-shards')))
            if prod: end = t2; break
            calls.append((t2, y))
        if end is None: noend += 1; continue
        if T(end) - T(ts) > 1200: drop += 1; continue
        W.append((s, ts, calls))
print('compactions', sum(1 for e, r in ses.values() for k, _, _ in e if k == 'cb'), 'windows kept', len(W), 'dropped>1200s', drop, 'no productive call before next compaction/end', noend)
def ro(y):
    c = cmd(y)
    if y['n'] != 'Bash': return False
    if act(y) not in (None, 'wait') and not str(act(y)).startswith('script:'): return False
    if re.search(r'git\b[^\n;&|]*\b(add|checkout|reset|stash|mv|rm)\b|snapshot-update\.sh\s+(set|append|write)|\brm\b|\bmkdir\b|\btouch\b', c): return False
    return True
def norm(t):
    t = t.replace('/Users/n8/git/graph/', '').replace('_bmad-output/planning-artifacts/', '')
    t = re.sub(r'[0-9a-f]{8}-[0-9a-f]{4}-[\w-]+', 'UUID', t)
    t = re.sub(r'/(private/)?tmp/claude-\d+/\S*?/(tasks|scratchpad)/', r'TMP/\2/', t)
    t = re.sub(r'(TMP/tasks/)\S+', r'\1X.output', t)
    t = re.sub(r'p\d+', 'pN', t); t = re.sub(r's\d{3}', 'sN', t); t = re.sub(r'\d+', 'N', t)
    return t
VERBS = r'cat|grep|rg|sed|awk|head|tail|ls|wc|find|jq|git [\w-]+|date|stat|echo|shasum|python3'
pairs = collections.Counter(); verbs = collections.Counter(); tgt = collections.Counter(); rd = collections.Counter(); n = 0; tools = collections.Counter()
for s, ts, calls in W:
    for t, y in calls:
        tools[y['n'][-14:]] += 1
        if y['n'] == 'Read': rd[norm(str(y['a'].get('file_path')))] += 1
        if not ro(y): continue
        n += 1; c = cmd(y)
        seen = set()
        V = dict(re.findall(r'(?:^|[;\n]\s*|&&\s*)(\w+)=([^\s;&|"\'$()]+)', c))
        for k_, v_ in V.items(): c = re.sub(r'\$\{?' + k_ + r'\b\}?', lambda m_: v_, c)
        def mask(m_):
            q = m_.group(0)
            return q if re.match(r'.[\w$./{}*-]+.$', q) and ('/' in q or re.search(r'\.\w{2,5}.$', q)) else ' Q '
        c = re.sub(r"'[^']*'|\"(?:\\.|[^\"\\])*\"", mask, c)
        for seg in re.split(r'\n|;|&&|\|\|', c):
            seg = seg.strip()
            seg = re.sub(r'^(\w+=("[^"]*"|\'[^\']*\'|\$\([^)]*\)|\S*)\s+)+', '', seg)
            seg = re.sub(r'^(do|then)\s+', '', seg)
            m = re.match(r'(?:bash\s+)?["\']?(?:\S*/)?scripts/ai-dlc/([\w.-]+)\.sh\s*(.*)', seg)
            if m:
                sub_ = re.match(r'(--?[\w-]+|[a-z-]+)', m.group(2))
                seen.add((m.group(1) + '.sh', sub_.group(1) if sub_ else '')); continue
            m = re.match(r'(' + VERBS + r')\b(.*)', seg.split('|')[0])
            if not m: continue
            v = m.group(1)
            if v in ('echo', 'date', 'cd'):
                if v == 'date': seen.add(('date', ''))
                continue
            # targets: path-like tokens outside quotes
            rest = re.sub(r"'[^']*'|\"[^\"$/]*\"", ' ', m.group(2))
            ts_ = [w.strip('"\'') for w in rest.split() if ('/' in w or w.startswith(('$', '"$')) or re.search(r'\.(md|txt|sh|json|jsonl|yaml|yml|log|output|flag|brief)\b', w)) and not w.startswith(('-', '2>', '>'))]
            if v.startswith('git'): seen.add((v, '')); continue
            if not ts_: seen.add((v, '(no path arg)')); continue
            for w in ts_[:4]: seen.add((v, norm(w)[-70:]))
    # per call dedupe
        for p in seen:
            pairs[p] += 1
        for v in {p[0] for p in seen}: verbs[v] += 1
        for w in {p[1] for p in seen if p[1] and not p[0].endswith('.sh')}: tgt[w] += 1
print('tool mix in windows', tools.most_common(10)); print('read-only Bash calls', n)
print('verbs/scripts (calls)', verbs.most_common(16))
print('top (command, target) pairs'); [print(c, *k) for k, c in pairs.most_common(20)]
print('top targets (calls)'); [print(c, k) for k, c in tgt.most_common(16)]
print('Read calls', sum(rd.values())); [print(c, k) for k, c in rd.most_common(12)]
