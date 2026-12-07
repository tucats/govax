$! APPEND.COM: each user's part in the milestone's shared file. It opens
$! DUA1:[SHARED]LOG.DAT for appending, shared with the other writers,
$! says so with a flag file, waits until all four users have the file
$! open, and then appends 20 records, each naming the user and a count.
$ ME = F$EDIT(F$GETJPI("","USERNAME"),"TRIM")
$ OPEN/APPEND/SHARE=WRITE LOG DUA1:[SHARED]LOG.DAT
$ OPEN/WRITE FLAG DUA1:[SHARED]'ME'.OPEN
$ CLOSE FLAG
$WAIT_ALL:
$ N = 0
$ IF F$SEARCH("DUA1:[SHARED]ALICE.OPEN") .NES. "" THEN N = N + 1
$ IF F$SEARCH("DUA1:[SHARED]BOB.OPEN") .NES. "" THEN N = N + 1
$ IF F$SEARCH("DUA1:[SHARED]CAROL.OPEN") .NES. "" THEN N = N + 1
$ IF F$SEARCH("DUA1:[SHARED]DAVE.OPEN") .NES. "" THEN N = N + 1
$ IF N .EQ. 4 THEN GOTO WRITE_ALL
$ WAIT 0:0:0.05
$ GOTO WAIT_ALL
$WRITE_ALL:
$ I = 1
$NEXT:
$ WRITE LOG ME, " ", F$FAO("!2ZL", I)
$ I = I + 1
$ IF I .LE. 20 THEN GOTO NEXT
$ CLOSE LOG
$ WRITE SYS$OUTPUT ME, " APPENDED 20"
