package symbiont

import (
	"bytes"
	"testing"
)

func TestHostFile(t *testing.T) {
	t.Parallel()

	p := &Printer{Device: Device{Driver: Driver{Width: 132, Lowercase: true}}}

	tests := []struct {
		name   string
		pieces []Piece
		crlf   bool
		want   string
	}{
		{"lines", []Piece{{Data: []byte("one\ntwo\fthree\f")}}, false, "one\ntwo\n\fthree\n"},
		{"crlf", []Piece{{Data: []byte("one\ntwo\fthree\f")}}, true, "one\r\ntwo\r\n\fthree\r\n"},
		{"a page's first line empty", []Piece{{Data: []byte("a\f\nb\f")}}, false, "a\n\f\nb\n"},
		{"an empty page", []Piece{{Data: []byte("a\f\fb\f")}}, false, "a\n\f\n\fb\n"},
		{"blank lines", []Piece{{Data: []byte("a\n\n\nb\f")}}, false, "a\n\n\nb\n"},
		{"a return inside", []Piece{{Data: []byte("head\n\n\rtext\rover\f")}}, false, "head\n\n\rtext\rover\n"},
		{"a leading form feed", []Piece{{Data: []byte("\fa\f")}}, false, "a\n"},
		{"pieces", []Piece{{Data: []byte("flag\n \f")}, {Data: []byte("text\f")}}, false, "flag\n \n\ftext\n"},
		{"passall", []Piece{{Data: []byte("x\f")}, {Data: []byte("raw\r\n\x1bbytes\f"), Raw: true},
			{Data: []byte("y\f")}}, false, "x\n\fraw\r\n\x1bbytes\n\fy\n"},
		{"the driver", []Piece{{Data: []byte("a\tb\x1bc\x00d\f")}}, false, "a       bcd\n"},
		{"nothing", nil, false, ""},
	}

	for _, tc := range tests {
		got := p.Host(tc.pieces, tc.crlf)
		if !bytes.Equal(got, []byte(tc.want)) {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
