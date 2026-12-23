package vault

import (
	"os"
	"strings"

	"github.com/tucats/govax/internal/ansilabel"
	"github.com/tucats/govax/internal/tapeimage"
)

// ReelInfo is what the start of a reel in the vault says of it.
type ReelInfo struct {
	// Labeled is set for an ANSI volume (a VOL1 label first); Volume is
	// its label.
	Labeled bool
	Volume  string

	// FirstFile is the name of the first file on the volume, as its HDR1
	// and HDR4 labels give it ("DY1202.BCK"), "" for a volume with no
	// file. FileSet is that file's file set identifier, the label of
	// the first volume of its set.
	FirstFile string
	FileSet   string
}

// maxLabelRecords is how many records FirstFile reads at most: the
// volume labels and the first file's header labels are fewer.
const maxLabelRecords = 12

// FirstFile reads the labels at the start of the reel at path: whether
// it is a labeled volume, its label, and its first file's name. A blank
// reel, or one whose first record isn't VOL1, is an unlabeled one. The
// reel is opened for reading only, and closed again. The error is a
// host failure.
func FirstFile(path string) (ReelInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return ReelInfo{}, err
	}

	defer f.Close()

	tape, _, err := tapeimage.Open(f, tapeimage.Options{WriteLocked: true})
	if err != nil {
		return ReelInfo{}, err
	}

	var info ReelInfo

	var fileID, rest string

	for i := range maxLabelRecords {
		record, st, err := tape.ReadForward()
		if err != nil {
			return ReelInfo{}, err
		}

		if st != tapeimage.StatusOK {
			break // a tape mark, the end of the data, or a bad record
		}

		label, err := ansilabel.Parse(record)
		if err != nil {
			if i == 0 {
				break // not a labeled volume
			}

			continue // a label VMS ignores
		}

		switch l := label.(type) {
		case *ansilabel.Volume1:
			if i != 0 {
				continue
			}

			info.Labeled, info.Volume = true, l.ID
		case *ansilabel.Header1:
			if !info.Labeled || l.Kind != ansilabel.KindHeader {
				return info, nil
			}

			fileID, info.FileSet = l.FileID, l.FileSet
		case *ansilabel.Header4:
			rest = l.NameRest
		}

		if !info.Labeled {
			break
		}
	}

	if fileID != "" {
		info.FirstFile = strings.TrimSpace(ansilabel.JoinName(fileID, rest))
	}

	return info, nil
}
