$ ! MODE210.COM - sets up Phase 210's mode probe (README.md) in its
$ ! directory on the exchange volume, the default directory when "govax
$ ! probe" runs mode210.script: the terminal, the symbols ST and AST,
$ ! MD210 assembled and linked, and the foreign command MD for it. Where
$ ! the system has a symbol table to link with (VMS), MP210 is built
$ ! too, with the foreign command MP; elsewhere MD_SSTK is given the
$ ! address at which govax keeps the supervisor stack's high end.
$ ! mode210.script's first case runs it: @MODE210
$ SET NOON
$ HERE = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE") + -
	F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DIRECTORY")
$ SET TERMINAL/WIDTH=132/PAGE=0
$ ST == "WRITE SYS$OUTPUT ""STATUS "",$STATUS,"" "",F$MESSAGE($STATUS)"
$ AST == "WRITE SYS$OUTPUT ""ASTACT "",F$GETJPI("""",""ASTACT""),"" ASTEN "",F$GETJPI("""",""ASTEN""),"" ASTCNT "",F$GETJPI("""",""ASTCNT"")"
$ MACRO/NOLIST/OBJECT='HERE'MD210.OBJ 'HERE'MD210.MAR
$ LINK/MAP='HERE'MD210.MAP/FULL/EXECUTABLE='HERE'MD210.EXE 'HERE'MD210.OBJ
$ MD :== $'HERE'MD210
$ IF F$SEARCH("SYS$SYSTEM:SYS.STB") .NES. "" THEN GOTO SYSTEM_SYMBOLS
$ MD_SSTK == "7FFEDE00"
$ GOTO BUILT
$SYSTEM_SYMBOLS:
$ MACRO/NOLIST/OBJECT='HERE'MP210.OBJ 'HERE'MP210.MAR
$ LINK/NOMAP/EXECUTABLE='HERE'MP210.EXE 'HERE'MP210.OBJ,SYS$SYSTEM:SYS.STB/SELECTIVE_SEARCH
$ MP :== $'HERE'MP210
$BUILT:
$ DIRECTORY/SIZE 'HERE'
$ EXIT
