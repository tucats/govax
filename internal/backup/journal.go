package backup

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strings"
)

// A BACKUP journal (BACKUP/JOURNAL, docs/planning/PHASE-202 - image and
// incremental backup.md, subtask 6) records each save that names it: the
// save set, its volumes, and each file saved, by directory. The format
// here is VMS 7.1's, read from the journals its BACKUP wrote
// (testdata/inc202's inc202.bjl and backup.bjl), since no manual
// describes it.
//
// A journal is a stream of bytes, held in a file of fixed-length 512-byte
// records whose end of file byte falls where the stream ends. Each save
// appends a session to it. A session is a list of records, each a type
// byte and its data, and before each record one byte: that record's
// length (its type byte and data) exclusive-ORed with the length of the
// record before it in the session (0 for the first). The links run both
// ways, so the list can be read from either end. A link whose length
// comes out 0 ends the session.
//
// A session nests its records. Each of the journal, the save set, a
// volume, and a directory is opened by a record and closed by the same
// record again; the files are records of their own inside a directory:
//
//	journal    (type 0)  02 01, the same at both ends
//	save set   (type 1)  the save's time, a quadword, and the save set's
//	                     name and type ("J1.BCK")
//	volume     (type 2)  the volume's label, 12 bytes ("FULL01" and six
//	                     blanks on a reel, zeros for a disk save set),
//	                     and its number, a word
//	directory  (type 3)  a byte of 0 and the directory's name, without
//	                     its brackets ("A.SUB")
//	file       (type 4)  the file's name, type, and version ("A1.TXT;1")
//	                     and a longword of flags, bit 0 set for a file
//	                     saved without its data (NOBACKUP)
//
// What the byte before a directory's name means is unconfirmed: VMS
// wrote 0 for each.

// The record types of a journal session.
const (
	journalSession   = 0
	journalSaveSet   = 1
	journalVolume    = 2
	journalDirectory = 3
	journalFile      = 4
)

// journalVersion is the journal record's data, at each end of a session,
// as VMS 7.1's BACKUP wrote it.
var journalVersion = []byte{2, 1}

// JournalLabelSize is a volume record's label's length.
const JournalLabelSize = 12

// journalHeaderOnly is a file record's flag for a file saved without its
// data.
const journalHeaderOnly = 1

// maxJournalRecord is the longest record a link byte can give the length
// of.
const maxJournalRecord = 255

// JournalWriter makes one save's journal session.
type JournalWriter struct {
	buf  bytes.Buffer
	prev int

	saveSet []byte
	volume  []byte
	dir     []byte
}

// NewJournalWriter begins a save's session: its save set, saveSet its name
// and type, made at created, a VMS time, on its first volume, label its
// label ("" for a disk save set) and number its number.
func NewJournalWriter(saveSet string, created uint64, label string, number int) *JournalWriter {
	j := &JournalWriter{}
	j.put(journalSession, journalVersion)

	var when [8]byte
	binary.LittleEndian.PutUint64(when[:], created)
	j.saveSet = append(when[:], saveSet...)
	j.put(journalSaveSet, j.saveSet)
	j.beginVolume(label, number)

	return j
}

// beginVolume opens a volume's record.
func (j *JournalWriter) beginVolume(label string, number int) {
	data := make([]byte, JournalLabelSize+2)
	if label != "" {
		copy(data, label+strings.Repeat(" ", JournalLabelSize))
	}

	binary.LittleEndian.PutUint16(data[JournalLabelSize:], uint16(number))
	j.volume = data
	j.put(journalVolume, data)
}

// File records a file saved, in directory dir (its name without brackets,
// "A.SUB"), named name ("A1.TXT;1"); headerOnly marks one saved without
// its data. A file in a directory other than the last file's closes that
// directory and opens its own.
func (j *JournalWriter) File(dir, name string, headerOnly bool) {
	if j.dir == nil || string(j.dir[1:]) != dir {
		j.endDirectory()
		j.dir = append([]byte{0}, dir...)
		j.put(journalDirectory, j.dir)
	}

	data := append([]byte(name), 0, 0, 0, 0)
	if headerOnly {
		data[len(name)] = journalHeaderOnly
	}

	j.put(journalFile, data)
}

// NextVolume closes the volume and opens the save set's next, label its
// label and number its number (a save set across reels). Which volume
// VMS records a file that spans two reels on is unconfirmed: govax
// records each file on the volume it began on.
func (j *JournalWriter) NextVolume(label string, number int) {
	j.endDirectory()
	j.put(journalVolume, j.volume)
	j.beginVolume(label, number)
}

// endDirectory closes the open directory, if there is one.
func (j *JournalWriter) endDirectory() {
	if j.dir != nil {
		j.put(journalDirectory, j.dir)
		j.dir = nil
	}
}

// Bytes ends the session, closing what it has open, and gives its bytes.
func (j *JournalWriter) Bytes() []byte {
	j.endDirectory()
	j.put(journalVolume, j.volume)
	j.put(journalSaveSet, j.saveSet)
	j.put(journalSession, journalVersion)
	j.buf.WriteByte(byte(j.prev))
	j.prev = 0

	return j.buf.Bytes()
}

// put writes a record of type kind: its link byte, its type, its data.
// A record too long for a link byte is cut to the longest one can give
// (unconfirmed: a directory name of eight long levels is the only one so
// long, and what VMS does with it is unknown).
func (j *JournalWriter) put(kind byte, data []byte) {
	n := min(1+len(data), maxJournalRecord)
	j.buf.WriteByte(byte(j.prev ^ n))
	j.buf.WriteByte(kind)
	j.buf.Write(data[:n-1])
	j.prev = n
}

// JournalSaveSet is one save a journal recorded.
type JournalSaveSet struct {
	// Name is the save set's name and type; Created the time the save
	// began, a VMS time.
	Name    string
	Created uint64

	Volumes []*JournalVolume
}

// JournalVolume is one volume of a save set.
type JournalVolume struct {
	// Label is the volume's label, its 12 bytes, "" when they're zeros
	// (a disk save set); Number its number.
	Label  string
	Number int

	Files []JournalFile
}

// JournalFile is one file a save recorded.
type JournalFile struct {
	// Directory is the file's directory without its brackets, Name its
	// name, type, and version.
	Directory, Name string

	// HeaderOnly marks a file saved without its data.
	HeaderOnly bool
}

// ErrBadJournal is ReadJournal's error for bytes that aren't a journal.
var ErrBadJournal = errors.New("not a BACKUP journal")

// ReadJournal reads every save a journal's bytes record, in the order
// they were made. Bytes that break off in a record, or a record where its
// place doesn't allow one, are ErrBadJournal, with the saves read before
// them.
func ReadJournal(data []byte) ([]*JournalSaveSet, error) {
	var (
		sets    []*JournalSaveSet
		set     *JournalSaveSet
		volume  *JournalVolume
		dir     string
		inDir   bool
		session bool
		prev    int
	)

	for pos := 0; pos < len(data); {
		n := prev ^ int(data[pos])
		pos++

		if n == 0 {
			if set != nil {
				return sets, ErrBadJournal
			}

			prev, session = 0, false

			continue
		}

		if pos+n > len(data) {
			return sets, ErrBadJournal
		}

		kind, rec := data[pos], data[pos+1:pos+n]
		pos += n
		prev = n

		switch {
		case kind == journalSession:
			if set != nil {
				return sets, ErrBadJournal
			}

			session = !session
		case kind == journalSaveSet && session && volume == nil:
			if set != nil {
				set = nil

				continue
			}

			if len(rec) < 8 {
				return sets, ErrBadJournal
			}

			set = &JournalSaveSet{Created: binary.LittleEndian.Uint64(rec), Name: string(rec[8:])}
			sets = append(sets, set)
		case kind == journalVolume && set != nil && !inDir:
			if volume != nil {
				volume = nil

				continue
			}

			if len(rec) < JournalLabelSize+2 {
				return sets, ErrBadJournal
			}

			volume = &JournalVolume{Number: int(binary.LittleEndian.Uint16(rec[JournalLabelSize:]))}
			if label := rec[:JournalLabelSize]; !allZero(label) {
				volume.Label = string(label)
			}

			set.Volumes = append(set.Volumes, volume)
		case kind == journalDirectory && volume != nil && len(rec) >= 1:
			dir, inDir = string(rec[1:]), !inDir
		case kind == journalFile && inDir && len(rec) >= 4:
			name := rec[:len(rec)-4]
			flags := binary.LittleEndian.Uint32(rec[len(rec)-4:])
			volume.Files = append(volume.Files, JournalFile{Directory: dir, Name: string(name), HeaderOnly: flags&journalHeaderOnly != 0})
		default:
			return sets, ErrBadJournal
		}
	}

	if session {
		return sets, ErrBadJournal
	}

	return sets, nil
}

// allZero reports whether b is all zero bytes.
func allZero(b []byte) bool {
	for _, c := range b {
		if c != 0 {
			return false
		}
	}

	return true
}
