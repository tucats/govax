package symbiont

import "bytes"

// Direct is what a printer gets when a program writes records to it
// itself (COPY to LPA0:, OPEN/WRITE, a program's $CREATE: Decision 11),
// not through a queue: the records alone, through the driver, with no
// pages. Each moves the paper as its carriage control says, as a file's
// records do on a page (recordMotion), the first included, and a return
// a record asks for after itself is sent only before a record that
// doesn't move the paper; there is no closing form feed. VMS 7.1's
// direct writes were so (testdata/prt161's M01 and M01B, and SETUP's).
func Direct(control Control, records []Record) []byte {
	var (
		out     bytes.Buffer
		pending bool // a return asked for, not yet sent
	)

	for _, r := range records {
		m := recordMotion(control, r)

		switch {
		case m.page:
			out.WriteByte('\f')
		case m.lines > 0:
			out.Write(bytes.Repeat([]byte{'\n'}, m.lines))
		case pending && len(m.text) > 0:
			out.WriteByte('\r')
		}

		out.Write(m.text)
		pending = m.returns
	}

	return out.Bytes()
}
