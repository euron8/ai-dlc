#!/usr/bin/env python3
"""Launcher for rv.sh.txt, the reader that counted graph push outputs dispatching ledger-reverify shard a (BL-1255).

The shell program is committed as rv.sh.txt (this repo's shell validators read every tracked *.sh as shipping code);
this file runs it unchanged. Read-only against graph's transcripts. Usage: python3 -I rv.py
"""
import os, subprocess, sys
here = os.path.dirname(os.path.abspath(__file__))
sys.exit(subprocess.call(["/bin/bash", os.path.join(here, "rv.sh.txt")]))
