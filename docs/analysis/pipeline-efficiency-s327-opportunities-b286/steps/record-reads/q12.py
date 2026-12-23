from pop import *
import re, collections, shlex
R = [p for p in POP if p[4] == 'rec']
def kinds(c):
    toks = re.findall(r"[\w$\{\}./*?\[\]-]+", c)
    out = set()
    def k1(t):
        if re.search(r"\.brief|/rounds/|dispatcher|focus\.txt", t): return 'brief/focus (rounds)'
        if re.search(r"repair", t): return 'repair record/part'
        if re.search(r"resolution", t): return 'resolution'
        if re.search(r"adversarial-p|adversarial-\*|adversarial-\$", t) and 'shards/' not in t: return 'merged adversarial pass'
        if re.search(r"party", t): return 'party'
        if re.search(r"elicit", t): return 'elicitation'
        if re.search(r"shards/|findings-[a-z]+-", t): return 'shard file / per-shard findings'
        if re.search(r"adversar", t): return 'merged adversarial pass'
        return None
    for t in toks:
        if '/' in t or re.search(r"\.(md|txt|brief|tsv)$", t):
            k = k1(t)
            if k: out.add(k)
    if not out:
        k = k1(c)
        out.add(k if k and k != 'brief/focus (rounds)' else 'other (keyword only)')
    return out
def tool(x):
    n = x['n']; c = cmd(x)
    if n == 'Read': return 'Read'
    if 'ctx_' in n: return 'ctx_*'
    if n != 'Bash': return 'other'
    if 'look.sh' in c: return 'look.sh'
    if re.search(r"(^|[;&|\n(]\s*)(grep|rg)\b", c) or re.search(r"\$\(\s*(grep|rg)\b", c) or re.search(r"\b(do|then)\s+(grep|rg)\b", c): return 'grep/rg'
    if re.search(r"(^|[;&|\n(]\s*|\bdo\s+|\bthen\s+)(sed|awk|head|tail|cat|wc)\b", c): return 'sed/awk/head/tail/cat/wc'
    return 'other'
T = ['Read', 'grep/rg', 'sed/awk/head/tail/cat/wc', 'look.sh', 'ctx_*', 'other']
tab = collections.Counter()
for p in R:
    ks = kinds(cmd(p[3])); k = 'several kinds in one call' if len(ks) > 1 else list(ks)[0]
    tab[(k, tool(p[3]))] += 1
rows = sorted({k for k, _ in tab}, key=lambda k: -sum(tab[(k, t)] for t in T))
print('n', len(R)); print('| kind | ' + ' | '.join(T) + ' | total |')
for k in rows: print('|', k, '|', ' | '.join(str(tab[(k, t)]) for t in T), '|', sum(tab[(k, t)] for t in T))
print('| total |', ' | '.join(str(sum(tab[(k, t)] for k in rows)) for t in T))
mk = collections.Counter()
for p in R:
    ks = kinds(cmd(p[3]))
    for k in ks: mk[k] += 1
print('mentions (a call counts in each kind it names)', mk.most_common())
w = [p for p in R if re.search(r"(cat|printf|echo)[^\n|;]*>>?\s*[^\s&]*(\.md|\.txt|\.brief)|<<[^\n]*>>?\s*\S+\.(md|txt|brief|py|sh)|>>?\s*\S+\.(md|brief)\s*<<", cmd(p[3]))]
print('calls that also write a file', len(w))
# Q2
B = [p for p in R if p[3]['n'] == 'Bash' and re.search(r"\b(grep|rg|sed|awk)\b", cmd(p[3]))]
print('Q2 population: Bash calls with grep/rg/sed/awk', len(B), 'grep/rg', sum(bool(re.search(r"\b(grep|rg)\b", cmd(p[3]))) for p in B), 'sed', sum(bool(re.search(r"\bsed\b", cmd(p[3]))) for p in B), 'awk', sum(bool(re.search(r"\bawk\b", cmd(p[3]))) for p in B))
Q = r"""('(?:[^']*)'|"(?:\\.|[^"\\])*"|[^\s;|&<>]+)"""
def pats(c):
    out = []
    for m in re.finditer(r"\b(?:e|f)?(?:grep|rg)\b((?:\s+-[\w=-]+(?:\s+\d+)?)*)\s+" + Q, c):
        out.append(('grep', m.group(2)))
    for m in re.finditer(r"\bsed\b(?:\s+-[nE]+)*\s+" + Q, c):
        out.append(('sed', m.group(1)))
    for m in re.finditer(r"\bawk\b(?:\s+-[Fv]\s*\S+)*\s+('(?:[^']*)')", c):
        out.append(('awk', m.group(1)))
    return out
def norm(s):
    s = s[1:-1] if s[:1] in "'\"" else s
    s = re.sub(r"\[0-9\]\+?", "N", s); s = re.sub(r"\d+", "N", s)
    return s[:60]
lit = collections.Counter(); sedk = collections.Counter(); percall = collections.Counter()
terms = {
 'finding heading (^### F-/^###)': r"###",
 'finding id F-n': r"F-|F\[|\bF\b",
 'severity words CRITICAL/MAJOR/MINOR': r"CRITICAL|MAJOR|MINOR|\[CRIT|severity",
 'finding counts findings_critical/major, blocking, count': r"findings_|blocking|\bcount|_count|findings=",
 'verdict': r"verdict|Verdict|VERDICT",
 'disposition': r"disposition",
 'closes:': r"closes",
 'source:': r"source",
 'quote / evidence': r"quote|Quote|evidence|Evidence|^>",
 'escalated / operator / decision': r"escalat|ESCALAT|operator|DECI|decision",
 'artifact sha / bytes / seal': r"sha|SHA|bytes|seal",
 'location (file/section/line) fields': r"section|location|file:|Location",
 'sections / markdown headings ^##': r"\^##(?!#)|\^#\{|\^## ",
 'repair_introduced / underived / derived': r"repair_introduced|underived|derived|derivation",
}
npat = 0
for p in B:
    ps = pats(cmd(p[3])); npat += bool(ps)
    seen = set()
    for t, s in ps:
        if t == 'sed':
            v = s[1:-1] if s[:1] in "'\"" else s
            sedk['line range N,Mp' if re.fullmatch(r"\s*[\d$]+(,[\d$+]+)?p(\s*;\s*[\d$]+(,[\d$]+)?p)*", v) else ('address by pattern /re/' if v.startswith('/') else ('substitute s///' if v.startswith('s') else 'other'))] += 1
            if not v.startswith('/'): continue
        seen.add(norm(s))
    for s in seen: lit[s] += 1
    joined = ' '.join(s for t, s in ps if not (t == 'sed' and not s.lstrip("'\"").startswith('/')))
    for name, rx in terms.items():
        if re.search(rx, joined): percall[name] += 1
print('calls with at least one parsed pattern', npat)
print('sed scripts', sedk.most_common())
print('top literal patterns (calls):');
for s, n in lit.most_common(25): print(n, repr(s))
print('distinct patterns', len(lit))
print('term -> calls whose pattern(s) contain it:');
for s, n in percall.most_common(): print(n, s)
# Read ranges
rd = [p for p in R if p[3]['n'] == 'Read']
print('Read', len(rd), 'with offset/limit', sum(bool(p[3]['a'].get('offset') or p[3]['a'].get('limit')) for p in rd))
