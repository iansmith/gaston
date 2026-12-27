package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"gaston/internal/muslsrc"
	"gaston/internal/rundir"
)

// The dynamic modes build libc-test as its own Makefile does by default:
// dynamic executables, and the libraries that some tests load. Compiler and C
// library are gaston's or the reference's, of which "dynamic-reference" makes
// the tracked result file. The programs find their loader by its path in the
// sysroot of the run, so nothing is installed in /lib.
//
//	                     programs and libraries   libc.so
//	dynamic              gaston                   gaston
//	dynamic-gcc-tests    gcc, GNU ld              gaston
//	dynamic-gcc-libc     gaston                   gcc, GNU ld
//	dynamic-reference    gcc, GNU ld              gcc, GNU ld
const (
	modeDynamic         = "dynamic"
	modeDynamicGCCTests = "dynamic-gcc-tests"
	modeDynamicGCCLibc  = "dynamic-gcc-libc"
	modeDynamicRef      = "dynamic-reference"
)

func isDynamic(mode string) bool { return strings.HasPrefix(mode, modeDynamic) }

// dynamicResults is the name of the result files.
const dynamicResults = "libc-test-dynamic.txt"

// sharedRef is a file of the reference with the shared library.
func sharedRef(root string, names ...string) string {
	return filepath.Join(append([]string{root, "build", "musl-shared-ref", "sysroot"}, names...)...)
}

// dynamicCC makes the sysroot of a mode in the session's directory and says how
// a program is compiled and linked with it.
func (s *session) dynamicCC(cc *ccConfig) error {
	ref := func(name string) string { return sharedRef(s.root, "lib", name) }
	own := func(name string) string { return filepath.Join(s.musl, name) }
	if !exists(ref("libc.so")) {
		return fmt.Errorf("%s is missing: run third-party/musl/reference-shared.sh", ref("libc.so"))
	}
	if !exists(own("libmusl.so")) {
		return fmt.Errorf("%s is missing: musl's shared library was not built", own("libmusl.so"))
	}
	sys := filepath.Join(s.l.work, "sysroot")
	lib := filepath.Join(sys, "lib")
	built := muslsrc.Built{Archive: own("libmusl.a"), Shared: own("libmusl.so"),
		CRT: []string{own("crt1.o"), own("Scrt1.o"), own("rcrt1.o")}, SysLibDir: lib}

	pie := []string{"-pie"}
	switch s.mode {
	case modeDynamic, modeDynamicGCCLibc:
		if s.mode == modeDynamicGCCLibc {
			built.Archive, built.Shared = ref("libc.a"), ref("libc.so")
			built.CRT = []string{ref("crt1.o"), ref("Scrt1.o"), ref("rcrt1.o")}
		}
		if err := muslsrc.Install(sys, filepath.Join(s.root, "musl"),
			filepath.Join(s.root, "third-party", "musl", "overlay"), built); err != nil {
			return err
		}
		cc.Driver = []string{s.gaston, "-musl", "--sysroot=" + sys}
		if s.o.noPIE {
			// Without a library beside libc the choice between a static and a
			// dynamic program is the option's.
			pie = []string{"-no-pie", "-Wl,--dynamic-linker=" + filepath.Join(lib, muslsrc.LoaderName)}
		}
	default:
		if err := exec.Command("cp", "-a", sharedRef(s.root), sys).Run(); err != nil {
			return fmt.Errorf("cp %s: %w", sharedRef(s.root), err)
		}
		if err := movePrefix(filepath.Join(lib, "musl-gcc.specs"), sharedRef(s.root), sys); err != nil {
			return err
		}
		files := map[string]string{}
		if s.mode == modeDynamicGCCTests {
			// The start-up files stay the reference's: of gaston's the linker
			// supplies _start and the frames of _init and _fini.
			files = map[string]string{"libc.so": built.Shared, "libc.a": built.Archive}
		}
		for name, from := range files {
			data, err := os.ReadFile(from)
			if err != nil {
				return err
			}
			if err := rundir.ReplaceFile(filepath.Join(lib, name), data); err != nil {
				return err
			}
		}
		if err := os.Chmod(filepath.Join(lib, "libc.so"), 0o755); err != nil {
			return err
		}
		// "make install" makes the loader a link to the absolute path.
		loader := filepath.Join(lib, muslsrc.LoaderName)
		if err := os.Remove(loader); err != nil {
			return err
		}
		if err := os.Symlink("libc.so", loader); err != nil {
			return err
		}
		cc.Driver = []string{"gcc", "-specs", filepath.Join(lib, "musl-gcc.specs")}
		cc.DriverAR = "ar"
		if s.o.noPIE {
			pie = []string{"-no-pie"}
		}
	}
	cc.DriverCompile, cc.DriverLink = []string{"-fPIE"}, pie
	if s.o.noPIE {
		cc.DriverCompile = []string{"-fno-pie"}
	}
	return nil
}

// movePrefix replaces the path of a sysroot in one of its text files.
func movePrefix(file, from, to string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if !bytes.Contains(data, []byte(from+"/")) {
		return fmt.Errorf("%s does not name %s", file, from)
	}
	return os.WriteFile(file, bytes.ReplaceAll(data, []byte(from+"/"), []byte(to+"/")), 0o644)
}

// runDriver compiles, preprocesses or links with the command line as it is.
func (cfg *ccConfig) runDriver(args []string, stdout, stderr io.Writer) error {
	link := !slices.ContainsFunc(args, func(a string) bool { return a == "-c" || a == "-E" })
	full := slices.Clone(cfg.Driver)
	switch {
	case !link:
		// Before the rules' own -fPIC, which is for the objects of libraries.
		full = append(append(full, cfg.DriverCompile...), args...)
	case slices.Contains(args, "-shared"):
		full = append(full, args...)
	default:
		full = append(append(full, cfg.DriverLink...), args...)
	}
	if link {
		out, inputs := linkFiles(args)
		if err := os.WriteFile(out+linkSuffix, []byte(strings.Join(inputs, "\n")+"\n"), 0o644); err != nil {
			return err
		}
	}
	return runTool(cfg.Timeout, stdout, stderr, full[0], full[1:]...)
}

// linkFiles finds the output and the inputs of a link.
func linkFiles(args []string) (out string, inputs []string) {
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "-o" && i+1 < len(args):
			i++
			out = args[i]
		case !strings.HasPrefix(a, "-"):
			inputs = append(inputs, a)
		}
	}
	return out, inputs
}

// dynamicTests lists the dynamic programs of libc-test. The header checks of
// api/ are the static mode's, all but the program that links them.
func (m *maker) dynamicTests() ([]test, error) {
	bins, err := m.list("$(filter-out %-static.exe,$(BINS))")
	if err != nil {
		return nil, err
	}
	var out []test
	for _, b := range bins {
		out = append(out, test{name: m.l.name(strings.TrimSuffix(b, ".exe"))})
	}
	if len(out) == 0 {
		return nil, errors.New("libc-test's Makefile lists no dynamic tests")
	}
	return out, nil
}

// buildDynamic builds the libraries that tests load and then the tests.
func (m *maker) buildDynamic(tests []test) error {
	libs, err := m.list("$(filter %.so,$(LIBS))")
	if err != nil {
		return err
	}
	if err := m.make(filepath.Join(m.l.b, "common", "libtest.a")); err != nil {
		return err
	}
	if err := m.make(libs...); err != nil {
		return err
	}
	return m.build(tests)
}

// fullDynamic is full for a dynamic mode.
func (s *session) fullDynamic(stdout io.Writer) (bool, error) {
	tests, err := s.m.dynamicTests()
	if err != nil {
		return false, err
	}
	if err := s.m.buildDynamic(tests); err != nil {
		return false, err
	}
	r, how, err := s.runner()
	if err != nil {
		return false, err
	}
	r.objects = s.l.b // the Makefile's default B is src, and it runs the tests beside that
	results, err := s.evaluate(r, tests)
	if err != nil {
		return false, err
	}
	statuses := map[string]Status{}
	for _, t := range results {
		statuses[t.name] = t.status
	}
	tracked := filepath.Join(s.root, "third-party", "musl")
	refFile := filepath.Join(tracked, "reference", dynamicResults)
	published := filepath.Join(s.root, "build", "libctest", s.mode)
	if err := os.MkdirAll(published, 0o755); err != nil {
		return false, err
	}
	resultFile := filepath.Join(published, dynamicResults)

	if s.mode == modeDynamicRef {
		if err := s.markFlaky(statuses); err != nil {
			return false, err
		}
		if err := rundir.ReplaceFile(resultFile, formatResults(statuses)); err != nil {
			return false, err
		}
		fmt.Fprintf(stdout, "results: %s\n", resultFile)
		if s.o.update {
			return true, rundir.ReplaceFile(refFile, formatResults(statuses))
		}
		old, err := readResults(refFile)
		if err != nil {
			return false, err
		}
		d := diffResults(old, statuses)
		d.write(stdout)
		return bytes.Equal(formatResults(old), formatResults(statuses)), nil
	}

	reference, err := readResults(refFile)
	if err != nil {
		return false, err
	}
	for name := range reference {
		if _, ok := statuses[name]; !ok {
			return false, fmt.Errorf("%s is in the reference but was not run", name)
		}
	}
	if err := s.findVacuous(results); err != nil {
		return false, err
	}
	kind := "position-independent executables"
	if s.o.noPIE {
		kind = "executables at a fixed address"
	}
	rep := &report{mode: s.mode + ", " + kind, runner: how, results: results, target: targetSet(reference, nil),
		musl: "shared library built", measuredOn: measuredOn(s.root), why: s.tree.whyMissing}
	var full, console bytes.Buffer
	matched := rep.summary(&full)
	rep.causes(&full, 0)
	rep.summary(&console)
	rep.causes(&console, 10)
	causesFile := filepath.Join(published, "causes.txt")
	if err := rundir.ReplaceFile(resultFile, formatResults(statuses)); err != nil {
		return false, err
	}
	if err := rundir.ReplaceFile(causesFile, full.Bytes()); err != nil {
		return false, err
	}
	stdout.Write(console.Bytes())
	fmt.Fprintf(stdout, "\nresults: %s\ncauses:  %s\nlogs:    %s (test output), %s/*/*.err (diagnostics)\n",
		resultFile, causesFile, s.l.logs, s.l.b)
	return matched == len(rep.target), nil
}

// markFlaky gives the tests of known-flaky.txt that status, as reference.sh
// does for the static ones.
func (s *session) markFlaky(statuses map[string]Status) error {
	data, err := os.ReadFile(filepath.Join(s.root, "third-party", "musl", "known-flaky.txt"))
	if err != nil {
		return err
	}
	for _, line := range strings.Split(string(data), "\n") {
		if line = strings.TrimSpace(line); line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if _, ok := statuses[line]; !ok {
			return fmt.Errorf("known-flaky.txt names no test: %s", line)
		}
		statuses[line] = "FLAKY"
	}
	return nil
}
