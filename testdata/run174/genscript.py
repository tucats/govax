#!/usr/bin/env python3
"""genscript.py - writes run174.script, the Phase 174 probe's cases for
testdata/tt143/ttprobe.py (testdata/run174/README.md). Run it from the
repository root after changing it:

    python3 testdata/run174/genscript.py

Each DCL command is followed by MK, a global symbol that writes
"END"+"MARK", and the step waits for ENDMARK, which only MK's output
holds; ST shows $STATUS as "STATUS %Xnnnnnnnn". RUN174.COM defines both.
A RUN that creates a process is given a few seconds before its report
is typed, and a process that hibernates is looked at with FINDPID.COM
and stopped with STOPNAME.COM, which work by name in any group.
"""
import os

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, "run174.script")

lines = []


def emit(s=""):
    lines.append(s)


def q(s):
    """A string in the script's double quotes, with \\r and the like
    written as Python escapes, as the driver reads them."""
    out = []
    for ch in s:
        if ch == "\\":
            out.append("\\\\")
        elif ch == '"':
            out.append('\\"')
        elif ch == "\r":
            out.append("\\r")
        elif ord(ch) < 32:
            out.append("\\x%02x" % ord(ch))
        else:
            out.append(ch)
    return '"' + "".join(out) + '"'


def case(cid, title):
    emit()
    emit(f"CASE {cid} {title}")


def mark(secs=60):
    emit('SEND "MK\\r"')
    emit(f'WAIT "ENDMARK" {secs}')


def do(cmd, secs=60):
    """Types a DCL command, then MK, and waits for MK's line."""
    emit(f"SEND {q(cmd + chr(13))}")
    mark(secs)


def status(cmd, secs=60):
    """Types a DCL command, then ST for $STATUS, then MK."""
    emit(f"SEND {q(cmd + chr(13))}")
    emit('SEND "ST\\r"')
    mark(secs)


def sleep(secs):
    emit(f"SLEEP {secs}")


def types(*files):
    """TYPEs each file, after a pause for the process writing it."""
    for f in files:
        do(f"TYPE {f}")


def find(name):
    do(f"@FINDPID {name}")


def stop(name):
    do(f"@STOPNAME {name}")


emit("# run174.script - Phase 174's probe, typed by testdata/tt143/ttprobe.py:")
emit("# RUN (Process) on VMS 7.1. What a detached process and a RUN")
emit("# subprocess have (DETINFO's reports), RUN's messages, the qualifiers,")
emit("# LOGINOUT with and without /AUTHORIZE, the scheduling qualifiers and")
emit("# the hibernate-and-recall loop (TICK's files), CANCEL, and a creator")
emit("# without privileges (a TESTER batch job). Written by genscript.py; see")
emit("# README.md.")
emit("#")
emit("# Before Ctrl/\\ starts it: logged in as SYSTEM at the console, the")
emit("# exchange volume mounted /SYSTEM, RUN174.COM run, at the \"$ \" prompt")
emit("# in RUN174_DIR, SYS$BATCH started.")

# ---- S: the starting point ----

case("S00", "the starting point: the system, SYSTEM's process, the PQL parameters")
emit('SEND "\\r"')
emit('WAIT "$ "')
mark()
do('W F$GETSYI("VERSION"), " ", F$GETSYI("NODENAME")')
do("SHOW DEFAULT")
do("SHOW PROCESS/PRIVILEGES")
do("SHOW PROCESS/QUOTAS")
do('W "MAXDETACH ", F$GETJPI("","MAXDETACH"), " PRIB ", F$GETJPI("","PRIB"), " CPULIM ", F$GETJPI("","CPULIM")')
emit(f"SEND {q('MCR SYSGEN' + chr(13))}")
emit('WAIT "SYSGEN> "')
emit(f"SEND {q('SHOW/PQL' + chr(13))}")
emit('WAIT "SYSGEN> "')
emit(f"SEND {q('EXIT' + chr(13))}")
mark()

# ---- R: RUN's process qualifiers, the streams, and RUN's words ----

case("R01", "a detached process given all three streams")
status("RUN/DETACHED/PROCESS_NAME=D01/INPUT=NL:/OUTPUT=D01.LOG/ERROR=D01.ERR DETINFO")
sleep(4)
types("D01.TXT", "D01.LOG", "D01.ERR")

case("R02", "a detached process given no streams")
status("RUN/DETACHED/PROCESS_NAME=D02 DETINFO")
sleep(4)
types("D02.TXT")
do("DIRECTORY")

case("R03", "a RUN subprocess given no streams")
status("RUN/PROCESS_NAME=S03 DETINFO")
sleep(4)
types("S03.TXT")

case("R04", "a RUN subprocess given all three streams")
status("RUN/PROCESS_NAME=S04/INPUT=NL:/OUTPUT=S04.LOG/ERROR=S04.ERR DETINFO")
sleep(4)
types("S04.TXT", "S04.LOG", "S04.ERR")

case("R05", "no process name, and /NODETACHED alone")
status("RUN/DETACHED DETINFO")
sleep(4)
status("RUN/NODETACHED DETINFO")
sleep(4)
do("DIRECTORY NONAME.TXT")
types("NONAME.TXT;-1", "NONAME.TXT")

case("R06", "/OUTPUT of 63 and of 64 characters")
o63 = "R06A" + "X" * 55 + ".LOG"
o64 = "R06B" + "X" * 56 + ".LOG"
status(f"RUN/DETACHED/PROCESS_NAME=D06A/OUTPUT={o63} DETINFO")
status(f"RUN/DETACHED/PROCESS_NAME=D06B/OUTPUT={o64} DETINFO")
sleep(4)
do("DIRECTORY D06*.TXT")

case("R07", "RUN's errors: no image, a long name, a UIC, a wildcard, /DEBUG, a mailbox")
status("RUN/DETACHED/PROCESS_NAME=D07 NOSUCH")
status("RUN/DETACHED/PROCESS_NAME=ABCDEFGHIJKLMNOP DETINFO")
# No /PRIORITY=32 here: VMS 7.1 passed it on and bug-checked
# (INVEXCEPTN in RUNDET.EXE, vax/run174-crash.raw).
status("RUN/DETACHED/PROCESS_NAME=D07U/UIC=[1,2,3] DETINFO")
status("RUN/DETACHED/PROCESS_NAME=D07W DET*")
status("RUN/DETACHED/PROCESS_NAME=D07D/DEBUG DETINFO")
status("RUN/PROCESS_NAME=D07M/MAILBOX=9999 DETINFO")
emit(f"SEND {q('RUN/DETACHED/PROCESS_NAME=D07F' + chr(13))}")
emit('WAIT "File: "')
emit(f"SEND {q('DETINFO' + chr(13))}")
emit('SEND "ST\\r"')
mark()
sleep(4)
do("DIRECTORY D07*.TXT")

case("R08", "a hibernating detached process and subprocess, and a name taken")
status("RUN/DETACHED/DELAY=0:30:00/PROCESS_NAME=HOLD TICK")
status("RUN/DELAY=0:30:00/PROCESS_NAME=SUBH TICK")
status("RUN/DETACHED/PROCESS_NAME=HOLD DETINFO")
status("RUN/PROCESS_NAME=SUBH DETINFO")

case("R09", "looking at them: F$GETJPI, SHOW PROCESS, SHOW SYSTEM, SHOW USERS")
find("HOLD")
do("SHOW PROCESS/IDENTIFICATION='FOUND'")
find("SUBH")
do("SHOW PROCESS/IDENTIFICATION='FOUND'")
do("SHOW PROCESS/SUBPROCESSES")
do("SHOW SYSTEM")
do("SHOW USERS")
do("SHOW USERS/FULL")

case("R10", "RUN in a command procedure, and with SET MESSAGE's parts off")
do("@R08")
sleep(4)
do("DIRECTORY D08*.TXT")

# ---- P: privileges, priority, flags, UIC, and the other qualifiers ----

case("P01", "/PRIVILEGES=NOSAME, =(SAME,NOOPER), and =(TMPMBX,NETMBX)")
status("RUN/DETACHED/PROCESS_NAME=D11/PRIVILEGES=NOSAME DETINFO")
status("RUN/DETACHED/PROCESS_NAME=D12/PRIVILEGES=(SAME,NOOPER) DETINFO")
status("RUN/DETACHED/PROCESS_NAME=D13/PRIVILEGES=(TMPMBX,NETMBX) DETINFO")
sleep(4)
types("D11.TXT", "D12.TXT", "D13.TXT")

case("P02", "/PRIORITY=2 and /PRIORITY=8")
status("RUN/DETACHED/PROCESS_NAME=D14/PRIORITY=2 DETINFO")
status("RUN/DETACHED/PROCESS_NAME=D15/PRIORITY=8 DETINFO")
sleep(4)
types("D14.TXT", "D15.TXT")

case("P03", "the flags: /NORESOURCE_WAIT /SERVICE_FAILURE /NOSWAPPING /NOACCOUNTING")
status("RUN/DETACHED/PROCESS_NAME=D16/NORESOURCE_WAIT/SERVICE_FAILURE/NOSWAPPING/NOACCOUNTING DETINFO")
status("RUN/DETACHED/PROCESS_NAME=D16B/RESOURCE_WAIT/NOSERVICE_FAILURE/SWAPPING/ACCOUNTING DETINFO")
sleep(4)
types("D16.TXT", "D16B.TXT")

case("P04", "/UIC by number, by name, and in brackets")
status("RUN/PROCESS_NAME=D17/UIC=[200,201] DETINFO")
status("RUN/PROCESS_NAME=D18/UIC=TESTER DETINFO")
status("RUN/PROCESS_NAME=D19/UIC=[TESTER] DETINFO")
sleep(4)
types("D17.TXT", "D18.TXT", "D19.TXT")

case("P05", "/TRUSTED with and without /DETACHED")
status("RUN/PROCESS_NAME=D20/TRUSTED DETINFO")
status("RUN/DETACHED/PROCESS_NAME=D21/TRUSTED DETINFO")
sleep(4)
types("D21.TXT")

case("P06", "/ON naming this node and another")
do('NODE = F$GETSYI("NODENAME")')
status("RUN/DETACHED/PROCESS_NAME=D22/ON='NODE' DETINFO")
status("RUN/DETACHED/PROCESS_NAME=D23/ON=FOO DETINFO")
sleep(4)
do("DIRECTORY D2%.TXT")

case("P07", "/DUMP on an image that faults, and the same without it")
status("RUN/DETACHED/DUMP/PROCESS_NAME=F24/OUTPUT=F24.LOG/ERROR=F24.ERR DETINFO")
status("RUN/DETACHED/PROCESS_NAME=F25/OUTPUT=F25.LOG/ERROR=F25.ERR DETINFO")
sleep(10)
types("F24.LOG", "F24.ERR", "F25.LOG", "F25.ERR")
do("DIRECTORY/SIZE/DATE *.DMP")

# ---- Q: quotas ----

case("Q01", "a detached process's quotas above SYSTEM's, with DETACH")
status("RUN/DETACHED/PROCESS_NAME=D26'QBIG'/TIME_LIMIT=0:01:00 DETINFO")
sleep(4)
types("D26.TXT")

case("Q02", "the same without DETACH and CMKRNL")
do("SET PROCESS/PRIVILEGE=(NODETACH,NOCMKRNL)")
status("RUN/DETACHED/PROCESS_NAME=D27'QBIG' DETINFO")
do("SET PROCESS/PRIVILEGE=(DETACH,CMKRNL)")
sleep(4)
types("D27.TXT")

case("Q03", "quotas below the PQL_M minimums")
status("RUN/DETACHED/PROCESS_NAME=D28'QLOW' DETINFO")
sleep(4)
types("D28.TXT")

case("Q04", "a subprocess's quotas, and /TIME_LIMIT taken from the creator")
status("RUN/PROCESS_NAME=S29'QBIG' DETINFO")
status("RUN/PROCESS_NAME=S30/TIME_LIMIT=0:01:00 DETINFO")
do('W "CPULIM ", F$GETJPI("","CPULIM")')
sleep(4)
types("S29.TXT", "S30.TXT")

# ---- L: LOGINOUT ----

LOGIN = "SYS$SYSTEM:LOGINOUT/INPUT=RUN174_DIR:LOGIN174.COM"

case("L01", "LOGINOUT detached, without /AUTHORIZE")
status(f"RUN/DETACHED/PROCESS_NAME=L01 {LOGIN}/OUTPUT=L01.LOG")
sleep(10)
types("L01.LOG")

case("L02", "LOGINOUT detached, with /AUTHORIZE")
status(f"RUN/DETACHED/AUTHORIZE/PROCESS_NAME=L02 {LOGIN}/OUTPUT=L02.LOG")
sleep(10)
types("L02.LOG")

case("L03", "/AUTHORIZE with /UIC=[200,201], and the quota qualifiers")
status(f"RUN/DETACHED/AUTHORIZE/UIC=[200,201]/PROCESS_NAME=L03 {LOGIN}/OUTPUT=L03.LOG'QBIG'")
sleep(10)
types("L03.LOG")

case("L04", "LOGINOUT given /ERROR and /JOB_TABLE_QUOTA")
status(f"RUN/DETACHED/PROCESS_NAME=L04/JOB_TABLE_QUOTA=5000 {LOGIN}/OUTPUT=L04.LOG/ERROR=L04.ERR")
sleep(10)
types("L04.LOG")
do("DIRECTORY L04.*")

case("L05", "LOGINOUT in a RUN subprocess")
status(f"RUN/PROCESS_NAME=L05 {LOGIN}/OUTPUT=L05.LOG")
sleep(10)
types("L05.LOG")

# ---- H: scheduling, the hibernate-and-recall loop, and CANCEL ----

case("H01", "/DELAY alone: after its RET, does the process hibernate again?")
status("RUN/DETACHED/DELAY=0:00:05/PROCESS_NAME=A01 TICK")
find("A01")
sleep(10)
types("A01.TXT")
find("A01")
stop("A01")
sleep(2)
types("A01.TXT")

case("H02", "/INTERVAL, then CANCEL, then STOP")
status("RUN/DETACHED/INTERVAL=0:00:03/PROCESS_NAME=I02 TICK")
sleep(10)
types("I02.TXT")
status("CANCEL I02")
sleep(7)
types("I02.TXT")
find("I02")
status("STOP I02")
sleep(2)
types("I02.TXT")

case("H03", "/INTERVAL, an error status from the third call")
status("RUN/DETACHED/INTERVAL=0:00:03/PROCESS_NAME=E03/OUTPUT=E03.LOG/ERROR=E03.ERR TICK")
sleep(13)
types("E03.TXT", "E03.LOG", "E03.ERR")
find("E03")

case("H04", "/INTERVAL, $EXIT from the third call")
status("RUN/DETACHED/INTERVAL=0:00:03/PROCESS_NAME=X04 TICK")
sleep(13)
types("X04.TXT")
find("X04")

case("H05", "/SCHEDULE: now, a time with a delta, and tomorrow")
do('T = F$CVTIME(,"ABSOLUTE")')
status("RUN/SCHEDULE=\"''T'\"/PROCESS_NAME=S05A TICK")
status("RUN/SCHEDULE=+0:00:06/PROCESS_NAME=S05B TICK")
status("RUN/SCHEDULE=TOMORROW/PROCESS_NAME=S05C TICK")
find("S05C")
do("SHOW PROCESS/SUBPROCESSES")
sleep(10)
types("S05A.TXT", "S05B.TXT")
status("STOP S05A")
status("STOP S05B")
status("STOP S05C")

case("H06", "/DELAY with /INTERVAL, in a subprocess")
status("RUN/DELAY=0:00:04/INTERVAL=0:00:03/PROCESS_NAME=I06 TICK")
sleep(12)
types("I06.TXT")
status("STOP I06")

case("H07", "CANCEL's words")
status("CANCEL")
status("CANCEL NOSUCH")
find("HOLD")
status("CANCEL/IDENTIFICATION='FOUND'")
status("CANCEL HOLD")
status("CANCEL 'NODE'::HOLD")
status("CANCEL FOO::HOLD")
status("CANCEL SUBH")
find("HOLD")

case("H08", "bad times, and a zero interval")
status("RUN/DELAY=XYZ/PROCESS_NAME=H08 TICK")
status("RUN/INTERVAL=0/PROCESS_NAME=H08B TICK")
stop("H08B")
sleep(2)
do("DIRECTORY H08*.TXT")

# ---- T: TESTER, a creator without privileges ----

case("T00", "TESTER's MAXDETACH set to 2, and the batch job")
do("SET DEFAULT SYS$SYSTEM")
emit(f"SEND {q('MCR AUTHORIZE SHOW TESTER' + chr(13))}")
emit(f"WAITRE {q(r'Maxdetach:\s+(\d+)')} 30")
mark()
do("MCR AUTHORIZE MODIFY TESTER/MAXDETACH=2")
do("SET DEFAULT RUN174_DIR")
find("HOLD")
status("SUBMIT/USER=TESTER/NOPRINTER/LOG_FILE=RUN174_DIR:RUN174T.LOG/PARAMETERS=('FOUND') RUN174_DIR:RUN174T.COM")
do("SYNCHRONIZE/ENTRY='$ENTRY'", 300)
do("SET DEFAULT SYS$SYSTEM")
emit(f"SENDF {q('MCR AUTHORIZE MODIFY TESTER/MAXDETACH={1}' + chr(13))}")
mark()
do("SET DEFAULT RUN174_DIR")

case("T01", "the batch job's log and its processes' reports")
types("RUN174T.LOG", "T02.TXT", "T03.TXT", "T04P.TXT", "T05.LOG", "T05N.LOG")
do("DIRECTORY T*.*")

case("T02", "after the job: TOUT ticks on, TSUB ended with it")
types("TSUB.TXT", "TOUT.TXT")
find("TOUT")
find("TSUB")
sleep(11)
types("TOUT.TXT")
stop("TOUT")

# ---- Z: the end ----

case("Z99", "the end: the held processes stopped, what's left")
stop("HOLD")
status("STOP SUBH")
sleep(2)
do("SHOW PROCESS/SUBPROCESSES")
do("SHOW SYSTEM")
do("DIRECTORY/SIZE")
do("SET DEFAULT SYS$LOGIN")
do("DEASSIGN/SYSTEM RUN174_DIR")

with open(OUT, "w") as f:
    f.write("\n".join(lines) + "\n")
