# Swarm design: gaston behind a target seam, arm64 output unchanged

Base: `origin/master` 931c9855. Status: running since 2026-12-27.

**Owner's decisions, 2026-12-27.** The arm64 facts of the front end are in scope too. All of this work stays on one
integration branch, `arch/integration` (worktree `gaston/arch-integration`), until arm64 is proven correct (section 9):
no pull request and no merge to master before that. Lane branches are merged into it by the orchestrator only.

Goal: assembler, machine-code generator, linker (PIC, PLT/GOT, shared libraries) and the front end's target facts each sit behind an
interface with arm64 as the one shipped implementation, `--target=` selects it, and arm64 output is
byte-identical to the base.

## 1. What the code says

- One Go package, 83.7k lines. The arm64 parts are separate files but not a separate layer.
- **Text is `[]uint32`.** `codeBuilder.instrs` is used by the code generator, the linker, the PLT, the
  linker's routines and the asm glue; `objFile.textBaseWord` indexes code by word. No target with
  variable-length instructions fits. This is the deepest assumption, and it crosses all three areas.
- `codeBuilder` lives in elfgen.go and is shared by code generation *and* linking; `rAArch64*`
  constants are spread over linkreloc, dynlink, dynout, pic, tls, asmfile, asmdirective, objgen.
  Three lanes started today would collide there. Hence a serial contract step first.
- `EM_AARCH64` is written or checked in five places: objgen, linker, relink, dynlib, dynout.
- `dynLinker.codeReloc` mixes policy (preempted? PLT? copy? relax?) with arm64 relocation numbers.
- `elfgen.genFuncBody` is a switch over ~100 IR operations. It is instruction selection throughout, so
  the seam goes *around* it (IR in; bytes, symbols, relocations out), not through it.
- The assembler is already well split: expressions, macros, sections and most directives are neutral;
  asmtable*, asmreloc, asmsysregs and operand parsing are arm64. `asmTail` fragments already have
  sizes settled late, which is what branch relaxation on another target needs.

## 2. Contract (written once, by one agent, before the lanes)

Stay in `package main`. Splitting into Go packages would export most of the IR and AST and turn a
reviewable move into a rewrite; the boundary test (section 5) enforces the layering instead.

The contract is `target.go`, whose comments are the authority. In short:

```go
type target struct {
    name, title       string        // "aarch64", "AArch64"; triple(musl) and findTarget(name) go with it
    machine           elf.Machine   // checkMachine refuses the files of another one
    emulations        []string      // of the linker's -m
    codeAlign, maxPage uint64
    mapping           bool          // $x and $d in objects
    facts             typeFacts     // plain char, the sizes of vector modes
    code codeArch; asm asmArch; link linkArch; front frontArch
}

type codeArch interface {           // IR in; bytes, symbols and relocations out
    genCode(in *codeInput) (*codeResult, error)          // the functions of one section
    checkText(irp *IRProgram) error                      // the Plan 9 text mode, -asm
    genText(irp *IRProgram, w io.Writer) error
    vectorText(op string, elem TypeKind, bytes int) (text string, width int)   // of an IRSimd; "" for none
}
// codeResult: text []byte; align; labels, ends, used; refs []codeRef{off, rtype, addend, kind, name}
// in the order of their offsets, which the order of the symbols follows from.

type asmArch interface {
    instruction(s *asmScanner, at int, name string) (asmInsn, *asmError)
    directives() map[string]asmDirective
    dataReloc(size int, pcrel bool) (uint32, bool)
    relocNamed(name string) (uint32, bool)
    nops(from uint64, n int) []byte
    cfi() *cfiFacts
    operands() asmOperandRules                           // what an asm statement of C may ask for
}
type asmInsn interface {            // an instruction that has been read
    pending() (bool, *asmError); resolve() *asmError
    sizes() []int                                        // the lengths it can have, the shortest first
    encode(size int) ([]byte, []asmFix, *asmError)
}

type linkArch interface {
    classify(rtype uint32) relocInfo   // {class, size, align, plain, near, thread, mark, code, slotAddend}
    relocName(rtype uint32) string
    canApply(text []byte, off uint64, use relocUse) (ok bool, covers int)      // relocUse{rtype, form, addend}
    apply(text []byte, off uint64, use relocUse, place, sym uint64) error
    dyn() *dynRelocs; plt() *pltShape
    tpOffset(vaddr, size, align uint64) uint64
    loader() string
    routines(set routineSet, needs routineNeeds) []linkRoutine                 // with fallback and slots
    repairOption(name, value string) (mode repairMode, known bool, err error)
    room(text []byte, base uint64, objs []*objFile, mode repairMode) uint64
    repair(text []byte, base uint64, objs []*objFile, spare uint64, mode repairMode) (uint64, error)
}

type frontArch interface {
    reset(); machineOption(o *options, arg, rest string) error
    macros() string; headers() map[string]string
    features() targetFeatures; featuresOf(text string) (targetFeatures, bool)
    vaList() (typ *CType, def *StructDef)
    argByRef(tag string, defs map[string]*StructDef) bool
    resultByRef(tag string, defs map[string]*StructDef) bool
    builtins() targetBuiltins                            // declare, typeUsed, parsed, check, gen
}
type targetFeatures interface {     // what a function is compiled for; opaque, comparable, nil for nothing said
    change(s string) (_ targetFeatures, errs []string)   // by a string of the attribute or the pragma
    macros() string; text() string; half() bool
}
```

What differs from the first sketch, and why:

- `asmInsn` is an interface and not a structure: what an operand is differs from target to target. `encode` takes
  a size and no place. The assembler gives the place to `apply`, which also says whether a short form reaches.
- `relax` became `linkForm`, an argument of `apply` and `canApply`. The linker decides between forms before the
  layout, since a load that becomes an address needs no GOT slot, so there has to be a question without an effect.
- `fixups` became `room` and `repair`: the space is needed before the layout and the addresses after it.
- `tpOffset` takes the size of the segment as well, which TLS variant II needs.
- `classify` of the front end became `argByRef` and `resultByRef`, all that irgen asks. Which registers an argument
  goes to stays in the code generator. `options()` became `machineOption` and `reset`.

What the critic's review changed (its report is `gaston-heavy/left/arch-critic.md`):

- `apply` gets the addend apart from the symbol, since on x86-64 it belongs to the field; and one relocation can cover those
  that follow, as `TLSGD` does the call after it. Forms are decided once, in the scan, and remembered.
- `classify` knows the thread-local types that only the assembler writes, which types code can have, and marks.
- `linkRoutine` says what is called where a function is missing, whose GOT slots it has, and which variables it is given.
- `vectorText` is the seam of vector operators: the front end asks for a text and the width it is for, and goes by elements without one.
- `asmOperandRules` has `reserved` and `special`, and a constraint can allow certain registers (`asmAlt.among`), as `a` and `D` do.
- `targetFeatures` replaces `armTarget` in the syntax tree, the lexer and the preprocessor (targetpragma.go).
- `repairOption`, `pltShape.baseInPLT`, `target.mapping`, `typeFacts.vectorModes`.
- `sizes` of an instruction whose relocation stays in the object: the longest one is taken.

The rules it was written to:

1. Offsets are bytes everywhere outside arm64 files. arm64's own `codeBuilder` keeps words inside;
   `codeBuilder.result` turns them into a `codeResult`.
2. A relocation type is an opaque number to neutral code, which asks `classify`.
3. Policy stays neutral: preemption, copy relocations, GOT/PLT allocation, `-Bsymbolic`, visibility,
   versions, RELRO. Only encodings, numbers and shapes are arm64's.
4. On paper it must fit x86-64 and riscv64: see the table. Nothing is built for them.
5. No hook without a caller now. No per-instruction interface.

**Rule 5 is not met yet.** Thirteen methods and two functions in structures have no neutral caller, since the caller is one of the
large conversions left to the lanes. `pendingHooks` in `boundary_list_test.go` lists them, and the test fails when one gets
a caller and stays listed, or loses its caller. `target_test.go` tries `genCode`, `apply` and `routines` by themselves.

| Lane | Hooks it has to call |
|---|---|
| ASM | `instruction`, `directives`, the four of `asmInsn`; `apply` for what `near` marks |
| CODE | `genCode` |
| LINK | `apply`, `canApply`, `routines`, `room`, `repair`, `linkRoutine.code`, `pltShape.write` |
| FRONT | `headers` |

`--target=NAME` takes `aarch64-linux-gnu`, `aarch64-linux-musl` and `aarch64`. It selects the machine only. The C library stays
`-musl`'s choice and `-dumpmachine` follows that one, as before. The last `--target=` counts, wherever it stands.

### Other machines on paper

| Hook | x86-64 | riscv64 |
|---|---|---|
| `codeResult`, `codeRef` | any offset; addend -4 or less for fields before the end of the instruction | the low half of a pair refers to the label of its `auipc`: **a new `refKind`** for a label of the code |
| `instruction`, `encode` | 1 to 15 bytes; `asmFix.off` within the instruction | 2 or 4 bytes; a macro instruction such as `call` is 8 with one relocation |
| `sizes` | `jcc` and `jmp`: 2, or 6 and 5; the short one if `apply` reaches | a branch out of reach is an inverted one and `jal`: 4, 8 |
| `directives` | `.word` has 2 bytes there, so the neutral list must not decide it; `.code64` | `.option`, `.attribute`; `.option push` keeps state in the assembler |
| `dataReloc`, `relocNamed` | `R_X86_64_64`, `32`, `16`, `8`, `PC32`, `PC64` | `R_RISCV_64`, `32`; **a difference of labels** is `ADD`+`SUB`, two relocations, when text can shrink. Without relaxation it is a constant |
| `nops` | the long nops | `c.nop` and `nop` |
| `cfi` | code align 1, column 16, CFA `rsp`+8, `start` has the return address at -8 | code align 1 or 2, column 1, CFA `sp`+0 |
| `operands` | `a b c d S D` by `among`, `q`, `x`; modifiers `b w k q h`; `chain` is r10 | `f`, `I`, `J`, `K`, `A`; `z` |
| `classify` | `PC32` PC, `PLT32` Call, `GOTPCRELX` GOT, `TPOFF32` TPLocal, `GOTTPOFF` TPSlot, `GOTPC32_TLSDESC` and `TLSDESC_CALL` TLSDesc. `TLSGD` (GD) TLSGD, two slots of `dtpMod` and `dtpOff`; `TLSLD` (LD) TLSLD, one such pair for the output, and `DTPOFF32` DTPOff. `slotAddend` for all that want a slot: `mov` has -4 there, `cmpl $imm` -8 | `CALL_PLT` Call, `BRANCH` Branch, `GOT_HI20` GOT, `TPREL_HI20` TPLocal. `PCREL_LO12` is **a new class**: the linker finds the relocation at the label and gives `apply` its place and target. `RELAX` and `ALIGN` need one that is ignored |
| `canApply` | is it `mov` or `call`/`jmp` through the slot? For GD and LD to a local form `covers` is 1: the `PLT32` or `GOTPCRELX` of `__tls_get_addr`, which then needs no PLT entry and no definition | only forms that the pair allows |
| `apply` | `GOTPCRELX` with `formDirect` makes `mov` `lea`, in the bytes before `off`. GD to IE or LE, and LD to LE, write both instructions; the distance from the thread pointer is `sym`, without the -4 | `auipc`+`jalr` is one relocation of 8 bytes |
| `dyn` | `64`, `GLOB_DAT`, `JUMP_SLOT`, `RELATIVE`, `COPY`, `TPOFF64`, `TLSDESC` | `globDat` is `R_RISCV_64`, the same as `abs`; `TLSDESC` is recent; `dtpMod` and `dtpOff` |
| `plt` | header 16, entry 16; `lazy` is the entry + 6, not the header; `baseInPLT` | header 32, entry 16; `gotHeader` 16 |
| `tpOffset` | variant II: negative, needs `size` | variant I with nothing before the segment |
| `routines` | `_start`, `setjmp`, `__restore_rt`, `clone`; no `flag`. The TLS of the default runtime needs a word more: `%fs:0` has its own address, and `layoutTLS` keeps no place for it | the same; `flag` unused |
| `room`, `repair` | 0 and nothing | nothing. They are for faults of processors and **cannot shrink text**. gaston's own assembler need not write `RELAX`, and `ALIGN` only counts with it; objects of other compilers with it cannot be linked |
| `vectorText` | SSE2 has 16 bytes and none for 8; `width` 32 with AVX2 | "" for all, or the V extension |
| `mapping` | no | `$x` and `$d` |
| `loader`, `emulations` | `/lib/ld-musl-x86_64.so.1`; `elf_x86_64` | `/lib/ld-musl-riscv64.so.1`; `elf64lriscv` |
| `vaList` | an array of one structure of 24 bytes | `void *`, and no structure |
| `argByRef`, `resultByRef` | never; for class MEMORY | over 16 bytes, both |
| `charSigned` | yes | no |

The first version of this table claimed that a second target would only add to the contract. That was wrong: the addend, `covers`
and the type of `va_list` changed signatures. What is still missing:

- the front end's handling of a `va_list` that is an array, which decays as a parameter, or a pointer, whose value is not its address
  (FRONT; the hook can say it now);
- for riscv64 a reference to a label of the code, the class of the paired low half (`apply` then gets the place and the symbol of the
  `auipc`), a class that is ignored, and two relocations for one value in data: `dataReloc` gives one type. The last changes a signature.
- in the assembler, of the text of x86-64 (`asmSyntax` has the comments, `.align`, a number as the place of a jump, `f@plt` in data,
  `{att|intel}` and the options of `-Wa`): a `/` right behind a label does not begin a comment, as it does in gas; of the alternatives
  only the first dialect can be chosen, so there is no `-masm=intel`; and an operator is one name behind a symbol, not a `%pltpcrel(f)`
  of riscv64 in data. The operands of instructions, with `%rax`, `$1` and `f@GOTPCREL(%rip)`, are for the target to read:
  `asmScanner.operated` reads the last one's symbol, and a prefix such as `{evex}` comes to `instruction` as the name.

The critic checked against the psABI: the sizes of the PLTs, the thread pointer of riscv64, TLSDESC; and against gas: the CFI of x86-64
and the addends. Neither `va_list` nor the CFI of riscv64 has been checked in a document. None of this has run.

## 3. Agents

| # | Agent | Runs | Produces |
|---|---|---|---|
| 0 | Oracle | first, on the unmodified base | `cmd/abicheck`, gate script, mutant list, frozen digests |
| 1 | Contract | drafted beside 0, merged after it | `target.go`, arm64 adapter, file splits; move-only commits kept apart |
| 2 | Contract critic | after 1, read-only | attack on section 2 rules 1-5; the lanes wait for its verdict |
| 3 | ASM lane | parallel | assembler behind `asmArch` |
| 4 | CODE lane | parallel | code generator behind `codeArch` |
| 5 | LINK lane | parallel | linker, PIC and shared libraries behind `linkArch` |
| 6 | PROBE lane | parallel | a second target, in `_test.go` files only |
| 6b | FRONT lane | when CODE is merged | front-end target facts behind `frontArch` |
| 7 | Regression auditor | after integration | reruns everything from a clean checkout, trusts no report |
| 8 | Boundary skeptic | beside 7 | hunts for leaks, fake seams and weakened tests |

The orchestrator integrates and is the only one to touch shared files, README and baselines.
At most four lanes at once, all on Opus 5.6, per the standing rules of the run.

```
oracle -> contract -> critic -+-> ASM ---+
                              +-> CODE --+-> merge: CODE, (FRONT starts), ASM, LINK, PROBE, FRONT -> auditor + skeptic -> full check -> PR
                              +-> LINK --+       (gate after every merge)
                              +-> PROBE -+
```

FRONT waits for CODE: both touch abi.go, varargs.go, vectorgen.go and atomics.go, and only four lanes run at once.
CODE merges first because the other two meet its result type; LINK is the largest and goes last of the three.
PROBE is written against the contract, not the lanes, so it reports contract flaws while they are still cheap.

### Ownership

Every .go file that is no test is in one row.

| Lane | Owns |
|---|---|
| Contract, then frozen | arm64code.go, arm64reloc.go, arm64target.go, build.go, driver.go, main.go, target.go; target_test.go, boundary_test.go |
| ASM | arm64targetasm.go, asmcfi.go, asmdirective.go, asmdriver.go, asmexpr.go, asmfile.go, asmmacro.go, asmparse.go, asmreloc.go, asmscan.go, asmsysregs.go, asmtable.go, asmtablebase.go, asmtablefp.go, asmtablesimd.go, asmunit.go, quadasm.go, simdenc.go; asm*_test.go |
| CODE | arm64.go, arm64abienc.go, arm64asmstmt.go, arm64atomics.go, arm64builtins.go, arm64enc.go, arm64frame.go, arm64nested.go, arm64operands.go, arm64targetcode.go, arm64targetoperands.go, arm64vector.go, asm.go, asmgoto.go, asmstmt.go, atomics.go, callconv.go, elfgen.go, frameshare.go, funcalign.go, instrument.go, nestedgen.go, objgen.go, setjmpbuiltin.go, valueenc.go, vectorgen.go |
| LINK | arm64link.go, arm64pic.go, arm64runtime.go, arm64targetlink.go, clearcache.go, dynlib.go, dynlink.go, dynopt.go, dynout.go, dynversion.go, environ.go, erratum.go, execsections.go, initfini.go, ldsoprims.go, linkchunk.go, linker.go, linkflags.go, linkmap.go, linkreloc.go, lseatomics.go, muslprims.go, nestedlink.go, pic.go, quadrt.go, relink.go, tls.go |
| FRONT (after CODE) | abi.go, arm64front.go, arm64targetfront.go, armfeature.go, ast.go, attrs.go, attrtype.go, builtindecl.go, builtins.go, excess.go, flags.go, half.go, hasattr.go, identity.go, irgen.go, irstruct.go, layout.go, lexer.go, mathflags.go, neon.go, neontable.go, neontype.go, pragmacpp.go, preproc.go, semcheck.go, stdattr.go, sysroot.go, targetpragma.go, transparentunion.go, varargs.go, vector.go; internal/muslsrc's arch overlay |
| PROBE | new `probe*_test.go` only |
| neutral, nobody edits | absbuiltin.go, alias.go, arfmt.go, arrayquals.go, asmaggregate.go, atomictype.go, attrplace.go, bigconst.go, bigmath.go, binconst.go, blockscope.go, bool23.go, c90.go, callcheck.go, caserange.go, cleanup.go, clearpadding.go, comments.go, compat.go, complex.go, complexbuiltin.go, complexfold.go, complexint.go, complexrt.go, composite.go, condfold.go, const128.go, constexpr.go, constexpr23.go, constobject.go, copyattr.go, cstd.go, deadcode.go, decl.go, deps.go, digitsep.go, discard.go, enum23.go, enumforward.go, enumvalue.go, escrange.go, evalwarn.go, exprnode.go, externinit.go, filefunc.go, fpclassify.go, fpcompare.go, fpconst.go, functype.go, generic.go, globals.go, gnuc.go, hasop.go, identopts.go, implicitfn.go, initplan.go, inlinefn.go, inlinegnu.go, intconst.go, ir.go, keywords.go, lexscope.go, libattrs.go, localaddr.go, locallabel.go, longlong.go, longlong90.go, lvalue.go, macrospace.go, mainfn.go, mathfold.go, mathquad.go, muslbucket.go, names.go, nested.go, noreturn.go, noreturnwarn.go, nullptr23.go, numsuffix.go, objsize.go, offsetof.go, oldc.go, oldpp.go, ondemand.go, operands.go, params.go, paramtag.go, parseconst.go, parser.go, pedwarn.go, ppoutput.go, pragmapack.go, pragmasym.go, pragmavis.go, prefixes.go, proto23.go, prototype.go, quad.go, quadgen.go, rodata.go, roundbuiltin.go, runtime.go, searchpath.go, selfinit.go, srcpos.go, staticfn.go, storage.go, strfold.go, strictproto.go, strlit.go, tagkind.go, tagname.go, typeofunqual.go, ucn.go, undef.go, underspec.go, unusedresult.go, valuecheck.go, valuesem.go, vaopt.go, vectorbuiltin.go, vlainit.go, vlascope.go, vlawarn.go, vmcheck.go, vmir.go, vmlayout.go, vmreturn.go, warnnames.go, warnopts.go, wideformat.go |

- The adapter is a file for each lane, `arm64target{code,asm,link,front}.go` with `arm64targetoperands.go` for CODE: a lane puts its real code behind the hook there and nobody else
  is in that file. `codeBuilder.result` in arm64code.go is frozen with the rest of codeBuilder.
- driver.go and main.go are frozen.
- `boundary_list_test.go` belongs to all lanes. Each edits only its own part, and only takes away.
- half.go and varargs.go are FRONT's alone: their A64 halves are in arm64builtins.go.
- clearcache.go is LINK's whole, its names too.
- The boundary test classes some files as neutral that still have an arm64 half: asmdirective.go, asmfile.go (ASM), objgen.go (CODE), linker.go, dynlink.go, dynout.go (LINK), preproc.go (FRONT). What a lane moves out goes to a file named `arm64*.go`.
  Never `*_arm64.go`, which Go reads as a build constraint.

LINK owns pic.go, tls.go and arm64pic.go whole, although they emit code: the choice of model, the sequence, the
relocation and the linker's relaxation have to agree, so one agent holds all four. CODE calls them.
A contract change after the freeze is a written request to the orchestrator, who applies it to all lanes.

## 4. Proof that arm64 did not change

The refactor may not change one output byte, so the criterion is equality of digests, not "tests pass".
There is one approved difference, that of
the option itself: `--help` describes `--target=`, and an unknown target gets a message of its own (`arch-gate/approved/`).
No lane may add another. A lane that believes a difference is right stops and reports it.

**G1, every commit.** At -j 4 on this machine, measured on the base:

| Check | Lines | Time |
|---|---|---|
| `cmd/hostcheck`: musl's objects, libc.a, libc.so; every corpus file with both libraries; messages | 9,590 | 54 s |
| `cmd/progtest -objects`: objects and binaries of real programs | 2,696 | 74-81 s |
| `cmd/abicheck`: new, below | to be measured | to be measured |

Each was run twice on the base (b8b47e32, the same tree as 931c9855) and gave identical files.

**What those two miss.** hostcheck compiles the corpora with `-c` only, never with -fPIC or -fPIE. libc.so is
the only shared library linked, and no PIE, no executable with a PLT or copy relocations is. The area this
work changes most is the one least covered. `cmd/abicheck` closes that, digesting objects, images and messages for:

- the corpora with `-fPIC`, `-fPIE`, `-fno-plt`, each `-ftls-model`, and the refused combinations (errors count);
- links: static, dynamic, `-pie`, `-static-pie`, `-shared`, `-r`, with `-Bsymbolic`, version scripts,
  `--dynamic-list`, `-z now|lazy`, `--hash-style`, `--as-needed`, `-Map`, erratum fix on and off;
- symbols: weak, hidden, protected, copied, preempted, TLS in all four models;
- `.s`/`.S`: musl's, OpenSSL's, every row of the instruction table, every directive, bad input;
- inline asm, asm goto, file-scope asm; the Plan 9 text mode.

**The oracle has to be shown to see.** The oracle agent writes about 30 one-line faults, at least one per
contract hook (wrong LO12 mask, JUMP_SLOT for GLOB_DAT, PLT entry off by 4, tpOffset without alignment, TLSDESC not
relaxed, CFA column, nop fill, one swapped encoder, reordered relocations...). Each must turn G1 red. A fault that
survives is a hole: add a case, freeze again. The mutants are changes to the base, so the contract
may be drafted meanwhile, but nothing of it is merged before every mutant is caught.

**Traps**
- Messages and `__FILE__` contain the checkout's path, so digests from two worktrees differ. All gating is in one
  fixed worktree, `gaston/gate`: check out the commit there, build, compare. It is serial; that is acceptable at this cost.
- The gate runs its checkers from the frozen oracle commit, not from the lane's tree, and refuses a commit that
  touches `cmd/`, `testdata/`, `third-party/` or baselines, or a test file outside the list below.
- About 15 test files call internals (by grep; the contract agent makes the exact list) and will need new signatures. Those edits go in commits of their own and may
  change calls, never an expected value.
- **Never name a file `*_arm64.go`**: Go takes that suffix as a build constraint, and the file vanishes from the
  AMD64-hosted compiler. Use the prefix: `arm64link.go`.
- `/tmp`-style symlinked corpora do not work: hostcheck walks with WalkDir, which does not follow a link. Hard-link them.

**G2, once, on the integrated branch:** `checkall -buildsys -randprog` with 200 new seeds, then the seven AMD64
checks, started by workflow_dispatch on the pushed integration branch, since there is no PR yet. With equal digests this is confirmation, and it covers what no digest sees: tests of internals,
package builds, crash sweep.
**Speed:** time of `cmd/muslbuild` and of linking libc.so, five runs each, base against tip; more than 5% slower is a finding.

## 5. Proof that the option is real

Equal bytes alone would also be true of an interface nobody goes through. Three checks:

1. **Probe target.** Registered only in tests, unlike arm64 on purpose: instructions of 1 to 6 bytes, unaligned
   relocation fields with addend -4, TLS variant II, a 12-byte PLT entry, another `e_machine`. It takes a small part of
   the IR (constants, call, global load, return). The test drives C -> object, `.s` -> object, static link and `-shared`
   through the ordinary driver path, then decodes the images and checks that calls, GOT slots and PLT entries
   reach the right addresses. An arm64 assumption left in neutral code breaks it.
2. **Boundary test.** With go/types over the package: a neutral file may not use an identifier declared in an
   arm64 file, except through `arm64Target`. Nor may it compare `tgt`, the machine, the page or the alignment of code with a constant,
   or have the machine's name, A64 text, an instruction word or a relocation number in a literal; internal/muslsrc is read for the
   name too. An arm64 file may not set a variable of a neutral one or use the types of the linker's policy. Each hook has a
   neutral caller. Exceptions are a list with a reason and a number of uses for each, which may only go down.
   At the freeze: ASM 35 names used 87 times, CODE 44 and 90, LINK 116 and 226, FRONT 18 and 59, and 2 in help texts
   that stay.
   It does not see a bare 4, the number of a register, or a decision of policy in an arm64 file that needs none of those types: these are
   for the probe and the skeptic.
3. **The option.** `--target=aarch64-linux-musl` and `aarch64-linux-gnu` give the bytes of no option (G1 is run both
   ways); any other name is an error that lists the targets there are. Objects of another machine are still refused.

## 6. The front end's arm64 facts (in scope)

`va_list`'s layout (varargs.go); argument classification used by irgen (abi.go, irstruct.go, transparentunion.go); predefined
macros (preproc.go, armfeature.go); `<arm_neon.h>` (neon*.go); `-march`/`-mcpu` and the target attribute (flags.go,
armfeature.go); target attributes and builtins; the triple (identity.go); musl's arch directory and overlay. FRONT moves them behind `frontArch`.
Policy of C stays neutral; the facts are the target's.

The IR carries assembler text for operators on vectors (`IRSimd`). Choosing instructions is code generation, so vectorgen.go
asks `codeArch.vectorText` for it, and the A64 table is in arm64vector.go (CODE).

## 7. Briefs

**Common to all.** Read this file, then `lanes.md` rules 1-8. Branch `arch/<lane>` from the frozen contract commit. Commits
of one kind: *move* (no edit; `git diff --color-moved` shows only moves), *adapt*, or *test*. Run G1 before each report.
Report every three or four commits: commits, G1 result with line counts, contract requests, anything you could not
verify. No bug fixes: an arm64 bug you find is preserved and reported with a reproducer. Heavy commands
through `gaston-heavy/heavy`, -j 4.

- **Oracle.** Write `cmd/abicheck` in the manner of hostcheck, the gate script, and the mutants. Two runs on the base must be
  equal. Report each mutant with the line that caught it. Do not touch the compiler.
- **Contract.** Section 2. First the moves (codeBuilder, runtime routines out of elfgen.go, buildFrame out of arm64.go, the emitting half
  of pic.go), then `target.go` with an arm64 adapter that only delegates, then `--target=`. Small enough to review in one sitting.
- **Critic.** Assume the contract is wrong. Write out how x86-64 `call foo@PLT`, a GOTPCRELX load, TLSDESC and `jcc` relaxation, and
  riscv64 `auipc`+`jalr`, pass through each hook. Name every place where neutral code must know the answer. Verdict: go, or a list.
- **ASM.** Neutral core: sections, symbols, expressions, macros, conditions, CFI programs. Instructions become byte strings of
  any length. Done when no neutral asm file knows a register name, a relocation number or the 4.
  From the critic's review:
  - `tgt` is nil while package variables and `init` functions run (asmdirective.go's comes before target.go's). Ask `directives()`
    at the first use and keep the answer: the adapter makes a new map for each call.
  - The order of messages counts: in `.bss` an unknown instruction is "an instruction in section '.bss'". That is why `pending` returns
    the error and `instruction` must not.
  - `sizes` of what stays in the object is the longest. In an asm statement of C a size that is settled late is refused today
    ("the size of the statement depends on", asmunit.go): a short `jmp 1f` would run into it.
  - The 4s that are left: `align` and `instruction` in asmfile.go, the statements in asmunit.go, `.inst` and the pools in asmdirective.go.
  - `poolOperand` takes an `asmInst`: literal pools go behind `instruction`, whose scanner has the assembler.
- **CODE.** `genCObject` receives a `codeResult` and does not see a codeBuilder. Keep `genFuncBody` whole. Preserve the order of relocations
  and symbols. The frame layout is to be shared (section 10).
  From the critic's review:
  - `genCode` returns one error. "genObjectFile:" and "genObjectFile custom section %q:" are for errors of the fixups only,
    so arm64's `genCode` adds them.
  - asmgoto.go has a `*codeBuilder`; it needs the offsets of labels.
  - `assembleAlone` in asmstmt.go (alignment 4, size % 4) and the list of modifiers "lxwcabhsdq" are facts of A64.
  - Both halves of the operand rules are yours, arm64operands.go and arm64targetoperands.go, and asm.go with them.
- **LINK.** Merged text becomes `[]byte`; `textBaseWord` becomes a byte offset. Split `codeReloc` into policy and `linkArch`. PLT, dynamic
  relocation numbers, TLS arithmetic, startup code, primitives and the erratum go behind the interface. The static and the dynamic path keep
  their separate layouts: do not unify them here.
  From the critic's review:
  - `routinesDefault` has only `_start`: the seven fenv routines that linker.go adds are missing.
  - `routinesHelpers` has `__gaston_init_lse_atomics` last; the dynamic link puts it before the helpers. The order is part of the bytes.
  - The static link has no GOT. What cannot be relaxed there needs one, or the dynamic path; arm64 needs neither.
  - A routine's branch out of range says `"main" is out of range of the instruction at…` today, and `apply` says something else.
    It takes a program of more than 128 MB to see it; keep the text.
  - `classify` gives ABS64 the alignment 1, for data. In code use max(align, codeAlign): offset 10 is refused today.
  - The range of a plain field: `apply` returns a `relocRange`, from which the message is made.
  - `.eh_frame` can have the type 0x70000001 on x86-64, which linker.go refuses.
  - `isUndefRef`, `selectPrimsOf` and `lseFlagWanted` are policy in arm64 files: they go to neutral ones.
  - The dynamic path keeps its NOPs behind the veneers (dynout.go, `apply`).
- **FRONT.** Section 6. No arm64 name, macro, register or layout in a neutral front-end file. Diagnostics keep their text. If the probe can
  have its own `va_list`, macros and char signedness through the hook, it is done.
  From the critic's review:
  - `wchar_t` is `unsigned int` in strlit.go and preproc.go, and the formats of long double, `__fp16` and `__bf16` are unconditional
    (lexer.go). `typeFacts` gets what is needed, by a contract request.
  - transparentunion.go returns an `abiType`: that part goes to abi.go.
  - `__va_start` walks the arguments as one array (varargs.go), which is the layout of AAPCS64.
  - A `va_list` that is an array or a pointer: see section 2.
- **PROBE.** Section 5.1, against the contract only. Each time you need to edit a neutral file, that is a finding, not a task.
  From the critic's review:
  - Run in the process of the test, through `parseArgs` and what main calls, and not through `driverBin`: that builds the compiler without
    test files, so without the probe. No `t.Parallel`, since `tgt` is global; put it back afterwards (`withTarget` in target_test.go).
  - `TestMain` fills the cache of the library's declarations (main_test.go, builtins.go), which have `__builtin_va_list` in them, for
    arm64. With another `va_list` they are stale: empty the cache for the probe.
- **Auditor.** From a clean clone: build base and tip yourself, run G1, G2 and the mutants on the tip. Report commands and
  output. Compare the skip counts of `go test` with the base: a test that no longer runs is a regression.
- **Skeptic.** Look for `if target == arm64`, type assertions to the arm64 type, hooks with one trivial caller, constants renamed
  instead of moved, exceptions without a reason, expected values changed in tests. Try to add a relocation type to the probe without
  touching neutral files.

## 8. Stop rules

- G1 red twice for the same commit with no cause found: stop the lane and report; no workaround.
- More than three contract requests from one lane: stop all lanes and redo the contract.
- Load, slots and quota as in the standing rules. One heavy run per lane at a time.

## 9. Done means

1. G1 equal on the tip, with and without `--target=`, checked by the auditor from a clean clone.
2. All mutants caught on the tip.
3. G2 passes against the tracked baselines, none of which changed; the seven AMD64 checks pass.
4. Probe test passes; the boundary test has no exception without a reason the skeptic accepts.
5. No speed finding, or the owner accepted it.

This shows that arm64 output is the same over the inputs listed, and that a differently shaped target fits the seam. It does not show
that x86-64 will need no change to the contract.

## 10. General logic does not stay in the arm64 files

Decided by the owner on 2026-12-27; not started, the items are in `arch-integration-todo.md`. What a second target would have to copy,
though it is not about A64, goes to neutral files, with the numbers of the machine as facts or small hooks:

| What | From | Lane |
|---|---|---|
| layout of the frame: parameters, locals, shared temporaries, shadows, the areas for variadic functions | arm64frame.go | CODE |
| frames around a nested function: which has a variable, the way along the chain, trampolines, labels of outer functions | arm64nested.go | CODE |
| where an operand is and which kind its access has; whether it stands for an address | elfgen.go | CODE |
| generic letters, matching and alternatives of asm constraints | arm64operands.go | CODE |
| the driver of a section: tables of the program (built once), order, labels, a second try with far forms, errors | elfgen.go, arm64targetcode.go, arm64code.go | CODE |
| which routines the linker adds, what stands in for a missing symbol, who sets a flag | arm64targetlink.go, arm64runtime.go | LINK |

Not general, and staying: choosing and encoding instructions, the sequences of the PLT, TLS and trampolines, the A64 text of the
quad routines, the erratum. An interface with a method for each operation of the IR is not wanted: it would be the same code with
more calls. The probe uses the shared code with other numbers than arm64, which is how each piece is shown to be general.
