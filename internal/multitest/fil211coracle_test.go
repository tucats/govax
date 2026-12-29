package multitest_test

import (
	"encoding/binary"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/testproc"
)

// TestFil211cOracle holds govax to testdata/fil211c, the second
// follow-up to the files probe (docs/planning/PHASE-211 - deviations
// round.md, the third sitting): how full a directory file's blocks get
// with entries of several sizes, and where the file system puts files
// that needn't be contiguous, files on a volume with clusters of
// several blocks, and files made after others were deleted or the
// volume was mounted again.
//
// Each case's commands and their output must match VMS's capture, line
// for line, once fil211cNormalize has taken out what belongs to each
// system. The cases that differ are fil211cDifferences'.
func TestFil211cOracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	probe211{
		name:        "fil211c",
		skip:        []string{"S00", "Z99"},
		normalize:   fil211cNormalize,
		differences: fil211cDifferences,
	}.run(t)
}

// fil211cDifferences are the cases whose output differs from VMS's,
// with the reason for each. A case that comes to match fails the test.
var fil211cDifferences = map[string]string{
	"W03": fil211cPieces,
	"W04": fil211cPieces,
}

// fil211cPieces is W03's and W04's reason (testdata/fil211c/README.md,
// "The run at the VAX").
const fil211cPieces = "a file that needn't be contiguous takes the volume's first free blocks, in pieces: VMS put " +
	"the 116th file in the 4 blocks before the second home block and the 4 after it, where ods2 " +
	"puts a file in the first free run that holds all of it (PLAN.md's candidate, where a file goes)"

// fil211cNormalize is fil211Normalize; for the D cases it takes the
// files' numbers out of the directory's blocks (fil211cMaskFileIDs),
// and for the W cases it puts each list of the files' places in the
// order of the files' names.
//
// F211CW.COM dumps every file's header into F211W.TMP and searches
// every version of it for each file's name and its blocks' place. VMS
// 7.1's DUMP/OUTPUT makes a version for each file that its wildcard
// finds, so SEARCH shows the newest file first there; govax's DUMP
// writes one file, with the files in the order of their names. The
// lines between "the files:" and the line that begins "end of the
// files" are taken as records, each a "Dump of file" line with the
// lines that follow it, and sorted by that line.
func fil211cNormalize(id string, lines []string) []string {
	lines = fil211Normalize(id, lines)

	if strings.HasPrefix(id, "D") {
		return fil211cMaskFileIDs(lines)
	}

	if !strings.HasPrefix(id, "W") {
		return lines
	}

	var (
		out     []string
		records [][]string
		listing bool
	)

	// flush writes the records gathered so far, sorted.
	flush := func() {
		slices.SortStableFunc(records, func(a, b []string) int { return strings.Compare(a[0], b[0]) })

		for _, record := range records {
			out = append(out, record...)
		}

		records = nil
	}

	for _, line := range lines {
		switch {
		case line == "the files:":
			listing = true

			out = append(out, line)
		case listing && strings.HasPrefix(line, "end of the files"):
			listing = false

			flush()

			out = append(out, line)
		case listing:
			if strings.Contains(line, "Dump of file") || len(records) == 0 {
				records = append(records, nil)
			}

			records[len(records)-1] = append(records[len(records)-1], line)
		default:
			out = append(out, line)
		}
	}

	// A listing that never ended: its lines as they came.
	flush()

	return out
}

// The layout of a line of DUMP's, for a block's 32 bytes: a blank,
// eight longwords in hexadecimal with a blank after each, the last
// four bytes first; the 32 characters, in the bytes' order; a blank;
// and the offset of the line's first byte.
const (
	dumpLineBytes = 32
	dumpHexWidth  = 1 + 8*9
	dumpLineWidth = dumpHexWidth + dumpLineBytes + 1 + 6
)

// A directory record's layout (ODS-2): a word, the record's size less
// those two bytes; a word, the version limit; a byte of flags; the
// name's length; the name, made even; and for each version a word, the
// version, and the file's ID, three words: its number, its sequence
// number, and the relative volume with the number's high byte.
const (
	dirRecordName    = 6
	dirRecordVersion = 8
	dirRecordsEnd    = 0xFFFF
)

// fil211cMaskFileIDs writes zeros over each file's number and sequence
// number in the directory blocks that DUMP shows in lines, in the
// hexadecimal and in the characters.
//
// The D cases dump a directory file whose files the case before
// deleted. Which of the free file numbers a new file gets differs:
// govax gives the lowest, and VMS 7.1, which keeps deleted files'
// numbers in a cache, another (the first three free, then those of the
// index file's next piece; README.md, "The run at the VAX"). The cases
// ask about a directory's blocks, so the entries are compared without
// the numbers: each name, its versions, the version limit, and the
// block each is in.
func fil211cMaskFileIDs(lines []string) []string {
	out := slices.Clone(lines)

	for i := 0; i < len(out); i++ {
		if !strings.HasPrefix(out[i], "Virtual block number ") {
			continue
		}

		// The block's lines follow, sixteen of them.
		first := i + 1
		block := make([]byte, 0, 512)

		for j := first; j < len(out) && len(block) < 512; j++ {
			data, ok := dumpLineData(out[j])
			if !ok {
				break
			}

			block = append(block, data...)
		}

		if len(block) != 512 {
			continue
		}

		for _, offset := range directoryFileIDs(block) {
			// The number and the sequence number: four bytes.
			for at := offset; at < offset+4; at++ {
				out[first+at/dumpLineBytes] = dumpLineMask(out[first+at/dumpLineBytes], at%dumpLineBytes)
			}
		}

		i = first + 15
	}

	return out
}

// dumpLineData gives the 32 bytes that a line of DUMP's shows.
func dumpLineData(line string) ([]byte, bool) {
	if len(line) != dumpLineWidth || line[0] != ' ' {
		return nil, false
	}

	data := make([]byte, dumpLineBytes)

	for at := range data {
		hex := dumpHexColumn(at)

		value, err := strconv.ParseUint(line[hex:hex+2], 16, 8)
		if err != nil {
			return nil, false
		}

		data[at] = byte(value)
	}

	return data, true
}

// dumpHexColumn is the column of a line of DUMP's where the byte at
// offset at, of the line's 32, is shown in hexadecimal: the longwords
// run from the right, and so do a longword's bytes.
func dumpHexColumn(at int) int {
	longword, within := at/4, at%4

	return 1 + (7-longword)*9 + (3-within)*2
}

// dumpLineMask shows the byte at offset at of a line of DUMP's as zero.
func dumpLineMask(line string, at int) string {
	hex := dumpHexColumn(at)
	text := dumpHexWidth + at

	return line[:hex] + "00" + line[hex+2:text] + "." + line[text+1:]
}

// directoryFileIDs gives the offset of each file ID in a directory
// block: for each name's record, one for each of its versions.
func directoryFileIDs(block []byte) []int {
	var offsets []int

	for at := 0; at+dirRecordName <= len(block); {
		size := int(binary.LittleEndian.Uint16(block[at:]))
		if size == dirRecordsEnd {
			break
		}

		end := at + 2 + size
		if end > len(block) {
			break
		}

		name := int(block[at+5])

		for version := at + dirRecordName + name + name%2; version+dirRecordVersion <= end; version += dirRecordVersion {
			offsets = append(offsets, version+2)
		}

		at = end
	}

	return offsets
}
