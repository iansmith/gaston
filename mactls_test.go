package main

import (
	"bytes"
	"debug/macho"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// mactls_test.go: thread-local variables for macOS (GAST-150).
//
// The program is testdata/mac/tls_main.c with tls_other.c: four threads and
// the first one write their own copies of variables that begin with a value
// and as zero, of the same file, of the other one and of one function. What
// it prints is in tls.want. Nothing in it depends on the system: it is what
// the program prints on Linux, compiled by gcc, by clang and by gaston, and
// on a Mac the program of clang alone is held to it like the others.
//
// On Linux the object files are read, beside clang's, and linked by gaston's
// linker and by LLVM's (TestMacOSLinkPrograms has them). On a Mac the program
// runs, with each file compiled by gaston and by clang, linked by the cc of
// the Mac and by gaston.

var macThreadSources = []string{"testdata/mac/tls_main.c", "testdata/mac/tls_other.c"}

// clangStatic is the name that clang gives a static variable of a function:
// _calls.n for n of calls, where gaston has ___static_calls_n. Go's
// debug/macho takes the "_" off a name with a dot in it.
var clangStatic = regexp.MustCompile(`^_?([A-Za-z]\w*)\.(\w+)`)

// threadSymbols is what "nm -m" says of the symbols of f that have to do with
// thread-local variables: those in the sections of such variables, and the
// function of the system that their descriptors name. A static variable of a
// function is under the name that gaston gives it.
func threadSymbols(f *macho.File) map[string]string {
	of := map[string]string{}
	for name, kind := range machoKinds(f) {
		// ltmp1 is a name that clang gives the start of a section.
		if (strings.Contains(kind, ",__thread_") || name == machoThreadBoot) && !strings.HasPrefix(name, "ltmp") {
			of[clangStatic.ReplaceAllString(name, "___static_${1}_${2}")] = kind
		}
	}
	return of
}

// threadAccesses are the variables that the code of f reaches by the two
// relocations of an access, which must come in pairs. It reads clang's
// object files too, which machoRelocs does not: they have relocations that
// name no symbol.
func threadAccesses(t *testing.T, f *macho.File) map[string]bool {
	t.Helper()
	reached := map[string]bool{}
	count := map[string]int{}
	for _, r := range f.Section("__text").Relocs {
		if r.Type != machoRelTLVPage21 && r.Type != machoRelTLVPageOff12 {
			continue
		}
		if !r.Extern || r.Len != 2 || r.Pcrel != (r.Type == machoRelTLVPage21) {
			t.Errorf("the relocation at %#x of a thread-local variable is %+v", r.Addr, r)
			continue
		}
		name := clangStatic.ReplaceAllString(f.Symtab.Syms[r.Value].Name, "___static_${1}_${2}")
		reached[name] = true
		if r.Type == machoRelTLVPage21 {
			count[name]++
		} else {
			count[name]--
		}
	}
	for name, n := range count {
		if n != 0 {
			t.Errorf("%s: %d more relocations of the page than of the place in it", name, n)
		}
	}
	return reached
}

// TestMacOSThreadObject: the sections, symbols and relocations of a
// thread-local variable in the object file, which are those of clang.
func TestMacOSThreadObject(t *testing.T) {
	llvmTool(t, "clang")
	dir := t.TempDir()
	for _, src := range macThreadSources {
		t.Run(filepath.Base(src), func(t *testing.T) {
			abs, err := filepath.Abs(src)
			if err != nil {
				t.Fatal(err)
			}
			f, _ := machoObject(t, dir, "-w", abs)

			ref := filepath.Join(dir, "clang.o")
			if err := abiClangMachO("-O0").compile(abs, ref); err != nil {
				t.Fatal(err)
			}
			cf, err := macho.Open(ref)
			if err != nil {
				t.Fatal(err)
			}
			defer cf.Close()

			// The sections of clang's, with the same types; what a
			// thread gets zeroed is in no file, so it is behind the
			// others.
			for name, want := range map[string]uint32{"__thread_data": machoSecTLVRegular, "__thread_vars": machoSecTLVVariables, "__thread_bss": machoSecTLVZerofill} {
				s, cs := f.Section(name), cf.Section(name)
				if s == nil || cs == nil {
					t.Fatalf("section %s: gaston has it: %v, clang has it: %v", name, s != nil, cs != nil)
				}
				if s.Seg != "__DATA" || s.Flags != want || s.Flags != cs.Flags || s.Size != cs.Size {
					t.Errorf("%s,%s has flags %#x and %d bytes; clang's has flags %#x and %d bytes", s.Seg, name, s.Flags, s.Size, cs.Flags, cs.Size)
				}
			}
			if last := f.Sections[len(f.Sections)-1]; last.Name != "__thread_bss" {
				t.Errorf("the last section is %s, want __thread_bss, of which the file holds nothing", last.Name)
			}

			// The symbols: the name of a variable is at its descriptor,
			// and its first value has a name that no other file sees.
			diffMaps(t, "symbols of thread-local variables (gaston's, clang's)", threadSymbols(f), threadSymbols(cf))

			// The descriptors: three words each, zero in the file, with
			// the function of the system at the first and the place of
			// the variable at the third.
			vars := f.Section("__thread_vars")
			raw, err := vars.Data()
			if err != nil {
				t.Fatal(err)
			}
			if len(raw)%machoThreadVarLen != 0 || !bytes.Equal(raw, make([]byte, len(raw))) {
				t.Errorf("__thread_vars is %d bytes, which are not all zero or not descriptors of %d bytes", len(raw), machoThreadVarLen)
			}
			at := map[uint32]string{}
			for _, r := range vars.Relocs {
				if r.Type != machoRelUnsigned || r.Len != 3 || r.Pcrel || !r.Extern {
					t.Errorf("__thread_vars: the relocation at %#x is %+v", r.Addr, r)
					continue
				}
				at[r.Addr] = f.Symtab.Syms[r.Value].Name
			}
			descriptors := 0
			for _, s := range f.Symtab.Syms {
				if s.Sect == 0 || f.Sections[s.Sect-1] != vars {
					continue
				}
				descriptors++
				off := uint32(s.Value - vars.Addr)
				if at[off] != machoThreadBoot || at[off+16] != s.Name+machoThreadInit {
					t.Errorf("the descriptor of %s names %q and %q", s.Name, at[off], at[off+16])
				}
			}
			if descriptors*machoThreadVarLen != len(raw) || len(at) != 2*descriptors {
				t.Errorf("%d descriptors in %d bytes with %d relocations", descriptors, len(raw), len(at))
			}

			// The code: an access is the two relocations of the word
			// that holds the address of the descriptor, to the same
			// variables that clang's code reaches so.
			diffMaps(t, "variables that the code reaches (gaston's, clang's)", threadAccesses(t, f), threadAccesses(t, cf))
			machoRelocs(t, f) // which checks each relocation of the file

			llvmReads(t, filepath.Join(dir, "out.o"), []string{"llvm-objdump", "--macho", "-d", "-r"}, []string{"llvm-nm", "-m"})
		})
	}
}

// TestMacOSThreadErrors: what a thread-local variable cannot be, and what the
// code generator's stand-ins for the relocations of an access are not: those
// of the descriptors of ELF, which assembly for Linux may name.
func TestMacOSThreadErrors(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"__thread int v;\nint *p = &v;\n", "the address of thread-local 'v' is not a constant"},
		{"__thread int v __attribute__((section(\"__DATA,__mine\")));\n", "thread-local 'v' cannot be placed in section"},
		{"extern __thread int v;\nvoid f(void) { __asm__(\"adrp x0, :tlsdesc:v\\n ldr x0, [x0, :tlsdesc_lo12:v]\"); }\n", "is not written for macOS yet"},
	} {
		dir := tree(t, map[string]string{"a.c": c.src})
		r := runIn(t, dir, driverBin(t), macTarget, "-c", "a.c")
		if r.status == 0 || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%q: status %d, and it says %q; want an error with %q", c.src, r.status, r.stderr, c.want)
		}
		if fileExists(filepath.Join(dir, "a.o")) {
			t.Errorf("%q: a.o was written", c.src)
		}
	}
}

// TestMacOSObjectOfNoSize: an object of no size has a symbol and an address,
// thread-local or not, though its section has nothing in it.
func TestMacOSObjectOfNoSize(t *testing.T) {
	dir := tree(t, map[string]string{"a.c": "__thread int e[0];\nint z[0];\nint f(void) { return (int)sizeof e + (e == z); }\n"})
	f, _ := machoObject(t, dir, "-w", "a.c")
	kinds := machoKinds(f)
	for name, want := range map[string]string{"_e": "(__DATA,__thread_vars) external", "_e" + machoThreadInit: "(__DATA,__thread_bss) non-external",
		"_z": "(__DATA,__bss) external"} {
		if kinds[name] != want {
			t.Errorf("%s is %q, want %q", name, kinds[name], want)
		}
	}
}

// TestMacOSRunThreads: the program on a Mac. Each file is compiled once by
// each compiler; every pairing of them is linked by the cc of the Mac and by
// gaston, and prints tls.want.
func TestMacOSRunThreads(t *testing.T) {
	needMac(t)
	runPairings(t, macThreadSources, "testdata/mac/tls.want")
}

// runPairings runs a program of two files on a Mac. Each file is compiled once
// by gaston, by clang -O0 and by clang -O2; every pairing of them is linked by
// the cc of the Mac, which must have nothing to say, and by gaston, and
// prints what the file want has.
func runPairings(t *testing.T, srcs []string, wantFile string) {
	t.Helper()
	runPairingsOf(t, []abiCC{abiClangMachO("-O0"), abiGastonMachO(t), abiClangMachO("-O2")}, srcs, wantFile)
}

// runPairingsOf is runPairings with the compilers ccs, and with forGaston
// after the two files where gaston links them.
func runPairingsOf(t *testing.T, ccs []abiCC, srcs []string, wantFile string, forGaston ...string) {
	t.Helper()
	want, err := os.ReadFile(wantFile)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	objs := make([][]string, len(ccs))
	for i, cc := range ccs {
		for _, src := range srcs {
			obj := filepath.Join(dir, cc.name+"-"+strings.TrimSuffix(filepath.Base(src), ".c")+".o")
			if err := cc.compile(src, obj); err != nil {
				t.Fatalf("%s: compile %s: %v", cc.name, src, err)
			}
			objs[i] = append(objs[i], obj)
		}
	}
	for i, first := range ccs {
		for j, second := range ccs {
			t.Run(first.name+"_with_"+second.name, func(t *testing.T) {
				printsWhenLinked(t, string(want), forGaston, objs[i][0], objs[j][1])
			})
		}
	}
}

// runEach runs a program of one file on a Mac: compiled by each of ccs, and
// linked both ways with more after it, it prints want.
func runEach(t *testing.T, ccs []abiCC, src, want string, more ...string) {
	t.Helper()
	dir := t.TempDir()
	for _, cc := range ccs {
		t.Run(cc.name, func(t *testing.T) {
			obj := filepath.Join(dir, cc.name+".o")
			if err := cc.compile(src, obj); err != nil {
				t.Fatal(err)
			}
			printsWhenLinked(t, want, nil, append([]string{obj}, more...)...)
		})
	}
}

// printsWhenLinked links the files, with the options among them, by the cc
// of the Mac and by gaston, which is given forGaston too: both programs print
// want.
func printsWhenLinked(t *testing.T, want string, forGaston []string, args ...string) {
	t.Helper()
	for _, prog := range linkedWith(t, t.TempDir(), forGaston, args...) {
		if got := runProgram(t, prog); got != want {
			t.Errorf("%s: not what is wanted: %s", filepath.Base(prog), firstDifference(got, want))
		}
	}
}

// linkedBothWays links the files, with the options among them, into two
// programs in dir: one by the cc of the Mac, which must have nothing to say,
// and one by gaston.
func linkedBothWays(t *testing.T, dir string, args ...string) []string {
	t.Helper()
	return linkedWith(t, dir, nil, args...)
}

// linkedWith is linkedBothWays, with forGaston after the rest where gaston
// links: what the cc of the Mac adds to every program by itself.
func linkedWith(t *testing.T, dir string, forGaston []string, args ...string) []string {
	t.Helper()
	byCC := filepath.Join(dir, "linked-by-cc")
	if out, err := exec.Command("cc", append([]string{"-o", byCC}, args...)...).CombinedOutput(); err != nil || len(out) > 0 {
		t.Fatalf("cc links: %v\n%s", err, out)
	}
	byGaston := filepath.Join(dir, "linked-by-gaston")
	gastonLinks(t, byGaston, append(slices.Clone(args), forGaston...)...)
	return []string{byCC, byGaston}
}
