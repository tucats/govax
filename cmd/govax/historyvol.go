package main

import (
	"strings"

	"github.com/tucats/govax/internal/rms"
)

// volumeHistory keeps the prompt's histories on a govax volume, in the
// logged-in account's login directory, when the configuration's
// vax.console.history is true (docs/planning/PHASE-118 - Windows
// terminal.md, subtask 6; off by default, the host's files keeping them): SYS$LOGIN:GOVAX$HISTORY_DCL.DAT for the
// console's $ prompt, _DEBUG.DAT for the debugger's, and _ASM.DAT for the
// assembler's, each a text file of a line per command, oldest first. They
// are files like any other there: DIRECTORY lists them, TYPE shows them,
// and BACKUP saves them. Each belongs to its account, which alone may read
// it (S:RWED,O:RWED,G,W), since commands can hold what shouldn't be shown
// to others.
//
// The files are read and written through RMS with process 1's session, so
// the account's own access applies. A command read is one record added at
// the end (DCL's OPEN/APPEND and WRITE, as a procedure would add one); a
// file grown past historyLimit is cut back when it is first read in a
// session (modeHistories.load).
//
// When the volume refuses a write (a volume another govax session holds,
// mounted read-only here, or a full one), the histories go on in the host's
// files for the rest of the session (host), as they do where the login
// directory isn't on a volume at all (historyStoreFor).
type volumeHistory struct {
	session *rms.Session

	// host is where commands go once the volume has refused one; nil for
	// nowhere.
	host historyStore

	// failed is set once the volume has refused a write.
	failed bool

	// seed, for SYSTEM, is the host files that were the histories before
	// they moved to the volume: a mode with no file on the volume starts
	// with the host file's lines, once (the review of subtask 6). Other
	// accounts start empty.
	seed historyStore
}

// historyNames are the modes' file names in the login directory.
var historyNames = map[string]string{
	"":      "SYS$LOGIN:GOVAX$HISTORY_DCL.DAT",
	"debug": "SYS$LOGIN:GOVAX$HISTORY_DEBUG.DAT",
	"asm":   "SYS$LOGIN:GOVAX$HISTORY_ASM.DAT",
}

// historyProtection is the files' protection, VMS's protection word (a
// set bit denies): S:RWED,O:RWED,G,W.
const historyProtection = 0xFF00

// historyStoreFor is where the prompt's histories are kept for username,
// logged in with session. By default (onVolume false, the configuration's
// vax.console.history not true) they are in the host files whose console
// history is hostConsole (none if that is ""), so that nothing of govax's
// own appears in a user's directory unasked. With onVolume, they are on
// the volume of the account's login directory, or in the host files when
// SYS$LOGIN isn't on a volume (no system volume, and no other volume for
// the account's home). With neither, there is no store.
func historyStoreFor(session *rms.Session, username, hostConsole string, onVolume bool) historyStore {
	var host historyStore
	if hostConsole != "" {
		host = hostHistory{console: hostConsole}
	}

	if !onVolume || session == nil {
		return host
	}

	if loc, err := session.Locate(historyNames[""], false); err != nil || loc.Host {
		return host
	}

	v := &volumeHistory{session: session, host: host}

	if strings.EqualFold(username, "SYSTEM") {
		v.seed = host
	}

	return v
}

// exists reports whether mode's file is there.
func (v *volumeHistory) exists(mode string) bool {
	names, err := v.session.Search(historyNames[mode])

	return err == nil && len(names) > 0
}

// load reads mode's lines. A mode with no file starts with the seed's
// lines, written to a new file, if there is a seed and it has any.
func (v *volumeHistory) load(mode string) []string {
	if !v.exists(mode) {
		if v.seed == nil {
			return nil
		}

		lines := v.seed.load(mode)
		if len(lines) > 0 {
			v.create(mode, lines)
		}

		return lines
	}

	loc, err := v.session.Locate(historyNames[mode], false)
	if err != nil {
		return nil
	}

	records, _, err := v.session.ReadRecordFile(loc, rms.TextRecords)
	if err != nil {
		return nil
	}

	var lines []string

	for _, r := range records {
		if l := strings.TrimSpace(string(r)); l != "" {
			lines = append(lines, l)
		}
	}

	return lines
}

// add adds line at the end of mode's file, making it if need be. Once the
// volume refuses, the host files take the lines.
func (v *volumeHistory) add(mode, line string) {
	if !v.failed {
		if v.exists(mode) {
			v.failed = !v.appendLine(mode, line)
		} else {
			v.failed = !v.create(mode, []string{line})
		}

		if !v.failed {
			return
		}
	}

	if v.host != nil {
		v.host.add(mode, line)
	}
}

// appendLine adds line at the end of mode's file, as DCL's OPEN/APPEND
// and WRITE would, and reports whether it did.
func (v *volumeHistory) appendLine(mode, line string) bool {
	loc, err := v.session.Locate(historyNames[mode], false)
	if err != nil {
		return false
	}

	f, err := v.session.OpenDCLFile(loc, rms.DCLAccess{Append: true})
	if err != nil {
		return false
	}

	status := f.Put([]byte(line))

	return f.Close() == nil && status&1 == 1
}

// create makes mode's file of lines, the account's alone, and reports
// whether it did.
func (v *volumeHistory) create(mode string, lines []string) bool {
	loc, err := v.session.LocateOutput(historyNames[mode], false)
	if err != nil {
		return false
	}

	_, err = v.session.CreateRecordFileAs(loc, rms.TextRecords, records(lines),
		rms.ExplicitProfile{Protection: rms.WholeProtection(historyProtection)})

	return err == nil
}

// replace makes mode's file lines, keeping the file's version (a file cut
// back to historyLimit).
func (v *volumeHistory) replace(mode string, lines []string) {
	loc, err := v.session.Locate(historyNames[mode], false)
	if err != nil {
		return
	}

	_, found, err := v.session.ReadRecordFile(loc, rms.TextRecords)
	if err != nil {
		return
	}

	_, _ = v.session.RewriteRecordFile(found, rms.TextRecords, records(lines))
}

// records is lines as RMS's records.
func records(lines []string) [][]byte {
	out := make([][]byte, len(lines))

	for i, l := range lines {
		out[i] = []byte(l)
	}

	return out
}
