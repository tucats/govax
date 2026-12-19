package sysman_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/anldisk/damage"
	"github.com/tucats/govax/internal/console/consoletest"
)

// sysmanSystem is a govax with a scratch volume mounted on DUA1:, its
// quotas off, for SYSMAN to work on.
func sysmanSystem(t *testing.T) *consoletest.System {
	t.Helper()

	path := filepath.Join(t.TempDir(), "sample.dsk")
	if err := damage.BuildSample(path, "SAMPLE"); err != nil {
		t.Fatal(err)
	}

	s := consoletest.NewSystem(t, nil)
	if got := s.Run(fmt.Sprintf(`MOUNT/CONTAINER="%s" DUA1:`, path)); !strings.Contains(got, "MOUNTED") {
		t.Fatalf("MOUNT:\n%s", got)
	}

	return s
}

// session runs SYSMAN in a command procedure whose data lines are lines,
// and returns what it wrote, the node's name made VMS 7.1's (SIMVAX) so
// the output reads as the probe's logs do.
func session(t *testing.T, s *consoletest.System, lines ...string) string {
	t.Helper()

	s.WriteText("[SYSTEM.SYSMGR]SM.COM", append([]string{"$ RUN SYS$SYSTEM:SYSMAN"}, lines...)...)

	return s.Run("@DUA0:[SYSTEM.SYSMGR]SM")
}

// TestSysmanBeforeCreate is the probe's M1A (testdata/dq164/vax/dq164.raw):
// the frame, an unknown command and keyword, and each DISKQUOTA command
// on a volume with no quota file.
func TestSysmanBeforeCreate(t *testing.T) {
	t.Parallel()

	s := sysmanSystem(t)
	node := strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$GETSYI("NODENAME")`))

	got := session(t, s,
		"SHOW ENVIRONMENT",
		"SHOW TIMEOUT",
		"FROBNICATE",
		"DISKQUOTA FROBNICATE",
		"DISKQUOTA SHOW */DEVICE=DUA1:",
		"DISKQUOTA ADD [200,201]/DEVICE=DUA1:",
		"DISKQUOTA ENABLE/DEVICE=DUA1:",
		"DISKQUOTA DISABLE/DEVICE=DUA1:",
		"DISKQUOTA REBUILD/DEVICE=DUA1:",
		"DISKQUOTA SHOW */DEVICE=NLA0:",
		"DISKQUOTA SHOW */DEVICE=DUA9:",
		"EXIT")

	noderr := "%SYSMAN-I-NODERR, error returned from node " + node + "\n"
	want := "%SYSMAN-I-ENV, current command environment:\n" +
		"\tLocal node only\n" +
		"%SYSMAN-I-NOTIMEOUT, no timeout period set\n" +
		"%CLI-W-IVVERB, unrecognized command verb - check validity and spelling\n" +
		" \\FROBNICATE\\\n" +
		"%CLI-W-IVKEYW, unrecognized keyword - check validity and spelling\n" +
		" \\FROBNICATE\\\n" +
		noderr + "-SYSTEM-F-QFNOTACT, disk quotas not enabled on this volume\n" +
		noderr + "-SYSTEM-F-QFNOTACT, disk quotas not enabled on this volume\n" +
		noderr + "-SYSTEM-W-NOSUCHFILE, no such file\n" +
		noderr + "-SYSTEM-F-QFNOTACT, disk quotas not enabled on this volume\n" +
		noderr + "-SYSTEM-W-NOSUCHFILE, no such file\n" +
		noderr + "-SYSTEM-F-ILLIOFUNC, illegal I/O function code\n" +
		noderr + "-SYSTEM-W-NOSUCHDEV, no such device available\n"

	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// TestSysmanEntries is the probe's M2A and M3A: CREATE and its
// duplicate, ADD, MODIFY, REMOVE, SHOW's forms, the owners' errors, and
// ENABLE and DISABLE's, as VMS 7.1 printed them.
func TestSysmanEntries(t *testing.T) {
	t.Parallel()

	s := sysmanSystem(t)
	node := strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$GETSYI("NODENAME")`))

	got := session(t, s,
		"DISKQUOTA CREATE/DEVICE=DUA1:",
		"DISKQUOTA CREATE/DEVICE=DUA1:",
		"DISKQUOTA SHOW */DEVICE=DUA1:",
		"DISKQUOTA ADD [300,1]/DEVICE=DUA1:/PERMQUOTA=10/OVERDRAFT=7",
		"DISKQUOTA ADD [300,2]/DEVICE=DUA1:",
		"DISKQUOTA ADD [300,3]/DEVICE=DUA1:/PERMQUOTA=33/OVERDRAFT=3",
		"DISKQUOTA ADD [300,3]/DEVICE=DUA1:",
		"DISKQUOTA REMOVE [300,2]/DEVICE=DUA1:",
		"DISKQUOTA ADD [300,4]/DEVICE=DUA1:/PERMQUOTA=55/OVERDRAFT=5",
		"DISKQUOTA ADD [300,9]/DEVICE=DUA1:",
		"DISKQUOTA ADD [1,4]/DEVICE=DUA1:/PERMQUOTA=-1",
		"DISKQUOTA ADD [1,4]/DEVICE=DUA1:/OVERDRAFT=4294967295",
		"DISKQUOTA ADD [1,4]/DEVICE=DUA1:/PERMQUOTA=ABC",
		"DISKQUOTA REMOVE [300,7]/DEVICE=DUA1:",
		"DISKQUOTA MODIFY [300,7]/DEVICE=DUA1:/PERMQUOTA=1",
		"DISKQUOTA MODIFY [300,3]/DEVICE=DUA1:/PERMQUOTA=10",
		"DISKQUOTA SHOW/DEVICE=DUA1:",
		"[300,*]",
		"DISKQUOTA SHOW [300,4]/DEVICE=DUA1:",
		"DISKQUOTA ENABLE/DEVICE=DUA1:",
		"DISKQUOTA DISABLE/DEVICE=DUA1:",
		"DISKQUOTA SHOW */DEVICE=DUA1:",
		"DISKQUOTA ENABLE/DEVICE=DUA1:",
		"DISKQUOTA SHOW [*,3]/DEVICE=DUA1:",
		"EXIT")

	noderr := "%SYSMAN-I-NODERR, error returned from node " + node + "\n"
	head := "%SYSMAN-I-QUOTA, disk quota statistics on device DUA1: --\n" +
		"Node " + node + "\n" +
		"     UIC                  Usage        Permanent Quota   Overdraft Limit\n"
	row := func(owner string, usage, perm, over int) string {
		return fmt.Sprintf("%-26s%-13d%-18d%-13d\n", owner, usage, perm, over)
	}

	want := noderr + "-SYSTEM-W-DUPFILENAME, duplicate file name\n" +
		head + row("[0,0]", 0, 1000, 100) + " \n" +
		noderr + "-SYSTEM-F-DUPDSKQUOTA, duplicate disk quota file entry\n" +
		noderr + "-SMI-E-INVUIC, invalid UIC specified\n" +
		noderr + "-SYSMAN-E-INVPERMQUOTA, invalid permanent quota specified\n" +
		noderr + "-SYSMAN-E-INVOVERQUOTA, invalid overdraft quota specified\n" +
		"%CLI-W-NUMBER, invalid numeric value - supply an integer\n \\ABC\\\n" +
		noderr + "-SYSTEM-F-NODISKQUOTA, no disk quota entry for this UIC\n" +
		noderr + "-SYSTEM-F-NODISKQUOTA, no disk quota entry for this UIC\n" +
		head + row("[300,1]", 0, 10, 7) + row("[300,4]", 0, 55, 5) + row("[300,3]", 0, 10, 3) + " \n" +
		head + row("[300,4]", 0, 55, 5) + " \n" +
		noderr + "-SYSTEM-F-QFACTIVE, disk quota file is already active\n" +
		noderr + "-SYSTEM-F-QFNOTACT, disk quotas not enabled on this volume\n" +
		head + row("[300,3]", 0, 10, 3) + " \n"

	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

// TestSysmanFrame is the probe's frame (A.7's item 6): SHOW PROFILE's
// privileges, SET PROFILE/DEFAULT and DO in it, SET ENVIRONMENT naming
// the local node and another, HELP, @, SHOW's /OUTPUT, REBUILD's owners
// by name, and NOOPER without OPER.
func TestSysmanFrame(t *testing.T) {
	t.Parallel()

	s := sysmanSystem(t)
	node := strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$GETSYI("NODENAME")`))

	s.WriteText("[SYSTEM.SYSMGR]DQ.COM", "! a comment", "DISKQUOTA CREATE/DEVICE=DUA1:", "EXIT", "SHOW TIMEOUT")
	s.Run(`CREATE/DIRECTORY DUA1:[Q]`)
	s.Run(`COPY DUA0:[SYSTEM.SYSMGR]DQ.COM DUA1:[Q]A.TXT`)

	got := session(t, s,
		"SHOW PROFILE",
		"SET PROFILE/DEFAULT=DUA1:[Q]",
		"SET PROFILE/PRIVILEGES=(NOALL,OPER,SYSPRV)",
		"SHOW PROFILE",
		"DO SHOW DEFAULT",
		"@DUA0:[SYSTEM.SYSMGR]DQ",
		"DISKQUOTA REBUILD",
		"DISKQUOTA SHOW *",
		"DISKQUOTA SHOW */OUTPUT=QLIST",
		"SET ENVIRONMENT/NODE="+node,
		"SET ENVIRONMENT/NODE=NOSUCH",
		"",
		"HELP DISKQUOTA SHOW",
		"",
		"",
		"",
		"EXIT")

	for _, want := range []string{
		"%SYSMAN-I-DEFDIR, default directory on node " + node + " -- ",
		"%SYSMAN-I-DEFPRIV, process privileges on node " + node + " --\n\t" +
			"CMKRNL\n\tCMEXEC\n\tSYSNAM\n\tGRPNAM\n\tALLSPOOL\n\tIMPERSONATE\n\tDIAGNOSE\n\tLOG_IO\n\tGROUP\n\tACNT\n\tPRMCEB\n\tPRMMBX\n\tPSWAPM\n\tALTPRI\n\tSETPRV\n\tTMPMBX\n\tWORLD\n\tMOUNT\n\tOPER\n\tEXQUOTA\n\tNETMBX\n\tVOLPRO\n\tPHY_IO\n\tBUGCHK\n\tPRMGBL\n\tSYSGBL\n\tPFNMAP\n\tSHMEM\n\tSYSPRV\n\tBYPASS\n\tSYSLCK\n\tSHARE\n\tUPGRADE\n\tDOWNGRADE\n\tGRPPRV\n\tREADALL\n\tIMPORT\n\tAUDIT\n\tSECURITY\n%SYSMAN-I-DEFDIR",
		"%SYSMAN-I-DEFDIR, default directory on node " + node + " -- DUA1:[Q]\n" +
			"%SYSMAN-I-DEFPRIV, process privileges on node " + node + " --\n\tOPER\n\tSYSPRV\n%SYSMAN-I-OUTPUT",
		"%SYSMAN-I-OUTPUT, command execution on node " + node + "\n  DUA1:[Q]\n",
		"[SYSTEM]                  ",
		"%SYSMAN-I-ENV, current command environment:\n\tLocal node only\n",
		"%SYSMAN-E-NODEUNAVAIL, node NOSUCH is not available\n",
		"Displays quotas, overdrafts, and usage counts.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}

	// The procedure ended at its EXIT: no NOTIMEOUT.
	if strings.Contains(got, "NOTIMEOUT") {
		t.Errorf("the procedure ran past its EXIT:\n%s", got)
	}

	if listing := s.Run("TYPE DUA1:[Q]QLIST.LIS"); !strings.Contains(listing, "%SYSMAN-I-QUOTA, disk quota statistics on device DUA1: --") ||
		!strings.Contains(listing, "[SYSTEM]") {
		t.Errorf("QLIST.LIS:\n%s", listing)
	}

	// Without OPER, SYSMAN won't run, and DCL skips the command it left
	// unread, with SKPDAT, before the failure ends the procedure (VMS
	// 7.1's rule after CREATE: testdata/vol194's F02).
	s.Run("SET PROCESS/PRIVILEGES=NOOPER")

	got = session(t, s, "SHOW TIMEOUT")
	if got != "%SYSMAN-F-NOOPER, SYSMAN requires OPER privilege\n"+
		"%DCL-W-SKPDAT, image data (records not beginning with \"$\") ignored\n" {
		t.Errorf("without OPER:\n%s", got)
	}

	if st := s.Run("SHOW SYMBOL $STATUS"); !strings.Contains(st, `"%X12A98644"`) {
		t.Errorf("$STATUS after NOOPER: %s", st)
	}
}

// TestShutdownNode is SHUTDOWN NODE's checks (testdata/fit184's H01),
// in single-user govax, which has no countdown to run: without the
// privileges, NODERR and NOPRIV at once; under SHUTDOWN$MINIMUM_MINUTES,
// the request "sent" and nothing done; a minutes value that's no number,
// CLI's IVVALU; and otherwise govax's ONLYMULTI. A multiuser system's
// countdown is multitest's TestShutdownNode.
func TestShutdownNode(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	node := strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$GETSYI("NODENAME")`))

	got := session(t, s,
		"SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=5",
		"SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=FIVE",
		"EXIT")

	s.Run("DEFINE/SYSTEM SHUTDOWN$MINIMUM_MINUTES 15")

	got += session(t, s,
		"SHUTDOWN NODE/MINUTES=10/REASON=\"PROBE 184 H01\"",
		"SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=15/NOINVOKE_SYSHUTDOWN/POWER_OFF/AUTOMATIC_REBOOT",
		"SET PROFILE/PRIVILEGES=(NOALL,OPER,TMPMBX,NETMBX)",
		"SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=30",
		"EXIT")

	sent := "%SYSMAN-I-SHUTDOWN, SHUTDOWN request sent to node " + node + "\n"
	onlyMulti := "%GOVAX-E-ONLYMULTI, SHUTDOWN NODE is available only in multiuser mode\n"
	want := onlyMulti +
		"%CLI-W-IVVALU, invalid value syntax - see command documentation\n \\FIVE\\\n" +
		sent + onlyMulti +
		"%SYSMAN-I-NODERR, error returned from node " + node + "\n" +
		"-SYSTEM-F-NOPRIV, insufficient privilege or object protection violation\n"

	if !strings.Contains(got, want) {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}
