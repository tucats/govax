$ ! MSG157.COM - sets up Phase 157's probe (testdata/msg157/README.md):
$ ! the terminal, the symbols W and STS, and the directory [MSG157] on
$ ! this volume with the files the cases use. Run it from where it is:
$ ! @DUA1:[000000]MSG157
$ SET NOON
$ HERE = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE") + -
	F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DIRECTORY")
$ DEV = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE")
$ SET TERMINAL/DEVICE_TYPE=VT100/LINE_EDITING/OVERSTRIKE/WIDTH=132/PAGE=24 -
	/WRAP/ECHO/TYPE_AHEAD/LOWERCASE/TAB/TTSYNC/NOESCAPE/NOPASTHRU
$ SET CONTROL=Y
$ ! OPCOM's messages (DTSS's, in round 1) would land among the cases'
$ ! output. Case Z99 sets BROADCAST=ALL again.
$ SET BROADCAST=NOOPCOM
$ SET PROMPT="$ "
$ W :== WRITE SYS$OUTPUT
$ ! STS shows the last command's $STATUS and its message, as F$MESSAGE
$ ! gives it. WRITE evaluates its expressions before it runs, so $STATUS
$ ! is still the command's. $STATUS is a string ("%X10A3809C"): F$FAO's
$ ! !XL needs F$INTEGER of it (round 1 passed the string, and !XL showed
$ ! its address).
$ STS :== "WRITE SYS$OUTPUT F$FAO(""STATUS %X!XL "", F$INTEGER($STATUS)), F$MESSAGE($STATUS)"
$ IF F$SEARCH(DEV + "[000000]MSG157.DIR") .EQS. "" THEN -
	CREATE/DIRECTORY 'DEV'[MSG157]
$ SET DEFAULT 'DEV'[MSG157]
$ IF F$SEARCH("SUB.DIR") .EQS. "" THEN CREATE/DIRECTORY [.SUB]
$ ! What an earlier run left.
$ DELETE/NOLOG Y.*;*, Z.*;*, T*.*;*, EMPTY.*;*, X*.*;*, C.OPT;*, BAD.OPT;*, -
	MSG157B.*;*
$ ! The cases' files: text, an empty file, a MACRO source and its object,
$ ! image, and library, and text named as an object, a library, and an
$ ! image.
$ CREATE T.TXT
hello
world
$ COPY T.TXT T2.TXT
$ CREATE EMPTY.DAT
$ CREATE X.MAR
	.TITLE	X
	.ENTRY	X,^M<>
	MOVL	#1,R0
	RET
	.END	X
$ MACRO X
$ LINK X
$ LIBRARY/CREATE X.OLB X.OBJ
$ COPY T.TXT T.OBJ
$ COPY T.TXT T.OLB
$ COPY T.TXT T.EXE
$ COPY EMPTY.DAT EMPTY.OBJ
$ COPY EMPTY.DAT EMPTY.OLB
$ COPY EMPTY.DAT EMPTY.EXE
$ ! An options file with only a comment, and one with an option LINK
$ ! doesn't know.
$ CREATE C.OPT
! nothing to link
$ CREATE BAD.OPT
NOSUCHOPTION=1
$ ! Procedures for the flow-control cases (D30 to D35), each alone so its
$ ! failure can't disturb the rest. DECK lets their "$" lines be data.
$ CREATE X1.COM
$ DECK
$ GOTO NOSUCHLABEL
$ EXIT
$ EOD
$ CREATE X2.COM
$ DECK
$ CALL NOSUCH
$ EXIT
$ EOD
$ CREATE X3.COM
$ DECK
$ RETURN
$ EXIT
$ EOD
$ CREATE X4.COM
$ DECK
$ N = 0
$ DEEP:
$ N = N + 1
$ GOSUB DEEP
$ EXIT
$ EOD
$ CREATE X5.COM
$ DECK
$ ENDIF
$ EXIT
$ EOD
$ CREATE X6.COM
$ DECK
$ IF 1
$ EXIT
$ EOD
$ ! The batch job and the HELP/MESSAGE procedure.
$ COPY 'HERE'MSG157B.COM []MSG157B.COM
$ COPY 'HERE'MSG157H.COM []MSG157H.COM
$ SHOW QUEUE SYS$BATCH
$ DIRECTORY/SIZE/DATE
$ SHOW DEFAULT
$ EXIT
