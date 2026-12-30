	.TITLE	PLIGMSG The messages of PLIGRTL, the PL/I run-time library
	.IDENT	'V1.0'
!
! PLIGMSG.MSG - the messages of the PLI facility: the conditions that
! the PL/I run-time library signals, and the text of each. The Message
! utility compiles this file:
!
!	$ MESSAGE PLIGMSG
!
! BUILDPLIGRTL.COM links the object module into PLIGRTL.EXE, so that a
! program that uses the library has the messages with it. They are also
! among the system's messages, as VMS's PLI messages are: F$MESSAGE
! finds the text of a PLI status when no program is running. govax
! reads them for that from the PLIGRTL.EXE that is built into it, so
! this file is the one definition of each.
!
! The facility is PLI, number 30, one of DIGITAL's. The qualifier
! /SYSTEM says so: without it the Message utility sets the customer bit
! in every condition value. Each message defines a global symbol, PLI$_
! and the message's name, whose value is the condition value:
! PLI$_ENDFILE is ^X001E8014.
!
! The numbers, names, severities, and argument counts are those of
! VAX-11 PL/I's messages on VMS 7.1, so that a program's ON-units and
! condition values mean what they mean there. The numbers begin at 0.
! The texts are govax's own.
!
! Add a new message at the end, so that the numbers of the others stay
! as they are.
!
	.FACILITY	PLI,30 /SYSTEM /PREFIX=PLI$_
	.BASE	0
	.SEVERITY	WARNING
VAXCOND		<PL/I VAXCONDITION condition, value !XL>/FAO_COUNT=1
ENDPAGE		<PL/I ENDPAGE condition, file !AD>/FAO_COUNT=1
	.SEVERITY	FATAL
ENDFILE		<PL/I ENDFILE condition, file !AD>/FAO_COUNT=1
UNDFILE		<PL/I UNDEFINEDFILE condition, file !AD>/FAO_COUNT=1
KEY		<PL/I KEY condition, file !AD>/FAO_COUNT=1
ERROR		<PL/I ERROR condition>
ANYCOND		<PL/I ANYCONDITION condition>
ZERODIV		<PL/I ZERODIVIDE condition>
FIXOVF		<PL/I FIXEDOVERFLOW condition>
	.SEVERITY	SUCCESS
FINISH		<PL/I FINISH condition>
	.SEVERITY	INFORMATIONAL
PARM		<a run-time routine was given an invalid argument>
CONATTR		<the file's attributes conflict>
FILEIDENT	<run-time library error: a file's identification is invalid>
LINESIZE	<the LINESIZE is invalid>
PAGESIZE	<the PAGESIZE is invalid>
NOVIRMEM	<no virtual memory is left>
TITLE		<the TITLE is invalid>
RMSF		<RMS failed on the file>
RMSR		<RMS failed on a record>
READOP		<run-time library error in a READ>
NOTKEYD		<the file isn't KEYED>
VIRMEMDEAL	<run-time library error giving back virtual memory>
NOKEY		<the statement needs a KEY or KEYFROM option>
NOTREC		<the file isn't a RECORD file>
NOTSQL		<the file isn't SEQUENTIAL>
OPEN		<the file can't be opened>
BADATTR		<the file's attributes are invalid>
NOCURREC	<there is no current record>
NOFROM		<there is no FROM option, or no buffer for it>
INVDATYP	<the data type is invalid for the operation>
INVDFNAM	<the DEFAULT_FILE_NAME is invalid>
CONAPPSUP	<APPEND and SUPERSEDE conflict>
BADRTL		<the run-time library is the wrong version>
CONPRTFRM	<PRINTER_FORMAT conflicts with the file's other options>
INVFORGKEY	<a file of this organization can't be accessed by key>
READOUT		<a READ from an OUTPUT file>
RECORD		<the record's length isn't the target's>
NOTUPDATE	<the file isn't an UPDATE file>
WRITEIN		<a WRITE to an INPUT file>
STROVFL		<a stream item is too long>
RECURSIO	<I/O on a file whose I/O statement hasn't finished>
NOTOUT		<a PUT to a file that isn't OUTPUT>
NOTSTREAM	<the file isn't a STREAM file>
CNVERR		<conversion error>
PROMPTOBIG	<the prompt is too long>
NOTINPUT	<a GET from a file that isn't INPUT>
INVFORMAT	<run-time library error: a format is invalid>
FORMATOVFL	<a value doesn't fit its format item's field>
INVFMTPARM	<a format item's parameter is invalid>
INVNUMOPT	<a numeric option is invalid>
NOTINDEXED	<the operation needs an INDEXED file>
RECIDKEY	<RECORD_ID_FROM can't be used with KEY or KEYFROM>
IOERROR		<I/O error on file !AD>/FAO_COUNT=1
NOTPRINT	<the file isn't a PRINT file>
INVINDNUM	<the INDEX_NUMBER is invalid>
RECID		<the file isn't open for RECORD_ID_ACCESS>
FXCSIZ		<the fixed-control area's size is invalid>
INV_KEY		<the key is invalid>
FILENAME	<file name !AD>/FAO_COUNT=1
CVTPICERR	<a value can't be edited by its picture>
CONBLOKIO	<BLOCK_IO conflicts with the file's other options>
INVRTVPTR	<the RETRIEVAL_POINTERS count is invalid>
NOSHARE		<NO_SHARE can't be used with SHARED_READ or SHARED_WRITE>
INVPROT		<the protection is invalid>
INVMLTBLK	<the MULTIBLOCK_COUNT is invalid>
INVMLTBUF	<the MULTIBUFFER_COUNT is invalid>
CONFIXLEN	<FIXED_LENGTH_RECORDS conflicts with the file's other options>
INVBLKSIZ	<the BLOCK_SIZE is invalid>
INVBKTSIZ	<the BUCKET_SIZE is invalid>
INVEXTSIZ	<the EXTENSION_SIZE is invalid>
INVFXCSIZ	<the FIXED_CONTROL_SIZE is invalid>
CONENVOPT	<ENVIRONMENT options conflict>
CONPRINTCR	<CARRIAGE_RETURN_FORMAT can't be used with PRINT>
INVOWNGRP	<the OWNER_GROUP is invalid>
INVOWNMEM	<the OWNER_MEMBER is invalid>
ENVPARM		<run-time library error: an ENVIRONMENT parameter is invalid>
ENDSTRING	<a GET STRING or PUT STRING reached the string's end>
INVSTRFMT	<a string's format is invalid>
CREINDEX	<an INDEXED file can't be created by OPEN>
	.SEVERITY	FATAL
INCRETURN	<a function ended without returning a value>
	.SEVERITY	INFORMATIONAL
INVSKIP		<the SKIP count is invalid>
SUBRANGE	<a subscript is out of range>
SUBRANGE1	<the first subscript is out of range>
SUBRANGE2	<the second subscript is out of range>
SUBRANGE3	<the third subscript is out of range>
SUBRANGE4	<the fourth subscript is out of range>
SUBRANGE5	<the fifth subscript is out of range>
SUBRANGE6	<the sixth subscript is out of range>
SUBRANGE7	<the seventh subscript is out of range>
SUBRANGE8	<the eighth subscript is out of range>
SUBSTR2		<SUBSTR's second argument is out of range>
SUBSTR3		<SUBSTR's third argument is out of range>
	.SEVERITY	FATAL
LABELRANGE	<a label array's subscript names no label>
	.SEVERITY	INFORMATIONAL
INVMAXREC	<the MAXIMUM_RECORD_SIZE is invalid>
	.SEVERITY	FATAL
AUTOINIT	<an AUTOMATIC variable's initialization failed>
	.SEVERITY	INFORMATIONAL
LINOVRFLO	<the line number is too large>
PAGOVRFLO	<the page number is too large>
	.SEVERITY	FATAL
NOSELECT	<no WHEN clause of a SELECT was true, and it has no OTHERWISE>
AREA		<PL/I AREA condition>
	.SEVERITY	INFORMATIONAL
CONDITION	<PL/I CONDITION condition !AD>/FAO_COUNT=1
	.SEVERITY	FATAL
CONVERSION	<PL/I CONVERSION condition>
NAME		<PL/I NAME condition>
RECORDCND	<PL/I RECORD condition>
SIZE		<PL/I SIZE condition>
STORAGE		<PL/I STORAGE condition>
STRRANGE	<PL/I STRINGRANGE condition>
STRSIZE		<PL/I STRINGSIZE condition>
SUBRG		<PL/I SUBSCRIPTRANGE condition>
TRANSMIT	<PL/I TRANSMIT condition>
INVTIME		<the time is invalid>
NOTRELSQL	<the file isn't RELATIVE or SEQUENTIAL>
INVRADIX	<the radix is invalid>
INVSTRING	<the string is invalid>
	.SEVERITY	INFORMATIONAL
AREA_ACTIVE	<the area is in use>
AREA_ASSIGN	<the area is too small for the assignment>
AREA_FORMAT	<the area's format is invalid>
AREA_FREE	<the storage wasn't allocated in the area>
AREA_FULL	<the area has no room for !UL bytes>/FAO_COUNT=1
AREA_SIZE	<the area's size is invalid>
BIFSTAPOS	<a built-in function's starting position is out of range>
	.SEVERITY	FATAL
NOTIMPL		<not implemented>
INTERNAL	<run-time library error>
	.SEVERITY	INFORMATIONAL
CONVFILE	<conversion error on file !AD>/FAO_COUNT=1
ONSOURCE	<the source string was !AD>/FAO_COUNT=1
ONCNVPOS	<the error is at character !UL>/FAO_COUNT=1
ONSNOTMOD	<ONSOURCE can't be changed here>
	.SEVERITY	FATAL
BASECTLINIT	<a BASED or CONTROLLED variable's initialization failed>
	.SEVERITY	INFORMATIONAL
AREA_INACTIVE	<the area isn't in use>
RECLOCOPT	<the record locking option !AD is invalid>/FAO_COUNT=1
	.END
