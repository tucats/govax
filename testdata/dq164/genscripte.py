#!/usr/bin/env python3
"""genscripte.py - writes dq164e.script, the Phase 164 probe's second
round (testdata/dq164/README.md, "Round 2"). Run it from the repository
root after changing it:

    python3 testdata/dq164/genscripte.py

The round asks the phase doc's A.6 questions 10 and 11, on a volume govax
made (go run ./testdata/dq164/genvol, testdata/disks/dq164-r2.dsk):

- Question 11: does VMS 7.1 read govax's quota file as its own? SHOW
  QUOTA, SYSMAN's DISKQUOTA SHOW, ANALYZE/DISK_STRUCTURE (no INCQUOTA, no
  other finding, no line at all), QUOTA.SYS's dumps, and REBUILD, which
  should change nothing.
- Question 10: IO$_ACPCONTROL's quota functions from a VAX program. The
  volume holds ACPQ164.MAR (testdata/dq164/acpq164.mar), which VMS's
  MACRO assembles and LINK links, run against the volume (DQ$DISK).
"""

import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
from probelib import *  # noqa: E402,F403  the statements (probelib.py)

OUT = os.path.join(HERE, "dq164e.script")
VOLUME = "testdata/disks/dq164-r2.dsk"
LABEL = "DQ164R2"

# The owners the volume has entries for (testdata/dq164/volume2.txt).
OWNERS = ["[1,4]", "[200,201]", "[300,1]", "[300,2]"]

emit("# dq164e.script - Phase 164's probe, the second round, typed by")
emit("# testdata/tt143/ttprobe.py: a quota volume govax made, on VMS 7.1, and")
emit("# IO$_ACPCONTROL's quota functions from a MACRO program. Written by")
emit("# genscripte.py; see README.md.")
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

case("D0A", "govax's volume attached to RQ1 and mounted", True)
emit('SEND "\\x19"')
emit("SLEEP 2")
emit('SEND "\\r"')
do("DISMOUNT/NOUNLOAD DUA1:")
simh("detach rq1", "set rq1 rx33", f"attach rq1 {VOLUME}")
status(f"MOUNT/SYSTEM DUA1: {LABEL}")
do("SHOW DEVICE/FULL DUA1:")
do("DIRECTORY/SIZE=ALL/OWNER DUA1:[000000...]*.*;*", 120)

# ---- Q1A: question 11, govax's quota file as VMS reads it ----

case("Q1A", "govax's quota file: SHOW QUOTA, SYSMAN's SHOW, ANALYZE, the dumps")
status("SHOW QUOTA/DISK=DUA1:")
for owner in OWNERS:
    status(f"SHOW QUOTA/DISK=DUA1:/USER={owner}")
sysman_start()
sm("DISKQUOTA SHOW */DEVICE=DUA1:")
sysman_exit()
status("ANALYZE/DISK_STRUCTURE DUA1:", 180)
dumps("as govax wrote it")

# ---- Q1B: REBUILD, which should change nothing ----

case("Q1B", "REBUILD on govax's file, then SHOW and ANALYZE again")
sysman_start()
sm("DISKQUOTA REBUILD/DEVICE=DUA1:", 180)
sm("DISKQUOTA SHOW */DEVICE=DUA1:")
sysman_exit()
status("ANALYZE/DISK_STRUCTURE DUA1:", 180)
emit("# QUOTA.SYS after VMS's REBUILD, to compare with govax's bytes")
status("DUMP DUA1:[000000]QUOTA.SYS;1", 120)

# ---- P2A: question 10, the MACRO program ----

case("P2A", "ACPQ164: IO$_ACPCONTROL's quota functions from a VAX program")
status("MACRO/OBJECT=DUA1:[SRC]ACPQ164.OBJ/LIST=DUA1:[SRC]ACPQ164.LIS DUA1:[SRC]ACPQ164.MAR", 180)
status("LINK/EXECUTABLE=DUA1:[SRC]ACPQ164.EXE/MAP=DUA1:[SRC]ACPQ164.MAP DUA1:[SRC]ACPQ164.OBJ", 180)
do("DEFINE DQ$DISK DUA1:")
status("RUN DUA1:[SRC]ACPQ164", 180)
do("DEASSIGN DQ$DISK")

# ---- P2B: what the program left ----

case("P2B", "after the program: SYSMAN's SHOW, ANALYZE")
sysman_start()
sm("DISKQUOTA SHOW */DEVICE=DUA1:")
sysman_exit()
status("ANALYZE/DISK_STRUCTURE DUA1:", 180)

# ---- Z99: tidy up ----

case("Z99", "tidy up: the volume dismounted, RQ1 detached, the terminal's width", True)
status("DISMOUNT/NOUNLOAD DUA1:")
simh("detach rq1")
do("SET TERMINAL/WIDTH='W0'")
emit('SEND "DELETE/SYMBOL/GLOBAL MK\\r"')
emit('SEND "WRITE SYS$OUTPUT \\"DQ\\"+\\"164E DONE\\"\\r"')
emit('WAIT "DQ164E DONE"')

write(OUT)
