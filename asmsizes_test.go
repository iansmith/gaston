package main

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// asmsizes_test.go: the neutral part of the assembler with instructions of any
// length, of which some have more than one. The machine is a small one that
// exists only here:
//
//	nop          90
//	jmp label    EB and a distance of 1 byte, or E9 and one of 4
//	bz label     74 and 1 byte, or 0F 84 and 4
//	push n       6A and 1 byte, or 68 and 4
//	load [v]     A1 and the distance of 4 bytes to v in the pool
//	remark ...   no instruction
//
// A distance is from the end of the instruction.

const (
	sizesPC8 = iota + 1
	sizesPC32
	sizesAbs32
)

type sizesAsm struct{ asmArch }

type sizesInsn struct {
	name  string
	at    int
	expr  *asmExpr
	value asmValue
}

var sizesCode = map[string][2][]byte{"jmp": {{0xEB}, {0xE9}}, "bz": {{0x74}, {0x0F, 0x84}}, "push": {{0x6A}, {0x68}}, "load": {1: {0xA1}}}

func (sizesAsm) instruction(s *asmScanner, at int, name string) (asmInsn, *asmError) {
	if name == "remark" {
		return nil, nil
	}
	i := &sizesInsn{name: name, at: at}
	if name == "load" && !s.accept('[') {
		return nil, s.unexpected()
	}
	if s.peek() != 0 {
		var err *asmError
		if i.expr, err = s.expression(); err != nil {
			return nil, err
		}
	}
	if name == "load" {
		if !s.accept(']') {
			return nil, s.unexpected()
		}
		i.expr = &asmExpr{op: "s", sym: s.asm.pooled(2, i.expr, "")}
	}
	return i, s.end()
}

func (i *sizesInsn) pending() (bool, *asmError) {
	if _, ok := sizesCode[i.name]; !ok && i.name != "nop" {
		return false, asmErrorf(i.at, "unknown instruction '%s'", i.name)
	}
	if i.expr != nil && i.expr.op == "" {
		i.value = asmValue{n: i.expr.n}
		return false, nil
	}
	return i.expr != nil, nil
}

func (i *sizesInsn) resolve() *asmError {
	v, state := i.expr.eval()
	if state != asmEvalDone {
		return asmErrorf(i.at, "%s", i.expr.problem())
	}
	i.value = v
	return nil
}

func (i *sizesInsn) sizes() []int {
	code := sizesCode[i.name]
	switch i.name {
	case "nop":
		return []int{1}
	case "load":
		return []int{5}
	}
	return []int{len(code[0]) + 1, len(code[1]) + 4}
}

func (i *sizesInsn) encode(size int) ([]byte, []asmFix, *asmError) {
	if i.name == "nop" {
		return []byte{0x90}, nil, nil
	}
	sizes, width, rtype := i.sizes(), 4, uint32(sizesPC32)
	code := slices.Clone(sizesCode[i.name][1])
	if size < sizes[len(sizes)-1] {
		code, width, rtype = slices.Clone(sizesCode[i.name][0]), 1, sizesPC8
	}
	off := len(code)
	code = append(code, make([]byte, width)...)
	v := i.value
	if i.name != "push" {
		v.n -= int64(width)
		return code, []asmFix{{"", off, rtype, v}}, nil
	}
	if !v.isNumber() {
		if width == 1 {
			return nil, nil, asmErrorf(i.at, "no short form")
		}
		return code, []asmFix{{"", off, sizesAbs32, v}}, nil
	}
	if width == 1 && v.n != int64(int8(v.n)) {
		return nil, nil, asmErrorf(i.at, "too large")
	}
	copy(code[off:], binary.LittleEndian.AppendUint32(nil, uint32(v.n)))
	return code, nil, nil
}

func (sizesAsm) predefined() []string { return nil }

func (sizesAsm) directives() map[string]asmDirective {
	return map[string]asmDirective{".word": integers(2)}
}

func (sizesAsm) dataReloc(size int, pcrel bool) (uint32, bool) {
	if pcrel {
		return sizesPC32, size == 4
	}
	return sizesAbs32, size == 4
}

func (sizesAsm) nops(_ uint64, n int) []byte { return bytes.Repeat([]byte{0x90}, n) }

func (sizesAsm) cfi() *cfiFacts {
	return &cfiFacts{codeAlign: 1, dataAlign: -8, column: 16, cfaReg: 7, cfaOffset: 8, start: []byte{0x90, 1},
		register: func(_ *asmScanner, word string) (int64, bool) { return 7, word == "sp" }}
}

type sizesLink struct{ linkArch }

func (sizesLink) classify(rtype uint32) relocInfo {
	switch rtype {
	case sizesPC8:
		return relocInfo{class: relocPC, size: 1, near: true, code: true}
	case sizesPC32:
		return relocInfo{class: relocPC, size: 4, near: true, code: true}
	}
	return relocInfo{class: relocAbs, size: 4, plain: true, code: true}
}

func (sizesLink) apply(text []byte, off uint64, use relocUse, place, sym uint64) error {
	d := int64(sym + uint64(use.addend) - place)
	switch {
	case use.rtype == sizesPC8 && d == int64(int8(d)):
		text[off] = byte(d)
	case use.rtype == sizesPC32 && d == int64(int32(d)):
		binary.LittleEndian.PutUint32(text[off:], uint32(d))
	case use.rtype == sizesAbs32:
		return errors.New("not one for the assembler")
	default:
		return relocRange(d)
	}
	return nil
}

func withSizes(f func()) {
	withTarget(func(t *target) {
		t.codeAlign, t.mapping = 1, false
		t.asm, t.link = sizesAsm{t.asm}, sizesLink{t.link}
	}, f)
}

// assembleSizes returns the sections of the object of text, nil and the
// messages if there is none.
func assembleSizes(t *testing.T, text string) (*elf.File, string) {
	t.Helper()
	src, bad := newAsmSource("t.s", text+"\n", formatELF)
	if bad != nil {
		t.Fatal(bad.msg)
	}
	object, messages := assembleObject(src, false)
	if object == nil {
		return nil, messages
	}
	f, err := elf.NewFile(bytes.NewReader(object))
	if err != nil {
		t.Fatal(err)
	}
	return f, messages
}

func sectionBytes(t *testing.T, f *elf.File, name string) string {
	t.Helper()
	s := f.Section(name)
	if s == nil {
		return ""
	}
	data, err := s.Data()
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x", data)
}

// relocations returns those of .text: offset, type, name of the symbol, addend.
func relocations(t *testing.T, f *elf.File) string {
	t.Helper()
	s := f.Section(".rela.text")
	if s == nil {
		return ""
	}
	data, err := s.Data()
	if err != nil {
		t.Fatal(err)
	}
	syms, err := f.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for ; len(data) >= 24; data = data[24:] {
		info := binary.LittleEndian.Uint64(data[8:])
		sym := syms[info>>32-1]
		name := sym.Name
		if elf.ST_TYPE(sym.Info) == elf.STT_SECTION {
			name = f.Sections[sym.Section].Name
		}
		out = append(out, fmt.Sprintf("%d:%d:%s%+d", binary.LittleEndian.Uint64(data), uint32(info), name, int64(binary.LittleEndian.Uint64(data[16:]))))
	}
	return strings.Join(out, " ")
}

func TestAsmInsnSizes(t *testing.T) {
	long := func(n int) string { return strings.Repeat("00", n) }
	for _, tt := range []struct{ name, text, code, relocs, data string }{
		{"short", "jmp a; nop; a: bz a", "eb0190" + "74fe", "", ""},
		{"to itself and a number", "a: jmp a; jmp 5; bz -4; jmp 1000", "ebfe" + "eb04" + "74fb" + "e9e4030000", "", ""},
		{"forward, the last that is short", "jmp a; .zero 127; a:", "eb7f" + long(127), "", ""},
		{"forward, the first that is long", "jmp a; .zero 128; a:", "e980000000" + long(128), "", ""},
		{"back, the last that is short", "a: .zero 126; jmp a", long(126) + "eb80", "", ""},
		{"back, the first that is long", "a: .zero 127; jmp a", long(127) + "e97cffffff", "", ""},
		// The second becomes long and takes the first out of reach with it.
		{"one after the other", "jmp a; .zero 125; bz b; a: .zero 128; b:", "e983000000" + long(125) + "0f8480000000" + long(128), "", ""},
		{"an alignment takes the difference", "jmp a; bz b; .p2align 4; a: .zero 128; b:",
			"eb0e" + "0f8488000000" + "9090909090909090" + long(128), "", ""},
		{"unaligned", ".byte 1; jmp a; .byte 2; a: nop", "01" + "eb01" + "02" + "90", "", ""},
		{"undefined", "nop; jmp x; bz x + 3", "90" + "e900000000" + "0f8400000000", "2:2:x-4 8:2:x-1", ""},
		{"in another section", "jmp a; .data; .byte 1; a:", "e900000000", "1:2:.data-3", "01"},
		{"one that can be replaced", ".globl a; a: jmp a", "e900000000", "1:2:a-4", ""},
		{"an operand that needs no relocation", "push 1; push -128; push 128; push x; push x - x", "6a01" + "6a80" + "6880000000" + "6800000000" + "6a00", "10:3:x+0", ""},
		// The difference is 127 when the jump is short, and grows with it.
		{"an operand that changes", "push b - a; a: jmp c; .zero 125; b: .zero 10; c:", "6882000000" + "e987000000" + long(135), "", ""},
		{"distances in data", "a: jmp c; b: .zero 200; c: .data; .long b - a, c - a; .uleb128 c - a; .word 1", "e9c8000000" + long(200), "", "05000000cd000000cd010100"},
		{"a place that moves", "jmp a; .zero 200; a: .data; .long a, a - .", "e9c8000000" + long(200), "", "0000000000000000"},
		{"no instruction", "nop; remark this and that", "90", "", ""},
		{"a pool", "load [7]; nop; load [7]; load [x + 1 - x]", "a10b000000" + "90" + "a105000000" + "a102000000" + "0700" + "0100", "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			withSizes(func() {
				f, messages := assembleSizes(t, tt.text)
				if f == nil || messages != "" {
					t.Fatal(messages)
				}
				if code := sectionBytes(t, f, ".text"); code != tt.code {
					t.Errorf("code %s\nwant %s", code, tt.code)
				}
				if relocs := relocations(t, f); relocs != tt.relocs {
					t.Errorf("relocations %s, want %s", relocs, tt.relocs)
				}
				if data := sectionBytes(t, f, ".data"); data != tt.data {
					t.Errorf("data %s, want %s", data, tt.data)
				}
			})
		})
	}
}

func TestAsmInsnSizesErrors(t *testing.T) {
	for _, tt := range [][2]string{
		{"nop; bork", "t.s:1: error: unknown instruction 'bork'\n"},
		{".bss; bork", "t.s:1: error: an instruction in section '.bss'\n"},
		{"jmp 1f", "t.s:1: error: there is no label '1' after this\n"},
		{"push a * 2", "t.s:1: error: the operands of '*' do not go together: a, 2\n"},
		{"a: jmp a; .if . - a; .endif", "t.s:1: error: the value of '. - a' is not a constant\n"},
	} {
		withSizes(func() {
			if f, messages := assembleSizes(t, tt[0]); f != nil || messages != tt[1] {
				t.Errorf("%s: %q, want %q", tt[0], messages, tt[1])
			}
		})
	}
}

// The tables of .cfi_* count the bytes that the instructions have in the end.
func TestAsmInsnSizesCFI(t *testing.T) {
	withSizes(func() {
		f, messages := assembleSizes(t, ".cfi_startproc; jmp a; .cfi_def_cfa_offset 16; nop; .cfi_offset sp, -16; .zero 200; a: .cfi_endproc")
		if f == nil {
			t.Fatal(messages)
		}
		const (
			common = "14000000" + "00000000" + "01" + "7a5200" + "01" + "78" + "10" + "01" + "1b" + "0c0708" + "9001" + "0000"
			entry  = "14000000" + "1c000000" + "00000000" + "ce000000" + "00" + "45" + "0e10" + "41" + "8702"
		)
		if got := sectionBytes(t, f, ".eh_frame"); !strings.HasPrefix(got, common+entry) {
			t.Errorf("%s\nwant %s", got, common+entry)
		}
	})
}

// An asm statement of C has its size at once, so that its instructions have
// their longest.
func TestAsmInsnSizesInC(t *testing.T) {
	withSizes(func() {
		text := func(s string) *asmText { return &asmText{template: s, pieces: []asmPiece{{text: s, operand: -1}}} }
		u := newAsmUnit([]*asmText{text("jmp 1f\nnop\n1:")})
		for i, want := range []uint64{6, 1} {
			if size := u.statement(&IRFunc{}, &Quad{}, text([]string{"jmp 1f\nnop\n1:", "nop"}[i]), uint64(3+6*i)); size != want {
				t.Errorf("statement %d has %d bytes, want %d", i, size, want)
			}
		}
		if u.collect(); len(u.errs) > 0 {
			t.Error(u.errs)
		}
		u.a.finish()
		code := u.a.sections[0].out.data
		if want := []byte{0xEB, 1, 0x90, 0xE9, 1, 0, 0, 0, 0x90, 0x90}; !bytes.Equal(code, want) {
			t.Errorf("%x, want %x", code, want)
		}
	})
}
