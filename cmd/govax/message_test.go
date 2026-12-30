package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/message/section"
	"github.com/tucats/govax/internal/obj"
	"github.com/tucats/govax/internal/vmserrors"
)

// messageSource is a small message source file.
const messageSource = "\t.TITLE\tDEMOMSG Messages of a demonstration\n" +
	"\t.FACILITY\tDEMO,1 /PREFIX=DEMO$_\n" +
	"\t.SEVERITY\tERROR\n" +
	"NOFILE\t<file !AS was not found>/FAO_COUNT=1\n" +
	"\t.END\n"

// TestMessageSubcommandLine checks the MESSAGE command that the message
// subcommand's arguments and options make.
func TestMessageSubcommandLine(t *testing.T) {
	cases := []struct {
		sources []string
		flags   messageFlags
		want    string
	}{
		{[]string{"demo.msg"}, messageFlags{}, `MESSAGE "demo.msg"`},
		{[]string{"/abs/Demo.msg"}, messageFlags{object: "out/x.obj"}, `MESSAGE "/abs/Demo.msg"/OBJECT="out/x.obj"`},
		{[]string{"a", "b+c.msg"}, messageFlags{noObject: true, list: true}, `MESSAGE "a","b"+"c.msg"/NOOBJECT/LIST`},
		{[]string{"a"}, messageFlags{list: true, listFile: "x.lis"}, `MESSAGE "a"/LIST="x.lis"`},
		{[]string{"a"}, messageFlags{noSymbols: true}, `MESSAGE "a"/NOSYMBOLS`},
		{[]string{"a"}, messageFlags{noText: true}, `MESSAGE "a"/NOTEXT`},
		{[]string{"a"}, messageFlags{fileName: "SYS$MESSAGE:DEMOMSG"}, `MESSAGE "a"/FILE_NAME=SYS$MESSAGE:DEMOMSG`},
	}

	for _, c := range cases {
		if got := messageCommand(c.sources, c.flags); got != c.want {
			t.Errorf("messageCommand(%q, %+v) = %q, want %q", c.sources, c.flags, got, c.want)
		}
	}
}

// TestRun_messageOneShot runs the message subcommand's console command as a
// one-shot command on a host source, and reads the object module that it
// leaves on the host.
func TestRun_messageOneShot(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir) // outputs go to the default directory, as on VMS
	src := filepath.Join(dir, "Demo.Msg")

	if err := os.WriteFile(src, []byte(messageSource), 0o644); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := run(nil, 0, 0, &buf, emptyStdin(), []string{messageCommand([]string{src}, messageFlags{list: true})}); err != nil || buf.Len() != 0 {
		t.Fatalf("run: %v\n%s", err, buf.String())
	}

	data, err := os.ReadFile(filepath.Join(dir, "Demo.Obj"))
	if err != nil {
		t.Fatal(err)
	}

	records, err := obj.ReadRecords(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}

	module, err := obj.Decode(records)
	if err != nil {
		t.Fatal(err)
	}

	if problems := obj.Check(module); len(problems) > 0 {
		t.Errorf("the module has problems: %v", problems)
	}

	if name := module.Name(); name != "DEMOMSG" {
		t.Errorf("the module is %q", name)
	}

	// The module's symbols, and the section that its text records store.
	symbols := map[string]uint32{}
	for _, s := range module.Symbols() {
		symbols[s.Name] = s.Value
	}

	if symbols["DEMO$_NOFILE"] != 0x0801800A || symbols["DEMO$_FACILITY"] != 0x801 {
		t.Errorf("symbols %X", symbols)
	}

	var text []byte

	for _, rec := range module.Records {
		if tir, ok := rec.(*obj.TIR); ok {
			for _, c := range tir.Commands {
				if c.Op == obj.OpStoreImmediate {
					text = append(text, c.Data...)
				}
			}
		}
	}

	// The first 16 bytes stored are the head of the image's vector.
	parsed, err := section.Parse(text[len(section.VectorHeader):])
	if err != nil {
		t.Fatal(err)
	}

	if m, ok := parsed.Lookup(0x0801800A); !ok || m.Name != "NOFILE" || m.Text != "file !AS was not found" || m.FAOCount != 1 {
		t.Errorf("the message is %+v", m)
	}

	// The listing names the host file.
	listing, err := os.ReadFile(filepath.Join(dir, "Demo.Lis"))
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(listing), "0801800A     4 NOFILE") || !strings.Contains(string(listing), src) {
		t.Errorf("the listing:\n%s", listing)
	}
}

// TestRun_messageErrors checks that a source with an error ends a one-shot
// command with the utility's status, its messages shown.
func TestRun_messageErrors(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	src := filepath.Join(dir, "bad.msg")

	if err := os.WriteFile(src, []byte("\t.FACILITY\tDEMO,1\nNOSEV\t<no severity>\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer

	err := run(nil, 0, 0, &buf, emptyStdin(), []string{messageCommand([]string{src}, messageFlags{})})
	if err == nil || !vmserrors.MessageInhibited(err) || !strings.Contains(buf.String(), "%MESSAGE-E-NOSEVER, severity unspecified, ERROR used") {
		t.Fatalf("run error = %v:\n%s", err, buf.String())
	}

	if _, err := os.Stat(filepath.Join(dir, "bad.obj")); err == nil {
		t.Error("an object module was written")
	}
}
