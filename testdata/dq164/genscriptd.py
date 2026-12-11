#!/usr/bin/env python3
"""genscriptd.py - writes dq164d.script, the Phase 164 probe's fourth
pass (testdata/dq164/README.md, "The fourth pass"). Run it from the
repository root after changing it:

    python3 testdata/dq164/genscriptd.py

The pass asks for the values of the definitions the quota functions of
IO$_ACPCONTROL need, which govax's tables lack: $FIBDEF's control
function codes (FIB$C_ENA_QUOTA to FIB$C_REM_QUOTA, FIB$C_LOCK_VOL,
FIB$C_UNLK_VOL), its FIB$L_CNTRLVAL bits (FIB$V_ALL_MEM, ALL_GRP,
MOD_USE, MOD_PERM, MOD_OVER), and $DQFDEF, the quota record's layout.

As Phase 161's third run did, each macro is called with GLOBAL in a
source of its own, so real MACRO's object holds every name the macro
defines, with its value, in its global symbol directory. The objects
are written to the probe's volume, testdata/disks/dq164.dsk, from which
govax copies them (copyout.cmd) and decode.go turns them into
defined.txt: names and values only, never the macros' text (the
clean-room rule, docs/planning/PHASE-32.md).
"""

import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
from probelib import *  # noqa: E402,F403  the statements (probelib.py)

OUT = os.path.join(HERE, "dq164d.script")

# The definition sources: each file's name and the macro it calls.
SOURCES = [
    ("DEF_FIB", "$FIBDEF"),
    ("DEF_DQF", "$DQFDEF"),
]

emit("# dq164d.script - Phase 164's probe, fourth pass, typed by")
emit("# testdata/tt143/ttprobe.py: the values of $FIBDEF and $DQFDEF, in")
emit("# objects real MACRO writes to the probe's volume. Written by")
emit("# genscriptd.py; see README.md.")
emit("#")
emit("# Before Ctrl/\\ starts it: logged in as SYSTEM at the console, at the")
emit("# \"$ \" prompt, with DUA1: not mounted. Run with --ctrl-e.")

# ---- S00: setup ----

case("S00", "setup: MK, the terminal")
emit('SEND "\\r"')
emit('WAIT "$ "')
emit('SEND "MK == \\"WRITE SYS$OUTPUT \\"\\"END\\"\\"+\\"\\"MARK\\"\\"\\"\\r"')
mark()
do('W0 = F$GETDVI("TT","DEVBUFSIZ")')
do("SET TERMINAL/WIDTH=132/PAGE=0")
do("SET DEFAULT SYS$LOGIN")

# ---- D0A: the volume ----

case("D0A", "the probe's volume: attached and mounted", True)
emit('SEND "\\x19"')
emit("SLEEP 2")
emit('SEND "\\r"')
do("DISMOUNT/NOUNLOAD DUA1:")
simh("detach rq1", "set rq1 rx33", f"attach rq1 {DISK}")
status("MOUNT/SYSTEM DUA1: DQ164")
do("CREATE/DIRECTORY DUA1:[DEFS]")

# ---- D1A: the definitions ----

case("D1A", "each definition macro called with GLOBAL, assembled to DUA1:[DEFS]")
for name, macro in SOURCES:
    text_file(f"DUA1:[DEFS]{name}.MAR", [
        f"\t.TITLE\t{name}\t{macro}'s values, in the object's global symbols",
        f"\t{macro}\tGLOBAL",
        "\t.END",
    ])
    status(f"MACRO/OBJECT=DUA1:[DEFS]{name}.OBJ/NOLIST DUA1:[DEFS]{name}.MAR", 120)
do("DIRECTORY/SIZE=ALL/DATE DUA1:[DEFS]")

# ---- Z99: tidy up ----

case("Z99", "tidy up: the volume dismounted, RQ1 detached, the terminal's width", True)
status("DISMOUNT/NOUNLOAD DUA1:")
simh("detach rq1")
do("SET TERMINAL/WIDTH='W0'")
emit('SEND "DELETE/SYMBOL/GLOBAL MK\\r"')
emit('SEND "WRITE SYS$OUTPUT \\"DQ\\"+\\"164D DONE\\"\\r"')
emit('WAIT "DQ164D DONE"')

write(OUT)
