// clearcache.go — __clear_cache, which a program calls on memory it has
// written instructions into before it runs them (a compiler that generates
// code in memory, as TinyCC with -run).
//
// The processor may keep instructions and data in separate caches, and what
// was stored through the data cache is not what the instruction cache holds
// for the same address. gcc calls libgcc's __clear_cache(begin, end) for
// __builtin___clear_cache, and that is __aarch64_sync_cache_range(begin,
// end): with the line sizes from CTR_EL0 it cleans the data cache lines of
// the range (DC CVAU), waits (DSB ISH), invalidates the instruction cache
// lines (IC IVAU), waits again, and ends with ISB, so that the instructions
// after it are fetched anew. Each of the two loops is left out where CTR_EL0
// says the processor does not need it (IDC, DIC).
//
// gaston has no libgcc: the linker emits the routine under each of the two
// names that a program refers to and does not define, in both link modes, as
// it does the helpers of lseatomics.go. The compiler knows
// __builtin___clear_cache as the function __clear_cache (builtins.go).
package main

// sysCTR is CTR_EL0, the cache type register: bits 3:0 hold log2 of the words
// in a line of the instruction cache, bits 19:16 that of the data cache.
const sysCTR = 0x1801 << 5

// The bits of CTR_EL0 that say a range needs no cleaning of the data cache
// (IDC) and no invalidation of the instruction cache (DIC) to run what was
// written into it.
const (
	ctrIDCBit = 28
	ctrDICBit = 29
)

func encDCCVAU(rt int) uint32 { return 0xD50B7B20 | reg(rt) } // DC CVAU, Xt
func encICIVAU(rt int) uint32 { return 0xD50B7520 | reg(rt) } // IC IVAU, Xt
func encDSBISH() uint32       { return 0xD5033B9F }           // DSB ISH
func encISB() uint32          { return 0xD5033FDF }           // ISB

// encUBFX encodes UBFX Xd, Xn, #lsb, #width.
func encUBFX(rd, rn, lsb, width int) uint32 { return encUBFM(rd, rn, lsb, lsb+width-1) }

// cacheNames are the names of the routine: gcc's objects call the first,
// libgcc's own __clear_cache the second.
var cacheNames = []string{"__clear_cache", "__aarch64_sync_cache_range"}

// cachePrims has the routine once for each name, so that a program may define
// one of them itself and still get the other.
var cachePrims = buildCachePrims()

func buildCachePrims() []muslPrim {
	var prims []muslPrim
	for _, name := range cacheNames {
		label := func(local string) string { return primLabel(name, local) }
		prims = append(prims, muslPrim{name: name, emit: func(cb *codeBuilder) { emitSyncCacheRange(cb, label) }})
	}
	return prims
}

// emitSyncCacheRange emits the routine: x0 is the first address of the range
// and x1 the one after its last. It changes x2 to x5 and the flags.
func emitSyncCacheRange(cb *codeBuilder, label func(string) string) {
	// lines runs op on every cache line that has a byte of the range, the
	// line size being 4 << the field of CTR_EL0 at bit lsb.
	lines := func(lsb int, op func(rt int) uint32, loop, end string) {
		cb.emit(encUBFX(regX4, regX2, lsb, 4))
		cb.emit(encLSLV(regX4, regX3, regX4))
		cb.emit(encSUBimm(regX5, regX4, 1))
		cb.emit(encBIC(regX5, regX0, regX5)) // the line of the first address
		cb.defineLabel(label(loop))
		cb.emit(encCMPreg(regX5, regX1))
		cb.emitBcond(condHS, label(end))
		cb.emit(op(regX5))
		cb.emit(encADDreg(regX5, regX5, regX4))
		cb.emitB(label(loop))
	}
	cb.emit(encMRS(regX2, sysCTR))
	cb.emit(encMOVZ(regX3, 4, 0))
	cb.emit(encUBFX(regX4, regX2, ctrIDCBit, 1))
	cb.emitCBNZ(regX4, label("cleaned"))
	lines(16, encDCCVAU, "clean", "cleaned")
	cb.defineLabel(label("cleaned"))
	cb.emit(encDSBISH())
	cb.emit(encUBFX(regX4, regX2, ctrDICBit, 1))
	cb.emitCBNZ(regX4, label("done"))
	lines(0, encICIVAU, "invalidate", "invalidated")
	cb.defineLabel(label("invalidated"))
	cb.emit(encDSBISH())
	cb.defineLabel(label("done"))
	cb.emit(encISB())
	cb.emit(encRET())
}

// selectCachePrims returns the routines of cachePrims that objs refer to and
// do not define.
func selectCachePrims(objs []*objFile) []muslPrim {
	defined, referenced := linkNames(objs)
	var out []muslPrim
	for _, p := range cachePrims {
		if referenced[p.name] && !defined[p.name] {
			out = append(out, p)
		}
	}
	return out
}
