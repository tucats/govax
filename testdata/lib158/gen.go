//go:build ignore

// gen.go writes l158n.mar, the name table of the Phase 158 census
// (docs/planning/PHASE-158 - rounding out LIB.md, subtask 1): every universal
// symbol of VMS 7.3's LIBRTL.EXE and LIBRTL2.EXE as govax keeps them
// (vmsdef.ImageSymbols), in transfer-vector order, and a few names 7.3
// doesn't have. LIB158 (lib158.mar) asks LIB$FIND_IMAGE_SYMBOL for each
// name on VMS 7.1, which shows which routines 7.1 has and where each sits
// in its image. Run it from the repository root:
//
//	go run testdata/lib158/gen.go
//
// Each record of the table is a flag byte, the image's name, and the
// symbol's, both counted strings (.ASCIC). The flag is 1 for an image's
// reference symbol, the one the census measures the others' places from
// (a symbol's value is its image's base plus its offset, and the base
// differs from run to run); 0 for any other; 2 ends the table.
package main

import (
	"fmt"
	"log"
	"os"
	"slices"
	"strings"

	"github.com/tucats/govax/internal/vmsdef"
)

// images are the images the census asks about, each with its reference
// symbol: a routine both 7.1 and 7.3 are sure to have.
var images = []struct{ name, ref string }{
	{"LIBRTL", "LIB$GET_VM"},
	{"LIBRTL2", "LIB$CVT_DX_DX"},
}

// extras are names VMS 7.3's LIBRTL doesn't have, asked about all the
// same: LIB$GET_LOGICAL, which later OpenVMS added (and govax adds as its
// own, subtask 7), and LIB$CVT_TIME, which Phase 130 found named in a
// manual's example.
var extras = []string{"LIB$GET_LOGICAL", "LIB$CVT_TIME"}

func main() {
	var b strings.Builder

	b.WriteString(`	.TITLE	L158N	the Phase 158 census's names
	.IDENT	/V1.0/

; Written by testdata/lib158/gen.go: do not edit. Every universal symbol
; of VMS 7.3's LIBRTL.EXE and LIBRTL2.EXE, in transfer-vector order, and
; a few names 7.3 lacks. A record is a flag byte (1 for the image's
; reference symbol, 0 for another, 2 for the end), then the image's name
; and the symbol's as counted strings.

	.PSECT	NAMES,NOEXE,NOWRT,PIC,SHR,BYTE
NAMES::
`)

	count := 0

	for _, img := range images {
		var names []string

		for name, sym := range vmsdef.ImageSymbols {
			if sym.Image == img.name && name != img.ref {
				names = append(names, name)
			}
		}

		slices.SortFunc(names, func(a, c string) int {
			va, vc := vmsdef.ImageSymbols[a].Value, vmsdef.ImageSymbols[c].Value
			if va != vc {
				return int(va) - int(vc)
			}

			return strings.Compare(a, c)
		})

		record(&b, 1, img.name, img.ref)
		count++

		for _, name := range names {
			record(&b, 0, img.name, name)
			count++
		}

		if img.name == "LIBRTL" {
			for _, name := range extras {
				record(&b, 0, img.name, name)
				count++
			}
		}
	}

	b.WriteString("\t.BYTE\t2\t\t\t; the end\n\t.END\n")

	if err := os.WriteFile("testdata/lib158/l158n.mar", []byte(b.String()), 0o644); err != nil {
		log.Fatal(err)
	}

	fmt.Printf("l158n.mar: %d names\n", count)
}

// record writes one record of the table.
func record(b *strings.Builder, flag int, image, name string) {
	fmt.Fprintf(b, "\t.BYTE\t%d\n\t.ASCIC\t/%s/\n\t.ASCIC\t/%s/\n", flag, image, name)
}
