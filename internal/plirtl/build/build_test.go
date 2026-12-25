package build

import (
	"bytes"
	"testing"

	"github.com/tucats/govax/internal/buildver"
	"github.com/tucats/govax/internal/link"
	"github.com/tucats/govax/internal/plirtl"
)

// TestCommittedImage checks that the committed plirtl.exe is what its
// sources build: run "go generate ./internal/plirtl" after changing them.
func TestCommittedImage(t *testing.T) {
	t.Parallel()

	committed, ok := plirtl.Image(plirtl.Name)
	if !ok {
		t.Fatal("no built-in PLIGRTL")
	}

	// The committed image built again with the version it names
	// (buildver.Committed), so a new govax build breaks nothing.
	built, err := buildver.Committed(committed, func(version string) ([]byte, error) {
		return Build(plirtl.Files, version)
	})
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(built, committed) {
		t.Error("plirtl.exe isn't what its sources build; run go generate ./internal/plirtl")
	}
}

// TestImage checks the image's global symbol table: its name, its match
// control, and that each entry is a universal symbol at its transfer
// vector offset, which must never change.
func TestImage(t *testing.T) {
	t.Parallel()

	data, _ := plirtl.Image(plirtl.Name)

	src, name, err := link.ReadShareableImage(data)
	if err != nil || name != plirtl.Name {
		t.Fatalf("ReadShareableImage: %q, %v", name, err)
	}

	image, ok := src.Image(plirtl.Name)
	if !ok || image.Match != link.MatchLEQ || image.MajorID != 1 || image.MinorID != 47 {
		t.Errorf("image %+v", image)
	}

	entries := map[string]uint32{
		"PLIG$VERSION": 0, "PLIG$STOP": 8,
		"PLIG$PUT_BEGIN": 16, "PLIG$PUT_ITEM": 24, "PLIG$PUT_END": 32,
		"PLIG$CVT_PF": 40, "PLIG$CVT_FP": 48,
		"PLIG$BIT_MOVE": 56, "PLIG$BIT_OP": 64, "PLIG$BIT_CMP": 72, "PLIG$BIT_ANY": 80,
		"PLIG$CVT_TEXT": 88, "PLIG$CVT_FROM_TEXT": 96,
		"PLIG$CVT_BITS_TO_L": 104, "PLIG$CVT_L_TO_BITS": 112, "PLIG$CVT_BITS_TEXT": 120, "PLIG$CVT_TEXT_BITS": 128,
		"PLIG$PIC_EDIT": 136, "PLIG$PIC_VALUE": 144, "PLIG$PIC_VALID": 152,
		"PLIG$INDEX": 160, "PLIG$SEARCH": 168, "PLIG$VERIFY": 176, "PLIG$COPY": 184, "PLIG$TRANSLATE": 192, "PLIG$TRIM": 200,
		"PLIG$ERROR":    208,
		"PLIG$ALLOCATE": 216, "PLIG$FREE": 224,
		"PLIG$ON": 232, "PLIG$REVERT": 240, "PLIG$HANDLER": 248, "PLIG$RESIGNAL": 256,
		"PLIG$ONCODE": 264, "PLIG$ONFILE": 272, "PLIG$ONKEY": 280,
		"PLIG$GOTO": 288, "PLIG$MAIN_HANDLER": 296, "PLIG$FINISH": 304,
		"PLIG$IO_BEGIN": 312, "PLIG$IO_PUT": 320, "PLIG$IO_END": 328,
		"PLIG$OPEN": 336, "PLIG$CLOSE": 344, "PLIG$IO_GET": 352,
		"PLIG$LINENO": 360, "PLIG$PAGENO": 368, "PLIG$SET_PAGENO": 376,
		"PLIG$READ": 384, "PLIG$WRITE": 392, "PLIG$REWRITE": 400, "PLIG$DELETE": 408,
		"PLIG$DISPLAY": 416, "PLIG$EXTEND": 424, "PLIG$FLUSH": 432, "PLIG$NEXT_VOLUME": 440,
		"PLIG$REWIND": 448, "PLIG$SPACEBLOCK": 456,
		"PLIG$IO_PUT_NAME":  464,
		"PLIG$IO_GET_NAME":  472,
		"PLIG$IO_DATA_NAME": 480,
		"PLIG$DATAFIELD":    488,
		"PLIG$DATE":         496,
		"PLIG$TIME":         504,
		"PLIG$REVERSE":      512,
		"PLIG$INDEXR":       520,
		"PLIG$SEARCHR":      528,
		"PLIG$VERIFYR":      536,
		"PLIG$TALLY":        544,
		"PLIG$DATETIME":     552,
		"PLIG$ONSOURCE":     560,
		"PLIG$ONCHAR":       568,
		"PLIG$SET_ONSOURCE": 576,
		"PLIG$SET_ONCHAR":   584,
		"PLIG$CPOWF":        592,
		"PLIG$CPOWD":        600,
		"PLIG$CPOWG":        608,
		"PLIG$CPOWH":        616,
		"PLIG$DIVCH":        624,
		"PLIG$CHABS":        632,
		"PLIG$CHSQRT":       640,
		"PLIG$CHEXP":        648,
		"PLIG$CHLOG":        656,
		"PLIG$CHSIN":        664,
		"PLIG$CHCOS":        672,
		"PLIG$CHPOWJ":       680,
		"PLIG$CHPOW":        688,
		"PLIG$TRANSLATE_T":  696,
		"PLIG$SEARCH_T":     704,
		"PLIG$VERIFY_T":     712,
	}

	for symbol, offset := range entries {
		d, ok, _ := src.Lookup(symbol)
		if !ok || d.Image != plirtl.Name || d.Value != offset {
			t.Errorf("%s: %+v, want offset %d in %s", symbol, d, offset, plirtl.Name)
		}
	}

	// Every universal symbol is one of the entries: a routine added to the
	// vector needs its offset checked here too.
	if len(src.Symbols) != len(entries) {
		t.Errorf("the image has %d universal symbols, the test knows %d", len(src.Symbols), len(entries))
	}

	for _, other := range []string{"PLIRTL", "GOVAX$PLIRTL", "GOVAX"} {
		if _, ok := plirtl.Image(other); ok {
			t.Errorf("Image answered for %s", other)
		}
	}
}
