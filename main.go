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
//	gaston -r -o <out.o> a.o b.o …      — link object files into one object
//	gaston -musl …                      — with either linking mode: link for musl
//	gaston -asm <file.cm>               — emit Plan 9 .s + Go bridge (legacy)
//
//go:generate go tool golang.org/x/tools/cmd/goyacc -o parser.go grammar.y
package main

import (
	"fmt"
	"io"
	"os"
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

// usage is printed to standard error for a command with no input, which after
// any other mistake would bury the message, and to standard output for
// --help, where configure scripts read it: curl's looks for fvisibility=.
func usage(w io.Writer) {
	fmt.Fprint(w, `usage:
  gaston [flags] file.c [file2.c ...] [lib.a]  — compile + link to ELF
  gaston -c [-o out.o] <file.c>                — compile to object file
  gaston -link -o out a.o b.o …                — link objects/archives
  gaston -ar -o libfoo.a a.o b.o …             — build static library
  gaston -preprocess <file.c>                  — preprocess only

flags:
  -I <dir>          add include search path
  -nostdinc         search only -I directories for headers
  -fgnu89-inline    give inline the meaning it has in GNU C90
  -fno-inline-asm   make an asm statement with instructions an error
  -D NAME[=val]     define preprocessor macro
  -U NAME           undefine preprocessor macro
  -L <dir>          add library search path
  -l <name>         link against lib<name>.a
  -o <file>         output file name
  -r                link the objects into one object (as ld -r), not a program;
                    nothing is added that was not named
  -S -o /dev/null   compile and write nothing: how build systems ask whether an
                    option is taken. -S with another output is an error
  -mlong-double-64  make long double the same as double
  -fPIC, -fPIE      position independent code: of shared libraries, of -pie
  -fvisibility=<v>  which symbols a shared library exports: default, hidden, ...
  -shared, -pie     with -musl: make a shared library, a position independent
                    executable; -static-pie, -rdynamic, -Wl,-soname,<name>,
                    -Wl,-rpath,<dir> and others of GNU ld are taken as well.
                    An executable is dynamic with -pie or a shared library
  -Wno-default-runtime-wide-format
                    no warning for %ls and the like, which the default runtime lacks
  --param <n>=<v>   an optimizer parameter of GCC 13: accepted, nothing is done
  --help            print this
  -std=<standard>   predefine the macros of c90, c99, c11, c17, gnu99, ... (default gnu17)
  --target=<name>   the system that the program is for: arm64-apple-macos[<version>]
                    is macOS on arm64, where gaston makes programs, libraries
                    (-dynamiclib, -shared) and plug-ins (-bundle), linked with
                    the libraries of an SDK; aarch64-linux-gnu and
                    aarch64-linux-musl are Linux. Also -target <name>; -arch
                    arm64, -mmacos-version-min=<version> and
                    -mmacosx-version-min=<version> go with macOS, of which the
                    oldest is 13. Without it the target is what $GASTON_TARGET
                    names, else the Mac that gaston runs on, else Linux; -musl
                    asks for Linux on a Mac too
  -isysroot <dir>   with the target for macOS: the SDK, which has the headers
                    and the libraries of the system (default: $SDKROOT, then
                    what xcrun names). -F <dir>, -iframework <dir> and
                    -framework <name> are for its frameworks; the options of
                    Apple's linker are taken as cc takes them, also after -Wl,
  -musl             compile and link for musl, from the sysroot beside gaston
  --sysroot <dir>   the sysroot of -musl (or $GASTON_SYSROOT), as written by
                    'go run ./cmd/muslbuild -install <dir>'; without -musl, the
                    directory of libc/ and libgastonc.a (or $GASTON_RUNTIME)

.S and .s files are assembled by gaston itself, .S files after preprocessing.
`)
}

// muslEmptyLib reports the libraries that musl installs empty: all of it is in
// libc.a.
func muslEmptyLib(name string) bool {
	switch name {
	case "m", "rt", "pthread", "crypt", "util", "xnet", "resolv", "dl":
		return true
	}
	return false
}

func main() {
	defer func() {
		if r := recover(); r != nil {
			switch err := r.(type) {
			case layoutError, asmErrors:
				fmt.Fprintln(os.Stderr, err)
			default:
				panic(r)
			}
			os.Exit(1)
		}
	}()

	opts, err := parseArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "gaston: error: %v\n", err)
		os.Exit(1)
	}
	if opts.help {
		usage(os.Stdout)
		return
	}
	if opts.version {
		fmt.Print(banner(opts.musl))
		return
	}
	if opts.query != "" {
		opts.answer()
		return
	}
	for _, note := range opts.notes {
		if !warnOpts.inhibit {
			fmt.Fprintf(os.Stderr, "gaston: warning: %s\n", note)
		}
	}
	if err := opts.notWrittenForMacOS(); err != nil {
		fmt.Fprintf(os.Stderr, "gaston: error: %v\n", err)
		os.Exit(1)
	}
	if opts.linkerVersion {
		if targetSystem.format == formatMachO {
			fmt.Fprint(os.Stderr, macLinkerBanner())
		} else {
			// Meson needs "GNU" here to know that the options are GNU ld's.
			fmt.Printf("gaston built-in linker, version %s; takes options of GNU ld and is not GNU ld\n", version())
		}
		if opts.noInputs() {
			return
		}
	}
	if opts.verbose {
		fmt.Fprint(os.Stderr, verboseBanner(opts.musl))
		if opts.noInputs() {
			return
		}
	}
	if opts.preprocStdout && len(opts.inputs) == 0 {
		fmt.Fprintln(os.Stderr, "gaston: fatal error: no input files")
		os.Exit(1)
	}
	fcommon = opts.common
	linking := linkOptions{musl: opts.musl, noStdLib: opts.noStdLib, noStartFiles: opts.noStartFiles, verbose: opts.verbose || opts.linkVerbose, mapFile: opts.mapFile, stack: opts.linkStack, noStackWarning: opts.noStackWarning, repair: opts.repair(), keepSyms: opts.keepSyms(), noDebug: opts.noDebug()}
	// wrote says what was made, with -v.
	wrote := func(verb, file string) {
		if opts.verbose {
			fmt.Fprintf(os.Stderr, "gaston: %s %s\n", verb, file)
		}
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

	var musl muslAdditions
	var runtimeLib, linkHint string
	if !opts.musl {
		runtimeLib, linkHint = opts.useRuntime()
	} else {
		var err error
		if musl, err = opts.useSysroot(); err != nil {
			fmt.Fprintf(os.Stderr, "gaston: error: %v\n", err)
			os.Exit(1)
		}
		search.system = append(search.system, musl.includes...)
		if musl.libPath != "" {
			libPaths = append(libPaths, musl.libPath)
		}
	}

	// The headers of the SDK of macOS are behind the compiler's own (sdk.go).
	search.after = append(search.after, macHeaders.includeDirs()...)

	if opts.undef {
		defines = append(undefineTarget(), defines...)
	}

	newPP := func() *preprocessor {
		pp := newPreprocessorStdInc([]string(includePaths), []string(defines), noStdInc)
		pp.setSearch(search)
		if opts.verbose {
			pp.printSearch(os.Stderr)
		}
		if !opts.preprocStdout && !opts.preprocFile {
			pp.lineMarkers = true // for the lexer's diagnostics
		}
		pp.forced = len(forceIncludes)
		return pp
	}

	deps := &depWriter{opts: &opts.deps}

	// ── -M, -MM: the dependencies are the output ──────────────────────────
	if opts.deps.only || opts.deps.onlyUser {
		var rules strings.Builder
		for _, source := range opts.inputs {
			name, rawSrc, err := readSource(source)
			if err == nil {
				pp := newPP()
				if opts.inputExt(source) == ".S" {
					defer pp.forAssembler()()
				}
				if _, err = pp.Preprocess(forceIncludePrefix(forceIncludes)+string(rawSrc), name); err == nil {
					rules.WriteString(opts.deps.rule(name, "", pp.deps))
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
		wrote("archive", outFile)
		return
	}

	// ── linker mode ───────────────────────────────────────────────────────
	if opts.linkMode {
		if len(opts.inputs) == 0 {
			fmt.Fprintf(os.Stderr, "gaston: -link requires one or more .o/.a files\n")
			os.Exit(1)
		}
		outFile := opts.output
		if targetSystem.format == formatMachO {
			if outFile == "" {
				outFile = "a.out"
			}
			if err := opts.linkMacOS(outFile, nil); err != nil {
				fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
				os.Exit(1)
			}
			wrote("linked", outFile)
			return
		}
		if outFile == "" {
			outFile = "a.elf"
		}
		if opts.relocatable {
			outFile := opts.output
			if outFile == "" {
				outFile = "a.out"
			}
			var rel []relInput
			for _, in := range opts.inputs {
				rel = append(rel, relInput{name: in})
			}
			for _, lib := range libs {
				path, err := resolveLib(lib, []string(libPaths))
				if err != nil {
					fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
					os.Exit(1)
				}
				rel = append(rel, relInput{name: path})
			}
			if err := relocatableLink(outFile, rel); err != nil {
				fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
				os.Exit(1)
			}
			wrote("linked", outFile)
			return
		}
		if opts.plan != nil {
			if err := opts.plan.link(outFile, nil, linking); err != nil {
				fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
				os.Exit(1)
			}
			wrote("linked", outFile)
			return
		}
		inputs := slices.Clone(opts.inputs)
		for _, lib := range libs {
			path, err := resolveLib(lib, []string(libPaths))
			if err != nil && opts.musl && muslEmptyLib(lib) {
				continue
			}
			if err != nil {
				fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
				os.Exit(1)
			}
			inputs = append(inputs, path)
		}
		if musl.crt != "" {
			inputs = append([]string{musl.crt}, inputs...)
		}
		if musl.libc != "" {
			inputs = append(inputs, musl.libc)
		}
		if err := linkWithOptions(outFile, nil, inputs, linking); err != nil {
			fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
			os.Exit(1)
		}
		wrote("linked", outFile)
		return
	}

	// ── -E: preprocess to stdout (GCC-compatible, used by build systems) ──
	if opts.preprocStdout {
		var rawSrc []byte
		var filename string
		if opts.inputs[0] == "-" {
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
		if len(opts.inputs) > 0 && opts.inputExt(opts.inputs[0]) == ".S" {
			defer pp.forAssembler()()
		}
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
	if opts.compileOnly || opts.preprocFile || opts.asmMode || opts.syntaxOnly {
		several := opts.compileOnly || opts.syntaxOnly
		if len(opts.inputs) == 0 {
			usage(os.Stderr)
			os.Exit(1)
		}
		if len(opts.inputs) > 1 && !several {
			fmt.Fprintln(os.Stderr, "gaston: error: one input file at a time with -preprocess and -asm")
			os.Exit(1)
		}
		if len(opts.inputs) > 1 && opts.output != "" && !opts.syntaxOnly {
			fmt.Fprintln(os.Stderr, "gaston: error: cannot specify '-o' with '-c' and several files")
			os.Exit(1)
		}
		single := func(infile string) {
			ext := opts.inputExt(infile)
			base := strings.TrimSuffix(filepath.Base(infile), ext)
			dir := filepath.Dir(infile)

			// Assembler sources; .S files are preprocessed.
			if opts.compileOnly && (ext == ".S" || ext == ".s") {
				outFile := opts.output
				if outFile == "" {
					outFile = base + ".o" // in the current directory, as with gcc
				}
				data := assembleInput(infile, ext == ".S", newPP, forceIncludes, func(pp *preprocessor) {
					deps.add(infile, opts.output, opts.output, false, pp)
				})
				if err := os.WriteFile(outFile, data, 0o666); err != nil {
					fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
					os.Exit(1)
				}
				wrote("wrote", outFile)
				return
			}

			name, rawSrc, err := readSource(infile)
			if err != nil {
				fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
				os.Exit(1)
			}
			pp := newPP()
			src, err := pp.Preprocess(forceIncludePrefix(forceIncludes)+string(rawSrc), name)
			if err != nil {
				fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
				os.Exit(1)
			}

			deps.add(name, opts.output, opts.output, false, pp)

			if opts.preprocFile {
				outFile := filepath.Join(dir, base+".pre.c")
				if err := os.WriteFile(outFile, []byte(src), 0644); err != nil {
					fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
					os.Exit(1)
				}
				wrote("wrote", outFile)
				return
			}

			lex := newLexer(src, name)
			lex.mainFile = originalName(name, rawSrc)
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
			if opts.syntaxOnly {
				return
			}
			irp := genIR(lex.result)
			if irp.Werror {
				fmt.Fprintln(os.Stderr, "gaston: some warnings being treated as errors")
				os.Exit(1)
			}

			if opts.asmMode {
				if err := tgt.code.checkText(irp); err != nil {
					fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
					os.Exit(1)
				}
				asmFile := filepath.Join(dir, base+".s")
				asmOut, err := os.Create(asmFile)
				if err != nil {
					fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
					os.Exit(1)
				}
				err = tgt.code.genText(irp, asmOut)
				asmOut.Close()
				if err != nil {
					fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
					os.Exit(1)
				}
				wrote("wrote", asmFile)
				if err := genRuntime(filepath.Join(dir, base)); err != nil {
					fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
					os.Exit(1)
				}
				return
			}

			// -c: compile to .o file on disk.
			outFile := opts.output
			if outFile == "" {
				outFile = base + ".o" // in the current directory, as with gcc
			}
			if err := genObjectFile(irp, outFile); err != nil {
				fmt.Fprintln(os.Stderr, objectError(err))
				os.Exit(1)
			}
			wrote("wrote", outFile)
			return
		}
		for _, infile := range opts.inputs {
			if ext := opts.inputExt(infile); several && (ext == ".o" || ext == ".a") {
				if !warnOpts.inhibit {
					fmt.Fprintf(os.Stderr, "gaston: warning: %s: linker input file unused because linking not done\n", infile)
				}
				continue
			}
			single(infile)
		}
		return
	}

	// ── default mode: compile + link ──────────────────────────────────────
	// Accepts a mix of .c/.cm source files, .o object files, and .a archives.
	// Source files are compiled to in-memory objects; everything is linked
	// into a single ELF executable.
	if opts.noInputs() {
		usage(os.Stderr)
		os.Exit(1)
	}

	var objs []*objFile
	// For macOS the linker is another one, which reads the files that the
	// command names itself (macldrive.go): only what is compiled here is
	// kept, by the name of its source.
	macOS := targetSystem.format == formatMachO
	macObjects := map[string][]byte{}
	var archivePaths []string
	// With -r the objects go to the relocatable link as they are (relink.go).
	var rel []relInput

	inputs := opts.inputs
	if musl.crt != "" {
		inputs = append([]string{musl.crt}, inputs...)
	}
	for _, arg := range inputs {
		ext := opts.inputExt(arg)
		switch ext {
		case ".c":
			name, rawSrc, err := readSource(arg)
			if err != nil {
				fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
				os.Exit(1)
			}
			pp := newPP()
			src, err := pp.Preprocess(forceIncludePrefix(forceIncludes)+string(rawSrc), name)
			if err != nil {
				fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
				os.Exit(1)
			}
			deps.add(name, opts.output, opts.output, true, pp)
			lex := newLexer(src, name)
			lex.mainFile = originalName(name, rawSrc)
			yyParse(lex)
			if lex.errors > 0 {
				fmt.Fprintf(os.Stderr, "gaston: %d error(s) in %s\n", lex.errors, name)
				os.Exit(1)
			}
			if lex.result == nil {
				fmt.Fprintf(os.Stderr, "gaston: empty program: %s\n", name)
				os.Exit(1)
			}
			if err := semCheck(lex.result, false); err != nil {
				fmt.Fprintf(os.Stderr, "%v\n", err)
				os.Exit(1)
			}
			irp := genIR(lex.result)
			if irp.Werror {
				fmt.Fprintln(os.Stderr, "gaston: some warnings being treated as errors")
				os.Exit(1)
			}
			objData, err := genObjectBytes(irp)
			if err != nil {
				fmt.Fprintln(os.Stderr, objectError(err))
				os.Exit(1)
			}
			if macOS {
				macObjects[arg] = objData
				continue
			}
			if opts.relocatable {
				rel = append(rel, relInput{name: name, data: objData})
				continue
			}
			obj, err := loadObjFromBytes(name, objData)
			if err != nil {
				fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
				os.Exit(1)
			}
			objs = append(objs, obj)
		case ".S", ".s":
			objData := assembleInput(arg, ext == ".S", newPP, forceIncludes, func(pp *preprocessor) {
				deps.add(arg, opts.output, opts.output, true, pp)
			})
			if macOS {
				macObjects[arg] = objData
				continue
			}
			if opts.relocatable {
				rel = append(rel, relInput{name: arg, data: objData})
				continue
			}
			obj, err := loadObjFromBytes(arg, objData)
			if err != nil {
				fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
				os.Exit(1)
			}
			objs = append(objs, obj)
		case ".o":
			if macOS {
				continue
			}
			if opts.relocatable {
				rel = append(rel, relInput{name: arg})
				continue
			}
			if isArchiveFile(arg) {
				archivePaths = append(archivePaths, arg)
				continue
			}
			obj, err := loadObjFile(arg)
			if err != nil {
				fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
				os.Exit(1)
			}
			objs = append(objs, obj)
		case ".a":
			if macOS {
				continue
			}
			if opts.relocatable {
				rel = append(rel, relInput{name: arg})
				continue
			}
			archivePaths = append(archivePaths, arg)
		default:
			if macOS {
				continue // a library, or a file that says what one has: the linker says what it is
			}
			if opts.plan != nil && isSharedLib(arg) {
				continue
			}
			fmt.Fprintf(os.Stderr, "gaston: unrecognized file type: %s\n", arg)
			os.Exit(1)
		}
	}

	if macOS {
		outFile := opts.output
		if outFile == "" {
			outFile = "a.out"
		}
		if err := opts.linkMacOS(outFile, macObjects); err != nil {
			fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
			os.Exit(1)
		}
		wrote("wrote", outFile)
		return
	}

	// Resolve -l flags into archive paths.
	for _, lib := range libs {
		if opts.plan != nil {
			break // it has them (dynopt.go)
		}
		path, err := resolveLib(lib, []string(libPaths))
		if err != nil && opts.musl && muslEmptyLib(lib) {
			continue
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
			os.Exit(1)
		}
		archivePaths = append(archivePaths, path)
	}
	if musl.libc != "" && !opts.relocatable {
		archivePaths = append(archivePaths, musl.libc)
	}
	if runtimeLib != "" && !opts.relocatable {
		archivePaths = append(archivePaths, runtimeLib)
	}

	outFile := opts.output
	if outFile == "" {
		outFile = "a.out"
	}
	if opts.plan != nil {
		if err := opts.plan.link(outFile, objs, linking); err != nil {
			fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
			os.Exit(1)
		}
		wrote("wrote", outFile)
		return
	}

	if opts.relocatable {
		// The archives that -l names, and no library that was not named.
		for _, path := range archivePaths {
			rel = append(rel, relInput{name: path})
		}
		if err := relocatableLink(outFile, rel); err != nil {
			fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
			os.Exit(1)
		}
		wrote("wrote", outFile)
		return
	}

	if err := linkWithOptions(outFile, objs, archivePaths, linking); err != nil {
		fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
		if linkHint != "" && strings.Contains(err.Error(), "undefined symbol") {
			fmt.Fprintf(os.Stderr, "gaston: %s\n", linkHint)
		}
		os.Exit(1)
	}
	wrote("wrote", outFile)
}
