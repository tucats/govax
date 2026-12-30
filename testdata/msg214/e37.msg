	.TITLE	E37 probe source
! E37.MSG - Phase 214's probe (README.md): definitions and a facility after .END.
	.FACILITY	MSGE,1010 /PREFIX=E_
	.SEVERITY	ERROR
GOOD	<a good message after the question>
	.END
AFTER	<a message after .END>
	.FACILITY	MSGH,1011 /PREFIX=H_
	.SEVERITY	ERROR
LATER	<a facility after .END>
	.END
