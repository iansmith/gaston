# Preparing for a second processor

The integration worktree on branch `arch/phase1` combines `736f037e` (Linux and macOS) with `84fc9070` (the previous architecture branch). The compiler still emits ARM64 code. The probe is a test processor, available only in the Go tests.

## Where to start

| Shared responsibility | Entry point | What a processor supplies |
|---|---|---|
| Select the processor, system, C library and object format | `driver.go`, `system.go`, `target.go` | Target names, type facts, backends and supported Apple options |
| Lay out parameters, locals, temporaries, shadows and variadic save areas | `frame.go`, `frameshare.go` | `stackLayout`, the prologue and the instructions to save and restore registers |
| Locate an operand in the current frame, an enclosing frame or global storage | `functionLayout` in `codegen.go` | Instructions for addresses, loads, stores and static links |
| Process inline assembly constraints | `parseConstraint` in `asmstmt.go` | Processor letters, register choices and formatting |
| Generate each section and retry an out-of-range function | `codeInput.generate` in `codegen.go` | A `sectionEmitter` that can roll back a function, emit the long form and finish fixups |
| Bind entry code, flags and fallback symbols | `runtimeRoutines` in `linkroutine.go` | Routine tables and the entry sequence for a given `routineNeeds` |

`objgen.go` builds the global type and thread-local tables once per translation unit. Only a successful function emission records frame information for Mach-O unwind generation. The processor still owns argument classification, instruction selection, encodings, PLT and TLS sequences, trampolines and processor workarounds. The present Mach-O assembler and linker support Apple ARM64 only.

Use the probe to exercise layout and code generation without an ARM64 instruction encoder. The probe's instruction alignment is one byte. `TestProbeLayout` changes the stack record, slot width, alignment and register save sizes independently. `TestProbeSectionRetry` and `TestProbeEntrySelection` cover rollback requests, section errors and repeated links against the same routine table.

## Checking a change

Run the focused suite on Linux ARM64 with the reference toolchains installed.

```sh
go test -count=1 -timeout 30m -run '^Test(Target|Boundary|Probe|Asm|MacOS|MachO|ABIInterop|CodeResult)' .
go vet ./...
```

For output comparisons, build the checking tools once and run them from the same absolute directory for both source trees. Use the compiler from each tree. Keep the corpus, program sources, musl sources and test file modification times fixed. In particular, `testdata/oldc/file_name_macro.c` uses `__TIMESTAMP__`. Separate Git archives normally stamp files with different commit times.

```sh
hostcheck -j 4 -o host.txt
progtest -j 4 -objects programs.txt
abicheck -j 4 -o abi.txt
```

Repeat with `--target=aarch64-linux-gnu` prepended to each compiler invocation. The older handoff used `aarch64-linux-musl` as an alias. The current driver uses that spelling to select musl. The GNU spelling leaves the default library unchanged and allows an explicit `-musl` to take effect.

Keep the checkout used by the live compiler session separate from all comparisons. The historical gate and mutation scripts switch revisions in their configured checkouts. The original mutation patches target the December 27 source layout.

## Repeating the fault checks

`phase1-mutants.jsonl` gives the December 27 faults at their current locations. Each row is one independent edit. In a scratch copy of a clean source tree, replace the first occurrence of `find` in `file` with `replace`, rebuild the compiler and compare the relevant `abicheck` group against the unmodified build. Restore the file before trying the next row. Use the same sysroot and working directory for both runs. The historical `mutants/results.txt` lists which groups caught each fault. A difference in any group detects a fault. The comment-only control must leave the complete digest list unchanged.

For `adr-classify`, ARM64 now handles ADR explicitly in `arm64Link.classify`. Removing it from the older `isInsnReloc` switch alone has no effect. The updated edit makes the active classifier reject the relocation.

## Checkpoint on December 31

The implementation ends at `1fc6265c`. Validation was paused at the owner's request. No merge to master or push has been made.

- Focused boundary, probe, assembly, Linux and cross-target macOS tests passed, as did vet. QEMU ran an AMD64-hosted compiler that produced the same sample ARM64 ELF and Mach-O objects as the native compiler. A Darwin ARM64 compiler cross-built. Native Mac execution and the AMD64 CI matrix remain open.
- Both default and explicit-target comparisons matched 9,590 host records and 2,696 program records. The default comparison preceded the last fixes. The separate 47-program regression run had zero worse results.
- The first ABI comparison found twelve changed built-in header markers and two records involving the archive time of the timestamp test. The header lookup was corrected and the comparison input time was fixed. **Recheck both ABI lists** before claiming output parity.
- Five paired musl builds and 80 paired shared links produced identical libraries within the 5% time budget. The many-section case improved. After the assembler changes, nine paired runs of 150,000 external calls had median CPU times of 0.311 s on the base and 0.303 s on the branch.
- All six planted faults in the newly shared logic were detected. The first 29 historical faults were checked on an intermediate integration build, counting the repeated ADR fault at the active classifier. The control and 36 further mutations remain. Repeat on the final revision for sign-off.
- Random seeds 21400–21599 yielded 177 matches and 23 reference timeouts. Repeat with less contention. The crash sweep and real package builds were interrupted. Rerun the full suite with the fetched inputs, including the package tests. No tracked baseline was changed.

## Merge of master on January 1, 2027

Master at `3501ac54` is merged: `ms_struct`, the unwind tables of prologue and epilogue, and DWARF 5.

- The debug writer and the linker's debug sections are neutral. The code generator returns `codeResult.funcs`, with places in bytes, if `codeInput.record` asks for them. `cfiFacts.frameReg` is the frame register, and `linkArch.debugReloc` gives the relocations of a section that only a debugger reads. The ARM64 half is `arm64debug.go`. `TestProbeDebug` has the same on the probe.
- The root suite passed (936 passed, 62 skipped), as did the tests of `cmd` and `internal`.
- 9,945 compilations of the tests, libc-test and a third of musl, for both systems and with `-g`, gave the objects of master except for 37 macOS objects. Those differ because `va_list` on macOS is a `char *` here, as Apple has it, and a structure of one pointer on master. With the structure put back, all are identical.
- The open checks above are still open, and now apply to the merged revision.

```sh
export LLVM_DISABLE_SYMBOLIZATION=1 DEBUGINFOD_URLS=""
go run ./cmd/checkall -j 4 -total 12 -buildsys -randprog 21400-21599
```

Run the output checks separately from the package builds to reduce contention. The historical decision to wait for all checks before merging still applies.

## Simplify, review and final verification on January 2, 2027

PR #196 (`arch/phase1` -> `master`) passed all 17 initial CI checks on `2faaefda`, went through simplify, a merge-diff audit of `2faaefda`, two full code-review rounds across all seven areas, and a targeted third pass on Area 3 (assembler & `objgen.go`).

### Review fixes committed (with regression tests)
- `8bb84477` (simplify & merge-diff audit): fixed macOS `__va_start` / FP `va_arg` pointer-`va_list` address calculation (`IRAddrOf` in `varargs.go`/`irgen.go`), deferred `-f[un]signed-char` until after `chooseTarget()` and honored `GASTON_TARGET` in `selectedTarget()`, wired `encodedSize()` into `ehRecords`, cleared stale `dynLinker.flag` across archive pulls, aligned `t.end()` in `linkText.addObjects`, added `DW_OP_bregx` for `reg >= 32` in `dwBreg`, checked `dataReloc` `ok` for debug sections in `objgen.go`, moved target-independent debug line/variable tracking from `arm64debug.go` to `debugline.go`, updated probe harness (`-g` asm, `-Wl,-S`, prefix maps), and removed dead fields/wrappers/hot-path allocations.
- `08def3ed` (code review round 1): enforced `targetFeatures.atomics()` `lockFree` check on sized `__atomic_*_{1,2,4,8}` and flag atomics, aligned `buildFrame` param-slot placement with `irgen.go` when `slot != 8`, restored `arm_sve.h` missing-header entry on macOS, initialized `asmFrame.offset` from `cfaOffset` in `.cfi_startproc`, guarded `SHT_NOBITS` `@operator` slicing and wrote resolved `near` PC-relative data fixups to `sec.out.data`, cleared `among` when combined with `'r'`/`'g'`, rejected `relocAbsPart` and sub-word `relocAbs` in `dataReloc` for PIC outputs, guarded `linkText.align` against `align <= 1`, tracked rejected `attrOwn` sites and cloned `ownUse` in `copy(...)`, added frame-base bias to `placeVars`, checked `dataReloc` `ok` in `asmdebug.go`, and fixed `abicheck` `textMode` mtime preservation, `GASTON_TARGET` unsetting, `-keep` retention, refused-relocation status/digest recording, and `gate.sh` docs/quoting.
- `4d775d63` & `decf2c31` (code review round 2 & targeted Area 3 pass): replaced global `assembler.apart` with per-symbol `apart` on `asmExpr`/`asmValue` (preserving `f+4@plt` and unrelated label differences like `ext@plt + (b - a)` while preventing same-section `f@plt - .` folding and rejecting `. - f@plt`), used Kuhn augmenting-path matching for overlapping `among` inline-asm constraints and cleared `among` on any-register target letters like `'X'`, restored all driver globals (including `useLongDouble64`) in `TestPlainCharOptionForTarget`, and synced four `arm64reloc.go` spacing lines in `phase1-mutants.jsonl`.
- Final polish commit: extended `versionText` in `cmd/abicheck/main.go` to normalize Go VCS pseudo-versions (`vX.Y.Z-...[+dirty]`) emitted since the `v1.3.1` tag.

### Verification results (on `decf2c31` + `cmd/abicheck/main.go` `versionText` fix)
- **Go tests & vet**: `go vet ./...` clean; all `./cmd/...` and `./internal/...` packages pass; root suite **955 passed, 62 skipped, 0 failed** (`TestTargetBoundary` and `TestBoundaryFinds` pass).
- **Output parity vs `master` (`3501ac54`)** from a single scratch checkout with fixed `testdata/` mtimes and `LC_ALL=C TZ=UTC`, built with the same checker binaries:
  - `hostcheck`: **9,590 / 9,590** identical (both default and `--target=aarch64-linux-gnu`).
  - `progtest -objects`: **2,696 / 2,696** identical (both default and `--target=aarch64-linux-gnu`).
  - `abicheck`: **39,058 / 39,058** identical between default and `--target=aarch64-linux-gnu`, and **39,058 / 39,058** identical against `master` (`3501ac54`) once `versionText` normalizes Go VCS pseudo-versions (prior to that regex update, all 33 differing lines were `-v`/`--version`/`-Wl,--version`/`-Wl,--verbose` version-string messages only, with identical exit codes and binaries). No warning line difference remained in `testdata/warn_overflow_conv.c`.
- **Planted faults (`phase1-mutants.jsonl`, all 66 rows in a scratch copy)**: **65 / 65** faults caught; `CONTROL-moved` survived with **0 / 39,058** diffs.
- **Random programs (`21400–21599`, `-j 4` alone)**: **177 SAME, 23 REF-TIMEOUT, 0 mismatches** (exit 0, 1m38s; the 23 reference timeouts are slow/non-terminating csmith programs, not contention).
- **Full `checkall` (non-`buildsys` stages at `-j 4 -total 8`)**: all **14 / 14** stages passed — `generate`, `vet`, `archive` (842 objects matching tracked archive), `test` (11 packages), `crash` (**125,520 compilations, 0 crashes**), `muslbuild` (2,613/2,613, 0 symbol findings), `conformance` / `conformance-musl` / `conformance-compile` (0 worse), `libctest-pure` / `libctest-hybrid` / `libctest-dynamic` (0 worse; `build/musl-shared-ref` rebuilt for this worktree path), `progtest` (0 worse), and `constructs` (0 wrong, 0 undecided).
- **Package builds (`cmd/buildsys -j 2 -shards 2`, run alone)**: **4 better, 0 worse** vs `third-party/programs/buildsys.txt` (the 4 better are `coreutils` and `coreutils-noasm` `tests/tail/inotify-race.sh` & `inotify-race2.sh`: `SKIP -> PASS`). Exit status 1 came solely from **163 configure answer diffs** against `buildsys-config.txt`, all 163 caused by extra tools/headers installed on this host (`flex`, `bison`, `g++`/`c++`, `pkg-config`, `texi2dvi`, `makeinfo`, `llvm-profdata`, and `ncurses`/`term.h` in `python`), with **0** compiler-behavior differences.
- **CI (PR #196)**: **17 / 17** checks passed on `decf2c31` (AMD64 output/same/tests matrix + native macOS `on a Mac`, `packages on a Mac`, `programs on a Mac`, `conformance on a Mac` linked by gaston & apple, and `random programs on a Mac`). Re-verified on the final docs/`abicheck` commit before merge.

### Routine decisions recorded
1. **Leave `codeForm` (`dynreloc.go`) accepting `relocAbsPart` against undefined weak symbols in `-pie`?**
   - *Answer:* Yes, left unchanged.
   - *Reason:* Matches `origin/master:dynlink.go:1060` (`isMovwUabs`) and preserves ARM64 `abicheck` parity.
2. **Fix pre-existing `origin/master` issues surfaced in the Area 3 audit (`SHT_NOBITS` deferred constant, `.section` omitted `@type` whitespace, chained `.weakref`, `skipAsmQuoted` multi-char escapes, `.rept` overflow, `objgen.go` `dataRelocs` alias, `asmstmt.go` bound vector class)?**
   - *Answer:* No, deferred outside `arch/phase1`.
   - *Reason:* `arch/phase1` is an output-preserving refactoring; changing pre-existing `master` behavior is out of scope and risks altering ARM64 output vs `master`.
3. **Allow `f+4@plt` alongside per-symbol `apart` in `asmexpr.go`?**
   - *Answer:* Yes; mark `v.apart = true` only when `v.op == "s"` rather than rejecting `@op` on non-symbol operands in `binary()`.
   - *Reason:* Preserves `TestAsmDataOperators/behind_the_number` (`f+4@plt`) while still preventing same-section `f@plt - .` folding and rejecting pure numbers (`5@plt`) and `. - f@plt`.
4. **Keep `arm64link.go` as a separate 54-line file?**
   - *Answer:* Yes.
   - *Reason:* Cleanly groups AArch64 TLS (`tcbSize`, `tpOffset`, `patchTPRel`) and PLT tables without bloating `arm64targetlink.go`.
5. **Update `versionText` in `cmd/abicheck/main.go` and 4 spacing lines in `phase1-mutants.jsonl`?**
   - *Answer:* Yes.
   - *Reason:* Tag `v1.3.1` on `master` causes Go `ReadBuildInfo` to emit pseudo-versions (`v1.3.1-0.<ts>-<sha>[+dirty]`) missed by `devel-[0-9a-f]{12}`; the four mutant `find` lines only differed in whitespace after consolidating `arm64reloc.go` const blocks.
6. **Split `checkall` into `randprog`, non-`buildsys` stages (`-j 4 -total 8`), and `buildsys` alone, and rebuild `build/musl-shared-ref` in the worktree?**
   - *Answer:* Yes.
   - *Reason:* Respects the 8-core host without mixing package builds with output comparisons, and updates `build/musl-shared-ref/sysroot/lib/musl-gcc.specs` from `/home/ubuntu/gaston` to `/home/ubuntu/gaston-phase1`.
