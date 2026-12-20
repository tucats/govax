package dclcmd

import (
	"strconv"

	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// SET FILE/ATTRIBUTES=(keyword:value,...) (docs/planning/PHASE-196 - save
// sets from elsewhere.md, Decision 1): the record attributes in a file's
// header, by the DCL Dictionary's keywords. It is how a file brought in
// byte for byte (a save set COPY/BINARY made "undefined, 512") is given
// the attributes it should have:
//
//	$ SET FILE/ATTRIBUTE=(RFM:FIX,LRL:32256,MRS:32256) KIT.A
//
// VMS 7.1 VAX has it (testdata/bck196's A cases).

// fileAttributeKeyword is one of SET FILE/ATTRIBUTES' keywords: the
// field it changes, and either the largest number the field holds or the
// keywords its value may be, each with the number it writes.
type fileAttributeKeyword struct {
	field  rms.RecordAttribute
	max    uint64
	values map[string]uint32
}

// fileAttributeKeywords are SET FILE/ATTRIBUTES' keywords, by the DCL
// Dictionary's table: a byte, word, or longword field takes a decimal
// number; ORG, RAT, and RFM a keyword (FAB$C_ and FAT$M_ values), which
// the grammar has checked.
var fileAttributeKeywords = map[string]fileAttributeKeyword{
	"BKS": {field: rms.RecAttrBucketSize, max: 0xFF},
	"DEQ": {field: rms.RecAttrDefaultExtend, max: 0xFFFF},
	"EBK": {field: rms.RecAttrEndOfFileBlock, max: 0xFFFFFFFF},
	"FFB": {field: rms.RecAttrFirstFreeByte, max: 0xFFFF},
	"FSZ": {field: rms.RecAttrVFCSize, max: 0xFF},
	"GBC": {field: rms.RecAttrGlobalBuffers, max: 0xFFFF},
	"HBK": {field: rms.RecAttrHighestBlock, max: 0xFFFFFFFF},
	"LRL": {field: rms.RecAttrRecordSize, max: 0xFFFF},
	"MRS": {field: rms.RecAttrMaxRecordSize, max: 0xFFFF},
	"VRS": {field: rms.RecAttrVersionLimit, max: 0xFFFF},
	"ORG": {field: rms.RecAttrOrganization, values: map[string]uint32{
		"SEQ": 0, "REL": 1, "IDX": 2,
	}},
	"RAT": {field: rms.RecAttrRecordAttributes, values: map[string]uint32{
		"FTN": 0x01, "CR": 0x02, "PRN": 0x04, "BLK": 0x08, "MSB": 0x10, "NONE": 0,
	}},
	"RFM": {field: rms.RecAttrRecordFormat, values: map[string]uint32{
		"UDF": 0, "FIX": 1, "VAR": 2, "VFC": 3, "STM": 4, "STMLF": 5, "STMCR": 6,
	}},
}

// setAttrSyntax is SET FILE/ATTRIBUTES' refusal of a number, SET's shared
// SYNTAX at severity E: VMS 7.1's %X107710FA (testdata/bck196's A03),
// where SET's other refusals of a value are severity F.
var setAttrSyntax = setStatus("SYNTAX", 0, 2)

// readFileAttributes reads /ATTRIBUTES' keywords into the fields they
// change, before any file is looked at, so a bad value changes nothing
// (VMS 7.1's LRL:70000, A03): a number that isn't decimal or doesn't fit
// its field is "%SET-E-SYNTAX, error parsing 'value'". A keyword given
// twice counts the last time. The RAT keywords one command gives are the
// record attributes together, RAT:(CR,BLK) or RAT:CR,RAT:BLK both
// carriage return and no spanning, and RAT:NONE adds nothing
// (unconfirmed: the probe changed RAT only through FAT196).
func readFileAttributes(c *Context, keywords []dcl.KeywordValue) (map[rms.RecordAttribute]uint32, error) {
	if len(keywords) == 0 {
		return nil, nil
	}

	fields := map[rms.RecordAttribute]uint32{}
	ratGiven := false

	for _, kw := range keywords {
		attr, ok := fileAttributeKeywords[kw.Name]
		if !ok || len(kw.Values) == 0 {
			continue
		}

		if attr.values != nil {
			v := uint32(0)
			for _, name := range kw.Values {
				v |= attr.values[name]
			}

			if attr.field == rms.RecAttrRecordAttributes {
				if ratGiven {
					v |= fields[attr.field]
				}

				ratGiven = true
			}

			fields[attr.field] = v

			continue
		}

		text := kw.Values[0]

		n, err := strconv.ParseUint(text, 10, 64)
		if err != nil || n > attr.max {
			return nil, attrSyntax(c, text)
		}

		fields[attr.field] = uint32(n)
	}

	return fields, nil
}

// attrSyntax shows SET-E-SYNTAX for text and is the command's failure,
// its message shown: VMS 7.1's $STATUS was %X107710FA, the message
// already shown (STS$M_INHIB_MSG), as the rest of SET's are.
func attrSyntax(c *Context, text string) error {
	line := "SET-E-SYNTAX, error parsing '" + text + "'"
	c.Printf("%%%s\n", line)

	return vmserrors.InhibitMessage(vmserrors.ConditionError{Status: setAttrSyntax | stsInhibitMsg, Text: line})
}
