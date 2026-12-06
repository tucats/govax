$ ! WRITER.COM - Phase 143's probe: a subprocess that writes to the
$ ! terminal while its parent's line is half typed (cases G01, G02).
$ WAIT 00:00:04
$ WRITE SYS$OUTPUT "FROM THE SUBPROCESS"
$ EXIT
