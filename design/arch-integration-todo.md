See the [Phase 1 integration notes](arch-integration/phase1.md) for the combined Linux and macOS branch. The following is the original December 27 handoff.

# Decisions of Ian (2026-12-27)
1. Once arm64 is proven, the orchestrator can merge `arch/integration` to `master`. Proven means section 9 of `multiarch-plan.md`. Not before, and not before item 2 is done.
2. The ~400 lines of general logic are NOT to stay in the arm64 files. This work is a refactoring, and it is to be done as well as we can. It is done BEFORE the merge to `master`, and arm64 is proven on the commit that has it. Not started; the items are below.

Still open for Ian: which of the preserved arm64 bugs below are to be fixed.

# How to come back to this (state of 2026-12-27, 22:40 UTC)
**Where things are**
- Branch `arch/integration`, pushed to origin, no pull request. Its last commit with code is `dfcaaa55`; what follows changes only `design/`. Base: `931c9855` (master).
- Worktree `~/.t3/worktrees/gaston/arch-integration`. The branches of the agents (`arch/asm-2`, `code`, `link-2`, `front-2`, `probe-2` ...) are all merged; `arch/code-2`, `arch/link-3` and `arch/skeptic-3` are empty.
- The design is in `multiarch-plan.md`: 2 contract, 4 and 5 proof, 9 what done means, 10 the general logic. Reviews and mutants: `arch-integration/`.

**What is known of `dfcaaa55`**
- Root tests: 808 pass, 21 skip, 0 fail; `./cmd/...` and `./internal/...` pass.
- Gate: PASS (586 s), and PASS with `--target=aarch64-linux-musl` (325 s): arm64 output is that of the base but for the 4 approved lines.
- Not done: audit, checkall with new seeds, AMD64 checks. Known slowdowns: assembly with many relocations ~8%, 1,500 sections with 3,000 globals 1.0 s -> 1.5 s. Real builds are not timed.

**How to go on**
1. The items under "To do first" below, on new branches from `arch/integration`: the code generator's and the linker's can be done side by side, they share only `target.go`.
2. For each branch, and for the merged tip, the tests and the gate both ways:
   ```
   G=~/.t3/worktrees/gaston-heavy/arch-gate
   $G/gate.sh --expect $G/approved/abicheck.diff --allow-paths "cmd/abicheck/gate.sh is newer than the frozen oracle, its own fix" [--args "--target=aarch64-linux-musl"] COMMIT
   ```
   One at a time, 5 to 10 minutes each, not through `heavy`. It must say PASS; results go to `$G/results.txt`. Go is in `/usr/local/go/bin`.
3. Then "To do after that", then the merge to `master`.

**If the machine's files are gone:** the gate is `cmd/abicheck/gate.sh`, and its frozen digests are made from commit `43c79206` (its head says how). The digests have the path of the checkout in them, so the same worktree must be used for the frozen side and the new one.

# To do first, before the merge: general logic out of the arm64 files (not started)
What a second target would have to copy goes to neutral files, with the machine's numbers as facts or small hooks. Section 10 of `multiarch-plan.md` has the table and what stays.
- [ ] Frame layout, ~130 lines (`arm64frame.go`: buildFrame, frame, paramArg, shadows). Facts: the record's 16 bytes, SP's alignment, slot size, save areas of variadic functions.
- [ ] Nested functions, ~60 lines (`arm64nested.go`: frameOf, outerFrame, nestOf, the walk along the chain, labelOf); trampSize in `nestedgen.go` goes to the target.
- [ ] Where an operand is, and the kind of its access (`elfgen.go`: operand, aggregateBase), apart from getting the address into a register.
- [ ] asm constraints, ~50 lines (`arm64operands.go`: parseConstraint): modifiers, alternatives, matching operands and generic letters; a hook for machine letters.
- [ ] Driver of a section, ~110 lines (genCode, genFunc, globalKinds, labels, second try with far forms, errors). Build the tables of the program once: this also removes the slowdown with many sections (1.0 s -> 1.5 s). Remove funcRetType and isGlobalPtr.
- [ ] Which routines the linker adds, ~40 lines (`arm64targetlink.go` routines, `arm64runtime.go`): the target supplies routines by role, the linker decides.
- [ ] Read genFuncBody, emitCall, `callconv.go`, `arm64builtins.go`, `arm64atomics.go`, and isCode/isData/isMappingSymbol in `erratum.go` for more of the kind.
- [ ] Survey of the arm64 files of ASM and FRONT (`arm64asmdirective.go`, `asmparse.go`, `abi.go`, `armfeature.go`, `neon*.go` and the others), and of `target.go` for hooks that could be one.
- [ ] For each piece: the probe uses it with other numbers than arm64, a planted fault is noticed, no new boundary exception, arm64 byte-identical. Then the proof again on the new tip.
No interface with a method for each IR operation; choice and encoding of instructions, PLT/TLS sequences, the quad routines' A64 text and the erratum stay.

# To do after that, before the merge: the proof for arm64 (section 9 of the plan)
- [ ] Gate both ways on the final tip (`dfcaaa55` passed both). Results so far: `arch-integration/gate-results.txt`.
- [ ] Auditor from a clean clone: oracle, the 65 mutants on the tip, tests one by one, speed (limit 5%).
  Stopped by Ian on 2026-12-27 before it had results; start it again on the final tip. Its clones and scripts are in `~/.t3/worktrees/gaston/arch-audit` (2.6 GB).
- [ ] checkall `-buildsys -randprog` with 200 new seeds (21400-).
- [ ] The seven AMD64 checks by workflow_dispatch.
- [ ] Then merge to `master`.

# To do at integration (orchestrator)
- asm goto: `asmUnit.statement(fn *IRFunc, q *Quad, t *asmText, off uint64) uint64` registers the targets itself; each genCode drops its own registration. After CODE and ASM are merged.
- target.go comments: targetBuiltins.check is asked before unknown __builtin_ names are refused; asmOperandRules.text handles asmJump with modifier l; dynRelocs.tlsDesc is 0 when there is none; encode's rule for a short form that fails for another reason than a relocation.
- FRONT: -f[un]signed-char is a neutral override of typeFacts.charSigned.
- probePending: take entries out with each merge. PROBE is merged with the contract.
- Probe does not cover: relocTLSLD, relocDTPOff, -static-pie, repair, versions, argByRef/resultByRef with structs, va_arg.
- arch-integration/probe-conversion.patch: a throwaway conversion under which all probe cases passed; for reference only.
- LINK's requests: remove codeBuilder.resolveAddrs (arm64code.go); rename linkOptions.a53 to repair (main.go, erratum_test.go).
- LINK's arm64 bugs, preserved, for Ian after the refactoring: static -musl link of a program that defines a quad helper; misaligned main rounded down; private labels of the default runtime satisfy user references (`bl sbrk_have_brk`).
- 87b04d6f does not compile its tests alone (test edits follow in 6678b681): for bisecting.
- Dynamic link refuses relocTLSGD/TLSLD/DTPOff: the probe needs GD. Follow-up after LINK and PROBE are merged.
- ASM done at 4cfa558a. Request: asmArch.predefined() []string (macros defined as 1 for .S where C has not defined them), then asmdriver.go's two exceptions go. Comments: `instruction` may return nil and no error for a statement that is none (.req); `resolve` may be called again as places change.
- ASM's arm64 bugs, preserved, for Ian: `.reloc 0, R_AARCH64_CALL26, a` before an instruction is dropped; the same with ADR_PREL_LO21 is a false error; needless relocations through .weakref.
- ASM: a relocation-heavy text takes 8% longer; muslbuild not timed. Auditor times it.
- AArch64 conventions still in the core: `//` and `#` comments, bare number as branch target, .align power of two, -Wa list. A comment hook is worth asking the skeptic about.
- CODE done at afee93be. Request: `const funcAlign = 4` -> leastAlign() in operands.go (sizeNode), semcheck.go (_Alignof), arm64 generators.
- CODE notes: elfGen.funcRetType and isGlobalPtr can go; __x8_save named in irgen.go/vmreturn.go; return address at fp+8 in builtins.go, instrument.go; trampSize 32 in nestedgen.go; stale comment on TestCodeResult.
- CODE speed: table of globals built once per section: 1,500 custom sections and 3,000 globals 1.5 s instead of 1.0 s. Build it once per program.
- CODE's arm64 bug, preserved, for Ian: panic in asmunit.go merge for asm with labels in .text and in section(".text").
- LINK follow-up done at c9fd2677 (in staging). For riscv64 later: TLS offset bias in dynRelocs; a GOT in the static link. Its arm64 bug, preserved, by reading only: undefined weak hidden TLS symbol in a shared library gets a meaningless offset (threadEntry). Unverified: static-PIE GD pair against musl's rcrt1.
- Auditor: unpack picolibc (build/picolibc-tree) so the ~14 *Compile tests that are skipped run too, on base and tip.
- Oracle done. Its bugs in the base, for Ian: which of several undefined symbols is named follows map order (dynlink.go bind); a dynamic link fails with "without a symbol" on a GOT load of a global absolute symbol that the same object defines.
- Integrated commits need --allow-paths 'gate.sh fix' (cmd/abicheck/gate.sh is newer than the frozen oracle).
- FRONT done at 83694bb3, merged. Its arm64 bugs, preserved, for Ian: a local named __x8_save in a function returning a large struct crashes the program; muslsrc.Install with a custom loader directory fails without compiler headers in the overlay.
- FRONT's limits: x87 long double needs a type kind; machine modes table is AArch64's; __has_builtin does not ask the target; default runtime and overlay headers are arm64's; floating va_arg not in the probe.
- LINK round 2 done at 6ad8aac0, merged (ddaee557; gate PASS both ways on 6ad8aac0). arm64 bug, preserved, for Ian: a personality routine with an address of another size than 4 bytes leaves out .eh_frame_hdr (GNU ld makes one): `.cfi_personality 0x0, pers` in assembly, linked with -musl -Wl,-Bdynamic. To fix: delete `personality4` (changes arm64 output and one value in TestLinkArm64Keeps).
- LINK, still open for other targets: personality encodings aligned/LEB128; .eh_frame type in static links without a loader; riscv64 TLS bias and GOT in static link; an extra TPOFF without a symbol for a weak hidden TLS symbol in a PIE (probe).
- Merging asm-2 conflicts in arm64target.go and target.go (sectionTypes in both).
- PROBE round 2 merged; its GOT-base finding fixed in arch/integration by the orchestrator (dynreloc.go applyCode). FRONT's exception in boundary_list_test.go goes when front-2 is merged.
