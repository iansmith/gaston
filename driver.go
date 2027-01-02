package main

import (
	"debug/elf"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// driver.go: the command line. It is GCC's: options and inputs in any order,
// an option's value joined to it or in the next argument. An option that is not
// listed here is an error, so that none is swallowed by accident.

// options is what the command line asks for.
type options struct {
	sysroot       string            // --sysroot
	language      string            // of -x, for the inputs that follow
	asExt         map[string]string // the inputs whose language -x gives, with the extension of that
	syntaxOnly    bool              // -fsyntax-only
	compileOnly   bool              // -c
	assemblyOnly  bool              // -S, which only -o /dev/null goes with
	preprocStdout bool              // -E
	preprocFile   bool              // -preprocess
	asmMode       bool              // -asm
	linkMode      bool              // -link
	arMode        bool              // -ar
	musl          bool              // -musl
	version       bool              // --version
	dumpMacros    bool              // -dM
	output        string
	inputs        []string
	includePaths  includeFlags
	quoteDirs     []string    // -iquote
	systemDirs    []string    // -isystem
	afterDirs     []string    // -idirafter
	defines       defineFlags // -D and -U, in order (see undef.go)
	libPaths      libPathFlags
	libs          libFlags
	forceIncludes []string
	freestanding  bool     // -ffreestanding, undone by -fhosted
	common        bool     // -fcommon
	noStdLib      bool     // -nostdlib
	noStartFiles  bool     // -nostartfiles, -nostdlib
	noDefaultLibs bool     // -nodefaultlibs, -nostdlib
	verbose       bool     // -v
	help          bool     // --help
	notes         []string // warnings about options
	assemblerArgs []string // of -Wa and -Xassembler
	linkerArgs    []string // -Wl, -Xlinker, -z and -e
	linkerVersion bool     // -Wl,--version
	linkVerbose   bool     // -Wl,--verbose
	archGiven     bool     // -march=, which -mcpu= does not change
	cpuGiven      bool     // -mcpu=
	// What the options of the linker say about the faults of processors, nil for
	// nothing, and what -m says.
	linkRepair     *repairMode
	machineRepair  repairMode
	relocatable    bool   // -r: the output is an object (relink.go)
	strip          bool   // -s
	stripDebug     bool   // -Wl,-S: no sections for a debugger
	discardAll     bool   // -Wl,-x: no symbols that are local to a file
	mapFile        string // -Wl,-Map
	linkStack      string // -z execstack or noexecstack (nestedlink.go)
	noStackWarning bool   // -Wl,--no-warn-execstack
	query          string // -dumpversion and the like
	undef          bool   // -undef
	noLineMarkers  bool   // -P
	keepComments   bool   // -C
	macroComments  bool   // -CC
	deps           depOptions
	link           linkRequest    // dynopt.go
	target         targetOptions  // system.go
	plainChar      []plainCharArg // -f[un]signed-char, checked after chooseTarget
	plan           *linkPlan
	macPlan        macLinkOptions // the link of a command for macOS (macldrive.go)
}

// valueOption is an option that takes a value, joined to it or separate.
type valueOption struct {
	name string
	set  func(*options, string) error
}

// valueOptions: a name that starts with another one comes before it.
var valueOptions = []valueOption{
	{"-include", func(o *options, v string) error {
		o.forceIncludes = append(o.forceIncludes, strings.TrimPrefix(v, "="))
		return nil
	}},
	{"-isystem", func(o *options, v string) error { o.systemDirs = append(o.systemDirs, v); return nil }},
	{"-idirafter", func(o *options, v string) error { o.afterDirs = append(o.afterDirs, v); return nil }},
	{"-iquote", func(o *options, v string) error { o.quoteDirs = append(o.quoteDirs, v); return nil }},
	{"-MF", func(o *options, v string) error { o.deps.file = v; return nil }},
	{"-MT", func(o *options, v string) error { o.deps.targets = append(o.deps.targets, v); return nil }},
	{"-MQ", func(o *options, v string) error { o.deps.targets = append(o.deps.targets, makeQuote(v)); return nil }},
	{"-Xlinker", func(o *options, v string) error { o.passToLinker(v); return nil }},
	{"-Xassembler", func(o *options, v string) error { o.assemblerArgs = append(o.assemblerArgs, v); return nil }},
	{"-z", func(o *options, v string) error { o.passToLinker("-z", v); return nil }},
	{"-e", func(o *options, v string) error { o.passToLinker("-e", v); return nil }},
	{"-u", func(o *options, v string) error { o.passToLinker("-u", v); return nil }},
	{"-x", func(o *options, v string) error {
		if xLanguages[v] == "" && v != "none" {
			return fmt.Errorf("language %s not supported", v)
		}
		o.language = v
		return nil
	}},
	{"-o", func(o *options, v string) error { o.output = v; return nil }},
	{"-I", func(o *options, v string) error { return o.includePaths.Set(v) }},
	{"-D", func(o *options, v string) error { return o.defines.Set(v) }},
	{"-U", func(o *options, v string) error { return undefFlags{&o.defines}.Set(v) }},
	{"-A", func(o *options, v string) error { return assertFlags{&o.defines}.Set(v) }},
	{"-L", func(o *options, v string) error { return o.libPaths.Set(v) }},
	{"-l", func(o *options, v string) error { o.link.add(linkItem{lib: v}); return o.libs.Set(v) }},
}

// parseArgs reads the arguments of the command.
func parseArgs(args []string) (*options, error) {
	o := &options{}
	// gaston's own modes and settings.
	flags := map[string]*bool{
		"c": &o.compileOnly, "S": &o.assemblyOnly, "E": &o.preprocStdout, "preprocess": &o.preprocFile,
		"asm": &o.asmMode, "link": &o.linkMode, "ar": &o.arMode, "musl": &o.musl,
		"nostdinc": &noStdInc, "pedantic-errors": &pedanticErrors,
		"fgnu89-inline": &gnu89Inline, "fno-inline-asm": &noInlineAsm, "mlong-double-64": &useLongDouble64,
		"dM": &o.dumpMacros, "version": &o.version, "help": &o.help, "fsyntax-only": &o.syntaxOnly,
		"M": &o.deps.only, "MM": &o.deps.onlyUser, "MD": &o.deps.side, "MMD": &o.deps.sideUser,
		"MP":        &o.deps.phony,
		"trigraphs": &trigraphsOption,
		"undef":     &o.undef, "P": &o.noLineMarkers, "C": &o.keepComments, "CC": &o.macroComments,
	}
	floatingOptions, ofast = nil, false
	tgt = selectedTarget(args)
	tgt.front.reset()
	picMode, picLevel, noPLT, defaultVisibility, tlsModelOption = picNone, 0, false, 0, tlsGlobalDynamic
	// As with GCC what -Wp, passes on comes after all the other options.
	var last []string
next:
	for i := 0; i < len(args) || len(last) > 0; i++ {
		if i == len(args) {
			args, last = slices.Concat(args, last), nil
		}
		arg := args[i]
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			o.inputs = append(o.inputs, arg)
			o.link.add(linkItem{input: arg})
			if ext := xLanguages[o.language]; ext != "" {
				if o.asExt == nil {
					o.asExt = map[string]string{}
				}
				o.asExt[arg] = ext
			}
			continue
		}
		if list, ok := strings.CutPrefix(arg, "-Wp,"); ok {
			passed, err := o.preprocessorOptions(strings.Split(list, ","))
			if err != nil {
				return nil, fmt.Errorf("%s: %w", arg, err)
			}
			last = append(last, passed...)
			continue
		}
		name := strings.TrimPrefix(arg[1:], "-")
		if list, ok := strings.CutPrefix(arg, "-Wl,"); ok {
			o.passToLinker(strings.Split(list, ",")...)
			continue
		}
		if list, ok := strings.CutPrefix(arg, "-Wa,"); ok {
			o.assemblerArgs = append(o.assemblerArgs, strings.Split(list, ",")...)
			continue
		}
		if strings.HasPrefix(name, "print-prog-name=") || strings.HasPrefix(name, "print-file-name=") {
			o.query = name
			continue
		}
		switch name {
		case "print-multi-os-directory", "print-multi-directory", "print-multiarch", "dumpversion", "dumpfullversion", "dumpmachine", "print-search-dirs", "print-libgcc-file-name":
			o.query = name
			continue
		}
		if handled, err := o.targetOption(arg, func() (string, error) {
			if i+1 == len(args) {
				return "", fmt.Errorf("missing argument to '%s'", arg)
			}
			i++
			return args[i], nil
		}); err != nil {
			return nil, err
		} else if handled {
			continue
		}
		if b := flags[name]; b != nil {
			*b = true
			// It asks for what -Wpedantic does, at its place among the
			// options: a later -Wno-pedantic still counts.
			if name == "pedantic-errors" {
				if err := o.warning("pedantic"); err != nil {
					return nil, err
				}
				warnOpts.strictly()
			}
			continue
		}
		if dir, ok := strings.CutPrefix(arg, "--sysroot="); ok {
			o.sysroot = dir
			continue
		}
		if arg == "--sysroot" {
			if i+1 == len(args) {
				return nil, fmt.Errorf("missing argument to '%s'", arg)
			}
			i++
			o.sysroot = args[i]
			continue
		}
		if param, ok := strings.CutPrefix(arg, "--param="); ok || arg == "--param" {
			if !ok {
				if i+1 == len(args) {
					return nil, fmt.Errorf("missing argument to '%s'", arg)
				}
				i++
				param = args[i]
			}
			if err := checkParam(param); err != nil {
				return nil, err
			}
			continue
		}
		if std, ok := strings.CutPrefix(name, "std="); ok {
			var err error
			if cStd, err = parseCStandard(std); err != nil {
				return nil, fmt.Errorf("%s: %w", arg, err)
			}
			continue
		}
		if name == "ffreestanding" || name == "fhosted" {
			o.freestanding = name == "ffreestanding"
			freestanding = o.freestanding
		}
		if builtinOption(name) || instrumentOption(name) {
			continue
		}
		if isWarningOption(name) {
			if err := o.warning(name); err != nil {
				return nil, err
			}
			continue
		}
		if handled, err := o.codeOption(arg, name); err != nil {
			return nil, err
		} else if handled {
			continue
		}
		for _, v := range valueOptions {
			value, ok := strings.CutPrefix(arg, v.name)
			if !ok {
				continue
			}
			if value == "" {
				if i+1 == len(args) {
					return nil, fmt.Errorf("missing argument to '%s'", arg)
				}
				i++
				value = args[i]
			}
			if err := v.set(o, value); err != nil {
				return nil, fmt.Errorf("%s: %w", arg, err)
			}
			continue next
		}
		return nil, fmt.Errorf("unrecognized command-line option '%s'", arg)
	}
	wasNoStdInc := noStdInc
	if err := o.chooseTarget(); err != nil {
		return nil, err
	}
	for _, pc := range o.plainChar {
		if known, refused := plainCharOption(pc.rest); refused != "" {
			return nil, fmt.Errorf("%s: not supported: %s", pc.arg, refused)
		} else if !known {
			return nil, fmt.Errorf("unrecognized command-line option '%s'", pc.arg)
		}
	}
	if !o.musl && !wasNoStdInc || targetSystem.macos {
		// The default runtime has no threads, and so no <threads.h>: C11 lets
		// an implementation without them say so. musl has them, with -musl or
		// named by -nostdinc and -I; macOS has none. Ahead of -D and -U, which
		// can change it.
		o.defines = append(defineFlags{"__STDC_NO_THREADS__=1"}, o.defines...)
	}
	o.defines = append(picMacros(), o.defines...) // as above
	warnWideFormats = !o.musl && !noStdInc && !o.freestanding
	if o.deps.only || o.deps.onlyUser {
		warnOpts.inhibit = true // as with GCC, -M implies -w
	}
	// Only the preprocessor takes standard input without being told what it is.
	if !o.preprocStdout && slices.Contains(o.inputs, "-") && o.asExt["-"] == "" {
		return nil, errors.New("-E or -x required when input is from standard input")
	}
	if err := assemblerOptions(o.assemblerArgs); err != nil {
		return nil, err
	}
	if targetSystem.format == formatMachO {
		// The linker of a Mac has options of its own (macldrive.go).
		var err error
		if o.macPlan, err = o.macLinkPlan(); err != nil {
			return nil, err
		}
	} else if err := o.linkerOptions(o.linkerArgs); err != nil {
		return nil, err
	}
	if err := o.linkKind(); err != nil {
		return nil, err
	}
	if err := o.assemblyProbe(); err != nil {
		return nil, err
	}
	if err := o.relocatableLink(); err != nil {
		return nil, err
	}
	if o.macroComments {
		o.keepComments = true
		o.note("-CC: comments in macro definitions are not kept")
	}
	return o, o.deps.check()
}

// selectedTarget finds the processor before interpreting machine options.
// Use the driver's option parser to consume values such as framework names.
// The full pass diagnoses errors and chooseTarget checks the entire triple.
func selectedTarget(args []string) *target {
	var scan options
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "-musl" || arg == "--musl" {
			scan.musl = true
			continue
		}
		if arg == "--sysroot" || arg == "--param" ||
			slices.ContainsFunc(valueOptions, func(v valueOption) bool { return v.name == arg }) {
			i++
			continue
		}
		scan.targetOption(arg, func() (string, error) {
			i++
			if i == len(args) {
				return "", nil
			}
			return args[i], nil
		})
	}
	name := scan.target.target
	if name == "" && !scan.musl {
		name = defaultTarget()
	}
	arch, _, _ := strings.Cut(name, "-")
	for _, t := range targets {
		if t.matchesArch(arch) {
			return t
		}
	}
	return targets[0]
}

// assemblyProbe is what -S comes to. gaston writes object files; the assembly
// text that it can print (-asm) is not read by an assembler, so nothing checks
// it and no build can use it. But a build system asks whether the compiler
// takes an option by compiling to assembly that it throws away, as Kbuild's
// cc-option does:
//
//	$(CC) $(CFLAGS) -fno-builtin-strlen -S -o /dev/null -xc /dev/null
//
// and to refuse that says no to every option, so that the program is built
// without the ones its authors chose, -funsigned-char and -std=gnu99 among
// them. So -S with the output thrown away is a whole compile, to an object
// that is thrown away as well: its exit status says whether the options and
// the source are taken. With any other output it is an error. As with GCC,
// -E comes first and -c makes no difference.
func (o *options) assemblyProbe() error {
	if !o.assemblyOnly || o.preprocStdout || o.deps.only || o.deps.onlyUser {
		return nil
	}
	if !isDevNull(o.output) {
		return errors.New("-S: not supported: gaston writes object files, and its assembly text is not checked by an assembler; " +
			"use -c (-S -o " + os.DevNull + " compiles and writes nothing, for probes of options)")
	}
	o.compileOnly = true
	return nil
}

// relocatableLink is what -r comes to: the link writes an object and takes
// nothing that was not named, as with GCC, whose -r implies -nostdlib. What
// asks for something of a program, or would take from the object what a later
// link needs, is refused and not dropped.
func (o *options) relocatableLink() error {
	if !o.relocatable {
		return nil
	}
	o.noStdLib, o.noStartFiles, o.noDefaultLibs = true, true, true
	switch {
	case o.strip:
		return errors.New("-r with -s: not supported: the object would lose the symbols that the next link needs")
	case o.stripDebug:
		return errors.New("-r with -S: not supported: the object keeps every section")
	case o.mapFile != "":
		return errors.New("-r with -Map: not supported: the map is of a program")
	case o.arMode || o.asmMode || o.preprocFile:
		return errors.New("-r: not with -ar, -asm or -preprocess")
	}
	return nil
}

// isDevNull reports whether an output is the null device, by any name.
func isDevNull(path string) bool {
	if path == os.DevNull {
		return true
	}
	null, err := os.Stat(os.DevNull)
	if err != nil || path == "" {
		return false
	}
	out, err := os.Stat(path)
	return err == nil && os.SameFile(null, out)
}

// preprocessorOptions turns the items of -Wp, into arguments. Unlike the
// driver's, the -MD and -MMD of the preprocessor take the file as their value,
// and -o does not name the target of the rule.
func (o *options) preprocessorOptions(items []string) ([]string, error) {
	var args []string
	value := false // the item is the value of the one before it
	for i := 0; i < len(items); i++ {
		item := items[i]
		switch {
		case value:
			value = false
		case (item == "-MD" || item == "-MMD") && i+1 < len(items):
			i++
			o.deps.targetFromSource = true
			args = append(args, item, "-MF", items[i])
			continue
		case slices.ContainsFunc(preprocessorPrefixes, func(p string) bool { return strings.HasPrefix(item, p) }):
			value = slices.Contains([]string{"-D", "-U", "-I", "-MF", "-MT", "-MQ", "-include", "-isystem", "-idirafter", "-iquote"}, item)
		default:
			return nil, fmt.Errorf("unrecognized preprocessor option '%s'", item)
		}
		args = append(args, item)
	}
	return args, nil
}

// preprocessorPrefixes start the options that -Wp, can pass on.
var preprocessorPrefixes = []string{"-D", "-U", "-I", "-M", "-P", "-C", "-include", "-isystem", "-idirafter", "-iquote", "-undef", "-trigraphs"}

// isWarningOption reports whether an option, without its dash, is about
// warnings. -Wl, -Wa, and -Wp, only look like it.
func isWarningOption(name string) bool {
	switch name {
	case "w", "pedantic", "all-warnings", "extra-warnings", "W":
		return true
	}
	return strings.HasPrefix(name, "W") && !strings.HasPrefix(name, "Wl,") && !strings.HasPrefix(name, "Wa,")
}

func (o *options) warning(name string) error {
	switch name {
	case "pedantic":
		name = "Wpedantic"
	case "all-warnings":
		name = "Wall"
	case "extra-warnings", "W":
		name = "Wextra"
	}
	return warnOpts.parse(name)
}

// inputExt is the extension that says what an input is, or -x does. As gcc
// gives the linker every file whose name says nothing, an object and an archive
// are known by their contents then, such as the .lo of musl's Makefile.
func (o *options) inputExt(input string) string {
	if ext := o.asExt[input]; ext != "" {
		return ext
	}
	switch ext := filepath.Ext(input); {
	case slices.Contains([]string{".c", ".h", ".i", ".s", ".S", ".o", ".a"}, ext):
		return ext
	case !isRegular(input): // reading it would take its text
		return ext
	case isArchiveFile(input):
		return ".a"
	case elfFileType(input) == elf.ET_REL:
		return ".o"
	default:
		return ext
	}
}

// xLanguages are the languages of -x, each with the extension that stands for it.
var xLanguages = map[string]string{"c": ".c", "assembler": ".s", "assembler-with-cpp": ".S"}

// readSource reads a source, "-" for standard input, and returns the name that
// diagnostics give it.
func readSource(input string) (name string, src []byte, err error) {
	if input == "-" {
		src, err = io.ReadAll(os.Stdin)
		return stdinName, src, err
	}
	src, err = os.ReadFile(input)
	return input, src, err
}

const stdinName = "<stdin>"
