// target.go — what the rest of gaston may know about the machine that it
// compiles for. Each of the four parts of a target answers one part of gaston:
// the object writer (codeArch), the assembler (asmArch), the linker (linkArch)
// and the C front end (frontArch).
//
// The rules, which design/multiarch-plan.md explains:
//
//   - An offset in code is in bytes.
//   - A relocation type is a number that only the target understands. Who needs
//     to know what one means asks linkArch.classify.
//   - Policy is not the target's: which symbol is preempted, what gets a slot of
//     the GOT, an entry of the PLT or a copy, in which order symbols and
//     sections come. The target has encodings, numbers and shapes.
//   - No interface goes below a function of C, a routine of the linker or one
//     instruction of the assembler.
//
// boundary_test.go holds the rest of gaston to this file, and boundary_list_test.go
// has what does not go through it yet.
package main

import (
	"debug/elf"
	"fmt"
	"io"

	"gaston/internal/muslsrc"
)

// target is a processor and its backends. Linux is the default system.
type target struct {
	stack      stackLayout
	apple      *appleArch // nil if the processor has no Apple backend
	name       string     // the first part of its triples: "aarch64"
	title      string     // for people: "AArch64"
	machine    elf.Machine
	emulations []string // the names that -m of the linker takes, the usual one first
	codeAlign  uint64   // the alignment of an instruction, and the least of code
	// personality4: .eh_frame_hdr is left out if the address of a personality
	// routine has another size than 4 bytes, as it always was for arm64.
	personality4 bool
	// staticPage is what the segments of an executable without a loader are
	// aligned to, if it is not maxPage.
	staticPage uint64
	maxPage    uint64 // the size of the largest page that a kernel of the machine has
	// sectionTypes are types of the machine for sections with bytes, by the names
	// that the assembler has for them: "unwind" of x86-64, for .eh_frame.
	sectionTypes map[string]elf.SectionType
	mapping      bool // $x and $d say in objects where code and data begin
	facts        typeFacts
	code         codeArch
	asm          asmArch
	syntax       asmSyntax
	link         linkArch
	front        frontArch
}

// typeFacts are what the ABI says about the types of C, as far as it is not
// the same for every 64-bit Linux.
type typeFacts struct {
	charSigned bool // plain char; -fsigned-char and -funsigned-char change it in tgt
	charFixed  bool // gaston refuses those options where they would change it
	// wcharSigned is about wchar_t, which has 32 bits: int, or unsigned int.
	wcharSigned bool
	// quad: long double is binary128 in the C library of -musl. Without it, and
	// without -musl, it has the format of double in 16 bytes: the front end has
	// no other format, so a target with the 80 bits of the x87 has to add one.
	quad bool
	// halfTypes are the floating types of 16 bits that the compiler has without
	// a header: TypeFP16, TypeFloat16, TypeBF16.
	halfTypes []TypeKind
	// suffixes are further suffixes of floating constants, in lower case, with
	// the type of such a constant, as "q" of x86-64: gaston has those of
	// halfTypes, and "f" and "l", for every target.
	suffixes map[string]TypeKind
	// unnamedBits: the type of a bit-field without a name counts for the
	// alignment of its structure too (gcc's TARGET_ALIGN_ANON_BITFIELD).
	unnamedBits bool
	// argWords: the unnamed integer arguments of a variadic function lie one after
	// the other, in words of 8 bytes, those that came in registers too. __va_start
	// returns the address of the first (IRVAStart), and va_arg walks from there.
	// Without it there is no __va_start.
	argWords bool
	// vectorModes are the sizes of vectors, in bytes, that gcc has a machine mode
	// for: __attribute__((mode(V4SI))).
	vectorModes []int
	// vectorTag begins the tags of the vector types that targetBuiltins has, ""
	// without any. No identifier can begin with it, and messages show it.
	vectorTag string
}

// targets are those that --target= can name; the first is the default.
var targets = []*target{arm64Target}

// tgt is the target of this run. It is nil only before main starts.
var tgt *target

func init() { tgt = targets[0] }

// triple is what -dumpmachine says. The C library is part of it.
func (t *target) triple(musl bool) string {
	if musl {
		return t.name + "-linux-musl"
	}
	return t.name + "-linux-gnu"
}

// matchesArch accepts either spelling in a target triple.
func (t *target) matchesArch(name string) bool {
	return name == t.name || t.apple != nil && name == t.apple.name
}

// checkMachine refuses a file that is for another machine.
func (t *target) checkMachine(path string, f *elf.File) error {
	if f.Machine != t.machine || f.Class != elf.ELFCLASS64 || f.Data != elf.ELFDATA2LSB {
		return fmt.Errorf("linker: %s is for another machine (%v, %v, %v)", path, f.Machine, f.Class, f.Data)
	}
	return nil
}

// ── code ──────────────────────────────────────────────────────────────────

// codeArch is the code generator: IR goes in, and bytes with their symbols and
// relocations come out.
type codeArch interface {
	// genCode generates the functions of one section.
	genCode(in *codeInput) (*codeResult, error)
	// checkText returns why genText cannot print a program, if it cannot, and
	// genText prints it in the syntax of Go's assembler (-asm).
	checkText(irp *IRProgram) error
	genText(irp *IRProgram, w io.Writer) error
	// vectorText is the text of the IRSimd that does an operator on vectors of
	// bytes bytes, with elements of the type elem. It does width bytes at a time,
	// a part of bytes. "" says that there is none, and the front end takes the
	// elements one by one. op is an operator of C on two vectors, "unary -",
	// "unary ~", or "splat" for copies of one element. Only the target reads the
	// text; where it finds the operands is what IRSimd says.
	vectorText(op string, elem TypeKind, bytes int) (text string, width int)
}

// codeInput is the code of one section.
type codeInput struct {
	tables *codeTables // shared by all sections of this translation unit
	irp    *IRProgram
	funcs  []*IRFunc
	// local has the functions that a call reaches without a relocation: they
	// are in this section, and no other definition can take their place.
	local map[string]bool
	// refs decides how the code gets at a symbol (pic.go). The sequence, its
	// relocations and what a linker may make of them are the target's.
	refs *symbolRefs
	unit *asmUnit // the asm of the file, nil if there is none
	// record asks for codeResult.funcs, which a debugger and an unwinder need.
	record bool
}

// codeResult is the code of one section, or that of one routine of the linker.
type codeResult struct {
	labelOrder []string // definition order for linker-provided symbols
	text       []byte
	align      uint64
	// labels has the functions by funcLabel and the labels whose address C can
	// take by codeLabel; ends has the end of each function by funcLabel.
	labels, ends map[string]uint64
	// used has the variables that the code refers to. One that is only declared
	// gets a symbol for that reason alone.
	used map[string]bool
	// refs are in the order of their offsets. The order of the symbols that the
	// object writer makes for them follows from it.
	refs []codeRef
	// funcs are the functions in the order of their code, if codeInput.record asks
	// for them.
	funcs []codeFunc
}

// codeRef is a relocation, against a symbol of C.
type codeRef struct {
	off    uint64 // of the relocated field, which need not be aligned
	rtype  uint32
	addend int64
	kind   refKind
	name   string
}

// refKind is what a codeRef names. It says in which table to look for the
// symbol, and what to make if there is none.
type refKind int

const (
	refString refKind = iota // a string literal, by its label
	refVar                   // a variable
	refFunc                  // a function whose address is taken
	refCall                  // a function that is called
	refThread                // a thread-local variable
	refSlot                  // of a routine: the GOT slot with the address of a symbol
)

// ── the assembler ─────────────────────────────────────────────────────────

// asmArch is what the assembler has to know about instructions. Sections,
// symbols, expressions, macros and conditions are not its business.
type asmArch interface {
	// instruction reads the operands of the instruction name, which is at the
	// place at of the statement. Without an instruction and an error it has read
	// a statement that is none. Where the statement begins with a brace the name
	// is all up to the other one, "{evex}", and what follows is left to read.
	instruction(s *asmScanner, at int, name string) (asmInsn, *asmError)
	// predefined are the macros that a source preprocessed for the assembler has
	// as 1 where C has not defined them.
	predefined() []string
	// directives are those that only this target has, or has in its own way.
	directives() map[string]asmDirective
	// dataReloc is the relocation for a value of size bytes in data: the address
	// of a symbol or, with pcrel, its distance from there; false if none is.
	dataReloc(size int, pcrel bool) (uint32, bool)
	// relocNamed is the type with the name that .reloc has for it.
	relocNamed(name string) (uint32, bool)
	// nops is what fills n bytes of code from an address on.
	nops(from uint64, n int) []byte
	cfi() *cfiFacts
	operands() asmOperandRules
}

// asmSyntax is where the text of the assembler is not the same for every
// machine in GNU as. Everywhere /* */ is a comment, and so is a line from a "#"
// at the start of a statement on.
type asmSyntax struct {
	// comment has the characters that begin a comment, up to the end of the
	// line, wherever they are, and statementComment those that do so only at the
	// start of a statement. slashes: "//" is one too, anywhere.
	comment          string
	statementComment string
	slashes          bool
	// alignBytes: the operand of .align is a number of bytes, not its logarithm.
	alignBytes bool
	// absolute: a number as the place that an instruction goes to is an address,
	// so that a relocation stays in the object. Without it the number is the
	// distance.
	absolute bool
	// operator is the relocation for a value of size bytes in data whose symbol
	// has an operator behind it, or with pcrel for its distance from there: "plt"
	// of f@plt, in lower case. Without the function there are no operators. An
	// instruction reads its operands with asmScanner.operated, and asks nobody.
	operator func(name string, size int, pcrel bool) (uint32, bool)
	// alternatives: the template of an asm statement with operands can have text
	// for each dialect, "{att|intel}", of which gaston takes the first, and "%{",
	// "%|" and "%}" for the characters.
	alternatives bool
	// options are those of -Wa that say what gaston does in any case. One that
	// ends in "=" has any value.
	options []string
}

// asmInsn is an instruction that has been read.
type asmInsn interface {
	// pending reports whether an operand has a value that is not known yet, and
	// resolve looks for it at the end of the file. An error is one that the
	// assembler reports only where an instruction may stand. resolve may be called
	// again after places have changed, and then finds the new values.
	pending() (bool, *asmError)
	resolve() *asmError
	// sizes are the lengths that the instruction can have, the shortest first.
	// With more than one the assembler takes the shortest whose relocations
	// reach, which it learns from linkArch.apply when it lays the section out,
	// and the longest if one of them stays in the object. A form that does not
	// take the operands for another reason is not among them.
	sizes() []int
	// encode encodes it in size bytes. The offset of each relocation is from the
	// start of the instruction.
	encode(size int) ([]byte, []asmFix, *asmError)
}

// asmFix is a relocation of an instruction.
type asmFix struct {
	operator string // spelling needed for Mach-O relocations
	off      int
	rtype    uint32
	val      asmValue // with the addend that the ABI wants, such as the -4 of x86-64
}

// cfiFacts are what .cfi_* needs to know (DWARF).
type cfiFacts struct {
	codeAlign int64  // the unit in which the tables count code
	dataAlign int64  // and that of the places of registers
	column    int64  // the return address
	cfaReg    int64  // where a function starts, the CFA is this register
	cfaOffset int64  // plus so much, and
	start     []byte // what else the common entry says about it
	// frameReg has the address that a function of C counts the places of its
	// variables from (funcDebug).
	frameReg int
	// register is the number of the register that a word of the source names.
	register func(s *asmScanner, word string) (int64, bool)
}

// asmOperandRules are what an asm statement of C may ask for.
type asmOperandRules interface {
	// constraintLetter adds what a machine-specific letter allows, or sets other.
	constraintLetter(a *asmAlt, ch byte)
	// fits reports whether a constant is what the letter of a constraint takes.
	fits(letter rune, v int64) bool
	// text writes an operand that is in its place into the template. The label
	// of an asm goto is one of the kind asmJump, with the modifier l.
	text(p asmPlace, modifier byte) (string, bool)
	// register is the number of a register that an operand can be in; one of the
	// vector registers has vectorBase added. reserved reports whether the name
	// is that of another one, such as the stack pointer.
	register(name string) (int, bool)
	reserved(name string) bool
	// special returns the frame pointer, which no asm may change, and the register
	// that holds the static chain (or platform register reserved from asm) when a
	// nested function is called.
	special() (frame, chain int)
	// bindable reports whether an operand can be a variable that the program has
	// bound to a general register.
	bindable(reg int) bool
	// choice are the registers that the compiler may choose, in that order,
	// both without vectorBase.
	choice() (general, vector []int)
	// preserved reports whether a function keeps the register for its caller.
	preserved(reg int) bool
}

// vectorBase is the number of the first vector register where they are numbered
// together with the general ones.
const vectorBase = 32

// ── the linker ────────────────────────────────────────────────────────────

// linkArch is what the linker has to know.
type linkArch interface {
	// classify says what a relocation type means, and relocName its name.
	classify(rtype uint32) relocInfo
	relocName(rtype uint32) string
	// debugReloc is classify for a section that only a debugger reads, and no
	// program loads: it can have types there that the linker takes nowhere else.
	// All are plain: relocAbs, relocPC or relocDTPOff.
	debugReloc(rtype uint32) relocInfo
	// canApply reports whether the relocation at text[off:] can be applied in a
	// form. The linker asks once, before it lays the output out, about a form
	// that it would like: what then has no GOT slot gets none. It remembers the
	// answer, since the code that apply has changed can give another one.
	//
	// covers is how many of the relocations that follow in the section are done
	// with this one. The linker then neither looks at their symbols nor applies
	// them: the call of __tls_get_addr goes with the R_X86_64_TLSGD before it.
	canApply(text []byte, off uint64, use relocUse) (ok bool, covers int)
	// apply applies it, and what it covers. place is the address of text[off].
	// What sym is depends on the class and the form; the addend is not in it.
	// Bytes before off may change as well. A value that does not fit into a
	// plain field is a relocRange.
	apply(text []byte, off uint64, use relocUse, place, sym uint64) error
	// dyn are the relocations that the loader applies.
	dyn() *dynRelocs
	plt() *pltShape
	// tpOffset is the distance from the thread pointer to a thread's copy of the
	// TLS segment of the executable, which is linked at vaddr. It is negative,
	// in two's complement, where the thread pointer is behind the segment.
	tpOffset(vaddr, size, align uint64) uint64
	// loader is the path of musl's loader.
	loader() string
	// routines are the ones of a set that the linker can add to a program.
	routines(set routineSet) []linkRoutine
	// repairOption takes the option of the linker "--name" or "--name=value" if
	// it is one about the faults of processors; known is false for all others.
	repairOption(name, value string) (mode repairMode, known bool, err error)
	// room is the space that repair needs behind the code, which has its
	// addresses but not its relocations. repair then goes round the faults of
	// processors, with the space from the offset spare on.
	// It returns the length of the text with what it used of that.
	room(text []byte, base uint64, objs []*objFile, mode repairMode) uint64
	repair(text []byte, base uint64, objs []*objFile, spare uint64, mode repairMode) (uint64, error)
}

// repairMode is what the options say about the faults of processors. Its values
// are the target's; 0 is what is done without an option.
type repairMode int

// relocUse is a relocation as the linker has decided to apply it.
type relocUse struct {
	rtype  uint32
	form   linkForm
	addend int64
}

// relocRange is the error for a distance that does not fit.
type relocRange int64

func (d relocRange) Error() string {
	return fmt.Sprintf("the distance is out of range (%d bytes)", int64(d))
}

// relocInfo is what a relocation type means to the assembler and the linker.
type relocInfo struct {
	class relocClass
	size  uint64 // of the field, or of the instruction that has it
	align uint64 // what its offset must be a multiple of
	// plain: the field is a number of size bytes and nothing else, which who
	// knows the value can write. Data has only these.
	plain bool
	// near: the assembler can apply it to a place in the same section.
	near bool
	// thread: the symbol has to be thread-local. This and mark are known for the
	// types of class relocUnknown too, which the assembler can write.
	thread bool
	// mark: it marks an instruction for the linker. No byte is relocated, and a
	// symbol does not become thread-local by it.
	mark bool
	// code: the linker takes it in code. It takes the plain ones in data.
	code bool
	// slotAddend: the addend is of the field, and not of the symbol whose slot
	// the relocation wants. The assembler then keeps the symbol, and the linker
	// takes every addend. Without it an addend is part of what the slot is for,
	// which the linker refuses.
	slotAddend bool
}

// relocClass is what goes into the place. S is the address of the symbol, A the
// addend, P the place. As given, sym of apply is S for the classes down to
// relocBranch, the address of the slot or the descriptor, or the distance.
type relocClass int

const (
	relocUnknown relocClass = iota // not one that the linker applies
	relocAbs                       // S + A
	relocAbsPart                   // bits of S + A that no relocation of the loader can replace
	relocPC                        // S + A - P, perhaps in pages, or the low bits that go with that
	relocCall                      // the same for a call or a jump, which may go to the PLT
	relocBranch                    // the same for a conditional branch
	relocGOT                       // the slot of the GOT that has S
	relocGOTBase                   // the distance of that slot from the GOT, which is place for apply
	relocTPLocal                   // the distance of S from the thread pointer
	relocTPSlot                    // the slot of the GOT that has that distance
	relocTLSDesc                   // the descriptor of S in the GOT, or the call through it
	relocTLSGD                     // two slots with the module of S and its offset there, for __tls_get_addr
	relocTLSLD                     // two slots with this module and 0, one pair for the whole output
	relocDTPOff                    // the offset of S in the TLS segment of its module
)

// direct reports whether S itself is in the code, or its distance.
func (c relocClass) direct() bool { return c == relocAbs || c == relocAbsPart || c == relocPC }

// linkForm is how a relocation is applied: as its type says, or with the
// instructions changed since more is known about the symbol. sym is what the
// form says, whatever the class. Of an undefined weak thread-local symbol sym
// and the addend are 0.
type linkForm int

const (
	formGiven  linkForm = iota // sym is what the class names
	formDirect                 // of relocGOT: sym is S, whose address is computed and not loaded
	// formTPLocal is of the thread-local classes: sym is the distance of S from
	// the thread pointer, and for relocTLSLD that of the segment. relocDTPOff
	// has it if all relocTLSLD of the section have it.
	formTPLocal
	formTPSlot  // of relocTLSDesc and relocTLSGD: sym is the slot that has that distance
	formNothing // the symbol is weak and undefined: a call does nothing, an address is 0
)

// dynRelocs are the types that the loader applies.
type dynRelocs struct {
	abs      uint32 // the address of a symbol, in data
	globDat  uint32 // the same in the GOT
	jumpSlot uint32 // the same for the PLT
	relative uint32 // an address of the module itself
	copy     uint32
	tpOffset uint32 // the distance from the thread pointer
	tlsDesc  uint32 // the descriptor of a thread-local object, two words; 0 if there is none
	dtpMod   uint32 // the module of one
	dtpOff   uint32 // its offset in the TLS segment of the module
}

// pltShape is the procedure linkage table. The entries follow the header.
type pltShape struct {
	header, entry uint64 // sizes
	gotHeader     uint64 // the size of what .got.plt begins with
	// baseInPLT: _GLOBAL_OFFSET_TABLE_, where the address of the dynamic section
	// is, is the start of .got.plt if there is one, and not that of .got.
	baseInPLT bool
	// write writes a table with n entries, which is at the address plt; that of
	// .got.plt is got. lazy is the first content of the slot of entry i.
	write func(text []byte, plt, got uint64, n int) error
	lazy  func(plt uint64, i int) uint64
}

// routineSet is a purpose that the linker needs routines for.
type routineSet int

const (
	routinesDefault routineSet = iota // the runtime of a program without -musl
	routinesMusl                      // what musl has in assembly
	routinesLoader                    // and in its shared library only
	routinesHelpers                   // what a compiler calls: atomics, long double, __clear_cache
)

// routineNeeds is what the entry point of the output has to do besides calling
// main.
type routineNeeds struct {
	noStart bool // nothing starts the program there, and main need not exist (-nostartfiles)
	threads bool // point the thread pointer at the TLS segment (routinesDefault)
	environ bool // store the environment in environ (routinesDefault)
	flag    bool // set the flag of the routines that have one
	dynamic bool // pass on the address of the dynamic section
}

// linkRoutine is a routine that the linker adds where an object refers to it
// and none defines it. The choice is the linker's.
//
// Besides functions a routine refers to variables (refVar) that no object has
// and the linker supplies: sbrkGlobalName, tpGlobalName, "_DYNAMIC", the bounds
// of pointerArraySections such as "__init_array_start", its flag, and with
// routineNeeds.environ the program's "environ".
type linkRoutine struct {
	// noMain names the fallback for main when the entry point is unused.
	noMain string
	// start supplies the entry sequence for a program using the dynamic loader,
	// thread storage or a processor feature flag. Only an entry has one.
	start func(routineNeeds) (*codeResult, error)

	name    string
	aliases []string // further names of its first byte
	inner   []string // labels within that C code refers to
	refs    []string // functions that it calls, which have to be defined
	// fallback has for some of refs the label within that is called instead if
	// the output has no such function.
	fallback map[string]string
	slots    []string // functions whose refSlot it has; the slot of one that is missing has 0
	// flag is a byte that says what the processor has. The linker reserves it if
	// a routine that it adds has one, and the entry point sets it.
	flag string
	// init: it sets that flag in a shared library, whose _start is that of another
	// file. The linker makes it a constructor, and nothing calls it by its name.
	init bool
	code func() (*codeResult, error)
}

// Variables that the linker makes for its routines.
const (
	sbrkGlobalName = "sbrk_cur_brk" // 8 bytes of zeros, for sbrk
	tpGlobalName   = "tls_tp"       // not a place: its address is the thread pointer of the program
)

// ── the front end ─────────────────────────────────────────────────────────

// frontArch is what the C front end asks.
type frontArch interface {
	// reset forgets what options said, and machineOption takes one that begins
	// with -m: arg as written, rest without that.
	reset()
	machineOption(o *options, arg, rest string) error
	// macros are the directives that define the macros of the machine, for what
	// the options said, with those of features.
	macros() string
	// features are what -m says, and featuresOf reads what targetFeatures.text
	// has written.
	features() targetFeatures
	featuresOf(text string) (targetFeatures, bool)
	// headers are the compiler's own headers that only this target has, and those
	// of the default runtime that say what is the machine's or its kernel's, by
	// name. missing are the ones of gcc for this target that gaston cannot
	// honour, each with the reason.
	headers() (texts, missing map[string]string)
	// pragmas are the names of further pragmas behind "#pragma GCC", which gcc
	// has for this target only and gaston leaves alone.
	pragmas() []string
	// attributes are those that gcc has for this target only, each with the least
	// and the most number of its arguments. attribute is about one of them, with
	// args as written between its parentheses. on is where the target gives it a
	// meaning, whatever args are, and problem what is wrong with args there. The
	// front end only keeps it, for the target to read: SymbolAttrs.Own,
	// StructDef.Own. Anywhere else it is an error, since the program means
	// something else without it.
	attributes() map[string][2]int
	attribute(name, args string) (on attrSites, problem string)
	// frameRecord is where a function has the frame pointer of its caller and the
	// address that it returns to, as offsets from its own frame pointer
	// (IRFrameAddr).
	frameRecord() (caller, ret int)
	// vaList is the type __builtin_va_list: a structure, an array of one, or a
	// pointer. def is the structure, with the tag vaListTag, nil without one.
	vaList() (typ *CType, def *StructDef)
	// argByRef reports whether the argument, a struct, is replaced by the address
	// of a copy, and resultByRef whether the caller gives a function the address
	// of its result.
	argByRef(tag string, defs map[string]*StructDef) bool
	resultByRef(tag string, defs map[string]*StructDef) bool
	builtins() targetBuiltins
	// libc is the musl of -musl, nil if there is none for the target.
	libc() *muslsrc.Port
}

// attrSites are places of an attribute, added up.
type attrSites int

const (
	attrOnFunc   attrSites = 1 << iota // the declaration of a function
	attrOnStruct                       // the definition of a struct or union
)

// targetFeatures is what a function is compiled for: a processor with its
// extensions, as -m, #pragma GCC target and __attribute__((target)) say. Only
// the target knows what is in it. Two can be compared with ==, and nil stands
// for nothing said. Go code of the target takes its own type out of it.
type targetFeatures interface {
	// change applies one string of the attribute or the pragma, or returns
	// gcc's errors.
	change(s string) (_ targetFeatures, errs []string)
	// macros are the directives that make the macros that depend on features
	// those of these ones, whatever they were.
	macros() string
	// text is for featuresOf: the preprocessor writes it for the lexer. It has
	// no ")".
	text() string
	// atomics are the sizes of objects, 1, 2, 4, 8 and 16 bytes added up: cas
	// those with a compare-and-swap that IRAtomicCAS can be, which __sync_* use,
	// and lockFree those, up to 8, that every other atomic operation has code for.
	atomics() (cas, lockFree int)
	// half reports whether there is arithmetic of _Float16. Without it that is
	// done in float (excess.go).
	half() bool
}

// targetBuiltins are the types and functions of the target's own headers that
// the compiler knows by itself.
type targetBuiltins interface {
	// declare gives a file the types; typeUsed is called for each typedef name
	// that it uses, and parsed at its end.
	declare(l *lexer)
	// vector is the vector type with the tag typeFacts.vectorTag + name, nil if there
	// is none.
	vector(name string) *vecType
	typeUsed(l *lexer, name string, ct *CType)
	parsed(l *lexer)
	// check is asked before a name that begins with __builtin_ is refused as
	// unknown. It types a call if it is of a builtin, and gen generates one that check
	// has seen.
	check(st *symTable, n *Node, errs *[]string) (TypeKind, bool)
	gen(g *irGen, n *Node) (IRAddr, bool)
}
