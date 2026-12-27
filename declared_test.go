package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gaston/internal/muslsrc"
)

var (
	guardLine    = regexp.MustCompile(`^#\s*(if|ifdef|ifndef|endif|else|elif)\b(.*)`)
	guardByMacro = regexp.MustCompile(`_GASTON_(BSD|XOPEN|POSIX)\b|_GNU_SOURCE`)
	declLine     = regexp.MustCompile(`^(?:[\w*]+[\s*]+)+\(?\*?(\w+)\s*[(;]`)
)

// guardedNames returns the names that a built-in header declares under a feature
// macro.
func guardedNames(text string) []string {
	var names []string
	var stack []bool
	for _, line := range strings.Split(text, "\n") {
		if m := guardLine.FindStringSubmatch(line); m != nil {
			switch m[1] {
			case "endif":
				stack = stack[:len(stack)-1]
			case "if", "ifdef", "ifndef":
				stack = append(stack, guardByMacro.MatchString(m[2]) && m[1] != "ifndef")
			}
			continue
		}
		if !slices.Contains(stack, true) || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "typedef") {
			continue
		}
		if m := declLine.FindStringSubmatch(line); m != nil {
			names = append(names, m[1])
		}
		// "extern int a, b, c;"
		if rest, ok := strings.CutPrefix(line, "extern int "); ok && strings.Contains(rest, ",") {
			for _, n := range strings.Split(strings.TrimSuffix(rest, ";"), ",")[1:] {
				names = append(names, strings.TrimSpace(n))
			}
		}
	}
	return names
}

var undeclaredByGcc = regexp.MustCompile(`'(\w+)' undeclared`)

// TestDeclaredAsMusl: what a default header declares under a feature macro,
// musl's header of the name declares under the same ones, and no others.
func TestDeclaredAsMusl(t *testing.T) {
	if _, err := os.Stat("musl/include"); err != nil {
		t.Skip("no musl source tree in musl/")
	}
	if _, err := exec.LookPath("gcc"); err != nil {
		t.Skip("no gcc")
	}
	bin := driverBin(t)
	muslFlags := []string{"-nostdinc", "-fsyntax-only", "-w"}
	for _, inc := range muslsrc.UserIncludeDirs("musl", "third-party/musl/overlay") {
		abs, err := filepath.Abs(inc)
		if err != nil {
			t.Fatal(err)
		}
		muslFlags = append(muslFlags, "-I", abs)
	}
	for header, text := range allBuiltinHeaders() {
		// <wchar.h> declares as picolibc's does, and musl has no <complex.h>
		// function under a macro that gaston has.
		names := guardedNames(text)
		if header == "wchar.h" || header == "complex.h" || len(names) == 0 {
			continue
		}
		for _, mode := range [][]string{
			{"-std=c11"}, {"-std=gnu17"},
			{"-std=c11", "-D_POSIX_C_SOURCE=200809L"}, {"-std=c11", "-D_XOPEN_SOURCE=700"},
			{"-std=c11", "-D_DEFAULT_SOURCE"}, {"-std=c11", "-D_GNU_SOURCE"},
		} {
			src := "#include <" + header + ">\nvoid use(void) {\n"
			for _, n := range names {
				src += "    (void)&" + n + ";\n"
			}
			dir := tree(t, map[string]string{"a.c": src + "}\n"})
			gcc := exec.Command("gcc", append(append(slices.Clone(muslFlags), mode...), "a.c")...)
			gcc.Dir, gcc.Env = dir, append(os.Environ(), "LC_ALL=C")
			out, _ := gcc.CombinedOutput()
			musl := map[string]bool{}
			for _, m := range undeclaredByGcc.FindAllStringSubmatch(string(out), -1) {
				musl[m[1]] = true
			}
			ours := map[string]bool{}
			for left := slices.Clone(names); len(left) > 0; {
				src := "#include <" + header + ">\nvoid use(void) {\n"
				for _, n := range left {
					src += "    (void)&" + n + ";\n"
				}
				dir := tree(t, map[string]string{"a.c": src + "}\n"})
				got := runIn(t, dir, bin, append(slices.Clone(mode), "-c", "a.c")...)
				if got.status == 0 {
					break
				}
				before := len(left)
				for _, m := range unknownName.FindAllStringSubmatch(got.stderr, -1) {
					if i := slices.Index(left, m[1]); i >= 0 {
						ours[m[1]] = true
						left = slices.Delete(left, i, i+1)
					}
				}
				if len(left) == before {
					t.Fatalf("<%s> %v: %s", header, mode, got.stderr)
				}
			}
			for _, n := range names {
				if ours[n] != musl[n] {
					t.Errorf("<%s> %v: %s declared %v, musl's %v", header, mode, n, !ours[n], !musl[n])
				}
			}
		}
	}
}

// TestDeclaredFunctionsRun: the programs of testdata/declared call what the
// default headers declare and print what they print when gcc builds them
// against musl, which the .out file beside each holds.
func TestDeclaredFunctionsRun(t *testing.T) {
	requireProgRunner(t)
	bin := driverBin(t)
	archive, err := filepath.Abs(trackedArchive)
	if err != nil {
		t.Fatal(err)
	}
	musl, err := filepath.Abs("build/musl-ref/sysroot/bin/musl-gcc")
	if err != nil {
		t.Fatal(err)
	}
	programs, err := filepath.Glob("testdata/declared/*.c")
	if err != nil {
		t.Fatal(err)
	}
	for _, program := range programs {
		source, err := os.ReadFile(program)
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(strings.TrimSuffix(program, ".c") + ".out")
		if err != nil {
			t.Fatal(err)
		}
		run := func(compiler string, flags []string, libs ...string) {
			dir := tree(t, map[string]string{"a.c": string(source)})
			got := runIn(t, dir, compiler, append(append(flags, "-o", "a", "a.c"), libs...)...)
			if got.status != 0 {
				t.Errorf("%s: %s: %s", program, compiler, got.stderr)
				return
			}
			cmd := progCmd(filepath.Join(dir, "a"))
			cmd.Dir = dir
			out, err := cmd.Output()
			if err != nil || string(out) != string(want) {
				t.Errorf("%s built by %s: %v\n%swant:\n%s", program, compiler, err, out, want)
			}
		}
		// Naming the archive is how a program built elsewhere gets it.
		run(bin, []string{"-Werror=implicit-function-declaration"}, archive)
		if _, err := os.Stat(musl); err == nil {
			run(musl, []string{"-w", "-static"})
		}
	}
}
