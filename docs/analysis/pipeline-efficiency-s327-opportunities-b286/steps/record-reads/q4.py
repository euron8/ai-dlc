from pop import *
import re, collections
exec(open(D + '/q3.py').read().split('ev_all = []')[0].split('from pop import *')[1])
L = [p for p in POP if p[4] == 'list']
def head(c):
    c = c.replace('/Users/n8/git/graph/', '').replace('_bmad-output/planning-artifacts/', '')
    return c
cm = collections.Counter(); first = collections.Counter(); dirs = collections.Counter(); nxt = collections.Counter(); pat = collections.Counter(); tools = collections.Counter(); files = collections.Counter()
for s, idx, ts, x, _ in L:
    c = head(cmd(x)); tools[x['n'][-11:]] += 1
    for v in ('ls', 'find', 'wc', 'grep', 'cat', 'head', 'tail', 'sed', 'awk', 'for', 'python3', 'stat'):
        if re.search(r"(?:^|[;&|\n(]\s*|\bdo\s+)%s\b" % v, c): cm[v] += 1
    if 'scripts/ai-dlc/' in c: cm['names scripts/ai-dlc'] += 1
    if re.search(r"date\b", c): cm['date'] += 1
    for d in set(re.findall(r"((?:rounds|shards)/[\w$*{}\[\]-]*)", c)):
        dirs[re.sub(r"p\d+|p\*|p\$\w+|p\$\{\w+\}", "pN", d)] += 1
    for d in set(re.findall(r"(rounds|shards)/", c)): files[d] += 1
    for seg in re.split(r"\n|;|&&|\|\|", c):
        seg = seg.strip()
        m = re.match(r"(?:\w+=\S+\s+)?(ls|find|wc|grep|cat|head|tail|sed)\b", seg)
        if m and re.search(r"rounds|shards|\$", seg):
            pat[re.sub(r"\d+", "N", seg.split('|')[0].strip())[:70]] += 1
    ev, res = ses[s]
    a = 'end'
    for k, t, y in ev[idx + 1:]:
        if k != 'tu' or denied(res, y['id']): continue
        z = act(y)
        if z is None or z.startswith('script:'): continue
        a = z; break
    nxt[re.sub(r':.*', '', a)] += 1
print('n', len(L), 'tools', tools.most_common()); print('verbs (calls using)', cm.most_common()); print('rounds vs shards', files.most_common())
print('dirs', dirs.most_common(16)); print('segments', pat.most_common(14)); print('next non-read action (all n)', nxt.most_common())
