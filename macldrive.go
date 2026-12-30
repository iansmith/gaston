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
	"strconv"
	"strings"
)

// macDriverOption takes the options of the compiler that are for the linker
// of a Mac, as clang has them. take returns the argument after arg.
func (o *options) macDriverOption(arg string, take func() (string, error)) (bool, error) {
	switch arg {
	case "-framework", "-weak_framework", "-undefined", "-rpath", "-force_load", "-install_name",
		"-current_version", "-compatibility_version":
		value, err := take()
		if err != nil {
			return true, err
		}
		o.passToLinker(arg, value)
	case "-dead_strip", "-dynamiclib", "-bundle", "-all_load", "-ObjC", "-dynamic":
		o.passToLinker(arg)
	default:
		if !strings.HasPrefix(arg, "-weak-l") {
			return false, nil
		}
		o.passToLinker(arg)
	}
	o.target.sdkArg = arg
	return true, nil
}

// macHarmlessLink are the options of the linker of a Mac that change nothing
// here: what they ask for is how the linker works anyway, or is about
// something that it does not do.
var macHarmlessLink = map[string]bool{
	"-dead_strip":         true, // unused code may stay, as with --gc-sections
	"-dead_strip_dylibs":  true,
	"-search_paths_first": true, "-dynamic": true, "-demangle": true, "-pie": true, "-export_dynamic": true,
	"-no_deduplicate": true, "-w": true, "-adhoc_codesign": true, "-no_warn_duplicate_libraries": true,
	"-S": true, "-no_compact_unwind": true, "-headerpad_max_install_names": true, "-no_fixup_chains": false,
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
			switch value {
			case "error":
				opts.dynamicLookup = false
			case "dynamic_lookup":
				opts.dynamicLookup = true
			default:
				err = fmt.Errorf("linker option '-undefined %s': not supported: a symbol that nothing defines is an error, "+
					"or with dynamic_lookup is looked for when the program runs", value)
			}
		case arg == "-s":
			opts.strip = true
		case arg == "-x":
			opts.discardAll = true
		case arg == "-no_adhoc_codesign":
			opts.noSignature = true
		case arg == "-rpath":
			if value, err = take(); err == nil {
				opts.rpaths = append(opts.rpaths, value)
			}
		case arg == "-headerpad":
			opts.headerPad, err = number()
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
		case arg == "-dynamiclib" || arg == "-dylib" || arg == "-bundle" || arg == "-install_name" ||
			arg == "-current_version" || arg == "-compatibility_version":
			err = fmt.Errorf("linker option '%s': libraries and plug-ins for macOS are not written yet (GAST-156): the linker makes programs", arg)
		case arg == "-r":
			err = fmt.Errorf("linker option '-r': an object file is not made from others for macOS")
		case macHarmlessLink[arg]:
		default:
			err = fmt.Errorf("linker option '%s': not one that gaston's linker for macOS knows", arg)
		}
		if err != nil {
			return opts, err
		}
	}
	return opts, nil
}

// linkMacOS links the program of the command for macOS and writes it.
// compiled are the object files that the command made itself, by the name of
// the input that each is of.
func (o *options) linkMacOS(outFile string, compiled map[string][]byte) error {
	opts, err := o.macLinkPlan()
	if err != nil {
		return err
	}
	if o.relocatable || o.link.shared {
		return fmt.Errorf("--target=%s: the linker makes programs; libraries, plug-ins and object files made of others "+
			"are not written yet (GAST-156)", macosTargetName)
	}
	// -nostdinc keeps the headers of the SDK away, and not its libraries.
	// What -isysroot names is where the libraries are, whether or not it has
	// headers too.
	switch dir := o.target.isysroot; {
	case opts.sysroot != "":
	case dir != "" && isDir(dir):
		opts.sysroot, opts.sdk = dir, sdkVersion(dir)
	case dir != "":
		return fmt.Errorf("-isysroot %s: there is no such directory", dir)
	default:
		sdk, err := findMacSDK("")
		if err != nil {
			return err
		}
		opts.sysroot, opts.sdk = sdk.dir, sdk.version
	}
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
