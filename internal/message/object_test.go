package message

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/obj"
)

// objectCase is one object module of the probe: the sources and qualifiers
// that VMS's MESSAGE was given, and the file that it wrote.
type objectCase struct {
	object  string
	sources []string
	module  string // the name the command gives; empty for .TITLE's or the source's
	options ObjectOptions
}

// objectCases lists every object module of the probe.
func objectCases() []objectCase {
	cases := []objectCase{
		{object: "ma_ns.obj", sources: []string{"ma"}, options: ObjectOptions{NoSymbols: true}},
		{object: "ma_nt.obj", sources: []string{"ma"}, options: ObjectOptions{NoText: true}},
		{object: "ma_fn.obj", sources: []string{"ma"}, options: ObjectOptions{Pointer: "PROBE_DIR:MAFILE"}},
		{object: "ma_fs.obj", sources: []string{"ma"}, options: ObjectOptions{Pointer: "MSG214NF"}},
		{object: "c04.obj", sources: []string{"ma"}},
		{object: "c09.obj", sources: []string{"ma"}, options: ObjectOptions{NoSymbols: true, NoText: true}},
		{object: "c10.obj", sources: []string{"ma"}},
		{object: "c12.obj", sources: []string{"ma"}},
	}

	for _, c := range compileCases() {
		if c.object == "" || c.object == "e36.obj" {
			continue
		}

		oc := objectCase{object: c.object, sources: c.sources}

		// With more than one source, the module has the object file's
		// name.
		if len(c.sources) > 1 {
			oc.module = strings.ToUpper(c.object[:len(c.object)-len(".obj")])
		}

		cases = append(cases, oc)
	}

	return cases
}

// TestVMSObjectFiles writes the object module of each compilation of the
// probe and compares the file with the one that VMS wrote, every byte. The
// creation time and the language processor's name are taken from VMS's
// file, since those are the two things that must differ.
func TestVMSObjectFiles(t *testing.T) {
	t.Parallel()

	for _, c := range objectCases() {
		t.Run(c.object, func(t *testing.T) {
			t.Parallel()

			want, err := os.ReadFile(filepath.Join(probeDir, "vax", c.object))
			if err != nil {
				t.Fatal(err)
			}

			records, err := obj.ReadRecords(bytes.NewReader(want))
			if err != nil {
				t.Fatal(err)
			}

			vms, err := obj.Decode(records)
			if err != nil {
				t.Fatal(err)
			}

			header := vms.Records[0].(*obj.MainHeader)

			created, err := time.Parse("_2-Jan-2006 15:04", header.Created[:1]+header.Created[1:4]+
				string(header.Created[4]+'a'-'A')+string(header.Created[5]+'a'-'A')+header.Created[6:])
			if err != nil {
				t.Fatal(err)
			}

			r := Compile(probeSources(t, c.sources...))
			if !r.OK() {
				t.Fatalf("status %08X", r.Status)
			}

			opts := c.options
			opts.Created = created
			opts.Language = vms.Records[1].(*obj.TextHeader).Text

			opts.Module = c.module
			if opts.Module == "" {
				opts.Module = r.ModuleName()
			}

			module, err := r.Object(opts)
			if err != nil {
				t.Fatal(err)
			}

			if problems := obj.Check(module); len(problems) > 0 {
				t.Errorf("the module has problems: %v", problems)
			}

			encoded, err := obj.Encode(module)
			if err != nil {
				t.Fatal(err)
			}

			var got bytes.Buffer
			if err := obj.WriteRecords(&got, encoded); err != nil {
				t.Fatal(err)
			}

			if !bytes.Equal(got.Bytes(), want) {
				t.Errorf("the file differs from VMS's: %d bytes, want %d", got.Len(), len(want))

				for i := 0; i < len(encoded) && i < len(records); i++ {
					if !bytes.Equal(encoded[i], records[i]) {
						t.Errorf("record %d:\n got % X\nwant % X", i, encoded[i], records[i])

						break
					}
				}

				if len(encoded) != len(records) {
					t.Errorf("%d records, want %d", len(encoded), len(records))
				}
			}
		})
	}
}
