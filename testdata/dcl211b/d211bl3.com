$ ! D211BL3.COM - Phase 211's DCL probe, round 2 (README.md): a
$ ! SUBROUTINE with no ENDSUBROUTINE, reached line by line. The script
$ ! runs it after a command that succeeded and after one that failed.
$ SET NOON
$ WRITE SYS$OUTPUT "BL3 before"
$SUB1: SUBROUTINE
$ WRITE SYS$OUTPUT "BL3 in SUB1"
