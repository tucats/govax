$ ! RTL175.COM - sets up Phase 175's probe (testdata/rtl175/README.md):
$ ! the terminal, the privileges, the symbols MK and ST, the directory
$ ! [RTL175] on the exchange volume, the logical name RTL175_DIR for it,
$ ! TB175 assembled and linked there twice (TB175.EXE with traceback and a
$ ! full map, TB175D.EXE with the debugger), and the foreign commands TB
$ ! and TBD for them. Run it from where it is, with the volume mounted:
$ ! @DUA1:[000000]RTL175
$ SET NOON
$ HERE = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE") + -
	F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DIRECTORY")
$ DEV = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE")
$ SET TERMINAL/WIDTH=132/PAGE=0
$ SET PROMPT="$ "
$ SET PROCESS/PRIVILEGE=(CMKRNL,SYSPRV)
$ MK == "WRITE SYS$OUTPUT ""END""+""MARK"""
$ ST == "WRITE SYS$OUTPUT ""STATUS "",$STATUS"
$ CREATE/DIRECTORY 'DEV'[RTL175]
$ DEFINE RTL175_DIR 'DEV'[RTL175]
$ SET DEFAULT RTL175_DIR
$ DELETE/NOLOG *.EXE;*, *.OBJ;*, *.MAP;*, *.ANL;*
$ MACRO/NOLIST/OBJECT=TB175.OBJ 'HERE'TB175.MAR
$ LINK/MAP=TB175.MAP/FULL TB175
$ MACRO/NOLIST/DEBUG/OBJECT=TB175D.OBJ 'HERE'TB175.MAR
$ LINK/DEBUG/NOMAP/EXECUTABLE=TB175D.EXE TB175D
$ TB :== $RTL175_DIR:TB175
$ TBD :== $RTL175_DIR:TB175D
$ DIRECTORY/SIZE
$ EXIT
