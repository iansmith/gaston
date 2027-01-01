package main

import (
	"debug/elf"
	"fmt"
	"os"
	"strings"
)

// asmdriver.go — assembler sources among the inputs of the command line, and
// the preprocessor for them (gcc's -x assembler-with-cpp).

// asmOpts are the options of -Wa that have a meaning for gaston's assembler.
var asmOpts struct {
	includeDirs   []string
	defsyms       []string // NAME=VALUE
	noWarnings    bool     // -W
	fatalWarnings bool
	debug         bool   // -g
	stack         string // "noexecstack", "execstack": what .note.GNU-stack says
}

// assemblerOptions reads the arguments of -Wa and -Xassembler.
func assemblerOptions(args []string) error {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		// value is that of an option which has it behind it or as the next.
		value := func(name string) (string, bool) {
			v, ok := strings.CutPrefix(arg, name)
			if ok && v == "" && i+1 < len(args) {
				i++
				v = args[i]
			}
			return strings.TrimPrefix(v, "="), ok && v != ""
		}
		if v, ok := value("--defsym"); ok {
			if !strings.Contains(v, "=") {
				return fmt.Errorf("-Wa,%s: bad defsym; format is --defsym name=value", arg)
			}
			asmOpts.defsyms = append(asmOpts.defsyms, v)
			continue
		}
		if v, ok := value("-I"); ok {
			asmOpts.includeDirs = append(asmOpts.includeDirs, v)
			continue
		}
		switch arg {
		case "--noexecstack", "--execstack":
			asmOpts.stack = arg[2:]
		case "-W", "--no-warn":
			asmOpts.noWarnings = true
		case "--fatal-warnings":
			asmOpts.fatalWarnings = true
		case "--warn", "--64", "-EL", "-mabi=lp64", "-k", "-K", "-mlittle-endian":
			// What gaston does.
		case "-g", "--gen-debug", "--gdwarf-5", "-gdwarf-5":
			asmOpts.debug = true
		default:
			if v, old := oldDwarf(arg); old {
				return fmt.Errorf("-Wa,%s: DWARF version %s is not supported, only version 5", arg, v)
			}
			if !strings.HasPrefix(arg, "-march=") && !strings.HasPrefix(arg, "-mcpu=") { // it has all instructions
				return fmt.Errorf("-Wa,%s: gaston's assembler has no such option", arg)
			}
		}
	}
	return nil
}

// options does what options of -Wa ask for before the text is read.
func (a *assembler) options() {
	for _, def := range asmOpts.defsyms {
		name, value, _ := strings.Cut(def, "=")
		s := &asmScanner{src: value, asm: a}
		n, err := s.constant()
		if err == nil {
			err = s.end()
		}
		if err != nil {
			a.report(asmPos{}, false, "bad value in --defsym %s", def)
			continue
		}
		a.set(0, name, &asmExpr{n: n}, false)
	}
	switch {
	case asmOpts.stack == "":
	case a.mac == nil:
		a.stackNote(asmOpts.stack == "execstack")
	case asmOpts.stack == "execstack":
		// --noexecstack has nothing to do there.
		a.report(asmPos{}, false, "-Wa,--execstack: the stack of a program for macOS is never executable, and no object file can ask for it")
	}
}

// stackNote makes the section that says whether the stack is executable.
func (a *assembler) stackNote(executable bool) {
	sec := a.newSection(noteGNUStack)
	sec.typ, sec.flags = asmSectionKind(noteGNUStack)
	if executable {
		sec.flags = elf.SHF_EXECINSTR
	}
}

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
		restore := pp.forAssembler()
		if text, err = pp.Preprocess(forceIncludePrefix(forceIncludes)+text, name); err != nil {
			stop(err)
		}
		restore()
		done(pp)
	}
	src, bad := newAsmSource(name, text, targetSystem.format)
	if bad != nil {
		src := &asmSource{name: name, text: text}
		file, line := asmPos{src, bad.pos}.line()
		fmt.Fprintf(os.Stderr, "%s:%d: error: %s\n", file, line, bad.msg)
		os.Exit(1)
	}
	out, messages := assembleObject(src, debugInfo || asmOpts.debug)
	fmt.Fprint(os.Stderr, messages)
	if out == nil {
		os.Exit(1)
	}
	return out
}

// ── the preprocessor ────────────────────────────────────────────────────────

// forAssembler makes p preprocess assembler: "$" is no letter, a "#" that
// begins no directive is text, as is one in a macro before something else than
// a parameter, and "##" may join what makes no token. The caller calls what it
// returns when the text is done.
func (p *preprocessor) forAssembler() func() {
	p.assembler, p.gccLayout = true, true
	for _, name := range []string{"__STDC_VERSION__", "__STDC_UTF_16__", "__STDC_UTF_32__"} {
		delete(p.defines, name)
	}
	// The assembler has the instructions that these say, also where C has not.
	for _, name := range []string{"__ASSEMBLER__", "__ARM_NEON", "__ARM_FEATURE_CLZ", "__ARM_FEATURE_FMA", "__ARM_FEATURE_IDIV", "__ARM_FEATURE_NUMERIC_MAXMIN", "__AARCH64_CMODEL_SMALL__"} {
		if p.defines[name] == nil {
			p.defines[name] = &macroDef{body: []bodyTok{{ppTok: ppTok{kind: ppNumber, text: "1", ws: " "}, param: -1}}}
		}
	}
	was := noDollars
	noDollars = true
	return func() { noDollars = was }
}

// assemblerText reports whether a line that begins with "#" is a comment or an
// immediate of the assembler, and no directive.
func (p *preprocessor) assemblerText(toks []ppTok) bool {
	if !p.assembler || len(toks) < 2 {
		return false
	}
	switch toks[1].text {
	case "if", "ifdef", "ifndef", "elif", "elifdef", "elifndef", "else", "endif", "define", "undef", "include", "include_next", "import",
		"line", "error", "warning", "pragma", "ident", "sccs", "assert", "unassert":
		return false
	}
	return true
}
