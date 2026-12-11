#!/usr/bin/env python3
"""genscript.py - writes dq164.script, the Phase 164 probe's cases for
testdata/tt143/ttprobe.py (testdata/dq164/README.md). Run it from the
repository root after changing it:

    python3 testdata/dq164/genscript.py

Each DCL command is followed by MK, a global symbol that writes
"END"+"MARK", and the step waits for ENDMARK, which only MK's output holds.
Inside SYSMAN a step waits for the next "SYSMAN> " prompt instead. The
scratch volume goes on simh's RQ1 (VMS's DUA1:) by Ctrl/E and simh's own
commands, so the run needs --ctrl-e. VMS initializes the volume itself,
so every count and every byte of QUOTA.SYS in the log is VMS's own.
"""
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
from probelib import *  # noqa: E402,F403  the statements (probelib.py)

OUT = os.path.join(HERE, "dq164.script")


emit("# dq164.script - Phase 164's probe, typed by testdata/tt143/ttprobe.py:")
emit("# VMS's disk quotas on a scratch volume VMS initializes: QUOTA.SYS's")
emit("# bytes, SYSMAN's DISKQUOTA commands, SHOW QUOTA, what is charged, where")
emit("# the limit holds (a TESTER batch job), MOUNT /[NO]QUOTA, and")
emit("# ANALYZE/DISK_STRUCTURE's INCQUOTA. Written by genscript.py; see")
emit("# README.md.")
emit("#")
emit("# Before Ctrl/\\ starts it: logged in as SYSTEM at the console, at the")
emit("# \"$ \" prompt, with DUA1: not mounted. Run with --ctrl-e: the scratch")
emit("# volume is attached to RQ1 (DUA1:) by simh's own commands.")

# ---- S00: setup ----

case("S00", "setup: MK, the terminal, the version, what SYS$SYSTEM has")
emit('SEND "\\r"')
emit('WAIT "$ "')
emit('SEND "MK == \\"WRITE SYS$OUTPUT \\"\\"END\\"\\"+\\"\\"MARK\\"\\"\\"\\r"')
mark()
do('W0 = F$GETDVI("TT","DEVBUFSIZ")')
do("SHOW SYMBOL W0")
do("SET TERMINAL/WIDTH=132/PAGE=0")
do('WRITE SYS$OUTPUT F$GETSYI("VERSION")')
do('WRITE SYS$OUTPUT F$GETSYI("NODENAME")')
do("SET DEFAULT SYS$LOGIN")
do("SHOW DEFAULT")
do("SHOW PROCESS/PRIVILEGES")
status("DIRECTORY/SIZE/DATE SYS$SYSTEM:SYSMAN.EXE,DISKQUOTA.EXE")
status("SHOW QUOTA")
status("SHOW QUOTA/DISK=SYS$SYSDEVICE:/USER=TESTER")
# A rights identifier with the Resource attribute, so that an entry for
# an identifier, and a file it owns, can be seen. Z99 removes it.
# AUTHORIZE runs from SYS$SYSTEM, where SYSUAF.DAT is: elsewhere it
# could offer to make a new one.
do("SET DEFAULT SYS$SYSTEM")
status("MCR AUTHORIZE ADD/IDENTIFIER DQ164ID/ATTRIBUTES=RESOURCE")
do("SET DEFAULT SYS$LOGIN")

# ---- D0A: the scratch volume, with no quota file ----

case("D0A", "the scratch volume: initialized by VMS, MOUNT /QUOTA without a quota file", True)
emit('SEND "\\x19"')
emit("SLEEP 2")
emit('SEND "\\r"')
do("DISMOUNT DUA1:")
simh("detach rq1", "set rq1 rx33", f"attach rq1 {DISK}")
status("INITIALIZE/CLUSTER=1/HEADERS=100 DUA1: DQ164", 120)
status("MOUNT/SYSTEM/QUOTA DUA1: DQ164")
status("MOUNT/SYSTEM DUA1: DQ164")
do("SHOW DEVICE/FULL DUA1:")
status("SHOW QUOTA/DISK=DUA1:")
quota("[200,201]")
do("SHOW DEVICE/FILES/SYSTEM DUA1:")
# Directories made before the quota file, so that CREATE meets a volume
# with files (the manual: REBUILD then), and FDL files TESTER can read.
status("CREATE/DIRECTORY/PROTECTION=W:RE DUA1:[FDL]")
status("CREATE/DIRECTORY/OWNER_UIC=[200,201] DUA1:[TESTER]")
status("CREATE/DIRECTORY DUA1:[Q]")
for name, blocks in [("DQ5", 5), ("DQ20", 20), ("DQ90", 90), ("DQ100", 100)]:
    fdl(name, blocks)
do("SET PROTECTION=W:RE DUA1:[FDL]*.FDL;*")
do("DIRECTORY/SIZE=ALL/OWNER/PROTECTION DUA1:[000000...]*.*;*")

# ---- M1A: SYSMAN's frame, before there is a quota file ----

case("M1A", "SYSMAN: its frame, and DISKQUOTA with no quota file")
sysman_start()
sm("SHOW ENVIRONMENT")
sm("SHOW PROFILE")
sm("SHOW TIMEOUT")
sm("FROBNICATE")
sm("DISKQUOTA FROBNICATE")
sm("DISKQUOTA SHOW */DEVICE=DUA1:")
sm("DISKQUOTA ADD [200,201]/DEVICE=DUA1:")
sm("DISKQUOTA ENABLE/DEVICE=DUA1:")
sm("DISKQUOTA DISABLE/DEVICE=DUA1:")
sm("DISKQUOTA REBUILD/DEVICE=DUA1:")
sm("DISKQUOTA SHOW */DEVICE=NLA0:")
sm("DISKQUOTA SHOW */DEVICE=DUA9:")
sm("DO SHOW DEFAULT")
sm("DO SHOW QUOTA/DISK=DUA1:")
sm("SET PROFILE/DEFAULT=DUA1:[000000]")
sm("SHOW PROFILE")
sm("DO SHOW DEFAULT")
sm("SET PROFILE/DEFAULT=SYS$LOGIN")
sm("SET ENVIRONMENT/NODE=NOSUCH", nudge=True)
sm("SHOW ENVIRONMENT")
# HELP's prompts: "Topic? ", then "DISKQUOTA Subtopic? " and the like
# ("opic? " matches each). Returns climb back out; a spare Return at
# "SYSMAN> " only prompts again.
emit('SEND "HELP\\r"')
emit('WAITOR "opic? " 30 "\\r"')
emit('SEND "DISKQUOTA\\r"')
emit('WAITOR "opic? " 30 "\\r"')
emit('SEND "SHOW\\r"')
emit('WAITOR "opic? " 30 "\\r"')
for _ in range(4):
    emit('SEND "\\r"')
    emit("SLEEP 3")
emit('WAIT "SYSMAN> " 30')
# Ctrl/Z leaves SYSMAN; MK says DCL is back.
emit('SEND "\\x1a"')
emit("SLEEP 2")
mark()

# ---- M2A: CREATE, [0,0], REBUILD ----

case("M2A", "SYSMAN: DISKQUOTA CREATE, [0,0]'s defaults, REBUILD")
sysman_start()
sm("DISKQUOTA CREATE/DEVICE=DUA1:", 120)
sm("DISKQUOTA CREATE/DEVICE=DUA1:", 120)
sm("DISKQUOTA SHOW */DEVICE=DUA1:")
sm("DISKQUOTA MODIFY [0,0]/DEVICE=DUA1:/PERMQUOTA=1000/OVERDRAFT=100")
sm("DISKQUOTA SHOW */DEVICE=DUA1:")
sm("DISKQUOTA REBUILD/DEVICE=DUA1:", 120)
sm("DISKQUOTA SHOW */DEVICE=DUA1:")
sm("DISKQUOTA SHOW [0,0]/DEVICE=DUA1:")
sysman_exit()
do("SHOW DEVICE/FULL DUA1:")
do("SHOW DEVICE/FILES/SYSTEM DUA1:")
quota("[1,4]", "[200,201]", "[0,0]")
dumps("as CREATE, MODIFY [0,0], and REBUILD left it")

# ---- M3A: entries ----

case("M3A", "SYSMAN: ADD, MODIFY, REMOVE, DELETE, and SHOW's forms")
sysman_start()
sm("DISKQUOTA ADD [200,201]/DEVICE=DUA1:/PERMQUOTA=200/OVERDRAFT=50")
sm("DISKQUOTA ADD [200,202]/DEVICE=DUA1:")
sm("DISKQUOTA ADD TESTER/DEVICE=DUA1:")
sm("DISKQUOTA ADD [300,1]/DEVICE=DUA1:/PERMQUOTA=10/OVERDRAFT=0")
sm("DISKQUOTA ADD [300,2]/DEVICE=DUA1:/PERMQUOTA=22/OVERDRAFT=2")
sm("DISKQUOTA ADD [300,3]/DEVICE=DUA1:/PERMQUOTA=33/OVERDRAFT=3")
sm("DISKQUOTA ADD DQ164ID/DEVICE=DUA1:/PERMQUOTA=44/OVERDRAFT=4")
sm("DISKQUOTA SHOW */DEVICE=DUA1:")
sm("DISKQUOTA REMOVE [300,2]/DEVICE=DUA1:")
sm("DISKQUOTA ADD [300,4]/DEVICE=DUA1:/PERMQUOTA=55/OVERDRAFT=5")
sm("DISKQUOTA REMOVE [0,0]/DEVICE=DUA1:", nudge=True)
sm("DISKQUOTA REMOVE [300,77]/DEVICE=DUA1:")
sm("DISKQUOTA ADD [0,0]/DEVICE=DUA1:")
sm("DISKQUOTA MODIFY [300,1]/DEVICE=DUA1:/OVERDRAFT=7")
sm("DISKQUOTA MODIFY [999,999]/DEVICE=DUA1:/PERMQUOTA=9")
sm("DISKQUOTA MODIFY [300,4]/DEVICE=DUA1:")
sm("DISKQUOTA ADD [400000,1]/DEVICE=DUA1:")
sm("DISKQUOTA ADD NOSUCHNAME/DEVICE=DUA1:")
sm("DISKQUOTA ADD [300,5]/DEVICE=DUA1:/PERMQUOTA=-1")
sm("DISKQUOTA ADD [300,5]/DEVICE=DUA1:/PERMQUOTA=ABC")
sm("DISKQUOTA ADD [300,5]/DEVICE=DUA1:/OVERDRAFT=4294967295")
sm("DISKQUOTA SHOW */DEVICE=DUA1:")
sm("DISKQUOTA SHOW [300,*]/DEVICE=DUA1:")
sm("DISKQUOTA SHOW [*,201]/DEVICE=DUA1:")
sm("DISKQUOTA SHOW TESTER/DEVICE=DUA1:")
sm("DISKQUOTA SHOW [200,201]/DEVICE=DUA1:")
sm("DISKQUOTA SHOW DQ164ID/DEVICE=DUA1:")
sm("DISKQUOTA SHOW [300,77]/DEVICE=DUA1:")
sm("DISKQUOTA SHOW/DEVICE=DUA1:", nudge=True)
sm("DISKQUOTA SHOW */DEVICE=DUA1:/OUTPUT=DQ164S")
sm("DISKQUOTA SHOW */DEVICE=DUA1:/OUTPUT")
sm("DISKQUOTA DELETE [300,4]/DEVICE=DUA1:")
sm("DISKQUOTA ADD [300,4]/DEVICE=DUA1:/PERMQUOTA=66/OVERDRAFT=6")
sm("DISKQUOTA SHOW */DEVICE=DUA1:")
sm("DISKQUOTA ENABLE/DEVICE=DUA1:")
sysman_exit()
do("DIRECTORY/FULL DQ164S.*,SYSMAN.LIS")
do("TYPE DQ164S.*")
do("TYPE SYSMAN.LIS")
dumps("with entries added and removed, quotas on")
sysman_start()
sm("DISKQUOTA DISABLE/DEVICE=DUA1:")
sm("DISKQUOTA DISABLE/DEVICE=DUA1:")
sysman_exit()
dumps("with entries added and removed, quotas off")
quota("[200,201]")
sysman_start()
sm("DISKQUOTA ENABLE/DEVICE=DUA1:")
sysman_exit()

# ---- U4A: what is charged, as SYSTEM ----

case("U4A", "usage as SYSTEM: a directory, a header, a file's blocks, a new owner, EXQUOTA")
quota("[1,4]", "[200,201]", "[300,1]", "[300,3]")
status("CREATE/DIRECTORY/OWNER_UIC=[200,201] DUA1:[TESTER.SUB]")
quota("[200,201]")
status("CREATE/DIRECTORY/OWNER_UIC=[200,201]/ALLOCATION=10 DUA1:[TESTER.BIG]")
quota("[200,201]")
do("SET PROTECTION=(S:RWED,O:RWED) DUA1:[TESTER]SUB.DIR;1,BIG.DIR;1")
status("DELETE DUA1:[TESTER]SUB.DIR;1,BIG.DIR;1")
quota("[200,201]")
# A file SYSTEM makes in another owner's directory: whose is it?
status("CREATE/FDL=DUA1:[FDL]DQ5 DUA1:[TESTER]BYSYS.DAT")
do("DIRECTORY/SIZE=ALL/OWNER DUA1:[TESTER]")
quota("[1,4]", "[200,201]")
status("DELETE DUA1:[TESTER]BYSYS.DAT;*")
quota("[1,4]", "[200,201]")
# A file of no blocks (its header alone), then of 5, then truncated.
status("CREATE/FDL=DUA1:[FDL]DQ5 DUA1:[Q]FIVE.DAT")
quota("[1,4]")
do("OPEN/WRITE F DUA1:[Q]EMPTY.DAT")
do("CLOSE F")
quota("[1,4]")
status("SET FILE/TRUNCATE DUA1:[Q]FIVE.DAT")
quota("[1,4]")
do("DIRECTORY/SIZE=ALL/OWNER DUA1:[Q]")
# A new owner: [300,1] has 10 blocks and overdraft 7; [300,3] 33 and 3;
# [555,5] has no entry; DQ164ID is a resource identifier.
status("CREATE/FDL=DUA1:[FDL]DQ20 DUA1:[Q]TWENTY.DAT")
quota("[1,4]")
status("SET FILE/OWNER_UIC=[300,1] DUA1:[Q]TWENTY.DAT")
quota("[1,4]", "[300,1]")
status("SET FILE/OWNER_UIC=[300,3] DUA1:[Q]TWENTY.DAT")
quota("[1,4]", "[300,1]", "[300,3]")
status("SET FILE/OWNER_UIC=[555,5] DUA1:[Q]EMPTY.DAT")
quota("[1,4]", "[555,5]")
status("CREATE/FDL=DUA1:[FDL]DQ5 DUA1:[Q]ID.DAT")
status("SET FILE/OWNER_UIC=DQ164ID DUA1:[Q]ID.DAT")
quota("[1,4]", "DQ164ID")
do("DIRECTORY/SIZE=ALL/OWNER DUA1:[Q]")
# SYSTEM held to a quota of 1: with EXQUOTA, without it.
sysman_start()
sm("DISKQUOTA ADD [1,4]/DEVICE=DUA1:/PERMQUOTA=1/OVERDRAFT=0")
sm("DISKQUOTA MODIFY [1,4]/DEVICE=DUA1:/PERMQUOTA=1/OVERDRAFT=0", nudge=True)
sm("DISKQUOTA SHOW [1,*]/DEVICE=DUA1:")
sysman_exit()
do("SET PROCESS/PRIVILEGES=EXQUOTA")
do("SHOW PROCESS/PRIVILEGES")
status("CREATE/FDL=DUA1:[FDL]DQ5 DUA1:[Q]EXQ.DAT")
quota("[1,4]")
do("SET PROCESS/PRIVILEGES=NOEXQUOTA")
do("SHOW PROCESS/PRIVILEGES")
status("CREATE/FDL=DUA1:[FDL]DQ5 DUA1:[Q]NOEXQ.DAT")
status("COPY DUA1:[FDL]DQ5.FDL DUA1:[Q]NOEXQ.FDL")
quota("[1,4]")
do("SET PROCESS/PRIVILEGES=EXQUOTA")
sysman_start()
sm("DISKQUOTA MODIFY [1,4]/DEVICE=DUA1:/PERMQUOTA=1000/OVERDRAFT=100")
sysman_exit()
do("DIRECTORY/SIZE=ALL/OWNER DUA1:[000000...]*.*;*")

# ---- U5A: the limit, as TESTER ----

case("U5A", "the limit: TESTER, [200,201], quota 200 and overdraft 50, in a batch job")
text_file("DQ164T.COM", [
    "$ SET NOON",
    "$ SHOW PROCESS/PRIVILEGES",
    "$ SET DEFAULT DUA1:[TESTER]",
    "$ SHOW QUOTA/DISK=DUA1:",
    "$ SHOW QUOTA/DISK=DUA1:/USER=[300,1]",
    "$ SHOW SYMBOL $STATUS",
    "$ SHOW QUOTA/DISK=DUA1:/USER=TESTER",
    "$ OPEN/WRITE F E.TXT",
    "$ CLOSE F",
    "$ SHOW QUOTA/DISK=DUA1:",
    "$ CREATE/FDL=DUA1:[FDL]DQ100 A.DAT",
    "$ SHOW SYMBOL $STATUS",
    "$ SHOW QUOTA/DISK=DUA1:",
    "$ CREATE/FDL=DUA1:[FDL]DQ90 B.DAT",
    "$ SHOW SYMBOL $STATUS",
    "$ SHOW QUOTA/DISK=DUA1:",
    "$ CREATE/FDL=DUA1:[FDL]DQ20 C.DAT",
    "$ SHOW SYMBOL $STATUS",
    "$ SHOW QUOTA/DISK=DUA1:",
    "$ DIRECTORY/SIZE=ALL",
    "$ X = F$FAO(\"!500*X\")",
    "$ N = 0",
    "$ OPEN/APPEND F E.TXT",
    "$ LOOP:",
    "$ WRITE F X",
    "$ S = $STATUS",
    "$ IF .NOT. S THEN GOTO WDONE",
    "$ N = N + 1",
    "$ IF N .LT. 120 THEN GOTO LOOP",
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
    "$ COPY A.DAT A2.DAT",
    "$ SHOW SYMBOL $STATUS",
    "$ SHOW QUOTA/DISK=DUA1:",
    "$ DIRECTORY/SIZE=ALL",
    "$ DELETE B.DAT;*",
    "$ SHOW QUOTA/DISK=DUA1:",
    "$ CREATE/FDL=DUA1:[FDL]DQ5 D.DAT",
    "$ SHOW SYMBOL $STATUS",
    "$ SHOW QUOTA/DISK=DUA1:",
    "$ DELETE *.*;*",
    "$ SHOW QUOTA/DISK=DUA1:",
    "$ DIRECTORY/SIZE=ALL",
    # SYSMAN last: without OPER it may stop at once, and its lines then
    # reach DCL, where EXIT ends the job.
    "$ RUN SYS$SYSTEM:SYSMAN",
    "DISKQUOTA SHOW TESTER/DEVICE=DUA1:",
    "DISKQUOTA ADD [200,299]/DEVICE=DUA1:",
    "EXIT",
    "$ SHOW SYMBOL $STATUS",
])
do("SET PROTECTION=W:RE DQ164T.COM")
do("START/QUEUE SYS$BATCH")
do("SUBMIT/USER=TESTER/NOPRINTER/LOG=SYS$SYSDEVICE:[TESTER]DQ164T.LOG DQ164T.COM")
do("SYNCHRONIZE/ENTRY='$ENTRY'", 300)
do("TYPE SYS$SYSDEVICE:[TESTER]DQ164T.LOG")
quota("[200,201]")
do("DIRECTORY/SIZE=ALL/OWNER DUA1:[TESTER]")
do("DELETE SYS$SYSDEVICE:[TESTER]DQ164T.LOG;*,DQ164T.COM;*")

# ---- U6A: a quota below the usage ----

case("U6A", "a quota below the usage: MODIFY's warning, and SHOW QUOTA's OVERDRAWN")
quota("[300,3]")
sysman_start()
sm("DISKQUOTA MODIFY [300,3]/DEVICE=DUA1:/PERMQUOTA=10", nudge=True)
sm("DISKQUOTA SHOW [300,3]/DEVICE=DUA1:")
sysman_exit()
quota("[300,3]")
sysman_start()
sm("DISKQUOTA MODIFY [300,3]/DEVICE=DUA1:/PERMQUOTA=33")
sysman_exit()

# ---- R7A: stale usage, ANALYZE, REBUILD ----

case("R7A", "stale usage: files charged while quotas were off, ANALYZE/DISK_STRUCTURE, REBUILD")
sysman_start()
sm("DISKQUOTA DISABLE/DEVICE=DUA1:")
sysman_exit()
status("CREATE/FDL=DUA1:[FDL]DQ20 DUA1:[Q]STALE1.DAT")
status("SET FILE/OWNER_UIC=[300,1] DUA1:[Q]STALE1.DAT")
status("CREATE/FDL=DUA1:[FDL]DQ5 DUA1:[Q]STALE2.DAT")
status("SET FILE/OWNER_UIC=[600,1] DUA1:[Q]STALE2.DAT")
status("DELETE DUA1:[Q]FIVE.DAT;*")
sysman_start()
sm("DISKQUOTA ENABLE/DEVICE=DUA1:")
sm("DISKQUOTA SHOW */DEVICE=DUA1:")
sysman_exit()
status("ANALYZE/DISK_STRUCTURE DUA1:", 120)
status("ANALYZE/DISK_STRUCTURE/REPAIR DUA1:", 120)
status("ANALYZE/DISK_STRUCTURE DUA1:", 120)
sysman_start()
sm("DISKQUOTA SHOW */DEVICE=DUA1:")
sm("DISKQUOTA DISABLE/DEVICE=DUA1:")
sysman_exit()
status("CREATE/FDL=DUA1:[FDL]DQ5 DUA1:[Q]STALE3.DAT")
status("SET FILE/OWNER_UIC=[600,2] DUA1:[Q]STALE3.DAT")
sysman_start()
sm("DISKQUOTA ENABLE/DEVICE=DUA1:")
sm("DISKQUOTA REBUILD/DEVICE=DUA1:", 120)
sm("DISKQUOTA SHOW */DEVICE=DUA1:")
sysman_exit()
status("ANALYZE/DISK_STRUCTURE DUA1:", 120)
do("DIRECTORY/SIZE=ALL/OWNER DUA1:[000000...]*.*;*")

# ---- F8A: the file as the run leaves it ----

case("F8A", "QUOTA.SYS with usage in it")
dumps("with usage, quotas on")
sysman_start()
sm("DISKQUOTA DISABLE/DEVICE=DUA1:")
sysman_exit()
dumps("with usage, quotas off")
sysman_start()
sm("DISKQUOTA ENABLE/DEVICE=DUA1:")
sysman_exit()

# ---- T9A: MOUNT and SHOW QUOTA's forms ----

case("T9A", "MOUNT /QUOTA and /NOQUOTA with a quota file; SHOW QUOTA's forms")
status("SHOW QUOTA/DISK=DUA1:")
do("SET DEFAULT DUA1:[000000]")
status("SHOW QUOTA")
status("SHOW QUOTA/USER=TESTER")
status("SHOW QUOTA/USER=DQ164ID")
status("SHOW QUOTA/USER=[300,3]")
status("SHOW QUOTA/DISK")
do("SET DEFAULT SYS$LOGIN")
status("DISMOUNT DUA1:")
status("MOUNT/SYSTEM DUA1: DQ164")
do("SHOW DEVICE/FULL DUA1:")
do("SHOW DEVICE/FILES/SYSTEM DUA1:")
quota("[300,3]")
sysman_start()
sm("DISKQUOTA DISABLE/DEVICE=DUA1:")
sysman_exit()
status("DISMOUNT DUA1:")
status("MOUNT/SYSTEM DUA1: DQ164")
quota("[300,3]")
status("DISMOUNT DUA1:")
status("MOUNT/SYSTEM/NOQUOTA DUA1: DQ164")
do("SHOW DEVICE/FULL DUA1:")
quota("[300,3]")
sysman_start()
sm("DISKQUOTA SHOW */DEVICE=DUA1:")
sm("DISKQUOTA ENABLE/DEVICE=DUA1:")
sm("DISKQUOTA SHOW */DEVICE=DUA1:")
sysman_exit()
status("DISMOUNT DUA1:")
status("MOUNT/SYSTEM/QUOTA DUA1: DQ164")
quota("[300,3]")
# Last, as it may take the file away: DELETE of QUOTA.SYS while quotas
# are on. First a copy of the container as VMS left it, by simh's "!"
# (a host command; an older simh just says it doesn't know "!").
status("DISMOUNT DUA1:")
simh("detach rq1", f"! cp {DISK} testdata/disks/dq164.vms", "set rq1 rx33", f"attach rq1 {DISK}")
status("MOUNT/SYSTEM DUA1: DQ164")
status("DELETE DUA1:[000000]QUOTA.SYS;1")
status("DIRECTORY/SIZE=ALL DUA1:[000000]QUOTA.SYS;*")
quota("[300,3]")
status("DISMOUNT DUA1:")

# ---- Z99: tidy up ----

case("Z99", "tidy up: RQ1 detached, the identifier, the terminal's width, the files", True)
simh("detach rq1")
do("SET DEFAULT SYS$SYSTEM")
status("MCR AUTHORIZE REMOVE/IDENTIFIER DQ164ID")
do("SET DEFAULT SYS$LOGIN")
do("SET TERMINAL/WIDTH='W0'")
do("DELETE DQ164*.*;*")
do("DELETE SYSMAN.LIS;*")
# MK goes last, so no MK can follow it.
emit('SEND "DELETE/SYMBOL/GLOBAL MK\\r"')
emit('SEND "WRITE SYS$OUTPUT \\"DQ\\"+\\"164 DONE\\"\\r"')
emit('WAIT "DQ164 DONE"')

write(OUT)
