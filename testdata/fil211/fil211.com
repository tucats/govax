$ ! FIL211.COM - sets up Phase 211's files probe (README.md) in its
$ ! directory on the exchange volume, the default directory when "govax
$ ! probe" runs fil211.script: the terminal, the symbol ST, and F211P,
$ ! which makes the print file, assembled, linked, and run.
$ ! fil211.script's first case runs it: @FIL211
$ SET NOON
$ SET TERMINAL/WIDTH=132/PAGE=0
$ ST == "SHOW SYMBOL $STATUS"
$ MACRO/NOLIST/OBJECT=F211P.OBJ F211P.MAR
$ LINK/NOMAP/EXECUTABLE=F211P.EXE F211P.OBJ
$ RUN F211P
$ DIRECTORY/SIZE=ALL F211P.*,F211S%.TXT
$ EXIT
