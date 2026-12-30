// armfeature.go — the architecture that the code of a function is for: what
// -march=, -mcpu=, #pragma GCC target and __attribute__((target)) say.
//
// gaston's own code needs no more than ARMv8.0 whatever they say. The
// architecture decides which intrinsics of <arm_neon.h> and <arm_acle.h> a
// function may use, which macros are predefined, and whether the arithmetic of
// _Float16 is that of the type or of float (excess.go).
//
// The names, what each brings with it and the messages are those of gcc 13,
// found by asking it (TestTargetMacros, TestNeonFeatures).
package main

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// An armTarget is an architecture with its extensions.
type armTarget struct {
	arch string // a name of gccArches
	has  armSet
}

// An armSet is a set of the features in armFeatures, by their place there.
type armSet uint64

// armFeatures lists the features, each with those that it needs: they come
// with it, and it goes when one of them does, but for one with a "~", without
// which it is of no use and comes back with it. The first lines have the
// extensions that gcc has a name for, but for "crypto", which stands for
// several; the last has what comes with a version of the architecture only,
// and "nofml", which says that fp16fml has been taken away.
var armFeatures = strings.Fields(`fp simd:fp crc lse fp16:fp rcpc rdma:~simd
dotprod:simd aes:simd sha2:simd sha3:sha2 sm4:simd fp16fml:~simd,fp16 sve:simd,fp16 profile rng memtag sb ssbs
predres sve2:sve sve2-sm4:sve2,sm4 sve2-aes:sve2,aes sve2-sha3:sve2,sha3 sve2-bitperm:sve2 tme i8mm:simd
f32mm:sve f64mm:sve bf16:fp flagm pauth ls64 mops cssc
fcma:~simd jscvt:~fp frintts:~fp nofml bti v8.1 v8.2 v8.3 v8.4 v8.5 v8.6 v8.7 v8.8 v9 v9.1 v9.2 v9.3`)

// armSets has for each feature what it brings, and what goes with it, itself
// in both.
var armSets = sync.OnceValue(func() (sets struct{ on, off map[string]armSet }) {
	sets.on, sets.off = map[string]armSet{}, map[string]armSet{}
	for i, f := range armFeatures {
		name, needs, _ := strings.Cut(f, ":")
		on, with := armSet(1)<<i, armSet(1)<<i
		if needs != "" {
			for _, n := range strings.Split(needs, ",") {
				n, loose := strings.CutPrefix(n, "~")
				on |= sets.on[n]
				if !loose {
					with |= sets.on[n]
				}
			}
		}
		sets.on[name] = on
		for j, other := range armFeatures[:i+1] {
			if with&(armSet(1)<<j) != 0 {
				other, _, _ = strings.Cut(other, ":")
				sets.off[other] |= armSet(1) << i
			}
		}
	}
	// The extension of several names.
	sets.on["crypto"] = sets.on["aes"] | sets.on["sha2"]
	sets.off["crypto"] = sets.off["aes"] | sets.off["sha2"] | sets.off["sm4"]
	return sets
})

// with reports whether t has all the features, separated by spaces.
func (t armTarget) with(features string) bool {
	for _, f := range strings.Fields(features) {
		if need := armSets().on[f]; t.has&need != need {
			return false
		}
	}
	return true
}

// allows reports whether a function for t may use the intrinsic f. That is
// decided by the target that gcc's header has for f, which must be a part of
// the function's: for what has no extension of its own it is the version of
// the architecture that brought it, with all that this has.
func (t armTarget) allows(f *neonFunc) bool {
	need := armTarget{}
	vector, brain := false, false
	for _, s := range append([]neonShape{f.result}, f.params...) {
		vector = vector || s.n > 0 || s.ptr != ""
		brain = brain || s.short() == "bf16"
	}
	switch feature := f.row.feature; {
	case theNeonFuncs().acle[f.name] == f:
	case !vector && (feature == "fp16" || feature == "bf16"): // of <arm_fp16.h> and <arm_bf16.h>
	case brain && strings.HasPrefix(f.name, "vreinterpret"): // these gcc declares for all
	case brain:
		need.has = armSets().on["simd"] | armSets().on["bf16"]
	default:
		need.has = armSets().on["simd"]
	}
	for _, name := range strings.Fields(f.row.feature) {
		switch name {
		case "fcma", "jscvt":
			need.has |= archTarget("armv8.3-a").has
		case "frintts":
			need.has |= archTarget("armv8.5-a").has
		default:
			need.has |= armSets().on[name]
		}
	}
	return t.has&need.has == need.has
}

// armArches is what each version of the architecture adds to the one before
// it.
var armArches = []struct{ name, after, adds string }{
	{"armv8-a", "", "simd"},
	{"armv8.1-a", "armv8-a", "v8.1 crc lse rdma"},
	{"armv8.2-a", "armv8.1-a", "v8.2"},
	{"armv8.3-a", "armv8.2-a", "v8.3 pauth rcpc fcma jscvt"},
	{"armv8.4-a", "armv8.3-a", "v8.4 dotprod flagm"},
	{"armv8.5-a", "armv8.4-a", "v8.5 sb ssbs predres frintts bti"},
	{"armv8.6-a", "armv8.5-a", "v8.6 i8mm bf16"},
	{"armv8.7-a", "armv8.6-a", "v8.7 ls64"},
	{"armv8.8-a", "armv8.7-a", "v8.8 mops"},
	{"armv8-r", "armv8.4-a", ""},
	{"armv9-a", "armv8.5-a", "v9 sve2"},
	{"armv9.1-a", "armv9-a", "v8.6 i8mm bf16 v9.1"},
	{"armv9.2-a", "armv9.1-a", "v8.7 ls64 v9.2"},
	{"armv9.3-a", "armv9.2-a", "v8.8 mops v9.3"},
}

// armCPUs is the architecture of each processor.
var armCPUs = sync.OnceValue(func() map[string]string {
	cpus := map[string]string{}
	for _, line := range strings.Split(`armv8-a: generic xgene1
armv8-a+crc: cortex-a34 cortex-a35 cortex-a53 cortex-a57 cortex-a72 cortex-a73 cortex-a57.cortex-a53 cortex-a72.cortex-a53 cortex-a73.cortex-a35 cortex-a73.cortex-a53
armv8-a+crc+crypto: thunderx thunderxt88p1 thunderxt88 octeontx octeontx81 octeontx83 thunderxt81 thunderxt83 emag exynos-m1 phecda
armv8-a+crc+rdma+crypto: falkor qdf24xx
armv8.1-a+crypto: thunderx2t99p1 vulcan thunderx2t99
armv8.2-a+fp16+rcpc+dotprod: cortex-a55 cortex-a75 cortex-a76 cortex-a75.cortex-a55 cortex-a76.cortex-a55
armv8.2-a+fp16+rcpc+dotprod+ssbs: cortex-a76ae cortex-a77 cortex-a65 cortex-a65ae neoverse-e1
armv8.2-a+fp16+rcpc+dotprod+profile+ssbs: cortex-a78 cortex-a78ae cortex-x1
armv8.2-a+fp16+rcpc+dotprod+profile+ssbs+flagm+pauth: cortex-a78c
armv8.2-a+fp16+rcpc+dotprod+profile+ssbs+pauth: cortex-x1c
armv8.2-a+fp16+rcpc+dotprod+profile: neoverse-n1 ares
armv8.2-a+crypto+profile: octeontx2 octeontx2t98 octeontx2t96 octeontx2t93 octeontx2f95 octeontx2f95n octeontx2f95mm
armv8.2-a+sve: a64fx
armv8.2-a+fp16+crypto: tsv110
armv8.3-a+aes+sha3+sm4: thunderx3t110
armv8.4-a+sve+profile+rng+ssbs+i8mm+bf16: neoverse-v1 zeus neoverse-512tvb
armv8.4-a+crypto: saphira
armv8.6-a+fp16+aes+sha3+rng: ampere1
armv8.6-a+fp16+aes+sha3+sm4+rng+memtag: ampere1a
armv8-r: cortex-r82
armv9-a+memtag+sve2-bitperm+i8mm+bf16: cortex-a510 cortex-a710 cortex-a715 cortex-x2 cortex-x3
armv9-a+profile+rng+memtag+sve2-bitperm+i8mm+bf16: neoverse-n2 cobalt-100 neoverse-v2 demeter
armv9-a+profile+sve2-sm4+sve2-aes+sve2-sha3+sve2-bitperm+i8mm+bf16: grace`, "\n") {
		arch, names, _ := strings.Cut(line, ": ")
		for _, name := range strings.Fields(names) {
			cpus[name] = arch
		}
	}
	return cpus
})

// archTarget returns the architecture of the name without extensions.
func archTarget(name string) armTarget {
	if name == "native" {
		return nativeTarget()
	}
	t := armTarget{arch: name}
	for name != "" {
		i := slices.IndexFunc(armArches, func(a struct{ name, after, adds string }) bool { return a.name == name })
		if i < 0 {
			panic("no architecture " + name)
		}
		for _, f := range strings.Fields(armArches[i].adds) {
			t.has |= armSets().on[f]
		}
		name = armArches[i].after
	}
	return t.implied()
}

// appleCPUs are the processors of Macs by the names that clang has for them
// (gcc has none), each with its architecture and what it has of a later one.
// apple-m1 is what clang makes code for when a command for macOS names no
// processor: the oldest that macOS on arm64 runs on.
var appleCPUs = map[string]struct{ arch, later string }{
	"apple-m1": {"armv8.4-a+aes+sha3+fp16+fp16fml", "frintts bti"},
	"apple-m2": {"armv8.6-a+aes+sha3+fp16+fp16fml", ""},
	"apple-m3": {"armv8.6-a+aes+sha3+fp16+fp16fml", ""},
}

// macDefaultCPU is the processor of a command for macOS that names none.
const macDefaultCPU = "apple-m1"

// cpuTarget returns the architecture of a processor.
func cpuTarget(name string) armTarget {
	if name == "native" {
		return nativeTarget()
	}
	spec, later := armCPUs()[name], ""
	if apple, ok := appleCPUs[name]; ok {
		spec, later = apple.arch, apple.later
	}
	arch, extensions, _ := strings.Cut(spec, "+")
	t := archTarget(arch)
	if extensions != "" {
		t, _ = t.extended("+" + extensions)
	}
	for _, f := range strings.Fields(later) {
		t.has |= armSets().on[f]
	}
	return t
}

// linuxFeatures has the names by which Linux tells the features of a processor
// and that are not gcc's.
var linuxFeatures = map[string]string{
	"asimd": "simd", "crc32": "crc", "atomics": "lse", "asimdhp": "fp16", "lrcpc": "rcpc", "asimdrdm": "rdma",
	"asimddp": "dotprod", "asimdfhm": "fp16fml", "paca": "pauth", "frint": "frintts", "svei8mm": "", "svebf16": "",
	"sveaes": "sve2-aes", "svesha3": "sve2-sha3", "svesm4": "sve2-sm4", "svebitperm": "sve2-bitperm",
}

// nativeTarget returns the architecture of the processor that gaston runs on.
func nativeTarget() armTarget {
	if runtime.GOOS == "darwin" {
		// Which Mac it is, is not asked: each has what the first has.
		return cpuTarget(macDefaultCPU)
	}
	t := archTarget("armv8-a")
	info, err := os.ReadFile("/proc/cpuinfo")
	if err != nil {
		return t
	}
	for _, line := range strings.Split(string(info), "\n") {
		name, list, _ := strings.Cut(line, ":")
		if strings.TrimSpace(name) != "Features" {
			continue
		}
		for _, f := range strings.Fields(list) {
			if g, ok := linuxFeatures[f]; ok {
				f = g
			}
			t.has |= armSets().on[f] // nothing for a name that is not known
		}
		break
	}
	if t.with("sve2") {
		t.arch = "armv9-a"
	}
	return t
}

// extended returns t with the extensions "+a+nob". bad is the first that gcc
// does not know, or "" if it is empty; ok is then false.
func (t armTarget) extended(extensions string) (_ armTarget, bad error) {
	for _, ext := range strings.Split(extensions, "+")[1:] {
		name := strings.TrimPrefix(ext, "no")
		if !slices.Contains(strings.Fields(gccExtensions), name) {
			return t, badExtension(ext)
		}
		if name != ext {
			t.has &^= armSets().off[name]
			if name == "fp16" || name == "fp16fml" {
				t.has |= armSets().on["nofml"]
			}
			continue
		}
		t.has |= armSets().on[name]
		if name == "fp16fml" {
			t.has &^= armSets().on["nofml"]
		}
		t = t.implied()
	}
	return t, nil
}

// implied returns t with what gcc adds: from v8.4 on the multiplications of
// half floats come with their arithmetic, unless they have been taken away.
func (t armTarget) implied() armTarget {
	if t.with("fp16 simd v8.4") && !t.with("nofml") {
		t.has |= armSets().on["fp16fml"]
	}
	return t
}

type badExtension string

func (b badExtension) Error() string { return "invalid feature modifier '" + string(b) + "'" }

// ── the command ───────────────────────────────────────────────────────────────

// commandTarget is what -march= and -mcpu= say. The former counts if both are
// there.
var commandTarget = archTarget("armv8-a")

// machineArch keeps the value of -march= or -mcpu=, which has been checked.
func (o *options) machineArch(option, value string) {
	name, extensions, _ := strings.Cut(value, "+")
	t := armTarget{}
	switch {
	case option == "arch":
		t, o.archGiven = archTarget(name), true
	case option == "cpu":
		o.cpuGiven = true
		if o.archGiven {
			return
		}
		t = cpuTarget(name)
	default:
		return
	}
	if extensions != "" {
		t, _ = t.extended("+" + extensions)
	}
	commandTarget = t
}

// ── the macros ────────────────────────────────────────────────────────────────

// armMacros lists the macros that depend on the architecture, each with its
// value and the features that it needs. gaston has no intrinsics for the
// scalable vectors, the tags of memory and the 64-byte loads, and does not say
// what programs would take for them: __ARM_FEATURE_SVE and those that begin
// so, __ARM_FEATURE_SVE2 and those, __ARM_FEATURE_MEMORY_TAGGING and
// __ARM_FEATURE_LS64.
var armMacros = []struct{ name, value, needs string }{
	{"__ARM_FP", "14", "fp"},
	{"__ARM_FP16_FORMAT_IEEE", "1", "fp"},
	{"__ARM_FP16_ARGS", "1", "fp"},
	{"__ARM_FEATURE_FMA", "1", "fp"},
	{"__ARM_NEON", "1", "simd"},
	{"__ARM_FEATURE_NUMERIC_MAXMIN", "1", "simd"},
	{"__ARM_FEATURE_CRC32", "1", "crc"},
	{"__ARM_FEATURE_ATOMICS", "1", "lse"},
	{"__ARM_FEATURE_QRDMX", "1", "rdma"},
	{"__ARM_FEATURE_DOTPROD", "1", "dotprod"},
	{"__ARM_FEATURE_COMPLEX", "1", "fcma"},
	{"__ARM_FEATURE_JCVT", "1", "jscvt"},
	{"__ARM_FEATURE_FRINT", "1", "frintts"},
	{"__ARM_FEATURE_PAUTH", "1", "pauth"},
	{"__ARM_FEATURE_BTI", "1", "bti"},
	{"__ARM_FEATURE_RCPC", "1", "rcpc"},
	{"__ARM_FEATURE_AES", "1", "aes"},
	{"__ARM_FEATURE_SHA2", "1", "sha2"},
	{"__ARM_FEATURE_CRYPTO", "1", "aes sha2"},
	{"__ARM_FEATURE_SHA3", "1", "sha3"},
	{"__ARM_FEATURE_SHA512", "1", "sha3"},
	{"__ARM_FEATURE_SM3", "1", "sm4"},
	{"__ARM_FEATURE_SM4", "1", "sm4"},
	{"__ARM_FEATURE_FP16_SCALAR_ARITHMETIC", "1", "fp16"},
	{"__ARM_FEATURE_FP16_VECTOR_ARITHMETIC", "1", "fp16 simd"},
	{"__ARM_FEATURE_FP16_FML", "1", "fp16fml"},
	{"__ARM_FEATURE_MATMUL_INT8", "1", "i8mm"},
	{"__ARM_FEATURE_BF16", "1", "bf16"},
	{"__ARM_FEATURE_BF16_SCALAR_ARITHMETIC", "1", "bf16"},
	{"__ARM_FEATURE_BF16_VECTOR_ARITHMETIC", "1", "bf16 simd"},
	{"__ARM_FEATURE_RNG", "1", "rng"},
	{"__ARM_FEATURE_TME", "1", "tme"},
}

// macros returns the directives that make the predefined macros those of t.
func (t armTarget) macros() string {
	var b strings.Builder
	define := func(name, value string, on bool) {
		b.WriteString("#undef " + name + "\n")
		if on {
			b.WriteString("#define " + name + " " + value + "\n")
		}
	}
	for _, m := range armMacros {
		define(m.name, m.value, t.with(m.needs))
	}
	version := "8"
	if t.with("v9") {
		version = "9"
	}
	define("__ARM_ARCH", version, true)
	profile := "65" // 'A'
	if t.arch == "armv8-r" {
		profile = "82"
	}
	define("__ARM_ARCH_PROFILE", profile, true)
	method := "0"
	if t.with("fp16") {
		method = "16"
	}
	define("__FLT_EVAL_METHOD__", method, true)
	define("__FLT_EVAL_METHOD_C99__", method, true)
	define("__FLT_EVAL_METHOD_TS_18661_3__", method, true)
	return b.String()
}

// ── the attribute and the pragma ──────────────────────────────────────────────

// text is t for the lexer, and parseTarget reads it.
func (t armTarget) text() string { return t.arch + ":" + strconv.FormatUint(uint64(t.has), 16) }

func parseTarget(s string) (t armTarget, ok bool) {
	arch, has, ok := strings.Cut(s, ":")
	n, err := strconv.ParseUint(has, 16, 64)
	return armTarget{arch, armSet(n)}, ok && err == nil
}

// harmlessTargets are what a target attribute can ask for that changes
// nothing with gaston.
var harmlessTargets = strings.Fields(`general-regs-only fix-cortex-a53-835769 no-fix-cortex-a53-835769
fix-cortex-a53-843419 no-fix-cortex-a53-843419 cmodel=tiny cmodel=small cmodel=large strict-align no-strict-align
omit-leaf-frame-pointer no-omit-leaf-frame-pointer tls-dialect=desc tls-dialect=traditional outline-atomics
no-outline-atomics sign-return-address=none sign-return-address=non-leaf sign-return-address=all
branch-protection=none branch-protection=standard`)

// targetAttribute returns t changed by the string of a target attribute or
// pragma, or gcc's errors.
func (t armTarget) targetAttribute(s string) (_ armTarget, errs []string) {
	if s == "" {
		return t, []string{"malformed 'target()' pragma or attribute"}
	}
	if strings.Contains(","+s+",", ",,") {
		return t, []string{"malformed 'target(\"" + s + "\")' pragma or attribute"}
	}
	for _, item := range strings.Split(s, ",") {
		invalid := "pragma or attribute 'target(\"" + item + "\")' is not valid"
		if strings.HasPrefix(item, "+") {
			next, err := t.extended(item)
			if item == "+" {
				return t, []string{"missing value in 'target()' pragma or attribute", invalid}
			}
			if bad, ok := err.(badExtension); ok {
				err = badExtension(strings.TrimPrefix(string(bad), "no"))
			}
			if err != nil {
				return t, []string{fmt.Sprintf("%v of value '%s' in 'target()' pragma or attribute", err, item), invalid}
			}
			t = next
			continue
		}
		name, value, given := strings.Cut(item, "=")
		first, extensions, _ := strings.Cut(value, "+")
		list := gccCPUs
		if name == "arch" {
			list = gccArches
		}
		switch {
		case (name == "arch" || name == "cpu" || name == "tune") && given:
			// The processors of Macs have names for macOS, as with -mcpu=.
			_, apple := appleCPUs[first]
			known := slices.Contains(strings.Fields(list), first) || apple && name != "arch" && targetSystem.macos
			if first == "native" || !known || name == "tune" && first != value {
				return t, []string{fmt.Sprintf("invalid name '%s' in 'target(\"%s=\")' pragma or attribute", value, name), invalid}
			}
			switch name {
			case "arch":
				t = archTarget(first)
			case "cpu":
				t = cpuTarget(first)
			}
			if first != value {
				next, err := t.extended("+" + extensions)
				if err != nil {
					bad := strings.TrimPrefix(string(err.(badExtension)), "no")
					if err = badExtension(bad); name == "arch" {
						err = fmt.Errorf("invalid feature modifier %s", bad) // without quotes
					}
					return t, []string{fmt.Sprintf("%v of value '%s' in 'target()' pragma or attribute", err, value), invalid}
				}
				t = next
			}
		case slices.Contains(harmlessTargets, item) || name == "branch-protection" && branchProtection(value):
		case !given && slices.Contains(strings.Fields(gccExtensions), bareExtension(name)):
			return t, []string{"arch extension '" + item + "' should be prefixed by '+'"}
		default:
			return t, []string{invalid}
		}
	}
	return t, nil
}

// bareExtension is the first extension of "a+b", without a "no" before it.
func bareExtension(s string) string {
	first, _, _ := strings.Cut(s, "+")
	return strings.TrimPrefix(first, "no")
}

// branchProtection reports whether gcc takes the kinds of -mbranch-protection=.
func branchProtection(value string) bool {
	for _, kind := range strings.Split(value, "+") {
		if !slices.Contains([]string{"pac-ret", "leaf", "b-key", "bti"}, kind) {
			return false
		}
	}
	return true
}

// targetPrefix begins what the preprocessor writes for the lexer where a
// pragma has changed the target: the new one follows, nothing if it is the
// command's, and ")". The first is for the target pragma itself, which cannot
// stand in a function, the other for those that save and restore.
const (
	targetPrefix  = "#pragma GCC target("
	optionsPrefix = "#pragma GCC options("
)

// targetState is what the pragmas so far have set.
type targetState struct {
	now   *armTarget // nil if none is in force
	stack []*armTarget
}

// pragmaTarget executes #pragma GCC target, push_options, pop_options and
// reset_options; toks are the tokens after its name, which is at.
func (p *preprocessor) pragmaTarget(at ppTok, toks []ppTok, line int) []ppTok {
	name := at.text
	at.kind, at.noExpand = ppPragma, true
	if p.cpp {
		at.text = "#pragma GCC " + spell(append([]ppTok{at}, toks...))
		return []ppTok{at}
	}
	s := &p.target
	prefix := optionsPrefix
	switch name {
	case "target":
		prefix = targetPrefix
		t, ok := p.targetStrings(s.current(), toks, line)
		if !ok {
			return nil
		}
		s.now = &t
	case "push_options":
		s.stack = append(s.stack, s.now)
	case "reset_options":
		s.now = nil
	case "pop_options":
		if len(s.stack) == 0 {
			p.warnAt(line, "'#pragma GCC pop_options' without a corresponding '#pragma GCC push_options'")
			return nil
		}
		s.now, s.stack = s.stack[len(s.stack)-1], s.stack[:len(s.stack)-1]
	}
	if name != "target" && len(toks) > 0 {
		p.warnAt(line, "junk at end of '#pragma %s'", name)
	}
	if name == "push_options" {
		return nil
	}
	if now := s.current(); now != p.macrosOf {
		q := *p // which shares the table of the macros, but not what is being read
		q.files, q.base, q.contexts = nil, nil, nil
		q.process(now.macros(), predefined)
		p.macrosOf = now
	}
	at.text = prefix
	if s.now != nil {
		at.text += s.now.text()
	}
	at.text += ")"
	return []ppTok{at}
}

func (s *targetState) current() armTarget {
	if s.now != nil {
		return *s.now
	}
	return commandTarget
}

// targetStrings reads the strings of a target pragma, in parentheses or not,
// and applies them to t.
func (p *preprocessor) targetStrings(t armTarget, toks []ppTok, line int) (armTarget, bool) {
	paren := len(toks) > 0 && toks[0].is("(")
	if paren {
		toks = toks[1:]
	}
	if len(toks) == 0 || toks[0].kind != ppString {
		p.warnAt(line, "'#pragma GCC option' is not a string")
		return t, false
	}
	var list []string
	for {
		text := ""
		for len(toks) > 0 && toks[0].kind == ppString {
			s, _ := attrString(toks[0].text)
			text += s
			toks = toks[1:]
		}
		list = append(list, text)
		if len(toks) == 0 || !toks[0].is(",") {
			break
		}
		toks = toks[1:]
		if len(toks) == 0 || toks[0].kind != ppString {
			break // gcc takes the comma
		}
	}
	if paren {
		if len(toks) == 0 || !toks[0].is(")") {
			p.warnAt(line, "'#pragma GCC target (string [,string]...)' does not have a final ')'")
			return t, false
		}
		toks = toks[1:]
	}
	if len(toks) > 0 {
		p.errorAt(line, "'#pragma GCC target' string is badly formed")
		return t, false
	}
	for _, s := range list {
		next, errs := t.targetAttribute(s)
		for _, e := range errs {
			p.errorAt(line, "%s", e)
		}
		if errs != nil {
			return t, false
		}
		t = next
	}
	return t, true
}

// targetPragma consumes what the preprocessor wrote for one of these pragmas
// at the current position, and reports whether there is one.
func (l *lexer) targetPragma() bool {
	rest, own := strings.CutPrefix(l.src[l.pos:], targetPrefix)
	if !own {
		var ok bool
		if rest, ok = strings.CutPrefix(l.src[l.pos:], optionsPrefix); !ok {
			return false
		}
	}
	end := strings.IndexByte(rest, ')')
	if end < 0 {
		return false
	}
	if own && len(l.frames) > 0 {
		l.Error("'#pragma GCC option' is not allowed inside functions")
	}
	l.target = nil
	if t, ok := parseTarget(rest[:end]); ok {
		l.target = &t
	}
	l.pos = len(l.src) - len(rest) + end + 1
	return true
}

// declaredTarget gives the functions among decls, just reduced, the target of
// the pragma in force and of the attributes attrs. As in gcc one that has
// neither has that of an earlier declaration (finishProgram).
func (l *lexer) declaredTarget(decls []*Node, attrs []declAttr) {
	pragma := l.targetBefore
	if l.prevTok == int(';') || l.prevTok == int('}') {
		pragma = l.target
	}
	for i, n := range decls {
		if !l.declaresFunction(n) {
			continue
		}
		t, given := commandTarget, pragma != nil
		if given {
			t = *pragma
		}
		for _, a := range attrs {
			if a.kind != attrTarget || a.decl != allDeclarators && a.decl != i {
				continue
			}
			given = true
			for _, s := range strings.Split(a.str, "\x00") {
				next, errs := t.targetAttribute(s)
				for _, e := range errs {
					l.Error(e)
				}
				t = next
			}
		}
		if given {
			n.Target = &t
			s := l.symAttrs[n.Name]
			if s == nil {
				s = &SymbolAttrs{}
				l.symAttrs[n.Name] = s
			}
			s.target = &t
		}
	}
}

// targetArgs returns the strings of a target attribute, separated by NUL.
func targetArgs(arg string) (string, bool) {
	var list []string
	for arg != "" {
		end := attrArgEnd(arg)
		s, ok := attrString(strings.TrimSpace(arg[:end]))
		if !ok {
			return "", false
		}
		list = append(list, s)
		arg = strings.TrimPrefix(arg[end:], ",")
	}
	return strings.Join(list, "\x00"), true
}

// attrArgEnd returns where the first argument in arg ends.
func attrArgEnd(arg string) int {
	quoted := false
	for i := 0; i < len(arg); i++ {
		switch {
		case quoted && arg[i] == '\\':
			i++
		case arg[i] == '"':
			quoted = !quoted
		case !quoted && arg[i] == ',':
			return i
		}
	}
	return len(arg)
}

// targetOf returns the target of the function n, the command's for nil.
func targetOf(n *Node) armTarget {
	if n != nil && n.Target != nil {
		return *n.Target
	}
	return commandTarget
}
