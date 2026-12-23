import sys,os,importlib.util
spec=importlib.util.spec_from_file_location('ga','/private/tmp/claude-501/s/993211726063/scratchpad/eff/core/scripts/gate_adjudication.py')
ga=importlib.util.module_from_spec(spec); sys.dont_write_bytecode=True; spec.loader.exec_module(ga)
root=os.path.abspath('probe/root')
open(root+'/a.md','w').close(); open(root+'/sub/other.bin','w').close()
ga._deriv_script=lambda:'x'
for label,cmd in [("empty-arg","grep -c '' a.md"),("control","grep -c 'x' a.md")]:
    ga.run_derivations=lambda *a,cmd=cmd: (0,"  a.md:1  "+cmd+"\n")
    print(label, sorted(ga._derived_operands(root,['a.md'],print)['a.md']))
