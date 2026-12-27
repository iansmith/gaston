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

```go
type target struct {
    name, triple string          // "aarch64", "aarch64-linux-musl"
    machine      elf.Machine
    code         codeArch
    asm          asmArch
    link         linkArch
    front        frontArch
}

type codeArch interface {        // IR in; bytes, symbols and relocations out
    genCode(in codeInput) (*codeResult, error)
    genText(irp *IRProgram, w io.Writer) error   // the Plan 9 text mode
}
// codeResult: text []byte; labels and function ends as BYTE offsets; relocations as
// {off, type, symbol, addend} in emission order (the order is part of the output).

type asmArch interface {
    instruction(s *asmScanner, at int, name string) (asmInst, *asmError)
    encode(i *asmInst, place asmLoc) (code []byte, fix []asmFix, err *asmError)
    directives() map[string]asmDirective         // .inst, .tlsdesccall, .arch, literal pools
    dataReloc(size int, pcrel bool) (uint32, bool)
    relocNamed(name string) (uint32, bool)
    nops(from uint64, n int) []byte
    cfi() cfiInfo                                // register names, CFA start, return column, code align
    operands() asmOperandRules                   // inline asm: constraints, registers, modifiers, clobbers
}

type linkArch interface {
    classify(rtype uint32) relocClass            // call, branch, abs, pcrel, GOT, TLS LE/IE/GD/DESC, none
    apply(text []byte, off uint64, rtype uint32, place, target uint64) error
    relax(text []byte, off uint64, rtype uint32, to relaxKind) (uint32, error)   // may edit earlier bytes
    dyn() dynRelocs                              // GLOB_DAT, RELATIVE, JUMP_SLOT, COPY, TPREL, DTPMOD, TLSDESC
    plt() pltShape                               // header/entry sizes, write(header|entry), .got.plt layout
    tpOffset(vaddr, align uint64) uint64         // TLS variant I or II
    routines(want routineSet) ([]linkRoutine, error)  // _start, musl primitives, atomics, quad, ldso
    fixups(text []byte, base uint64, objs []*objFile) ([]byte, error)            // erratum 843419
    loader() string
}

type frontArch interface {       // what the C front end asks about the target
    macros() string                              // predefined macros, with the features in force
    vaList() *StructDef                          // __builtin_va_list
    classify(t TypeKind, tag string, defs map[string]*StructDef) abiType  // argument and result passing
    options() targetOptions                      // -march, -mcpu, -mtune, target attribute and pragma
    headers() map[string]string                  // <arm_neon.h> and the like
    builtins() targetBuiltins                    // intrinsics and target builtins, target attributes
    typeFacts() typeFacts                        // char signedness, long double format, vector and max alignment
}
```

These are a starting point; the contract agent settles the signatures. Rules it must meet:

1. Offsets are bytes everywhere outside arm64 files. arm64's own `codeBuilder` may keep words inside.
2. A relocation type is an opaque number to neutral code, which asks `classify`.
3. Policy stays neutral: preemption, copy relocations, GOT/PLT allocation, `-Bsymbolic`, visibility,
   versions, RELRO. Only encodings, numbers and shapes are arm64's.
4. On paper it must fit x86-64 (1-15 byte instructions, addend -4, GOTPCRELX rewriting the opcode before
   the field, TLS variant II, branch relaxation) and riscv64 (paired relocations, linker relaxation that
   shrinks text). A table of both goes in the contract commit. Nothing is built for them.
5. No hook without a caller now. No per-instruction interface.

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

| Lane | Owns |
|---|---|
| ASM | asm*.go except asmstmt/asmunit/asmgoto code emission; simdenc.go, quadasm.go; asm*_test.go |
| CODE | elfgen.go, arm64.go, arm64enc.go, arm64abienc.go, valueenc.go, callconv.go, varargs.go (emission), atomics.go (emission), half.go, nestedgen.go, setjmpbuiltin.go, frameshare.go, funcalign.go, instrument.go, vectorgen.go, objgen.go, and the `elfGen` methods in asmstmt/asmunit/asmgoto |
| LINK | linker.go, link*.go, relink.go, dyn*.go, pic.go, tls.go, erratum.go, muslprims.go, ldsoprims.go, lseatomics.go, quadrt.go, clearcache.go, environ.go, initfini.go, nestedlink.go, and the runtime routines split out of elfgen.go |
| FRONT (after CODE) | abi.go, neon*.go, armfeature.go, half.go's macros, vector.go, the target parts of varargs.go, preproc.go, identity.go, flags.go, attrs.go, stdattr.go, hasattr.go, builtins.go, mathflags.go, clearcache.go's names, pragmacpp.go, sysroot.go and internal/muslsrc's arch overlay |
| PROBE | new `probe*_test.go` only |
| Contract, then frozen | target.go, the file with codeBuilder, the relocation constants, `--target=` in driver.go |

LINK owns pic.go and tls.go whole, although they emit code: the choice of model, the sequence, the
relocation and the linker's relaxation have to agree, so one agent holds all four. CODE calls them.
A contract change after the freeze is a written request to the orchestrator, who applies it to all lanes.

## 4. Proof that arm64 did not change

The refactor may not change one output byte, so the criterion is equality of digests, not "tests pass".
There is no list of accepted differences. A lane that believes a difference is right stops and reports it.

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
   arm64 file, except through `arm64Target`. Exceptions are a list with a reason for each, which may only shrink.
3. **The option.** `--target=aarch64-linux-musl` and `aarch64-linux-gnu` give the bytes of no option (G1 is run both
   ways); any other name is an error that lists the targets there are. Objects of another machine are still refused.

## 6. The front end's arm64 facts (in scope)

`va_list`'s layout (varargs.go); argument classification used by irgen (abi.go, irstruct.go, transparentunion.go); predefined
macros (preproc.go, armfeature.go); `<arm_neon.h>` (neon*.go); `-march`/`-mcpu` and the target attribute (flags.go,
armfeature.go); target attributes and builtins; the triple (identity.go); musl's arch directory and overlay. FRONT moves them behind `frontArch`.
Policy of C stays neutral; the facts are the target's.

`simdOperators` in vectorgen.go puts A64 assembler text into the IR (`IRSimd`). Choosing
instructions is code generation, so CODE puts that table behind the target.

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
- **CODE.** `genCObject` receives a `codeResult` and does not see a codeBuilder. Keep `genFuncBody` whole. Preserve the order of relocations
  and symbols. The frame layout stays with arm64; share it when a second target shows what is common.
- **LINK.** Merged text becomes `[]byte`; `textBaseWord` becomes a byte offset. Split `codeReloc` into policy and `linkArch`. PLT, dynamic
  relocation numbers, TLS arithmetic, startup code, primitives and the erratum go behind the interface. The static and the dynamic path keep
  their separate layouts: do not unify them here.
- **FRONT.** Section 6. No arm64 name, macro, register or layout in a neutral front-end file. Diagnostics keep their text. If the probe can
  have its own `va_list`, macros and char signedness through the hook, it is done.
- **PROBE.** Section 5.1, against the contract only. Each time you need to edit a neutral file, that is a finding, not a task.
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
