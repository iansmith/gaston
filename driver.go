package main

import (
	"fmt"
	"strings"
)

// driver.go: the command line. It is GCC's: options and inputs in any order,
// an option's value joined to it or in the next argument. An option that is not
// listed here is an error, so that none is swallowed by accident.

// options is what the command line asks for.
type options struct {
	compileOnly   bool // -c
	preprocStdout bool // -E
	preprocFile   bool // -preprocess
	asmMode       bool // -asm
	linkMode      bool // -link
	arMode        bool // -ar
	musl          bool // -musl
	version       bool // --version
	dumpMacros    bool // -dM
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
	freestanding  bool // -ffreestanding, undone by -fhosted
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
		"dM": &o.dumpMacros, "version": &o.version,
		"M": &o.deps.only, "MM": &o.deps.onlyUser, "MD": &o.deps.side, "MMD": &o.deps.sideUser,
		"MP": &o.deps.phony,
	}
next:
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			o.inputs = append(o.inputs, arg)
			continue
		}
		name := strings.TrimPrefix(arg[1:], "-")
		if b := flags[name]; b != nil {
			*b = true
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
			continue
		}
		if isIgnoredFlag(arg) {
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
	if o.freestanding {
		// Ahead of the -D and -U options, which can still change it.
		o.defines = append(defineFlags{undefMark + "__STDC_HOSTED__", "__STDC_HOSTED__=0"}, o.defines...)
	}
	return o, o.deps.check()
}
