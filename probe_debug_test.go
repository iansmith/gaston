package main

import (
	"bytes"
	"debug/dwarf"
	"debug/elf"
	"fmt"
	"io"
	"testing"
)

// probe_debug_test.go: the debug information of a target whose instructions are
// of any length, with another register for the frame and another rule for where
// a function begins. What a neutral file takes for granted of arm64, as 4 bytes
// for an instruction or X29 and X30, is wrong here.

// noteFuncs adds what codeInput.record asks for.
func (g *probeGen) noteFuncs(res *codeResult) {
	for _, fn := range g.in.funcs {
		label := funcLabel(fn.Name)
		made := codeFunc{fn: fn, start: int(res.labels[label]), end: int(res.ends[label]),
			steps: frameSteps{{at: 2, code: cfiDefCFA(probeSP, 16)}}}
		if fn.Debug != nil {
			made.lines = []codeLine{{at: made.start, linePos: fn.Debug.decl}, {at: made.start + 3, linePos: fn.Debug.decl, body: true}}
			fr := buildFrame(fn)
			fn.Debug.placeVars(fn, fr, nil, made.end, -fr.frameSize)
		}
		res.funcs = append(res.funcs, made)
	}
}

const probeDebugged = `void __probe_exit(int);
int counter = 5;
static _Thread_local int here;
int add(int a, int b) { return a + b; }
__attribute__((section("aside"))) int odd(void) { return add(counter, 2); }
int main(void) { here = 1; return odd(); }
void _start(void) { __probe_exit(main()); }
`

func TestProbeDebug(t *testing.T) {
	withProbe(func() {
		b := &probeBench{t, t.TempDir()}
		out := b.path("prog")
		if err := b.probe("-g", "-nostdlib", "-o", out, b.write("prog.c", probeDebugged)); err != nil {
			t.Fatal(err)
		}
		m, err := runProbe(out)
		if err := exits(m, err, 7); err != nil {
			t.Fatal(err)
		}
		f, err := elf.NewFile(bytes.NewReader(b.read("prog")))
		if err != nil {
			t.Fatal(err)
		}
		syms, err := f.Symbols()
		if err != nil {
			t.Fatal(err)
		}
		at := map[string]elf.Symbol{}
		for _, s := range syms {
			at[s.Name] = s
		}
		d, err := f.DWARF()
		if err != nil {
			t.Fatal(err)
		}
		found := ""
		for r := d.Reader(); ; {
			e, err := r.Next()
			if err != nil {
				t.Fatal(err)
			}
			if e == nil {
				break
			}
			name, _ := e.Val(dwarf.AttrName).(string)
			switch e.Tag {
			case dwarf.TagCompileUnit:
				lines, err := d.LineReader(e)
				if err != nil {
					t.Fatal(err)
				}
				for {
					var l dwarf.LineEntry
					if err := lines.Next(&l); err == io.EOF {
						break
					} else if err != nil {
						t.Fatal(err)
					}
					if l.PrologueEnd {
						found += fmt.Sprint(" ", l.Line)
					}
				}
			case dwarf.TagSubprogram:
				low, _ := e.Val(dwarf.AttrLowpc).(uint64)
				size, _ := e.Val(dwarf.AttrHighpc).(int64)
				if s := at[name]; low != s.Value || uint64(size) != s.Size || size == 0 {
					t.Errorf("%s: at %#x with %d bytes, and the symbol at %#x with %d", name, low, size, s.Value, s.Size)
				}
				if base, _ := e.Val(dwarf.AttrFrameBase).([]byte); !bytes.Equal(base, dwBreg(probeFP, 0)) {
					t.Errorf("%s: the frame base is %x", name, base)
				}
				found += " " + name
			case dwarf.TagFormalParameter:
				loc, _ := e.Val(dwarf.AttrLocation).([]byte)
				if name == "a" || name == "b" {
					// Top-of-frame target: parameters sit below FP (negative SLEB128 after DW_OP_fbreg).
					if len(loc) < 2 || loc[0] != dwOpFbreg || loc[len(loc)-1]&0x40 == 0 {
						t.Errorf("param %s: location = %x, want negative DW_OP_fbreg offset", name, loc)
					}
				}
			case dwarf.TagVariable:
				if loc, _ := e.Val(dwarf.AttrLocation).([]byte); name == "counter" && (len(loc) != 9 || f.ByteOrder.Uint64(loc[1:]) != at[name].Value) {
					t.Errorf("counter: the place is %x, and the symbol at %#x", loc, at[name].Value)
				}
			}
		}
		if want := " 4 6 7 5 add main _start odd"; found != want {
			t.Errorf("lines and functions:%s, want%s", found, want)
		}
		frames, err := f.Section(".debug_frame").Data()
		if err != nil {
			t.Fatal(err)
		}
		// The version, the sizes, the units 1 and -8, the return address in
		// column 8, the CFA 8 above the stack pointer, and where that address is.
		want := []byte{4, 0, 8, 0, 1, 0x78, 8, cfaDefCFA, probeSP, 8, 0x80 | 8, 1}
		if got := frames[8 : 8+len(want)]; !bytes.Equal(got, want) {
			t.Errorf("the common entry of .debug_frame is %x, want %x", got, want)
		}
		if n := f.ByteOrder.Uint32(frames); (n+4)%8 != 0 {
			t.Errorf("the common entry has %d bytes", n+4)
		}

		// Assembly -g (.insn calls beginCode/noteLine) and -Wl,-S debug stripping.
		asmObj := b.path("a.o")
		if err := b.probe("-g", "-c", "-o", asmObj, b.write("a.s", ".text\n.globl leaf\n.type leaf, %function\nleaf:\n.insn 0\n.size leaf, .-leaf\n")); err != nil {
			t.Fatal(err)
		}
		af, err := elf.NewFile(bytes.NewReader(b.read("a.o")))
		if err != nil {
			t.Fatal(err)
		}
		if af.Section(".debug_line") == nil || af.Section(".debug_info") == nil {
			t.Errorf("probe asm -g missing debug sections")
		}
		stripped := b.path("stripped")
		if err := b.probe("-g", "-Wl,-S", "-nostdlib", "-o", stripped, b.path("prog.c")); err != nil {
			t.Fatal(err)
		}
		sf, err := elf.NewFile(bytes.NewReader(b.read("stripped")))
		if err != nil {
			t.Fatal(err)
		}
		if sf.Section(".debug_info") != nil || sf.Section(".debug_line") != nil {
			t.Errorf("probe -Wl,-S kept debug sections")
		}
	})
}
