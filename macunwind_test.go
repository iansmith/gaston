package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestMacOSUnwindMeasure is here for one run: what a Mac shows of the stack of
// a program of gaston's before gaston writes any table for the unwinder
// (GAST-160). It fails nothing.
func TestMacOSUnwindMeasure(t *testing.T) {
	needMac(t)
	dir := t.TempDir()
	run := func(name string, args ...string) string {
		cmd := exec.Command(name, args...)
		cmd.Dir = dir
		start := time.Now()
		out, err := cmd.CombinedOutput()
		t.Logf("$ %s %s  (%v, %.1fs)\n%s", filepath.Base(name), strings.Join(args, " "), err, time.Since(start).Seconds(), out)
		return string(out)
	}
	src := func(name string) string {
		abs, err := filepath.Abs(filepath.Join("testdata/mac", name))
		if err != nil {
			t.Fatal(err)
		}
		return abs
	}
	gaston := driverBin(t)
	stamp := time.Now().Format("150405")

	// The stack: backtrace(), a handler of the signal, lldb, a crash report.
	progs := map[string]string{}
	for _, how := range []string{"gaston", "gastoncc", "clang"} {
		prog := filepath.Join(dir, "unw"+how+stamp)
		progs[how] = prog
		switch how {
		case "gaston":
			run(gaston, macTarget, "-o", prog, src("unwind_stack.c"))
		case "gastoncc":
			run(gaston, macTarget, "-c", "-o", prog+".o", src("unwind_stack.c"))
			run("cc", "-o", prog, prog+".o")
		case "clang":
			run("clang", "-target", "arm64-apple-macos13", "-O0", "-o", prog, src("unwind_stack.c"))
		}
		run(prog)
		run(prog, "handler")
		run("objdump", "--unwind-info", prog)
		run("dyld_info", "-unwind", prog)
	}
	run("sh", "-c", "which unwinddump; xcrun -f unwinddump; ls ~/Library/Logs/DiagnosticReports 2>&1 | tail -5; csrutil status; DevToolsSecurity -status")
	for _, how := range []string{"gaston", "gastoncc", "clang"} {
		run(progs[how], "crash")
	}
	run("lldb", "-b", "-o", "run", "-o", "bt", "--", progs["gaston"], "crash")
	run("lldb", "-b", "-o", "run", "-o", "bt", "--", progs["clang"], "crash")
	reports := filepath.Join(os.Getenv("HOME"), "Library/Logs/DiagnosticReports")
	found := map[string]bool{}
	for wait := 0; wait < 40 && len(found) < 3; wait++ {
		time.Sleep(time.Second)
		for how, prog := range progs {
			names, _ := filepath.Glob(filepath.Join(reports, filepath.Base(prog)+"*"))
			if len(names) == 0 || found[how] {
				continue
			}
			found[how] = true
			data, _ := os.ReadFile(names[0])
			t.Logf("after %d s: %s, %d bytes", wait+1, names[0], len(data))
			for _, line := range strings.Split(string(data), "\n") {
				if strings.Contains(line, `"symbol"`) || strings.Contains(line, `"frames"`) {
					t.Logf("  %s", line)
				}
			}
		}
	}
	t.Logf("crash reports found: %v", found)
	run("sh", "-c", "ls -la ~/Library/Logs/DiagnosticReports 2>&1 | tail -8; ls /Library/Logs/DiagnosticReports 2>&1 | tail -5")

	// The exception: clang's C++ around gaston's C, linked by Apple's linker
	// and by gaston's; and all of it clang's.
	run("clang++", "-target", "arm64-apple-macos13", "-O2", "-c", "-o", "throw.o", src("unwind_throw.cc"))
	run(gaston, macTarget, "-c", "-o", "through.o", src("unwind_through.c"))
	run("clang", "-target", "arm64-apple-macos13", "-O0", "-c", "-o", "through_clang.o", src("unwind_through.c"))
	run("c++", "-o", "cxx_clang", "throw.o", "through_clang.o")
	run(filepath.Join(dir, "cxx_clang"))
	run("c++", "-o", "cxx_cc", "throw.o", "through.o")
	run(filepath.Join(dir, "cxx_cc"))
	run(gaston, macTarget, "-o", "cxx_gaston", "throw.o", "through.o", "-lc++")
	run(filepath.Join(dir, "cxx_gaston"))
	run(gaston, macTarget, "-o", "cxx_gaston_clang", "throw.o", "through_clang.o", "-lc++")
	run(filepath.Join(dir, "cxx_gaston_clang"))
	run("objdump", "--unwind-info", "through_clang.o")
	run("objdump", "--unwind-info", "throw.o")
	run("objdump", "--unwind-info", "cxx_clang")
}
