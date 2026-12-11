#!/usr/bin/env python3
"""genscriptc.py - writes dq164c.script, the Phase 164 probe's third
pass (testdata/dq164/README.md, "The third pass"). Run it from the
repository root after changing it:

    python3 testdata/dq164/genscriptc.py

The first two passes left three things open, and this pass asks them on
the volume the second pass left (testdata/disks/dq164.dsk):

- Which files a REBUILD charges. SYSTEM's 29 blocks after the first
  REBUILD fit no simple rule over the files it owned. Each reserved file
  is given an owner of its own, [700,n], and REBUILD shows each one's
  charge.
- When the overdraft is used. The manual says a user "might be able to
  extend an open file after exceeding the disk quota", but TESTER's
  extends stopped at exactly the quota. They only ever reached it
  exactly, though (195 + 5). Here an extend starts below the quota and
  would end past it (198 + 5), then the file is extended again while
  over the quota: once in a TESTER batch job, once at the console for
  an owner, [710,1], whose usage the script knows.
- The old Disk Quota utility, SYS$SYSTEM:DISKQUOTA.EXE, which VMS 7.1
  still has: its prompt, commands, messages, and HELP.

Every DISMOUNT is /NOUNLOAD. UIC members are octal: [700,10] is file 8.
"""

import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
from probelib import *  # noqa: E402,F403  the statements (probelib.py)

OUT = os.path.join(HERE, "dq164c.script")


def dismount():
    status("DISMOUNT/NOUNLOAD DUA1:")


def dq_start():
    """RUN SYS$SYSTEM:DISKQUOTA. Its prompt is "DISKQ>", no space after
    it (the author's session, 2026-12-11)."""
    emit(f"SEND {q('RUN SYS$SYSTEM:DISKQUOTA' + chr(13))}")
    emit('WAITOR "DISKQ>" 30 "\\r"')


def dq(cmd, secs=60, nudge=True):
    """A DISKQUOTA command; waits for its prompt. A Return is typed if the
    prompt hasn't come in 20 seconds (a question, a "_UIC: ")."""
    emit(f"SEND {q(cmd + chr(13))}")
    if nudge:
        emit('WAITOR "DISKQ>" 20 "\\r"')
    else:
        emit(f'WAIT "DISKQ>" {secs}')


def dq_exit():
    emit('SEND "EXIT\\r"')
    emit("SLEEP 2")
    mark()


# The reserved files, their file numbers, and the owner each is given
# (octal members).
RESERVED = [
    ("INDEXF.SYS", 1, "[700,1]"),
    ("BITMAP.SYS", 2, "[700,2]"),
    ("BADBLK.SYS", 3, "[700,3]"),
    ("000000.DIR", 4, "[700,4]"),
    ("CORIMG.SYS", 5, "[700,5]"),
    ("VOLSET.SYS", 6, "[700,6]"),
    ("CONTIN.SYS", 7, "[700,7]"),
    ("BACKUP.SYS", 8, "[700,10]"),
    ("BADLOG.SYS", 9, "[700,11]"),
    ("SECURITY.SYS", 10, "[700,12]"),
    ("QUOTA.SYS", 18, "[700,22]"),
]

emit("# dq164c.script - Phase 164's probe, third pass, typed by")
emit("# testdata/tt143/ttprobe.py: which files REBUILD charges, when the")
emit("# overdraft is used, and the old DISKQUOTA utility, on the volume the")
emit("# second pass left. Written by genscriptc.py; see README.md.")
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
do("SET PROCESS/PRIVILEGES=EXQUOTA")

# ---- C0A: the volume ----

case("C0A", "the second pass's volume: attached, mounted, TESTER at 200/50, two more FDL files", True)
emit('SEND "\\x19"')
emit("SLEEP 2")
emit('SEND "\\r"')
do("DISMOUNT/NOUNLOAD DUA1:")
simh("detach rq1", "set rq1 rx33", f"attach rq1 {DISK}")
status("MOUNT/SYSTEM DUA1: DQ164")
fdl("DQ1", 1)
fdl("DQ2", 2)
do("SET PROTECTION=W:RE DUA1:[FDL]*.FDL;*")
sysman_start()
sm("DISKQUOTA SHOW */DEVICE=DUA1:")
sysman_exit()

# ---- C1A: which files are charged ----

case("C1A", "which files REBUILD charges: each reserved file given an owner of its own")
do("DIRECTORY/SIZE=ALL/OWNER/FILE_ID DUA1:[000000]")
for name, _, owner in RESERVED:
    status(f"SET FILE/OWNER_UIC={owner} DUA1:[000000]{name};1")
do("DIRECTORY/SIZE=ALL/OWNER/FILE_ID DUA1:[000000]")
sysman_start()
sm("DISKQUOTA SHOW [700,*]/DEVICE=DUA1:")
sm("DISKQUOTA REBUILD/DEVICE=DUA1:", 120)
sm("DISKQUOTA SHOW */DEVICE=DUA1:")
sysman_exit()
status("ANALYZE/DISK_STRUCTURE DUA1:", 120)
for name, _, owner in RESERVED:
    status(f"SET FILE/OWNER_UIC=[1,4] DUA1:[000000]{name};1")
sysman_start()
sm("DISKQUOTA REBUILD/DEVICE=DUA1:", 120)
for _, _, owner in RESERVED:
    sm(f"DISKQUOTA REMOVE {owner}/DEVICE=DUA1:")
sm("DISKQUOTA SHOW */DEVICE=DUA1:")
sysman_exit()
do("DIRECTORY/SIZE=ALL/OWNER/FILE_ID DUA1:[000000]")

# ---- C2A: the overdraft, at the console ----

case("C2A", "the overdraft at the console: [710,1], quota 10 and overdraft 20, a file appended without EXQUOTA")
sysman_start()
sm("DISKQUOTA ADD [710,1]/DEVICE=DUA1:/PERMQUOTA=10/OVERDRAFT=20")
sysman_exit()
status("CREATE/DIRECTORY/OWNER_UIC=[710,1] DUA1:[Q710]")
quota("[710,1]")
do("SET PROCESS/PRIVILEGES=NOEXQUOTA")
do("SET RMS_DEFAULT/EXTEND_QUANTITY=5")
do("SHOW RMS_DEFAULT")
# The file is [710,1]'s (SYSTEM makes it in [710,1]'s directory), so the
# usage is 2 (the directory) + 1 (the header) when the appending starts.
do('X = F$FAO("!250*X")')
do("OPEN/WRITE F DUA1:[Q710]S.TXT")
quota("[710,1]")
for _ in range(12):
    # Ten 250-byte records are five blocks: about one extend a round. A
    # WRITE that fails says so, and the rest of the round's fail too.
    for _ in range(10):
        emit('SEND "WRITE F X\\r"')
        emit("SLEEP 1")
    do("SHOW SYMBOL $STATUS")
    quota("[710,1]")
do("CLOSE F")
do("SHOW SYMBOL $STATUS")
quota("[710,1]")
do("DIRECTORY/SIZE=ALL/OWNER DUA1:[Q710]")
# Over the quota now (if the overdraft let it get there): a second open
# of the same file, and a new file.
do("OPEN/APPEND F DUA1:[Q710]S.TXT")
for _ in range(10):
    emit('SEND "WRITE F X\\r"')
    emit("SLEEP 1")
mark()
do("CLOSE F")
quota("[710,1]")
do("OPEN/WRITE G DUA1:[Q710]T.TXT")
do("CLOSE G")
status("CREATE/FDL=DUA1:[FDL]DQ1 DUA1:[Q710]U.DAT")
quota("[710,1]")
do("SET PROCESS/PRIVILEGES=EXQUOTA")
do("SET RMS_DEFAULT/EXTEND_QUANTITY=0")
do("DIRECTORY/SIZE=ALL/OWNER DUA1:[Q710]")

# ---- C3A: the overdraft, as TESTER ----

case("C3A", "the overdraft as TESTER (200/50): an extend from 198 by 5, then extends while over the quota")
text_file("DQ164T.COM", [
    "$ SET NOON",
    "$ SET DEFAULT DUA1:[TESTER]",
    "$ SET RMS_DEFAULT/EXTEND_QUANTITY=5",
    "$ SHOW QUOTA/DISK=DUA1:",
    "$ OPEN/WRITE F E.TXT",
    "$ CLOSE F",
    "$ CREATE/FDL=DUA1:[FDL]DQ100 A.DAT",
    "$ CREATE/FDL=DUA1:[FDL]DQ90 B.DAT",
    "$ CREATE/FDL=DUA1:[FDL]DQ2 F.DAT",
    "$ SHOW SYMBOL $STATUS",
    # 2 + 1 + 101 + 91 + 3 = 198, if TESTER starts at 2.
    "$ SHOW QUOTA/DISK=DUA1:",
    "$ X = F$FAO(\"!250*X\")",
    "$ N = 0",
    "$ OPEN/APPEND F E.TXT",
    "$ LOOP:",
    "$ WRITE F X",
    "$ S = $STATUS",
    "$ IF .NOT. S THEN GOTO WDONE",
    "$ N = N + 1",
    "$ IF N .LT. 300 THEN GOTO LOOP",
    "$ WDONE:",
    "$ SHOW SYMBOL S",
    "$ SHOW SYMBOL N",
    "$ CLOSE F",
    "$ SHOW QUOTA/DISK=DUA1:",
    "$ DIRECTORY/SIZE=ALL",
    "$ N = 0",
    "$ OPEN/APPEND F E.TXT",
    "$ LOOP2:",
    "$ WRITE F X",
    "$ S = $STATUS",
    "$ IF .NOT. S THEN GOTO WDONE2",
    "$ N = N + 1",
    "$ IF N .LT. 300 THEN GOTO LOOP2",
    "$ WDONE2:",
    "$ SHOW SYMBOL S",
    "$ SHOW SYMBOL N",
    "$ CLOSE F",
    "$ SHOW QUOTA/DISK=DUA1:",
    "$ DIRECTORY/SIZE=ALL",
    "$ OPEN/WRITE G G.TXT",
    "$ SHOW SYMBOL $STATUS",
    "$ CLOSE G",
    "$ DELETE *.*;*",
    "$ SHOW QUOTA/DISK=DUA1:",
    # The old utility, without privileges, last: if it stops, its lines
    # reach DCL, where EXIT ends the job.
    "$ RUN SYS$SYSTEM:DISKQUOTA",
    "USE DUA1:",
    "SHOW TESTER",
    "SHOW *",
    "ADD [200,299]",
    "EXIT",
    "$ SHOW SYMBOL $STATUS",
])
do("SET PROTECTION=W:RE DQ164T.COM")
do("START/QUEUE SYS$BATCH")
do("SUBMIT/USER=TESTER/NOPRINTER/LOG=SYS$SYSDEVICE:[TESTER]DQ164T.LOG DQ164T.COM")
emit("SLEEP 30")
do("SYNCHRONIZE/ENTRY='$ENTRY'", 300)
do("TYPE SYS$SYSDEVICE:[TESTER]DQ164T.LOG", 120)
quota("[200,201]")
do("DELETE SYS$SYSDEVICE:[TESTER]DQ164T.LOG;*")

# ---- C4A: the old utility ----

case("C4A", "SYS$SYSTEM:DISKQUOTA.EXE: its prompt, HELP, USE, and each command")
dq_start()
dq("SHOW *")
dq("USE DUA1:")
dq("SHOW *")
dq("SHOW [300,*]")
dq("SHOW TESTER")
dq("SHOW DQ164ID")
dq("SHOW [300,77]")
# SHOW with no owner: SYSMAN's asks "_UIC: "; answer "*" if this does.
emit('SEND "SHOW\\r"')
emit('WAITOR "DISKQ>" 20 "*\\r"')
dq("ADD [300,5]/PERMQUOTA=7/OVERDRAFT=1")
dq("ADD [300,5]")
dq("ADD [300,6]")
dq("MODIFY [300,5]/PERMQUOTA=8")
dq("MODIFY [300,5]/OVERDRAFT=2")
dq("MODIFY [300,77]/PERMQUOTA=8")
dq("SHOW [300,*]")
dq("REMOVE [300,5]")
dq("REMOVE [300,6]")
dq("REMOVE [300,77]")
dq("ADD [300,9]")
dq("ADD NOSUCHNAME")
dq("ENABLE")
dq("DISABLE")
dq("DISABLE")
dq("SHOW *")
dq("ENABLE")
dq("REBUILD", 120)
dq("SHOW */OUTPUT=DQ164D")
dq("SHOW */OUTPUT")
dq("CREATE")
dq("USE DUA9:")
dq("USE NLA0:")
dq("USE DUA1:")
dq("FROBNICATE")
# HELP's prompts end "opic? "; Returns climb out, a spare one at the
# utility's prompt only prompts again.
emit('SEND "HELP\\r"')
emit('WAITOR "opic? " 30 "\\r"')
emit('SEND "SHOW\\r"')
emit('WAITOR "opic? " 30 "\\r"')
for _ in range(4):
    emit('SEND "\\r"')
    emit("SLEEP 3")
emit('WAIT "DISKQ>" 30')
emit('SEND "\\x1a"')
emit("SLEEP 2")
mark()
do("DIRECTORY/FULL DQ164D.*,DISKQUOTA.LIS")
do("TYPE DQ164D.*")
do("TYPE DISKQUOTA.LIS")
# MCR with a command: the author's session (2026-12-11) showed the
# command echoed after the prompt and the utility staying at DISKQ>,
# so EXIT ends it either way.
emit(f"SEND {q('MCR DISKQUOTA SHOW *' + chr(13))}")
emit('WAITOR "DISKQ>" 30 "\\r"')
emit("SLEEP 3")
dq_exit()

# ---- C5A: CREATE with the old utility ----

case("C5A", "DISKQUOTA.EXE's CREATE: the quota file set aside, a new one made, the old one put back")
dq_start()
dq("USE DUA1:")
dq("DISABLE")
dq_exit()
status("RENAME DUA1:[000000]QUOTA.SYS;1 DUA1:[000000]QUOTA.OLD;1")
dq_start()
dq("USE DUA1:")
dq("SHOW *")
dq("CREATE", 120)
dq("SHOW *")
dq("REBUILD", 120)
dq("SHOW *")
dq("DISABLE")
dq_exit()
dumps("as DISKQUOTA.EXE's CREATE and REBUILD made it")
status("DELETE DUA1:[000000]QUOTA.SYS;1")
status("RENAME DUA1:[000000]QUOTA.OLD;1 DUA1:[000000]QUOTA.SYS;1")
sysman_start()
sm("DISKQUOTA ENABLE/DEVICE=DUA1:")
sm("DISKQUOTA REBUILD/DEVICE=DUA1:", 120)
sm("DISKQUOTA SHOW */DEVICE=DUA1:")
sysman_exit()
dumps("the old file back, rebuilt")
dismount()

# ---- Z99: tidy up ----

case("Z99", "tidy up: RQ1 detached, the terminal's width, the files", True)
simh("detach rq1")
do("SET TERMINAL/WIDTH='W0'")
do("DELETE DQ164*.*;*")
do("DELETE DISKQUOTA.LIS;*")
emit('SEND "DELETE/SYMBOL/GLOBAL MK\\r"')
emit('SEND "WRITE SYS$OUTPUT \\"DQ\\"+\\"164C DONE\\"\\r"')
emit('WAIT "DQ164C DONE"')

write(OUT)
