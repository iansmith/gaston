package main

import (
	"fmt"
	"os"
)

// asmdriver.go — assembler sources among the inputs of the command line.

// assembleInput assembles the file to an object. With cpp it is preprocessed
// first, by what newPP makes, and that is then given to done, which writes the
// rules for make. An error ends the program.
func assembleInput(file string, cpp bool, newPP func() *preprocessor, forceIncludes []string, done func(*preprocessor)) []byte {
	stop := func(err any) {
		fmt.Fprintf(os.Stderr, "gaston: %v\n", err)
		os.Exit(1)
	}
	name, data, err := readSource(file)
	if err != nil {
		stop(err)
	}
	text := string(data)
	if cpp {
		pp := newPP()
		pp.assembler = true
		if text, err = pp.Preprocess(forceIncludePrefix(forceIncludes)+text, name); err != nil {
			stop(err)
		}
		done(pp)
	}
	src, bad := newAsmSource(name, text)
	if bad != nil {
		src := &asmSource{name: name, text: text}
		file, line := asmPos{src, bad.pos}.line()
		fmt.Fprintf(os.Stderr, "%s:%d: error: %s\n", file, line, bad.msg)
		os.Exit(1)
	}
	out, messages := assembleObject(src)
	fmt.Fprint(os.Stderr, messages)
	if out == nil {
		os.Exit(1)
	}
	return out
}
