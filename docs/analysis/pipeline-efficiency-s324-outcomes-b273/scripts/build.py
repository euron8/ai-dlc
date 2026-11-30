import sys, re, os
D = sys.argv[1]
SRC = '/Users/n8/git/ai-dlc-wt-273-efficiency/docs/backlog.md'
lines = open(SRC).read().split('\n')
CITE = 'Value citation (borrowed for this check only, not a claim about this entry): docs/analysis/bl583-outside-families-b263.md:74 "six silent-failure redirects".'
def entry_range(bl):
    s = next(i for i, l in enumerate(lines) if l.startswith(f'## {bl} — '))
    e = next((i for i in range(s + 1, len(lines)) if lines[i].startswith('## BL-')), len(lines))
    return s, e
def build(bl, para_file, variant, outname):
    s, e = entry_range(bl)
    ent = lines[s:e]
    para = open(para_file).read().rstrip('\n').split('\n')
    if variant in ('judged', 'judged_stamp', 'judged_cite', 'mal_nofig', 'mal_noscript', 'mal_noseat', 'mal_nosprint', 'mal_notokens'):
        # remove an earlier anchored Outcome measured paragraph and Verdict line so this one is the first the validator reads
        out = []; skip = False
        for l in ent:
            if re.match(r'^(<br>)?(\*\*)?Outcome measured:', l): skip = True; continue
            if skip:
                if l.strip() == '': skip = False
                continue
            if re.match(r'^(<br>)?(\*\*)?Verdict:', l): continue
            out.append(l)
        ent = out
    # strip trailing blanks
    while ent and ent[-1].strip() == '': ent.pop()
    p = list(para)
    ptxt = p[0]
    if variant == 'judged_cite':
        ptxt = ptxt + ' ' + CITE
    if variant == 'mal_nofig':
        ptxt = re.sub(r'\bbefore\b', 'earlier', ptxt); ptxt = re.sub(r'\bafter\b', 'later', ptxt); ptxt = re.sub(r'(\$?[0-9][0-9.,]*[a-zA-Z% ]{0,3}) to (\$?[0-9])', r'\1 and \2', ptxt)
    if variant == 'mal_noscript':
        ptxt = re.sub(r'[A-Za-z0-9_./-]*/[A-Za-z0-9_./-]*\.(py|sh)', 'the script', ptxt)
    if variant == 'mal_noseat':
        ptxt = re.sub(r'(?i)subagent', 'workers', ptxt)
    if variant == 'mal_nosprint':
        ptxt = re.sub(r'\bs324\b', 'the latest sprint', ptxt); ptxt = re.sub(r'\bs3[0-9][0-9]\b', 'a sprint', ptxt)
    if variant == 'mal_notokens':
        ptxt = re.sub(r'[0-9.]+M tokens', 'many tokens', ptxt)
    p[0] = ptxt
    add = ['', ] + p
    if variant in ('judged_stamp', 'judged_cite', 'mal_nofig', 'mal_noscript', 'mal_noseat', 'mal_nosprint', 'mal_notokens', 'append_stamp'):
        add = ['', '**LANDED (v0.1282.0).** scratch stamp for the validator check only.'] + add
    new = lines[:s] + ent + add + [''] + lines[e:]
    open(outname, 'w').write('\n'.join(new))
bl, pf, var, out = sys.argv[2:6]
build(bl, pf, var, out)
