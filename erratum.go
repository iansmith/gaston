// erratum.go — the workaround for erratum 843419 of the Cortex-A53.
//
// In revisions r0p0 to r0p4 of that core a load or store may use a wrong
// address if it is the last instruction of this sequence:
//
//  1. an ADRP to a register Rn, in one of the last two words of a 4 KiB page
//     (at 0xff8 or 0xffc of it);
//  2. a load or store other than a load of a pair;
//  3. optionally one more instruction;
//  4. a load or store with the base Rn and an unsigned immediate offset.
//
// The source is GNU ld (elfnn-aarch64.c, "Test for the presence of Cortex-A53
// erratum 843419 instruction sequence") and lld (AArch64ErrataFix.cpp, written
// after Arm's notice ARM-EPM-048406). They differ: lld takes the exclusive loads
// of a pair in 2 as well, and leaves the code alone if 2 writes Rn or 3 is a
// branch. Here every sequence is repaired that either of them repairs, for a
// repair that is not needed does no harm.
//
// The repairs are GNU ld's. Where the page is within 1 MiB, the ADRP becomes an
// ADR of the same value. Otherwise instruction 4 goes to a veneer behind the
// code, followed by a branch back, and a branch to the veneer takes its place.
// Nothing moves, and neither puts an ADRP anywhere, so a repair makes no new
// sequence.
//
// The sequence depends on the addresses of the code alone, and these are known
// before the data is placed. So the veneers get their room then, and the code is
// repaired when its relocations are applied and the ADRPs have their values.
// (GNU ld 2.42 looks before its own veneers have moved the code, and so leaves
// sequences in programs of many objects.)
package main

import (
	"cmp"
	"fmt"
	"strings"
)

// a53Fix selects the repairs, as the values of --fix-cortex-a53-843419 do.
type a53Fix int

const (
	a53Full a53Fix = iota // an ADR if the page is in its range, else a veneer
	a53Adr                // an ADR or an error
	a53Adrp               // always a veneer
	a53Off
)

// a53FixNames are the values of the option.
var a53FixNames = map[string]a53Fix{"": a53Full, "full": a53Full, "adr": a53Adr, "adrp": a53Adrp}

// linkA53Fix returns what the options ask for. The repairs are made unless
// -mno-fix-cortex-a53-843419 is there, which gcc obeys by not passing the
// linker its option: one that is given for the linker counts all the same.
func (o *options) linkA53Fix() a53Fix {
	switch {
	case o.a53Fix != nil:
		return *o.a53Fix
	case o.noA53Fix:
		return a53Off
	}
	return a53Full
}

// veneerWords is the length of a veneer: the load or store and a branch.
const veneerWords = 2

func isADRP(insn uint32) bool { return insn&0x9f000000 == 0x90000000 }

// isErratumAccess reports whether insn can be instruction 2 of the sequence. All
// loads and stores have 1 in bit 27 and 0 in bit 25, including some that the
// core does not have; those of a pair that is not exclusive have 101 in bits 29
// to 27, and bit 22 for a load.
func isErratumAccess(insn uint32) bool {
	loadPair := insn&0x3a400000 == 0x28400000
	return insn&0x0a000000 == 0x08000000 && !loadPair
}

// isUimmAccess reports whether insn is a load or store with the base rn and an
// unsigned immediate offset.
func isUimmAccess(insn, rn uint32) bool {
	return insn&0x3b000000 == 0x39000000 && insn>>5&31 == rn
}

// erratum843419 returns the position of the last instruction if the sequence
// begins at words[at], which is at the address place, and otherwise 0.
func erratum843419(words []uint32, at int, place uint64) int {
	if place&0xfff < 0xff8 || !isADRP(words[at]) || at+2 >= len(words) || !isErratumAccess(words[at+1]) {
		return 0
	}
	for last := at + 2; last <= at+3 && last < len(words); last++ {
		if isUimmAccess(words[last], words[at]&31) {
			return last
		}
	}
	return 0
}

// erratumSite is one sequence: the positions of the ADRP and of the access.
type erratumSite struct{ adrp, access int }

// erratumSites finds the sequences in words, the code at the address base. The
// code of the objects may contain data; what precedes them is the linker's own.
func erratumSites(words []uint32, base uint64, objs []*objFile) []erratumSite {
	var sites []erratumSite
	first := int(-(base + 8) & 0xfff / 4) // the first word at 0xff8
	for page := first - 1024; page < len(words); page += 1024 {
		for at := max(page, 0); at < min(page+2, len(words)); at++ {
			last := erratum843419(words, at, base+uint64(at)*4)
			if last != 0 && isCode(objs, at, last) {
				sites = append(sites, erratumSite{at, last})
			}
		}
	}
	return sites
}

// isCode reports whether the words from first to last of the merged code are
// instructions and not data between them.
func isCode(objs []*objFile, first, last int) bool {
	for _, obj := range objs {
		from, to := obj.textBaseWord, obj.textBaseWord+(len(obj.textData)+3)/4
		for at := max(first, from); at < min(last+1, to); at++ {
			if obj.isData(uint64(at-from) * 4) {
				return false
			}
		}
	}
	return true
}

// isData reports whether the word at an offset in the code of the object is
// data. A mapping symbol says what follows it in its section, $x code and $d
// data (AAELF64). A section without them is code, as gaston's are.
func (obj *objFile) isData(off uint64) bool {
	start := uint64(0)
	for _, s := range obj.textStarts {
		if s <= off {
			start = max(start, s)
		}
	}
	var last lnkSym
	for _, sym := range obj.syms {
		if sym.secName != ".text" || sym.value < start || sym.value > off || !isMappingSymbol(sym.name) {
			continue
		}
		// Of two at one place the $x counts, as with GNU ld.
		if cmp.Or(cmp.Compare(sym.value, last.value), cmp.Compare(sym.name[:2], last.name[:min(2, len(last.name))])) >= 0 {
			last = sym
		}
	}
	return strings.HasPrefix(last.name, "$d")
}

// isMappingSymbol reports whether a name is $x or $d, or one of these with a
// suffix after a dot.
func isMappingSymbol(name string) bool {
	kind, _, _ := strings.Cut(name, ".")
	return kind == "$x" || kind == "$d"
}

// fixErratum843419 repairs the sequences in code, which has its final addresses
// and values, from base on. The veneers go to the room from the position
// veneers on. It returns the code without the room that it did not need.
func fixErratum843419(code []uint32, base uint64, objs []*objFile, veneers int, mode a53Fix) ([]uint32, error) {
	next := veneers
	for _, site := range erratumSites(code[:veneers], base, objs) {
		place := base + uint64(site.adrp)*4
		adrp := code[site.adrp]
		pages := int64(int32(adrp<<8)>>13<<2 | int32(adrp>>29&3))
		// The distance from the ADRP to the page.
		d := pages<<12 - int64(place&0xfff)
		near := d >= -1<<20 && d < 1<<20
		if near && mode != a53Adrp {
			code[site.adrp] = encADR(int(adrp&31), int(d))
			continue
		}
		if mode == a53Adr {
			return nil, fmt.Errorf("erratum 843419 at %#x: the page is %d bytes away, out of range of an ADR; "+
				"use --fix-cortex-a53-843419=full", place, d)
		}
		if next+veneerWords > len(code) {
			return nil, fmt.Errorf("erratum 843419 at %#x: no room for a veneer", place)
		}
		access := base + uint64(site.access)*4
		veneer := base + uint64(next)*4
		there, err := relocInsn(0x14000000, rAArch64Jump26, access, veneer)
		if err != nil {
			return nil, fmt.Errorf("erratum 843419 at %#x: the veneer: %w", place, err)
		}
		back, err := relocInsn(0x14000000, rAArch64Jump26, veneer+4, access+4)
		if err != nil {
			return nil, fmt.Errorf("erratum 843419 at %#x: the veneer: %w", place, err)
		}
		code[next], code[next+1] = code[site.access], back
		code[site.access] = there
		next += veneerWords
	}
	return code[:next], nil
}
