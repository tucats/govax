$ ! BCK196.COM - sets up Phase 196's probe (README.md) in its directory
$ ! on the exchange volume, the default directory when "govax probe"
$ ! runs bck196.script: the terminal, the symbols, FAT196 assembled and
$ ! linked, the tree U196 makes, and VMS's own save sets of it.
$ !
$ !   ST       shows $STATUS
$ !   U        @U196, the housekeeping (U196.COM)
$ !   FAT196   the record attribute setter (FAT196.MAR)
$ !   S.BCK    the tree saved, blocks of 32256 bytes (VMS's default for
$ !            a disk save set, given here all the same)
$ !   S8.BCK   the same, blocks of 8192 bytes
$ !
$ ! bck196.script's first case runs it: @BCK196
$ SET NOON
$ HERE = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE") + -
	F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DIRECTORY")
$ SET TERMINAL/WIDTH=132/PAGE=0
$ ST == "WRITE SYS$OUTPUT ""STATUS "",$STATUS"
$ U :== @'HERE'U196
$ MACRO/NOLIST/OBJECT='HERE'FAT196.OBJ 'HERE'FAT196.MAR
$ LINK/NOMAP/EXECUTABLE='HERE'FAT196.EXE 'HERE'FAT196.OBJ
$ FAT196 :== $'HERE'FAT196
$ U TREE
$ BACKUP [.T196...]*.*;* S.BCK/SAVE_SET/BLOCK_SIZE=32256
$ BACKUP [.T196...]*.*;* S8.BCK/SAVE_SET/BLOCK_SIZE=8192
$ DIRECTORY/SIZE [...]
$ EXIT
