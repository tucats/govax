package jobqueue

import (
	"bytes"
	"encoding/json"
	"errors"
)

// A Version 1 file (Phase 98) is a Version 2 file without its new fields
// but for one: a job's condition was one value, "condition", where
// Version 2 keeps a vector, "conditions" (Decision 12). Its queues are
// batch queues (a queue's kind, absent, is KindBatch), and it has no
// forms (Parse adds DEFAULT). So it is read as Version 2 with the old
// field known too, its job's condition made the vector's first value,
// and its version made 2; Save writes it back as Version 2.

// jobV1 is a Version 1 job: Job's fields, and the condition.
type jobV1 struct {
	Job

	Condition uint32 `json:"condition,omitempty"`
}

// databaseV1 is a Version 1 file: Database's fields, its jobs jobV1s
// (the outer field is the one encoding/json fills).
type databaseV1 struct {
	Database

	Jobs []*jobV1 `json:"jobs"`
}

// fileVersion is the version a file's text says it is, 0 when it can't
// be read (decode then reports why).
func fileVersion(data []byte) int {
	var head struct {
		Version int `json:"version"`
	}

	_ = json.Unmarshal(data, &head)

	return head.Version
}

// decode reads a file's text into a Database, a Version 1 file's
// converted to Version 2, refusing a field it doesn't know.
func decode(data []byte) (*Database, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()

	var d *Database

	if fileVersion(data) == 1 {
		old := &databaseV1{}
		if err := dec.Decode(old); err != nil {
			return nil, err
		}

		d = &old.Database
		d.Version = Version
		d.Jobs = nil

		for _, oj := range old.Jobs {
			if oj == nil {
				d.Jobs = append(d.Jobs, nil) // Parse refuses it

				continue
			}

			j := oj.Job
			if oj.Condition != 0 {
				j.Conditions = []uint32{oj.Condition}
			}

			d.Jobs = append(d.Jobs, &j)
		}
	} else {
		d = &Database{}
		if err := dec.Decode(d); err != nil {
			return nil, err
		}
	}

	if dec.More() {
		return nil, errors.New("there is more after the file's object")
	}

	return d, nil
}
