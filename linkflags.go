package main

import (
	"fmt"
	"slices"
	"strings"
)

// linkflags.go: what -Wl, -Xlinker and -z pass to the linker, and -Wa, to the
// assembler that gaston does not have.

// harmlessLink are linker options with nothing to do in a static executable
// that has no symbol table, or in any output, keyed by the option without its dashes.
var harmlessLink = map[string]string{
	"static": "everything is static", "Bstatic": "everything is static",
	"Bdynamic": "only archives are searched", "dn": "everything is static",
	"as-needed": "there are no shared libraries", "no-as-needed": "there are no shared libraries",
	"start-group": "archives are searched until nothing more is found",
	"end-group":   "archives are searched until nothing more is found",
	"(":           "as --start-group", ")": "as --end-group",
	"build-id":    "the note identifies the file and does not change the program",
	"gc-sections": "unused code stays, which only costs space", "no-gc-sections": "as it is",
	"no-whole-archive": "as it is", "no-undefined": "an undefined symbol is an error already",
	"strip-all": "there are no symbols", "strip-debug": "there is no debug information",
	"discard-all": "there are no symbols", "x": "there are no symbols", "s": "there are no symbols",
	"S": "there is no debug information", "export-dynamic": "there is no dynamic symbol table",
	"E": "there is no dynamic symbol table", "O0": "no effect on behaviour", "O1": "no effect on behaviour",
	"O2": "no effect on behaviour", "eh-frame-hdr": "there is no unwind information",
	"no-eh-frame-hdr": "as it is", "sort-common": "layout only", "warn-common": "diagnostics only",
}

// harmlessValued are those that take a value.
var harmlessValued = map[string]string{
	"hash-style": "for dynamic symbol tables",
	"rpath":      "for shared libraries", "rpath-link": "for shared libraries",
	"soname": "for shared libraries", "sort-section": "layout only",
}

// harmlessZ are -z keywords.
var harmlessZ = []string{
	// Relocations of dynamic linking: there are none to protect or to defer.
	"relro", "norelro", "now", "lazy", "text", "notext", "nocopyreloc", "combreloc", "nocombreloc",
	// The stack is not executable.
	"noexecstack",
	// An undefined symbol is an error already.
	"defs",
	// Layout of segments.
	"separate-code", "noseparate-code",
	// Of shared libraries, and of executables that use them (dynopt.go).
	"undefs", "origin", "nodelete", "nodlopen", "initfirst", "global", "nodefaultlib",
}

// linkerOptions checks the arguments meant for the linker.
func (o *options) linkerOptions(args []string) error {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		name := strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-")
		name, value, joined := strings.Cut(name, "=")
		// take returns the value of an option that has one.
		take := func() (string, error) {
			if !joined {
				if i+1 == len(args) {
					return "", fmt.Errorf("linker option '%s' needs a value", arg)
				}
				i++
				value = args[i]
			}
			return value, nil
		}
		if handled, err := o.dynamicOption(arg, name, take); err != nil {
			return err
		} else if handled {
			continue
		}
		switch {
		case name == "version" || name == "v" || name == "V":
			o.linkerVersion = true
		case name == "r" || name == "relocatable" || name == "i":
			o.relocatable = true
		case o.relocatable && (name == "gc-sections" || name == "strip-all" || name == "s" || name == "strip-debug" ||
			name == "S" || name == "discard-all" || name == "x"):
			// Each takes from the object what a later link may need, and
			// GNU ld wants roots for the first, which nothing gives here.
			return fmt.Errorf("-r with '%s': not supported: the object keeps all its sections and symbols", arg)
		case name == "EL":
			// Little-endian, as it is.
		case name == "m" || strings.HasPrefix(name, "m") && !joined && strings.HasPrefix(name[1:], "aarch64"):
			emulation := name[1:]
			if name == "m" {
				v, err := take()
				if err != nil {
					return err
				}
				emulation = v
			}
			if emulation != "aarch64linux" && emulation != "aarch64elf" {
				return fmt.Errorf("-m %s: the linker is for aarch64linux", emulation)
			}
		case name == "verbose":
			// GNU ld says who it is, prints its script and names each file
			// as it opens it, and links. Here: who it is and the archive
			// members as they are pulled.
			o.linkerVersion, o.linkVerbose = true, true
		case name == "fix-cortex-a53-843419":
			fix, ok := a53FixNames[value]
			if !ok {
				return fmt.Errorf("%s: the value is full, adr or adrp", arg)
			}
			o.a53Fix = &fix
		case harmlessLink[name] != "":
		case harmlessValued[name] != "":
			if _, err := take(); err != nil {
				return err
			}
		case name == "z" || strings.HasPrefix(name, "z") && len(name) > 1 && !joined:
			keyword := name[1:]
			if name == "z" {
				v, err := take()
				if err != nil {
					return err
				}
				keyword = v
			} else if joined {
				keyword += "=" + value
			}
			if err := o.link.dyn.zKeyword(keyword); err != nil {
				return err
			}
			if !slices.Contains(harmlessZ, keyword) && !strings.HasPrefix(keyword, "max-page-size") &&
				!strings.HasPrefix(keyword, "common-page-size") {
				return fmt.Errorf("-z %s: the linker does not implement it", keyword)
			}
		case name == "Map":
			v, err := take()
			if err != nil {
				return err
			}
			o.mapFile = v
		case name == "e" || name == "entry":
			v, err := take()
			if err != nil {
				return err
			}
			if v != muslEntry {
				o.link.dyn.entry = v
				o.link.dynamicOnly = append(o.link.dynamicOnly, fmt.Sprintf("%s %s: the entry point of a static executable is always _start", arg, v))
			}
		default:
			return fmt.Errorf("the linker does not implement '%s'", arg)
		}
	}
	return nil
}

// assemblerOptions checks the arguments of -Wa: there is no assembler, so only
// those that say nothing about C input pass.
func assemblerOptions(args []string) error {
	for _, a := range args {
		switch a {
		case "--noexecstack", "--fatal-warnings", "--no-warn", "-W", "--64":
		default:
			if !strings.HasPrefix(a, "-march=") && !strings.HasPrefix(a, "-mcpu=") {
				return fmt.Errorf("-Wa,%s: not supported: there is no assembler", a)
			}
		}
	}
	return nil
}
