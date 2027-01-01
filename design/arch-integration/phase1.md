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
