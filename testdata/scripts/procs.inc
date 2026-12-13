! procs.inc: a procedure procedures.script includes. It includes
! dcl.inc in turn, which isn't beside it: that comes from govax's
! built-in library.
INCLUDE "dcl.inc"

! SHOW_VALUE writes a DCL symbol's value after a label.
PROCEDURE SHOW_VALUE name LABEL="value"
    DCL "WRITE SYS$OUTPUT ""<$LABEL>: "", <$name>"
END PROCEDURE
