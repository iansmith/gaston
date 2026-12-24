package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestLinkMovwAbs: an absolute address built in a register by MOVZ and MOVK,
// which is how TinyCC's objects refer to everything, links as with gcc's linker.
func TestLinkMovwAbs(t *testing.T) {
	requireInterop(t)
	const src = "testdata/link_movw/"
	dir := t.TempDir()
	movw := filepath.Join(dir, "movw.o")
	main := filepath.Join(dir, "main.o")
	if out, err := exec.Command("gcc", "-c", "-o", movw, src+"movw.s").CombinedOutput(); err != nil {
		t.Fatalf("gcc: %v\n%s", err, out)
	}
	if err := compileObjPath(src+"main.c", main, nil); err != nil {
		t.Fatal(err)
	}
	ref := filepath.Join(dir, "ref")
	if out, err := exec.Command("gcc", "-static", "-o", ref, main, movw).CombinedOutput(); err != nil {
		t.Fatalf("gcc: %v\n%s", err, out)
	}
	want := runOutput(t, ref)
	if want != "1 1 1 fedc 89abcdef 16 42\n" {
		t.Errorf("linked by gcc: got %q", want)
	}
	bin := filepath.Join(dir, "prog")
	if err := link(bin, []string{main, movw, buildLibgastonc(t)}); err != nil {
		t.Fatal(err)
	}
	if got := runOutput(t, bin); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestLinkMovwAbsErrors: an address that has more bits than the instructions
// set is an error, as is such a relocation of another instruction.
func TestLinkMovwAbsErrors(t *testing.T) {
	requireInterop(t)
	for _, tt := range []struct{ name, src, want string }{
		{"g0", "movz x0, #:abs_g0:main", "does not fit in the 16 bits of R_AARCH64_MOVW_UABS_G0"},
		{"g1", "movz x0, #:abs_g1:big", "the address 0x123456789 does not fit in the 32 bits of R_AARCH64_MOVW_UABS_G1"},
		{"g2", "movz x0, #:abs_g2:huge", "does not fit in the 48 bits of R_AARCH64_MOVW_UABS_G2"},
		{"addend", "movz x0, #:abs_g0:small+1", "the address 0x10000 does not fit in the 16 bits"},
		{"other instruction", ".reloc ., R_AARCH64_MOVW_UABS_G0_NC, main; nop", "R_AARCH64_MOVW_UABS_G0_NC relocates the instruction 0xd503201f, which is no MOVZ or MOVK"},
		{"movn", ".reloc ., R_AARCH64_MOVW_UABS_G3, main; movn x0, #0", "which is no MOVZ or MOVK"},
	} {
		// The values are in a file of their own, or the assembler does the check.
		values := gasObject(t, "values", ".globl big, huge, small\nbig = 0x123456789\nhuge = 0x1000000000000\nsmall = 0xffff\n")
		obj := gasObject(t, strings.ReplaceAll(tt.name, " ", "-"), ".globl main\n.text\nmain: ret\n"+tt.src+"\n")
		if err := link(filepath.Join(t.TempDir(), "prog"), []string{obj, values}); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: got error %v, want %s", tt.name, err, tt.want)
		}
	}
}
