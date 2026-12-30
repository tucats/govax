	.TITLE	E36 probe source
! E36.MSG - Phase 214's probe (README.md): a facility number that is an expression.
	.FACILITY	MSGE,^X3F2 /PREFIX=E_
	.SEVERITY	ERROR
HEX	<facility ^X3F2, which is 1010>
	.FACILITY	MSGH,(1@10)-13 /PREFIX=H_
	.SEVERITY	ERROR
EXPR	<facility (1@10)-13, which is 1011>
	.END
