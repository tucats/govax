	.TITLE	E39 probe source
! E39.MSG - Phase 214's probe (README.md): a facility name used twice with two numbers, and a number twice.
	.FACILITY	MSGE,1010 /PREFIX=E_
	.SEVERITY	ERROR
FIRST	<facility MSGE, 1010>
	.FACILITY	MSGE,1011 /PREFIX=F_
	.SEVERITY	ERROR
SECOND	<facility MSGE again, 1011>
	.FACILITY	MSGH,1010 /PREFIX=H_
	.SEVERITY	ERROR
	.BASE	5
THIRD	<facility MSGH, 1010 again>
	.END
