# The target for macOS: what was decided

gaston made programs for Linux on arm64 and nothing else until the tickets of
umbrella #144 (#145 to #161) gave it a second target: macOS on Apple silicon.
This page is for whoever changes that target later. It says what was decided
and why, not how the code works: the files say that themselves, and
`testdata/mac/README.md` says how the target is tested.

## What it is

`gaston hello.c -o hello && ./hello` on a Mac: a native program that uses
Apple's C library. The processor is the one of the Linux target, so the code
generator is shared. Everything around the instructions differs, and
`target.go` is where the differences are named (`system`): the rest of the
compiler asks there and does not know the systems itself.

## The decisions of the umbrella

1. **How the target is chosen.** By name, `--target=arm64-apple-macos[<version>]`,
   as clang takes it. Linux stayed the default on every host until the target
   was whole; since #161 a command that names no target makes a program for
   the Mac when gaston runs on one, as `cc` does there. Three things follow
   from that and are easy to break:
   - `-musl` asks for Linux whatever the default is. It is how a Linux
     program was always asked for, and musl is a C library for Linux.
   - `GASTON_TARGET` names another default, for a build system that takes a
     compiler and no options. The tests run with it on a Mac, so that they
     mean the same on both hosts (`TestMain`).
   - Without a version the program is for macOS 13, the oldest, and not for
     the system that gaston runs on, which is what clang would choose: the
     same command gives the same file on every Mac and on Linux.
2. **Apple's linker as a step on the way.** In Phase 1 gaston wrote object
   files and Apple's `ld` linked them, in tests only. That gave a program
   that ran after four tickets, and gave gaston's own linker a reference
   once it was written. The tests still link both ways where it matters.
   gaston links and signs the output itself. SDK discovery can invoke `xcrun`.
3. **The oldest macOS is 13.** Its loader reads chained fix-ups, and the
   linker writes those and not the older tables. An older system would need
   the older tables as well.
4. **What gaston says it is to Apple's headers: GCC 13, without `__clang__`.**
   Apple's headers have a path for gcc, and gaston takes it rather than
   pretend to be clang. What that path still needs is given as the macros of
   the target (`target.go`: the nullability qualifiers that the headers use
   unguarded, for one) and in the few headers that are a compiler's own to
   give, which come before the SDK's (`macos/include`, `sdk.go`). A package's
   `configure` then
   takes it for gcc on a Mac, and the differences from what it answers clang
   are tracked, each with its cause (`buildsys-config-macos.txt`).
5. **Nested functions may be called directly.** An address that would
   require a trampoline to pass the enclosing frame is rejected because
   macOS does not execute code on the stack. A function needing no enclosing
   frame can still be used through a pointer.

## What was decided on the way

- **Nothing of Apple's is shipped or copied.** The SDK is found on the Mac
  (`-isysroot`, `$SDKROOT`, `xcrun`, the command line tools), and the error
  says how to install it. The SDKs under `testdata/mac/ld` are written by
  hand. The one thing taken from Apple's toolchain at link time is clang's
  archive of helper routines (`libclang_rt.osx.a`), found beside the SDK and
  searched last, for the routines that the code of a C compiler calls and
  `libSystem` has not.
- **The reference is Apple's clang**, as gcc is for Linux: a Mac program of
  gaston is compared with what clang makes of the same source. The types,
  the calling convention and the predefined macros are clang's for this
  target, and tests compare them on a Mac.
- **The calling convention is tested on Linux too**, through a target that
  exists only for that: `arm64-apple-macos-elf`, the convention of macOS in
  the object files of Linux, where clang is at hand.
- **The linker is gaston's own**, in the same process, as for Linux. It reads
  Mach-O objects, archives, `.tbd` files and libraries, writes programs,
  libraries and plug-ins, and signs them ad hoc: the system kills an unsigned
  program. No developer identity, no notarization.
- **Debug information goes into the program.** Apple's linker leaves it in the
  object files, where lldb or `dsymutil` finds it. gaston links from objects
  that are never files, so its linker joins what they have in the segment
  `__DWARF` of the program (`macldwarf.go`). With `-g` the objects of C have
  lines, functions, variables and types in version 5 of DWARF (`dwarf5.go`),
  and those of assembly lines and labels (`asmdebug.go`), which Apple's
  linker and `dsymutil` read as they read clang's.
- **The assembler takes Apple's dialect** for this target and writes the
  object files that clang's assembler writes, byte for byte, with clang 18 as
  the one compared with on Linux. Where two versions of clang differ, the
  case is not in the table of digests.
- **Unwinding through C calls (#160).** Frame records alone gave complete
  backtraces and crash reports, but a C++ exception crossing a C call
  terminated the program. Each function now has a compact unwind entry.
  The compact frame encoding expects the caller's stack pointer at X29 + 16.
  gaston saves X29 and X30 at the bottom of the frame, below the locals,
  so every function of the C refers to a DWARF description in
  `__TEXT,__eh_frame`.
  A variable-length array or `alloca` leaves X29 stable. An over-aligned
  frame recovers the caller's stack pointer from its saved slot.
  The linker builds `__TEXT,__unwind_info` from `__LD,__compact_unwind`.
  Tests with both linkers catch exceptions through C frames and check
  destructors and register values. The trade-off is larger tables (#183).
  The compact encoding is right at a call and not in a prologue or
  epilogue, with clang too. Every function of the C therefore has an
  entry of `__eh_frame` that describes each step of the prologue, the
  body, and each epilogue, so a debugger that stops at any instruction
  finds the caller (#186). Matching clang's compact encoding would leave
  a function whose frame is the record alone undescribed at those
  instructions, and the tests of #186 ask for every function of
  `unwind_through.c`. An `asm` statement that names a callee-saved
  register has it saved around the statement, and the entry says so
  from the save until every restore of that statement, including the
  stub of an `asm goto` (#182). The saves stay around the statement
  rather than in the prologue, so a path that never runs the statement
  does not save them.
- **The default processor is `apple-m1`**: every Mac with arm64 has what it
  has, and clang says so in the macros.
- **A weak definition never begins its section (#185).** Apple's linker
  counts a weak definition twice when another file replaces it and the
  definition is the first thing of its section in a file that does not say
  `MH_SUBSECTIONS_VIA_SYMBOLS`. gaston's C objects do not say that: the
  code refers to labels in other functions, and to symbols by distance.
  Switching C objects to subsections would need every such reference as a
  relocation, which this ticket does not do. A label at the same address
  as the weak definition is not enough. When a weak definition would begin
  a section, the writer puts padding before it so that the first contents
  stay as aligned as they were at offset 0: at least 4 bytes for code, at
  least 8 for other sections, then a multiple of the section's alignment.
  The descriptors of thread-local variables are made after that padding,
  so a weak descriptor that would begin `__DATA,__thread_vars` is padded
  too. Apple's linker requires that section to be a multiple of 24 bytes,
  so the pad is one unused descriptor, not eight bytes of zeroes. The
  unused descriptor names the bootstrap of the system and a byte of its
  own in `__thread_bss`. The same rule applies to an object of assembly that does
  not say `.subsections_via_symbols`. Files that do say it are left as
  they are.
- **Linux output is checked separately.** The object files, messages
  and exit statuses in the `cmd/hostcheck` corpus stayed byte-identical.
- **Microsoft bit-fields (`ms_struct`) follow clang for this target (#181).**
  gcc for AArch64 ignores the pragma and the attribute, and so does gaston
  for Linux. clang 18 for `arm64-apple-macos13` has them: a bit-field joins
  the previous unit only if both declared types have the same size; a field
  of width zero after a bit-field aligns from the current bit when the unit
  has that same size, and from the end of the unit otherwise; `#pragma pack`
  limits the placement of a unit and not a field of width zero.
  `__attribute__((gcc_struct))` is unknown to clang 18 and is ignored with
  that warning. The test target `arm64-apple-macos-elf` follows macOS, so
  the layout tests can compare with clang on Linux. The alternative was to
  keep ignoring the request, as gcc does on AArch64; clang is the reference
  for macOS, and tinycc's `95_bitfields_ms` asks for this layout.
  `#pragma ms_struct` stays an unknown pragma for Linux, so it is silent
  unless `-Wall` asks. clang 18 and Apple clang 17 agree on the record
  layout of a packed structure with a zero-width field, and on the bytes of
  a constant initializer of it. Under `#pragma pack(1)` that field can align
  the next unit to a byte that still lies inside the previous unit: in
  tinycc's packed TEST 6 the unit of `x` and `y` begins at 5 and ends at 9,
  and both clangs report the next unit at 8. Apple clang writes the
  initializer at 8, then loads and stores at 9, and reads 0 from the
  initializer it wrote. clang 18 stores at 12. `conformance -macos` compares
  that store dump with Apple `cc`. gaston places the overlapping unit at the
  previous unit's end, so the layout, the initializer, the load and the
  store are one offset. `sizeof` of that structure is still 16, as Apple's;
  `offsetof` of `d` is 13, where Apple has 12, because `d` follows the unit
  gaston placed. The same shape under `#pragma pack(2)` still matches clang
  18: tinycc and the Mac store dump use pack(1), and the layout test
  compares pack(2) with clang 18. The alternative was a second offset for
  the load and the store, which left gaston unable to read its own static
  initializer.
- **libffi on a Mac (#180).** libffi 3.8.3 lays a small structure out on
  the stack as the compiler that builds it does, and tells Apple's
  convention from GCC's Darwin port by the compiler's name. gaston says
  it is GCC 13 (decision 4) and follows Apple's convention. The build of
  `cmd/buildsys -macos` applies
  `third-party/programs/workloads/buildsys-libffi-darwin.patch`, with
  which `configure` asks the compiler what it does. A user who builds
  libffi 3.8.3 with gaston applies the same patch. A predefined macro of
  gaston's would still leave libffi going by a name. Pretending to be
  clang is what decision 4 refuses. Documentation alone would leave a
  real user's libffi wrong. The patch is ready to offer upstream and
  stays in the repository.

## What is not there

Objective-C, C++, Swift and blocks; Intel Macs, since there is no x86 code
generator; arm64e and pointer authentication; iOS and the other systems;
universal binaries; `.dSYM`; signing with an identity; `-r`; the default runtime made of picolibc, which is for Linux; and
cross-compiling Mac programs on Linux as something that is tested: it works
for whoever has an SDK there, and the tests have only the hand-written ones.

## Where it is tested

No machine of the project is a Mac. A test either looks at what gaston writes
and runs anywhere (`debug/macho`, and readers of the linker's tables in the
tests), or needs a Mac (`needMac`) and runs in the workflow "macOS target" on
one of GitHub's, where the packages of `cmd/buildsys -macos` and the test
programs are built too. A change to this target is not checked until that
workflow has run it.
