// arm64options.go — the options of gcc for AArch64 that begin with -m.
package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// The values gcc 13.3 takes for -march, its extensions, and -mcpu and -mtune.
// All run code for ARMv8.0, which is what gaston emits.
const (
	gccArches = `armv8-a armv8.1-a armv8.2-a armv8.3-a armv8.4-a armv8.5-a
armv8.6-a armv8.7-a armv8.8-a armv8-r armv9-a armv9.1-a armv9.2-a armv9.3-a native`
	gccExtensions = `fp simd crc lse fp16 rcpc rdma dotprod aes sha2 crypto sha3
sm4 fp16fml sve profile rng memtag sb ssbs predres sve2 sve2-sm4 sve2-aes sve2-sha3
sve2-bitperm tme i8mm f32mm f64mm bf16 flagm pauth ls64 mops cssc`
	gccCPUs = `cortex-a34 cortex-a35 cortex-a53 cortex-a57 cortex-a72 cortex-a73
thunderx thunderxt88p1 thunderxt88 octeontx octeontx81 octeontx83 thunderxt81
thunderxt83 ampere1 ampere1a emag xgene1 falkor qdf24xx exynos-m1 phecda
thunderx2t99p1 vulcan thunderx2t99 cortex-a55 cortex-a75 cortex-a76 cortex-a76ae
cortex-a77 cortex-a78 cortex-a78ae cortex-a78c cortex-a65 cortex-a65ae cortex-x1
cortex-x1c neoverse-n1 ares neoverse-e1 octeontx2 octeontx2t98 octeontx2t96
octeontx2t93 octeontx2f95 octeontx2f95n octeontx2f95mm a64fx tsv110 thunderx3t110
neoverse-v1 zeus neoverse-512tvb saphira cortex-a57.cortex-a53
cortex-a72.cortex-a53 cortex-a73.cortex-a35 cortex-a73.cortex-a53
cortex-a75.cortex-a55 cortex-a76.cortex-a55 cortex-r82 cortex-a510 cortex-a710
cortex-a715 cortex-x2 cortex-x3 neoverse-n2 cobalt-100 neoverse-v2 grace demeter
generic native`
)

// needsFPRegisters refuses what keeps a program off the floating-point and
// SIMD registers: gaston saves them in every variadic function.
const needsFPRegisters = "not supported: gaston uses the floating-point registers"

var harmlessM = regexp.MustCompile(`^(little-endian|cmodel=(tiny|small|large)|branch-protection=none|` +
	`(no-)?outline-atomics|(no-)?pc-relative-literal-loads|no-fix-cortex-a53-835769|` +
	`(no-)?omit-leaf-frame-pointer|abi=lp64)$`)

// alignStrictly says that the command asks for -mstrict-align.
var alignStrictly bool

func (arm64Front) machineOption(o *options, arg, rest string) error {
	switch rest { // these are the linker's (erratum.go)
	case "fix-cortex-a53-843419":
		o.machineRepair = a53Full
		return nil
	case "no-fix-cortex-a53-843419":
		o.machineRepair = a53Off
		return nil
	}
	if harmlessM.MatchString(rest) {
		return nil
	}
	name, value, _ := strings.Cut(rest, "=")
	switch name {
	case "arch", "cpu", "tune":
		parts := strings.Split(value, "+")
		list := gccCPUs
		if name == "arch" {
			list = gccArches
		}
		if _, apple := appleCPUs[parts[0]]; apple && name != "arch" {
			// A processor of Macs, which clang has a name for and gcc
			// has not: for macOS only (chooseTarget).
			o.target.sdkArg = arg
		} else if !slices.Contains(strings.Fields(list), parts[0]) {
			return fmt.Errorf("unknown value '%s' for '-m%s'", value, name)
		}
		if name == "tune" && len(parts) > 1 {
			return fmt.Errorf("unknown value '%s' for '-m%s'", value, name)
		}
		noFP := false
		for _, ext := range parts[1:] {
			if !slices.Contains(strings.Fields(gccExtensions), strings.TrimPrefix(ext, "no")) {
				return fmt.Errorf("invalid feature modifier '%s' in '%s'", ext, arg)
			}
			switch ext {
			case "nofp":
				noFP = true
			case "fp", "simd":
				noFP = false
			}
		}
		if noFP {
			return fmt.Errorf("%s: %s", arg, needsFPRegisters)
		}
		o.machineArch(name, value)
		return nil
	}
	switch {
	case rest == "general-regs-only":
		return fmt.Errorf("%s: %s", arg, needsFPRegisters)
	case name == "branch-protection" || name == "tls-dialect":
		o.ignored(arg, "no effect on the code gaston emits")
	case rest == "fix-cortex-a53-835769":
		o.ignored(arg, "gaston has no workaround for this erratum")
	case rest == "strict-align":
		alignStrictly = true
		o.note("%s: gaston still reads and writes members of packed structures unaligned, "+
			"and copies structures and unions several bytes at a time whatever their alignment", arg)
	case rest == "no-strict-align":
		alignStrictly = false
	case name == "abi":
		return fmt.Errorf("%s: not supported: only the lp64 ABI is", arg)
	default:
		return fmt.Errorf("unrecognized command-line option '%s'", arg)
	}
	return nil
}
