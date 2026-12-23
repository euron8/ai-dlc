"""Per-sprint, per-step roll-up of steps.csv. Usage: roll.py <OUT> [--seats | --classes]

--classes prints, per sprint, per step and per lead tool-call class (extract.py's classes.jsonl), per story: active h,
gap h, calls, tokens and lead $ (token-equivalent, API beside it), with the `other` share; it asserts the class-sum of
tokens equals segs.jsonl tok per (lead unit, step) and prints segs active minus class-sum active as the
"out-of-order overcount". `idle-wait` (time only, 0 calls, 0 tokens: the interval after a turn_duration record, with
compaction-recovery taking precedence) is printed after `other`; it is asserted to carry no call and no token.

--seats prints, per story, the lead and subagent figures separately for the cited step groups (pooled s317+s318,
then each sprint) and for every step per sprint: lead active h, lead $, subagent active h, subagent $.

Hours are GAP-INCLUSIVE: elapsed = active + op_wait + agent_wait, where the two waits are the time between
consecutive records longer than 300 s. That time is recorded separately as `gap` (extract.py) and printed beside
the hours; gap == op_wait + agent_wait is asserted against segs.jsonl.

Dollars come in two bases, always printed together:
  API $        list price of every call; a local-model call (qwen38flash-mlx) costs $0.
  token-equiv  the same, with each local-model call priced at the model that replaced it on that seat.
               LOCAL_REPLACED_BY names it. On the lead seat the local model was replaced by sonnet (the lead
               seat is sonnet in every sprint that has no local calls); no subagent seat ever ran local.
"""
import csv, collections, json, os, sys
P = {'opus': (4, 20, 0.2, 8), 'sonnet': (2, 10, 0.2, 4), 'haiku': (.1, .5, .01, .2), 'fable': (10, 50, .25, 20)}
# List prices, $ per million tokens (in, out, cache read, cache write at the one-hour rate = 2 x in). Source: the
# claude-api skill's model table, cached 2026-11-03: Sonnet 5.5 $2/$10, cache reads $0.10; Opus 5.5 $4/$20, cache reads
# $0.20; Fable 5.2 $8/$40, cache reads $0.20; Fable 5.1 $10/$50. The 'fable' row is Fable 5.1, the only fable model with
# a message-level usage record in graph's transcripts (271 subagent calls, s317 and s318). claude-fable-5-2 carries no
# message-level usage but does carry advisor iterations (666 messages, s322 to s323), which analyze.py keys as fable52.
# ROLL_PRICE_FIX (BL-1265 item 14): ON, sonnet cache reads are $0.10, the list price, and the 'fable52' row prices Fable
# 5.2 at its list price (cache write at the table's 2 x input); 0 keeps the $0.20 the table carried before and prices
# fable52 advisor columns at the 'fable' row (output byte-for-byte as before).
if os.environ.get("ROLL_PRICE_FIX") != "0":
    P['sonnet'] = (2, 10, 0.1, 4)
    P['fable52'] = (8, 40, 0.2, 16)
# The same table at the five-minute cache-write rate (1.25 x input), derived from P so the two cannot drift. P's cw is
# the one-hour rate (2 x input). Which rate is billed is not established, so roll_cachewrite.txt states both.
P5 = {f: (i, o, cr, 1.25 * i) for f, (i, o, cr, cw) in P.items()}
LOCAL = ('qwen38flash-mlx', 'qwen38flash', 'deepseek41')   # every local model family analyze.py has emitted
# ROLL_LOCAL_FAMILIES (BL-1265 item 23): ON, the local families graph's leads ran from s325 on are priced too; 0 leaves them
# out, so their calls cost $0 in the token-equivalent (output byte-for-byte as before).
if os.environ.get("ROLL_LOCAL_FAMILIES") != "0":
    LOCAL += ('qwen38flash-m5max', 'qwen4a3b', 'qwen4a3b-8bit')

def lsum(r, pre, k):
    return sum(float(r.get(f"{pre}_{m}_{k}", 0) or 0) for m in LOCAL)
HOSTED = ('opus', 'sonnet', 'haiku', 'fable')
# A sprint with local calls and no hosted calls on that seat has nothing to derive a price from. graph's own
# configuration at s314's start (git show 6a4469196:.claude/settings.json) names no lead model: it has no
# top-level "model" key, and aiDlcModels only maps role names to ids. So s314 is priced at the NEAREST sprint's
# hosted lead mix (s315) and labelled a fallback wherever printed.
FALLBACK = {314: 315, 322: 321, 323: 321, 324: 321}   # s322's, s323's and s324's lead seats ran only local models (qwen38flash, deepseek41)
# graph sprint-status.yaml at each close; s323's 18 is the count of story-<sprint>-<n> keys in
# _bmad-output/implementation-artifacts/sprint-status.yaml at 16fd227d9 (all done), which also equals the 18
# s323/stories/*.md files; the planning-artifacts copy is empty at that close (0 keys). Control: both files give 8
# at f7e60625b, s322's 8. s321 is still open, so its 25 is the planned count from
# _bmad-output/planning-artifacts/s321/sprint-status.yaml@e32f9ce2f (written once, a6afc3eba "6 epics, 25 stories").
STORIES = {317: 21, 318: 13, 319: 20, 320: 13, 321: 25, 322: 8, 323: 18, 324: 19}   # s324: 19 stories, all done at the s324 close (sprint-status.yaml of graph commit 4a66b7ce2). s322: 8 stories, all done at the s322 close (sprint-status.yaml of graph commit f7e60625b)

def hosted_mix(rows, pre):
    """{sprint: {family: calls}} over the pipeline bucket: the HOSTED calls on one seat, per sprint."""
    m = collections.defaultdict(lambda: collections.defaultdict(float))
    for r in rows:
        if r['bucket'] != 'pipeline': continue
        for f in HOSTED:
            m[int(r['sprint'])][f] += float(r.get(f"{pre}_{f}_calls", 0) or 0)
    return m

# BL-1174: each cache write is priced by the tier its record states (steps.csv columns <seat>_<family>_cw5m and _cw1h,
# from usage.cache_creation.ephemeral_5m_input_tokens and ephemeral_1h_input_tokens). The 5m tokens cost 1.25 x input,
# the 1h tokens cost P's cw (2 x input), and the remainder cw - cw5m - cw1h (records with no breakdown, or a breakdown
# that does not add up to cw) keeps P's cw, which is the pricing before this change. ROLL_CACHE_TIER=0 prices every
# write at P's cw again (a steps.csv with no cw5m or cw1h column does the same). The uniform P5 table is never tiered.
TIER = os.environ.get("ROLL_CACHE_TIER") != "0"

# ROLL_DERIVE_CONSTANTS=0 leaves STORIES and FALLBACK exactly as the hand constants above (output byte-for-byte the
# pre-derivation output). Otherwise, for every sprint in steps.csv's pipeline bucket, with <OUT>/edges.tsv present
# (EXTRACT_EDGES=derived, the default) and its close_sha not "-":
#   STORIES[n]  = the count of distinct story-<n>-<k> keys in
#                 _bmad-output/implementation-artifacts/sprint-status.yaml at close_sha of EXTRACT_GRAPH_REPO (read-only
#                 `git show`; default /Users/n8/git/graph);
#   FALLBACK[n] = the latest earlier sprint with hosted lead calls, set only for a sprint with local and no hosted lead calls.
# A derived value replaces the constant; where a constant exists and differs, one "DERIVED-CONSTANTS DISAGREE" line is
# printed. A sprint whose count cannot be read keeps its constant and prints a "DERIVED-CONSTANTS UNREAD" line.
DERIVE = os.environ.get("ROLL_DERIVE_CONSTANTS") != "0"

# ROLL_ADVISOR (BL-1265 item 13; extract.py and analyze.py read the same switch and carry the tokens into steps.csv's
# adv_<seat>_<family>_<i|w|r|o|n> columns): ON, one "ADVISOR" line per sprint after its TOTAL line prices the server-side
# advisor iterations' input and output tokens, each by its own model's family (P5 = P for those two). Their cache columns
# are carried but not priced: the message's top-level cache_creation_input_tokens already sums over its iterations
# (extract.py's tier_split note), so pricing them again would count them twice (graph's iterations carry 0 cache tokens),
# for the pipeline bucket (the bucket every TOTAL figure covers, the TOTAL figures
# themselves unchanged) and for every bucket, lead and subagent apart. 0 prints no such line.
ADVISOR = os.environ.get("ROLL_ADVISOR") != "0"
# ROLL_PER_STORY_ROW (BL-1265 item 18): ON, one line per sprint with stories prints "hours per story without operator and
# long agent waits" = (elapsed - operator wait - long agent wait) / stories, from the TOTAL line's own columns (long agent
# wait is agentwait, the gaps over 300 s not booked to the operator). 0 prints no such line.
PER_STORY_ROW = os.environ.get("ROLL_PER_STORY_ROW") != "0"

def adv_usd(r, seat):
    """(dollars, iterations) of one steps.csv row's advisor-iteration columns for one seat (ROLL_ADVISOR)."""
    t = n = 0
    for f in list(P5) + ([] if 'fable52' in P5 else ['fable52']):
        i, o = P5.get(f, P5['fable'])[:2]
        g = lambda k: float(r.get(f"adv_{seat}_{f}_{k}", 0) or 0)
        t += (g('i') * i + g('o') * o) / 1e6; n += g('n')
    return t, n

def derive_constants(out, rows):
    if not DERIVE: return
    import re, subprocess
    try: edges = [l.rstrip('\n').split('\t') for l in open(os.path.join(out, 'edges.tsv'))][1:]
    except OSError: return
    repo = os.environ.get("EXTRACT_GRAPH_REPO") or "/Users/n8/git/graph"
    pop = sorted({int(r['sprint']) for r in rows if r['bucket'] == 'pipeline'})
    sha = {int(e[0]): e[2] for e in edges if len(e) >= 3 and e[2] != '-'}
    for n in pop:
        if n not in sha: continue
        p = subprocess.run(["git", "-C", repo, "show", f"{sha[n]}:_bmad-output/implementation-artifacts/sprint-status.yaml"],
                           capture_output=True, text=True)
        keys = set(re.findall(rf"^\s*(story-{n}-\d+)[^:\s]*\s*:", p.stdout, re.M)) if p.returncode == 0 else set()
        if not keys: print(f"DERIVED-CONSTANTS UNREAD: s{n} story count at {sha[n][:9]} (kept constant {STORIES.get(n)})"); continue
        if n in STORIES and STORIES[n] != len(keys):
            print(f"DERIVED-CONSTANTS DISAGREE: s{n} STORIES constant {STORIES[n]} derived {len(keys)} at {sha[n][:9]}; derived used")
        STORIES[n] = len(keys)
    for seat in ('lead',):
        HM = hosted_mix(rows, seat)
        loc = collections.defaultdict(float)
        for r in rows:
            if r['bucket'] == 'pipeline': loc[int(r['sprint'])] += lsum(r, seat, 'calls')
        for n in pop:
            if sum(HM[n].values()) > 0 or loc[n] <= 0: continue
            prev = [m for m in pop if m < n and sum(HM[m].values()) > 0]
            if not prev: continue
            if n in FALLBACK and FALLBACK[n] != prev[-1]:
                print(f"DERIVED-CONSTANTS DISAGREE: s{n} FALLBACK constant {FALLBACK[n]} derived {prev[-1]}; derived used")
            FALLBACK[n] = prev[-1]

def usd(r, pre, tokeq=False, mix=None, prices=P, tier=None):
    t = 0
    tier = (TIER and prices is P) if tier is None else tier
    for f, (i, o, cr, cw) in prices.items():
        g = lambda k: float(r.get(f"{pre}_{f}_{k}", 0) or 0)
        t += (g('in') * i + g('out') * o + g('cr') * cr + g('cw') * cw) / 1e6
        if tier: t -= g('cw5m') * (cw - 1.25 * i) / 1e6
    if tokeq:
        # Local calls are priced at the count-weighted price of THAT sprint's hosted calls on the same seat.
        # No hosted calls on the seat in that sprint: nothing to derive from, the figure is PENDING (returns None).
        n = sum((mix or {}).values())
        if n <= 0:
            return None if lsum(r, pre, "calls") else t
        i, o, cr, cw = (sum(mix.get(f, 0) * prices[f][k] for f in HOSTED) / n for k in range(4))
        g = lambda k: lsum(r, pre, k)
        t += (g('in') * i + g('out') * o + g('cr') * cr + g('cw') * cw) / 1e6
    return t

def calls(r, pre):
    c = collections.Counter()
    for k, v in r.items():
        if k.startswith(pre + '_') and k.endswith('_calls') and float(v or 0):
            c[k[len(pre) + 1:-6]] += float(v)
    return c

def step_base(st):
    """roll.py's step grouping: gate-validation[x] rolls up as gate[x], any other [suffix] is dropped."""
    return st.split('[')[0] if not st.startswith('gate-validation') else 'gate[' + st[16:-1] + ']'

# Step groups the backlog's Outcome measured: lines cite. None = the whole bucket.
GROUPS = [
    ('stories-test-strategy', 'pipeline', {'stories-test-strategy'}),
    ('route plus artifact-consolidation plus pre-step', 'pipeline', {'route', 'artifact-consolidation', 'pre-step'}),
    ('the whole pipeline bucket', 'pipeline', None),
    ('architecture', 'pipeline', {'architecture'}),
    ('requirements', 'pipeline', {'requirements'}),
    ('sprint-review plus gate-validation[sprint-review]', 'pipeline', {'sprint-review', 'gate[sprint-review]'}),
    ('the ai-dlc-update bucket', 'ai-dlc-update', None),
]
POPS = [('before s317+s318 pooled', (317, 318)), ('s317', (317,)), ('s318', (318,)), ('s319', (319,)), ('s320', (320,)), ('s321', (321,)), ('s322', (322,))]

def seat_sum(rows, HM, bucket, steps, sprints):
    """Sums one population's steps.csv rows per seat. Hours are gap-inclusive lead-segment elapsed; lead active
    is active_h; subagent active is sub_active_h summed over subagents (it can exceed elapsed). Dollars use usd()
    with hosted_mix(), exactly as the main roll-up does, including the FALLBACK and PENDING handling."""
    T = collections.defaultdict(float)
    for r in rows:
        if r['bucket'] != bucket: continue
        n = int(r['sprint'])
        if n not in sprints: continue
        if steps is not None and step_base(r["step"]) not in steps: continue
        T['el'] += float(r['elapsed_h']); T['act'] += float(r['active_h'])
        T['gap'] += float(r['agent_wait_h']) + float(r['op_wait_h']); T['subh'] += float(r['sub_active_h'])
        for seat in ('lead', 'sub'):
            api = usd(r, seat); mix = HM[seat][n]
            if sum(mix.values()) <= 0 and n in FALLBACK: mix = HM[seat][FALLBACK[n]]
            te = usd(r, seat, True, mix)
            if te is None: T['pending'] += 1; te = api
            T[seat + '$'] += api; T[seat + '$e'] += te
            T[seat + 'tok'] += sum(float(v or 0) for c, v in r.items() if c.startswith(seat + '_') and c.endswith(('_in', '_out', '_cr', '_cw')))
            for c, v in r.items():
                if c.startswith(seat + '_') and c.endswith('_calls'):
                    T[seat + 'calls'] += float(v or 0)
                    if c in {f"{seat}_{m}_calls" for m in LOCAL}: T[seat + 'local'] += float(v or 0)
    return T

def money(te, api):
    return f"${te:.1f}" if f"{te:.1f}" == f"{api:.1f}" else f"${te:.1f} (API ${api:.1f})"

def seat_line(T, sn):
    te = T['lead$e'] + T['sub$e']; api = T['lead$'] + T['sub$']
    share = 100 * T['leadlocal'] / T['leadcalls'] if T['leadcalls'] else 0
    return (f"{T['el']/sn:.2f} h gap-inclusive (gap {T['gap']/sn:.2f} h), token-equivalent ${te/sn:.1f} (API ${api/sn:.1f}), "
            f"{(T['leadtok'] + T['subtok'])/sn/1e6:.1f}M tokens; lead active {T['act']/sn:.2f} h, lead {money(T['lead$e']/sn, T['lead$']/sn)}, "
            f"subagent active {T['subh']/sn:.2f} h, subagent {money(T['sub$e']/sn, T['sub$']/sn)}; "
            f"lead-seat local share {share:.0f}% of {T['leadcalls']:.0f} calls" + (f"; PENDING rows {T['pending']:.0f}" if T['pending'] else ""))

def seats(rows):
    HM = {seat: hosted_mix(rows, seat) for seat in ('lead', 'sub')}
    print(f"per story; STORIES = {STORIES}; $ token-equivalent, API beside it where it differs")
    print("== cited step groups")
    for label, bucket, steps in GROUPS:
        print(f"-- {label} [{bucket}]")
        for pl, ns in POPS:
            sn = sum(STORIES[n] for n in ns)
            print(f"   {pl} ({sn} stories): " + seat_line(seat_sum(rows, HM, bucket, steps, set(ns)), sn))
    print("== every step, per sprint")
    keys = sorted({(r["bucket"], step_base(r["step"])) for r in rows if int(r['sprint']) in STORIES})
    for bucket, st in keys:
        for n in sorted(STORIES):
            T = seat_sum(rows, HM, bucket, {st}, {n})
            if T['el'] or T['subh'] or T['leadcalls'] or T['subcalls']:
                print(f"   s{n} {bucket} {st} ({STORIES[n]} stories): " + seat_line(T, STORIES[n]))

def analyze_defs():
    """RELABEL and fam() exactly as the s317-s318 analyze.py defines them (read from its source, not restated)."""
    import ast
    p = os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', '..', 'pipeline-efficiency-s317-s318', 'scripts', 'analyze.py')
    tree = ast.parse(open(p).read()); ns = {}
    for n in tree.body:
        if (isinstance(n, ast.Assign) and any(getattr(t, 'id', None) == 'RELABEL' for t in n.targets)) or \
           (isinstance(n, ast.FunctionDef) and n.name == 'fam'):
            exec(compile(ast.Module([n], []), p, 'exec'), ns)
    return ns['RELABEL'], ns['fam']

CLASS_ORDER = ('dispatch', 'merge', 'repair', 'gate-run', 'step-reread', 'compaction-recovery', 'snapshot', 'other', 'idle-wait')

def classes(out):
    """Per sprint, step and class (lead seat, pipeline bucket): active h, gap h, calls, lead $ per story. Asserts the
    class-sum of tokens equals segs tok per (lead unit, step) and prints the active-h difference against segs."""
    RELABEL, fam = analyze_defs()
    rows = list(csv.DictReader(open(out + '/steps.csv')))
    derive_constants(out, rows)
    HM = hosted_mix(rows, 'lead')
    units = [json.loads(l) for l in open(os.path.join(out, 'units.jsonl'))]
    bucket = {}
    for u in units:
        if u['kind'] != 'lead': continue
        bucket[u['sess']] = 'pipeline' if any(k.split('|', 1)[0] != 'pre-step' for k in u['tok']) else 'not-pipeline'
    segs = {}; cls = collections.defaultdict(list)
    for l in open(os.path.join(out, 'segs.jsonl')):
        s = json.loads(l)
        if s['kind'] == 'lead': segs[(s['unit'], s['step'], s['sprint'])] = s   # a segment that crosses a sprint edge is one row per sprint
    for l in open(os.path.join(out, 'classes.jsonl')):
        c = json.loads(l); cls[(c['unit'], c['step'], c['sprint'])].append(c)
    def toks(tok): return {m: list(d) + [0] * (7 - len(d)) for m, d in (tok or {}).items()}
    bad = 0
    for k in set(segs) | set(cls):
        want = toks(segs[k].get('tok')) if k in segs else {}
        got = {}
        for c in cls.get(k, []):
            for m, d in c['tok'].items():
                g = got.setdefault(m, [0] * 7)
                for i in range(len(d)): g[i] += d[i]
        if got != want: bad += 1
    print(f"class tokens == segs tok (in, cw, cr, out, calls, cw5m, cw1h per model) on {len(set(segs) | set(cls)) - bad} of {len(set(segs) | set(cls))} (lead unit, step, sprint) rows")
    if bad: print("INVARIANT FAILED: class token sum differs from segs"); sys.exit(1)
    # idle-wait is time only: a row of it carrying a call or a token would mean extract.py charged a usage-bearing
    # message to it, and the class-sum above would still balance.
    iw = [c for l in cls.values() for c in l if c['cls'] == 'idle-wait' and (c['calls'] or c['tok'])]
    print(f"idle-wait rows carrying calls or tokens: {len(iw)}")
    if iw: print("INVARIANT FAILED: idle-wait carries calls or tokens"); sys.exit(1)
    # (sprint, step_base) -> class -> sums; segs active per (sprint, step_base) for the overcount line.
    A = collections.defaultdict(lambda: collections.defaultdict(lambda: collections.defaultdict(float)))
    SA = collections.defaultdict(float)
    for (unit, st, _sp), s in segs.items():
        if bucket.get(s['sess']) != 'pipeline' or s['sprint'] not in STORIES: continue
        SA[(s['sprint'], step_base(RELABEL.get((s['sess'], st), st)))] += s['active']
        for c in cls.get((unit, st, _sp), []):
            a = A[(s['sprint'], step_base(RELABEL.get((s['sess'], st), st)))][c['cls']]
            a['act'] += c['active']; a['gap'] += c['gap']; a['calls'] += c['calls']
            for m, d in c['tok'].items():
                f = fam(m)
                for i, n in enumerate(('in', 'cw', 'cr', 'out', 'calls', 'cw5m', 'cw1h')):
                    if i < len(d): a[f"lead_{f}_{n}"] += d[i]
    print("per story, lead seat, pipeline bucket; h = transcript-timestamp hours on the monotone clock; "
          "lead $ token-equivalent and API; STORIES =", STORIES)
    for n in sorted(STORIES):
        sn = STORIES[n]; mix = HM[n]
        if sum(mix.values()) <= 0 and n in FALLBACK: mix = HM[FALLBACK[n]]
        tot = collections.defaultdict(lambda: collections.defaultdict(float))
        print(f"== s{n} ({sn} stories)")
        stps = sorted({st for (m, st) in A if m == n})
        for st in stps:
            C = A[(n, st)]
            ca = sum(c['act'] for c in C.values())
            print(f"  -- {st}: segs active {SA[(n, st)]/3600:.2f} h, class-sum active {ca/3600:.2f} h, "
                  f"out-of-order overcount {(SA[(n, st)] - ca)/3600:.2f} h")
            for k in CLASS_ORDER:
                if k not in C: continue
                c = C[k]; api = usd(c, 'lead'); te = usd(c, 'lead', True, mix)
                te = api if te is None else te
                c['api'] = api; c['te'] = te
                for x, v in c.items(): tot[k][x] += v
                tk = sum(v for x, v in c.items() if x.startswith('lead_') and x.endswith(('_in', '_cw', '_cr', '_out')))
                print(f"     {k:20} active {c['act']/3600/sn:6.3f} h  gap {c['gap']/3600/sn:6.3f} h  calls {c['calls']/sn:6.1f}  "
                      f"tok {tk/sn/1e6:6.2f}M  lead token-eq ${te/sn:.2f} API ${api/sn:.2f}")
            ta = sum(c['act'] for c in C.values()); tc = sum(c['calls'] for c in C.values())
            tt = sum(c['te'] for c in C.values())
            o = C.get('other', {})
            print(f"     other share: active {100*o.get('act', 0)/ta if ta else 0:.0f}%, calls {100*o.get('calls', 0)/tc if tc else 0:.0f}%, "
                  f"$ {100*o.get('te', 0)/tt if tt else 0:.0f}%")
        ta = sum(c['act'] for c in tot.values()); tc = sum(c['calls'] for c in tot.values()); tt = sum(c['te'] for c in tot.values())
        o = tot.get('other', {})
        print(f"  s{n} all steps: " + ', '.join(f"{k} {tot[k]['act']/3600/sn:.2f} h token-eq ${tot[k]['te']/sn:.1f} API ${tot[k]['api']/sn:.1f}" for k in CLASS_ORDER if k in tot))
        print(f"  s{n} other share: active {100*o.get('act', 0)/ta if ta else 0:.0f}%, calls {100*o.get('calls', 0)/tc if tc else 0:.0f}%, "
              f"$ {100*o.get('te', 0)/tt if tt else 0:.0f}%")

if __name__ == '__main__':
    if len(sys.argv) > 2 and sys.argv[2] == '--classes':
        classes(sys.argv[1]); sys.exit(0)
    if len(sys.argv) > 2 and sys.argv[2] == '--seats':
        _r = list(csv.DictReader(open(sys.argv[1] + '/steps.csv'))); derive_constants(sys.argv[1], _r)
        seats(_r); sys.exit(0)
    rows = list(csv.DictReader(open(sys.argv[1] + '/steps.csv')))
    derive_constants(sys.argv[1], rows)
    HM = {seat: hosted_mix(rows, seat) for seat in ('lead', 'sub')}
    PENDING = set(); FB = set()
    A = collections.defaultdict(lambda: collections.defaultdict(float))
    MIX = collections.defaultdict(collections.Counter)
    ADV = collections.defaultdict(float)   # ROLL_ADVISOR: (sprint, scope, seat, '$' | 'n') -> sum; scope pipeline | all
    for r in rows:
        if ADVISOR:
            for seat in ('lead', 'sub'):
                d, k = adv_usd(r, seat)
                ni = sum(float(v or 0) for c, v in r.items() if c.startswith(f"adv_{seat}_") and c.endswith('_n'))
                for scope in (('pipeline', 'all') if r['bucket'] == 'pipeline' else ('all',)):
                    ADV[(int(r['sprint']), scope, seat, '$')] += d; ADV[(int(r['sprint']), scope, seat, 'n')] += k
                    ADV[(int(r['sprint']), scope, seat, 'unpriced')] += ni - k
        if r['bucket'] != 'pipeline': continue
        st = r['step']; base = st.split('[')[0] if not st.startswith('gate-validation') else 'gate[' + st[16:-1] + ']'
        n = int(r['sprint'])
        a = A[(n, base)]
        a['el'] += float(r['elapsed_h']); a['act'] += float(r['active_h']); a['aw'] += float(r['agent_wait_h']); a['op'] += float(r['op_wait_h'])
        a['lead$'] += usd(r, 'lead'); a['sub$'] += usd(r, 'sub')
        a['lead$5'] += usd(r, 'lead', prices=P5); a['sub$5'] += usd(r, 'sub', prices=P5)
        a['lead$1h'] += usd(r, 'lead', tier=False); a['sub$1h'] += usd(r, 'sub', tier=False)
        for seat in ('lead', 'sub'):
            mix = HM[seat][n]
            if sum(mix.values()) <= 0 and n in FALLBACK:
                mix = HM[seat][FALLBACK[n]]
                if lsum(r, seat, "calls"): FB.add(n)
            v = usd(r, seat, True, mix)
            if v is None: PENDING.add(n); v = usd(r, seat)
            for pin in ('sonnet', 'opus'):   # bracket: every local call at one model's price
                a[seat + '$' + pin] += usd(r, seat, True, {pin: 1.0})
            a[seat + '$e'] += v
            v5 = usd(r, seat, True, mix, prices=P5)
            a[seat + '$e5'] += usd(r, seat, prices=P5) if v5 is None else v5
            v1 = usd(r, seat, True, mix, tier=False)
            a[seat + '$e1h'] += usd(r, seat, tier=False) if v1 is None else v1
        a['subh'] += float(r['sub_active_h']); a['comp'] += float(r['compactions'])
        a['tok'] += sum(float(v or 0) for c, v in r.items() if c.endswith(('_in', '_out', '_cr', '_cw')))
        for seat in ('lead', 'sub'):
            for f, c in calls(r, seat).items(): MIX[(n, seat)][f] += c
    # extractor invariant: every segment's gap equals its op_wait + agent_wait
    bad = 0; nseg = 0
    for l in open(os.path.join(sys.argv[1], 'segs.jsonl')):
        sg = json.loads(l); nseg += 1
        if abs(sg.get('gap', -1) - sg['op_wait'] - sg['agent_wait']) > 1e-6: bad += 1
    print(f"extractor gap == op_wait + agent_wait on {nseg - bad} of {nseg} segments")
    sprints = sorted({k[0] for k in A})
    steps = sorted({k[1] for k in A})
    order = ['pre-step', 'carry-over-evaluation', 'requirements', 'gate[requirements]', 'architecture', 'gate[architecture]', 'stories-test-strategy', 'gate[stories-test-strategy]', 'implementation', 'gate[implementation]', 'sprint-review', 'gate[sprint-review]', 'deploy-validate', 'retro']
    steps = [s for s in order if s in steps] + [s for s in steps if s not in order]
    show = [n for n in sprints if n >= 317]
    print("hours are gap-inclusive (active + gaps over 300 s); $ = API list price, local calls $0; $e = token-equivalent")
    print(f"{'step':32}" + ''.join(f"| s{n} el/act h  $API/$e".ljust(34) for n in show))
    for s in steps:
        line = f"{s:32}"
        for n in show:
            a = A.get((n, s))
            line += (f"| {a['el']:5.1f}/{a['act']:4.1f}  ${a['lead$'] + a['sub$']:6.0f}/${a['lead$e'] + a['sub$e']:6.0f}".ljust(34) if a else "| -".ljust(34))
        print(line)
    print()
    print("lead-seat HOSTED calls per sprint (the price basis for that sprint's local calls):")
    for n in sprints:
        print(f"  s{n}: " + ', '.join(f"{f} {HM['lead'][n][f]:.0f}" for f in HOSTED))
    print()
    for n in sprints:
        T = collections.defaultdict(float)
        for (m, s), a in A.items():
            if m == n:
                for k, v in a.items(): T[k] += v
        api = T['lead$'] + T['sub$']; te = T['lead$e'] + T['sub$e']
        sn = STORIES.get(n)
        if n in PENDING:
            tes = "PENDING (no hosted lead calls to derive a price from)"; tep = "PENDING"
        else:
            bl = (T['lead$sonnet'] + T['sub$sonnet'], T['lead$opus'] + T['sub$opus'])
            tes = f"${te:.0f} (lead {T['lead$e']:.0f} sub {T['sub$e']:.0f})" + (f" [FALLBACK: s{FALLBACK[n]} hosted lead mix]" if n in FB else "") + f" bracket sonnet ${bl[0]:.0f} .. opus ${bl[1]:.0f}"
            tep = (f"${te/sn:.1f} (bracket {bl[0]/sn:.1f}..{bl[1]/sn:.1f})") if sn else ""
        per = f" | per story ({sn}): {T['el']/sn:.1f}h, API ${api/sn:.1f}, token-eq {tep}" if sn else ""
        print(f"s{n} TOTAL elapsed {T['el']:.1f}h gap-inclusive (active {T['act']:.1f}h + gap {T['aw'] + T['op']:.1f}h = agentwait {T['aw']:.1f}h + opwait {T['op']:.1f}h) "
              f"| API ${api:.0f} (lead {T['lead$']:.0f} sub {T['sub$']:.0f}) | token-eq {tes} "
              f"| subagent-h {T['subh']:.0f} tokens {T['tok']/1e9:.2f}B compactions {T['comp']:.0f}{per}")
        if ADVISOR:
            g = lambda sc, se, k: ADV[(n, sc, se, k)]
            pl, ps, al, as_ = g('pipeline', 'lead', '$'), g('pipeline', 'sub', '$'), g('all', 'lead', '$'), g('all', 'sub', '$')
            un = g('all', 'lead', 'unpriced') + g('all', 'sub', 'unpriced')
            print(f"s{n} ADVISOR server-side advisor iterations (not in the TOTAL line) | pipeline ${pl + ps:.1f} (lead {pl:.1f} sub {ps:.1f}; "
                  f"{g('pipeline', 'lead', 'n') + g('pipeline', 'sub', 'n'):.0f} iterations), API with advisor ${api + pl + ps:.0f} "
                  f"| every bucket ${al + as_:.1f} (lead {al:.1f} sub {as_:.1f}; {g('all', 'lead', 'n') + g('all', 'sub', 'n'):.0f} iterations)"
                  + (f" | UNPRICED iterations {un:.0f}" if un else ""))
        if PER_STORY_ROW and sn:
            print(f"s{n} hours per story without operator and long agent waits {(T['el'] - T['op'] - T['aw'])/sn:.2f} "
                  f"((elapsed {T['el']:.1f}h - opwait {T['op']:.1f}h - agentwait {T['aw']:.1f}h) / {sn} stories)")
        for seat in ('lead', 'sub'):
            c = MIX[(n, seat)]; tot = sum(c.values()) or 1
            print(f"     {seat} model mix (calls): " + ', '.join(f"{f} {v:.0f} ({100*v/tot:.0f}%)" for f, v in c.most_common()))
    # Three cache-write pricings, per sprint, beside roll.txt (which is tiered unless ROLL_CACHE_TIER=0): every write at
    # the one-hour rate (2 x input, the pricing before BL-1174), every write at the five-minute rate (1.25 x input), and
    # each write at its recorded tier (what roll.txt prints by default). Same rows, same mixes.
    with open(os.path.join(sys.argv[1], 'roll_cachewrite.txt'), 'w') as fh:
        fh.write("cache-write pricing: all-1h = 2 x input (roll.py P, tier off), all-5m = 1.25 x input (P5), tiered = each write at its recorded tier (roll.txt default); pipeline bucket; $ per sprint\n")
        for n in sprints:
            T = collections.defaultdict(float)
            for (m, s_), a in A.items():
                if m == n:
                    for k, v in a.items(): T[k] += v
            for basis, k1, k5, kt in (('API', '$1h', '$5', '$'), ('token-eq', '$e1h', '$e5', '$e')):
                l1, s1, l5, s5, lt, st = T['lead' + k1], T['sub' + k1], T['lead' + k5], T['sub' + k5], T['lead' + kt], T['sub' + kt]
                fh.write(f"s{n} {basis}: lead 1h {l1:.1f} 5m {l5:.1f} tiered {lt:.1f} | subagent 1h {s1:.1f} 5m {s5:.1f} tiered {st:.1f} | total 1h {l1 + s1:.1f} 5m {l5 + s5:.1f} tiered {lt + st:.1f}\n")
