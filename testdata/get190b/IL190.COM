$ ! IL190.COM - sets up Phase 190's second probe (README.md) in its
$ ! directory on the exchange volume, the default directory when "govax
$ ! probe" runs get190b.script: IL190 assembled and linked, and the
$ ! foreign command IL for it. get190b.script's first case runs it:
$ ! @IL190
$ SET NOON
$ HERE = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE") + -
	F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DIRECTORY")
$ SET TERMINAL/WIDTH=132/PAGE=0
$ MACRO/NOLIST/OBJECT='HERE'IL190.OBJ 'HERE'IL190.MAR
$ LINK/NOMAP/EXECUTABLE='HERE'IL190.EXE 'HERE'IL190.OBJ
$ IL :== $'HERE'IL190
$ EXIT
