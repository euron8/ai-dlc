import sys, csv, importlib.util, collections, os
D = "/private/tmp/claude-501/s/654607012075/scratchpad/bl1175.vwL6/"
spec = importlib.util.spec_from_file_location("roll_scratch", D + "a/pipeline-efficiency-s317-s320/scripts/roll.py")
roll = importlib.util.module_from_spec(spec); sys.argv = ["x"]; spec.loader.exec_module(roll)
PLAN = ["carry-over-evaluation", "requirements", "architecture", "stories-test-strategy"]
STEPS = set(PLAN) | {roll.step_base("gate-validation[%s]" % p) for p in PLAN}
print("planning step set (roll.step_base):", sorted(STEPS))
for name in ("outoff",):
    rows = list(csv.DictReader(open(D + name + "/steps.csv")))
    HM = {seat: roll.hosted_mix(rows, seat) for seat in ("lead", "sub")}
    print("==", name)
    for n in (321, 322, 323, 324, 325):
        sn = roll.STORIES[n]
        T = roll.seat_sum(rows, HM, "pipeline", STEPS, {n})
        op = sum(float(r["op_wait_h"]) for r in rows if r["bucket"] == "pipeline" and int(r["sprint"]) == n and roll.step_base(r["step"]) in STEPS)
        aw = sum(float(r["agent_wait_h"]) for r in rows if r["bucket"] == "pipeline" and int(r["sprint"]) == n and roll.step_base(r["step"]) in STEPS)
        comp = sum(float(r["compactions"]) for r in rows if r["bucket"] == "pipeline" and int(r["sprint"]) == n and roll.step_base(r["step"]) in STEPS)
        print(f"s{n} ({sn} stories): elapsed {T['el']:.1f} h, less operator wait {T['el']-op:.1f} h (operator wait {op:.1f}, agent wait {aw:.1f}, lead active {T['act']:.1f}, subagent active {T['subh']:.1f}), "
              f"token-eq ${T['lead$e']+T['sub$e']:.0f} (API ${T['lead$']+T['sub$']:.0f}; lead ${T['lead$e']:.0f}/{T['lead$']:.0f}, sub ${T['sub$e']:.0f}/{T['sub$']:.0f}), "
              f"lead calls {T['leadcalls']:.0f}, compactions {comp:.0f}, tokens {(T['leadtok']+T['subtok'])/1e6:.0f}M, pending {T.get('pending',0):.0f}; "
              f"per story: {T['el']/sn:.2f} h, ${(T['lead$e']+T['sub$e'])/sn:.1f}")
        for st in PLAN:
            S = {st, roll.step_base("gate-validation[%s]" % st)}
            t = roll.seat_sum(rows, HM, "pipeline", S, {n})
            o2 = sum(float(r["op_wait_h"]) for r in rows if r["bucket"] == "pipeline" and int(r["sprint"]) == n and roll.step_base(r["step"]) in S)
            print(f"     {st:24} el {t['el']:5.1f} h (op {o2:4.1f}) lead act {t['act']:4.1f} sub-act {t['subh']:5.1f} ${t['lead$e']+t['sub$e']:6.0f} API ${t['lead$']+t['sub$']:6.0f} leadcalls {t['leadcalls']:5.0f} tokens {(t['leadtok']+t['subtok'])/1e6:5.0f}M sub-tokens {t['subtok']/1e6:5.0f}M")
