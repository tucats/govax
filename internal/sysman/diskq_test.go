package sysman_test

import (
	"fmt"
	"strings"
	"testing"
)

// diskqSession runs DISKQUOTA in a command procedure whose data lines are
// lines, and returns what it wrote.
func diskqSession(t *testing.T, run func(string) string, write func(string, ...string), lines ...string) string {
	t.Helper()

	write("[SYSTEM.SYSMGR]DQ.COM", append([]string{"$ RUN SYS$SYSTEM:DISKQUOTA"}, lines...)...)

	return run("@DUA0:[SYSTEM.SYSMGR]DQ")
}

// TestDiskquota is the probe's third pass (testdata/dq164/vax/dq164c.raw,
// C4A and C5A): DISKQUOTA's words for each command, working and failing,
// its two forms of SHOW, USE, INV_CMD, SYNTAX (a SHOW with no owner, and
// SHOW's /OUTPUT after the table), and HELP without a prompt.
func TestDiskquota(t *testing.T) {
	t.Parallel()

	s := sysmanSystem(t)

	got := diskqSession(t, s.Run, s.WriteText,
		"SHOW *",
		"USE DUA1:",
		"CREATE",
		"CREATE",
		"SHOW *",
		"ADD [300,5]/PERMQUOTA=7/OVERDRAFT=1",
		"ADD [300,5]",
		"ADD [300,6]",
		"MODIFY [300,5]/PERMQUOTA=8",
		"MODIFY [300,5]/OVERDRAFT=2",
		"MODIFY [300,77]/PERMQUOTA=8",
		"SHOW [300,*]",
		"SHOW [300,5]",
		"SHOW [300,77]",
		"SHOW",
		"SHOW NOSUCHNAME",
		"REMOVE [300,6]",
		"REMOVE [300,77]",
		"ADD [300,9]",
		"ENABLE",
		"DISABLE",
		"DISABLE",
		"ENABLE",
		"SHOW */OUTPUT=DQ164D",
		"USE DUA9:",
		"USE NLA0:",
		"SHOW [300,5]",
		"USE DUA1:",
		"FROBNICATE",
		"HELP",
		"EXIT")

	heading := "     UIC          Usage        Permanent Quota   Overdraft Limit\n"
	row := func(owner string, usage, perm, over int) string {
		return fmt.Sprintf("%-18s%-13d%-18d%-13d\n", owner, usage, perm, over)
	}

	want := heading +
		"%DISKQ-E-EXAMINERR, cannot examine quota file entry\n" +
		"%SYSTEM-E-QFNOTACT, disk quotas not enabled on this volume\n" +
		"%DISKQ-E-CREATERR, error creating quota file\n" +
		"%SYSTEM-E-DUPFILENAME, duplicate file name\n" +
		heading + row("[0,0]", 0, 1000, 100) +
		"%DISKQ-E-ADDERR, failed to add quota file entry\n" +
		"%SYSTEM-E-DUPDSKQUOTA, duplicate disk quota file entry\n" +
		"%DISKQ-E-MODIFYERR, failed to modify quota file entry\n" +
		"%SYSTEM-E-NODISKQUOTA, no disk quota entry for this UIC\n" +
		heading + row("[300,5]", 0, 8, 2) + row("[300,6]", 0, 1000, 100) +
		"UIC [300,5] has 0 blocks used\nof 8 authorized, 2 permitted overdraft.\n" +
		"%DISKQ-E-EXAMINERR, cannot examine quota file entry\n" +
		"%SYSTEM-E-NODISKQUOTA, no disk quota entry for this UIC\n" +
		"%DISKQ-E-SYNTAX, command syntax error\nSHOW\\\\\n" +
		"%SYSTEM-E-NOSUCHID, unknown rights identifier\n" +
		"%DISKQ-E-REMOVERR, failed to remove quota file entry\n" +
		"%SYSTEM-E-NODISKQUOTA, no disk quota entry for this UIC\n" +
		"%SYSTEM-E-IVIDENT, invalid identifier format\n" +
		"%DISKQ-E-ACTERR, failed to enable quota file\n" +
		"%SYSTEM-E-QFACTIVE, disk quota file is already active\n" +
		"%DISKQ-E-DACTERR, failed to disable quota file\n" +
		"%SYSTEM-E-QFNOTACT, disk quotas not enabled on this volume\n" +
		heading + row("[0,0]", 0, 1000, 100) + row("[300,5]", 0, 8, 2) +
		"%DISKQ-E-SYNTAX, command syntax error\nSHOW *\\/\\OUTPUT=DQ164D\n" +
		"%SYSTEM-E-NOSUCHDEV, no such device available\n" +
		"%DISKQ-E-EXAMINERR, cannot examine quota file entry\n" +
		"%SYSTEM-E-ILLIOFUNC, illegal I/O function code\n" +
		"%DISKQ-E-INV_CMD, unrecognized command\n\\FROBNICATE\\\n"

	if !strings.HasPrefix(got, want) {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}

	// HELP: its module HELP's text and the commands under it, and no
	// Topic? prompt (VMS 7.1's went back to DISKQ>).
	rest := strings.TrimPrefix(got, want)
	for _, wantHelp := range []string{"The DISKQUOTA utility", "ADD", "USE"} {
		if !strings.Contains(rest, wantHelp) {
			t.Errorf("HELP: no %q in:\n%s", wantHelp, rest)
		}
	}

	if strings.Contains(rest, "Topic?") {
		t.Errorf("HELP prompted:\n%s", rest)
	}
}
