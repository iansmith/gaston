// macldrive.go — what a command says to the linker for macOS (GAST-154).
//
// The linker of a Mac has other options than GNU's, and a command for macOS
// gives those: -framework Cocoa, -Wl,-dead_strip, -Wl,-rpath,@loader_path.
// They are read here, in the order of the command with its inputs, since the
// order of libraries is the order in which symbols are looked for. An option
// that the linker does not know is an error, as it is for Linux: one that is
// passed over in silence is a program that is not what was asked for.
package main

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
)

// macDriverOption takes the options of the compiler that are for the linker
// of a Mac, as clang has them. take returns the argument after arg.
func (o *options) macDriverOption(arg string, take func() (string, error)) (bool, error) {
	switch arg {
	case "-framework", "-weak_framework", "-undefined", "-rpath", "-force_load", "-install_name",
		"-current_version", "-compatibility_version", "-bundle_loader", "-exported_symbols_list",
		"-unexported_symbols_list":
		value, err := take()
		if err != nil {
			return true, err
		}
		o.passToLinker(arg, value)
	case "-dead_strip", "-dynamiclib", "-bundle", "-all_load", "-dynamic", "-flat_namespace",
		"-force_flat_namespace", "-twolevel_namespace", "-single_module", "-headerpad_max_install_names":
		o.passToLinker(arg)
	case "-Qunused-arguments":
		// clang's: no warning for an option that this command has no use
		// for, like -L where nothing is linked. gaston has none of those.
	case "-no-cpp-precomp":
		// Of the gcc that Apple had: no precompiled headers. clang takes
		// it and does nothing, and Perl's rules for darwin ask the
		// compiler whether it does.
	case "-ObjC", "-ObjC++":
		return true, fmt.Errorf("%s: %s", arg, noObjectiveC)
	default:
		if strings.HasPrefix(arg, "-fobjc-") || strings.HasPrefix(arg, "-fno-objc-") {
			return true, fmt.Errorf("%s: %s", arg, noObjectiveC)
		}
		if !strings.HasPrefix(arg, "-weak-l") {
			return false, nil
		}
		o.passToLinker(arg)
	}
	o.target.sdkArg = arg
	return true, nil
}

// noObjectiveC is why an option about Objective-C is refused: a build that
// passes one has files in that language, or libraries of them.
const noObjectiveC = "gaston compiles C and has no Objective-C"

// macGNULink are options of the linkers for Linux (GNU ld, and those that
// take its options) that the commands of a build for Linux have, each with
// what the linker of a Mac has in its place, if anything. An option that
// begins with two dashes is one of them whether or not it is here: Apple's
// linker has none.
var macGNULink = map[string]string{
	"soname": "-install_name names a library", "h": "-install_name names a library",
	"version-script":        "-exported_symbols_list says what a library exports",
	"dynamic-linker":        "a program for macOS is loaded by /usr/lib/dyld and by nothing else",
	"z":                     "",
	"version":               "-v says what the linker is",
	"as-needed":             "-dead_strip_dylibs leaves out a library that nothing is used of",
	"no-as-needed":          "",
	"gc-sections":           "-dead_strip leaves out what nothing refers to",
	"start-group":           "the linker of a Mac looks through the archives until nothing more is found in them",
	"end-group":             "the linker of a Mac looks through the archives until nothing more is found in them",
	"whole-archive":         "-force_load <archive> and -all_load take every member",
	"no-whole-archive":      "-force_load <archive> and -all_load take every member",
	"Bstatic":               "",
	"Bdynamic":              "",
	"Bsymbolic":             "a library for macOS binds its own symbols to itself as it is",
	"export-dynamic":        "-export_dynamic",
	"E":                     "-export_dynamic",
	"build-id":              "",
	"hash-style":            "",
	"no-undefined":          "-undefined error, which is what the linker does anyway",
	"allow-shlib-undefined": "-undefined dynamic_lookup",
	"enable-new-dtags":      "",
	"rpath-link":            "",
	"exclude-libs":          "",
	"retain-symbols-file":   "-exported_symbols_list says what a library exports",
	"O1":                    "", "O2": "",
}

// macGNUOption says of an option that the linker for macOS does not know
// whether it is one of the linkers for Linux, and the error for it if so. It
// has the words by which Apple's linker refuses the option: Meson knows from
// them, in what "-Wl,--version" answers, that the linker is Apple's kind, and
// asks again with -v. And it does not have the name of the other kind, which
// Meson looks for too.
func macGNUOption(arg string) error {
	name, _, _ := strings.Cut(strings.TrimLeft(arg, "-"), "=")
	hint, known := macGNULink[name]
	if !known && !strings.HasPrefix(arg, "--") {
		return nil
	}
	if hint != "" {
		hint = "; " + hint
	}
	return fmt.Errorf("linker option '%s': it is one of the linkers for Linux, and the linker for macOS takes the "+
		"options of Apple's (ld: unknown option: %s)%s", arg, arg, hint)
}

// macHarmlessLink are the options of the linker of a Mac that change nothing
// here: what they ask for is how the linker works anyway, or is about
// something that it does not do.
var macHarmlessLink = map[string]bool{
	"-dead_strip":         true, // unused code may stay, as with --gc-sections
	"-dead_strip_dylibs":  true,
	"-search_paths_first": true, "-dynamic": true, "-demangle": true, "-pie": true, "-export_dynamic": true,
	"-no_deduplicate": true, "-w": true, "-adhoc_codesign": true, "-no_warn_duplicate_libraries": true,
	"-no_fixup_chains": false,
	// A symbol is bound to the library that the linker found it in, which
	// is what -twolevel_namespace asks for; and a library is one piece,
	// which is what -single_module does.
	"-twolevel_namespace": true, "-single_module": true,
	"-fixup_chains": true, "-no_data_const": false, "-data_const": true, "-lto_library": false,
}

// macLinkPlan is the link that the command asks for: its inputs and the
// options of the linker, in their order.
func (o *options) macLinkPlan() (macLinkOptions, error) {
	opts := macLinkOptions{
		libDirs: []string(o.libPaths), frameworkDirs: o.target.frameworks,
		noSystem: o.noStdLib || o.noDefaultLibs, strip: o.strip, discardAll: o.discardAll,
		minOS: macosMin, sdk: macHeaders.version, sysroot: macHeaders.dir,
	}
	if o.link.shared {
		opts.kind = macDylibFile // -shared is -dynamiclib, as with clang
	}
	// libraryOnly is the first option that says something of a library,
	// for the error where the command makes none.
	// flat is the option that asked for a flat namespace, and flatOnly
	// what the command says that the linker of a Mac takes with it only.
	flat, flatOnly := "", ""
	libraryOnly := ""
	ofLibrary := func(arg string) {
		if libraryOnly == "" {
			libraryOnly = arg
		}
	}
	items := o.link.items
	for i := 0; i < len(items); i++ {
		it := items[i]
		if it.input != "" {
			opts.inputs = append(opts.inputs, macInput{file: it.input})
			continue
		}
		if it.lib != "" {
			opts.inputs = append(opts.inputs, macInput{lib: it.lib})
			continue
		}
		arg := it.arg
		take := func() (string, error) {
			if i+1 == len(items) || items[i+1].input != "" || items[i+1].lib != "" {
				return "", fmt.Errorf("linker option '%s' needs a value", arg)
			}
			i++
			return items[i].arg, nil
		}
		number := func() (uint64, error) {
			v, err := take()
			if err != nil {
				return 0, err
			}
			n, err := strconv.ParseUint(strings.TrimPrefix(strings.TrimPrefix(v, "0x"), "0X"), 16, 64)
			if err != nil {
				return 0, fmt.Errorf("linker option '%s %s': a number in hexadecimal is expected", arg, v)
			}
			return n, nil
		}
		libraryVersion := func() (uint32, error) {
			v, err := take()
			if err != nil {
				return 0, err
			}
			packed, err := macLibraryVersion(v)
			if err != nil {
				return 0, fmt.Errorf("linker option '%s %s': %w", arg, v, err)
			}
			ofLibrary(arg)
			return packed, nil
		}
		symbols := func(to *[]string, file bool) error {
			v, err := take()
			if err != nil {
				return err
			}
			list := []string{v}
			if file {
				if list, err = macSymbolList(arg+" "+v, v); err != nil {
					return err
				}
			}
			*to = append(*to, list...)
			return nil
		}
		version := func() (osVersion, error) {
			v, err := take()
			if err != nil {
				return osVersion{}, err
			}
			parsed, err := parseOSVersion(v)
			if err != nil {
				return osVersion{}, fmt.Errorf("linker option '%s %s': %w", arg, v, err)
			}
			return parsed, nil
		}
		var err error
		var value string
		switch {
		case arg == "-framework" || arg == "-weak_framework" || arg == "-needed_framework":
			if value, err = take(); err == nil {
				opts.inputs = append(opts.inputs, macInput{framework: value, weak: arg == "-weak_framework"})
			}
		case arg == "-weak_library" || arg == "-needed_library":
			if value, err = take(); err == nil {
				opts.inputs = append(opts.inputs, macInput{file: value, weak: arg == "-weak_library"})
			}
		case arg == "-force_load":
			if value, err = take(); err == nil {
				opts.inputs = append(opts.inputs, macInput{file: value, all: true})
			}
		case arg == "-all_load":
			opts.allLoad = true
		case arg == "-v":
			o.linkerVersion = true
		case strings.HasPrefix(arg, "-weak-l") && len(arg) > len("-weak-l"):
			opts.inputs = append(opts.inputs, macInput{lib: arg[len("-weak-l"):], weak: true})
		case strings.HasPrefix(arg, "-needed-l") && len(arg) > len("-needed-l"):
			opts.inputs = append(opts.inputs, macInput{lib: arg[len("-needed-l"):]})
		case strings.HasPrefix(arg, "-l") && len(arg) > 2:
			opts.inputs = append(opts.inputs, macInput{lib: arg[2:]})
		case strings.HasPrefix(arg, "-L") && len(arg) > 2:
			opts.libDirs = append(opts.libDirs, arg[2:])
		case strings.HasPrefix(arg, "-F") && len(arg) > 2:
			opts.frameworkDirs = append(opts.frameworkDirs, arg[2:])
		case arg == "-syslibroot":
			opts.sysroot, err = take()
		case arg == "-e":
			opts.entry, err = take()
		case arg == "-u":
			if value, err = take(); err == nil {
				opts.roots = append(opts.roots, value)
			}
		case arg == "-undefined":
			if value, err = take(); err != nil {
				break
			}
			flatOnly = ""
			switch value {
			case "error":
				opts.dynamicLookup = false
			case "dynamic_lookup":
				opts.dynamicLookup = true
			case "suppress", "warning":
				// What a libtool that does not know the versions of
				// macOS after 10 passes, with -flat_namespace.
				opts.dynamicLookup, flatOnly = true, "-undefined "+value
			default:
				err = fmt.Errorf("linker option '-undefined %s': the value is error, dynamic_lookup, or with "+
					"-flat_namespace suppress or warning", value)
			}
		case arg == "-s":
			opts.strip = true
		case arg == "-S":
			opts.stripDebug = true
		case arg == "-x":
			opts.discardAll = true
		case arg == "-no_adhoc_codesign":
			opts.noSignature = true
		case arg == "-no_compact_unwind":
			opts.noUnwind = true
		case arg == "-rpath":
			if value, err = take(); err == nil {
				opts.rpaths = append(opts.rpaths, value)
			}
		case arg == "-headerpad":
			opts.headerPad, err = number()
		case arg == "-headerpad_max_install_names":
			opts.headerPadNames = true
		case arg == "-stack_size":
			opts.stackSize, err = number()
		case arg == "-arch":
			if value, err = take(); err == nil && value != "arm64" {
				err = fmt.Errorf("linker option '-arch %s': gaston links for arm64 only", value)
			}
		case arg == "-macos_version_min" || arg == "-macosx_version_min":
			if opts.minOS, err = version(); err == nil {
				err = supportedMacOS(opts.minOS)
			}
		case arg == "-platform_version":
			if value, err = take(); err != nil {
				break
			}
			if value != "macos" && value != "1" {
				err = fmt.Errorf("linker option '-platform_version %s': gaston links for macOS only", value)
				break
			}
			if opts.minOS, err = version(); err != nil {
				break
			}
			if err = supportedMacOS(opts.minOS); err == nil {
				opts.sdk, err = version()
			}
		case arg == "-no_pie":
			err = fmt.Errorf("linker option '-no_pie': a program for arm64 macOS is always position independent")
		case arg == "-dynamiclib" || arg == "-dylib":
			if opts.kind == macBundleFile {
				err = fmt.Errorf("linker option '%s': the command asks for a plug-in too (-bundle), and a file is one of the two", arg)
			}
			opts.kind = macDylibFile
		case arg == "-bundle":
			if opts.kind == macDylibFile {
				err = fmt.Errorf("linker option '-bundle': the command asks for a library too (-dynamiclib), and a file is one of the two")
			}
			opts.kind = macBundleFile
		case arg == "-install_name" || arg == "-dylib_install_name":
			opts.installName, err = take()
			ofLibrary(arg)
		case arg == "-current_version" || arg == "-dylib_current_version":
			opts.currentVersion, err = libraryVersion()
		case arg == "-compatibility_version" || arg == "-dylib_compatibility_version":
			opts.compatVersion, err = libraryVersion()
		case arg == "-bundle_loader":
			opts.bundleLoader, err = take()
		case arg == "-exported_symbols_list":
			opts.exportListed = true
			err = symbols(&opts.exportOnly, true)
		case arg == "-exported_symbol":
			opts.exportListed = true
			err = symbols(&opts.exportOnly, false)
		case arg == "-unexported_symbols_list":
			err = symbols(&opts.exportNot, true)
		case arg == "-unexported_symbol":
			err = symbols(&opts.exportNot, false)
		case arg == "-flat_namespace", arg == "-force_flat_namespace":
			// The second is the first for all that the program loads
			// too, which Perl's rules for darwin link miniperl with.
			flat = arg
		case arg == "-ObjC":
			err = fmt.Errorf("linker option '-ObjC': %s", noObjectiveC)
		case arg == "-r":
			err = fmt.Errorf("linker option '-r': an object file is not made from others for macOS")
		case macHarmlessLink[arg]:
		default:
			if err = macGNUOption(arg); err == nil {
				err = fmt.Errorf("linker option '%s': not one that gaston's linker for macOS knows", arg)
			}
		}
		if err != nil {
			return opts, err
		}
	}
	switch {
	case flat != "":
		o.note("%s: a symbol stays bound to the library that the linker found it in, as without the option, "+
			"and not to whichever library has the name when the program runs", flat)
	case flatOnly != "":
		return opts, fmt.Errorf("linker option '%s': only with -flat_namespace; -undefined dynamic_lookup leaves a symbol "+
			"that nothing defines to be looked for when the program runs", flatOnly)
	}
	if libraryOnly != "" && opts.kind != macDylibFile {
		return opts, fmt.Errorf("linker option '%s': it says something of a library, and the command makes a %s (-dynamiclib makes a library)",
			libraryOnly, opts.kind)
	}
	return opts.settled()
}

// noInputs reports whether the command names no file. For macOS the files of
// a link may all come by options of the linker: libtool makes a library of
// nothing but the archives of other directories, each after -force_load.
func (o *options) noInputs() bool {
	return len(o.inputs) == 0 && !slices.ContainsFunc(o.macPlan.inputs, func(in macInput) bool { return in.file != "" })
}

// macLinkSDK is the SDK that a link of the command looks for the libraries
// of the system in: what -syslibroot names; else that of the headers; else
// what -isysroot names, since -nostdinc keeps the headers of an SDK away and
// not its libraries; else the one that is found.
func (o *options) macLinkSDK() (dir string, version osVersion, err error) {
	switch dir := o.target.isysroot; {
	case o.macPlan.sysroot != "":
		return o.macPlan.sysroot, o.macPlan.sdk, nil
	case macHeaders.dir != "":
		return macHeaders.dir, macHeaders.version, nil
	case dir != "" && isDir(dir):
		return dir, sdkVersion(dir), nil
	case dir != "":
		return "", osVersion{}, fmt.Errorf("-isysroot %s: there is no such directory", dir)
	}
	sdk, err := findMacSDK("")
	return sdk.dir, sdk.version, err
}

// macLibraryVersion reads a version of a library, as -current_version takes
// it: up to three numbers, of which Mach-O has 16 bits for the first and 8
// for each of the others.
func macLibraryVersion(text string) (uint32, error) {
	parts := strings.Split(text, ".")
	if len(parts) > 3 {
		return 0, fmt.Errorf("a version has up to three numbers")
	}
	var v uint32
	for i, limit := range []uint64{0xffff, 0xff, 0xff} {
		var n uint64
		if i < len(parts) {
			var err error
			if n, err = strconv.ParseUint(parts[i], 10, 32); err != nil {
				return 0, fmt.Errorf("'%s' is not a number", parts[i])
			}
		}
		if n > limit {
			return 0, fmt.Errorf("%d is more than %d, the most that this part of a version can be", n, limit)
		}
		v = v<<8 | uint32(n)
	}
	return v, nil
}

// linkMacOS links the program of the command for macOS and writes it.
// compiled are the object files that the command made itself, by the name of
// the input that each is of.
func (o *options) linkMacOS(outFile string, compiled map[string][]byte) error {
	opts := o.macPlan // as parseArgs read it
	if o.relocatable {
		return fmt.Errorf("--target=%s: -r: an object file is not made from others for macOS", macosTargetName)
	}
	opts.warn = func(format string, args ...any) {
		fmt.Fprintf(os.Stderr, "gaston: warning: linker: %s\n", fmt.Sprintf(format, args...))
	}
	var err error
	if opts.sysroot, opts.sdk, err = o.macLinkSDK(); err != nil {
		return err
	}
	opts.runtime = !opts.noSystem // as with cc
	for i := range opts.inputs {
		if data, ok := compiled[opts.inputs[i].file]; ok && opts.inputs[i].file != "" {
			opts.inputs[i].data = data
		}
	}
	opts.output = outFile
	data, err := macLinkProgram(opts)
	if err != nil {
		return err
	}
	// A new file and not new contents of the old one: macOS remembers the
	// signature of a file that it ran, and kills what is in that file and
	// has another.
	if info, err := os.Lstat(outFile); err == nil && info.Mode().IsRegular() {
		os.Remove(outFile)
	}
	if err := os.WriteFile(outFile, data, 0o777); err != nil {
		return fmt.Errorf("linker: %w", err)
	}
	return nil
}
