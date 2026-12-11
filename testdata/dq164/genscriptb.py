#!/usr/bin/env python3
"""genscriptb.py - writes dq164b.script, the Phase 164 probe's second
pass (testdata/dq164/README.md, "The second pass"). Run it from the
repository root after changing it:

    python3 testdata/dq164/genscriptb.py

The first pass (dq164.script, 2026-12-11) lost the end of M3A and all of
U4A to a SYSMAN prompt the script didn't answer. Its U5A never reached
TESTER's limit: REBUILD had already given TESTER an entry of [0,0]'s
1000/100, so the ADD of 200/50 failed, and the append loop's 500-byte
symbol was too long for DCL (TKNOVF). It stalled in T9A: a DISMOUNT
unloaded RQ1. This pass starts from the volume as the first pass left it
(QUOTA.SYS on, its entries as F8A dumped them, [0,0] at 0/0, the identifier
DQ164ID still in RIGHTSLIST). It does what was lost, with those three
things put right, and every DISMOUNT is /NOUNLOAD.
"""

import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
from probelib import *  # noqa: E402,F403  the statements (probelib.py)

OUT = os.path.join(HERE, "dq164b.script")


def dismount():
    """DISMOUNT/NOUNLOAD: a plain DISMOUNT unloads RQ1, and the next
    MOUNT then waits for an operator (the first pass's T9A)."""
    status("DISMOUNT/NOUNLOAD DUA1:")


emit("# dq164b.script - Phase 164's probe, second pass, typed by")
emit("# testdata/tt143/ttprobe.py: what the first pass lost (M3A's end, U4A,")
emit("# U5A's limit, T9A's mounts), on the volume the first pass left.")
emit("# Written by genscriptb.py; see README.md.")
emit("#")
emit("# Before Ctrl/\\ starts it: logged in as SYSTEM at the console, at the")
emit("# \"$ \" prompt, with DUA1: not mounted. Run with --ctrl-e: the volume")
emit("# is attached to RQ1 (DUA1:) by simh's own commands.")

# ---- S00: setup ----

case("S00", "setup: MK, the terminal, the identifier still there")
emit('SEND "\\r"')
emit('WAIT "$ "')
emit('SEND "MK == \\"WRITE SYS$OUTPUT \\"\\"END\\"\\"+\\"\\"MARK\\"\\"\\"\\r"')
mark()
do('W0 = F$GETDVI("TT","DEVBUFSIZ")')
do("SET TERMINAL/WIDTH=132/PAGE=0")
do("SET DEFAULT SYS$SYSTEM")
status("MCR AUTHORIZE SHOW/IDENTIFIER DQ164ID")
do("SET DEFAULT SYS$LOGIN")

# ---- B0A: the volume back, mounted ----

case("B0A", "the first pass's volume: attached, mounted (are quotas on?)", True)
emit('SEND "\\x19"')
emit("SLEEP 2")
emit('SEND "\\r"')
do("DISMOUNT/NOUNLOAD DUA1:")
simh("detach rq1", "set rq1 rx33", f"attach rq1 {DISK}")
status("MOUNT/SYSTEM DUA1: DQ164")
do("SHOW DEVICE/FULL DUA1:")
do("SHOW DEVICE/FILES/SYSTEM DUA1:")
quota("[1,4]", "[300,1]")
sysman_start()
sm("DISKQUOTA SHOW */DEVICE=DUA1:")
sysman_exit()

# ---- B3A: M3A's end ----

case("B3A", "SYSMAN: [0,0] put back, SHOW with no owner, /OUTPUT, DELETE, ENABLE and DISABLE twice")
sysman_start()
sm("DISKQUOTA MODIFY [0,0]/DEVICE=DUA1:/PERMQUOTA=1000/OVERDRAFT=100")
# SHOW with no owner asks "_UIC: "; the first pass typed Return, and it
# asked again.
emit(f"SEND {q('DISKQUOTA SHOW/DEVICE=DUA1:' + chr(13))}")
emit('WAIT "_UIC: " 30')
emit('SEND "*\\r"')
emit('WAIT "SYSMAN> " 60')
sm("DISKQUOTA SHOW */DEVICE=DUA1:/OUTPUT=DQ164S")
sm("DISKQUOTA SHOW */DEVICE=DUA1:/OUTPUT")
sm("DISKQUOTA DELETE [300,4]/DEVICE=DUA1:")
sm("DISKQUOTA ADD [300,4]/DEVICE=DUA1:/PERMQUOTA=66/OVERDRAFT=6")
sm("DISKQUOTA ADD [300,9]/DEVICE=DUA1:")
sm("DISKQUOTA SHOW */DEVICE=DUA1:")
sm("DISKQUOTA ENABLE/DEVICE=DUA1:")
sm("DISKQUOTA DISABLE/DEVICE=DUA1:")
sm("DISKQUOTA DISABLE/DEVICE=DUA1:")
sm("DISKQUOTA SHOW */DEVICE=DUA1:")
sm("DISKQUOTA ADD [300,8]/DEVICE=DUA1:")
sm("DISKQUOTA ENABLE/DEVICE=DUA1:")
sm("DISKQUOTA SHOW [*,*]/DEVICE=DUA1:")
sysman_exit()
do("DIRECTORY/FULL DQ164S.*,SYSMAN.LIS")
do("TYPE DQ164S.*")
do("TYPE SYSMAN.LIS")
dumps("[0,0] put back, [300,4] removed and added, [300,9] added")

# ---- B4A: U4A, what is charged ----

case("B4A", "usage as SYSTEM: a directory, a header, a file's blocks, a new owner, EXQUOTA")
quota("[1,4]", "[200,201]", "[300,1]", "[300,3]")
status("CREATE/DIRECTORY/OWNER_UIC=[200,201] DUA1:[TESTER.SUB]")
quota("[200,201]")
status("CREATE/DIRECTORY/OWNER_UIC=[200,201]/ALLOCATION=10 DUA1:[TESTER.BIG]")
quota("[200,201]")
do("DIRECTORY/SIZE=ALL/OWNER DUA1:[TESTER]")
do("SET PROTECTION=(S:RWED,O:RWED) DUA1:[TESTER]SUB.DIR;1,BIG.DIR;1")
status("DELETE DUA1:[TESTER]SUB.DIR;1,BIG.DIR;1")
quota("[200,201]")
# A file SYSTEM makes in another owner's directory: whose is it?
status("CREATE/FDL=DUA1:[FDL]DQ5 DUA1:[TESTER]BYSYS.DAT")
do("DIRECTORY/SIZE=ALL/OWNER DUA1:[TESTER]")
quota("[1,4]", "[200,201]")
status("DELETE DUA1:[TESTER]BYSYS.DAT;*")
quota("[1,4]", "[200,201]")
# A file of 5 blocks, one of none (its header alone), then truncation.
status("CREATE/FDL=DUA1:[FDL]DQ5 DUA1:[Q]FIVE.DAT")
quota("[1,4]")
do("OPEN/WRITE F DUA1:[Q]EMPTY.DAT")
do("CLOSE F")
quota("[1,4]")
status("SET FILE/TRUNCATE DUA1:[Q]FIVE.DAT")
quota("[1,4]")
do("DIRECTORY/SIZE=ALL/OWNER DUA1:[Q]")
# A new owner: [300,3] has 33 and 3 and nothing used; [300,4] 66 and 6;
# [300,1] is over its quota already (21 of 10); [600,1] has a quota of
# 0; [555,5] has no entry; DQ164ID is a resource identifier (44, 4).
status("CREATE/FDL=DUA1:[FDL]DQ20 DUA1:[Q]TWENTY.DAT")
quota("[1,4]")
status("SET FILE/OWNER_UIC=[300,1] DUA1:[Q]TWENTY.DAT")
quota("[1,4]", "[300,1]")
status("SET FILE/OWNER_UIC=[600,1] DUA1:[Q]TWENTY.DAT")
quota("[1,4]", "[300,1]", "[600,1]")
status("SET FILE/OWNER_UIC=[300,3] DUA1:[Q]TWENTY.DAT")
quota("[1,4]", "[300,1]", "[600,1]", "[300,3]")
status("SET FILE/OWNER_UIC=[555,5] DUA1:[Q]EMPTY.DAT")
quota("[1,4]", "[555,5]")
status("CREATE/FDL=DUA1:[FDL]DQ5 DUA1:[Q]ID.DAT")
status("SET FILE/OWNER_UIC=DQ164ID DUA1:[Q]ID.DAT")
quota("[1,4]", "DQ164ID")
do("DIRECTORY/SIZE=ALL/OWNER DUA1:[Q]")
# SYSTEM held to a quota of 1: with EXQUOTA, without it. [1,4] has an
# entry already (REBUILD made it), so the ADD is DUPDSKQUOTA.
sysman_start()
sm("DISKQUOTA ADD [1,4]/DEVICE=DUA1:/PERMQUOTA=1/OVERDRAFT=0")
sm("DISKQUOTA MODIFY [1,4]/DEVICE=DUA1:/PERMQUOTA=1/OVERDRAFT=0", nudge=True)
sm("DISKQUOTA SHOW [1,*]/DEVICE=DUA1:")
sysman_exit()
do("SET PROCESS/PRIVILEGES=EXQUOTA")
status("CREATE/FDL=DUA1:[FDL]DQ5 DUA1:[Q]EXQ.DAT")
quota("[1,4]")
do("SET PROCESS/PRIVILEGES=NOEXQUOTA")
do("SHOW PROCESS/PRIVILEGES")
status("CREATE/FDL=DUA1:[FDL]DQ5 DUA1:[Q]NOEXQ.DAT")
status("COPY DUA1:[FDL]DQ5.FDL DUA1:[Q]NOEXQ.FDL")
do("OPEN/WRITE F DUA1:[Q]NOEXQ.TXT")
do("SHOW SYMBOL $STATUS")
do("CLOSE F")
status("SET FILE/OWNER_UIC=[1,4] DUA1:[Q]ID.DAT")
quota("[1,4]", "DQ164ID")
do("SET PROCESS/PRIVILEGES=EXQUOTA")
sysman_start()
sm("DISKQUOTA MODIFY [1,4]/DEVICE=DUA1:/PERMQUOTA=1000/OVERDRAFT=100")
sysman_exit()
do("DIRECTORY/SIZE=ALL/OWNER DUA1:[000000...]*.*;*")

# ---- B5A: U5A, the limit ----

case("B5A", "the limit: TESTER, [200,201], set by MODIFY to quota 200 and overdraft 50, in a batch job")
sysman_start()
sm("DISKQUOTA MODIFY TESTER/DEVICE=DUA1:/PERMQUOTA=200/OVERDRAFT=50")
sm("DISKQUOTA SHOW TESTER/DEVICE=DUA1:")
sysman_exit()
text_file("DQ164T.COM", [
    "$ SET NOON",
    "$ SET DEFAULT DUA1:[TESTER]",
    "$ SHOW QUOTA/DISK=DUA1:",
    "$ OPEN/WRITE F E.TXT",
    "$ CLOSE F",
    "$ SHOW QUOTA/DISK=DUA1:",
    "$ CREATE/FDL=DUA1:[FDL]DQ100 A.DAT",
    "$ SHOW SYMBOL $STATUS",
    "$ SHOW QUOTA/DISK=DUA1:",
    "$ CREATE/FDL=DUA1:[FDL]DQ90 B.DAT",
    "$ SHOW SYMBOL $STATUS",
    "$ SHOW QUOTA/DISK=DUA1:",
    # 195 used now: 20 more passes 200 but not 250.
    "$ CREATE/FDL=DUA1:[FDL]DQ20 C.DAT",
    "$ SHOW SYMBOL $STATUS",
    "$ SHOW QUOTA/DISK=DUA1:",
    "$ DIRECTORY/SIZE=ALL",
    # Two 250-byte records to a block (the first pass's 500 bytes were
    # too long for a DCL symbol in a command), at most 300 of them.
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
    "$ SHOW SYMBOL $STATUS",
    "$ SHOW QUOTA/DISK=DUA1:",
    "$ DIRECTORY/SIZE=ALL",
    "$ CREATE/FDL=DUA1:[FDL]DQ5 D.DAT",
    "$ SHOW SYMBOL $STATUS",
    "$ OPEN/WRITE F G.TXT",
    "$ SHOW SYMBOL $STATUS",
    "$ CLOSE F",
    "$ COPY E.TXT E2.TXT",
    "$ SHOW SYMBOL $STATUS",
    "$ SHOW QUOTA/DISK=DUA1:",
    "$ DIRECTORY/SIZE=ALL",
    "$ DELETE B.DAT;*",
    "$ SHOW QUOTA/DISK=DUA1:",
    "$ CREATE/FDL=DUA1:[FDL]DQ5 D.DAT",
    "$ SHOW SYMBOL $STATUS",
    "$ COPY E.TXT E2.TXT",
    "$ SHOW SYMBOL $STATUS",
    "$ SHOW QUOTA/DISK=DUA1:",
    "$ DIRECTORY/SIZE=ALL",
    "$ DELETE *.*;*",
    "$ SHOW QUOTA/DISK=DUA1:",
])
do("SET PROTECTION=W:RE DQ164T.COM")
do("START/QUEUE SYS$BATCH")
do("SUBMIT/USER=TESTER/NOPRINTER/LOG=SYS$SYSDEVICE:[TESTER]DQ164T.LOG DQ164T.COM")
# The first pass's job was done before SYNCHRONIZE asked (NOSUCHENT);
# a pause first, and SYNCHRONIZE for a longer job.
emit("SLEEP 30")
do("SYNCHRONIZE/ENTRY='$ENTRY'", 300)
do("TYPE SYS$SYSDEVICE:[TESTER]DQ164T.LOG", 120)
quota("[200,201]")
do("DIRECTORY/SIZE=ALL/OWNER DUA1:[TESTER]")
do("DELETE SYS$SYSDEVICE:[TESTER]DQ164T.LOG;*")

# ---- B6A: a quota below the usage ----

case("B6A", "a quota below the usage: MODIFY's warning, and SHOW QUOTA's OVERDRAWN")
quota("[300,1]", "[300,3]")
sysman_start()
sm("DISKQUOTA MODIFY [300,3]/DEVICE=DUA1:/PERMQUOTA=5", nudge=True)
sm("DISKQUOTA MODIFY [300,1]/DEVICE=DUA1:/PERMQUOTA=4", nudge=True)
sm("DISKQUOTA SHOW [300,*]/DEVICE=DUA1:")
sysman_exit()
quota("[300,1]", "[300,3]")

# ---- B8A: the file as this pass leaves it ----

case("B8A", "QUOTA.SYS with this pass's usage in it")
dumps("after the second pass, quotas on")

# ---- B9A: T9A's mounts ----

case("B9A", "MOUNT /QUOTA and /NOQUOTA with a quota file, DISMOUNT/NOUNLOAD each time")
dismount()
status("MOUNT/SYSTEM DUA1: DQ164")
do("SHOW DEVICE/FULL DUA1:")
do("SHOW DEVICE/FILES/SYSTEM DUA1:")
quota("[300,3]")
sysman_start()
sm("DISKQUOTA DISABLE/DEVICE=DUA1:")
sysman_exit()
dismount()
status("MOUNT/SYSTEM DUA1: DQ164")
quota("[300,3]")
dismount()
status("MOUNT/SYSTEM/NOQUOTA DUA1: DQ164")
do("SHOW DEVICE/FULL DUA1:")
do("SHOW DEVICE/FILES/SYSTEM DUA1:")
quota("[300,3]")
sysman_start()
sm("DISKQUOTA SHOW */DEVICE=DUA1:")
sm("DISKQUOTA ENABLE/DEVICE=DUA1:")
sm("DISKQUOTA SHOW */DEVICE=DUA1:")
sysman_exit()
dismount()
status("MOUNT/SYSTEM/QUOTA DUA1: DQ164")
quota("[300,3]")
# Last, as it may take the file away: DELETE of QUOTA.SYS while quotas
# are on. (testdata/disks/dq164.vms is the volume before this pass.)
status("DELETE DUA1:[000000]QUOTA.SYS;1")
status("DIRECTORY/SIZE=ALL DUA1:[000000]QUOTA.SYS;*")
quota("[300,3]")
dismount()

# ---- Z99: tidy up ----

case("Z99", "tidy up: RQ1 detached, the identifier, the terminal's width, the files", True)
simh("detach rq1")
do("SET DEFAULT SYS$SYSTEM")
status("MCR AUTHORIZE REMOVE/IDENTIFIER DQ164ID")
do("SET DEFAULT SYS$LOGIN")
do("SET TERMINAL/WIDTH='W0'")
do("DELETE DQ164*.*;*")
do("DELETE SYSMAN.LIS;*")
emit('SEND "DELETE/SYMBOL/GLOBAL MK\\r"')
emit('SEND "WRITE SYS$OUTPUT \\"DQ\\"+\\"164B DONE\\"\\r"')
emit('WAIT "DQ164B DONE"')

write(OUT)
