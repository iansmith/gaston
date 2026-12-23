// Command gaston is a C compiler targeting Linux ARM64.
//
// Default mode compiles .c/.cm sources to in-memory objects, links them with
// any .o/.a files and -l libraries, and writes a ready-to-run ELF executable.
//
// Usage:
//
//	gaston [-I dir] [-L dir] [-l lib] [-o out] file.c [file2.c ...] [lib.a]
//	gaston -c [-o out.o] <file.c>       — compile to relocatable object
//	gaston -link -o <out> a.o b.o …     — link object files to ELF binary
//	gaston -musl …                      — with either linking mode: link for musl
//	gaston -asm <file.cm>               — emit Plan 9 .s + Go bridge (legacy)
//
//go:generate go tool golang.org/x/tools/cmd/goyacc -o parser.go grammar.y
package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// forceIncludePrefix builds a string of #include directives for force-included
// files (-include flag). These are prepended to every source file before
// preprocessing, matching GCC's -include behaviour.
func forceIncludePrefix(files []string) string {
	if len(files) == 0 {
		return ""
	}
	var b strings.Builder
	for _, f := range files {
		b.WriteString(`#include "`)
		b.WriteString(f)
		b.WriteString("\"\n")
	}
	b.WriteString("#line 1\n")
	return b.String()
}

// defaultIncludes, defaultLibPaths, and defaultLibs are injected at build time
// via -ldflags "-X main.defaultIncludes=... -X main.defaultLibPaths=... -X main.defaultLibs=..."
// for target installs (e.g. mazarin). They are empty for dev/test builds.
// Multiple entries are separated by colons (paths) or commas (lib names).
var (
	defaultIncludes = "" // e.g. "/gaston/include"
	defaultLibPaths = "" // e.g. "/gaston/lib"
	defaultLibs     = "" // e.g. "gastonc"
)

// isIgnoredFlag reports whether a flag name should be silently ignored.
// This allows gaston to be used as a drop-in compiler in build systems
// (e.g. meson) that pass GCC/Clang-specific flags.
func isIgnoredFlag(name string) bool {
	// Strip leading dashes to get the bare name.
	bare := strings.TrimLeft(name, "-")
	// Ignore the linker's and the assembler's options.
	if strings.HasPrefix(bare, "Wl,") || strings.HasPrefix(bare, "Wa,") {
		return true
	}
	// Ignore all machine-tuning flags.
	if strings.HasPrefix(bare, "march=") || strings.HasPrefix(bare, "mcpu=") ||
		strings.HasPrefix(bare, "mtune=") || strings.HasPrefix(bare, "mabi=") ||
		strings.HasPrefix(bare, "mfloat-abi=") || strings.HasPrefix(bare, "mfpu=") ||
		strings.HasPrefix(bare, "msave-restore") || strings.HasPrefix(bare, "mcmodel=") ||
		strings.HasPrefix(bare, "mno-") || strings.HasPrefix(bare, "mthumb") ||
		strings.HasPrefix(bare, "marm") {
		return true
	}
	// Ignore code-generation and optimization flags that don't affect gaston's output.
	ignored := map[string]bool{
		"ffunction-sections": true,
		"fdata-sections": true, "fno-stack-protector": true, "fno-builtin": true,
		"fno-plt": true, "fomit-frame-pointer": true, "fno-strict-aliasing": true,
		"fno-exceptions": true, "fno-unwind-tables": true, "fno-asynchronous-unwind-tables": true,
		"frounding-math": true, "fsignaling-nans": true, "fvisibility=hidden": true,
		"fno-pic": true, "fpic": true, "fPIC": true, "fpie": true, "fPIE": true,
		"pipe": true, "g": true, "g0": true, "g1": true, "g2": true, "g3": true,
		"Os": true, "O0": true, "O1": true, "O2": true, "O3": true,
		// Diagnostic formatting flags.
		"fdiagnostics-color": true,
	}
	if ignored[bare] {
		return true
	}
	// Ignore -fdiagnostics-color=<value>, -MQ, -MF (take a value token).
	if strings.HasPrefix(bare, "fdiagnostics-color=") || strings.HasPrefix(bare, "fdiagnostics-") {
		return true
	}
	// Ignore -fno-builtin-<name>, -fstrict-flex-arrays=N, -fstack-usage, etc.
	if strings.HasPrefix(bare, "fno-builtin-") || strings.HasPrefix(bare, "fstrict-") ||
		strings.HasPrefix(bare, "fstack-") || strings.HasPrefix(bare, "fsanitize") ||
		strings.HasPrefix(bare, "fcoverage") || strings.HasPrefix(bare, "fprofile") ||
		strings.HasPrefix(bare, "flto") || strings.HasPrefix(bare, "fuse-ld=") {
		return true
	}
	// Ignore language flags.
	if bare == "x" {
		return true
	}
	// Ignore debug/profiling info flags.
	if bare == "g" || strings.HasPrefix(bare, "g=") {
		return true
	}
	// Ignore preprocessor output-format flags (used by build systems to query macros).
	if bare == "dM" || bare == "dD" || bare == "dN" || bare == "dI" || bare == "dU" {
		return true
	}
	// Ignore -H, the listing of the headers read.
	if bare == "H" {
		return true
	}
	// Ignore verbose flag (GCC -v prints include paths; meson uses it for discovery
	// but gracefully handles non-GCC output with a WARNING and continues).
	if bare == "v" {
		return true
	}
	return false
}

func usage() {
	fmt.Fprint(os.Stderr, `usage:
  gaston [flags] file.c [file2.c ...] [lib.a]  — compile + link to ELF
  gaston -c [-o out.o] <file.c>                — compile to object file
  gaston -link -o out a.o b.o …                — link objects/archives
  gaston -ar -o libfoo.a a.o b.o …             — build static library
  gaston -preprocess <file.c>                  — preprocess only

flags:
  -I <dir>          add include search path
  -nostdinc         search only -I directories for headers
  -fpermissive      accept calls of undeclared functions (C89)
  -fgnu89-inline    give inline the meaning it has in GNU C90
  -D NAME[=val]     define preprocessor macro
  -U NAME           undefine preprocessor macro
  -L <dir>          add library search path
  -l <name>         link against lib<name>.a
  -o <file>         output file name
  -mlong-double-64  make long double the same as double
  -std=<standard>   predefine the macros of c90, c99, c11, c17, gnu99, ... (default gnu17)
  -musl             link for musl (_start shim and arch primitives, no picolibc runtime)
`)
}

func main() {
	defer func() {
		if r := recover(); r != nil {
			err, ok := r.(layoutError)
			if !ok {
				panic(r)
			}
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}()

	// Handle GCC-compatible introspection flags before flag.Parse.
	// Build systems (meson, cmake, autoconf) probe compilers with these.
	for _, arg := range os.Args[1:] {
		switch arg {
		case "-dumpversion", "--dumpversion":
			fmt.Println("13.1.0")
			os.Exit(0)
		case "-dumpmachine", "--dumpmachine":
			fmt.Println("aarch64-linux-gnu")
			os.Exit(0)
		case "-dumpfullversion", "--dumpfullversion":
			fmt.Println("13.1.0")
			os.Exit(0)
		case "-print-search-dirs":
			os.Exit(0)
		case "-print-libgcc-file-name":
			fmt.Println("")
			os.Exit(0)
		case "-Wl,--version":
			// Meson probes the linker type via `cc -Wl,--version`.
			// Respond with GNU ld-compatible output so meson selects the "ld" linker.
			fmt.Fprintln(os.Stderr, "GNU ld (GNU Binutils) 2.38")
			os.Exit(0)
		}
	}

	opts, err := parseArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "gaston: error: %v\n", err)
		usage()
		os.Exit(1)
	}
	if opts.version {
		// GCC-compatible version string so that build systems (meson, cmake, etc.)
		// correctly identify gaston as GCC-compatible.
		fmt.Println("gaston (GCC) 13.1.0")
		fmt.Println("Copyright (C) 2023 Free Software Foundation, Inc.")
		fmt.Println("This is free software; see the source for copying conditions.")
		os.Exit(0)
	}
	includePaths, defines := opts.includePaths, opts.defines
	libPaths, libs, forceIncludes := opts.libPaths, opts.libs, opts.forceIncludes

	// Append built-in defaults (set at build time via -ldflags) after any
	// explicit flags, so explicit -I/-L/-l always take precedence.
	search := searchDirs{quote: opts.quoteDirs, user: includePaths, system: opts.systemDirs, after: opts.afterDirs}
	if defaultIncludes != "" && !noStdInc {
		for _, p := range strings.Split(defaultIncludes, ":") {
			if p != "" {
				search.system = append(search.system, p)
			}
		}
	}
	if defaultLibPaths != "" {
		for _, p := range strings.Split(defaultLibPaths, ":") {
			if p != "" {
				libPaths = append(libPaths, p)
			}
		}
	}
	if defaultLibs != "" && !opts.noDefaultLibs {
		for _, l := range strings.Split(defaultLibs, ",") {
			if l != "" {
				libs = append(libs, l)
			}
		}
	}

	if opts.macroComments {
		opts.keepComments = true
		fmt.Fprintln(os.Stderr, "gaston: warning: -CC: comments in macro definitions are not kept")
	}
	if opts.undef {
		defines = append(undefineTarget(), defines...)
	}

	newPP := func() *preprocessor {
		pp := newPreprocessorStdInc([]string(includePaths), []string(defines), noStdInc)
		pp.setSearch(search)
		if !opts.preprocStdout && !opts.preprocFile {
			pp.lineMarkers = true // for the lexer's diagnostics
		}
		return pp
	}

	fcommon = opts.common
	linking := linkOptions{musl: opts.musl, noStdLib: opts.noStdLib, noStartFiles: opts.noStartFiles}
	deps := &depWriter{opts: &opts.deps}

	// ── -M, -MM: the dependencies are the output ──────────────────────────
	if opts.deps.only || opts.deps.onlyUser {
		var rules strings.Builder
		for _, source := range opts.inputs {
			rawSrc, err := os.ReadFile(source)
			if err == nil {
				pp := newPP()
				if _, err = pp.Preprocess(forceIncludePrefix(forceIncludes)+string(rawSrc), source); err == nil {
					rules.WriteString(opts.deps.rule(source, "", pp.deps))
				}
			}
			if err != nil {
				fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
				os.Exit(1)
			}
		}
		file := opts.deps.file
		if file == "" {
			file = opts.output
		}
		if file == "" || file == "-" {
			fmt.Print(rules.String())
		} else if err := os.WriteFile(file, []byte(rules.String()), 0o666); err != nil {
			fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
			os.Exit(1)
		}
		return
	}

	// ── archive mode ──────────────────────────────────────────────────────
	if opts.arMode {
		if len(opts.inputs) == 0 {
			fmt.Fprintf(os.Stderr, "gaston: -ar requires one or more .o files\n")
			os.Exit(1)
		}
		outFile := opts.output
		if outFile == "" {
			fmt.Fprintf(os.Stderr, "gaston: -ar requires -o <output.a>\n")
			os.Exit(1)
		}
		if err := archiveCreate(outFile, opts.inputs); err != nil {
			fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "gaston: archive %s\n", outFile)
		return
	}

	// ── linker mode ───────────────────────────────────────────────────────
	if opts.linkMode {
		if len(opts.inputs) == 0 {
			fmt.Fprintf(os.Stderr, "gaston: -link requires one or more .o/.a files\n")
			os.Exit(1)
		}
		outFile := opts.output
		if outFile == "" {
			outFile = "a.elf"
		}
		inputs := slices.Clone(opts.inputs)
		for _, lib := range libs {
			path, err := resolveLib(lib, []string(libPaths))
			if err != nil {
				fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
				os.Exit(1)
			}
			inputs = append(inputs, path)
		}
		if err := linkWithOptions(outFile, nil, inputs, linking); err != nil {
			fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "gaston: linked %s\n", outFile)
		return
	}

	// ── -E: preprocess to stdout (GCC-compatible, used by build systems) ──
	if opts.preprocStdout {
		var rawSrc []byte
		var filename string
		if len(opts.inputs) == 0 || opts.inputs[0] == "-" {
			rawSrc, _ = io.ReadAll(os.Stdin)
			filename = "<stdin>"
		} else {
			filename = opts.inputs[0]
			var err error
			rawSrc, err = os.ReadFile(filename)
			if err != nil {
				fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
				os.Exit(1)
			}
		}
		pp := newPP()
		pp.gccLayout, pp.noMarkers, pp.keepComments = true, opts.noLineMarkers, opts.keepComments
		src, err := pp.Preprocess(forceIncludePrefix(forceIncludes)+string(rawSrc), filename)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
			os.Exit(1)
		}
		// -o names the preprocessed text, not the target of the rule.
		deps.add(filename, "", opts.output, false, pp)
		if opts.dumpMacros { // meson identifies the compiler by these
			src = pp.dumpMacros()
		}
		if opts.output == "" || opts.output == "-" {
			fmt.Print(src)
		} else if err := os.WriteFile(opts.output, []byte(src), 0o666); err != nil {
			fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
			os.Exit(1)
		}
		return
	}

	// ── single-file modes: -c, -preprocess, -asm ─────────────────────────
	if opts.compileOnly || opts.preprocFile || opts.asmMode {
		if len(opts.inputs) != 1 {
			usage()
			os.Exit(1)
		}
		infile := opts.inputs[0]
		ext := filepath.Ext(infile)
		base := strings.TrimSuffix(filepath.Base(infile), ext)
		dir := filepath.Dir(infile)

		// Assembly files (.S / .s) are preprocessed by the C preprocessor and
		// then assembled. Delegate to gcc since gaston has no assembler backend.
		if opts.compileOnly && (ext == ".S" || ext == ".s") {
			outFile := opts.output
			if outFile == "" {
				outFile = filepath.Join(dir, base+".o")
			}
			gccArgs := []string{"-c", "-o", outFile}
			if noStdInc {
				gccArgs = append(gccArgs, "-nostdinc")
			}
			gccArgs = append(gccArgs, search.args()...)
			gccArgs = append(gccArgs, macroArgs(defines)...)
			for _, f := range forceIncludes {
				gccArgs = append(gccArgs, "-include", f)
			}
			gccArgs = append(gccArgs, infile)
			cmd := exec.Command("gcc", gccArgs...)
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			if err := cmd.Run(); err != nil {
				fmt.Fprintf(os.Stderr, "gaston: assembler failed: %v\n", err)
				os.Exit(1)
			}
			fmt.Fprintf(os.Stderr, "gaston: wrote %s\n", outFile)
			return
		}

		rawSrc, err := os.ReadFile(infile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
			os.Exit(1)
		}
		pp := newPP()
		src, err := pp.Preprocess(forceIncludePrefix(forceIncludes)+string(rawSrc), infile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
			os.Exit(1)
		}

		deps.add(infile, opts.output, opts.output, false, pp)

		if opts.preprocFile {
			outFile := filepath.Join(dir, base+".pre.c")
			if err := os.WriteFile(outFile, []byte(src), 0644); err != nil {
				fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
				os.Exit(1)
			}
			fmt.Fprintf(os.Stderr, "gaston: wrote %s\n", outFile)
			return
		}

		lex := newLexer(src, infile)
		yyParse(lex)
		if lex.errors > 0 {
			fmt.Fprintf(os.Stderr, "gaston: %d error(s), aborting\n", lex.errors)
			os.Exit(1)
		}
		if lex.result == nil {
			fmt.Fprintf(os.Stderr, "gaston: empty program\n")
			os.Exit(1)
		}
		if err := semCheck(lex.result, false); err != nil {
			fmt.Fprintf(os.Stderr, "%v\n", err)
			os.Exit(1)
		}
		irp := genIR(lex.result)

		if opts.asmMode {
			if err := checkPlan9(irp); err != nil {
				fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
				os.Exit(1)
			}
			asmFile := filepath.Join(dir, base+".s")
			asmOut, err := os.Create(asmFile)
			if err != nil {
				fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
				os.Exit(1)
			}
			genARM64(irp, asmOut)
			asmOut.Close()
			fmt.Fprintf(os.Stderr, "gaston: wrote %s\n", asmFile)
			if err := genRuntime(filepath.Join(dir, base)); err != nil {
				fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
				os.Exit(1)
			}
			return
		}

		// -c: compile to .o file on disk.
		outFile := opts.output
		if outFile == "" {
			outFile = filepath.Join(dir, base+".o")
		}
		if err := genObjectFile(irp, outFile); err != nil {
			fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "gaston: wrote %s\n", outFile)
		return
	}

	// ── default mode: compile + link ──────────────────────────────────────
	// Accepts a mix of .c/.cm source files, .o object files, and .a archives.
	// Source files are compiled to in-memory objects; everything is linked
	// into a single ELF executable.
	if len(opts.inputs) == 0 {
		usage()
		os.Exit(1)
	}

	var objs []*objFile
	var archivePaths []string
	firstName := ""

	for _, arg := range opts.inputs {
		ext := filepath.Ext(arg)
		switch ext {
		case ".c":
			if firstName == "" {
				firstName = strings.TrimSuffix(filepath.Base(arg), ext)
			}
			rawSrc, err := os.ReadFile(arg)
			if err != nil {
				fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
				os.Exit(1)
			}
			pp := newPP()
			src, err := pp.Preprocess(forceIncludePrefix(forceIncludes)+string(rawSrc), arg)
			if err != nil {
				fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
				os.Exit(1)
			}
			deps.add(arg, opts.output, opts.output, true, pp)
			lex := newLexer(src, arg)
			yyParse(lex)
			if lex.errors > 0 {
				fmt.Fprintf(os.Stderr, "gaston: %d error(s) in %s\n", lex.errors, arg)
				os.Exit(1)
			}
			if lex.result == nil {
				fmt.Fprintf(os.Stderr, "gaston: empty program: %s\n", arg)
				os.Exit(1)
			}
			if err := semCheck(lex.result, false); err != nil {
				fmt.Fprintf(os.Stderr, "%v\n", err)
				os.Exit(1)
			}
			irp := genIR(lex.result)
			objData, err := genObjectBytes(irp)
			if err != nil {
				fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
				os.Exit(1)
			}
			obj, err := loadObjFromBytes(arg, objData)
			if err != nil {
				fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
				os.Exit(1)
			}
			objs = append(objs, obj)
		case ".S", ".s":
			// Delegate assembly to gcc; write a temp .o and load it.
			tmpObj, err := os.CreateTemp("", "gaston-asm-*.o")
			if err != nil {
				fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
				os.Exit(1)
			}
			tmpObj.Close()
			gccArgs := []string{"-c", "-o", tmpObj.Name()}
			if noStdInc {
				gccArgs = append(gccArgs, "-nostdinc")
			}
			gccArgs = append(gccArgs, search.args()...)
			gccArgs = append(gccArgs, macroArgs(defines)...)
			gccArgs = append(gccArgs, arg)
			cmd := exec.Command("gcc", gccArgs...)
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			if err := cmd.Run(); err != nil {
				fmt.Fprintf(os.Stderr, "gaston: assembler failed for %s: %v\n", arg, err)
				os.Exit(1)
			}
			obj, err := loadObjFile(tmpObj.Name())
			if err != nil {
				fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
				os.Exit(1)
			}
			objs = append(objs, obj)
		case ".o":
			obj, err := loadObjFile(arg)
			if err != nil {
				fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
				os.Exit(1)
			}
			objs = append(objs, obj)
		case ".a":
			archivePaths = append(archivePaths, arg)
		default:
			fmt.Fprintf(os.Stderr, "gaston: unrecognized file type: %s\n", arg)
			os.Exit(1)
		}
	}

	// Resolve -l flags into archive paths.
	for _, lib := range libs {
		path, err := resolveLib(lib, []string(libPaths))
		if err != nil {
			fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
			os.Exit(1)
		}
		archivePaths = append(archivePaths, path)
	}

	outFile := opts.output
	if outFile == "" {
		outFile = firstName
	}
	if outFile == "" {
		outFile = "a.out"
	}

	if err := linkWithOptions(outFile, objs, archivePaths, linking); err != nil {
		fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "gaston: wrote %s\n", outFile)
}
