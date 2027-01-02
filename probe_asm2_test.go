package main

import (
	"debug/elf"
	"encoding/binary"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// probe_asm2_test.go: what GNU as does not do the same way on every machine
// (asmSyntax, target.sectionTypes), with the small machine of asmsizes_test.go
// and with the probe. What the cases want of x86-64 is what GNU as 2.42 does.

// x86Syntax is the text of x86-64, as far as gaston has it.
var x86Syntax = asmSyntax{
	comment: "#", statementComment: "/", alignBytes: true, absolute: true, alternatives: true,
	operator: func(name string, size int, pcrel bool) (uint32, bool) {
		switch {
		case name == "plt" && size == 4 && !pcrel:
			return sizesPC32, true
		case name == "tpoff" && size == 8 && !pcrel:
			return sizesTPOff64, true
		case name == "gotpcrel" && size == 4:
			return sizesGOT32, true
		}
		return 0, false
	},
	options: []string{"--64", "-mtune="},
}

const (
	sizesTPOff64 = iota + 100
	sizesGOT32
)

// prefixAsm has the prefix {long}, for the longest form of what follows.
type prefixAsm struct{ sizesAsm }

type longInsn struct{ asmInsn }

func (i longInsn) sizes() []int { s := i.asmInsn.sizes(); return s[len(s)-1:] }

func (p prefixAsm) instruction(s *asmScanner, at int, name string) (asmInsn, *asmError) {
	if name != "{long}" {
		return p.sizesAsm.instruction(s, at, name)
	}
	s.skip()
	at = s.pos
	insn, err := p.sizesAsm.instruction(s, at, s.word())
	if err != nil {
		return nil, err
	}
	return longInsn{insn}, nil
}

type syntaxLink struct{ sizesLink }

func (l syntaxLink) classify(rtype uint32) relocInfo {
	switch rtype {
	case sizesTPOff64:
		return relocInfo{class: relocAbs, size: 8, thread: true}
	case sizesGOT32:
		return relocInfo{class: relocPC, size: 4}
	}
	return l.sizesLink.classify(rtype)
}

func withSyntax(syntax asmSyntax, f func()) {
	withSizes(func() {
		tgt.asm, tgt.link, tgt.syntax = prefixAsm{}, syntaxLink{}, syntax
		tgt.sectionTypes = map[string]elf.SectionType{"unwind": 0x70000001}
		f()
	})
}

// syntaxRelocs returns the relocations for a section: offset, type, name of the
// symbol or section if there is one, addend.
func syntaxRelocs(t *testing.T, f *elf.File, section string) string {
	t.Helper()
	s := f.Section(".rela" + section)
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
		info, name := binary.LittleEndian.Uint64(data[8:]), ""
		if n := info >> 32; n > 0 {
			if name = syms[n-1].Name; elf.ST_TYPE(syms[n-1].Info) == elf.STT_SECTION {
				name = f.Sections[syms[n-1].Section].Name
			}
		}
		out = append(out, fmt.Sprintf("%d:%d:%s%+d", binary.LittleEndian.Uint64(data), uint32(info), name, int64(binary.LittleEndian.Uint64(data[16:]))))
	}
	return strings.Join(out, " ")
}

func TestAsmSyntax(t *testing.T) {
	hash, slashes := asmSyntax{comment: "#"}, asmSyntax{slashes: true}
	x86 := x86Syntax
	for _, tt := range []struct {
		name         string
		syntax       asmSyntax
		text         string
		code, relocs string
		failed       string
	}{
		{"# anywhere", hash, "f: nop # done; nop\nnop#x\n# all\n nop ; # \"a\n nop /* # */; nop", "9090909090", "", ""},
		{"# in quotes", hash, ".ascii \"a#b\" # \"c\n.byte '#', 1 # '", "61236223" + "01", "", ""},
		{"# in a macro", hash, ".macro m x # it's one\nnop # \\x\n.endm\nm 1 # two\n.if 0 # no\nx\n.endif # y", "90", "", ""},
		{"no / of riscv64", hash, "/ x", "", "", "t.s:1: error: unexpected '/'"},
		{"no // of riscv64", hash, "nop // x", "", "", "t.s:1: error: unexpected '/'"},
		{"/ of x86-64", x86, "/ x ; nop\nnop; / x\n// x\n/* x */ nop\n.byte 6 / 2 # / 3", "9090" + "03", "", ""},
		{"/ within a statement of x86-64", x86, "nop / x", "", "", "t.s:1: error: unexpected '/'"},
		{"a place of the preprocessor", hash, "# 12 \"x.c\"\nfoo # 40 \"y.c\"\nfoo", "", "", "x.c:12: error: unknown instruction 'foo'\nx.c:13: error: unknown instruction 'foo'"},
		{"//", slashes, "nop // x\n// x ; nop\n# x\nnop /* // */; nop", "909090", "", ""},
		{"no # within a statement", slashes, "nop # x", "", "", "t.s:1: error: unexpected '#'"},
		{"# at the start for every target", asmSyntax{}, "# x\nnop; # x\nnop /* x */", "9090", "", ""},
		{"no // unless the target says so", asmSyntax{}, "nop // x", "", "", "t.s:1: error: unexpected '/'"},

		{".align in bytes", x86, ".byte 1; .align 8; .byte 2; .p2align 2; .balign 4", "01" + strings.Repeat("90", 7) + "02" + "909090", "", ""},
		{".align in bytes with a fill", x86, ".byte 1; .align 4, 7", "01070707", "", ""},
		{".align in bytes, not a power", x86, ".align 3", "", "", "t.s:1: error: alignment not a power of 2, or too large: 3"},
		{".align as a power", hash, ".byte 1; .align 3", "01" + strings.Repeat("90", 7), "", ""},

		{"a number is an address", x86, "jmp 0x10; a: jmp a", "e900000000" + "ebfe", "1:2:+12", ""},
		{"a number is a distance", hash, "jmp 0x10", "eb0f", "", ""},

		{"a prefix", x86, "f: {long} jmp f; {LONG}jmp f; jmp f", "e9fbffffff" + "e9f6ffffff" + "ebf4", "", ""},
		{"an unknown prefix", x86, "nop; {short} nop", "", "", "t.s:1: error: unknown instruction '{short}'"},
		{"a prefix without an end", x86, "{long jmp f", "", "", "t.s:1: error: unexpected '{'"},
		{"a prefix that is skipped", x86, ".if 0; {long} jmp f; {; .endif; nop", "90", "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			withSyntax(tt.syntax, func() {
				f, messages := assembleSizes(t, tt.text)
				if messages = strings.TrimSpace(messages); messages != tt.failed || f == nil != (tt.failed != "") {
					t.Fatalf("messages %q, want %q", messages, tt.failed)
				}
				if f == nil {
					return
				}
				if code := sectionBytes(t, f, ".text"); code != tt.code {
					t.Errorf("code %s, want %s", code, tt.code)
				}
				if relocs := syntaxRelocs(t, f, ".text"); relocs != tt.relocs {
					t.Errorf("relocations %s, want %s", relocs, tt.relocs)
				}
			})
		})
	}
}

func TestAsmDataOperators(t *testing.T) {
	for _, tt := range []struct{ name, text, data, relocs, failed string }{
		{"of a symbol", ".long f@plt, f@plt + 4, 4 + f@PLT, f @plt, 7", strings.Repeat("00", 16) + "07000000",
			"0:2:f+0 4:2:f+4 8:2:f+4 12:2:f+0", ""},
		{"behind the number", ".long f+4@plt", "00000000", "0:2:f+4", ""},
		{"in 8 bytes", ".quad v@tpoff, 1", "0000000000000000" + "0100000000000000", "0:100:v+0", ""},
		{"the distance", ".long 0, f@gotpcrel, f@gotpcrel - .", strings.Repeat("00", 12), "4:101:f+0 8:101:f+0", ""},
		{"of a label of another section", ".long a@gotpcrel; .text; nop; a:", "00000000", "0:101:.text+1", ""},
		// The assembler applies this one, whose value is a distance.
		{"of a label here", ".long 1; .long a@plt; a:", "01000000" + "04000000", "", ""},
		{"in a macro", ".macro m x; .long \\x; .endm; m f@plt", "00000000", "0:2:f+0", ""},
		{"no such one", ".long f@bogus", "", "", "t.s:1: error: there is no relocation for the value of 'f' with '@bogus' in 4 bytes"},
		{"another size", ".byte f@plt", "", "", "t.s:1: error: there is no relocation for the value of 'f' with '@plt' in 1 bytes"},
		{"not of a distance", ".long f@plt - .", "", "", "with '@plt' in 4 bytes"},
		{"of a number", ".long 5@plt", "", "", "t.s:1: error: '@plt' of a number"},
		{"two", ".long f@plt@plt", "", "", "t.s:1: error: unexpected '@'"},
		{"of two symbols", ".long f@plt + g@plt", "", "", "t.s:1: error: unexpected '@'"},
		{"no name", ".long f@", "", "", "t.s:1: error: an operand is missing"},
		{"not where no relocation can be", ".zero f@plt", "", "", "t.s:1: error: unexpected '@'"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			withSyntax(x86Syntax, func() {
				f, messages := assembleSizes(t, ".data; "+tt.text)
				if tt.failed != "" {
					if f != nil || !strings.Contains(messages, tt.failed) {
						t.Errorf("messages %q, want %q", messages, tt.failed)
					}
					return
				}
				if f == nil || messages != "" {
					t.Fatal(messages)
				}
				if data := sectionBytes(t, f, ".data"); data != tt.data {
					t.Errorf("data %s, want %s", data, tt.data)
				}
				if relocs := syntaxRelocs(t, f, ".data"); relocs != tt.relocs {
					t.Errorf("relocations %s, want %s", relocs, tt.relocs)
				}
			})
		})
	}
	withSyntax(x86Syntax, func() {
		f, messages := assembleSizes(t, ".data; .quad v@tpoff")
		if f == nil {
			t.Fatal(messages)
		}
		if syms, err := f.Symbols(); err != nil || !slices.ContainsFunc(syms, func(s elf.Symbol) bool { return s.Name == "v" && elf.ST_TYPE(s.Info) == elf.STT_TLS }) {
			t.Errorf("v is not thread-local: %v %v", syms, err)
		}
	})
	withSyntax(asmSyntax{}, func() {
		if _, messages := assembleSizes(t, ".data; .long f@plt"); !strings.Contains(messages, "unexpected '@'") {
			t.Errorf("without operators: %q", messages)
		}
	})
}

func TestAsmSectionTypes(t *testing.T) {
	const text = ".section .eh_frame,\"a\",@unwind; .long 1; .section .x,\"a\",%unwind; .section .y,\"a\",@progbits"
	withSyntax(x86Syntax, func() {
		f, messages := assembleSizes(t, text)
		if f == nil {
			t.Fatal(messages)
		}
		for name, want := range map[string]elf.SectionType{".eh_frame": 0x70000001, ".x": 0x70000001, ".y": elf.SHT_PROGBITS} {
			if s := f.Section(name); s == nil || s.Type != want {
				t.Errorf("%s: %+v, want the type %v", name, s, want)
			}
		}
	})
	src, bad := newAsmSource("t.s", text+"\n", formatELF)
	if bad != nil {
		t.Fatal(bad.msg)
	}
	if out, messages := assembleObject(src, false); out != nil || !strings.Contains(messages, "unknown section type 'unwind'") {
		t.Errorf("%s: %q", tgt.name, messages)
	}
}

func TestAsmAlternatives(t *testing.T) {
	write := func(template string) string {
		pieces, err := asmPieces(template, "7", 2, func(string) int { return -1 })
		if err != nil {
			return fmt.Sprintf("%d: %s", err.pos, err.msg)
		}
		text := ""
		for _, p := range pieces {
			if text += p.text; p.operand >= 0 {
				text += fmt.Sprintf("<%d>", p.operand)
			}
		}
		return text
	}
	// The texts are those that gcc -masm=att makes of them.
	for template, want := range map[string]string{
		"{ret|sys 0}":                  "ret",
		"{mov %0, %1|xchg %1, %0} #%=": "mov <0>, <1> #7",
		"a{b|c}d{|e}f{g}h{i|}":         "abdfghi",
		"{a|b|c}{|b|c}.":               "a.",
		"%{evex%} %| %%":               "{evex} | %",
		"{%{a%}|%}b%|}c":               "{a}c",
		"a|b}":                         "a|b}",
		"{a|%9 %q}":                    "a", // gcc does not look at it
		"x{a{b|c}":                     "3: alternatives in alternatives",
		"x{a":                          "1: the alternatives have no end",
		"x{a|b":                        "1: the alternatives have no end",
		"x{a|b%":                       "1: the alternatives have no end",
	} {
		withTarget(func(t *target) { t.syntax.alternatives = true }, func() {
			if got := write(template); got != want {
				t.Errorf("%q: %q, want %q", template, got, want)
			}
		})
	}
	for template, want := range map[string]string{"{a|b} %0": "{a|b} <0>", "%{a": "0: '%{' is not an operand"} {
		if got := write(template); got != want {
			t.Errorf("%s: %q: %q, want %q", tgt.name, template, got, want)
		}
	}
}

func TestAsmTargetOptions(t *testing.T) {
	check := func(arg string, want bool) {
		if err := assemblerOptions([]string{arg}); (err == nil) != want {
			t.Errorf("%s: -Wa,%s: %v", tgt.name, arg, err)
		}
	}
	for _, arg := range []string{"--64", "-EL", "-mabi=lp64", "-mlittle-endian", "-march=armv8-a", "-mcpu=x", "-k"} {
		check(arg, true)
	}
	check("-mtune=x", false)
	check("-mabi=lp64x", false)
	withSyntax(x86Syntax, func() {
		check("--64", true)
		check("-mtune=x", true)
		check("-k", true)
		check("-EL", false)
		check("-march=armv8-a", false)
	})
}

// TestProbeSyntax: whole files for a probe that has what x86-64 has.
func TestProbeSyntax(t *testing.T) {
	withProbe(func() {
		with := *probeTarget
		with.syntax = x86Syntax
		with.syntax.operator = func(name string, size int, _ bool) (uint32, bool) {
			return map[string]uint32{"plt": rProbePLT32, "tpoff": rProbeTPOff32}[name], size == 4 && (name == "plt" || name == "tpoff")
		}
		with.sectionTypes = map[string]elf.SectionType{"unwind": 0x70000001}
		targets[len(targets)-1], tgt = &with, &with
		b := &probeBench{t, t.TempDir()}
		object := func(name, src string) *elf.File {
			t.Helper()
			out := filepath.Join(b.TempDir(), "out.o")
			if err := b.probe("-c", b.write(name, src), "-o", out); err != nil {
				t.Fatalf("%s: %v", src, err)
			}
			f, err := elf.Open(out)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { f.Close() })
			return f
		}
		code := func(name, src string) string { t.Helper(); return sectionBytes(t, object(name, src), ".text") }
		ret := code("x.s", "f: ret\n")
		for _, name := range []string{"x.s", "x.S"} {
			if got := code(name, "f: ret # done\n"); got != ret || got == "" {
				t.Errorf("%s: %s, want %s", name, got, ret)
			}
		}
		f := object("x.s", ".section .eh_frame,\"a\",@unwind\n.long 0\n.data\n.long f@plt, v@tpoff\n")
		if s := f.Section(".eh_frame"); s == nil || s.Type != 0x70000001 {
			t.Errorf(".eh_frame: %+v", s)
		}
		if got, want := syntaxRelocs(t, f, ".data"), fmt.Sprintf("0:%d:f+0 4:%d:v+0", rProbePLT32, rProbeTPOff32); got != want {
			t.Errorf("relocations %s, want %s", got, want)
		}
		const c = "int main(void) { __asm__(\"%s\" : : ); return 0; }\n"
		if got, want := code("x.c", fmt.Sprintf(c, "{ret|sys 0}")), code("x.c", fmt.Sprintf(c, "ret")); got != want || got == code("x.c", fmt.Sprintf(c, "sys 0")) {
			t.Errorf("the alternatives make %s, want %s", got, want)
		}
		// As with gcc the braces of an asm without operands are text.
		if err := b.probe("-c", b.write("y.c", "int main(void) { __asm__(\"{ret|sys 0}\"); return 0; }\n"), "-o", b.path("y.o")); err == nil || !strings.Contains(err.Error(), "unknown instruction '{ret|sys 0}'") {
			t.Errorf("without operands: %v", err)
		}
	})
}
