package main

import (
	"debug/elf"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Tests of nested functions (nested.go, nestedgen.go, nestedlink.go) with the
// programs in testdata/nested.

// nestedPrograms returns the C files of dir.
func nestedPrograms(t *testing.T, dir string) []string {
	t.Helper()
	files, _ := filepath.Glob(dir + "/*.c")
	if len(files) == 0 {
		t.Fatal("no programs in " + dir)
	}
	return files
}

// TestNestedPrograms: testdata/nested/<name>.c prints <name>.out, as gcc's
// program does, with either C library.
func TestNestedPrograms(t *testing.T) {
	requireProgRunner(t)
	for _, file := range nestedPrograms(t, "testdata/nested") {
		t.Run(strings.TrimSuffix(filepath.Base(file), ".c"), func(t *testing.T) {
			data, err := os.ReadFile(strings.TrimSuffix(file, ".c") + ".out")
			if err != nil {
				t.Fatal(err)
			}
			want := string(data)
			if got := gastonOutput(t, []string{file}); got != want {
				t.Errorf("%s", firstDifference(got, want))
			}
			if checkGcc() {
				for _, level := range []string{"-O0", "-O2"} {
					if got := refOutput(t, []string{file}, level); got != want {
						t.Errorf("gcc %s: %s", level, firstDifference(got, want))
					}
				}
			}
			if got := runOutput(t, linkMusl(t, compileForMusl(t, file))); got != want {
				t.Errorf("musl: %s", firstDifference(got, want))
			}
		})
	}
}

// TestNestedMixed: functions of one compiler call the trampolines of the other,
// and a goto out of a nested function passes frames of the other.
func TestNestedMixed(t *testing.T) {
	requireProgRunner(t)
	const dir = "testdata/nested/mixed/"
	data, err := os.ReadFile(dir + "mixed.out")
	if err != nil {
		t.Fatal(err)
	}
	want := string(data)
	srcs := []string{dir + "lib.c", dir + "main.c"}
	if got := gastonOutput(t, srcs); got != want {
		t.Errorf("%s", firstDifference(got, want))
	}
	if !checkGcc() {
		return
	}
	for i, src := range srcs {
		obj := filepath.Join(t.TempDir(), "ours.o")
		if err := compileObjPath(src, obj, nil); err != nil {
			t.Fatal(err)
		}
		for _, level := range []string{"-O0", "-O2"} {
			if got := refOutput(t, []string{obj, srcs[1-i]}, level); got != want {
				t.Errorf("%s by gaston, the other by gcc %s: %s", src, level, firstDifference(got, want))
			}
		}
	}
}

// TestNestedForms: what is accepted, and what is said of the rest.
func TestNestedForms(t *testing.T) {
	data, err := os.ReadFile("testdata/nested/forms.txt")
	if err != nil {
		t.Fatal(err)
	}
	kind, want := "", ""
	for _, line := range strings.Split(string(data), "\n") {
		if line == "" || line[0] == '#' {
			continue
		}
		if line[0] == '=' || line[0] == '!' {
			kind, want = line[:1], strings.TrimSpace(line[1:])
			continue
		}
		errText, warnings := compileWarnings(t, line+"\n")
		got, other := warnings, errText
		if kind == "!" {
			got, other = errText, ""
		}
		if want == "" && got != "" || !strings.Contains(got, want) || other != "" {
			t.Errorf("%s\n\tgot  %q %q\n\twant %q", line, errText, warnings, want)
		}
		if !checkGcc() {
			continue
		}
		file := filepath.Join(t.TempDir(), "form.c")
		if err := os.WriteFile(file, []byte(line+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command("gcc", "-c", "-o", os.DevNull, file).CombinedOutput()
		if (err != nil) != (kind == "!") || (len(out) > 0) != (want != "") {
			t.Errorf("gcc: %s: %v\n%s", line, err, out)
		}
	}
}

// TestNestedObjects: the symbols and the section .note.GNU-stack of an object.
// Only a program that takes the address of a function that needs its enclosing
// one gets an executable stack, and a function without a use is not there.
func TestNestedObjects(t *testing.T) {
	for _, tt := range []struct {
		src   string
		funcs string // without the numbers
		exec  bool
		gcc   string // another number of functions, or a stack, that gcc -O0 has
	}{
		{"int f(int a) { int g(void) { return a; } int un(void) { return a; } return g(); }", "f g", false, ""},
		{"int f(int a) { int g(void) { return a; } int (*p)(void) = g; return p(); }", "f g", true, ""},
		{"int f(int a) { int g(void) { return 1; } int h(void) { return g(); } int (*p)(void) = h; return p(); }", "f g h", false, "f g h, executable"},
		{"int f(int a) { int g(void) { return a; } int h(void) { return g(); } int (*p)(void) = h; return p(); }", "f g h", true, ""},
		{"int f(int a) { int g(void) { static int a; return a++; } int (*p)(void) = g; return p(); }", "f g", false, "f g, executable"},
		{"int f(int a) { int g(void) { int h(void) { return a; } return h(); } return g(); }", "f g h", false, ""},
		{"int f(int a) { __attribute__((used)) int g(void) { return a; } return 1; }", "f g", false, ""},
		{"int f(int a) { if (0) { int g(void) { return a; } int (*p)(void) = g; return p(); } return 1; }", "f", false, "f g, executable"},
		{"int f(int n) { int v[n]; int g(void) { return sizeof v; } int (*p)(void) = g; return p(); }", "f g", true, ""},
	} {
		dir := t.TempDir()
		src, obj := filepath.Join(dir, "a.c"), filepath.Join(dir, "a.o")
		if err := os.WriteFile(src, []byte(tt.src+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		want := tt.funcs
		if tt.exec {
			want += ", executable"
		}
		check := func(by, want string) {
			t.Helper()
			f, err := elf.Open(obj)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			syms, err := f.Symbols()
			if err != nil {
				t.Fatal(err)
			}
			var funcs []string
			for _, s := range syms {
				if elf.ST_TYPE(s.Info) == elf.STT_FUNC {
					name, number, _ := strings.Cut(s.Name, ".")
					funcs = append(funcs, name)
					if nested := name != "f"; nested != (number != "") || nested != (elf.ST_BIND(s.Info) == elf.STB_LOCAL) {
						t.Errorf("%s: %s: symbol %s", by, tt.src, s.Name)
					}
				}
			}
			slices.Sort(funcs)
			got := strings.Join(funcs, " ")
			if note := f.Section(".note.GNU-stack"); note == nil || note.Flags&^elf.SHF_EXECINSTR != 0 {
				t.Errorf("%s: %s: %+v", by, tt.src, note)
			} else if note.Flags != 0 {
				got += ", executable"
			}
			if got != want {
				t.Errorf("%s: %s: got %s, want %s", by, tt.src, got, want)
			}
		}
		if err := compileObjPath(src, obj, nil); err != nil {
			t.Fatal(err)
		}
		check("gaston", want)
		if checkGcc() {
			if out, err := exec.Command("gcc", "-c", "-o", obj, src).CombinedOutput(); err != nil {
				t.Fatalf("%s", out)
			}
			if tt.gcc != "" {
				want = tt.gcc // which knows what needs no trampoline from -O1 on
			}
			check("gcc", want)
		}
	}
}

// TestNestedLink: PT_GNU_STACK and the warning, as with GNU ld.
func TestNestedLink(t *testing.T) {
	bin := driverBin(t)
	dir := tree(t, map[string]string{
		"t.c":     "int f(int a) { int g(void) { return a; } int (*p)(void) = g; return p(); }\n",
		"m.c":     "int f(int); int main(void) { return f(0); }\n",
		"plain.c": "int f(int a) { int g(void) { return a; } return g(); }\n",
	})
	const rw, warning = elf.PF_R | elf.PF_W, "requires executable stack (because the .note.GNU-stack section is executable)"
	compilers := []string{bin}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	for _, cc := range compilers {
		for _, tt := range []struct {
			args  string
			want  elf.ProgFlag
			warns bool
		}{
			{"m.c t.c", rw | elf.PF_X, true},
			{"m.c plain.c", rw, false},
			{"-Wl,-z,noexecstack m.c t.c", rw, false},
			{"-z noexecstack m.c plain.c", rw, false},
			{"-Wl,-z,execstack m.c plain.c", rw | elf.PF_X, false},
			{"-Wl,--no-warn-execstack m.c t.c", rw | elf.PF_X, false},
		} {
			got := runIn(t, dir, cc, append([]string{"-o", "p"}, strings.Fields(tt.args)...)...)
			if got.status != 0 || strings.Contains(got.stderr, warning) != tt.warns {
				t.Errorf("%s %s: status %d: %s", filepath.Base(cc), tt.args, got.status, got.stderr)
				continue
			}
			if flags := stackFlags(t, filepath.Join(dir, "p")); len(flags) != 1 || flags[0] != tt.want {
				t.Errorf("%s %s: PT_GNU_STACK %v, want %v", filepath.Base(cc), tt.args, flags, tt.want)
			}
		}
	}
}

// TestNestedPedantic: -pedantic warns about a definition in a block, and about
// the storage class of a declaration, as gcc.
func TestNestedPedantic(t *testing.T) {
	bin := driverBin(t)
	dir := tree(t, map[string]string{"a.c": "int f(void) {\n auto int h(void);\n int h(void) { return 1; }\n return h(); }\n"})
	compilers := []string{bin}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	for _, cc := range compilers {
		for flag, status := range map[string]int{"-pedantic": 0, "-pedantic-errors": 1} {
			got := runIn(t, dir, cc, flag, "-c", "a.c")
			text := strings.NewReplacer("‘", "'", "’", "'").Replace(got.stderr)
			if got.status != status || !strings.Contains(text, "ISO C forbids nested functions") || !strings.Contains(text, "invalid storage class for function 'h'") {
				t.Errorf("%s %s: status %d: %s", filepath.Base(cc), flag, got.status, got.stderr)
			}
		}
	}
}
