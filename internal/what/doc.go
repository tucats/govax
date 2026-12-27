// Package what holds WHAT.EXE, a VAX program that shows what each user on the
// system is running, and its sources.
//
// WHAT is a PL/I program, compiled by the PL/I compiler of govax. It asks the
// system about every process with the system service $GETJPIW. For each process
// that belongs to an interactive user or a batch job, it writes a line with
// the user, the terminal, the image, and the processor time. It is both a
// useful tool and an example of a system program in PL/I.
//
// A system manager must turn WHAT on. It needs the WORLD privilege, which lets
// a program see the processes of other users, and ordinary users do not have
// it. The manager therefore installs the image with that privilege (the
// INSTALL command), and adds the WHAT verb with SET COMMAND. The file WHAT.TXT
// has the steps.
//
// # Files
//
//	src/what.pli       the program, with comments for a reader new to PL/I
//	src/what.cld       the definition of the WHAT verb, for SET COMMAND
//	src/what.hlp       help text for the manager to add to HELPLIB
//	src/buildwhat.com  the DCL procedure that builds WHAT.EXE on govax
//	src/what.txt       instructions for turning WHAT on
//	what.exe           the image, generated and committed
//
// On the system volume the image is SYS$SYSTEM:WHAT.EXE, and the files from
// src are in SYS$EXAMPLES.
//
// # Running it on VMS
//
// The program uses only what VMS 7.1 has, and it must stay that way. A VAX
// cannot run what.exe itself, because the image is linked with the CLI$
// routines of govax, which only govax can execute. Compile the source on
// govax, copy the MACRO that the compiler produces to the VAX, and assemble
// and link it there with the PL/I run-time library of govax. WHAT.TXT has the
// steps, and testdata/what159 the results.
//
// # Changing the program
//
// Run "go generate ./internal/what" after a change, and commit the image. The
// command is mkwhat, and package build does the work. TestCommittedImage there
// fails when the image does not match the source.
//
// The tests here run WHAT in a whole system, alone, with subprocesses, and
// installed. TestWhat159OnVMSOracle in internal/multitest compares it with its
// output on VMS 7.1. The design is in
// docs/planning/PHASE-159 - WHAT utility.md.
package what
