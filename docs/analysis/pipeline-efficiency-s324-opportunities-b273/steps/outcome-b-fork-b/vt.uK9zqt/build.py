import sys, re
src, label, para_file, out, mode = sys.argv[1:6]
lines = open(src).read().split('\n')
para = open(para_file).read().rstrip('\n').split('\n')
# mutate the paragraph per mode
txt = '\n'.join(para)
if mode == 'nobefore':     # malformed: drops the words before/after -> NO-FIGURES
    txt = re.sub(r'\b[Bb]efore\b', 'earlier', txt); txt = re.sub(r'\b[Aa]fter\b', 'later', txt)
    txt = re.sub(r'\$?[0-9][0-9.,]*( ?[a-z%]{1,4})? to \$?[0-9]', 'N/A to N', txt) if False else txt
elif mode == 'noscript':   # drops every script path -> NO-SCRIPT
    txt = re.sub(r'`[^`]*\.(py|sh)`', '`x`', txt)
elif mode == 'noseat':     # drops the subagent seat word -> SHAPE
    txt = re.sub(r'[Ss]ubagents?', 'worker', txt)
elif mode == 'nofig':
    txt = re.sub(r'\b[Bb]efore\b', 'earlier', txt); txt = re.sub(r'\b[Aa]fter\b', 'later', txt); txt = txt.replace(' to ', ' towards ')
elif mode == 'cited':      # CONTROL ONLY: a syntactically qualifying citation from BL-512 appended, to show the arm accepts a resolving one
    txt = txt.replace('Not measured:', 'Value citation (arm control, BL-512 s323 catch row): `docs/analysis/step-value-b256/bl512/s323-catches.md:76 "| 1 | planning-20261118T025210Z | planning, Check 2 |"`. Not measured:')
elif mode == 'noverdict':  # drops the Verdict line -> NO-DIRECTION
    txt = re.sub(r'\nVerdict:.*$', '', txt, flags=re.M)
elif mode == 'fellrose':   # Verdict says fell while the figures rose -> FELL-ROSE
    txt = txt.replace('Verdict: implementation did not fall.', 'Verdict: implementation fell.')
para = txt.split('\n')
# find the entry
start = next(i for i, l in enumerate(lines) if l.startswith('## ' + label + ' '))
end = next((i for i in range(start + 1, len(lines)) if lines[i].startswith('## ')), len(lines))
ver = max(i for i in range(start, end) if lines[i].startswith('verify:'))
ins = ['**LANDED (v0.1282.0).** scratch stamp for the validator test only.', ''] + para + ['']
lines[ver:ver] = ins
open(out, 'w').write('\n'.join(lines))
