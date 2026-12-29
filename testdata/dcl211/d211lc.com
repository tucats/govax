$ ! D211LC.COM - Phase 211's DCL probe (README.md): a SUBROUTINE
$ ! with no ENDSUBROUTINE, reached line by line.
$ SET NOON
$ WRITE SYS$OUTPUT "LC before"
$SUB1: SUBROUTINE
$ WRITE SYS$OUTPUT "LC in SUB1"
