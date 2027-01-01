package main

import (
	"fmt"
	"slices"
	"strings"
)

// linkflags.go: what -Wl, -Xlinker and -z pass to the linker, and -Wa, to the
// assembler that gaston does not have.

// harmlessLink are linker options with nothing to do in a static executable,
// or in any output, keyed by the option without its dashes.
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
	"discard-locals": "the assembler's own symbols stay out already",
	"X":              "the assembler's own symbols stay out already",
	"export-dynamic": "there is no dynamic symbol table",
	"E":              "there is no dynamic symbol table", "O0": "no effect on behaviour", "O1": "no effect on behaviour",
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
	// An undefined symbol is an error already.
	"defs",
	// Layout of segments.
	"separate-code", "noseparate-code",
	// Of shared libraries, and of executables that use them (dynopt.go).
	"undefs", "origin", "nodelete", "nodlopen", "initfirst", "global", "nodefaultlib",
}

// repair is what the options ask the linker to do about the faults of
// processors. gcc obeys the one of -m by what it passes to the linker, so that
// one given for the linker counts all the same.
func (o *options) repair() repairMode {
	if o.linkRepair != nil {
		return *o.linkRepair
	}
	return o.machineRepair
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
		repair, isRepair, bad := tgt.link.repairOption(name, value)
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
		case name == "strip-all" || name == "s":
			o.strip = true // execsymtab.go
		case name == "strip-debug" || name == "S":
			o.stripDebug = true // debugsections.go
		case name == "discard-all" || name == "x":
			o.discardAll = true
		case name == "EL":
			// Little-endian, as it is.
		case name == "m" || strings.HasPrefix(name, "m") && !joined && (strings.HasPrefix(name[1:], tgt.name) || slices.Contains(tgt.emulations, name[1:])):
			emulation := name[1:]
			if name == "m" {
				v, err := take()
				if err != nil {
					return err
				}
				emulation = v
			}
			if !slices.Contains(tgt.emulations, emulation) {
				return fmt.Errorf("-m %s: the linker is for %s", emulation, tgt.emulations[0])
			}
		case name == "verbose":
			// GNU ld says who it is, prints its script and names each file
			// as it opens it, and links. Here: who it is and the archive
			// members as they are pulled.
			o.linkerVersion, o.linkVerbose = true, true
		case isRepair:
			if bad != nil {
				return fmt.Errorf("%s: %w", arg, bad)
			}
			o.linkRepair = &repair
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
			if o.stackKeyword(keyword) {
				continue
			}
			if err := o.link.dyn.zKeyword(keyword); err != nil {
				return err
			}
			if !slices.Contains(harmlessZ, keyword) && !strings.HasPrefix(keyword, "max-page-size") &&
				!strings.HasPrefix(keyword, "common-page-size") {
				return fmt.Errorf("-z %s: the linker does not implement it", keyword)
			}
		case name == "no-warn-execstack" || name == "warn-execstack":
			o.noStackWarning = name == "no-warn-execstack"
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
