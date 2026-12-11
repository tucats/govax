#!/usr/bin/env python3
"""genscript.py - writes ana163.script, the Phase 163 probe's cases for
testdata/tt143/ttprobe.py (testdata/ana163/README.md). Run it from the
repository root after changing it:

    python3 testdata/ana163/genscript.py

Every command is followed by MK, a global symbol that writes "END"+"MARK",
and the step waits for ENDMARK, which only MK's output holds: a "$ " could
be in a dump or a listing. Volumes go on simh's RQ1 (VMS's DUA1:) by
Ctrl/E and simh's own commands, so the run needs --ctrl-e.
"""

import os

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, "ana163.script")

lines = []


def emit(s=""):
    lines.append(s)


def q(s):
    """A string in the script's double quotes, with \\r for Return."""
    return '"' + s.replace("\\", "\\\\").replace('"', '\\"') + '"'


def case(cid, title, needs_ctrl_e=False):
    emit()
    emit(f"CASE {cid} {title}")
    if needs_ctrl_e:
        emit("NEEDS ctrl-e")


def do(cmd, secs=60):
    """Types cmd, then MK, and waits for MK's line."""
    emit(f"SEND {q(cmd + chr(13))}".replace("\r", "\\r"))
    emit('SEND "MK\\r"')
    emit(f'WAIT "ENDMARK" {secs}')


def status(cmd, secs=60):
    """Runs cmd and shows $STATUS after it."""
    emit(f"SEND {q(cmd + chr(13))}".replace("\r", "\\r"))
    emit('SEND "SHOW SYMBOL $STATUS\\r"')
    emit('SEND "MK\\r"')
    emit(f'WAIT "ENDMARK" {secs}')


def answered(cmd, answers, secs=90):
    """Types cmd with its answers typed ahead, a line each, then MK."""
    keys = cmd + "\r" + "".join(a + "\r" for a in answers)
    emit(f"SEND {q(keys)}".replace("\r", "\\r"))
    emit('SEND "SHOW SYMBOL $STATUS\\r"')
    emit('SEND "MK\\r"')
    emit(f'WAIT "ENDMARK" {secs}')


def simh(*commands):
    """Stops simh with Ctrl/E, types its commands, and continues it."""
    emit('SEND "\\x05"')
    emit('WAIT "sim> "')
    for c in commands:
        emit(f"SEND {q(c + chr(13))}".replace("\r", "\\r"))
        emit('WAIT "sim> "')
    emit('SEND "continue\\r"')
    emit("SLEEP 2")
    emit('SEND "\\r"')
    emit('SEND "MK\\r"')
    emit('WAIT "ENDMARK"')


def attach(n):
    """Puts volume n on RQ1. A step the case before left hanging is
    interrupted first (Ctrl/Y), and DUA1: dismounted, so that no volume
    is ever swapped out from under a mount (the first run's V0F hung, and
    V1A's swap left VMS in mount verification for the rest of the run).
    When the case before finished, the DISMOUNT just fails."""
    emit('SEND "\\x19"')
    emit("SLEEP 2")
    emit('SEND "\\r"')
    do("DISMOUNT DUA1:")
    simh("detach rq1", "set rq1 rx33", f"attach rq1 testdata/disks/ana163-{n}.dsk")


emit("# ana163.script - Phase 163's probe, typed by testdata/tt143/ttprobe.py:")
emit("# what VMS's ANALYZE/DISK_STRUCTURE says of five volumes govax made, four")
emit("# of them damaged, and what its /REPAIR does to them. Written by")
emit("# genscript.py; see README.md.")
emit("#")
emit("# Before Ctrl/\\ starts it: logged in as SYSTEM at the console, at the")
emit("# \"$ \" prompt, with DUA1: not mounted. Run with --ctrl-e: each volume")
emit("# is attached to RQ1 (DUA1:) by simh's own commands.")

case("S00", "setup: the symbol MK, the terminal's width, the version")
emit('SEND "\\r"')
emit('WAIT "$ "')
emit('SEND "MK == \\"WRITE SYS$OUTPUT \\"\\"END\\"\\"+\\"\\"MARK\\"\\"\\"\\r"')
emit('SEND "MK\\r"')
emit('WAIT "ENDMARK"')
do('W0 = F$GETDVI("TT","DEVBUFSIZ")')
do("SHOW SYMBOL W0")
do("SET TERMINAL/WIDTH=132/PAGE=0")
do('WRITE SYS$OUTPUT F$GETSYI("VERSION")')
do("SET DEFAULT SYS$LOGIN")
do("SHOW DEFAULT")

# ---- ANA0: the whole volume ----

case("V0A", "ANA0 attached: the device not mounted, and devices that aren't disks", True)
attach(0)
status("ANALYZE/DISK_STRUCTURE DUA1:")
status("ANALYZE/DISK_STRUCTURE NL:")
status("ANALYZE/DISK_STRUCTURE TT:")
status("ANALYZE/DISK_STRUCTURE DUA1:[000000]INDEXF.SYS")
status("ANALYZE/DISK_STRUCTURE DUA9:")

case("V0B", "ANA0 mounted: a clean run, its $STATUS, and SHOW DEVICE")
status("MOUNT/SYSTEM DUA1: ANA0")
do("SHOW DEVICE DUA1:")
status("ANALYZE/DISK_STRUCTURE DUA1:")
status("ANALYZE/DISK DUA1:")

case("V0C", "ANA0: which qualifiers VMS 7.1 has")
for qual in ["/CONFIRM", "/HOMEBLOCKS", "/LOCK_VOLUME", "/SHADOW", "/RECORD_ATTRIBUTES",
             "/READ_CHECK", "/NOOUTPUT", "/NOLIST", "/NOUSAGE", "/NOREPAIR"]:
    status("ANALYZE/DISK_STRUCTURE DUA1:" + qual)

case("V0D", "ANA0: /LIST to the terminal and to a file, /OUTPUT")
status("ANALYZE/DISK_STRUCTURE DUA1:/LIST")
status("ANALYZE/DISK_STRUCTURE DUA1:/LIST=ANA163L")
do("DIRECTORY/FULL ANA163L.LIS")
do("TYPE ANA163L.LIS")
status("ANALYZE/DISK_STRUCTURE DUA1:/OUTPUT=ANA163O")
do("DIRECTORY/SIZE ANA163O.*")

case("V0E", "ANA0: /USAGE, its records' bytes, and /STATISTICS")
status("ANALYZE/DISK_STRUCTURE DUA1:/USAGE=ANA163U")
do("DIRECTORY/FULL ANA163U.*")
do("DUMP/RECORD ANA163U.*", 120)
status("ANALYZE/DISK_STRUCTURE DUA1:/STATISTICS")
do("DIRECTORY/FULL STATS.DAT")
do("TYPE STATS.DAT")
status("ANALYZE/DISK_STRUCTURE DUA1:/READ_CHECK")

case("V0F", "ANA0: /REPAIR of a clean volume, and a user without privileges (TESTER, a batch job)")
status("ANALYZE/DISK_STRUCTURE/REPAIR DUA1:")
emit('SEND "CREATE ANA163T.COM\\r"')
emit("SLEEP 2")
emit('SEND "$ SET NOON\\r$ SHOW PROCESS/PRIVILEGES\\r'
     '$ ANALYZE/DISK_STRUCTURE DUA1:\\r$ SHOW SYMBOL $STATUS\\r'
     '$ ANALYZE/DISK_STRUCTURE/REPAIR DUA1:\\r$ SHOW SYMBOL $STATUS\\r'
     '$ ANALYZE/DISK_STRUCTURE/LIST=SYS$LOGIN:ANA163T.LIS DUA1:\\r$ SHOW SYMBOL $STATUS\\r"')
emit("SLEEP 2")
emit('SEND "\\x1a"')
emit('SEND "MK\\r"')
emit('WAIT "ENDMARK"')
do("SET PROTECTION=W:RE ANA163T.COM")
# The batch queue was stopped on the first run, and SYNCHRONIZE waited
# for good; starting a queue already started just says so.
do("START/QUEUE SYS$BATCH")
do("SUBMIT/USER=TESTER/NOPRINTER/LOG=SYS$SYSDEVICE:[TESTER]ANA163T.LOG ANA163T.COM")
do("SYNCHRONIZE/ENTRY='$ENTRY'", 120)
do("TYPE SYS$SYSDEVICE:[TESTER]ANA163T.LOG")
do("DELETE SYS$SYSDEVICE:[TESTER]ANA163T.LOG;*,ANA163T.COM;*")
do("DELETE SYS$SYSDEVICE:[TESTER]ANA163T.LIS;*")
status("DISMOUNT DUA1:")


def damaged(n, title, repair_answers=None, confirm_no=None, inspect=()):
    """A damaged volume: attached, mounted, analyzed, listed, repaired,
    analyzed again, inspected, dismounted."""
    case(f"V{n}A", f"ANA{n} ({title}): mounted and analyzed", True)
    attach(n)
    status(f"MOUNT DUA1: ANA{n}")
    do("SHOW DEVICE DUA1:")
    status("ANALYZE/DISK_STRUCTURE DUA1:", 120)
    status(f"ANALYZE/DISK_STRUCTURE DUA1:/LIST=ANA163L{n}", 120)
    do(f"TYPE ANA163L{n}.LIS")
    for spec in inspect:
        do(f"DUMP/HEADER/BLOCKS=COUNT:0 {spec}", 60)

    if confirm_no is not None:
        case(f"V{n}C", f"ANA{n}: /REPAIR/CONFIRM, each repair refused")
        answered("ANALYZE/DISK_STRUCTURE/REPAIR/CONFIRM DUA1:", ["N"] * confirm_no)

    case(f"V{n}B", f"ANA{n}: /REPAIR, then analyzed again")
    if repair_answers is None:
        status("ANALYZE/DISK_STRUCTURE/REPAIR DUA1:", 120)
    else:
        answered("ANALYZE/DISK_STRUCTURE/REPAIR/CONFIRM DUA1:", repair_answers)
    do("SHOW DEVICE DUA1:")
    status("ANALYZE/DISK_STRUCTURE DUA1:", 120)
    do("DIRECTORY/SIZE=ALL/OWNER/PROTECTION/DATE DUA1:[000000...]*.*;*", 60)
    for spec in inspect:
        do(f"DUMP/HEADER/BLOCKS=COUNT:0 {spec}", 60)
    status("DISMOUNT DUA1:")


damaged(1, "headers", inspect=["DUA1:[C]C08.TXT;1", "DUA1:[C]C06.TXT;1"])
damaged(2, "bitmaps", inspect=["DUA1:[C]C03.TXT;1"])
damaged(3, "directories", confirm_no=8, inspect=["DUA1:[C]C07.TXT;1"])
damaged(4, "lost files", repair_answers=["Y"] * 8,
        inspect=["DUA1:[000000]SYSLOST.DIR;1", "DUA1:[SYSLOST]*.*;*", "DUA1:[A]SMALL.TXT;*"])

case("Z99", "tidy up: RQ1 detached, the terminal's width, the files", True)
simh("detach rq1")
do("SET TERMINAL/WIDTH='W0'")
do("DELETE ANA163*.*;*")
do("DELETE STATS.DAT;*")
# MK itself goes last, so no MK can follow it: the line written after
# says the run is done (the run of 2026-12-10 waited for an MK typed
# after the symbol was gone).
emit('SEND "DELETE/SYMBOL/GLOBAL MK\\r"')
emit('SEND "WRITE SYS$OUTPUT \\"ANA\\"+\\"163 DONE\\"\\r"')
emit('WAIT "ANA163 DONE"')

with open(OUT, "w") as f:
    f.write("\n".join(lines) + "\n")
