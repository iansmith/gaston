package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// deps.go: the make rules of -M, -MM, -MD and -MMD, written as GCC writes them.

type depOptions struct {
	only, onlyUser   bool     // -M, -MM: the rules are the output
	side, sideUser   bool     // -MD, -MMD: the rules are a by-product
	phony            bool     // -MP
	file             string   // -MF
	targets          []string // -MT and -MQ, ready to be written
	targetFromSource bool     // -Wp,-MD: -o does not name the target
}

func (d *depOptions) wanted() bool { return d.only || d.onlyUser || d.side || d.sideUser }

func (d *depOptions) check() error {
	if !d.wanted() && (d.file != "" || d.phony || len(d.targets) > 0) {
		return errors.New("to generate dependencies you must specify either '-M' or '-MM'")
	}
	return nil
}

// makeQuote quotes a file name for a makefile.
func makeQuote(s string) string {
	var b strings.Builder
	slashes := 0
	for _, c := range s {
		switch c {
		case ' ', '\t':
			// The backslashes before a space are doubled, and one is added.
			b.WriteString(strings.Repeat(`\`, slashes+1))
		case '$':
			b.WriteByte('$')
		case '#':
			b.WriteByte('\\')
		}
		if c == '\\' {
			slashes++
		} else {
			slashes = 0
		}
		b.WriteRune(c)
	}
	return b.String()
}

// objectName is the name of the object file of source, in the current directory.
func objectName(source string) string {
	if source == stdinName {
		source = "-"
	}
	base := filepath.Base(source)
	return strings.TrimSuffix(base, filepath.Ext(base)) + ".o"
}

// rule returns the make rule of source, which included the files of deps.
// object is the -o name of what is being built, "" if there is none.
func (d *depOptions) rule(source, object string, deps []depFile) string {
	targets := d.targets
	switch {
	case len(targets) > 0:
	case object != "" && !d.targetFromSource:
		targets = []string{makeQuote(object)}
	default:
		targets = []string{makeQuote(objectName(source))}
	}
	userOnly := d.onlyUser || d.sideUser && !d.only

	var names []string
	seen := map[string]bool{}
	add := func(name string) {
		for strings.HasPrefix(name, "./") {
			name = strings.TrimLeft(name[2:], "/")
		}
		if !seen[name] {
			seen[name] = true
			names = append(names, makeQuote(name))
		}
	}
	if source != stdinName {
		add(source)
	}
	for _, f := range deps {
		if !f.system || !userOnly {
			add(f.name)
		}
	}

	var b strings.Builder
	b.WriteString(strings.Join(targets, " ") + ":")
	column := b.Len()
	for _, name := range names {
		if column+1+len(name) > 72 {
			b.WriteString(" \\\n")
			column = 0
		}
		b.WriteString(" " + name)
		column += 1 + len(name)
	}
	b.WriteString("\n")
	if d.phony {
		for _, name := range names[1:] {
			b.WriteString(name + ":\n")
		}
	}
	return b.String()
}

// assemblerArgs are the options with which GCC, which assembles gaston's .S
// files, writes the -MD rule that add writes for a C source.
func (d *depOptions) assemblerArgs(source, object, output string, linking bool) []string {
	if !d.side && !d.sideUser {
		return nil
	}
	kind := "-MD"
	if !d.side {
		kind = "-MMD"
	}
	targets := d.targets
	switch {
	case len(targets) > 0:
	case object != "" && !d.targetFromSource:
		targets = []string{makeQuote(object)}
	default:
		targets = []string{makeQuote(objectName(source))}
	}
	// Without -MT GCC would name the file it was told to write, which when
	// linking is a temporary one.
	args := []string{kind, "-MF", d.sideFile(source, output, linking)}
	for _, t := range targets {
		args = append(args, "-MT", t)
	}
	if d.phony {
		args = append(args, "-MP")
	}
	return args
}

// sideFile is the file that -MD writes for source.
func (d *depOptions) sideFile(source, output string, linking bool) string {
	switch {
	case d.file != "":
		return d.file
	case output != "":
		return strings.TrimSuffix(output, filepath.Ext(output)) + ".d"
	}
	name := strings.TrimSuffix(objectName(source), ".o") + ".d"
	if linking {
		return "a-" + name
	}
	return name
}

// depFile is a file that an #include read.
type depFile struct {
	name   string
	system bool
}

// depWriter collects the rules of the sources of one command, which may share
// one file.
type depWriter struct {
	opts  *depOptions
	rules map[string]string
}

// add writes the -MD rule of source, after the earlier ones of the same file.
func (w *depWriter) add(source, object, output string, linking bool, pp *preprocessor) {
	if !w.opts.side && !w.opts.sideUser {
		return
	}
	file := w.opts.sideFile(source, output, linking)
	if w.rules == nil {
		w.rules = map[string]string{}
	}
	w.rules[file] += w.opts.rule(source, object, pp.deps)
	if err := os.WriteFile(file, []byte(w.rules[file]), 0o666); err != nil {
		fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
		os.Exit(1)
	}
}
