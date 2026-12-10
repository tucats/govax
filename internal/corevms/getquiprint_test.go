package corevms

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/jobqueue"
)

// $GETQUI's printing items (docs/planning/PHASE-161 - print queues.md,
// subtask 14) as VMS 7.1's services program saw them
// (testdata/prt161's prt161q.mar and prt161r.mar): each item's size, and
// DISPLAY_FORM by name, number, and wildcard. dclcmd's
// TestGetqui...Oracle tests hold the values, through F$GETQUI, to the
// probe's runs.

// quiSize is the size of an item's value, -1 for none.
func quiSize(info QueueInfo, name string) int {
	data, ok := info.Item(quiCode(name))
	if !ok {
		return -1
	}

	return len(data)
}

func TestGetquiForms(t *testing.T) {
	env, a, _ := jobServiceFixture(t)

	if _, st := sndjbc(t, env, a, "DEFINE_FORM", a.items(sjcItem(a, "FORM_NAME", "PRT161_QF"), sjcItem(a, "FORM_NUMBER", 171),
		sjcItem(a, "FORM_STOCK", "PRT161_QSTOCK"), sjcItem(a, "FORM_DESCRIPTION", "QF form")), true); st != jbcNormal {
		t.Fatalf("DEFINE_FORM: %#x", st)
	}

	if _, st := sndjbc(t, env, a, "DEFINE_FORM", a.items(sjcItem(a, "FORM_NAME", "PRT161_F"), sjcItem(a, "FORM_NUMBER", 161)), true); st != jbcNormal {
		t.Fatalf("DEFINE_FORM: %#x", st)
	}

	// Service 3's sizes.
	info, st := env.QueueInformation(QueueQuery{Function: quiCode("DISPLAY_FORM"), Name: "PRT161_QF", HasName: true})
	if st != jbcNormal {
		t.Fatalf("DISPLAY_FORM PRT161_QF: %#x", st)
	}

	for name, size := range map[string]int{
		"FORM_NAME": 9, "FORM_NUMBER": 4, "FORM_LENGTH": 1, "FORM_WIDTH": 2, "FORM_MARGIN_TOP": 1,
		"FORM_MARGIN_BOTTOM": 1, "FORM_MARGIN_LEFT": 2, "FORM_MARGIN_RIGHT": 2, "FORM_STOCK": 13,
		"FORM_DESCRIPTION": 7, "FORM_FLAGS": 4, "FORM_SETUP_MODULES": 0,
	} {
		if got := quiSize(info, name); got != size {
			t.Errorf("%s: %d bytes, want %d", name, got, size)
		}
	}

	// Service 5: number 0 is DEFAULT; service 6: a missing form.
	info, st = env.QueueInformation(QueueQuery{Function: quiCode("DISPLAY_FORM"), Number: 0, HasNumber: true})
	if st != jbcNormal || quiText(info, "FORM_NAME") != jobqueue.DefaultFormName {
		t.Errorf("DISPLAY_FORM number 0: %#x %q", st, quiText(info, "FORM_NAME"))
	}

	if _, st = env.QueueInformation(QueueQuery{Function: quiCode("DISPLAY_FORM"), Name: "NOSUCH161", HasName: true}); st != jbcNoSuchForm {
		t.Errorf("DISPLAY_FORM NOSUCH161: %#x", st)
	}

	// Services 8 to 10: a wildcard search in order of name, then
	// NOMOREFORM, after which it starts again.
	var names []string

	for range 4 {
		info, st := env.QueueInformation(QueueQuery{Function: quiCode("DISPLAY_FORM"), Name: "PRT161*", HasName: true})
		if st != jbcNormal {
			if st != jbcNoMoreForm {
				t.Errorf("the search's end: %#x", st)
			}

			break
		}

		names = append(names, quiText(info, "FORM_NAME"))
	}

	if len(names) != 2 || names[0] != "PRT161_F" || names[1] != "PRT161_QF" {
		t.Errorf("PRT161*: %q", names)
	}

	if info, _ := env.QueueInformation(QueueQuery{Function: quiCode("DISPLAY_FORM"), Name: "PRT161*", HasName: true}); quiText(info, "FORM_NAME") != "PRT161_F" {
		t.Errorf("a new search: %q", quiText(info, "FORM_NAME"))
	}
}

func TestGetquiPrintItems(t *testing.T) {
	env, a, _ := jobServiceFixture(t)

	if _, st := sndjbc(t, env, a, "CREATE_QUEUE", a.items(sjcItem(a, "QUEUE", "PRT161_Q"), sjcItem(a, "DEVICE_NAME", "LPA0:")), true); st != jbcNormal {
		t.Fatalf("CREATE_QUEUE: %#x", st)
	}

	// Service 16's sizes, and Q02's flags.
	info, st := env.QueueInformation(QueueQuery{Function: quiCode("DISPLAY_QUEUE"), Name: "PRT161_Q", HasName: true})
	if st != jbcNormal {
		t.Fatalf("DISPLAY_QUEUE: %#x", st)
	}

	if got := quiLong(info, "QUEUE_FLAGS"); got != 29500416 {
		t.Errorf("QUEUE_FLAGS %d, want 29500416", got)
	}

	for name, size := range map[string]int{
		"DEVICE_NAME": 5, "FORM_NAME": 7, "FORM_STOCK": 7, "DEFAULT_FORM_NAME": 7, "DEFAULT_FORM_STOCK": 7,
		"JOB_LIMIT": 1, "BASE_PRIORITY": 1, "OWNER_UIC": 4, "PROTECTION": 2, "JOB_SIZE_MINIMUM": 4,
		"JOB_SIZE_MAXIMUM": 4, "JOB_RESET_MODULES": 0, "GENERIC_TARGET": 0, "PROCESSOR": 0,
	} {
		if got := quiSize(info, name); got != size {
			t.Errorf("%s: %d bytes, want %d", name, got, size)
		}
	}

	// A two-file print job, as the second run's services 3 to 6 made it.
	s, err := env.SubmitJob(JobRequest{
		Queue: "PRT161_Q", Name: "RJOB", Files: []string{"DUA0:[000000]BAT98OK.COM", "DUA0:[000000]BAT98WRN.COM"},
		Hold: true, Priority: -1, Print: true,
		FileSets: []func(*jobqueue.File){
			func(f *jobqueue.File) { f.Copies, f.Flag = 2, jobqueue.SwitchOn },
			func(f *jobqueue.File) { f.FirstPage, f.LastPage, f.Header, f.Space = 1, 1, true, true },
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Service 7: the job by a wildcard DISPLAY_ENTRY.
	info, st = env.QueueInformation(QueueQuery{Function: quiCode("DISPLAY_ENTRY"), Number: s.Job.Entry, HasNumber: true, Flags: quiWildcard})
	if st != jbcNormal {
		t.Fatalf("DISPLAY_ENTRY: %#x", st)
	}

	for name, size := range map[string]int{"JOB_COPIES": 1, "JOB_COPIES_DONE": 1, "PRIORITY": 1, "JOB_SIZE": 4, "OPERATOR_REQUEST": 0} {
		if got := quiSize(info, name); got != size {
			t.Errorf("%s: %d bytes, want %d", name, got, size)
		}
	}

	if got := quiText(info, "FORM_NAME"); got != "DEFAULT" {
		t.Errorf("FORM_NAME %q", got)
	}

	// Services 8 and 9: each file, then NOMOREFILE.
	for i, want := range []struct {
		flags  uint32
		copies byte
		first  uint32
	}{{560, 2, 0}, {776, 1, 1}} {
		info, st := env.QueueInformation(QueueQuery{Function: quiCode("DISPLAY_FILE")})
		if st != jbcNormal {
			t.Fatalf("DISPLAY_FILE %d: %#x", i+1, st)
		}

		if got := quiLong(info, "FILE_FLAGS"); got != want.flags {
			t.Errorf("file %d: FILE_FLAGS %d, want %d", i+1, got, want.flags)
		}

		if got := quiText(info, "FILE_COPIES"); got != string([]byte{want.copies}) {
			t.Errorf("file %d: FILE_COPIES %q", i+1, got)
		}

		if got := quiLong(info, "FIRST_PAGE"); got != want.first {
			t.Errorf("file %d: FIRST_PAGE %d", i+1, got)
		}

		id := quiText(info, "FILE_IDENTIFICATION")
		if len(id) != 28 || id[0] != byte(len("_GOVAX$DUA0")) || id[1:12] != "_GOVAX$DUA0" {
			t.Errorf("file %d: FILE_IDENTIFICATION %q", i+1, id)
		}

		// The directory is the MFD, (4,4,0).
		if id[22:28] != "\x04\x00\x04\x00\x00\x00" {
			t.Errorf("file %d: the directory's ID % x", i+1, id[22:28])
		}
	}

	if _, st := env.QueueInformation(QueueQuery{Function: quiCode("DISPLAY_FILE")}); st != jbcNoMoreFile {
		t.Errorf("DISPLAY_FILE after the last: %#x", st)
	}
}

// TestGetquiQueueKinds: the kind flags select queues, BATCH the batch
// queues, PRINTER the printer queues, none every queue.
func TestGetquiQueueKinds(t *testing.T) {
	env, a, _ := jobServiceFixture(t)

	if _, st := sndjbc(t, env, a, "CREATE_QUEUE", a.items(sjcItem(a, "QUEUE", "PRT161_Q"), sjcItem(a, "DEVICE_NAME", "LPA0:")), true); st != jbcNormal {
		t.Fatalf("CREATE_QUEUE: %#x", st)
	}

	search := func(flags uint32) []string {
		var names []string

		for range 5 {
			info, st := env.QueueInformation(QueueQuery{Function: quiCode("DISPLAY_QUEUE"), Name: "*", HasName: true, Flags: flags})
			if st != jbcNormal {
				break
			}

			names = append(names, quiText(info, "QUEUE_NAME"))
		}

		return names
	}

	for _, tc := range []struct {
		flags uint32
		want  string
	}{
		{0, "BAT98_Q PRT161_Q"},
		{quiBatch, "BAT98_Q"},
		{quiMask("SEARCH_PRINTER"), "PRT161_Q"},
		{quiMask("SEARCH_GENERIC"), ""},
	} {
		if got := strings.Join(search(tc.flags), " "); got != tc.want {
			t.Errorf("flags %#x: %q, want %q", tc.flags, got, tc.want)
		}
	}
}
