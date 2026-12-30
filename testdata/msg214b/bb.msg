	.TITLE	MSGB Phase 214 probe: the same values, other texts
	.IDENT	'V1.0'
!
! BB.MSG - Phase 214's probe of the message services (README.md): the
! facility of BA.MSG again, with other texts for its messages 1 and 2
! and a message 9 that BA.MSG lacks (NINE, 0BE9804A). Where two places
! hold one value, the text shows which place answered.
!
	.FACILITY	MSGA,1001 /PREFIX=MSGB_
	.SEVERITY	ERROR
ONE	<the first message, as BB has it>
TWO	<the second message, as BB has it, with !AS and !UL>/FAO_COUNT=2
	.BASE	9
NINE	<the ninth message, which only BB has>
	.END
