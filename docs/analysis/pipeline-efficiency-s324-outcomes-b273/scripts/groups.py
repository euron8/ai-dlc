import sys, csv, importlib.util
D = "/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/"
spec = importlib.util.spec_from_file_location("roll_scratch", D + "outcome-c.aBEUe3/roll_scratch.py")
roll = importlib.util.module_from_spec(spec); sys.argv = ["x"]; spec.loader.exec_module(roll)
G = {"sprint-review+gate": {"sprint-review", roll.step_base("gate-validation[sprint-review]")},
     "deploy-validate+gate": {"deploy-validate", roll.step_base("gate-validation[deploy-validate]")},
     "retro+gate": {"retro", roll.step_base("gate-validation[retro]")}}
def line(T, tag):
    te = T['lead$e'] + T['sub$e']; api = T['lead$'] + T['sub$']
    return (f"{tag}: elapsed {T['el']:.2f} h, lead active {T['act']:.2f} h, subagent active {T['subh']:.2f} h, token-eq ${te:.1f} (API ${api:.1f}; lead ${T['lead$e']:.1f}/{T['lead$']:.1f}, sub ${T['sub$e']:.1f}/{T['sub$']:.1f}), "
            f"tokens {(T['leadtok']+T['subtok'])/1e6:.1f}M, lead calls {T['leadcalls']:.0f}, pending {T.get('pending',0):.0f}")
for name in ("out.efQCR6", "outoff.yzxEqK"):
    rows = list(csv.DictReader(open(D + name + "/steps.csv")))
    HM = {seat: roll.hosted_mix(rows, seat) for seat in ("lead", "sub")}
    print("==", name)
    for g, S in G.items():
        for n in (323, 324):
            print(line(roll.seat_sum(rows, HM, "pipeline", S, {n}), f"{g} s{n}"))
    allS = {roll.step_base(r["step"]) for r in rows if r["bucket"] == "pipeline"}
    three = set().union(*G.values())
    for n in (323, 324):
        print(line(roll.seat_sum(rows, HM, "pipeline", three, {n}), f"THREE late steps s{n}"))
    for n in (321, 322, 323, 324):
        print(line(roll.seat_sum(rows, HM, "ai-dlc-update", None, {n}), f"ai-dlc-update bucket s{n}"))
