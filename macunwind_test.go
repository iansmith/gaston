package main

import (
	"bytes"
	"debug/macho"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
)

// macunwind_test.go: the tables for the unwinder of macOS (GAST-160).
//
// On any host the tests read the tables with a reader of their own, as the
// unwinder of a Mac reads them: the two sections of an object file, which
// are compared with the frame that the code of each function sets up at
// every instruction, and the table of a program, in which every function of
// every object file is looked up. On a Mac the unwinder itself is asked: for
// the stack, by a program and by the system when the program dies, by lldb
// at the first instruction and at the ret of a function, and to carry an
// exception of C++ through the frames of C.

// ── reading __eh_frame ───────────────────────────────────────────────────────

// ehRecord is an entry of __eh_frame that is of a function, with what the
// entry that it shares with others says.
type ehRecord struct {
	at          uint64 // in the section
	begin, size uint64 // of the function: its address and its length
	lsda        uint64 // the address of the table of its handlers, 0 if it has none
	routine     uint64 // where the address of the routine for its handlers is, 0 for none
	first, own  []byte // the instructions of the shared entry, and its own
	dataAlign   int64  // what a place in the frame is counted in
}

// ehShared is what a shared entry (a CIE) says.
type ehShared struct {
	ehRecord
	begins, lsdas byte // how the entries write the two addresses
	hasLSDA       bool
}

// ehReader reads the numbers of an entry one after the other.
type ehReader struct {
	data []byte
	addr uint64 // of data[0]
	at   int
	err  error
}

func (r *ehReader) take(n int) []byte {
	if r.err != nil || n < 0 || r.at+n > len(r.data) {
		if r.err == nil {
			r.err = fmt.Errorf("at %#x: cut short", r.at)
		}
		return make([]byte, max(n, 1))
	}
	r.at += n
	return r.data[r.at-n : r.at]
}

// leb reads a number of DWARF's variable length, signed or not.
func (r *ehReader) leb(signed bool) int64 {
	var v int64
	for shift := 0; ; shift += 7 {
		b := r.take(1)[0]
		v |= int64(b&0x7f) << shift
		if b&0x80 == 0 {
			if signed && b&0x40 != 0 && shift+7 < 64 {
				v |= -1 << (shift + 7)
			}
			return v
		}
		if shift > 63 {
			r.err = fmt.Errorf("at %#x: a number without end", r.at)
			return 0
		}
	}
}

// pointer reads an address that is written as enc says. An address that is
// to be read from another place (0x80) is given as that place.
func (r *ehReader) pointer(enc byte) uint64 {
	here := r.addr + uint64(r.at)
	var v uint64
	switch enc & 0x0f {
	case 0x00, 0x04, 0x0c:
		v = binary.LittleEndian.Uint64(r.take(8))
	case 0x03:
		v = uint64(binary.LittleEndian.Uint32(r.take(4)))
	case 0x0b:
		v = uint64(int64(int32(binary.LittleEndian.Uint32(r.take(4)))))
	default:
		r.err = fmt.Errorf("at %#x: an address written in the way %#x", r.at, enc)
	}
	if enc&0x70 == 0x10 && v != 0 {
		v += here
	}
	return v
}

// readFrames reads __eh_frame: data is the section with its references set,
// and addr is where it is.
func readFrames(data []byte, addr uint64) ([]ehRecord, error) {
	shared := map[int]*ehShared{}
	var records []ehRecord
	for at := 0; at+8 <= len(data); {
		n := int(binary.LittleEndian.Uint32(data[at:]))
		if n == 0 {
			break
		}
		if n < 4 || at+4+n > len(data) {
			return nil, fmt.Errorf("at %#x: an entry of %d bytes in a section of %d", at, n, len(data))
		}
		r := &ehReader{data: data[:at+4+n], addr: addr, at: at + 8}
		back := int(binary.LittleEndian.Uint32(data[at+4:]))
		if back == 0 {
			c := &ehShared{}
			version := r.take(1)[0]
			letters := ""
			for b := r.take(1)[0]; b != 0 && r.err == nil; b = r.take(1)[0] {
				letters += string(b)
			}
			r.leb(false) // what a place in the code is counted in
			c.dataAlign = r.leb(true)
			if version == 1 {
				r.take(1)
			} else {
				r.leb(false)
			}
			if !strings.HasPrefix(letters, "z") {
				return nil, fmt.Errorf("at %#x: a shared entry with the letters %q", at, letters)
			}
			end := int(r.leb(false))
			end += r.at
			for _, l := range letters[1:] {
				switch l {
				case 'P':
					enc := r.take(1)[0]
					c.routine = r.pointer(enc)
				case 'L':
					c.lsdas, c.hasLSDA = r.take(1)[0], true
				case 'R':
					c.begins = r.take(1)[0]
				case 'S', 'B':
				default:
					return nil, fmt.Errorf("at %#x: a shared entry with the letters %q", at, letters)
				}
			}
			if r.err != nil || end > len(r.data) {
				return nil, fmt.Errorf("at %#x: a shared entry that is cut short (%v)", at, r.err)
			}
			c.first = r.data[end:]
			shared[at] = c
		} else {
			c := shared[at+4-back]
			if c == nil {
				return nil, fmt.Errorf("at %#x: the entry of a function refers to no shared one", at)
			}
			e := c.ehRecord
			e.at = uint64(at)
			e.begin = r.pointer(c.begins)
			e.size = r.pointer(c.begins & 0x0f)
			end := int(r.leb(false))
			end += r.at
			if c.hasLSDA {
				e.lsda = r.pointer(c.lsdas)
			}
			if r.err != nil || end > len(r.data) {
				return nil, fmt.Errorf("at %#x: the entry of a function is cut short (%v)", at, r.err)
			}
			e.own = r.data[end:]
			records = append(records, e)
		}
		at += 4 + n
	}
	return records, nil
}

// frameRule runs the call frame instructions of a function to where it has
// run for pc bytes, and says where the caller's stack pointer (the CFA) and
// the registers of the caller are then, as frameOfCode says it.
func frameRule(e ehRecord, pc uint64) (string, error) {
	cfa := "nothing"
	saved := map[int64]string{}
	at := func(off int64) string { return fmt.Sprintf("CFA%+d", off) }
	// What an expression computes, where it is one that gaston writes:
	// a register and a number, and what is in memory there.
	expression := func(b []byte) string {
		r := &ehReader{data: b}
		if len(b) > 0 && b[0] >= dwOpBreg0 && b[0] < dwOpBreg0+32 {
			reg := int(b[0] - dwOpBreg0)
			r.take(1)
			off := r.leb(true)
			switch rest := b[r.at:]; {
			case len(rest) == 0:
				return fmt.Sprintf("x%d%+d", reg, off)
			case len(rest) == 1 && rest[0] == dwOpDeref:
				return fmt.Sprintf("[x%d%+d]", reg, off)
			}
		}
		return fmt.Sprintf("% x", b)
	}
	type snap struct {
		cfa   string
		saved map[int64]string
	}
	copySaved := func() map[int64]string {
		m := make(map[int64]string, len(saved))
		for k, v := range saved {
			m[k] = v
		}
		return m
	}
	var stack []snap
	var where uint64
run:
	for _, code := range [][]byte{e.first, e.own} {
		r := &ehReader{data: code}
		for r.at < len(code) && r.err == nil {
			op := r.take(1)[0]
			advance := uint64(0)
			switch {
			case op&0xc0 == 0x40:
				advance = uint64(op & 0x3f)
			case op == cfaAdvance1:
				advance = uint64(r.take(1)[0])
			case op == cfaAdvance1+1:
				advance = uint64(binary.LittleEndian.Uint16(r.take(2)))
			case op == cfaAdvance1+2:
				advance = uint64(binary.LittleEndian.Uint32(r.take(4)))
			case op == cfaNop:
			case op&0xc0 == 0x80:
				saved[int64(op&0x3f)] = at(r.leb(false) * e.dataAlign)
			case op&0xc0 == 0xc0:
				delete(saved, int64(op&0x3f))
			case op == cfaOffsetExtended:
				reg := r.leb(false)
				saved[reg] = at(r.leb(false) * e.dataAlign)
			case op == cfaOffsetSF:
				reg := r.leb(false)
				saved[reg] = at(r.leb(true) * e.dataAlign)
			case op == cfaRestoreExt:
				delete(saved, r.leb(false))
			case op == cfaRemember:
				stack = append(stack, snap{cfa, copySaved()})
			case op == cfaRestoreState:
				if len(stack) == 0 {
					return "", fmt.Errorf("DW_CFA_restore_state with nothing remembered")
				}
				s := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				cfa, saved = s.cfa, s.saved
			case op == cfaDefCFA:
				reg := r.leb(false)
				cfa = fmt.Sprintf("x%d%+d", reg, r.leb(false))
			case op == cfaDefCFAExpression:
				cfa = expression(r.take(int(r.leb(false))))
			case op == cfaExpression:
				reg := r.leb(false)
				saved[reg] = expression(r.take(int(r.leb(false))))
			default:
				return "", fmt.Errorf("the instruction %#x is not one that the test reads", op)
			}
			// What follows an advance holds from there on, and the
			// function is not there yet.
			if where += advance; where > pc {
				break run
			}
		}
		if r.err != nil {
			return "", r.err
		}
	}
	return frameWords(cfa, saved), nil
}

// frameWords puts a frame into the words that the tests compare.
func frameWords(cfa string, saved map[int64]string) string {
	words := "CFA = " + cfa
	regs := make([]int64, 0, len(saved))
	for reg := range saved {
		regs = append(regs, reg)
	}
	slices.Sort(regs)
	for _, reg := range regs {
		if reg >= 64 {
			words += fmt.Sprintf("; d%d at %s", reg-64, saved[reg])
		} else {
			words += fmt.Sprintf("; x%d at %s", reg, saved[reg])
		}
	}
	return words
}

// frameAtEntry is the frame of every function before it has run: the stack
// pointer is the caller's, and nothing is saved.
const frameAtEntry = "CFA = x31+0"

// frameOfCode reads the code with which a function of gaston's begins, and
// says what frame it sets up and how many bytes of code do it: the test's
// own reading of emitPrologue, to hold against what the tables say.
func frameOfCode(code []byte) (frame string, prologue uint64, err error) {
	const (
		movX16SP    = 0x910003f0
		movX17SP    = 0x910003f1
		subSP       = 0xd10003ff // sub sp, sp, #0
		subSPMask   = 0xff8003ff
		andSPX17    = 0x9240023f // and sp, x17, #...: the bits that say the mask are left out
		andSPMask   = 0xffc003ff
		stpRecord   = 0xa9007bfd // stp x29, x30, [sp]
		movX29SP    = 0x910003fd
		strX16SP    = 0xf90003f0 // str x16, [sp, #0]
		strX16Mask  = 0xffc003ff
		shiftedBy12 = 1 << 22
	)
	at := 0
	next := func() uint32 {
		if at+4 > len(code) {
			if err == nil {
				err = fmt.Errorf("the code ends in its prologue")
			}
			return 0
		}
		at += 4
		return binary.LittleEndian.Uint32(code[at-4:])
	}
	expect := func(want, mask uint32, what string) uint32 {
		got := next()
		if got&mask != want && err == nil {
			err = fmt.Errorf("the instruction at %#x is %#08x, want %s", at-4, got, what)
		}
		return got
	}
	aligned := len(code) >= 4 && binary.LittleEndian.Uint32(code) == movX16SP
	if aligned {
		at = 4
	}
	size := int64(0)
	for at+4 <= len(code) && binary.LittleEndian.Uint32(code[at:])&subSPMask == subSP {
		w := next()
		n := int64(w >> 10 & 0xfff)
		if w&shiftedBy12 != 0 {
			n <<= 12
		}
		size += n
	}
	if aligned {
		expect(movX17SP, ^uint32(0), "mov x17, sp")
		expect(andSPX17, andSPMask, "and sp, x17, #...")
	}
	expect(stpRecord, ^uint32(0), "stp x29, x30, [sp]")
	expect(movX29SP, ^uint32(0), "mov x29, sp")
	if !aligned {
		return frameWords(fmt.Sprintf("x29%+d", size), map[int64]string{29: fmt.Sprintf("CFA%+d", -size), 30: fmt.Sprintf("CFA%+d", 8-size)}), uint64(at), err
	}
	slot := int64(expect(strX16SP, strX16Mask, "str x16, [sp, #...]")>>10&0xfff) * 8
	return frameWords(fmt.Sprintf("[x29%+d]", slot), map[int64]string{29: "x29+0", 30: "x29+8"}), uint64(at), err
}

// frameSaidByCode is where the caller's stack pointer, X29 and X30 are when
// the function has run for pc bytes, read from the instructions themselves.
func frameSaidByCode(code []byte, pc uint64) (string, error) {
	if pc%4 != 0 || pc > uint64(len(code)) {
		return "", fmt.Errorf("pc %#x is not in the function of %#x bytes", pc, len(code))
	}
	const (
		subSP     = 0xd10003ff
		subSPMask = 0xff8003ff
		addSP     = 0x910003ff
		addSPMask = 0xff8003ff
		stpRec    = 0xa9007bfd
		ldpRec    = 0xa9407bfd
		movFPSP   = 0x910003fd
		movSPFP   = 0x910003bf
		movX16SP  = 0x910003f0
		movX17SP  = 0x910003f1
		movSPX16  = 0x9100021f
		andSP     = 0x9240023f
		andSPMask = 0xffc003ff
		strX16    = 0xf90003f0
		strMask   = 0xffc003ff
		ldrX16    = 0xf94003f0
		ldrMask   = 0xffc003ff
		ret       = 0xd65f03c0
		movX17    = 0xd2800011 // MOVZ X17, #0; the wide form of a large SP change
		addSPX17  = 0x8b3163ff // ADD SP, SP, X17
		subSPX17  = 0xcb3163ff // SUB SP, SP, X17
	)
	word := func(off int) uint32 {
		if off+4 > len(code) {
			return 0
		}
		return binary.LittleEndian.Uint32(code[off:])
	}
	imm12 := func(w uint32) int64 {
		n := int64(w >> 10 & 0xfff)
		if w&(1<<22) != 0 {
			n <<= 12
		}
		return n
	}
	cfa := "x31+0"
	saved := map[int64]string{}
	taken, frame := int64(0), int64(0)
	aligned := word(0) == movX16SP
	inPrologue, inEpilogue := true, false
	slot := int64(0)
	bodyCFA := ""
	bodySaved := map[int64]string{}
	clone := func(m map[int64]string) map[int64]string {
		n := map[int64]string{}
		for k, v := range m {
			n[k] = v
		}
		return n
	}
	epilogueAt := func(off int) bool {
		w := word(off)
		return w == movSPFP || w == ldpRec
	}
	for at := 0; uint64(at) < pc; at += 4 {
		w := word(at)
		if inPrologue {
			switch {
			case aligned && w == movX16SP:
				cfa = "x16+0"
			case w&subSPMask == subSP:
				taken += imm12(w)
				frame = taken
				if !aligned {
					cfa = fmt.Sprintf("x31%+d", taken)
				}
			case w == movX17 || w == movX17SP || w&andSPMask == andSP:
			case w == subSPX17:
				// The size was loaded into X17; the frame size is known
				// from the matching add of the epilogue if needed.
			case w == stpRec:
				if aligned {
					saved[29], saved[30] = "x31+0", "x31+8"
				} else {
					saved[29] = fmt.Sprintf("CFA%+d", -taken)
					saved[30] = fmt.Sprintf("CFA%+d", 8-taken)
				}
			case w == movFPSP:
				if aligned {
					saved[29], saved[30] = "x29+0", "x29+8"
				} else {
					cfa = fmt.Sprintf("x29%+d", taken)
					inPrologue = false
					bodyCFA, bodySaved = cfa, clone(saved)
				}
			case aligned && w&strMask == strX16:
				slot = int64(w>>10&0xfff) * 8
				cfa = fmt.Sprintf("[x29%+d]", slot)
				inPrologue = false
				bodyCFA, bodySaved = cfa, clone(saved)
			default:
				return "", fmt.Errorf("the instruction %#08x at %#x is not one of the prologue", w, at)
			}
			continue
		}
		if !inEpilogue && epilogueAt(at) {
			inEpilogue = true
		}
		if !inEpilogue {
			cfa, saved = bodyCFA, clone(bodySaved)
			continue
		}
		switch {
		case w == movSPFP:
		case w == ldpRec:
			delete(saved, 29)
			delete(saved, 30)
			if aligned {
				cfa = fmt.Sprintf("[x31%+d]", slot)
			} else {
				cfa = fmt.Sprintf("x31%+d", taken)
			}
		case w&ldrMask == ldrX16:
		case w == movSPX16:
			cfa = "x31+0"
		case w&addSPMask == addSP:
			taken -= imm12(w)
			if taken <= 0 {
				taken = 0
				cfa = "x31+0"
			} else {
				cfa = fmt.Sprintf("x31%+d", taken)
			}
		case w == movX17 || w == addSPX17:
			if w == addSPX17 {
				taken = 0
				cfa = "x31+0"
			}
		case w == ret:
			inEpilogue = false
			taken = frame
			cfa, saved = bodyCFA, clone(bodySaved)
		default:
			return "", fmt.Errorf("the instruction %#08x at %#x is not one of the epilogue", w, at)
		}
	}
	return frameWords(cfa, saved), nil
}

// ── the two sections of an object file ───────────────────────────────────────

// unwindSaid is an entry of __LD,__compact_unwind of an object file.
type unwindSaid struct {
	start    uint64 // the address of the function in the file
	length   uint64
	encoding uint32
	routine  string // the name of the routine for its handlers
	lsda     bool
}

// objectUnwind reads __LD,__compact_unwind of an object file.
func objectUnwind(t *testing.T, f *macho.File) []unwindSaid {
	t.Helper()
	sec := f.Section("__compact_unwind")
	if sec == nil {
		return nil
	}
	data, err := sec.Data()
	if err != nil || len(data)%unwindEntryLen != 0 {
		t.Fatalf("__compact_unwind: %d bytes, %v", len(data), err)
	}
	said := make([]unwindSaid, len(data)/unwindEntryLen)
	for i := range said {
		e := data[i*unwindEntryLen:]
		said[i] = unwindSaid{start: binary.LittleEndian.Uint64(e), length: uint64(binary.LittleEndian.Uint32(e[8:])),
			encoding: binary.LittleEndian.Uint32(e[12:])}
	}
	for _, r := range sec.Relocs {
		e, field := &said[r.Addr/unwindEntryLen], r.Addr%unwindEntryLen
		switch {
		case r.Type != machoRelUnsigned || r.Len != 3 || field%8 != 0 || field == 8:
			t.Errorf("__compact_unwind: at %#x the relocation %+v", r.Addr, r)
		case field == 24:
			e.lsda = true
		case !r.Extern: // the address is in the entry
		case field == 0:
			e.start += f.Symtab.Syms[r.Value].Value
		case field == 16:
			e.routine = f.Symtab.Syms[r.Value].Name
		}
	}
	return said
}

// objectFrames reads __TEXT,__eh_frame of an object file. A distance of two
// symbols there is set as a linker sets it; the address of a routine, which
// only a program has, is not.
func objectFrames(t *testing.T, f *macho.File) map[uint64]ehRecord {
	t.Helper()
	frames := map[uint64]ehRecord{}
	sec := f.Section("__eh_frame")
	if sec == nil {
		return frames
	}
	data, err := sec.Data()
	if err != nil {
		t.Fatal(err)
	}
	data = slices.Clone(data)
	for _, r := range sec.Relocs {
		if !r.Extern || r.Type != machoRelUnsigned && r.Type != machoRelSubtractor {
			continue
		}
		v := f.Symtab.Syms[r.Value].Value
		if r.Type == machoRelSubtractor {
			v = -v
		}
		if at := data[r.Addr:]; r.Len == 3 {
			binary.LittleEndian.PutUint64(at, binary.LittleEndian.Uint64(at)+v)
		} else {
			binary.LittleEndian.PutUint32(at, binary.LittleEndian.Uint32(at)+uint32(v))
		}
	}
	records, err := readFrames(data, sec.Addr)
	if err != nil {
		t.Fatalf("__eh_frame: %v", err)
	}
	for _, e := range records {
		if _, twice := frames[e.begin]; twice {
			t.Errorf("__eh_frame has two entries of the function at %#x", e.begin)
		}
		frames[e.begin] = e
	}
	return frames
}

// TestMacOSUnwindObject: what an object file of gaston's says for the
// unwinder is what the code of each function does.
func TestMacOSUnwindObject(t *testing.T) {
	for _, tt := range []struct {
		src string
		// How many functions have a description in __eh_frame, and how
		// many need none; where both are 0 they are not counted.
		dwarf, plain int
	}{
		// One frame of each shape (the file says which).
		{"testdata/mac/unwind_through.c", 9, 0},
		{"testdata/mac/unwind_asm.c", 3, 0},
		{"testdata/mac/object.c", 4, 0},
		{"testdata/mac/nested.c", 0, 0},
		{"testdata/mac/attr_main.c", 0, 0},
		{"testdata/mac/tls_main.c", 5, 0},
		{"testdata/mac/ld/link_main.c", 0, 0},
	} {
		t.Run(filepath.Base(tt.src), func(t *testing.T) {
			abs, err := filepath.Abs(tt.src)
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			f, _ := machoObject(t, dir, "-w", abs)
			for name, want := range map[string]string{"__compact_unwind": "__LD 0x2000000 align 8", "__eh_frame": "__TEXT 0x6800000b align 8"} {
				if s := f.Section(name); s == nil {
					t.Errorf("the object file has no section %s", name)
				} else if got := fmt.Sprintf("%s %#x align %d", s.Seg, s.Flags, 1<<s.Align); got != want {
					t.Errorf("section %s is %s, want %s", name, got, want)
				}
			}
			said := objectUnwind(t, f)
			frames := objectFrames(t, f)
			byStart := map[uint64]unwindSaid{}
			for _, e := range said {
				byStart[e.start] = e
			}
			if len(byStart) != len(said) {
				t.Errorf("%d entries are of %d functions", len(said), len(byStart))
			}

			// Every function has an entry, which is of all its code.
			functions := 0
			for _, sec := range f.Sections {
				if sec.Flags&(machoSecPure|machoSecHasCode) == 0 {
					continue
				}
				var starts []uint64
				for _, s := range f.Symtab.Syms {
					if s.Sect > 0 && f.Sections[s.Sect-1] == sec && s.Type&machoNStab == 0 && !strings.HasPrefix(s.Name, machoPrivatePrefix) {
						starts = append(starts, s.Value)
					}
				}
				slices.Sort(starts)
				starts = append(slices.Compact(starts), sec.Addr+sec.Size)
				code, err := sec.Data()
				if err != nil {
					t.Fatal(err)
				}
				for i, start := range starts[:len(starts)-1] {
					functions++
					e, ok := byStart[start]
					if !ok || e.length != starts[i+1]-start {
						t.Errorf("section %s: the function at %#x is of %#x bytes, and its entry is %+v", sec.Name, start, starts[i+1]-start, e)
						continue
					}
					checkFrameSaid(t, e, frames, code[start-sec.Addr:starts[i+1]-sec.Addr])
				}
			}
			if functions != len(said) {
				t.Errorf("%d entries, and the file has %d functions", len(said), functions)
			}
			dwarf := 0
			for _, e := range said {
				if e.encoding&unwindModeMask == unwindModeDwarf {
					dwarf++
				}
			}
			if dwarf != len(frames) {
				t.Errorf("%d functions are said to be described in __eh_frame, which describes %d", dwarf, len(frames))
			}
			if tt.dwarf+tt.plain > 0 && (dwarf != tt.dwarf || len(said)-dwarf != tt.plain) {
				t.Errorf("%d functions are described in __eh_frame and %d are not, want %d and %d", dwarf, len(said)-dwarf, tt.dwarf, tt.plain)
			}
			if llvmToolOrNone("llvm-objdump") != "" {
				llvmReads(t, filepath.Join(dir, "out.o"), []string{"llvm-objdump", "--macho", "--unwind-info"}, []string{"llvm-objdump", "--dwarf=frames"})
			}
		})
	}
}

// TestMacOSUnwindSharedEntry: the entry that the functions of C code share in
// __eh_frame, which machounwind.go has as bytes, is the one that the
// assembler writes for a function that says nothing of a routine.
func TestMacOSUnwindSharedEntry(t *testing.T) {
	dir := t.TempDir()
	obj := unwindAssembled(t, dir, "shared", "_f:\n .cfi_startproc\n .cfi_def_cfa_register w19\n ret\n .cfi_endproc\n")
	f, err := macho.Open(obj)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sec := f.Section(machoEHFrame.name)
	if sec == nil {
		t.Fatal("the assembler wrote no __eh_frame")
	}
	if data, err := sec.Data(); err != nil || !bytes.HasPrefix(data, machoCIE) {
		t.Errorf("__eh_frame of the assembler begins with % x (%v), and the compiler's with % x", data[:min(len(data), len(machoCIE))], err, machoCIE)
	}
}

// checkFrameSaid holds what the two sections say of a function of gaston's
// against its code.
func checkFrameSaid(t *testing.T, e unwindSaid, frames map[uint64]ehRecord, code []byte) {
	t.Helper()
	_, prologue, err := frameOfCode(code)
	if err != nil {
		t.Errorf("the function at %#x: %v", e.start, err)
		return
	}
	fde, described := frames[e.start]
	switch e.encoding {
	case unwindModeFrame:
		t.Errorf("the function at %#x has the compact encoding %#x, which is only right at a call", e.start, e.encoding)
	case unwindModeDwarf:
		if !described || fde.size != e.length || fde.lsda != 0 || fde.routine != 0 {
			t.Errorf("the function at %#x, of %#x bytes: that __eh_frame describes it is %v, and its entry there is %+v", e.start, e.length, described, fde)
			return
		}
		if prologue == 0 {
			t.Errorf("the function at %#x has no prologue", e.start)
			return
		}
		for pc := uint64(0); pc < e.length; pc += 4 {
			want, err := frameSaidByCode(code, pc)
			got, err2 := frameRule(fde, pc)
			if err != nil || err2 != nil || !sameCaller(got, want) {
				t.Errorf("the function at %#x, %#x bytes in: __eh_frame says %q (%v), and the code %q (%v)", e.start, pc, got, err2, want, err)
				return
			}
		}
	default:
		t.Errorf("the function at %#x has the encoding %#x, which is none of gaston's", e.start, e.encoding)
	}
	if e.routine != "" || e.lsda {
		t.Errorf("the function at %#x has handlers (%q, %v), and it is C", e.start, e.routine, e.lsda)
	}
}

// sameCaller reports whether two descriptions say the same of the caller's
// stack pointer, X29 and X30. Other saved registers may be named as well.
func sameCaller(got, want string) bool {
	take := func(s, key string) string {
		for _, p := range strings.Split(s, "; ") {
			if strings.HasPrefix(p, key) {
				return p
			}
		}
		return ""
	}
	return take(got, "CFA = ") == take(want, "CFA = ") && take(got, "x29 ") == take(want, "x29 ") && take(got, "x30 ") == take(want, "x30 ")
}

// ── the table of a program ───────────────────────────────────────────────────

// unwindTable is __TEXT,__unwind_info as the unwinder of the system reads
// it, in both forms that a page has.
type unwindTable struct {
	t        *testing.T
	data     []byte
	base     uint64 // of the program: every place is a distance from it
	common   []uint32
	routines []uint64 // where the address of each routine is
	index    []unwindIndex
}

// unwindIndex is an entry of the first list: the first function of a page,
// where the page is, and where the tables of handlers of its functions begin.
type unwindIndex struct{ function, page, lsdas uint32 }

// unwindFound is what the table says of a place in the code.
type unwindFound struct {
	start    uint64 // of the function
	encoding uint32
	routine  uint64 // where the address of its routine is, 0 for none
	lsda     uint64 // the address of the table of its handlers, 0 for none
}

func (u *unwindTable) u32(at uint32) uint32 {
	u.t.Helper()
	if uint64(at)+4 > uint64(len(u.data)) {
		u.t.Fatalf("__unwind_info is of %#x bytes, and something of it is at %#x", len(u.data), at)
	}
	return binary.LittleEndian.Uint32(u.data[at:])
}

// readUnwindTable reads the table of a program, nil if it has none.
func readUnwindTable(t *testing.T, p *macProgram) *unwindTable {
	t.Helper()
	sec := p.file.Section("__unwind_info")
	if sec == nil {
		return nil
	}
	u := &unwindTable{t: t, data: p.at(t, sec.Addr, int(sec.Size)), base: p.base}
	if sec.Seg != "__TEXT" || sec.Flags != 0 || sec.Addr%4 != 0 {
		t.Errorf("__unwind_info is in %s with the flags %#x at %#x", sec.Seg, sec.Flags, sec.Addr)
	}
	if v := u.u32(0); v != macUnwindVersion {
		t.Fatalf("__unwind_info has the version %d", v)
	}
	for i := range u.u32(8) {
		u.common = append(u.common, u.u32(u.u32(4)+4*i))
	}
	for i := range u.u32(16) {
		u.routines = append(u.routines, u.base+uint64(u.u32(u.u32(12)+4*i)))
	}
	for i := range u.u32(24) {
		at := u.u32(20) + 12*i
		u.index = append(u.index, unwindIndex{u.u32(at), u.u32(at + 4), u.u32(at + 8)})
	}
	if len(u.index) < 2 {
		t.Fatalf("__unwind_info has %d entries in its first list: one for a page and one for the end are the least", len(u.index))
	}
	return u
}

// page lists the functions of page i: where each begins, as a distance from
// the start of the program, and its encoding.
func (u *unwindTable) page(i int) (starts, encodings []uint32) {
	u.t.Helper()
	x := u.index[i]
	head := u.u32(x.page + 4)
	entries, count := x.page+head&0xffff, head>>16
	switch kind := u.u32(x.page); kind {
	case macUnwindRegular:
		for n := range count {
			starts = append(starts, u.u32(entries+8*n))
			encodings = append(encodings, u.u32(entries+8*n+4))
		}
	case 3: // 4 bytes for a function: 24 bits from the first of the page, and which encoding
		own := u.u32(x.page + 8)
		for n := range count {
			e := u.u32(entries + 4*n)
			starts = append(starts, x.function+e&0xffffff)
			which := e >> 24
			switch {
			case int(which) < len(u.common):
				encodings = append(encodings, u.common[which])
			case which-uint32(len(u.common)) < own>>16:
				encodings = append(encodings, u.u32(x.page+own&0xffff+4*(which-uint32(len(u.common)))))
			default:
				u.t.Fatalf("__unwind_info: page %d has no encoding %d", i, which)
			}
		}
	default:
		u.t.Fatalf("__unwind_info: page %d is of the kind %d", i, kind)
	}
	return starts, encodings
}

// lookup finds what the table says of the code at pc; false if it says
// nothing of it.
func (u *unwindTable) lookup(pc uint64) (unwindFound, bool) {
	u.t.Helper()
	last := len(u.index) - 1
	if pc < u.base+uint64(u.index[0].function) || pc >= u.base+uint64(u.index[last].function) {
		return unwindFound{}, false
	}
	target := uint32(pc - u.base)
	i := sort.Search(last, func(i int) bool { return u.index[i].function > target }) - 1
	starts, encodings := u.page(i)
	n := sort.Search(len(starts), func(n int) bool { return starts[n] > target }) - 1
	if n < 0 {
		return unwindFound{}, false
	}
	found := unwindFound{start: u.base + uint64(starts[n]), encoding: encodings[n]}
	if found.encoding == 0 {
		return found, false
	}
	if which := found.encoding & unwindPersonality >> unwindRoutineShift; which != 0 {
		if int(which) > len(u.routines) {
			u.t.Fatalf("__unwind_info: the function at %#x has the routine %d of %d", found.start, which, len(u.routines))
		}
		found.routine = u.routines[which-1]
	}
	if found.encoding&unwindHasLSDA != 0 {
		for at := u.index[i].lsdas; at < u.index[i+1].lsdas; at += 8 {
			if u.u32(at) == starts[n] {
				found.lsda = u.base + uint64(u.u32(at+4))
			}
		}
	}
	return found, true
}

// programFrames reads __TEXT,__eh_frame of a program: its entries by where
// they are in the section, which is how the table names them.
func programFrames(t *testing.T, p *macProgram) map[uint64]ehRecord {
	t.Helper()
	frames := map[uint64]ehRecord{}
	if sec := p.file.Section("__eh_frame"); sec != nil {
		records, err := readFrames(p.at(t, sec.Addr, int(sec.Size)), sec.Addr)
		if err != nil {
			t.Fatalf("__eh_frame: %v", err)
		}
		for _, e := range records {
			frames[e.at] = e
		}
	}
	return frames
}

// checkMacUnwind looks every function of every object file up in the table
// of the program, as the unwinder does, and expects what the object file
// says of it; and nothing else is in the table.
func checkMacUnwind(t *testing.T, im *macImage, p *macProgram) {
	t.Helper()
	u := readUnwindTable(t, p)
	if u != nil && im.opts.noUnwind {
		t.Error("the program has __unwind_info, and it is linked with -no_compact_unwind")
	}
	frames := programFrames(t, p)
	// No two entries of __eh_frame are of one function: a weak definition
	// that another file's replaced keeps its own, of its own code.
	of := map[uint64]uint64{}
	for at, e := range frames {
		if e.size == 0 {
			continue
		}
		if other, twice := of[e.begin]; twice {
			t.Errorf("__eh_frame: the entries at %#x and %#x are both of the function at %#x", min(at, other), max(at, other), e.begin)
		}
		of[e.begin] = at
	}
	said := map[uint64]bool{}
	for _, obj := range im.link.objects {
		for _, s := range obj.sections {
			if !s.is(machoCompactUnwind) {
				continue
			}
			relocs := map[uint64]*macReloc{}
			for i := range s.relocs {
				relocs[s.relocs[i].offset] = &s.relocs[i]
			}
			for at := uint64(0); at+unwindEntryLen <= uint64(len(s.data)); at += unwindEntryLen {
				length := uint64(binary.LittleEndian.Uint32(s.data[at+8:]))
				encoding := binary.LittleEndian.Uint32(s.data[at+12:])
				// The function is where the file has it, also if it is
				// a weak definition and another file's is the one that
				// is called: its code is in the program.
				r := relocs[at]
				if r == nil {
					t.Fatalf("%s: the entry at %#x of %s names no function", obj.name(), at, s)
				}
				in, off := r.sect, uint64(r.addend)
				if r.sym != nil {
					in, off = r.sym.sect, r.sym.value+uint64(r.addend)
				}
				if in.out == nil || length == 0 {
					continue
				}
				start := in.out.addr + in.outOff + off
				fail := func(format string, args ...any) {
					t.Helper()
					t.Errorf("%s, the function at %#x of %s (%#x in the program): %s", obj.name(), off, in, start, fmt.Sprintf(format, args...))
				}
				if u == nil {
					if encoding != 0 && !im.opts.noUnwind {
						fail("it has the encoding %#x, and the program has no table", encoding)
					}
					continue
				}
				got, ok := u.lookup(start)
				if encoding == 0 {
					if ok {
						fail("the table says %+v of it, and it is code that nothing is to be said of", got)
					}
					continue
				}
				said[start] = true
				if !ok || got.start != start {
					fail("the table says %+v of it (%v)", got, ok)
					continue
				}
				if end, ok := u.lookup(start + length - 4); length >= 4 && (!ok || end != got) {
					fail("the table says %+v of its last instruction, and %+v of its first", end, got)
				}
				const added = unwindPersonality | unwindHasLSDA
				switch {
				case got.encoding&unwindModeMask != encoding&unwindModeMask:
					fail("the encoding is %#x, and the file's %#x", got.encoding, encoding)
				case encoding&unwindModeMask == unwindModeDwarf:
					// The entry of __eh_frame that the table names is
					// the function's.
					if e, ok := frames[uint64(got.encoding&unwindDwarfOffset)]; !ok || e.begin != start || e.size != length {
						fail("the encoding %#x names the entry %+v of __eh_frame (%v), and the function is of %#x bytes", got.encoding, e, ok, length)
					}
				case got.encoding&^added != encoding&^added:
					fail("the encoding is %#x, and the file's %#x", got.encoding, encoding)
				}
				// The table of its handlers, and the routine that
				// reads it: through a word that dyld sets, or that is
				// the address.
				lsda := uint64(0)
				if r := relocs[at+24]; r != nil {
					lsda, _, _ = macLeads(t, im, s, r)
				}
				if got.lsda != lsda {
					fail("the table of its handlers is at %#x, and the file's is at %#x", got.lsda, lsda)
				}
				switch r := relocs[at+16]; {
				case r == nil && got.routine != 0:
					fail("it has a routine (%#x), and the file names none", got.routine)
				case r != nil:
					addr, name, what := macLeads(t, im, s, r)
					if got.routine == 0 {
						fail("it has no routine, and the file names '%s'", what)
						continue
					}
					fx, set := p.fixups[got.routine]
					switch {
					case !set:
						fail("the address of its routine is at %#x, which is no word that dyld sets", got.routine)
					case name != "" && (!fx.bind || fx.name != name), name == "" && (fx.bind || fx.target != addr):
						fail("its routine is %s, and the file names '%s'", fx, what)
					}
				}
			}
		}
	}
	if u == nil {
		return
	}
	// The whole table: the functions in the order of their addresses, each
	// page beginning where the first list says, and no function that no
	// file spoke of.
	prev, described := uint32(0), 0
	for i := range len(u.index) - 1 {
		starts, encodings := u.page(i)
		if len(starts) == 0 || starts[0] != u.index[i].function {
			t.Errorf("__unwind_info: page %d is of %d functions, and the first list says that it begins with %#x", i, len(starts), u.index[i].function)
		}
		for n, start := range starts {
			if (i > 0 || n > 0) && start <= prev {
				t.Errorf("__unwind_info: page %d has the function %#x after %#x", i, start, prev)
			}
			prev = start
			if encodings[n] == 0 {
				continue
			}
			described++
			if !said[u.base+uint64(start)] {
				t.Errorf("__unwind_info: the function at %#x has the encoding %#x, and no file says so", u.base+uint64(start), encodings[n])
			}
		}
	}
	if last := u.index[len(u.index)-1]; last.function <= prev || last.page != 0 {
		t.Errorf("__unwind_info: the first list ends with %+v, after the function %#x", last, prev)
	}
	// LLVM's linker and Apple's put functions that follow one another with
	// one encoding into one entry; gaston's has an entry for each.
	if described != len(said) {
		t.Errorf("__unwind_info describes %d functions, and the files %d", described, len(said))
	}
}

// unwindLines says of every function of the program at path what its table
// says: the kind of its frame, and whether it has handlers and which routine
// reads them. What depends on where things are is left out, so that the
// programs of two linkers say the same.
func unwindLines(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// The words for dyld of LLVM's linker are in a form that readMacProgram
	// does not read, and nothing of them is needed here.
	f, err := macho.NewFile(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("debug/macho does not read %s: %v", filepath.Base(path), err)
	}
	p := &macProgram{data: data, file: f, base: machoImageBase}
	for _, l := range f.Loads {
		if seg, ok := l.(*macho.Segment); ok {
			p.segs = append(p.segs, seg)
		}
	}
	u := readUnwindTable(t, p)
	if u == nil {
		t.Fatalf("%s has no table for the unwinder", filepath.Base(path))
	}
	frames := programFrames(t, p)
	var lines []string
	for _, s := range p.file.Symtab.Syms {
		if s.Sect == 0 || s.Type&machoNStab != 0 || p.file.Sections[s.Sect-1].Flags&(machoSecPure|machoSecHasCode) == 0 ||
			p.file.Sections[s.Sect-1].Flags&machoSecTypeMask != machoSecRegular {
			continue
		}
		got, ok := u.lookup(s.Value)
		line := s.Name + ": nothing"
		if ok {
			line = fmt.Sprintf("%s: %#x", s.Name, got.encoding&^(unwindPersonality|unwindHasLSDA))
			if got.encoding&unwindModeMask == unwindModeDwarf {
				e, ok := frames[uint64(got.encoding&unwindDwarfOffset)]
				if !ok || e.begin != got.start {
					t.Errorf("%s: the encoding %#x of %s names the entry %+v of __eh_frame (%v)", filepath.Base(path), got.encoding, s.Name, e, ok)
				}
				line = fmt.Sprintf("%s: %#x", s.Name, unwindModeDwarf)
				// The entry of __eh_frame says what the table does not.
				got.routine, got.lsda = e.routine, e.lsda
			}
			if got.routine != 0 {
				line += " with handlers that " + p.slotName(t, got.routine) + " reads"
			}
			if got.lsda != 0 {
				line += ", in a table"
			}
		}
		lines = append(lines, line)
	}
	sort.Strings(lines)
	return lines
}

// slotName is the name of the symbol whose address the table of addresses
// has at slot, as the indirect symbols of the program say it.
func (p *macProgram) slotName(t *testing.T, slot uint64) string {
	t.Helper()
	for i, s := range p.file.Sections {
		if slot < s.Addr || slot >= s.Addr+s.Size || s.Flags&machoSecTypeMask != machoSecNonLazyPointers {
			continue
		}
		first, _ := p.reserved(i)
		n := p.file.Dysymtab.IndirectSyms[uint64(first)+(slot-s.Addr)/macPtrLen]
		// A symbol that the program defines is named by one linker and
		// not by another.
		if n&(machoIndirectLocal|machoIndirectAbs) != 0 || p.file.Symtab.Syms[n].Sect != 0 {
			return "a routine of the program's own"
		}
		return p.file.Symtab.Syms[n].Name
	}
	t.Errorf("the address of a routine is at %#x, which is in no table of addresses", slot)
	return ""
}

// unwindObject compiles src with cc into dir, and returns the object file.
func unwindObject(t *testing.T, dir string, cc abiCC, src string) string {
	t.Helper()
	out := filepath.Join(dir, filepath.Base(src)+"-"+cc.name+".o")
	if err := cc.compile(src, out); err != nil {
		t.Fatal(err)
	}
	return out
}

// unwindAssembled has gaston assemble text in dir as name.s, and returns the
// object file.
func unwindAssembled(t *testing.T, dir, name, text string) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name+".s"), []byte(text), 0o666); err != nil {
		t.Fatal(err)
	}
	ranClean(t, macCommandIn(t, dir)("-c", name+".s"))
	return filepath.Join(dir, name+".o")
}

// macUnwindSources is the program of C++ and C through whose C an exception
// passes.
var macUnwindSources = []string{"testdata/mac/unwind_throw.cc", "testdata/mac/unwind_through.c"}

// macUnwindWeak is a program of two files: one has a weak definition of
// wk(), and the other the definition that replaces it, with a frame of
// another size.
var macUnwindWeak = []string{
	"int use(int *);\n__attribute__((weak)) int wk(int x) { int a[12]; a[0] = x; return use(a) + 1; }\nint main(void) { return wk(1) != 3; }\n",
	"int use(int *p) { return p[0]; }\nint wk(int x) { int a[64]; a[0] = x; return use(a) + 2; }\n",
}

// TestMacOSUnwindPrograms links programs whose tables have every part: C++
// with handlers around C of gaston's and of clang's, and more functions than
// a page holds. checkMacProgram reads the table of each, LLVM's tools read
// it, and it says of every function what the table of LLVM's linker says.
func TestMacOSUnwindPrograms(t *testing.T) {
	llvmTool(t, "clang")
	dir := t.TempDir()
	obj := func(cc abiCC, src string) string { return unwindObject(t, dir, cc, src) }
	// 1200 functions, each of which calls the one before it.
	var many strings.Builder
	many.WriteString("int f0(int x) { return x; }\n")
	for i := 1; i < 1200; i++ {
		fmt.Fprintf(&many, "int f%d(int x) { return f%d(x) + %d; }\n", i, i-1, i)
	}
	many.WriteString("int main(void) { return f1199(1) & 1; }\n")
	write := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
		return path
	}
	manySrc := write("many.c", many.String())
	// Assembly with a routine of its own for the handlers of a function:
	// named in an entry that is written out, named by directives, and
	// with a frame that only __eh_frame can describe, which then names
	// the routine and the table as well. And an entry in a section
	// without the attribute that keeps it out of a program.
	asm := func(name, text string) string { return unwindAssembled(t, dir, name, text) }
	const (
		handled = ".text\n.globl _main\n_main:\n .cfi_startproc\n .cfi_personality 155, _routine\n .cfi_lsda 16, Ltable\n"
		routine = " ret\n .cfi_endproc\n.globl _routine\n_routine: ret\n.section __TEXT,__gcc_except_tab\nLtable: .long 0\n.data\n.quad _main\n"
	)
	entry := asm("entry", ".text\n.globl _main\n_main:\n .cfi_startproc\n ret\n .cfi_endproc\n_routine: ret\n_handled: ret\n ret\n.data\n.quad _main\n"+
		".section __LD,__compact_unwind,regular,debug\n.quad _handled\n.long 8, 0x02000000\n.quad _routine, 0\n")
	directive := asm("directive", handled+routine)
	plain := asm("plain", ".text\n.globl _main\n_main: ret\n_described: ret\n ret\n.data\n.quad _main\n"+
		".section __LD,__compact_unwind\n.quad _described\n.long 8, 0x02000000\n.quad 0, 0\n")
	described := asm("described", handled+" .cfi_def_cfa_register w19\n"+routine)
	// A function of the assembly of a C file, with a frame that only
	// __eh_frame can describe.
	inC := write("inc.c", `__asm__(".text\n.globl _tramp\n_tramp:\n .cfi_startproc\n stp x29, x30, [sp, #-16]!\n .cfi_def_cfa_offset 16\n"
	" .cfi_offset w29, -16\n .cfi_offset w30, -8\n mov w0, #0\n ldp x29, x30, [sp], #16\n ret\n .cfi_endproc\n");
int tramp(void);
int main(void) { __asm__(".cfi_startproc\nnop\n.cfi_endproc"); return tramp(); }
`)
	// A weak definition with a frame of its own size, and the definition
	// of another file that replaces it.
	weak := write("weak.c", macUnwindWeak[0])
	strong := write("strong.c", macUnwindWeak[1])
	// A weak name for code that has a name of its own, which stays in use
	// when another file's replaces the weak one.
	alias := asm("alias", ".text\n.globl _main\n_main:\n .cfi_startproc\n stp x29, x30, [sp, #-16]!\n .cfi_def_cfa_offset 16\n bl _impl\n"+
		" ldp x29, x30, [sp], #16\n mov w0, #0\n ret\n .cfi_endproc\n.weak_definition _w\n.globl _w\n_impl:\n_w:\n .cfi_startproc\n"+
		" sub sp, sp, #16\n .cfi_def_cfa_offset 16\n add sp, sp, #16\n ret\n .cfi_endproc\n.data\n.quad _main\n")
	replaces := asm("replaces", ".text\n.globl _w\n_w:\n .cfi_startproc\n ret\n .cfi_endproc\n")
	// A function of no bytes, before code that nothing is said of.
	empty := asm("empty", ".text\n.globl _main\n_main:\n .cfi_startproc\n mov w0, #0\n ret\n .cfi_endproc\n"+
		"_none:\n .cfi_startproc\n .cfi_endproc\n_unsaid:\n ret\n.data\n.quad _main\n")
	// The two frame descriptions start at the same address. The empty
	// one sorts last in __eh_frame because it has the signal flag.
	shared := asm("shared", ".text\n.globl _main\n_none:\n .cfi_startproc\n .cfi_signal_frame\n .cfi_def_cfa_register w19\n .cfi_endproc\n"+
		"_main:\n .cfi_startproc\n .cfi_def_cfa_register w20\n ret\n .cfi_endproc\n.data\n.quad _main\n")
	gaston, throws := abiGastonMachO(t), obj(abiClangMachO("-O2"), macUnwindSources[0])
	for _, tt := range []struct {
		name  string
		files []string
		libs  []string
		// What the table is to have: pages, routines, and functions with
		// a table of handlers.
		pages, routines, lsdas int
		// LLVM's linker says something else, and is not asked.
		alone bool
	}{
		{"through gaston's C", []string{throws, obj(gaston, macUnwindSources[1])}, []string{"c++"}, 1, 1, 3, false},
		{"through clang's C", []string{throws, obj(abiClangMachO("-O0"), macUnwindSources[1])}, []string{"c++"}, 1, 1, 3, false},
		{"through clang's C, optimized", []string{throws, obj(abiClangMachO("-O2"), macUnwindSources[1])}, []string{"c++"}, 1, 1, 3, false},
		{"many functions", []string{obj(gaston, manySrc)}, nil, 3, 0, 0, false},
		{"a routine of the program's own", []string{entry}, nil, 1, 1, 0, false},
		{"a routine and a table by directives", []string{directive}, nil, 1, 1, 1, false},
		{"a routine and a table that __eh_frame names", []string{described}, nil, 1, 0, 0, false},
		{"an entry without the attribute", []string{plain}, nil, 1, 0, 0, false},
		{"a function of the assembly of a C file", []string{obj(gaston, inC)}, nil, 1, 0, 0, false},
		{"a weak definition that is replaced", []string{obj(gaston, weak), obj(gaston, strong)}, nil, 1, 0, 0, false},
		// The code keeps what its file says of it under its other name.
		// Apple's linker says nothing of it then, and LLVM's has the other
		// name for the definition that replaces the weak one.
		{"a weak name that is replaced, of code with another name", []string{alias, replaces}, nil, 1, 0, 0, true},
		{"an empty frame at a function's address", []string{shared}, nil, 1, 0, 0, true},
		{"a function of no bytes", []string{empty}, nil, 1, 0, 0, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			prog := filepath.Join(dir, strings.ReplaceAll(tt.name, " ", "_")+".prog")
			opts := macLinkOptions{output: prog}
			lld := []string{"-syslibroot", macLinkSDK, "-fixup_chains", "-lSystem", "-o", prog + ".lld"}
			for _, lib := range tt.libs {
				opts.inputs = append(opts.inputs, macInput{lib: lib})
				lld = append(lld, "-l"+lib)
			}
			im, data := linkForTest(t, opts, tt.files...)
			p := checkMacProgram(t, im, data)
			u := readUnwindTable(t, p)
			if u == nil {
				t.Fatal("the program has no table for the unwinder")
			}
			lsdas := (u.index[len(u.index)-1].lsdas - u.index[0].lsdas) / 8
			if len(u.index)-1 != tt.pages || len(u.routines) != tt.routines || int(lsdas) != tt.lsdas {
				t.Errorf("the table has %d pages, %d routines and %d tables of handlers, want %d, %d and %d",
					len(u.index)-1, len(u.routines), lsdas, tt.pages, tt.routines, tt.lsdas)
			}
			// What the table is made of is not in the program.
			if in := p.file.Section(machoCompactUnwind.name); in != nil {
				t.Errorf("the program has the section %s,%s", in.Seg, in.Name)
			}
			if err := os.WriteFile(prog, data, 0o777); err != nil {
				t.Fatal(err)
			}
			llvmReads(t, prog, []string{"llvm-objdump", "--macho", "--unwind-info"}, []string{"llvm-objdump", "--dwarf=frames"})
			if tt.alone {
				return
			}
			macLD(t, append(lld, tt.files...)...)
			sameLines(t, "what the table says of each function (gaston's linker, LLVM's)", unwindLines(t, prog), unwindLines(t, prog+".lld"))
		})
	}
}

// TestMacOSUnwindErrors: what the linker refuses of what an object file says
// for the unwinder.
func TestMacOSUnwindErrors(t *testing.T) {
	dir := t.TempDir()
	const (
		main    = ".text\n.globl _main\n_main:\n .cfi_startproc\n ret\n .cfi_endproc\n"
		entries = ".section __LD,__compact_unwind,regular,debug\n"
		frames  = ".section __TEXT,__eh_frame,coalesced,no_toc+strip_static_syms+live_support\n"
	)
	for i, tt := range []struct{ name, text, want string }{
		{"a short address", main + ".data\n.long _main\n", "to '_main': an address in 4 bytes"},
		{"half an entry", main + entries + ".quad 0\n", "it is of 40 bytes, and an entry is of 32"},
		{"an entry of no function", main + entries + ".quad 0, 0, 0, 0\n", "the entry names no function"},
		{"an entry of a library's function", main + entries + ".quad _puts\n.long 4, 0x04000000\n.quad 0, 0\n",
			"the entry is of '_puts', which the file does not define"},
		{"a distance where the function is named", main + ".data\n_d: .quad 0\n" + entries + ".quad _main - _d\n.long 4, 0x04000000\n.quad 0, 0\n",
			"where an address is expected"},
		{"a routine without a name", main + "_g: ret\n ret\n" + entries + ".quad _g\n.long 8, 0x04000000\n.quad _g + 4, 0\n",
			"the routine of the entry is no symbol"},
		{"a description that is not there", main + "_g: ret\n" + entries + ".quad _g\n.long 4, 0x03000000\n.quad 0, 0\n",
			"is said to be described in __TEXT,__eh_frame, and no entry there is of it"},
		{"four routines", main + "_g: ret\n_p1: ret\n_p2: ret\n_p3: ret\n_p4: ret\n" + entries +
			".quad _g\n.long 4, 0x04000000\n.quad _p1, 0\n.quad _g\n.long 4, 0x04000000\n.quad _p2, 0\n" +
			".quad _g\n.long 4, 0x04000000\n.quad _p3, 0\n.quad _g\n.long 4, 0x04000000\n.quad _p4, 0\n",
			"have 4 routines for their handlers ('_p4' is one), and the table for the unwinder counts to 3"},
		{"the linker's section", main + ".section __TEXT,__unwind_info\n.long 1\n", "section __TEXT,__unwind_info is the linker's to make"},
		{"a description that is cut short", main + frames + ".long 100, 0\n", "a record of 100 bytes, which does not fit"},
		{"a description of nothing shared", main + frames + ".long 12, 64, 0, 0\n", "the record of a function refers to none that it shares"},
		{"a routine that is not found through the table of addresses", main + ".globl _routine\n_routine:\n .cfi_startproc\n" +
			" .cfi_personality 27, _routine\n .cfi_def_cfa_register w19\n ret\n .cfi_endproc\n",
			"a routine for the handlers found through the table of addresses (the encoding 0x9b)"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			obj := unwindAssembled(t, dir, fmt.Sprintf("e%d", i), tt.text)
			opts := macLinkOptions{inputs: []macInput{{file: obj}}, sysroot: macLinkSDK, output: filepath.Join(dir, "prog")}
			if _, err := macLinkProgram(opts); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("the error is %v, want one with %q", err, tt.want)
			}
		})
	}
}

// ── on a Mac ─────────────────────────────────────────────────────────────────

// unwindStackWant is what testdata/mac/unwind_stack.c prints of the stack
// under the handler of a signal: the handler, the frame that the system
// puts under it, and the functions of the program.
const unwindStackWant = "signal 11 in fourth\non_fault\n_sigtramp\nfourth\nthird\nsecond\nfirst\nmain\n"

// crashReport waits for the report that the system writes of a program
// that died, and returns the functions of the thread that died from the
// innermost out; nil if no report came. The report is removed.
func crashReport(t *testing.T, prog string) []string {
	t.Helper()
	pattern := filepath.Join(os.Getenv("HOME"), "Library/Logs/DiagnosticReports", filepath.Base(prog)+"*.ips")
	for range 120 {
		names, _ := filepath.Glob(pattern)
		if len(names) == 0 {
			time.Sleep(250 * time.Millisecond)
			continue
		}
		data, err := os.ReadFile(names[0])
		if err != nil {
			t.Fatal(err)
		}
		// The report is a line that says what it is, and then the report.
		_, body, _ := bytes.Cut(data, []byte("\n"))
		var report struct {
			Threads []struct {
				Triggered bool
				Frames    []struct{ Symbol string }
			}
		}
		if err := json.Unmarshal(body, &report); err != nil {
			time.Sleep(250 * time.Millisecond) // it is being written
			continue
		}
		os.Remove(names[0])
		for _, th := range report.Threads {
			if th.Triggered {
				var frames []string
				for _, f := range th.Frames {
					frames = append(frames, f.Symbol)
				}
				return frames
			}
		}
		t.Fatalf("the report %s has no thread that died", names[0])
	}
	return nil
}

// TestMacOSUnwindStack: the stack of a program of gaston's four calls deep,
// as backtrace() finds it, under the handler of a signal, and in the report
// that the system writes when the program dies; and the tools of the Mac
// read the table of the program.
func TestMacOSUnwindStack(t *testing.T) {
	needMac(t)
	dir := t.TempDir()
	want, err := os.ReadFile("testdata/mac/unwind_stack.want")
	if err != nil {
		t.Fatal(err)
	}
	for i, linker := range []string{"gaston's linker", "Apple's linker"} {
		t.Run(linker, func(t *testing.T) {
			// A name of its own, by which its report is found.
			prog := filepath.Join(dir, fmt.Sprintf("gaston-unwind-%d-%d", os.Getpid(), i))
			if i == 0 {
				gastonLinks(t, prog, "testdata/mac/unwind_stack.c")
			} else {
				gastonLinks(t, prog+".o", "-c", "testdata/mac/unwind_stack.c")
				if r := runIn(t, dir, "cc", "-o", prog, prog+".o"); r.status != 0 {
					t.Fatalf("cc links: status %d\n%s", r.status, r.stderr)
				}
			}
			if got := runProgram(t, prog); got != string(want) {
				t.Errorf("backtrace() finds\n%swant\n%s", got, want)
			}
			if got := runProgram(t, prog, "handler"); got != unwindStackWant {
				t.Errorf("under the handler of the signal backtrace() finds\n%swant\n%s", got, unwindStackWant)
			}

			// The tools read the table, and it has the functions.
			tools := [][]string{{"dyld_info", "-unwind"}, {"objdump", "--macho", "--unwind-info"}}
			if r := runIn(t, dir, "xcrun", "-f", "unwinddump"); r.status == 0 {
				tools = append(tools, []string{strings.TrimSpace(r.stdout)})
			}
			said := map[string]string{}
			for _, tool := range tools {
				r := runIn(t, dir, tool[0], append(tool[1:], prog)...)
				if r.status != 0 || r.stderr != "" {
					t.Errorf("%s: status %d\n%s%s", strings.Join(tool, " "), r.status, r.stdout, r.stderr)
				}
				said[filepath.Base(tool[0])] = r.stdout
			}
			for _, line := range strings.Split(runIn(t, dir, "nm", prog).stdout, "\n") {
				f := strings.Fields(line)
				if len(f) != 3 || !slices.Contains([]string{"_main", "_first", "_second", "_third", "_fourth"}, f[2]) {
					continue
				}
				// 0000000100000590 in nm's words is 0x100000590 in dyld_info's.
				addr := "0x" + strings.ToUpper(strings.TrimLeft(f[0], "0"))
				if !slices.ContainsFunc(strings.Split(said["dyld_info"], "\n"), func(l string) bool {
					w := strings.Fields(l)
					return len(w) >= 2 && w[0] == addr && w[1] != "0x00000000"
				}) {
					t.Errorf("dyld_info -unwind has no line for %s at %s:\n%s", f[2], addr, said["dyld_info"])
				}
			}

			// The program dies in fourth(), and the system says where.
			if err := exec.Command(prog, "crash").Run(); err == nil {
				t.Fatal("the program wrote through a null pointer, and lived")
			}
			frames := crashReport(t, prog)
			switch {
			case frames == nil && os.Getenv("GASTON_REQUIRE_MAC") == "":
				t.Log("the system wrote no report of the program that died")
			case len(frames) < 5 || !slices.Equal(frames[:5], []string{"fourth", "third", "second", "first", "main"}):
				t.Errorf("the report of the system has the stack %q, want fourth, third, second, first and main first", frames)
			}
		})
	}
}

// TestMacOSUnwindException: an exception of C++ that is thrown in what C
// called passes through the frames of the C code to the handler around it.
// The C is gaston's or clang's, and the linker gaston's or Apple's.
func TestMacOSUnwindException(t *testing.T) {
	needMac(t)
	dir := t.TempDir()
	want, err := os.ReadFile("testdata/mac/unwind_throw.want")
	if err != nil {
		t.Fatal(err)
	}
	// clang compiles C++ by the name of the file.
	clang := abiClangMachO("-O2")
	throws := unwindObject(t, dir, clang, macUnwindSources[0])
	through := map[string]string{"gaston": unwindObject(t, dir, abiGastonMachO(t), macUnwindSources[1]),
		"clang": unwindObject(t, dir, clang, macUnwindSources[1])}
	for _, c := range []string{"gaston", "clang"} {
		for _, linker := range []string{"gaston", "Apple"} {
			t.Run(fmt.Sprintf("%s's C, %s's linker", c, linker), func(t *testing.T) {
				prog := filepath.Join(dir, c+"-"+linker)
				objs := []string{throws, through[c]}
				if linker == "gaston" {
					gastonLinks(t, prog, append(objs, "-lc++")...)
				} else if r := runIn(t, dir, "c++", append([]string{"-o", prog}, objs...)...); r.status != 0 {
					t.Fatalf("c++ links: status %d\n%s", r.status, r.stderr)
				}
				if got := runProgram(t, prog); got != string(want) {
					t.Errorf("the program prints\n%swant\n%s", got, want)
				}
			})
		}
	}
}

// TestMacOSUnwindAsmSaved: an asm statement that clobbers X19 and D8 has
// them saved while it runs, and in their registers after it. A second
// statement of the same function describes its own save.
func TestMacOSUnwindAsmSaved(t *testing.T) {
	dir := t.TempDir()
	abs, err := filepath.Abs("testdata/mac/unwind_asm.c")
	if err != nil {
		t.Fatal(err)
	}
	f, _ := machoObject(t, dir, "-w", abs)
	said := objectUnwind(t, f)
	frames := objectFrames(t, f)
	byStart := map[uint64]unwindSaid{}
	for _, e := range said {
		byStart[e.start] = e
	}
	fnCode := func(name string) (ehRecord, []byte) {
		t.Helper()
		var start uint64
		for _, s := range f.Symtab.Syms {
			if s.Name == name {
				start = s.Value
				break
			}
		}
		e, ok := byStart[start]
		if !ok {
			t.Fatalf("no compact entry of %s", name)
		}
		size := e.length
		fde, ok := frames[e.start]
		if !ok {
			t.Fatalf("%s has no entry of __eh_frame", name)
		}
		sec := f.Section("__text")
		code, err := sec.Data()
		if err != nil {
			t.Fatal(err)
		}
		return fde, code[e.start-sec.Addr : e.start-sec.Addr+size]
	}
	nops := func(fn []byte) []uint64 {
		var at []uint64
		for i := 0; i+4 <= len(fn); i += 4 {
			if binary.LittleEndian.Uint32(fn[i:]) == 0xd503201f {
				at = append(at, uint64(i))
			}
		}
		return at
	}
	epilogue := func(fn []byte) uint64 {
		var after uint64
		for i := 0; i+4 <= len(fn); i += 4 {
			if binary.LittleEndian.Uint32(fn[i:]) == 0xa9407bfd { // ldp x29, x30, [sp]
				after = uint64(i)
			}
		}
		return after
	}

	fde, fn := fnCode("_unwind_asm_saved")
	places := nops(fn)
	if len(places) != 1 {
		t.Fatalf("unwind_asm_saved has %d nops, want the one of the statement", len(places))
	}
	inside, err := frameRule(fde, places[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(inside, "x19 at CFA-8") || !strings.Contains(inside, "d8 at CFA-32") {
		t.Errorf("inside the statement __eh_frame says %q, want X19 at CFA-8 and D8 at CFA-32", inside)
	}
	after := epilogue(fn)
	if after == 0 {
		t.Fatal("unwind_asm_saved has no epilogue")
	}
	saidAfter, err := frameRule(fde, after)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(saidAfter, "x19 at ") || strings.Contains(saidAfter, "d8 at ") {
		t.Errorf("after the statement __eh_frame says %q, want X19 and D8 in their registers", saidAfter)
	}

	fde, fn = fnCode("_unwind_asm_two")
	places = nops(fn)
	if len(places) != 2 {
		t.Fatalf("unwind_asm_two has %d nops, want one for each statement", len(places))
	}
	first, err := frameRule(fde, places[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(first, "x19 at ") || strings.Contains(first, "x20 at ") {
		t.Errorf("inside the first statement __eh_frame says %q, want X19 saved and X20 in its register", first)
	}
	second, err := frameRule(fde, places[1])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(second, "x20 at ") || strings.Contains(second, "x19 at ") {
		t.Errorf("inside the second statement __eh_frame says %q, want X20 saved and X19 in its register", second)
	}
	after = epilogue(fn)
	if after == 0 {
		t.Fatal("unwind_asm_two has no epilogue")
	}
	saidAfter, err = frameRule(fde, after)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(saidAfter, "x19 at ") || strings.Contains(saidAfter, "x20 at ") {
		t.Errorf("after the statements __eh_frame says %q, want X19 and X20 in their registers", saidAfter)
	}

	fde, fn = fnCode("_unwind_asm_goto")
	var restores []uint64
	for at := 0; at+4 <= len(fn); at += 4 {
		w := binary.LittleEndian.Uint32(fn[at:])
		if w&0xffc003ff == 0xf94003f3 { // ldr x19, [sp, #...]
			restores = append(restores, uint64(at))
		}
	}
	if len(restores) != 2 {
		t.Fatalf("unwind_asm_goto has %d restores of X19, want the fall-through and the stub", len(restores))
	}
	stub := restores[1]
	atStub, err := frameRule(fde, stub)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(atStub, "x19 at ") {
		t.Errorf("at the stub restore __eh_frame says %q, want X19 saved", atStub)
	}
	afterStub, err := frameRule(fde, stub+4)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(afterStub, "x19 at ") {
		t.Errorf("after the stub restore __eh_frame says %q, want X19 in its register", afterStub)
	}
}

// TestMacOSUnwindLLDB: lldb stops at the first instruction and at the ret of
// a function four calls deep and names the four callers.
func TestMacOSUnwindLLDB(t *testing.T) {
	needMac(t)
	dir := t.TempDir()
	if r := runIn(t, dir, "lldb", "--batch", "-o", "quit"); r.status != 0 {
		t.Fatalf("lldb --batch is not usable: status %d\n%s%s", r.status, r.stdout, r.stderr)
	}
	for i, linker := range []string{"gaston's linker", "Apple's linker"} {
		t.Run(linker, func(t *testing.T) {
			prog := filepath.Join(dir, fmt.Sprintf("lldb-%d", i))
			if i == 0 {
				gastonLinks(t, prog, "testdata/mac/unwind_stack.c")
			} else {
				gastonLinks(t, prog+".o", "-c", "testdata/mac/unwind_stack.c")
				if r := runIn(t, dir, "cc", "-o", prog, prog+".o"); r.status != 0 {
					t.Fatalf("cc links: status %d\n%s", r.status, r.stderr)
				}
			}
			callers := []string{"third", "second", "first", "main"}
			check := func(when string, cmds ...string) {
				t.Helper()
				args := []string{"--batch", "-o", "target create " + prog}
				for _, c := range cmds {
					args = append(args, "-o", c)
				}
				args = append(args, "-o", "thread backtrace", "-o", "quit")
				r := runIn(t, dir, "lldb", args...)
				if r.status != 0 {
					t.Fatalf("lldb %s: status %d\n%s%s", when, r.status, r.stdout, r.stderr)
				}
				var names []string
				for _, line := range strings.Split(r.stdout, "\n") {
					n := lldbFrameFunc(line)
					if n != "" && slices.Contains(callers, n) {
						names = append(names, n)
					}
				}
				if strings.Contains(r.stdout, "Traceback") || strings.Contains(r.stdout, "RuntimeError") ||
					strings.Contains(r.stdout, "no ret in the function") {
					t.Errorf("lldb %s did not stop at the ret:\n%s", when, r.stdout)
				}
				if when == "at the ret" && !lldbStoppedAtRet(r.stdout) {
					t.Errorf("lldb %s stopped somewhere other than ret:\n%s", when, r.stdout)
				}
				if !slices.Equal(names, callers) {
					t.Errorf("lldb %s named %q, want third, second, first and main in that order:\n%s", when, names, r.stdout)
				}
			}
			check("at the first instruction", "breakpoint set -n fourth", "run")
			// The address of the ret is found in the stopped process, so
			// that it is the address of the running program.
			py := filepath.Join(dir, fmt.Sprintf("ret-%d.py", i))
			if err := os.WriteFile(py, []byte(lldbStopAtRet), 0o666); err != nil {
				t.Fatal(err)
			}
			check("at the ret", "breakpoint set -n fourth", "run",
				fmt.Sprintf("script exec(open(%q).read())", py), "disassemble -p")
		})
	}
}

// lldbFrameFunc is the function named on a line of lldb's backtrace, as
// "lldb-0`third + 44" or "lldb-0`fourth". Empty if the line is not a frame.
func lldbFrameFunc(line string) string {
	if !strings.Contains(line, "frame #") {
		return ""
	}
	for _, w := range strings.Fields(line) {
		i := strings.LastIndex(w, "`")
		if i < 0 || i+1 == len(w) {
			continue
		}
		return w[i+1:]
	}
	return ""
}

// lldbStoppedAtRet reports whether the last instruction lldb marked as
// current is ret. A later "stop reason" of thread backtrace is not a
// new stop.
func lldbStoppedAtRet(out string) bool {
	last := ""
	for _, line := range strings.Split(out, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "->") {
			last = trim
		}
	}
	return strings.Contains(last, " ret")
}

// lldbStopAtRet finds the last ret of the function that is stopped and
// continues to it. It is read by lldb's Python. gaston writes no DWARF, so
// the function object is missing; the symbol of the frame still names the
// range, and the address is the one of the running program.
const lldbStopAtRet = `import lldb
target = lldb.debugger.GetSelectedTarget()
process = target.GetProcess()
frame = process.GetSelectedThread().GetSelectedFrame()
sym = frame.GetSymbol()
if not sym.IsValid():
    raise RuntimeError("no symbol")
start = sym.GetStartAddress()
end = sym.GetEndAddress()
start_load = start.GetLoadAddress(target)
end_load = end.GetLoadAddress(target)
if (start_load == lldb.LLDB_INVALID_ADDRESS or end_load == lldb.LLDB_INVALID_ADDRESS
        or end_load <= start_load or (end_load - start_load) % 4 != 0):
    raise RuntimeError("no range")
insts = target.ReadInstructions(start, (end_load - start_load) // 4)
last = None
for i in range(insts.GetSize()):
    ins = insts.GetInstructionAtIndex(i)
    if ins.GetMnemonic(target) == "ret":
        last = ins.GetAddress().GetLoadAddress(target)
if last is None or last == lldb.LLDB_INVALID_ADDRESS:
    raise RuntimeError("no ret in the function")
bp = target.BreakpointCreateByAddress(last)
if not bp.IsValid() or bp.GetNumLocations() == 0:
    raise RuntimeError("no breakpoint at the ret")
process.Continue()
`

func TestLLDBBacktraceNames(t *testing.T) {
	out := `* thread #1, queue = 'com.apple.main-thread', stop reason = breakpoint 1.1
    frame #0: 0x000000010000090c lldb-0` + "`fourth" + `
lldb-0` + "`fourth" + `:
->  0x10000090c <+0>:  sub    sp, sp, #0x140
    0x100000910 <+4>:  stp    x29, x30, [sp]
(lldb) thread backtrace
  * thread #1, queue = 'com.apple.main-thread', stop reason = breakpoint 1.1
  * frame #0: 0x000000010000090c lldb-0` + "`fourth" + `
    frame #1: 0x0000000100000af8 lldb-0` + "`third + 44" + `
    frame #2: 0x0000000100000b48 lldb-0` + "`second + 44" + `
    frame #3: 0x0000000100000b98 lldb-0` + "`first + 44" + `
    frame #4: 0x0000000100000ce4 lldb-0` + "`main + 296" + `
    frame #5: 0x000000018a222b98 dyld` + "`start + 6076" + `
`
	callers := []string{"third", "second", "first", "main"}
	var names []string
	for _, line := range strings.Split(out, "\n") {
		n := lldbFrameFunc(line)
		if n != "" && slices.Contains(callers, n) {
			names = append(names, n)
		}
	}
	if !slices.Equal(names, callers) {
		t.Fatalf("named %q, want third, second, first and main in that order", names)
	}
	if lldbStoppedAtRet(out) {
		t.Fatal("the first instruction was taken for ret")
	}
	ret := strings.Replace(out, "->  0x10000090c <+0>:  sub    sp, sp, #0x140",
		"->  0x100000930 <+36>: ret", 1)
	if !lldbStoppedAtRet(ret) {
		t.Fatal("ret was not seen")
	}
}

// TestMacOSUnwindAsmException: C++ keeps values in callee-saved registers
// and calls C of gaston whose asm changes X19 to X28 and then calls C++
// that throws. The handler finds the values.
func TestMacOSUnwindAsmException(t *testing.T) {
	needMac(t)
	dir := t.TempDir()
	want, err := os.ReadFile("testdata/mac/unwind_asm_throw.want")
	if err != nil {
		t.Fatal(err)
	}
	clang := abiClangMachO("-O2")
	cxx := unwindObject(t, dir, clang, "testdata/mac/unwind_asm_throw.cc")
	c := unwindObject(t, dir, abiGastonMachO(t), "testdata/mac/unwind_asm_throw.c")
	for _, linker := range []string{"gaston", "Apple"} {
		t.Run(linker, func(t *testing.T) {
			prog := filepath.Join(dir, linker)
			if linker == "gaston" {
				gastonLinks(t, prog, cxx, c, "-lc++")
			} else if r := runIn(t, dir, "c++", "-o", prog, cxx, c); r.status != 0 {
				t.Fatalf("c++ links: status %d\n%s", r.status, r.stderr)
			}
			if got := runProgram(t, prog); got != string(want) {
				t.Errorf("the program prints\n%swant\n%s", got, want)
			}
		})
	}
}
