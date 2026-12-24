package main

import (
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
	sysroot       string          // --sysroot
	language      string          // of -x, for the inputs that follow
	asC           map[string]bool // the inputs that -x c says are C
	syntaxOnly    bool            // -fsyntax-only
	compileOnly   bool            // -c
	preprocStdout bool            // -E
	preprocFile   bool            // -preprocess
	asmMode       bool            // -asm
	linkMode      bool            // -link
	arMode        bool            // -ar
	musl          bool            // -musl
	version       bool            // --version
	dumpMacros    bool            // -dM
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
	linkerArgs    []string // -Wl, -Xlinker, -z and -e
	linkerVersion bool     // -Wl,--version
	mapFile       string   // -Wl,-Map
	query         string   // -dumpversion and the like
	undef         bool     // -undef
	noLineMarkers bool     // -P
	keepComments  bool     // -C
	macroComments bool     // -CC
	deps          depOptions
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
	{"-Xlinker", func(o *options, v string) error { o.linkerArgs = append(o.linkerArgs, v); return nil }},
	{"-Xassembler", func(o *options, v string) error { return assemblerOptions([]string{v}) }},
	{"-z", func(o *options, v string) error { o.linkerArgs = append(o.linkerArgs, "-z", v); return nil }},
	{"-e", func(o *options, v string) error { o.linkerArgs = append(o.linkerArgs, "-e", v); return nil }},
	{"-x", func(o *options, v string) error {
		if v != "c" && v != "none" {
			return fmt.Errorf("language %s not supported", v)
		}
		o.language = v
		return nil
	}},
	{"-o", func(o *options, v string) error { o.output = v; return nil }},
	{"-I", func(o *options, v string) error { return o.includePaths.Set(v) }},
	{"-D", func(o *options, v string) error { return o.defines.Set(v) }},
	{"-U", func(o *options, v string) error { return undefFlags{&o.defines}.Set(v) }},
	{"-L", func(o *options, v string) error { return o.libPaths.Set(v) }},
	{"-l", func(o *options, v string) error { return o.libs.Set(v) }},
}

// parseArgs reads the arguments of the command.
func parseArgs(args []string) (*options, error) {
	o := &options{}
	// gaston's own modes and settings.
	flags := map[string]*bool{
		"c": &o.compileOnly, "E": &o.preprocStdout, "preprocess": &o.preprocFile,
		"asm": &o.asmMode, "link": &o.linkMode, "ar": &o.arMode, "musl": &o.musl,
		"nostdinc": &noStdInc, "fpermissive": &permissive, "pedantic-errors": &pedanticErrors,
		"fgnu89-inline": &gnu89Inline, "mlong-double-64": &useLongDouble64,
		"dM": &o.dumpMacros, "version": &o.version, "help": &o.help, "fsyntax-only": &o.syntaxOnly,
		"M": &o.deps.only, "MM": &o.deps.onlyUser, "MD": &o.deps.side, "MMD": &o.deps.sideUser,
		"MP":        &o.deps.phony,
		"trigraphs": &trigraphsOption,
		"undef":     &o.undef, "P": &o.noLineMarkers, "C": &o.keepComments, "CC": &o.macroComments,
	}
	floatingOptions, ofast, strictAlign = nil, false, false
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
			if o.language == "c" {
				if o.asC == nil {
					o.asC = map[string]bool{}
				}
				o.asC[arg] = true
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
			o.linkerArgs = append(o.linkerArgs, strings.Split(list, ",")...)
			continue
		}
		if list, ok := strings.CutPrefix(arg, "-Wa,"); ok {
			if err := assemblerOptions(strings.Split(list, ",")); err != nil {
				return nil, err
			}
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
	if !o.musl && !noStdInc {
		// The default runtime has no threads, and so no <threads.h>: C11 lets
		// an implementation without them say so. musl has them, with -musl or
		// named by -nostdinc and -I. Ahead of -D and -U, which can change it.
		o.defines = append(defineFlags{"__STDC_NO_THREADS__=1"}, o.defines...)
	}
	warnWideFormats = !o.musl && !noStdInc && !o.freestanding
	if o.deps.only || o.deps.onlyUser {
		warnOpts.inhibit = true // as with GCC, -M implies -w
	}
	// Only the preprocessor takes standard input without being told what it is.
	if !o.preprocStdout && slices.Contains(o.inputs, "-") && !o.asC["-"] {
		return nil, errors.New("-E or -x required when input is from standard input")
	}
	if err := o.linkerOptions(o.linkerArgs); err != nil {
		return nil, err
	}
	if o.macroComments {
		o.keepComments = true
		o.note("-CC: comments in macro definitions are not kept")
	}
	return o, o.deps.check()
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

// inputExt is the extension that says what an input is: ".c" after -x c.
func (o *options) inputExt(input string) string {
	if o.asC[input] {
		return ".c"
	}
	return filepath.Ext(input)
}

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
