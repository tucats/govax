LEDGER: defining commands with SET COMMAND and the CLI$ routines
================================================================

This directory, SYS$SYSROOT:[SYSHLP.EXAMPLES.CLI], holds a complete
example of a program that uses DCL's command parser, written in PL/I:

  LEDGER.PLI     The program.
  LEDGER.CLD     The LEDGER command, for your process's command table.
  LEDGERCMD.CLD  LEDGER's own commands (DEPOSIT, WITHDRAW, BALANCE,
                 HISTORY, EXIT), for a command table linked with it.
  README.TXT     This file.

LEDGER keeps an account's deposits and withdrawals while it runs. It shows
the two ways a program uses DCL's parser:

  1. A command of your own. SET COMMAND LEDGER adds the verb LEDGER to
     your process's command table. DCL then parses a LEDGER command as it
     parses its own commands, prompting for a missing parameter and
     refusing a bad qualifier, and runs LEDGER.EXE, which asks about the
     command with CLI$PRESENT and CLI$GET_VALUE.

  2. A program's own commands. SET COMMAND/OBJECT makes LEDGERCMD.CLD into
     an object module, a command table that is linked with the program.
     LEDGER reads each line typed at its LEDGER> prompt with CLI$DCL_PARSE,
     which parses it by that table, and runs it with CLI$DISPATCH, which
     calls the routine the command's ROUTINE clause names.

HELP SET COMMAND describes SET COMMAND, and the PL/I and FORTRAN manuals
(PLI-MANUAL.md and FORTRAN-MANUAL.md) the CLI$ routines.


Building LEDGER
---------------

Copy the files to a directory of your own, and build the program there:

  $ CREATE/DIRECTORY [.LEDGER]
  $ SET DEFAULT [.LEDGER]
  $ COPY SYS$SYSROOT:[SYSHLP.EXAMPLES.CLI]*.* []
  $ SET COMMAND/OBJECT LEDGERCMD
  $ PLI LEDGER
  $ LINK LEDGER,LEDGERCMD

SET COMMAND/OBJECT LEDGERCMD writes LEDGERCMD.OBJ. Its MODULE statement
names the module and the global symbol, LEDGER_COMMANDS, that LEDGER.PLI
declares GLOBALREF and passes to CLI$DCL_PARSE. Each verb's ROUTINE clause
names one of LEDGER.PLI's procedures, which LINK finds there.

Then add the LEDGER command to your process. LEDGER.CLD's IMAGE clause
names the image as LEDGER_DIR:LEDGER, so first make LEDGER_DIR the
directory the image is in:

  $ DEFINE LEDGER_DIR 'F$ENVIRONMENT("DEFAULT")'
  $ SET COMMAND LEDGER

The command lasts as long as your process. A subprocess starts with the
system's commands, so give the SET COMMAND there too to use LEDGER in one.
SET COMMAND/DELETE=LEDGER takes it away again.


The LEDGER command
------------------

  LEDGER owner [/BALANCE=n] [/CURRENCY=keyword]

    owner       The account's owner. DCL asks for it ("_Owner: ") if the
                command doesn't give it.
    /BALANCE    The account's opening balance, a number (decimal, or %X
                for hexadecimal and %O for octal); 0 without it.
    /CURRENCY   DOLLARS (the default), EUROS, or POUNDS.

DCL refuses a command LEDGER.CLD doesn't allow, before LEDGER runs:

  $ LEDGER SMITH/BALANCE=LOTS
  %DCL-W-NUMBER, invalid numeric value - supply an integer
   \LOTS\
  $ LEDGER SMITH/CURRENCY=YEN
  %DCL-W-IVKEYW, unrecognized keyword - check validity and spelling
   \YEN\


LEDGER's commands
-----------------

At its LEDGER> prompt, LEDGER takes these commands, which LEDGERCMD.CLD
defines. A verb may be abbreviated, as DCL's may.

  DEPOSIT amount[,...] [/MEMO=text]
                Adds each amount to the balance. LEDGER asks for the
                amount ("_Amount: ") if the command doesn't give it.
  WITHDRAW amount [/MEMO=text]
                Takes the amount from the balance, if the balance has it.
  BALANCE       Shows the balance.
  HISTORY [/LAST=n] [/DEPOSITS | /WITHDRAWALS]
                Shows what was deposited and withdrawn, numbered: the last
                n entries, or the deposits or the withdrawals alone, not
                both (LEDGERCMD.CLD's DISALLOW).
  EXIT          Ends LEDGER, as Ctrl/Z does.

A command CLI$DCL_PARSE refuses is shown with DCL's message, and LEDGER
reads the next.


An example session
------------------

  $ LEDGER SMITH/BALANCE=100/CURRENCY=EUROS
  Ledger of SMITH: 100 EUROS
  Commands: DEPOSIT, WITHDRAW, BALANCE, HISTORY, EXIT
  LEDGER> DEPOSIT 50,25/MEMO="Paycheck"
  Deposited 50 EUROS
  Deposited 25 EUROS
  LEDGER> WITHDRAW 30
  Withdrew 30 EUROS
  LEDGER> WITHDRAW 1000
  Not withdrawn: the balance is 145 EUROS
  LEDGER> DEPOSIT
  _Amount: 40
  Deposited 40 EUROS
  LEDGER> HISTORY/LAST=3
     2  DEPOSIT       25  Paycheck
     3  WITHDRAW      30
     4  DEPOSIT       40
  LEDGER> HISTORY/DEPOSITS/WITHDRAWALS
  %CLI-W-CONFLICT, illegal combination of command elements - check documentation
   \DEPOSITS\
  LEDGER> SPEND 5
  %CLI-W-IVVERB, unrecognized command verb - check validity and spelling
   \SPEND\
  LEDGER> BAL
  SMITH has 185 EUROS
  LEDGER> EXIT
  $


How LEDGER.PLI does it
----------------------

LEDGER.PLI's comments say what each part does. In brief:

  - %INCLUDE CLI$PRESENT; and the like declare the CLI$ routines, and
    %INCLUDE $CLIMSGDEF; the statuses they return (CLI$_PRESENT,
    CLI$_ABSENT, CLI$_COMMA, ...).
  - CLI$PRESENT('BALANCE') says whether /BALANCE was given;
    CLI$GET_VALUE('OWNER', TEXT, LEN) gives P1's value, by its LABEL,
    OWNER. A value is text: BINARY(text, 31) makes a number of it.
  - A list (DEPOSIT 50,25) is read by calling CLI$GET_VALUE until it
    returns CLI$_ABSENT: CLI$_COMMA while more follow, SS$_NORMAL for the
    last.
  - CLI$DCL_PARSE(, LEDGER_COMMANDS, LIB$GET_INPUT, LIB$GET_INPUT,
    'LEDGER> ') reads a line with LIB$GET_INPUT and parses it; then
    CLI$DISPATCH() calls the routine. It returns RMS$_EOF at Ctrl/Z.
  - The routines are external procedures, so that LINK and CLI$DISPATCH
    find them by name. They share their data through EXTERNAL variables.
  - An ON ANYCONDITION unit shows the warning CLI$DCL_PARSE signals for a
    refused command with SYS$PUTMSG, and lets the program go on.
