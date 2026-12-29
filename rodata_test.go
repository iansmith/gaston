package main

import (
	"debug/elf"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
)

// objectSections returns, for every object that the file defines, the name
// of its section and whether a program can write there; "COMMON" for a common
// symbol. The names that the compilers make up are brought to one form: a
// static local is its own name, a compound literal the n-th of the file.
func objectSections(t *testing.T, path string) map[string]string {
	t.Helper()
	f, err := elf.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	syms, err := f.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	found := make(map[string]string)
	for _, s := range syms {
		if typ := elf.ST_TYPE(s.Info); typ != elf.STT_OBJECT && typ != elf.STT_TLS || s.Section == elf.SHN_UNDEF {
			continue
		}
		name := s.Name
		if strings.HasPrefix(name, "$") {
			continue // a mapping symbol of gcc's
		}
		if gcc, _, isLocal := strings.Cut(name, "."); isLocal {
			name = gcc // "l_static.3", "__compound_literal.0"
		}
		name = strings.TrimPrefix(name, "__static_use_")
		if strings.HasPrefix(name, "__static_lit") {
			name = "__compound_literal"
		}
		where := "COMMON"
		if s.Section != elf.SHN_COMMON {
			sec := f.Sections[s.Section]
			where = sec.Name + " read-only"
			if sec.Flags&elf.SHF_WRITE != 0 {
				where = sec.Name + " writable"
			}
		}
		if name == "__compound_literal" {
			found["compound literals"] += where + "; " // in the order of the file
			continue
		}
		found[name] = where
	}
	return found
}

// TestRodataSections: every object of sections.c, const or not, with an
// initializer or without, with addresses in it or without, is in the section
// where gcc puts it in a program that is not position independent, and the
// section is writable or not as gcc's is; also with -fcommon.
func TestRodataSections(t *testing.T) {
	requireInterop(t)
	const src = "testdata/rodata/sections.c"
	for _, common := range []bool{false, true} {
		dir := t.TempDir()
		ours, theirs := filepath.Join(dir, "gaston.o"), filepath.Join(dir, "gcc.o")
		args := []string{"-c", "-O0", "-w", "-fno-pie", "-o", theirs, src}
		if common {
			args = append(args, "-fcommon")
		}
		if out, err := exec.Command("gcc", args...).CombinedOutput(); err != nil {
			t.Fatalf("gcc: %v\n%s", err, out)
		}
		fcommon = common
		err := compileObjPath(src, ours, nil)
		fcommon = false
		if err != nil {
			t.Fatal(err)
		}
		got, want := objectSections(t, ours), objectSections(t, theirs)
		// gcc keeps the image of an initialized automatic array in .rodata, and
		// string literals have no symbols there.
		delete(want, "l_auto_arr")
		for name := range got {
			if strings.HasPrefix(name, "str") && want[name] == "" {
				delete(got, name)
			}
		}
		for name, where := range want {
			if got[name] != where {
				t.Errorf("-fcommon=%v: %s is in %q, with gcc in %q", common, name, got[name], where)
			}
			delete(got, name)
		}
		for name, where := range got {
			t.Errorf("-fcommon=%v: %s in %q is not an object of gcc's file", common, name, where)
		}
		if len(want) < 85 {
			t.Errorf("only %d objects were compared", len(want))
		}
	}
}

// diedOfSegv reports whether the program was killed by SIGSEGV.
func diedOfSegv(err error) bool {
	exit, ok := err.(*exec.ExitError)
	if !ok {
		return false
	}
	status, ok := exit.Sys().(syscall.WaitStatus)
	return ok && status.Signaled() && status.Signal() == syscall.SIGSEGV || exit.ExitCode() == 128+int(syscall.SIGSEGV)
}

// TestRodataWrite: a write through a cast to a const object kills the program
// with SIGSEGV, and a write to any other object is seen, in programs that
// gaston links with its default runtime and with musl, in an object of
// gaston's that GNU ld links and in an object of gcc's that gaston links.
// With GASTON_CHECK_GCC set, gcc's own program must do the same.
func TestRodataWrite(t *testing.T) {
	requireInterop(t)
	text, err := os.ReadFile("testdata/rodata/write.c")
	if err != nil {
		t.Fatal(err)
	}
	libc := buildLibgastonc(t)
	type program struct {
		how, target, bin string
		readOnly         bool
		out              []byte
		err              error
	}
	var programs []*program
	for target, readOnly := range map[string]bool{
		"&c_scalar": true, "&c_static": true, "&c_tent": true, "&c_arr[1]": true, "&c_struct.y": true,
		"&cv_scalar": true, "&cp_obj": true, "&c_strs[1]": true, "&c_fn": true, "cl_ptr": true, "&c_named": true,
		"literal": true, "&l_static": true, "l_static_strs": true, "c_strs[0]": true,
		"&m_scalar": false, "&m_zero": false, "&m_const_member.k": false, "cl_mut": false, "&m_named": false,
		"&l_mut": false, "&p_to_const": false, "&target": false,
	} {
		dir := tree(t, map[string]string{"write.c": strings.ReplaceAll(string(text), "TARGET", "("+target+")")})
		src := filepath.Join(dir, "write.c")
		path := func(name string) string { return filepath.Join(dir, name) }
		gcc := func(args ...string) {
			t.Helper()
			if out, err := exec.Command("gcc", args...).CombinedOutput(); err != nil {
				t.Fatalf("gcc %v: %v\n%s", args, err, out)
			}
		}
		add := func(how, bin string) {
			programs = append(programs, &program{how: how, target: target, bin: bin, readOnly: readOnly})
		}
		if err := compileObjPath(src, path("gaston.o"), nil); err != nil {
			t.Fatal(err)
		}
		if err := link(path("default"), []string{path("gaston.o"), libc}); err != nil {
			t.Fatal(err)
		}
		add("default runtime", path("default"))
		add("musl", linkMusl(t, compileForMusl(t, src)))
		gcc("-no-pie", "-o", path("gnu-ld"), path("gaston.o"))
		add("GNU ld", path("gnu-ld"))
		gcc("-O0", "-w", "-fno-pie", "-c", "-o", path("gcc.o"), src)
		if err := link(path("gcc-object"), []string{path("gcc.o"), libc}); err != nil {
			t.Fatal(err)
		}
		add("gcc's object", path("gcc-object"))
		if checkGcc() {
			gcc("-no-pie", "-o", path("gcc"), path("gcc.o"))
			add("gcc", path("gcc"))
		}
	}
	// All are built: they run side by side, since the system takes a second to
	// record each death.
	var running sync.WaitGroup
	slots := make(chan bool, 32)
	for _, p := range programs {
		running.Add(1)
		go func() {
			defer running.Done()
			slots <- true
			p.out, p.err = progCmd(p.bin).Output()
			<-slots
		}()
	}
	running.Wait()
	for _, p := range programs {
		switch {
		case p.readOnly && (string(p.out) != "before\n" || !diedOfSegv(p.err)):
			t.Errorf("%s, write to %s: %v after %q, want SIGSEGV after \"before\"", p.how, p.target, p.err, p.out)
		case !p.readOnly && (string(p.out) != "before\nafter\n" || p.err != nil):
			t.Errorf("%s, write to %s: %v after %q", p.how, p.target, p.err, p.out)
		}
	}
}

// TestRodataSegments: a linked program has code that cannot be written, data
// that can neither be written nor run, where the const objects are, and data
// that can be written and not run.
func TestRodataSegments(t *testing.T) {
	requireInterop(t)
	text, err := os.ReadFile("testdata/rodata/write.c")
	if err != nil {
		t.Fatal(err)
	}
	dir := tree(t, map[string]string{"write.c": strings.ReplaceAll(string(text), "TARGET", "&target")})
	obj, bin := filepath.Join(dir, "write.o"), filepath.Join(dir, "write")
	if err := compileObjPath(filepath.Join(dir, "write.c"), obj, nil); err != nil {
		t.Fatal(err)
	}
	if err := link(bin, []string{obj, buildLibgastonc(t)}); err != nil {
		t.Fatal(err)
	}
	f, err := elf.Open(bin)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var loads []string
	for _, p := range f.Progs {
		if p.Type == elf.PT_LOAD {
			loads = append(loads, p.Flags.String())
			if p.Vaddr%p.Align != p.Off%p.Align {
				t.Errorf("segment at %#x: file offset %#x does not agree with alignment %#x", p.Vaddr, p.Off, p.Align)
			}
		}
	}
	// One writable segment, for the data and the zeros behind it, as GNU ld
	// makes it (TestExecutableSymbols).
	if got, want := strings.Join(loads, " "), "PF_X+PF_R PF_R PF_W+PF_R"; got != want {
		t.Errorf("PT_LOAD segments %s, want %s", got, want)
	}
}

// TestRodataSectionConflict: const objects and others do not share a section
// that the program names, since it is writable or it is not; gcc's words.
func TestRodataSectionConflict(t *testing.T) {
	bin := driverBin(t)
	for _, tt := range []struct{ src, says string }{
		{`const int a __attribute__((section("s"))) = 1; int b __attribute__((section("s"))) = 2;`, "'b' causes a section type conflict with 'a'"},
		{`int b __attribute__((section("s"))) = 2; const int a __attribute__((section("s"))) = 1;`, "'a' causes a section type conflict with 'b'"},
		{`int t; int *const a __attribute__((section("s"))) = &t; int b __attribute__((section("s")));`, "'b' causes a section type conflict with 'a'"},
		{`void f(void) {} void (*const a)(void) __attribute__((section(".init_array"))) = f; __attribute__((constructor)) void g(void) {}`, "section type conflict with 'a'"},
		{`const int a __attribute__((section("s"))); const int a __attribute__((section("s"))) = 1; const int b __attribute__((section("s"))) = 2;`, ""},
		{`int t; int *const a __attribute__((section("s"))) = &t; const int b __attribute__((section("s"))) = 1;`, ""},
		{`const int a __attribute__((section("s"))) = 1; extern int b __attribute__((section("s")));`, ""},
		{`void f(void) {} void (*a)(void) __attribute__((section(".init_array"))) = f; __attribute__((constructor)) void g(void) {}`, ""},
	} {
		dir := tree(t, map[string]string{"a.c": tt.src + "\n"})
		for _, cc := range []string{bin, "gcc"} {
			if cc == "gcc" && !checkGcc() {
				continue
			}
			for _, pie := range []string{"-fno-pie", "-fpie"} {
				if cc == bin && pie == "-fpie" {
					continue
				}
				got := runIn(t, dir, cc, pie, "-c", "-o", os.DevNull, "a.c")
				stderr := strings.NewReplacer("‘", "'", "’", "'").Replace(got.stderr)
				if (got.status != 0) != (tt.says != "") || !strings.Contains(stderr, tt.says) || tt.says == "" && stderr != "" {
					t.Errorf("%s %s: %s: status %d, wanted %q in:\n%s", filepath.Base(cc), pie, tt.src, got.status, tt.says, stderr)
				}
			}
		}
	}
}
