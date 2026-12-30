package main

import (
	"bytes"
	"debug/macho"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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

// threadSymbols is what "nm -m" says of the symbols of f that have to do with
// thread-local variables: those in the sections of such variables, and the
// function of the system that their descriptors name.
func threadSymbols(f *macho.File) map[string]string {
	of := map[string]string{}
	for name, kind := range machoKinds(f) {
		// ltmp1 is a name that clang gives the start of a section.
		if (strings.Contains(kind, ",__thread_") || name == "__tlv_bootstrap") && !strings.HasPrefix(name, "ltmp") {
			of[name] = kind
		}
	}
	return of
}

// threadAccesses are the variables that the code of f reaches by the two
// relocations of an access, which must come in pairs.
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
		name := f.Symtab.Syms[r.Value].Name
		if strings.Contains(name, "calls") {
			continue // the variable of a function: see the symbols
		}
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
			f, data := machoObject(t, dir, "-w", abs)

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
			flags := map[string]uint32{"__thread_data": machoSecTLVRegular, "__thread_vars": machoSecTLVVariables, "__thread_bss": machoSecTLVZerofill}
			var vars *macho.Section
			for name, want := range flags {
				s, cs := f.Section(name), cf.Section(name)
				if s == nil || cs == nil {
					t.Fatalf("section %s: gaston has it: %v, clang has it: %v", name, s != nil, cs != nil)
				}
				if s.Seg != "__DATA" || s.Flags != want || s.Flags != cs.Flags || s.Size != cs.Size {
					t.Errorf("%s,%s has flags %#x and %d bytes; clang's has flags %#x and %d bytes", s.Seg, name, s.Flags, s.Size, cs.Flags, cs.Size)
				}
				if name == "__thread_vars" {
					vars = s
				}
			}
			if last := f.Sections[len(f.Sections)-1]; last.Name != "__thread_bss" {
				t.Errorf("the last section is %s, want __thread_bss, of which the file holds nothing", last.Name)
			}

			// The symbols: the name of a variable is at its descriptor,
			// and its first value has a name that no other file sees.
			// A variable of one function has a name of the compiler's
			// own, so those are counted and not compared.
			named := func(of map[string]string) (map[string]string, int) {
				n := 0
				for name := range of {
					if strings.Contains(name, "calls") {
						delete(of, name)
						n++
					}
				}
				return of, n
			}
			got, inFunc := named(threadSymbols(f))
			want, wantInFunc := named(threadSymbols(cf))
			diffMaps(t, "symbols of thread-local variables (gaston's, clang's)", got, want)
			if inFunc != wantInFunc {
				t.Errorf("%d symbols for the variable of a function, clang has %d", inFunc, wantInFunc)
			}

			// The descriptors: three words each, zero in the file, with
			// the function of the system at the first and the place of
			// the variable at the third.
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

			// LLVM's tools read it.
			obj := filepath.Join(dir, "gaston.o")
			if err := os.WriteFile(obj, data, 0o666); err != nil {
				t.Fatal(err)
			}
			for _, tool := range [][]string{{"llvm-objdump", "--macho", "-d", "-r"}, {"llvm-nm", "-m"}} {
				if out, err := exec.Command(llvmTool(t, tool[0]), append(tool[1:], obj)...).CombinedOutput(); err != nil || bytes.Contains(out, []byte("error:")) || bytes.Contains(out, []byte("warning:")) {
					t.Errorf("%s: %v\n%s", strings.Join(tool, " "), err, firstLines(string(out), 12))
				}
			}
		})
	}
}

// TestMacOSThreadErrors: what a thread-local variable cannot be.
func TestMacOSThreadErrors(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"__thread int v;\nint *p = &v;\n", "the address of thread-local 'v' is not a constant"},
		{"__thread int v __attribute__((section(\"__DATA,__mine\")));\n", "thread-local 'v' cannot be placed in section"},
	} {
		dir := tree(t, map[string]string{"a.c": c.src})
		r := runIn(t, dir, driverBin(t), macTarget, "-c", "a.c")
		if r.status == 0 || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%q: status %d, and it says %q; want an error with %q", c.src, r.status, r.stderr, c.want)
		}
	}
}

// macThreadWant is what the program prints.
func macThreadWant(t *testing.T) string {
	t.Helper()
	want, err := os.ReadFile("testdata/mac/tls.want")
	if err != nil {
		t.Fatal(err)
	}
	return string(want)
}

// runThreads runs the program with each file by each compiler, linked by
// link, and compares with tls.want.
func runThreads(t *testing.T, link func(*testing.T, []string, []abiCC) string) {
	want := macThreadWant(t)
	ccs := []abiCC{abiClangMachO("-O0"), abiGastonMachO(t), abiClangMachO("-O2")}
	for _, first := range ccs {
		for _, second := range ccs {
			t.Run(fmt.Sprintf("%s_with_%s", first.name, second.name), func(t *testing.T) {
				if got := link(t, macThreadSources, []abiCC{first, second}); got != want {
					t.Errorf("not what tls.want has: %s", firstDifference(got, want))
				}
			})
		}
	}
}

// TestMacOSRunThreads: the program on a Mac, linked by the cc of the Mac.
func TestMacOSRunThreads(t *testing.T) {
	needMac(t)
	runThreads(t, runOnMac)
}

// TestMacOSLinkRunsThreads: the same, linked by gaston.
func TestMacOSLinkRunsThreads(t *testing.T) {
	needMac(t)
	runThreads(t, runOnMacLinked)
}
