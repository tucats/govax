$ ! EXIT175.COM - sets up Phase 175's exit probe (testdata/exit175/README.md):
$ ! the terminal, the symbols MK and ST, the directory [EXIT175] on the
$ ! exchange volume, the logical name EXIT175_DIR for it, EX175 assembled
$ ! and linked there, and the foreign command EX for it. Run it from where
$ ! it is, with the volume mounted: @DUA1:[000000]EXIT175
$ SET NOON
$ HERE = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE") + -
	F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DIRECTORY")
$ DEV = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE")
$ SET TERMINAL/WIDTH=132/PAGE=0
$ SET PROMPT="$ "
$ MK == "WRITE SYS$OUTPUT ""END""+""MARK"""
$ ST == "WRITE SYS$OUTPUT ""STATUS "",$STATUS,"" "",F$MESSAGE($STATUS)"
$ CREATE/DIRECTORY 'DEV'[EXIT175]
$ DEFINE EXIT175_DIR 'DEV'[EXIT175]
$ SET DEFAULT EXIT175_DIR
$ DELETE/NOLOG *.EXE;*, *.OBJ;*, *.MAP;*
$ MACRO/NOLIST/OBJECT=EX175.OBJ 'HERE'EX175.MAR
$ LINK/MAP=EX175.MAP/FULL EX175
$ EX :== $EXIT175_DIR:EX175
$ DIRECTORY/SIZE
$ EXIT
