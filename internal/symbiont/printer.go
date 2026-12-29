package symbiont

import "strings"

// Printer is the symbiont on one printer: what it sends the device for
// each job, and the counts of files and jobs it has printed since its
// queue started (a separation page's border letter steps through the
// alphabet with the files, its digits with the jobs, as the probe's did).
type Printer struct {
	Device Device
	// Banner is the line in a separation page's border.
	Banner string
	// ShortBanner is the line for a form narrower than Banner, as VMS's
	// "DEC - OpenVMS ..." is for "Digital Equipment Corporation - OpenVMS
	// ...". With none, a narrow form has the banner's first columns.
	ShortBanner string
	Queue       Queue

	files   int
	jobs    int
	printed bool // something printed since the queue started
}

// Piece is part of what a job sends the device: the bytes for one of its
// files (File is the file's index, Copy the /JOB_COUNT copy it is in; the
// job's own pages go with its first or last file), and whether they pass
// the driver untouched (/PASSALL).
type Piece struct {
	File int
	Copy int
	Data []byte
	Raw  bool
}

// Start is what the device gets when the queue starts: a form feed, so
// the first job begins at the top of a page, unless nothing has printed
// since the queue last started (the paper is still at a page's top). The
// border letters start again at A, the digits at 0.
func (p *Printer) Start() []byte {
	p.files, p.jobs = 0, 0

	if !p.printed {
		return nil
	}

	p.printed = false

	return []byte{'\f'}
}

// Stream is the pieces' bytes as the device receives them: each through
// the driver, but a /PASSALL file's text.
func (p *Printer) Stream(pieces []Piece) []byte {
	var out []byte

	for _, piece := range pieces {
		if piece.Raw {
			out = append(out, piece.Data...)
		} else {
			out = append(out, p.Device.Apply(piece.Data)...)
		}
	}

	return out
}

// choose is whether a file gets a flag, burst, or trailer page: its own
// switch, else its job's choice, else its queue's default. One page for
// the job goes with its first file (a trailer, its last).
func choose(file Switch, job, queue Pages, first, last, trailer bool) bool {
	if file != SwitchUnset {
		return file == SwitchOn
	}

	pages := job
	if pages == PagesUnset {
		pages = queue
	}

	switch pages {
	case PagesAll:
		return true
	case PagesOne:
		if trailer {
			return last
		}

		return first
	}

	return false
}

// page is a separation page's lines as bytes, ended by a form feed.
func page(lines []string) []byte {
	return []byte(strings.Join(lines, "\n") + "\f")
}

// Print is what the printer sends for a job: its separation pages, and
// each copy of each file. A file that can't be opened prints its error in
// place of its text and ends the job; failed is that error.
func (p *Printer) Print(j *Job) (pieces []Piece, failed error) {
	copies := max(j.JobCount, 1)
	last := len(j.Files) - 1
	digit := byte('0' + p.jobs%10)

	p.jobs++
	p.printed = true

	text := func(file int) *pageText {
		form := j.Form

		return &pageText{
			width: form.Width, lines: form.Length - form.Top - form.Bottom,
			digit: digit, banner: cutBanner(p.Banner), short: cutBanner(p.ShortBanner), device: p.Device.Name,
			job: j, queue: &p.Queue, start: j.Started, end: j.End,
			file: fileAt(j, file),
		}
	}

	current := 0 // the /JOB_COUNT copy being printed

	add := func(file int, b []byte, raw bool) {
		pieces = append(pieces, Piece{File: file, Copy: current, Data: b, Raw: raw})
	}

	if p.Queue.SeparateBurst {
		t := text(0)
		add(0, page(t.burst(t.jobFlagBody)), false)
	} else if p.Queue.SeparateFlag {
		add(0, page(text(0).jobFlagPage()), false)
	}

	for c := range copies {
		current = c

		for i := range j.Files {
			f := &j.Files[i]
			first := c == 0 && i == 0
			final := c == copies-1 && i == last

			p.files++

			t := text(i)
			t.letter = byte('A' + (p.files-1)%26)

			burst := choose(f.Burst, j.Burst, p.Queue.DefaultBurst, first, final, false)
			flag := choose(f.Flag, j.Flag, p.Queue.DefaultFlag, first, final, false)
			trailer := choose(f.Trailer, j.Trailer, p.Queue.DefaultTrailer, first, final, true)

			switch {
			case burst:
				add(i, page(t.burst(t.flagBody)), false)
			case flag:
				add(i, page(t.flagPage()), false)
			}

			for range max(f.Copies, 1) {
				b, err := printText(j, f, &p.Queue)
				if err != nil {
					lines := []string{err.Error()}
					if f.Error != nil {
						lines = f.Error(err)
					}

					add(i, []byte("\n\n"+strings.Join(lines, "\n")+"\f"), false)

					return pieces, err
				}

				add(i, b, f.Passall)
			}

			if trailer {
				add(i, page(t.trailerPage(burst, flag || burst)), false)
			}
		}
	}

	if p.Queue.SeparateTrailer {
		add(last, page(text(last).jobTrailerPage()), false)
	}

	return pieces, nil
}

// fileAt is a job's file, or an empty one for a job without files.
func fileAt(j *Job, i int) *File {
	if i >= 0 && i < len(j.Files) {
		return &j.Files[i]
	}

	return &File{}
}

// cutBanner is a banner as a border prints it: at most 100 characters, a
// control character a blank.
func cutBanner(s string) string {
	b := []byte(s)
	if len(b) > 100 {
		b = b[:100]
	}

	for i, c := range b {
		if c < ' ' || c == 0x7F {
			b[i] = ' '
		}
	}

	return string(b)
}
