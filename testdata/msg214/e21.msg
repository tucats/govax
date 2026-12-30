	.TITLE	E21 probe source
! E21.MSG - Phase 214's probe (README.md): a symbol that is not defined, in an expression.
	.FACILITY	MSGE,1010 /PREFIX=E_
	.SEVERITY	ERROR
GOOD	<a good message after the question>
	.LITERAL	LIT_BAD=NOT_DEFINED+1
	.LITERAL	LIT_GOOD=5
	.END
