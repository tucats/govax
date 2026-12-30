package vmserrors

import "testing"

// TestShape checks the shaper against the lines that VMS 7.1 showed for
// each setting of SET MESSAGE (testdata/msg214b's Q01 to Q12).
func TestShape(t *testing.T) {
	const (
		file = "%TYPE-W-SEARCHFAIL, error searching for DUA1:[MSG214B]NOSUCH.FILE;\n-RMS-E-FNF, file not found\n"
		verb = "%DCL-W-IVVERB, unrecognized command verb - check validity and spelling\n \\NOSUCHVERB\\\n"
	)

	for _, tc := range []struct {
		name   string
		fields uint32
		block  string
		want   string
	}{
		{"every field", AllFields, file, file},

		{"no facility", 7, file,
			"%W-SEARCHFAIL, error searching for DUA1:[MSG214B]NOSUCH.FILE;\n%E-FNF, file not found\n"},
		{"no facility, a continued text", 7, verb,
			"%W-IVVERB, unrecognized command verb - check validity and spelling\n \\NOSUCHVERB\\\n"},

		{"no severity", 11, file,
			"%TYPE-SEARCHFAIL, error searching for DUA1:[MSG214B]NOSUCH.FILE;\n-RMS-FNF, file not found\n"},

		{"no identification", 13, file,
			"%TYPE-W, error searching for DUA1:[MSG214B]NOSUCH.FILE;\n-RMS-E, file not found\n"},

		{"no text", 14, file, "%TYPE-W-SEARCHFAIL\n-RMS-E-FNF\n"},
		{"no text, a continued text", 14, verb, "%DCL-W-IVVERB\n"},

		{"the text alone", 1, file,
			"Error searching for DUA1:[MSG214B]NOSUCH.FILE;\nFile not found\n"},
		{"the text alone, a continued text", 1, verb,
			"Unrecognized command verb - check validity and spelling\n \\NOSUCHVERB\\\n"},

		{"no field", 0, file, ""},
		{"no field, a continued text", 0, verb, ""},

		{"the severity and the text", 5, file,
			"%W, error searching for DUA1:[MSG214B]NOSUCH.FILE;\n%E, file not found\n"},

		{"the identification alone", 2, file, "%SEARCHFAIL\n%FNF\n"},
		{"the identification alone, a continued text", 2, verb, "%IVVERB\n"},

		{"the facility alone", 8, file, "%TYPE\n-RMS\n"},

		// The block's own form is kept.
		{"no newline at the end", 13, "%RMS-E-FNF, file not found", "%RMS-E, file not found"},
		{"carriage returns", 13, "%RMS-E-FNF, file not found\r\n", "%RMS-E, file not found\r\n"},
		{"a message with no text", 7, "%DCL-S-SPAWNED\n", "%S-SPAWNED\n"},
		{"a message with no text, the text alone", 1, "%DCL-S-SPAWNED\n", ""},
		{"a reserved severity", 11, "%MSGA-?-ONE, the first message\n", "%MSGA-ONE, the first message\n"},
		{"a later line alone", 7, "-RMS-E-FNF, file not found\n", "%E-FNF, file not found\n"},
		{"a facility with a dollar sign", 2, "%LIB$X-F-A_B1, text\n", "%A_B1\n"},
		{"the empty block", 0, "", ""},

		// What is not a message is not touched.
		{"other text", 0, "Directory DUA1:[MSG214B]\n", "Directory DUA1:[MSG214B]\n"},
		{"a value in hexadecimal", 0, "%X00000001\n", "%X00000001\n"},
		{"a lowercase facility", 0, "%type-w-x, text\n", "%type-w-x, text\n"},
		{"text after a message that doesn't continue it", 14,
			"%COPY-S-COPIED, A copied to B\nTotal of 1 file.\n", "%COPY-S-COPIED\nTotal of 1 file.\n"},
		{"an indented line with no message above it", 0, " indented\n", " indented\n"},
		{"an indented line after other text", 0, "%X1\n indented\n", "%X1\n indented\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Shape(tc.block, tc.fields); got != tc.want {
				t.Errorf("Shape(%q, %d):\n got %q\nwant %q", tc.block, tc.fields, got, tc.want)
			}
		})
	}
}

// TestShapeIgnoresOtherBits checks that only the four fields' bits count.
func TestShapeIgnoresOtherBits(t *testing.T) {
	const block = "%RMS-E-FNF, file not found\n"

	if got := Shape(block, 0xFFFFFFFF); got != block {
		t.Errorf("with every bit: %q", got)
	}

	if got, want := Shape(block, 0xFFFFFFF0|FieldText), "File not found\n"; got != want {
		t.Errorf("with the text and other bits: %q, want %q", got, want)
	}
}

func TestCapitalize(t *testing.T) {
	for text, want := range map[string]string{
		"file not found": "File not found",
		"File not found": "File not found",
		"!AS not found":  "!AS not found",
		"":               "",
	} {
		if got := Capitalize(text); got != want {
			t.Errorf("Capitalize(%q) = %q, want %q", text, got, want)
		}
	}
}

// FuzzShape checks that the shaper never panics, that every field
// selected changes nothing, and that it never adds text.
func FuzzShape(f *testing.F) {
	f.Add("%TYPE-W-SEARCHFAIL, error searching for X\n-RMS-E-FNF, file not found\n", uint32(5))
	f.Add("%DCL-W-IVVERB, unrecognized command verb\n \\X\\\n", uint32(14))
	f.Add("-A-?-B\r\n\n,\n", uint32(0))

	f.Fuzz(func(t *testing.T, block string, fields uint32) {
		if got := Shape(block, fields|AllFields); got != block {
			t.Fatalf("every field changed %q to %q", block, got)
		}

		if got := Shape(block, fields); len(got) > len(block) {
			t.Fatalf("Shape(%q, %d) grew to %q", block, fields, got)
		}
	})
}
