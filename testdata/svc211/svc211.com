$ ! SVC211.COM - sets up Phase 211's services probe (README.md) in its
$ ! directory on the exchange volume, the default directory when "govax
$ ! probe" runs svc211.script: the terminal, the symbol ST, SV211
$ ! assembled and linked, the foreign command SV for it, and SV211.DAT,
$ ! a text file of two lines. svc211.script's first case runs it:
$ ! @SVC211
$ SET NOON
$ HERE = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE") + -
	F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DIRECTORY")
$ SET TERMINAL/WIDTH=132/PAGE=0
$ ST == "WRITE SYS$OUTPUT ""STATUS "",$STATUS,"" "",F$MESSAGE($STATUS)"
$ MACRO/NOLIST/OBJECT='HERE'SV211.OBJ 'HERE'SV211.MAR
$ LINK/MAP='HERE'SV211.MAP/FULL/EXECUTABLE='HERE'SV211.EXE 'HERE'SV211.OBJ
$ SV :== $'HERE'SV211
$ OPEN/WRITE SVDAT 'HERE'SV211.DAT
$ WRITE SVDAT "LINE ONE"
$ WRITE SVDAT "LINE TWO"
$ CLOSE SVDAT
$ DIRECTORY/SIZE 'HERE'
$ EXIT
