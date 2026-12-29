$ ! TTY211.COM - sets up Phase 211's terminal probe (README.md) in its
$ ! directory on the exchange volume, the default directory when "govax
$ ! probe" runs tty211.script: T211 assembled and linked twice (T211D
$ ! with the debugger), and the system's logical name T211$DIR for the
$ ! directory, by which the probe's accounts find it (T211S.COM).
$ ! tty211.script's first case runs it: @TTY211
$ SET NOON
$ HERE = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE") + -
	F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DIRECTORY")
$ ST == "SHOW SYMBOL $STATUS"
$ MACRO/NOLIST/OBJECT='HERE'T211.OBJ 'HERE'T211.MAR
$ LINK/NOMAP/EXECUTABLE='HERE'T211.EXE 'HERE'T211.OBJ
$ MACRO/NOLIST/DEBUG/OBJECT='HERE'T211D.OBJ 'HERE'T211.MAR
$ LINK/NOMAP/DEBUG/EXECUTABLE='HERE'T211D.EXE 'HERE'T211D.OBJ
$ DEFINE/SYSTEM T211$DIR 'HERE'
$ SET PROTECTION=(WORLD:RE) 'HERE'*.*;*
$ DIRECTORY/SIZE 'HERE'*.EXE
$ EXIT
