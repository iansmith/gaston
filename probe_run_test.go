package main

import (
	"bytes"
	"cmp"
	"debug/elf"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// probe_run_test.go: gaston for the probe, in this process, from the command
// line to the running program. TestProbe has the cases; probePending says which
// of them cannot work yet.

// probePending are the cases that wait for the neutral code to use the target:
// the lane that is to change it, the first place that is in the way and what it
// takes for granted. A case that works although it is here fails the test, so
// that this table becomes empty. The line numbers are those of the commit that
// the probe was written for (4b97a75f).
var probePending = map[string]struct{ lane, place, assumes string }{
	// The front end.
	"-funsigned-char":       {"FRONT", "flags.go:57", "char is unsigned already, so the option says nothing new"},
	"-fsigned-char":         {"FRONT", "flags.go:80", "char is unsigned, so the option is refused"},
	"__CHAR_UNSIGNED__":     {"FRONT", "preproc.go:2644", "the macro is defined whatever the target says of char"},
	"macros":                {"FRONT", "preproc.go:2614", "__aarch64__ and __ARM_* are among the macros of every target"},
	"header of the target":  {"FRONT", "preproc.go:4939", "nothing calls frontArch.headers"},
	"no header of another":  {"FRONT", "preproc.go:175", "arm_neon.h and the like are headers of every target"},
	"builtin of the target": {"FRONT", "semcheck.go:1597", "checkBuiltin refuses (builtins.go:877) what begins with __builtin_ and is unknown before targetBuiltins.check is asked"},
	"va_list is used":       {"FRONT", "varargs.go:23", "a va_list is a struct with the tag __va_list, also in rawVAList (varargs.go:107)"},

	// C to an object.
	"alignment of a function": {"CODE", "operands.go:254", "funcAlign: a function is aligned to 4, for funcalign.go"},
	"C to object":             {"CODE", "objgen.go:392", "the code comes from codeBuilder and elfGen and not from genCode; words of 4 bytes (416), relocations of AArch64"},
	"C to object: values":     {"CODE", "objgen.go:392", "the same; .text has an alignment of 4 at least"},
	"asm of raw bytes":        {"CODE", "asmstmt.go:211", "assembleAlone: the size of code is a multiple of 4; then objgen.go:392"},
	"asm in C":                {"ASM, CODE", "asmstmt.go:172", "the modifiers are the letters lxwcabhsdq; then asmdirective.go:127, asmunit.go:197 and objgen.go:392"},
	"asm in C refused":        {"ASM, CODE", "asmdirective.go:127", "the instructions of A64 are taken; the modifiers are those of asmstmt.go:172"},
	"asm goto": {"CODE", "arm64asmstmt.go, asmTargets", "genCode has to enter the labels in asmUnit.targets, which target.go does not say " +
		"and the probe does not do: asmUnit.statement can, if it gets the name of the function; before that asmdirective.go:127 and asmgoto.go:111"},

	// The assembler.
	".s to object":                     {"ASM", "asmdirective.go:127", "asmScanner.instruction and asmTable have the instructions, not asmArch.instruction"},
	".S to object":                     {"ASM", "asmdriver.go:142", "forAssembler defines __ARM_NEON and other macros of arm64; then asmdirective.go:127"},
	"instructions":                     {"ASM", "asmdirective.go:127", "the same"},
	"relocations":                      {"ASM", "asmdirective.go:127", "the same; asmfile.go:902 applies relocations to one word with relocInsn"},
	"short and long jumps":             {"ASM", "asmdirective.go:127", "the same; an instruction has one size"},
	"padding":                          {"ASM", "asmdirective.go:127", "the same, with ret as an instruction of A64"},
	"no padding before an instruction": {"ASM", "asmfile.go:634", "an instruction is at a multiple of 4"},
	"directives of the target":         {"ASM", "asmdirective.go:112", "asmDirectives has all directives; .word has 4 bytes"},
	"unwinding":                        {"ASM", "asmdirective.go:127", "push is no instruction; what .cfi takes from the target works"},
	"directives of arm64":              {"ASM", "asmdirective.go:112", ".inst, .arch, .tlsdesccall and .xword are directives of every target"},

	// The linker.
	"static link": {"LINK", "linker.go:1112", "a relocation is at a multiple of 4; then linker.go:316 and 747 (code is padded to 4), " +
		"1140 (relocInsn) and 1151 (data has the relocations of AArch64)"},
	"static link, sections collected": {"LINK", "linker.go:1112", "the same"},
	"default runtime":                 {"LINK", "linker.go:710", "the runtime is that of arm64, not linkArch.routines; then linker.go:1112"},
	"runtime of musl":                 {"LINK", "linker.go:704", "the same, with muslPrims"},
	"shared library": {"LINK", "dynlink.go:1025", "a relocation of the GOT has no addend, which slotAddend allows; then dynlink.go:1126 (multiples of 4), " +
		"984 (relocInsn), no relocTLSGD and no covers, dynout.go:380 (pltHeaderCode)"},
	"dynamic executable":                {"LINK", "dynlink.go:1025", "the same; _start is that of dynLinker.emitStart"},
	"dynamic executable, bound at once": {"LINK", "dynlink.go:1025", "the same"},
	"position-independent executable":   {"LINK", "dynlink.go:1025", "the same"},
	"from sources to a program":         {"ASM, CODE, LINK", "asmdirective.go:127", "all of the above"},
}

// probeBench has the files of a case.
type probeBench struct {
	*testing.T
	dir string
}

func (b *probeBench) path(name string) string { return filepath.Join(b.dir, name) }

func (b *probeBench) write(name, text string) string {
	b.Helper()
	if err := os.WriteFile(b.path(name), []byte(text), 0o644); err != nil {
		b.Fatal(err)
	}
	return b.path(name)
}

func (b *probeBench) read(name string) []byte {
	b.Helper()
	data, err := os.ReadFile(b.path(name))
	if err != nil {
		b.Fatal(err)
	}
	return data
}

// withProbe runs f with the probe among the targets, and leaves all options as
// they were.
func withProbe(f func()) {
	saved := []func(){}
	keep(&saved, &tgt)
	keep(&saved, &targets)
	keep(&saved, &picMode)
	keep(&saved, &picLevel)
	keep(&saved, &noPLT)
	keep(&saved, &defaultVisibility)
	keep(&saved, &tlsModelOption)
	keep(&saved, &noStdInc)
	keep(&saved, &fcommon)
	keep(&saved, &useLongDouble64)
	keep(&saved, &useQuad)
	keep(&saved, &warnOpts)
	keep(&saved, &asmOpts)
	keep(&saved, &probeOption)
	keep(&saved, &defaultLibcDir)
	keep(&saved, &runtimeHint)
	forget := func() { // the declarations of the library have the types of the target
		for i := range libraryTables {
			libraryTables[i] = libraryTable{}
		}
	}
	forget()
	defer func() {
		for _, restore := range saved {
			restore()
		}
		tgt.front.reset()
		forget()
		libraryBuiltins() // as TestMain does
	}()
	targets = append(slices.Clone(targets), probeTarget)
	tgt = probeTarget
	f()
}

func keep[T any](saved *[]func(), v *T) {
	old := *v
	*saved = append(*saved, func() { *v = old })
}

// gaston does what main does for a command that compiles, assembles or links.
// main ends the process with an error, and this returns it, as it does a panic.
func (b *probeBench) gaston(args ...string) (err error) {
	defer func() {
		switch r := recover().(type) {
		case nil:
		case layoutError:
			err = r
		case asmErrors:
			err = r
		default:
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	noStdInc = false
	opts, err := parseArgs(args)
	if err != nil {
		return err
	}
	fcommon = opts.common
	linking := linkOptions{musl: opts.musl, noStdLib: opts.noStdLib, noStartFiles: opts.noStartFiles, mapFile: opts.mapFile,
		stack: opts.linkStack, noStackWarning: opts.noStackWarning, a53: opts.repair()}
	var archives []string
	if opts.musl {
		if _, err := opts.useSysroot(); err != nil {
			return err
		}
	} else if lib, _ := opts.useRuntime(); lib != "" {
		archives = append(archives, lib)
	}
	newPP := func() *preprocessor {
		pp := newPreprocessorStdInc([]string(opts.includePaths), []string(opts.defines), noStdInc)
		pp.setSearch(searchDirs{user: opts.includePaths})
		pp.lineMarkers = true
		return pp
	}
	object := func(file string) ([]byte, error) {
		name, raw, err := readSource(file)
		if err != nil {
			return nil, err
		}
		text, ext := string(raw), opts.inputExt(file)
		if ext != ".s" {
			pp := newPP()
			if ext == ".S" {
				defer pp.forAssembler()()
			}
			if text, err = pp.Preprocess(text, name); err != nil {
				return nil, err
			}
		}
		if ext != ".c" {
			src, bad := newAsmSource(name, text)
			if bad != nil {
				return nil, errors.New(bad.msg)
			}
			out, messages := assembleObject(src)
			if out == nil {
				return nil, errors.New(messages)
			}
			return out, nil
		}
		irp, err := probeIR(text, name)
		if err != nil {
			return nil, err
		}
		return genObjectBytes(irp)
	}
	if opts.compileOnly {
		data, err := object(opts.inputs[0])
		if err != nil {
			return err
		}
		return os.WriteFile(opts.output, data, 0o666)
	}
	var objs []*objFile
	var rel []relInput
	for _, in := range opts.inputs {
		switch ext := opts.inputExt(in); {
		case ext == ".c" || ext == ".s" || ext == ".S":
			data, err := object(in)
			if err != nil {
				return err
			}
			if rel = append(rel, relInput{name: in, data: data}); opts.relocatable {
				continue
			}
			obj, err := loadObjFromBytes(in, data)
			if err != nil {
				return err
			}
			objs = append(objs, obj)
		case opts.relocatable:
			rel = append(rel, relInput{name: in})
		case ext == ".o":
			obj, err := loadObjFile(in)
			if err != nil {
				return err
			}
			objs = append(objs, obj)
		case ext == ".a":
			archives = append(archives, in)
		}
	}
	switch {
	case opts.plan != nil:
		return opts.plan.link(opts.output, objs, linking)
	case opts.relocatable:
		return relocatableLink(opts.output, rel)
	}
	return linkWithOptions(opts.output, objs, archives, linking)
}

// probeIR is the front end behind the preprocessor.
func probeIR(text, name string) (*IRProgram, error) {
	lex := newLexer(text, name)
	yyParse(lex)
	if lex.errors > 0 || lex.result == nil {
		return nil, errors.New(cmp.Or(lex.firstError, "empty program"))
	}
	if err := semCheck(lex.result, false); err != nil {
		return nil, err
	}
	return genIR(lex.result), nil
}

// probe is gaston with the option for the probe.
func (b *probeBench) probe(args ...string) error {
	return b.gaston(append([]string{"--target=probe"}, args...)...)
}

// object compiles C with nothing of the object writer that could be at fault:
// see probe_link_test.go.
func (b *probeBench) object(name, src string, args ...string) (string, error) {
	opts, err := parseArgs(append([]string{"--target=probe", "-c", name}, args...))
	if err != nil {
		return "", err
	}
	fcommon = opts.common
	text, err := newPreprocessorStdInc(nil, nil, false).Preprocess(src, name)
	if err != nil {
		return "", err
	}
	irp, err := probeIR(text, name)
	if err != nil {
		return "", err
	}
	data, err := probeObject(irp)
	if err != nil {
		return "", err
	}
	return b.write(name, string(data)), nil
}

// objects compiles name, source pairs.
func (b *probeBench) objects(args []string, pairs ...string) ([]string, error) {
	var out []string
	for i := 0; i < len(pairs); i += 2 {
		path, err := b.object(pairs[i], pairs[i+1], args...)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", pairs[i], err)
		}
		out = append(out, path)
	}
	return out, nil
}

// all returns the first error of steps.
func all(steps ...func() error) error {
	for _, f := range steps {
		if err := f(); err != nil {
			return err
		}
	}
	return nil
}

func exits(m *probeMachine, err error, want int64) error {
	if err == nil && (!m.exited || m.status != want) {
		err = fmt.Errorf("the program ends with %d, want %d", m.status, want)
	}
	return err
}

// ── the programs ──────────────────────────────────────────────────────────

// Three files, of which the last goes into an archive beside one that nothing
// refers to. main returns 101; what adds up to it is in the comments.
const probeStart = "int main(void);\nvoid __probe_exit(int);\nvoid _start(void) { __probe_exit(main()); }\n"

const probeMain = `
extern int counter, twice(int), add3(int, int, int), step(void);
extern signed char small;
extern _Thread_local int there;
static _Thread_local int here = 4;
static _Thread_local char zeros[3];
_Thread_local int last;
int missing(void) __attribute__((weak));
extern int nowhere __attribute__((weak));
static int bump(int x) { return x + 1; }
static int (*pointer)(int) = twice;
int *where = &counter;
const char *text = "ab" "\7";
int main(void) {
	int sum = counter;             // 10
	counter = bump(sum);           // 11
	sum = sum + twice(counter);    // 32
	sum = sum + add3(1, 2, -3);    // 32
	sum = sum + small;             // 27: sign-extended
	here = here + there;           // 4 + 6
	sum = sum + here;              // 37
	last = sum;
	zeros[1] = 5;
	sum = last + zeros[1];         // 42
	sum = sum + pointer(4);        // 50
	sum = sum + *where;            // 61
	sum = sum + text[2];           // 68
	if (missing) sum = missing();
	if (&nowhere) sum = 0;
	int n = 3;
	while (n) { sum = sum + step(); n = n + -1; } // 1, 2 and 3: 74
	return sum + __probe_triple(9);               // 101
}
`

const probeOther = `
int counter = 10;
signed char small = -5;
_Thread_local int there = 6;
int twice(int x) { return x + x; }
int add3(int a, int b, int c) { return a + b + c; }
`

const probeMember = "static int n;\nint step(void) { n = n + 1; return n; }\n"

func probeProgram() []string {
	return []string{"start.o", probeStart, "main.o", "int __probe_triple(int);\n" + probeMain, "other.o", probeOther, "member.o", probeMember}
}

const probeExit = 101

// A library, and a program for it.
const probeLibrary = `
int lib_data = 40;
int lib_calls;
_Thread_local int lib_tls = 3;
static _Thread_local int own = 5;
int lib_add(int a, int b) { lib_calls = lib_calls + 1; return a + b; }
int *lib_where(void) { return &lib_data; }
static int hidden(int x) { return x + 2; }
int (*lib_pointer(void))(int, int) { return lib_add; }
int lib_run(void) { own = own + 1; return lib_add(lib_data, lib_tls) + hidden(own); }
`

const probeUser = `
extern int lib_data, lib_calls, lib_add(int, int), lib_run(void), *lib_where(void), (*lib_pointer(void))(int, int);
extern _Thread_local int lib_tls;
static _Thread_local int mine = 100;
int same(int (*)(int, int));
int main(void) {
	lib_data = lib_data + 1;             // 41
	lib_tls = lib_tls + 1;               // 4
	int sum = lib_run();                 // 45 + 8
	sum = sum + lib_add(1, 1);           // 55
	sum = sum + lib_calls;               // 57
	sum = sum + *lib_where();            // 98
	sum = sum + lib_pointer()(2, 3);     // 103
	return sum + lib_run() + mine;       // 103 + 45 + 9 + 100
}
`

const probeUserExit = 257

// ── the cases ─────────────────────────────────────────────────────────────

type probeCase struct {
	name string
	run  func(b *probeBench) error
}

var probeCases = slices.Concat(probeOwnCases, probeFrontCases, probeCodeCases, probeAsmCases, probeLinkCases, probeMixedCases)

func TestProbe(t *testing.T) {
	names := map[string]bool{}
	for _, c := range probeCases {
		if names[c.name] {
			t.Errorf("two cases have the name %q", c.name)
		}
		names[c.name] = true
		t.Run(c.name, func(t *testing.T) {
			var err error
			withProbe(func() { err = c.run(&probeBench{t, t.TempDir()}) })
			p, pending := probePending[c.name]
			switch {
			case pending && err == nil:
				t.Errorf("this works now: take it out of probePending (it waited for the lane %s, %s)", p.lane, p.place)
			case pending:
				t.Skipf("waits for the lane %s: %s: %s\nnow: %v", p.lane, p.place, p.assumes, err)
			case err != nil:
				t.Error(err)
			}
		})
	}
	for name := range probePending {
		if !names[name] {
			t.Errorf("probePending has %q, which is no case", name)
		}
	}
}

// What the probe does without the neutral assembler, object writer and linker.
var probeOwnCases = []probeCase{
	{"code runs", func(b *probeBench) error {
		for _, args := range [][]string{nil, {"-fPIC"}, {"-fPIE"}} {
			paths, err := b.objects(args, probeProgram()...)
			if err != nil {
				return err
			}
			for _, forms := range []probeForms{probeAsGiven, probeSlots, probeRelaxed} {
				if err := b.linkAndRun(forms, paths, probeExit); err != nil {
					return fmt.Errorf("%q, forms %d: %w", args, forms, err)
				}
			}
		}
		return nil
	}},
	{"code of a jump", func(b *probeBench) error {
		// The body has more than 127 bytes in one of them.
		for _, n := range []int{1, 40} {
			src := "int x;\nint main(void) { int n = 2; while (n) { " + strings.Repeat("x = x + 1; ", n) + " n = n + -1; } return x; }\n"
			paths, err := b.objects(nil, "start.o", probeStart, "main.o", src)
			if err != nil {
				return err
			}
			code := probeText(sectionOf(b.read("main.o"), ".text"))
			short := regexp.MustCompile(`jn?z r0 r0 (-?\d+)`).FindStringSubmatch(code)
			ops := opsOf(sectionOf(b.read("main.o"), ".text"))
			if long := ops[opJz] + ops[opJnz] + ops[opJmp]; (n == 40) != (long > 0) || short == nil {
				return fmt.Errorf("%d times: %d long jumps: %s", n, long, code)
			}
			if err := b.linkAndRun(probeAsGiven, paths, int64(2*n)); err != nil {
				return err
			}
		}
		return nil
	}},
	{"code refused", func(b *probeBench) error {
		for src, want := range map[string]string{
			"double f(double x) { return x; }":                                               "no access to an object",
			"int f(int a, int b) { return a / b; }":                                          "has no operation",
			"int f(int a, int b, int c, int d, int e) { return e; }":                         "function of this kind",
			"long f(void) { return 0x123456789a; }":                                          "constant of 64 bits",
			"struct s { int a[9]; } v; struct s f(void); int g(void) { v = f(); return 0; }": "the probe has no",
		} {
			if _, err := b.object("x.o", src); err == nil || !strings.Contains(err.Error(), want) {
				return fmt.Errorf("%s: %v, want %q", src, err, want)
			}
		}
		return nil
	}},
	{"no assembly text", func(b *probeBench) error {
		irp, err := probeIR("int x;", "x.c")
		if err == nil && (tgt.code.checkText(irp) == nil || tgt.code.genText(irp, io.Discard) == nil) {
			err = errors.New("the probe has text")
		}
		return err
	}},
	{"forms of a relocation", probeFormsCase},
	{"PLT", probePLTCase},
	{"thread pointer", func(*probeBench) error {
		for _, c := range []struct{ vaddr, size, align, want uint64 }{{0, 4, 4, 4}, {0x1000, 5, 4, 8}, {0x1008, 5, 16, 8}, {0x10, 0x30, 64, 0x30}, {0, 1, 0, 1}} {
			got := -tgt.link.tpOffset(c.vaddr, c.size, c.align)
			if got != c.want || got < c.size || (got+c.vaddr)%max(c.align, 1) != 0 {
				return fmt.Errorf("a segment at %#x of %d bytes aligned to %d is %#x below the thread pointer, want %#x", c.vaddr, c.size, c.align, got, c.want)
			}
		}
		return nil
	}},
}

func (b *probeBench) linkAndRun(forms probeForms, paths []string, want int64) error {
	if _, err := parseArgs([]string{"--target=probe"}); err != nil {
		return err
	}
	var data [][]byte
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		data = append(data, raw)
	}
	m, err := probeLinkObjects(forms, data...)
	if err == nil {
		err = m.run()
	}
	return exits(m, err, want)
}

// opsOf counts the instructions of code.
func opsOf(code []byte) map[byte]int {
	ops := map[byte]int{}
	for len(code) > 0 {
		i, err := probeDecode(code)
		if err != nil {
			ops[0]++
			return ops
		}
		ops[i.op]++
		code = code[i.size:]
	}
	return ops
}

func sectionOf(object []byte, name string) []byte {
	f, err := elf.NewFile(bytes.NewReader(object))
	if err != nil || f.Section(name) == nil {
		return nil
	}
	data, _ := f.Section(name).Data()
	return data
}

// relasOf is the text of the relocations of a section, in their order.
func relasOf(object []byte, section string) string {
	f, err := elf.NewFile(bytes.NewReader(object))
	if err != nil || f.Section(".rela"+section) == nil {
		return ""
	}
	syms, _ := f.Symbols()
	var out []string
	for raw, _ := f.Section(".rela" + section).Data(); len(raw) > 0; raw = raw[24:] {
		info := binary.LittleEndian.Uint64(raw[8:])
		s := elf.Symbol{}
		if info>>32 > 0 {
			s = syms[info>>32-1]
		}
		name := s.Name
		if elf.ST_TYPE(s.Info) == elf.STT_SECTION {
			name = f.Sections[s.Section].Name
		}
		out = append(out, fmt.Sprintf("%d %s %s%+d", binary.LittleEndian.Uint64(raw), strings.TrimPrefix(tgt.link.relocName(uint32(info)), "R_PROBE_"), name,
			int64(binary.LittleEndian.Uint64(raw[16:]))))
	}
	return strings.Join(out, "; ")
}

func probeFormsCase(*probeBench) error {
	const place, sym = 0x1003, 0x2005
	code := func(insns ...probeInsn) []byte {
		out := []byte{opNop, opNop, opNop} // so that no field is aligned
		for _, i := range insns {
			out = append(out, i.encode()...)
		}
		return append(out, opRet)
	}
	lea := probeInsn{op: opLea, a: 3}
	call := probeInsn{op: opCall}
	for _, c := range []struct {
		name   string
		text   []byte
		off    uint64
		use    relocUse
		value  uint64
		ok     bool
		covers int
		want   string // without the three nops and the ret
		bad    string
	}{
		{"lea", code(lea), 5, relocUse{rProbePC32, formGiven, -4}, sym, true, 0, "lea r3 r0 4094", ""},
		{"lea of nothing", code(lea), 5, relocUse{rProbePC32, formNothing, -4}, 0, true, 0, "movi r3 r0 0", ""},
		{"add of an address", code(probeInsn{op: opLdp + 2, a: 3}), 5, relocUse{rProbePC32, formNothing, -4}, 0, false, 0, "", "cannot"},
		{"call", code(call), 4, relocUse{rProbePLT32, formGiven, -4}, sym, true, 0, "call r0 r0 4094", ""},
		{"call of nothing", code(call), 4, relocUse{rProbePLT32, formNothing, -4}, 0, true, 0, "nop3 r14 r14 238; nop r0 r0 0; nop r0 r0 0", ""},
		{"slot", code(probeInsn{op: opLdg, a: 2}), 5, relocUse{rProbeGOTPC32, formGiven, -4}, sym, true, 0, "ldg r2 r0 4094", ""},
		{"no slot", code(probeInsn{op: opLdg, a: 2}), 5, relocUse{rProbeGOTPC32, formDirect, -4}, sym, true, 0, "lea r2 r0 4094", ""},
		{"slot of another instruction", code(probeInsn{op: opAddtp, a: 2}), 5, relocUse{rProbeGOTPC32, formDirect, -4}, sym, false, 0, "", "cannot"},
		{"local-exec", code(probeInsn{op: opAddi, a: 5}), 5, relocUse{rProbeTPOff32, formGiven, 2}, ^uint64(0) - 15, true, 0, "addi r5 r0 -14", ""},
		{"initial-exec", code(probeInsn{op: opAddtp, a: 5}), 5, relocUse{rProbeGOTTPOff, formGiven, -4}, sym, true, 0, "addtp r5 r0 4094", ""},
		{"initial-exec to local", code(probeInsn{op: opAddtp, a: 5}), 5, relocUse{rProbeGOTTPOff, formTPLocal, -4}, ^uint64(0) - 15, true, 0, "addi r5 r0 -16", ""},
		{"general", code(probeInsn{op: opTlsgd, a: 1}, call), 5, relocUse{rProbeTLSGD, formGiven, -4}, sym, true, 0, "tlsgd r1 r0 4094; call r0 r0 0", ""},
		{"general to local", code(probeInsn{op: opTlsgd, a: 1}, call), 5, relocUse{rProbeTLSGD, formTPLocal, -4}, ^uint64(0) - 15, true, 1,
			"rdtp r0 r0 0; addi r0 r0 -16; nop3 r14 r14 238", ""},
		{"general to initial", code(probeInsn{op: opTlsgd, a: 1}, call), 5, relocUse{rProbeTLSGD, formTPSlot, -4}, sym, true, 1,
			"rdtp r0 r0 0; addtp r0 r0 4092; nop3 r14 r14 238", ""},
		{"general without its call", code(probeInsn{op: opTlsgd, a: 1}, probeInsn{op: opRdtp}), 5, relocUse{rProbeTLSGD, formTPLocal, -4}, 0, false, 1, "", "cannot"},
		{"short jump", code(probeInsn{op: opJmp8}), 4, relocUse{rProbePC8, formGiven, -1}, place + 1 + 127, true, 0, "jmp r0 r0 127", ""},
		{"short jump too far", code(probeInsn{op: opJmp8}), 4, relocUse{rProbePC8, formGiven, -1}, place + 1 + 128, true, 0, "", "range"},
		{"too far", code(call), 4, relocUse{rProbePLT32, formGiven, -4}, place + 1<<32, true, 0, "", "range"},
	} {
		ok, covers := tgt.link.canApply(c.text, c.off, c.use)
		if ok != c.ok || covers != c.covers && ok {
			return fmt.Errorf("%s: canApply says %v, %d", c.name, ok, covers)
		}
		err := tgt.link.apply(c.text, c.off, c.use, place, c.value)
		var far relocRange
		if c.bad != "" {
			if err == nil || errors.As(err, &far) != (c.bad == "range") {
				return fmt.Errorf("%s: error %v, want one about %q", c.name, err, c.bad)
			}
			continue
		}
		if got := probeText(c.text[3 : len(c.text)-1]); err != nil || got != c.want {
			return fmt.Errorf("%s: %s (%v), want %s", c.name, got, err, c.want)
		}
	}
	return nil
}

func probePLTCase(*probeBench) error {
	const plt, got, n = 0x10003, 0x30008, 3
	shape := tgt.link.plt()
	text := make([]byte, shape.header+n*shape.entry)
	if err := shape.write(text, plt, got, n); err != nil {
		return err
	}
	return checkProbePLT(text, plt, got, func(i int) uint64 { return shape.lazy(plt, i) })
}

// checkProbePLT decodes a PLT: every entry has to jump by its own slot, whose
// first content leads back into it, and to give its number to the header.
func checkProbePLT(text []byte, plt, got uint64, slot func(i int) uint64) error {
	at := func(off uint64) (probeInsn, uint64) {
		i, err := probeDecode(text[min(off, uint64(len(text))):])
		if err != nil {
			return probeInsn{}, 0
		}
		return i, plt + off + uint64(i.size) + uint64(i.n)
	}
	first, one := at(0)
	second, two := at(5)
	if first.op != opPushm || one != got+8 || second.op != opJmpm || two != got+16 {
		return fmt.Errorf("the header of the PLT: %s", probeText(text[:min(10, len(text))]))
	}
	n := (len(text) - probePLTHeader) / probePLTEntry
	if n < 1 || len(text) != probePLTHeader+n*probePLTEntry {
		return fmt.Errorf("a PLT of %d bytes", len(text))
	}
	for i := range n {
		off := uint64(probePLTHeader + probePLTEntry*i)
		jump, to := at(off)
		number, _ := at(off + 5)
		back, head := at(off + 7)
		if jump.op != opJmpm || to != got+probeGOTHeader+8*uint64(i) || number.op != opPushi || number.n != int64(i) || back.op != opJmp || head != plt ||
			slot(i) != plt+off+5 {
			return fmt.Errorf("the entry %d of the PLT: %s, and %#x in the slot", i, probeText(text[off:off+probePLTEntry]), slot(i))
		}
	}
	return nil
}

// ── the front end ─────────────────────────────────────────────────────────

// compiles preprocesses and compiles C to the IR; a wrong _Static_assert is an error.
func (b *probeBench) compiles(src string, args ...string) (*IRProgram, error) {
	if _, err := parseArgs(append([]string{"--target=probe", "-c", "x.c"}, args...)); err != nil {
		return nil, err
	}
	text, err := newPreprocessorStdInc(nil, nil, false).Preprocess(src, "x.c")
	if err != nil {
		return nil, err
	}
	return probeIR(text, "x.c")
}

func (b *probeBench) compile(src string, args ...string) error {
	_, err := b.compiles(src, args...)
	return err
}

func compileCase(name, src string, args ...string) probeCase {
	return probeCase{name, func(b *probeBench) error { return b.compile(src, args...) }}
}

var probeFrontCases = []probeCase{
	compileCase("char is signed", "_Static_assert((char)-1 < 0, \"\");\nint a[(char)200 < 0 ? 1 : -1];\n"),
	compileCase("-funsigned-char", "_Static_assert((char)-1 > 0, \"\");\n", "-funsigned-char"),
	compileCase("__CHAR_UNSIGNED__", "#ifdef __CHAR_UNSIGNED__\n#error it is signed\n#endif\nint x;\n"),
	compileCase("-fsigned-char", "_Static_assert((char)-1 < 0, \"\");\n", "-fsigned-char"),
	compileCase("macros", "#if !__probe__ || __CALL_ABI_PROBE != 7 || defined __aarch64__ || defined __ARM_NEON || defined __probe_turbo__\n#error macros\n#endif\nint x;\n"),
	compileCase("machine option", "#if !__probe_turbo__\n#error macros\n#endif\nint x;\n", "-mturbo"),
	{"machine option refused", func(b *probeBench) error {
		if err := b.compile("int x;", "-march=armv8-a"); err == nil || !strings.Contains(err.Error(), "-march=armv8-a") {
			return fmt.Errorf("-march=armv8-a: %v", err)
		}
		return nil
	}},
	compileCase("header of the target", "#include <probeintrin.h>\nint f(int x) { return PROBE_TWICE(x); }\n"),
	compileCase("no header of another", "#if __has_include(<arm_neon.h>)\n#error it is arm64's\n#endif\nint x;\n"),
	compileCase("function of the target", "int f(int x) { return __probe_twice(x); }\n"),
	compileCase("builtin of the target", "_Static_assert(sizeof(__probe_word) == 2, \"\");\nint f(int x) { return __builtin_probe_twice(x); }\n"),
	compileCase("va_list is a pointer", "_Static_assert(sizeof(__builtin_va_list) == sizeof(void *), \"\");\n"),
	compileCase("va_list is used", "#include <stdarg.h>\nint f(int n, ...) { va_list l; va_start(l, n); va_end(l); return n; }\n"),
	compileCase("alignment of a function", "void f(void);\n_Static_assert(_Alignof(f) == 1, \"\");\n"),
	{"vectors", func(b *probeBench) error {
		const src = "typedef int v __attribute__((vector_size(%d)));\nvoid f(v *a, v *b) { *a = *a %s *b; }\n"
		for _, c := range []struct {
			bytes int
			op    string
			want  string
		}{{32, "+", "probe.vadd4"}, {64, "+", "probe.vadd4 probe.vadd4"}, {16, "+", ""}, {32, "-", ""}} {
			irp, err := b.compiles(fmt.Sprintf(src, c.bytes, c.op))
			if err != nil {
				return err
			}
			var got []string
			for _, q := range irp.Funcs[0].Quads {
				if q.Op == IRSimd {
					got = append(got, q.Extra)
				}
			}
			if strings.Join(got, " ") != c.want {
				return fmt.Errorf("vectors of %d bytes, %s: %q, want %q", c.bytes, c.op, got, c.want)
			}
		}
		return nil
	}},
}

// ── C to an object ────────────────────────────────────────────────────────

func (b *probeBench) c(name, src string, args ...string) error {
	in := b.write(strings.TrimSuffix(name, ".o")+".c", src)
	return b.probe(append(append([]string{"-c"}, args...), in, "-o", b.path(name))...)
}

func (b *probeBench) source(name, src string, args ...string) error {
	return b.probe(append(append([]string{"-c"}, args...), b.write(name, src), "-o", b.path(strings.TrimSuffix(name, filepath.Ext(name))+".o"))...)
}

// checkProbeObject is what every object of the probe has to be.
func checkProbeObject(data []byte) error {
	f, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		return err
	}
	if f.Type != elf.ET_REL || f.Machine != probeMachineID {
		return fmt.Errorf("%v for %v", f.Type, f.Machine)
	}
	syms, err := f.Symbols()
	if err != nil {
		return err
	}
	for _, s := range syms {
		if strings.HasPrefix(s.Name, "$") {
			return fmt.Errorf("the mapping symbol %s", s.Name)
		}
	}
	return nil
}

var probeCodeCases = []probeCase{
	{"C to object", func(b *probeBench) error {
		for _, args := range [][]string{nil, {"-fPIC"}} {
			var paths []string
			p := probeProgram()
			for i := 0; i < len(p); i += 2 {
				if err := b.c(p[i], p[i+1], args...); err != nil {
					return err
				}
				if err := checkProbeObject(b.read(p[i])); err != nil {
					return fmt.Errorf("%s: %w", p[i], err)
				}
				paths = append(paths, b.path(p[i]))
			}
			if err := b.linkAndRun(probeAsGiven, paths, probeExit); err != nil {
				return err
			}
		}
		return nil
	}},
	{"C to object: values", func(b *probeBench) error {
		const src = "extern int far(int);\nstatic int near(int x) { return x; }\nint v;\nint f(int x) { v = far(x); return near(v); }\nint (*p)(int) = far;\n"
		if err := b.c("x.o", src); err != nil {
			return err
		}
		if _, err := b.object("want.o", src); err != nil {
			return err
		}
		got, want := b.read("x.o"), b.read("want.o")
		if a, w := sectionOf(got, ".text"), sectionOf(want, ".text"); !bytes.Equal(a, w) {
			return fmt.Errorf("the code is %s\nwant %s", probeText(a), probeText(w))
		}
		if a, w := relasOf(got, ".text"), relasOf(want, ".text"); a != w || !strings.Contains(w, "PLT32 far-4") {
			return fmt.Errorf("the relocations are %s, want %s", a, w)
		}
		if a := relasOf(got, ".data"); a != "0 64 far+0" {
			return fmt.Errorf("the relocations of the data are %q", a)
		}
		f, err := elf.NewFile(bytes.NewReader(got))
		if err != nil {
			return err
		}
		syms, err := f.Symbols()
		if err != nil {
			return err
		}
		total := uint64(0)
		for _, s := range syms {
			if elf.ST_TYPE(s.Info) == elf.STT_FUNC && s.Section != elf.SHN_UNDEF {
				total += s.Size
			}
		}
		if text := f.Section(".text"); total != text.Size || text.Addralign != 1 {
			return fmt.Errorf("the functions have %d bytes, .text %d aligned to %d", total, text.Size, text.Addralign)
		}
		return nil
	}},
	{"asm of raw bytes", func(b *probeBench) error {
		return all(
			func() error { return b.c("start.o", probeStart) },
			func() error {
				return b.c("main.o", "int main(void) { int x = 7; asm(\".byte 0x91\"); asm(\"\"); return x + 1; }\n")
			},
			func() error { return b.linkAndRun(probeAsGiven, []string{b.path("start.o"), b.path("main.o")}, 8) })
	}},
	{"asm in C", func(b *probeBench) error {
		const src = `
extern int far;
int far = 20;
int main(void) {
	int x = 7, y;
	asm("addi %0, 5" : "+r"(x));                 // 12
	asm("add %0, %1" : "=a"(y) : "r"(x), "0"(x)); // 24
	asm("ld4s %0, %1" : "=r"(x) : "m"(far));     // 20
	asm("addi r%u0, %1" : "+r"(x) : "k"(-3));    // 17
	return x + y;
}
`
		return all(
			func() error { return b.c("start.o", probeStart) },
			func() error { return b.c("main.o", src) },
			func() error {
				if code := sectionOf(b.read("main.o"), ".text"); opsOf(code)[0] != 0 || !bytes.Contains(code, probeInsn{op: opAddi, a: 3, n: 5}.encode()) {
					return fmt.Errorf("the code is %s", probeText(code))
				}
				return b.linkAndRun(probeAsGiven, []string{b.path("start.o"), b.path("main.o")}, 41)
			})
	}},
	{"asm in C refused", func(b *probeBench) error {
		for text, want := range map[string]string{
			`asm("addi %w0, 5" : "+r"(x));`:   "modifier 'w'",
			`asm("addi %0, 5" : "+w"(x));`:    "w",
			`asm("add x0, x0, x1");`:          "register",
			`asm("fmov d0, d1");`:             "unknown instruction",
			`asm("addi r1, 5" : : : "x19");`:  "x19",
			`asm("addi %0, 5" : : "k"(300));`: "",
		} {
			err := b.c("x.o", "int f(int x) { "+text+" return x; }\n")
			if err == nil || !strings.Contains(err.Error(), want) || strings.HasPrefix(err.Error(), "panic") {
				return fmt.Errorf("%s: %v, want %q", text, err, want)
			}
		}
		return nil
	}},
	{"asm goto", func(b *probeBench) error {
		const src = "int main(void) { int x = 1; asm goto(\"jnz %0, %l1\" : : \"r\"(x) : : out); return 3; out: return 9; }\n"
		return all(
			func() error { return b.c("start.o", probeStart) },
			func() error { return b.c("main.o", src) },
			func() error { return b.linkAndRun(probeAsGiven, []string{b.path("start.o"), b.path("main.o")}, 9) })
	}},
}

// ── the assembler ─────────────────────────────────────────────────────────

const probeAsmSource = `
	.text
	.globl	_start
	.type	_start, @function
_start:	call	main
	mov	r1, r0
	sys	0
	.size	_start, .-_start
	.globl	main
main:	push	r6
	movi	r0, 3
	jmp	1f
	.byte	0xff, 0xff, 0xff
1:	jz	r0, 2f
	addi	r0, -1
	ld4s	r2, [r7+0]
	ldp4s	r2, value
	movi	r3, value+4
	ld4s	r3, [r3]
	ldg	r5, value@got
	ld4s	r5, [r5+8]
	add	r2, r3
	add	r2, r5
	stp4	r2, value
	jmp	1b
2:	ldp4s	r0, value
	rdtp	r5
	addi	r5, tls@tpoff
	ld1s	r1, [r5+0]
	add	r0, r1
	pop	r6
	ret
	.data
	.p2align 2
value:	.long	1, 10, 100
	.section .tdata, "awT", @progbits
tls:	.byte	-1
`

const probeAsmExit = 1 + 3*110 - 1

func assembles(name, src string, check func(object []byte) error) probeCase {
	return probeCase{name, func(b *probeBench) error {
		if err := b.source("x.s", src); err != nil {
			return err
		}
		data := b.read("x.o")
		if err := checkProbeObject(data); err != nil {
			return err
		}
		return check(data)
	}}
}

// textIs wants code and relocations.
func textIs(code, relas string) func([]byte) error {
	return func(object []byte) error {
		if got := probeText(sectionOf(object, ".text")); got != code {
			return fmt.Errorf("the code is %s\nwant %s", got, code)
		}
		if got := relasOf(object, ".text"); got != relas {
			return fmt.Errorf("the relocations are %q, want %q", got, relas)
		}
		return nil
	}
}

var probeAsmCases = []probeCase{
	{".s to object", func(b *probeBench) error {
		if err := b.source("x.s", probeAsmSource); err != nil {
			return err
		}
		if err := checkProbeObject(b.read("x.o")); err != nil {
			return err
		}
		return b.linkAndRun(probeRelaxed, []string{b.path("x.o")}, probeAsmExit)
	}},
	{".S to object", func(b *probeBench) error {
		const src = "#ifdef __ARM_NEON\n#error arm\n#endif\n#if __probe__ && __ASSEMBLER__\n#define EXIT(n) movi r1, n; sys 0\n.globl _start\n_start: EXIT(12)\n#endif\n"
		return all(func() error { return b.source("x.S", src) }, func() error { return b.linkAndRun(probeAsGiven, []string{b.path("x.o")}, 12) })
	}},
	assembles("instructions", "movi r1, 5\nmovi r1, 500\nmovi r1, x\nst8 r2, [r3-8]\nret\n", textIs(
		"movi r1 r0 5; movi r1 r0 500; movi r1 r0 0; st8 r2 r3 -8; ret r0 r0 0", "11 32 x+0")),
	assembles("relocations", "call f\nlea r1, v+2\ntlsgd r1, t@tlsgd\ncall __tls_get_addr\naddtp r2, t@gottpoff\naddi r2, t@tpoff\n", textIs(
		"call r0 r0 0; lea r1 r0 0; tlsgd r1 r0 0; call r0 r0 0; addtp r2 r0 0; addi r2 r0 0",
		"1 PLT32 f-4; 7 PC32 v-2; 13 TLSGD t-4; 18 PLT32 __tls_get_addr-4; 24 GOTTPOFF t-4; 30 TPOFF32 t+0")),
	assembles("short and long jumps", "a: jmp b\n.fill 127, 1, 0x91\nb: jmp a\njmp c\n.fill 128, 1, 0x91\nc: ret\n", func(object []byte) error {
		code := sectionOf(object, ".text")
		ops := opsOf(code)
		first, _ := probeDecode(code)
		if ops[opJmp8] != 1 || ops[opJmp] != 2 || first.op != opJmp8 || first.n != 127 || relasOf(object, ".text") != "" {
			return fmt.Errorf("the code is %s", probeText(code))
		}
		return nil
	}),
	assembles("padding", "ret\n.p2align 3\nret\n", textIs("ret r0 r0 0; nop3 r14 r14 238; nop3 r14 r14 238; nop r0 r0 0; ret r0 r0 0", "")),
	assembles("no padding before an instruction", ".byte 0x91\nret\n.byte 0x91, 0x91\nret\n", textIs(
		"nop r0 r0 0; ret r0 r0 0; nop r0 r0 0; nop r0 r0 0; ret r0 r0 0", "")),
	assembles("directives of the target", ".word 0x9191\n.insn 0x01, 0x91\n", textIs("nop r0 r0 0; nop r0 r0 0; ret r0 r0 0; nop r0 r0 0", "")),
	assembles("data", ".data\n.byte 1\n.quad x+1\n.long x-.\n.reloc ., R_PROBE_32, y\n.long 0\n", func(object []byte) error {
		if got := relasOf(object, ".data"); got != "1 64 x+1; 9 PC32 x+0; 13 32 y+0" {
			return fmt.Errorf("the relocations are %q", got)
		}
		return nil
	}),
	assembles("unwinding", "f: .cfi_startproc\npush r6\n.cfi_def_cfa_offset 16\n.cfi_offset r6, -16\nret\n.cfi_endproc\n", func(object []byte) error {
		// Version 1, "zR", code and data by 1 and 8, the return address in column
		// 8, addresses by distance; then: the CFA is r7+8, the return address there.
		cie := []byte{1, 'z', 'R', 0, 1, 0x78, 8, 1, 0x1b, 0x0c, 7, 8, 0x88, 1}
		// Two bytes on: the offset 16, r6 at -16.
		fde := []byte{0x42, 0x0e, 16, 0x86, 2}
		frame := sectionOf(object, ".eh_frame")
		if !bytes.Contains(frame, cie) || !bytes.Contains(frame, fde) {
			return fmt.Errorf(".eh_frame is % x", frame)
		}
		if got := relasOf(object, ".eh_frame"); !strings.Contains(got, " PC32 .text+0") {
			return fmt.Errorf("the relocations are %q", got)
		}
		return nil
	}),
	{"directives of arm64", func(b *probeBench) error {
		for _, text := range []string{".inst 0xd503201f", ".arch armv8-a", ".tlsdesccall f", ".xword 1", ".req r1", "adrp x0, f", "nop3 r0"} {
			err := b.source("x.s", text+"\n")
			if err == nil || strings.HasPrefix(err.Error(), "panic") {
				return fmt.Errorf("%s: %v", text, err)
			}
		}
		return nil
	}},
}

// ── the linker ────────────────────────────────────────────────────────────

func runs(want int64, paths ...string) error {
	m, err := runProbe(paths...)
	return exits(m, err, want)
}

// archive makes one of some of the files.
func (b *probeBench) archive(members ...string) error {
	os.Remove(b.path("lib.a"))
	return archiveCreate(b.path("lib.a"), members)
}

// program compiles the program of several files, the last one into lib.a.
func (b *probeBench) program(args ...string) ([]string, error) {
	paths, err := b.objects(args, append(probeProgram(), "unused.o", "extern int undefined;\nint unused(void) { return undefined; }\n")...)
	if err != nil {
		return nil, err
	}
	return append(paths[:3:3], b.path("lib.a")), b.archive(paths[4], paths[3])
}

// static links a program in every way that has no loader.
func (b *probeBench) static(options ...string) error {
	for _, args := range [][]string{nil, {"-fPIC"}} {
		in, err := b.program(args...)
		if err != nil {
			return err
		}
		for _, musl := range [][]string{nil, {"-musl"}} {
			out := b.path("prog")
			if err := b.probe(slices.Concat(musl, options, []string{"-static", "-nostdlib", "-o", out}, in)...); err != nil {
				return fmt.Errorf("%q: %w", args, err)
			}
			if err := runs(probeExit, out); err != nil {
				return fmt.Errorf("%q: %w", args, err)
			}
		}
	}
	return nil
}

// dynamic makes the library and the program for it.
func (b *probeBench) dynamic(compile, link []string) (*probeMachine, error) {
	lib, err := b.objects([]string{"-fPIC"}, "lib.o", probeLibrary)
	if err != nil {
		return nil, err
	}
	so, prog := b.path("libprobe.so"), b.path("prog")
	if err := b.probe("-musl", "-nostdlib", "-shared", "-Wl,-soname,libprobe.so", "-o", so, lib[0]); err != nil {
		return nil, fmt.Errorf("the library: %w", err)
	}
	if err := checkProbeDynamic(so); err != nil {
		return nil, fmt.Errorf("the library: %w", err)
	}
	in, err := b.objects(compile, "start.o", probeStart, "user.o", probeUser)
	if err != nil {
		return nil, err
	}
	// __tls_get_addr is in the C library, which is not here.
	options := []string{"-musl", "-nostdlib", "-Wl,--allow-shlib-undefined", "-o", prog}
	if err := b.probe(slices.Concat(options, link, in, []string{so})...); err != nil {
		return nil, fmt.Errorf("the program: %w", err)
	}
	if err := checkProbeDynamic(prog); err != nil {
		return nil, fmt.Errorf("the program: %w", err)
	}
	f, err := elf.Open(prog)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if s := f.Section(".interp"); s == nil {
		return nil, errors.New("the program names no loader")
	} else if data, _ := s.Data(); string(data) != tgt.link.loader()+"\x00" {
		return nil, fmt.Errorf("the loader is %q", data)
	}
	m, err := runProbe(prog, so)
	return m, exits(m, err, probeUserExit)
}

// checkProbeDynamic reads what a loader does not look at: that the PLT, its
// slots and its relocations go together, and where the GOT begins.
func checkProbeDynamic(path string) error {
	f, err := elf.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	for _, p := range f.Progs {
		if p.Type == elf.PT_LOAD && p.Align != tgt.maxPage {
			return fmt.Errorf("a segment is aligned to %#x", p.Align)
		}
	}
	plt, got, rela := f.Section(".plt"), f.Section(".got.plt"), f.Section(".rela.plt")
	if plt == nil || got == nil || rela == nil {
		return fmt.Errorf("no PLT")
	}
	text, _ := plt.Data()
	slots, _ := got.Data()
	relas, _ := rela.Data()
	n := len(relas) / 24
	if len(text) != probePLTHeader+n*probePLTEntry || len(slots) != probeGOTHeader+8*n {
		return fmt.Errorf("%d relocations, and %d bytes of PLT and %d of slots", n, len(text), len(slots))
	}
	word := func(data []byte, at int) uint64 { return binary.LittleEndian.Uint64(data[at:]) }
	if err := checkProbePLT(text, plt.Addr, got.Addr, func(i int) uint64 { return word(slots, probeGOTHeader+8*i) }); err != nil {
		return err
	}
	for i := range n {
		if at, typ := word(relas, 24*i), uint32(word(relas, 24*i+8)); at != got.Addr+probeGOTHeader+8*uint64(i) || typ != rProbeJumpSlot {
			return fmt.Errorf("the relocation %d of the PLT is %s at %#x", i, tgt.link.relocName(typ), at)
		}
	}
	if dyn := f.Section(".dynamic"); word(slots, 0) != dyn.Addr {
		return fmt.Errorf(".got.plt begins with %#x, and the dynamic section is at %#x", word(slots, 0), dyn.Addr)
	}
	return nil
}

var probeLinkCases = []probeCase{
	{"static link", func(b *probeBench) error { return b.static() }},
	{"static link, sections collected", func(b *probeBench) error { return b.static("-Wl,--gc-sections") }},
	{"default runtime", func(b *probeBench) error {
		in, err := b.program()
		if err != nil {
			return err
		}
		if err := b.probe(append([]string{"-nodefaultlibs", "-o", b.path("prog")}, in[1:]...)...); err != nil {
			return err
		}
		m, err := runProbe(b.path("prog"))
		if err := exits(m, err, probeExit); err != nil {
			return err
		}
		tls := m.mods[0].tls
		if off := tgt.link.tpOffset(tls.Vaddr, tls.Memsz, tls.Align); m.tp != tls.Vaddr-off {
			return fmt.Errorf("the thread pointer is %#x, and the segment is %#x to %#x", m.tp, tls.Vaddr, tls.Vaddr+tls.Memsz)
		}
		return nil
	}},
	{"runtime of musl", func(b *probeBench) error {
		// Its start-up code in C, which gets the stack and no dynamic section.
		in, err := b.objects(nil, "crt.o", "int main(void);\nvoid __probe_exit(int);\nvoid _start_c(long *sp, void *dyn) { if (dyn) __probe_exit(1); __probe_exit(main()); }\n",
			"main.o", "int main(void) { return 6; }\n")
		if err != nil {
			return err
		}
		if err := b.probe(append([]string{"-musl", "-static", "-nostdlib", "-o", b.path("prog"), "-Wl,-e,_start"}, in...)...); err != nil {
			return err
		}
		return runs(6, b.path("prog"))
	}},
	{"shared library", func(b *probeBench) error {
		in, err := b.objects([]string{"-fPIC"}, "lib.o", probeLibrary)
		if err != nil {
			return err
		}
		so := b.path("libprobe.so")
		if err := b.probe("-musl", "-nostdlib", "-shared", "-o", so, in[0]); err != nil {
			return err
		}
		if err := checkProbeDynamic(so); err != nil {
			return err
		}
		m := newProbeMachine()
		if _, err := m.load(so, 3<<28); err != nil {
			return err
		}
		if err := m.link(); err != nil {
			return err
		}
		for i, want := range []uint64{40 + 3 + 8, 40 + 3 + 9} {
			if got, err := m.call(m.address("lib_run")); err != nil || got != want {
				return fmt.Errorf("call %d of lib_run: %d, %v, want %d", i, got, err, want)
			}
		}
		if got, err := m.call(m.address("lib_add"), 1, 1<<32-3); err != nil || int32(got) != -2 {
			return fmt.Errorf("lib_add: %d, %v", got, err)
		}
		if !slices.Equal(m.bound, []string{"__tls_get_addr", "lib_add"}) {
			return fmt.Errorf("bound at a call: %q", m.bound)
		}
		return nil
	}},
	{"dynamic executable", func(b *probeBench) error {
		m, err := b.dynamic(nil, nil)
		if err != nil {
			return err
		}
		// Each file has its own slot for lib_add. The library calls __tls_get_addr,
		// and the program needs no such call.
		slices.Sort(m.bound)
		if want := []string{"__tls_get_addr", "lib_add", "lib_add", "lib_pointer", "lib_run", "lib_where"}; !slices.Equal(m.bound, want) {
			return fmt.Errorf("bound at a call: %q, want %q", m.bound, want)
		}
		return nil
	}},
	{"dynamic executable, bound at once", func(b *probeBench) error {
		m, err := b.dynamic(nil, []string{"-Wl,-z,now"})
		// The library was linked without that option.
		if want := []string{"__tls_get_addr", "lib_add"}; err == nil && !slices.Equal(m.bound, want) {
			err = fmt.Errorf("bound at a call: %q, want %q", m.bound, want)
		}
		return err
	}},
	{"position-independent executable", func(b *probeBench) error {
		_, err := b.dynamic([]string{"-fPIE"}, []string{"-pie"})
		return err
	}},
	{"relocatable link", func(b *probeBench) error {
		in, err := b.program()
		if err != nil {
			return err
		}
		if err := b.probe(append([]string{"-r", "-nostdlib", "-o", b.path("all.o")}, in...)...); err != nil {
			return err
		}
		if err := checkProbeObject(b.read("all.o")); err != nil {
			return err
		}
		return b.linkAndRun(probeRelaxed, []string{b.path("all.o")}, probeExit)
	}},
}

// ── all of it, and what must not go together ──────────────────────────────

// probeMainArgs has the arguments of a process that is to be gaston itself.
const probeMainArgs = "GASTON_PROBE_ARGS"

// TestProbeMain is main in a process of its own, for the case below.
func TestProbeMain(t *testing.T) {
	args := os.Getenv(probeMainArgs)
	if args == "" {
		t.Skip("only for a case of TestProbe")
	}
	withProbe(func() {
		os.Args = append([]string{"gaston"}, strings.Split(args, "\n")...)
		main()
	})
}

var probeMixedCases = []probeCase{
	{"main itself", func(b *probeBench) error {
		in, err := b.objects(nil, probeProgram()...)
		if err != nil {
			return err
		}
		run := func(args ...string) (string, error) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestProbeMain$")
			cmd.Env = append(os.Environ(), probeMainArgs+"="+strings.Join(args, "\n"))
			out, err := cmd.CombinedOutput()
			return string(out), err
		}
		out := b.path("all.o")
		if said, err := run(append([]string{"--target=probe", "-r", "-nostdlib", "-o", out}, in...)...); err != nil {
			return fmt.Errorf("%w: %s", err, said)
		}
		if said, err := run(append([]string{"-r", "-nostdlib", "-o", b.path("no.o")}, in...)...); err == nil || !strings.Contains(said, "is for another machine") {
			return fmt.Errorf("without the option: %v: %s", err, said)
		}
		return b.linkAndRun(probeAsGiven, []string{out}, probeExit)
	}},
	{"from sources to a program", func(b *probeBench) error {
		args := []string{"-static", "-nostdlib", "-o", b.path("prog"), b.write("x.s", probeAsmSource), b.write("y.S", "ret\n"), b.write("z.c", "int z(void) { return 1; }\n")}
		if err := b.probe(args...); err != nil {
			return err
		}
		return runs(probeAsmExit, b.path("prog"))
	}},
	{"objects of another machine", func(b *probeBench) error {
		const src = "int f(void) { return 1; }\nint _start(void) { return f(); }\n"
		if _, err := b.object("probe.o", src, "-fPIC"); err != nil {
			return err
		}
		c := b.write("arm.c", src)
		if err := b.gaston("-c", "-fPIC", c, "-o", b.path("arm.o")); err != nil {
			return err
		}
		if err := b.gaston("-musl", "-nostdlib", "-shared", b.path("arm.o"), "-o", b.path("libarm.so")); err != nil {
			return err
		}
		// A library of the probe needs its linker, so this one is of arm64 but for
		// its machine.
		so := b.read("libarm.so")
		binary.LittleEndian.PutUint16(so[18:], uint16(probeMachineID))
		b.write("libprobe.so", string(so))
		for _, c := range []struct{ target, own, other string }{{"probe", "probe", "arm"}, {"aarch64", "arm", "probe"}} {
			own, other := b.path(c.own+".o"), b.path(c.other+".o")
			if err := b.archive(other); err != nil {
				return err
			}
			user := "int f(void);\nint _start(void) { return f(); }\n"
			undefined := b.path("user.o")
			if c.target == "probe" {
				if _, err := b.object("user.o", user); err != nil {
					return err
				}
			} else if err := b.gaston("-c", b.write("user.c", user), "-o", undefined); err != nil {
				return err
			}
			for _, args := range [][]string{
				{"-static", "-nostdlib", other},
				{"-static", "-nostdlib", own, other},
				{"-static", "-nostdlib", undefined, b.path("lib.a")},
				{"-r", "-nostdlib", own, other},
				{"-r", "-nostdlib", undefined, b.path("lib.a")},
				{"-musl", "-nostdlib", "-shared", own, other},
				{"-musl", "-nostdlib", undefined, b.path("lib" + c.other + ".so")},
			} {
				err := b.gaston(slices.Concat([]string{"--target=" + c.target, "-o", b.path("out")}, args)...)
				if err == nil || !strings.Contains(err.Error(), "is for another machine") {
					return fmt.Errorf("--target=%s %q: %v", c.target, args, err)
				}
				if _, err := os.Stat(b.path("out")); err == nil {
					return fmt.Errorf("--target=%s %q: there is an output", c.target, args)
				}
			}
		}
		return nil
	}},
}
