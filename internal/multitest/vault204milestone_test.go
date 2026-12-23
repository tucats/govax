package multitest_test

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vault"
)

// The vault's milestone (docs/planning/PHASE-204 - tape vault.md,
// subtask 10): SYS$EXAMPLES:VAULT_BACKUP.COM run by a batch queue for
// eight nights with no operator, each night's job submitting the next,
// on reels small enough that the first incremental and the image need
// second volumes; then the disk rebuilt on another drive from the last
// image and the incrementals since, and compared with the disk.
//
// The week starts on the host's weekday, whichever it is: eight nights
// always hold one Sunday's image, and the eighth night reuses the first
// night's set, its reel written over.

// backupsAccount is the account the backups run as: BYPASS to read and
// record every file, OPER and VOLPRO for the tapes, LOG_IO for the
// image, CMKRNL to submit its own next job.
func backupsAccount(t *testing.T) corevms.UserAccount {
	t.Helper()

	var privs uint64

	for _, name := range []string{"BYPASS", "OPER", "VOLPRO", "LOG_IO", "SYSPRV", "TMPMBX", "NETMBX"} {
		m, ok := corevms.PrivilegeMask(name)
		if !ok {
			t.Fatalf("no %s privilege", name)
		}

		privs |= m
	}

	return corevms.UserAccount{Name: "BACKUPS", UIC: 0o1<<16 | 0o20, Privileges: privs}
}

// nightLine is a night's first line in the job's log: "Tuesday:
// incremental backup of DUA1: to MUA0:ITUE01.BCK", the save set named
// for its first reel, the set's name and 01.
var nightLine = regexp.MustCompile(`(?m)^(\w+day): (image|incremental) backup of DUA1: to MUA0:(\w{4})01\.BCK$`)

// night is what one night's job did.
type night struct {
	day, kind, set string
}

// TestVaultBackupWeek204 is the milestone.
func TestVaultBackupWeek204(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	dir := filepath.Join(t.TempDir(), "vault")
	cfg := corevms.VaultConfig{Dir: dir, Create: true, Capacity: 1_000_000, Limit: 40}

	s := multitest.New(t, multitest.Options{
		System: true, SystemVolume: true, Homes: true,
		Accounts: []corevms.UserAccount{alice, backupsAccount(t)},
		Vault:    cfg,
	})

	queues := filepath.Join(t.TempDir(), "qman.json")
	s.C.QueueFile = queues
	s.C.RTL.System.SetQueueFile(queues)

	for _, cmd := range []string{"START/QUEUE/MANAGER", "INITIALIZE/QUEUE/BATCH/START VAULT_Q"} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	// ALICE's files: a big one, so that the first night's save (every
	// file) and the image fill a reel, and two that the week changes.
	s.WriteFile("DUA1:[ALICE]BIG1.DAT", vaultLines(12000)...)
	s.WriteFile("DUA1:[ALICE]NOTE.TXT", "the note, as it began")
	s.WriteFile("DUA1:[ALICE]GONE.TXT", "a file deleted on the third day")

	out := s.Dispatch(`SUBMIT/USER=BACKUPS/NOPRINTER/QUEUE=VAULT_Q/PARAMETERS=("DUA1:","MUA0:","VAULT_Q") SYS$EXAMPLES:VAULT_BACKUP.COM`)
	if !strings.Contains(out, "entry") {
		t.Fatalf("SUBMIT: %s", out)
	}

	const nights = 8

	// Each night's job runs between two of RunUntil's looks, so the mark
	// is the count of jobs ended. RunUntil looks before the idle system's
	// clock moves on to the next night's job, so the day's work below
	// comes between one night's backup and the next.
	for n := 1; n <= nights; n++ {
		if err := s.RunUntil(func() bool { return s.C.RTL.System.CompletedJobs() >= uint64(n) }); err != nil {
			t.Fatalf("%v: night %d didn't end\n%s", err, n, s.Dispatch("SHOW QUEUE/ALL/FULL VAULT_Q"))
		}

		if got := s.C.RTL.System.CompletedJobs(); got != uint64(n) {
			t.Fatalf("night %d: %d jobs have run", n, got)
		}

		// The day's work, between this night's backup and the next.
		if n == nights {
			break
		}

		s.WriteFile(fmt.Sprintf("DUA1:[ALICE]DAY%d.TXT", n), fmt.Sprintf("written on day %d", n))

		switch n {
		case 2:
			s.WriteFile("DUA1:[ALICE]NOTE.TXT", "the note, as day 2 left it")
		case 3:
			if out := s.Dispatch("DELETE DUA1:[ALICE]GONE.TXT;*"); out != "" {
				t.Fatalf("DELETE: %s", out)
			}
		case 5:
			s.WriteFile("DUA1:[ALICE]BIG2.DAT", vaultLines(11000)...)
		}
	}

	// The ninth night's job, which the eighth submitted, is not run.
	if out := s.Dispatch("STOP/QUEUE/NEXT VAULT_Q"); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
		t.Fatalf("STOP/QUEUE/NEXT: %s", out)
	}

	// Each night's log: its backup, and that it ended well.
	var week []night

	for n := 1; n <= nights; n++ {
		log := s.Dispatch(fmt.Sprintf("TYPE DUA1:[BACKUPS]VAULT_BACKUP.LOG;%d", n))

		m := nightLine.FindStringSubmatch(log)
		if m == nil {
			t.Fatalf("night %d's log:\n%s", n, log)
		}

		week = append(week, night{day: m[1], kind: m[2], set: m[3]})

		if want := fmt.Sprintf("%s: the %s backup to %s is complete", m[1], m[2], m[3]); !strings.Contains(log, want) {
			t.Errorf("night %d's log: no %q:\n%s", n, want, log)
		}

		if strings.Contains(log, "-F-") || strings.Contains(log, "-E-") {
			t.Errorf("night %d's log:\n%s", n, log)
		}
	}

	t.Logf("the week: %v", week)

	// A week holds one Sunday, an image, and the eighth night is the
	// first's day again.
	images := 0

	for _, w := range week[:7] {
		if w.kind == "image" {
			images++
		}
	}

	if images != 1 || week[7].day != week[0].day {
		t.Fatalf("the week's nights: %v", week)
	}

	// The reels: each set's first, and a second for the first night's
	// save and for the image.
	entries, err := vault.New(dir).List("BACKUPS")
	if err != nil {
		t.Fatal(err)
	}

	var labels []string
	for _, e := range entries {
		labels = append(labels, e.Label)
	}

	for i, w := range week {
		want := []string{w.set + "01"}
		if i == 0 || w.kind == "image" {
			want = append(want, w.set+"02")
		}

		for _, l := range want {
			if !slices.Contains(labels, l) {
				t.Errorf("no reel %s in the vault: %v", l, labels)
			}
		}
	}

	// Rebuild the disk on DUA2 from the last image and the incrementals
	// made since, newest first, as BACKUPS, whose reels they are.
	last := 0

	for i, w := range week {
		if w.kind == "image" {
			last = i
		}
	}

	rebuildFromVault(t, s, week, last)
}

// rebuildFromVault restores week[last], an image, to a new volume on
// DUA2, then the incrementals after it, newest first, and compares
// ALICE's files there with DUA1's.
func rebuildFromVault(t *testing.T, s *multitest.System, week []night, last int) {
	t.Helper()

	// An operator puts a new disk in DUA2, as CONTAINER ATTACH does.
	dsk := filepath.Join(t.TempDir(), "rebuilt.dsk")
	if out := s.Dispatch(`INITIALIZE/CONTAINER "` + dsk + `" /DEVICE=RD53 SCRATCH`); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
		t.Fatalf("INITIALIZE/CONTAINER: %s", out)
	}

	openDrives(t, s, "DUA2")
	attach(t, s, "DUA2", dsk)

	b, err := s.Login("BACKUPS")
	if err != nil {
		t.Fatal(err)
	}

	steps := []string{
		"MOUNT/FOREIGN DUA2:",
		"BACKUP/IMAGE MUA0:" + week[last].set + "01.BCK/REWIND DUA2:",
		"DISMOUNT MUA0:",
		"DISMOUNT/NOUNLOAD DUA2:",
		"MOUNT/OVERRIDE=IDENTIFICATION DUA2:",
	}

	for i := len(week) - 1; i > last; i-- {
		steps = append(steps, "BACKUP/INCREMENTAL MUA0:"+week[i].set+"01.BCK/REWIND DUA2:", "DISMOUNT MUA0:")
	}

	for _, step := range steps {
		got := runUntilPrompt(t, s, b, step)
		if strings.Contains(got, "-F-") || strings.Contains(got, "-E-") {
			t.Fatalf("%s:\n%s", step, b.Transcript())
		}
	}

	listing := func(dev string) string {
		text := runUntilPrompt(t, s, b, "DIRECTORY/NOHEADING/NOTRAILING "+dev+":[ALICE]")
		text = strings.ReplaceAll(text, dev+":", "DEV:")

		return text[strings.Index(text, "\n")+1:]
	}

	if live, rebuilt := listing("DUA1"), listing("DUA2"); live != rebuilt {
		t.Errorf("ALICE's files differ:\nDUA1:\n%s\nDUA2:\n%s", live, rebuilt)
	}

	if strings.Contains(listing("DUA2"), "GONE.TXT") {
		t.Error("GONE.TXT, deleted on the third day, was rebuilt")
	}

	for _, name := range []string{"BIG1.DAT", "BIG2.DAT", "NOTE.TXT", "DAY1.TXT", "DAY7.TXT"} {
		cmd := "DIFFERENCES DUA1:[ALICE]" + name + " DUA2:[ALICE]" + name
		if got := runUntilPrompt(t, s, b, cmd); !strings.Contains(got, "Number of difference sections found: 0") {
			t.Errorf("%s:\n%s", cmd, got)
		}
	}
}
