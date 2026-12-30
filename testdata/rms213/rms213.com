$ ! RMS213.COM - sets up Phase 213's RMS probe (README.md) in its
$ ! directory on the exchange volume, the default directory when "govax
$ ! probe" runs rms213.script: the terminal, the symbol ST, RM213
$ ! assembled and linked, and the foreign command RM for it.
$ ! rms213.script's first case runs it: @RMS213
$ SET NOON
$ HERE = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE") + -
	F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DIRECTORY")
$ SET TERMINAL/WIDTH=132/PAGE=0
$ ST == "WRITE SYS$OUTPUT ""STATUS "",$STATUS,"" "",F$MESSAGE($STATUS)"
$ MACRO/NOLIST/OBJECT='HERE'RM213.OBJ 'HERE'RM213.MAR
$ LINK/MAP='HERE'RM213.MAP/FULL/EXECUTABLE='HERE'RM213.EXE 'HERE'RM213.OBJ
$ RM :== $'HERE'RM213
$ DIRECTORY/SIZE 'HERE'
$ EXIT
