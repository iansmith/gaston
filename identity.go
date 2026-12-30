package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"gaston/internal/muslsrc"
)

// identity.go: what gaston says it is. It is not GCC: it takes GCC's options
// and predefines __GNUC__ for the headers that ask.

// version is gaston's own, from the revision it was built from.
func version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "devel"
	}
	if info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" {
			return "devel-" + s.Value[:min(len(s.Value), 12)]
		}
	}
	return "devel"
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// gnuVersion is __GNUC__.__GNUC_MINOR__.__GNUC_PATCHLEVEL__.
func gnuVersion() string {
	pp := newPreprocessorStdInc(nil, nil, true)
	var parts []string
	for _, name := range []string{"__GNUC__", "__GNUC_MINOR__", "__GNUC_PATCHLEVEL__"} {
		parts = append(parts, pp.defines[name].body[0].text)
	}
	return strings.Join(parts, ".")
}

// machine is the name of the target (target.go).
func machine(musl bool) string {
	return targetSystem.machine(musl)
}

// banner is what --version prints. Its last line is also how Meson, which knows
// a compiler only by such text, comes to pass GCC's options: it looks for the
// name of GCC's publisher. The configure of zlib makes shared libraries with $CC
// only if "$CC -v" has "gcc" in lower case, and else with the host's cc.
func banner(musl bool) string {
	return fmt.Sprintf("gaston version %s (%s)\nTarget: %s\n"+
		"It takes the options of GCC (gcc), the Free Software Foundation's compiler, and is not GCC.\n",
		version(), targetSystem.describe(), machine(musl))
}

// verboseBanner is what -v prints before the commands. The configure of the
// Boehm collector reads the line about threads, as GCC writes it, and leaves
// them out of the library where there is none.
func verboseBanner(musl bool) string {
	model := "single" // the C library of this repository has no threads
	if musl || targetSystem.format == formatMachO {
		model = "posix" // musl has them, and so has the library of macOS
	}
	return banner(musl) + "Thread model: " + model + "\n"
}

// macLinkerBanner is what the linker for macOS says of itself (-Wl,-v). Its
// first line is in the form of Apple's linker, and has the version of that
// one whose options gaston's takes: Meson, which asks, knows a linker for
// macOS only by such a line, and reads the number after the dash.
func macLinkerBanner() string {
	return fmt.Sprintf("@(#)PROGRAM:gaston  PROJECT:ld-%s\n"+
		"gaston built-in linker, version %s; takes options of Apple's ld (of the version above) and is not Apple's ld\n",
		macLinkerLevel, version())
}

// macLinkerLevel is the version of Apple's linker that gaston's is to be
// taken for: that of Xcode 16.
const macLinkerLevel = "1115.7.3"

// macSDKDir is the SDK that the command links with.
func (o *options) macSDKDir() string {
	if o.target.isysroot != "" {
		return o.target.isysroot
	}
	if macHeaders.dir != "" {
		return macHeaders.dir
	}
	sdk, _ := findMacSDK("")
	return sdk.dir
}

// macRuntime is the archive of clang's routines that a link of the command
// looks in, "" if there is none.
func (o *options) macRuntime() string {
	if targetSystem.format != formatMachO {
		return ""
	}
	return macRuntimeArchive(o.macSDKDir())
}

// answer prints what an option that only asks a question wants.
func (o *options) answer() {
	switch o.query {
	case "dumpversion", "dumpfullversion":
		fmt.Println(gnuVersion())
	case "dumpmachine":
		fmt.Println(machine(o.musl))
	case "print-libgcc-file-name":
		// For macOS the archive of clang's routines, which a program of
		// clang's object files is linked with; "" where there is none.
		fmt.Println(o.macRuntime())
	case "print-search-dirs":
		// libtool reads the line of the libraries, to know where the
		// linker looks without being told.
		if targetSystem.format == formatMachO {
			fmt.Printf("programs: =\nlibraries: =%s\n", strings.Join(macSystemLibDirs(o.macSDKDir()), ":"))
		}
	case "print-multi-os-directory", "print-multi-directory":
		fmt.Println(".") // there is one set of libraries
	case "print-multiarch":
		fmt.Println(machine(o.musl))
	default:
		// As GCC does, the bare name when there is no file to point at.
		what, name, _ := strings.Cut(o.query, "=")
		if what == "print-prog-name" && targetSystem.format == formatMachO {
			if tool := macTool(o.macSDKDir(), name); tool != "" {
				name = tool
			}
		}
		if what == "print-file-name" {
			dirs := o.libPaths
			if targetSystem.format == formatMachO {
				if rt := o.macRuntime(); rt != "" {
					dirs = append(dirs, filepath.Dir(rt))
				}
				dirs = append(dirs, macSystemLibDirs(o.macSDKDir())...)
			} else if dir, _ := findSysroot(o.sysroot); o.musl && dir != "" {
				dirs = append(dirs, filepath.Join(dir, muslsrc.SysrootLib))
			} else if r := findRuntime(o.sysroot); !o.musl && r.archive != "" {
				dirs = append(dirs, filepath.Dir(r.archive))
			}
			for _, dir := range dirs {
				if path := filepath.Join(dir, name); fileExists(path) {
					name = path
					break
				}
			}
		}
		fmt.Println(name)
	}
}
