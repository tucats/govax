# cases.py - generates msg157.script, Phase 157's probe script, from the
# table of cases below (testdata/msg157/README.md). Run it from anywhere:
#
#     python3 testdata/msg157/cases.py
#
# Each command in a case is typed at the "$ " prompt and followed by STS,
# MSG157.COM's symbol that shows $STATUS and its message.
import os
P = ["", "[.NOSUCHDIR]", "NOSUCHDEV:"]

def three(cmd):          # a missing file, directory, and device
    return [cmd.format(p=p) for p in P]

def two(cmd):            # a missing directory and device (outputs)
    return [cmd.format(p=p) for p in P[1:]]

F = [
 ("F01", "TYPE", three("TYPE {p}NOSUCH.TXT")),
 ("F02", "COPY", three("COPY {p}NOSUCH.TXT Y.TXT")),
 ("F03", "APPEND", three("APPEND {p}NOSUCH.TXT T2.TXT")),
 ("F04", "RENAME", three("RENAME {p}NOSUCH.TXT Y.TXT")),
 ("F05", "DELETE", three("DELETE {p}NOSUCH.TXT;")),
 ("F06", "PURGE", three("PURGE {p}NOSUCH.TXT")),
 ("F07", "DIRECTORY", three("DIRECTORY {p}NOSUCH.TXT")),
 ("F08", "DUMP", three("DUMP {p}NOSUCH.TXT")),
 ("F09", "DIFFERENCES", three("DIFFERENCES {p}NOSUCH.TXT T.TXT")),
 ("F10", "SEARCH", three("SEARCH {p}NOSUCH.TXT HELLO")),
 ("F11", "CONVERT", three("CONVERT {p}NOSUCH.TXT Y.TXT")),
 ("F12", "ANALYZE/RMS_FILE", three("ANALYZE/RMS_FILE/OUTPUT=NL: {p}NOSUCH.DAT")),
 ("F13", "BACKUP's save set", three("BACKUP {p}NOSUCH.BCK/SAVE_SET [.RESTORE]")),
 ("F14", "EDIT/SUM", three("EDIT/SUM {p}NOSUCH.TXT/UPDATE=T.TXT/OUTPUT=Y.TXT")),
 ("F15", "OPEN", three("OPEN/READ F {p}NOSUCH.TXT")),
 ("F16", "@", three("@{p}NOSUCH")),
 ("F17", "SET FILE", three("SET FILE/PROTECTION=W:R {p}NOSUCH.TXT")),
 ("F18", "SET SECURITY", three("SET SECURITY/PROTECTION=W:R {p}NOSUCH.TXT")),
 ("F19", "SHOW SECURITY", three("SHOW SECURITY {p}NOSUCH.TXT")),
 ("F20", "CREATE/FDL", three("CREATE/FDL={p}NOSUCH Y.DAT")),
 ("F21", "SET COMMAND", three("SET COMMAND {p}NOSUCH")),
 ("F22", "RUN", three("RUN {p}NOSUCH")),
 ("F23", "MACRO", three("MACRO {p}NOSUCH")),
 ("F24", "LINK", three("LINK {p}NOSUCH")),
 ("F25", "LIBRARY/LIST", three("LIBRARY/LIST {p}NOSUCH.OLB")),
 ("F26", "ANALYZE/OBJECT", three("ANALYZE/OBJECT/OUTPUT=NL: {p}NOSUCH")),
 ("F27", "ANALYZE/IMAGE", three("ANALYZE/IMAGE/OUTPUT=NL: {p}NOSUCH")),
 ("F28", "SUBMIT", three("SUBMIT/NOPRINTER {p}NOSUCH")),
 ("F29", "PRINT", three("PRINT {p}NOSUCH.TXT")),
 ("F30", "LINK's library", three("LINK/NOEXECUTABLE X,{p}NOSUCH/LIBRARY")),
 ("F31", "LINK's options file", three("LINK/NOEXECUTABLE X,{p}NOSUCH/OPTIONS")),
 ("F32", "MACRO's library", three("MACRO/NOOBJECT X+{p}NOSUCH/LIBRARY")),
 ("F33", "LIBRARY/INSERT's module", three("LIBRARY/INSERT X.OLB {p}NOSUCH.OBJ")),
 ("F34", "LIBRARY/INSERT's library", three("LIBRARY/INSERT {p}NOSUCH.OLB X.OBJ")),
 ("F35", "TYPE, the second of two files", ["TYPE T.TXT,NOSUCH.TXT"]),
 ("F36", "LINK, the second of two objects", ["LINK/NOEXECUTABLE X,NOSUCH"]),
 ("F37", "MACRO, the second of two sources", ["MACRO/NOOBJECT X+NOSUCH"]),
]

WILD = [
 ("W01", "wildcards that match nothing", [
   "TYPE NOSUCH*.TXT", "COPY NOSUCH*.TXT Y.TXT", "DELETE NOSUCH*.TXT;*",
   "PURGE NOSUCH*.*", "DIRECTORY NOSUCH*.*", "RENAME NOSUCH*.TXT Y.*",
   "SEARCH NOSUCH*.TXT HELLO", "DIFFERENCES NOSUCH*.TXT",
   "BACKUP NOSUCH*.TXT Y.BCK/SAVE_SET", "LIBRARY/LIST NOSUCH*.OLB",
   "MACRO NOSUCH*", "LINK NOSUCH*", "SET FILE/PROTECTION=W:R NOSUCH*.TXT"]),
]

O = [
 ("O01", "COPY's output", two("COPY T.TXT {p}Y.TXT")),
 ("O02", "APPEND's output", two("APPEND T.TXT {p}Y.TXT")),
 ("O03", "RENAME's new name", two("RENAME T2.TXT {p}Y.TXT")),
 ("O04", "CONVERT's output", two("CONVERT T.TXT {p}Y.TXT")),
 ("O05", "MACRO/OBJECT", two("MACRO/OBJECT={p}Y.OBJ X")),
 ("O06", "MACRO/LIST", two("MACRO/NOOBJECT/LIST={p}Y.LIS X")),
 ("O07", "LINK/EXECUTABLE", two("LINK/EXECUTABLE={p}Y.EXE X")),
 ("O08", "LINK/MAP", two("LINK/NOEXECUTABLE/MAP={p}Y.MAP X")),
 ("O09", "LIBRARY/CREATE", two("LIBRARY/CREATE {p}Y.OLB")),
 ("O10", "LIBRARY/EXTRACT's output", two("LIBRARY/EXTRACT=X/OUTPUT={p}Y.OBJ X.OLB")),
 ("O11", "LIBRARY/LIST's output", two("LIBRARY/LIST={p}Y.LIS X.OLB")),
 ("O12", "ANALYZE/OBJECT/OUTPUT", two("ANALYZE/OBJECT/OUTPUT={p}Y.ANL X")),
 ("O13", "ANALYZE/RMS_FILE/OUTPUT", two("ANALYZE/RMS_FILE/OUTPUT={p}Y.ANL T.TXT")),
 ("O14", "DIRECTORY/OUTPUT", two("DIRECTORY/OUTPUT={p}Y.LIS")),
 ("O15", "DIFFERENCES/OUTPUT", two("DIFFERENCES/OUTPUT={p}Y.DIF T.TXT T2.TXT")),
 ("O16", "SEARCH/OUTPUT", two("SEARCH/OUTPUT={p}Y.LIS T.TXT HELLO")),
 ("O17", "BACKUP's save set", two("BACKUP T.TXT {p}Y.BCK/SAVE_SET")),
 ("O18", "OPEN/WRITE", two("OPEN/WRITE F {p}Y.TXT")),
 ("O19", "DUMP/OUTPUT", two("DUMP/OUTPUT={p}Y.DMP T.TXT")),
 ("O20", "TYPE/OUTPUT", two("TYPE/OUTPUT={p}Y.TXT T.TXT")),
]

K = [
 ("K01", "LINK of files that aren't objects", [
   "LINK/NOEXECUTABLE T.TXT", "LINK/NOEXECUTABLE T.OBJ", "LINK/NOEXECUTABLE EMPTY.OBJ",
   "LINK/NOEXECUTABLE SUB.DIR", "LINK/NOEXECUTABLE X.EXE"]),
 ("K02", "LINK's libraries and options", [
   "LINK/NOEXECUTABLE X.OLB/LIBRARY", "LINK/NOEXECUTABLE X.OLB/INCLUDE=NOSUCH",
   "LINK/NOEXECUTABLE X,T.OLB/LIBRARY", "LINK/NOEXECUTABLE X,EMPTY.OLB/LIBRARY",
   "LINK/EXECUTABLE=Y.EXE C.OPT/OPTIONS", "LINK/EXECUTABLE=Y.EXE X,BAD.OPT/OPTIONS",
   "LINK/EXECUTABLE=Y.EXE/SHAREABLE=Z.EXE X"]),
 ("K03", "LIBRARY of files that aren't libraries, and missing modules", [
   "LIBRARY/LIST T.OLB", "LIBRARY/LIST EMPTY.OLB", "LIBRARY/LIST SUB.DIR",
   "LIBRARY/LIST/ONLY=NOSUCH X.OLB", "LIBRARY/EXTRACT=NOSUCH/OUTPUT=Y.OBJ X.OLB",
   "LIBRARY/DELETE=NOSUCH X.OLB", "LIBRARY/INSERT X.OLB T.OBJ",
   "LIBRARY/INSERT X.OLB EMPTY.OBJ"]),
 ("K04", "ANALYZE of files of the wrong kind", [
   "ANALYZE/OBJECT T.TXT", "ANALYZE/OBJECT EMPTY.OBJ", "ANALYZE/IMAGE T.EXE",
   "ANALYZE/IMAGE EMPTY.EXE", "ANALYZE/IMAGE X.OBJ"]),
 ("K05", "RUN of files that aren't images", [
   "RUN T.EXE", "RUN EMPTY.EXE", "RUN X.OBJ", "RUN SUB.DIR"]),
 ("K06", "MACRO of text that isn't MACRO, and of an empty file", [
   "MACRO/NOOBJECT T.TXT", "MACRO/NOOBJECT EMPTY.DAT"]),
 ("K07", "SET COMMAND of text that isn't a CLD", [
   "SET COMMAND/OBJECT=Y.OBJ T.TXT"]),
 ("K08", "MOUNT, DISMOUNT, and INITIALIZE of devices that don't exist", [
   "MOUNT NOSUCHDEV: X", "MOUNT DUA999: X", "DISMOUNT NOSUCHDEV:", "DISMOUNT DUA999:",
   "INITIALIZE NOSUCHDEV: X"]),
]

D = [
 ("D01", "an undefined symbol", ["W NOSUCHSYM", "X = NOSUCHSYM + 1"]),
 ("D02", "too many parameters", ["COPY T.TXT Y.TXT Z.TXT"]),
 ("D03", "a qualifier's missing value", ["DIRECTORY/OUTPUT="]),
 ("D04", "conflicting qualifiers", ["DIRECTORY/BRIEF/FULL"]),
 ("D05", "an unknown qualifier", ["DIRECTORY/NOSUCHQUAL"]),
 ("D06", "an unknown keyword", ["SET NOSUCHOPTION", "SHOW NOSUCHTHING",
   "DIRECTORY/SIZE=NOSUCHKEY", "ON NOSUCH THEN EXIT"]),
 ("D07", "an unknown verb", ["NOSUCHVERB"]),
 ("D08", "an unterminated string", ['W "ABC', 'COPY "T.TXT Y.TXT']),  # VMS prompts _To: (round 1)
 ("D09", "expressions", ["X =", "X = 1/0", "X = 1 +", "X = (1 + 2",
   "X = 1 .FOO. 2", "W 99999999999", "X = %XZZ"]),
 ("D10", "lexical functions", ["W F$NOSUCH()", "W F$LENGTH()", "W F$EXTRACT(1)",
   'W F$EXTRACT(1,2)', 'W F$INTEGER("ABC")']),
 ("D30", "GOTO a label that isn't there", ["@X1"]),
 ("D31", "CALL a subroutine that isn't there", ["@X2"]),
 ("D32", "RETURN without GOSUB", ["@X3"]),
 ("D33", "GOSUB nested too deeply", ["@X4"]),
 ("D34", "ENDIF without IF", ["@X5"]),
 ("D35", "IF without THEN", ["@X6"]),
]

out = []
w = out.append
w("""# msg157.script - Phase 157's probe cases, typed by tt143's ttprobe.py
# (testdata/msg157/README.md). Generated by cases.py; edit that, not
# this. The README says what each group asks.
#
# Before Ctrl/\\ starts it: logged in as SYSTEM at the console, MSG157.COM
# run, at the "$ " prompt in DUA1:[MSG157], SYS$BATCH started.
#
# Each command is followed by STS, MSG157.COM's symbol that shows $STATUS
# and its message. Every command waits for the "$ " prompt. B01 TYPEs
# the batch job's log, which holds "$ " lines, followed by
# W "END"+"MARK": it waits for ENDMARK, which only that WRITE's output
# holds. H01, HELP/MESSAGE's lists, is msg157h.script.
""")

# PROMPTS are commands VMS answers with a prompt for a missing part
# (round 1): the script waits for the "$ " prompt, and types Ctrl/Z to
# end the command if it hasn't come in 15 seconds.
PROMPTS = {'COPY "T.TXT Y.TXT'}

def case(cid, title, cmds, wait=60):
    w(f"CASE {cid} {title}")
    for c in cmds:
        q = c.replace("\\", "\\\\").replace('"', '\\"')
        w(f'SEND "{q}\\r"')
        if c in PROMPTS:
            w('WAITOR "$ " 15 "\\x1a"')
        else:
            w(f'WAIT "$ " {wait}')
        w('SEND "STS\\r"')
        w('WAIT "$ "')
    w("")

w("CASE S00 the starting point")
w('SEND "\\r"'); w('WAIT "$ "')
w('SEND "SHOW DEFAULT\\r"'); w('WAIT "$ "')
w('SEND "SHOW DEVICE D\\r"'); w('WAIT "$ "')
w("")
w("# --- F: a missing file, then in a missing directory, then on a device")
w("# that doesn't exist ---")
w("")
for c in F: case(*c)
w("# --- W: wildcards that match nothing ---")
w("")
for c in WILD: case(*c)
w("# --- O: an output in a missing directory, then on a device that")
w("# doesn't exist ---")
w("")
for c in O: case(*c)
w("# --- K: files of the wrong kind, modules not there, devices ---")
w("")
for c in K: case(*c, wait=120)
w("# --- D: DCL's own messages ---")
w("")
for c in D: case(*c)
w("""# --- B: missing parameters, in a batch job ---

CASE B01 commands missing a required parameter, in a batch job
# The log is named with its directory: a bare name is in SYS$LOGIN
# (round 1). The job ends in a few seconds, before SYNCHRONIZE could
# find it in round 1: the script sleeps instead.
SEND "SUBMIT/NOPRINTER/LOG_FILE='F$ENVIRONMENT(\\"DEFAULT\\")'MSG157B.LOG MSG157B\\r"
WAIT "$ "
SLEEP 30
SEND "TYPE MSG157B.LOG\\r"
SEND "W \\"END\\"+\\"MARK\\"\\r"
WAIT "ENDMARK" 60
WAIT "$ "

CASE Z99 the end
SEND "SET BROADCAST=ALL\\r"
WAIT "$ "
SEND "SHOW DEFAULT\\r"
WAIT "$ "
""")
here = os.path.dirname(os.path.abspath(__file__))
open(os.path.join(here, "msg157.script"), "w").write("\n".join(out))

# H01, HELP/MESSAGE's lists, is a script of its own: round 1 made them,
# and a later round needn't again. Like B01, it ends with ENDMARK.
open(os.path.join(here, "msg157h.script"), "w").write("""# msg157h.script - Phase 157's case H01, typed by tt143's ttprobe.py
# (testdata/msg157/README.md). Generated by cases.py.
#
# Before Ctrl/\\ starts it: MSG157.COM run, at the "$ " prompt in
# DUA1:[MSG157].

CASE H01 HELP/MESSAGE/BRIEF of each facility, into [.HELP]
SEND "@MSG157H\\r"
SEND "W \\"END\\"+\\"MARK\\"\\r"
WAIT "ENDMARK" 900
WAIT "$ "
""")
n = sum(len(c[2]) for g in (F, WILD, O, K, D) for c in g)
print("commands:", n)
