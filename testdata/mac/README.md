# Tests of the target for macOS

gaston is written and tested on arm64 Linux. A program for macOS does not run
there, and Apple's compiler and SDK are on Macs only. So the tests of the
target for macOS (umbrella #144) are of two kinds, and `mac_test.go` in the
root has both.

- **Tests that need no Mac** look at what gaston writes: the predefined macros,
  the types, and, when it writes them, the object files and programs, which Go's
  `debug/macho` reads. They run with all the other tests, on Linux first.
- **Tests that need a Mac** call `needMac`. They ask the clang of the Mac, which
  is the reference there as gcc is on Linux, and later they will link with
  Apple's SDK and run what was made. They are skipped where there is no Mac.

- **Tests of the calling convention** (`maccall_test.go`, `maccallgen_test.go`)
  need clang and no Mac. See "The calling convention, on Linux" below.

All of them are named `TestMacOS...`:

    go test -run '^TestMacOS' .

## On a Mac

The workflow "macOS target" (`.github/workflows/macos.yml`) runs that command on
one of GitHub's Macs with Apple silicon, for every pull request and every push
to master. It sets `GASTON_REQUIRE_MAC`, with which a test that needs a Mac
fails where it would be skipped.

A change is tried on a Mac before it is merged in one of two ways.

- Open a pull request, or push to one. The workflow runs, and its log has what
  each test said (`go test -v`).
- On a Mac of your own, with Go and Apple's command line tools
  (`xcode-select --install`): check the branch out and run the command above.

## The calling convention, on Linux

macOS passes arguments otherwise than Linux does (#148; `abi.go` lists how),
and a mistake there is silent: the program links and computes something else.
The reference is clang, and clang writes the code of macOS into the object
files of Linux when its target is named `arm64-apple-macos13-elf`. gaston has
the same target, `--target=arm64-apple-macos-elf`, which is for these tests
only: it writes an object file and links none. So a function of gaston and one
of clang, both with the convention of macOS, are linked by gaston's linker and
run on Linux, on arm64 or under QEMU. The programs call nothing of a C library
but the two output functions of `testdata/abi/io.c`.

- `TestMacOSCallInterop`: the programs of `testdata/abi`, which are also run
  against gcc for Linux, and those of this directory, for every pair of gaston,
  `clang -O0` and `clang -O2` as the caller and the one called.
- `TestMacOSCallRandom`: functions with signatures made at random (integers of
  every width, floats, `__int128`, structures of every kind, up to 14 declared
  parameters, with and without `...`), called in both directions.
  `GASTON_CALL_SEEDS=400` makes that many programs instead of 12.
- `TestMacOSCallTestsSeeEachRule`: each rule is taken from gaston in turn, and
  the test that is there for it must fail.
- `TestMacOSNested`, `TestMacOSNoTrampoline`: nested functions, which have no
  clang to compare with. X18 is not changed, and a nested function that would
  need code on the stack is an error.
- `TestMacOSTypesInCode`: `char`, `wchar_t` and `long double` in code and in
  constants, against clang.

Three of the programs of `TestMacOSCallInterop` are about where the members of
a structure are, which the caller and the one called must agree on as they
do on the registers (#159). On macOS a bit-field without a name moves what
follows it to a boundary of its type and does not align its structure, as it
does by AAPCS64 (`nameless`); and a bit-field of a type that is aligned beyond
its size stays where the last one ended if it still ends in the type
(`overalign`). clang tests the fit before applying a field's own alignment,
so a field may cross a container boundary. gcc can use a naturally positioned
8-, 16-, 32- or 64-bit field directly even with an aligned typedef.
On macOS a field with an alignment of its own beyond the limit of
`#pragma pack` begins at the next bit (`packalign`). `#pragma ms_struct` and
`__attribute__((ms_struct))` ask for the Microsoft layout of bit-fields, which
clang has for this target (`msstruct`). `TestMacOSMSStructLayout` compares
`sizeof`, `_Alignof` and the bits of many such structures with clang for
`arm64-apple-macos13-elf`. Packed TEST 6 of tinycc is held to gaston's
layout, which places the unit after the zero-width field at the previous
unit's end. `TestMacOSMSStructOnMac` asks the clang of a Mac for the record
layout of the packed cases, and for the store dump of that TEST 6.

They are skipped where there is no clang (`apt-get install clang`). The
workflow "AMD64" installs it and sets `GASTON_REQUIRE_CLANG`, with which they
fail instead.

## Object files, and programs on a Mac

gaston writes the object files of macOS (#149, `macho.go`). In the tests of
`macho_test.go` a program is linked by the `cc` of the Mac, as it was before
gaston had a linker for macOS; "The programs that the linker writes" below has
the same programs linked by gaston.

- On Linux, `TestMacOSObjectFile` reads `object.c`'s object file with Go's
  `debug/macho` and compares its sections, symbols and relocations with a
  list. `TestMacOSObjectsLink` links gaston's objects with clang's, in both
  directions, with LLVM's linker for macOS, `ld64.lld` (`apt-get install lld`),
  which must have nothing to say. The program runs on no Linux.
  `TestMacOSWeakFirstObject` reads a file whose first function is weak, and
  the same for a weak variable, for zeroes, for constants, for a constant
  that holds an address, for a named section, and for a weak thread-local
  variable: no weak definition is at offset 0, including the descriptor in
  `__thread_vars`. That section stays a multiple of 24 bytes: the pad is
  one unused descriptor. A weak `.quad` that is first of an assembly section stays
  8-aligned. A file whose first thread-local is not weak is not padded in
  `__thread_vars`. `TestMacOSWeakFirstLink` links each with gaston's linker.
- On a Mac, the tests named `TestMacOSRun...` compile with gaston, link with
  `cc`, run, and compare with what clang's program prints: `hello.c` (the first
  program, M1 of #144), every program of `TestMacOSCallInterop` and the random
  functions of `TestMacOSCallRandom` as real programs of macOS, and
  `libc_*.c`, which calls `printf`, `vprintf` and `sscanf` of the C library.
  `TestMacOSRunWeakFirst` links with `cc` and with gaston a C file of
  gaston's whose first function is weak and another file that defines the
  function, and the program calls the other file's; the same for a weak
  variable that is the first of `__data`, for the other kinds of
  section, and for a weak thread-local variable.

## Assembly

gaston assembles for macOS what it assembles for Linux: `.s` and `.S` files,
and the assembly of a C file, at file scope and in `asm` statements (#158,
`asmmacho.go`). The instructions are the same. The rest is as Apple's
assembler has it, which is LLVM's: an address is taken with `@PAGE` and
`@PAGEOFF`, `@GOTPAGE` and `@GOTPAGEOFF`, `@TLVPPAGE` and `@TLVPPAGEOFF`; a
section is named by its segment and its own name; a label that begins with
`L` is not a symbol; `;` begins a comment. What ELF alone has (`:lo12:`,
`.type`, `.size`, `.hidden`) is an error that says what macOS has in its
place. `asmmacho_test.go` has the tests, and `testdata/mac/asm` their files.

The reference is clang, which assembles for macOS on any host
(`apt-get install clang`). gaston's object file is to be the one of LLVM's
clang 18, byte for byte, but for the version of the SDK in
`LC_BUILD_VERSION`: clang has none to say where no SDK is, and gaston says
the oldest system then. Apple's clang on a Mac is another version of the same
assembler, and there the object files are compared by what they say: the
sections with their bytes, the symbols, the relocations, and the tables that
only assembly asks for.

- `TestMacOSAsmObjects`: `asm/objects.txt` has a line for each directive,
  operator and relocation, with the SHA-256 of clang 18's object file, or
  `refused`. gaston's object file has that digest on every host. Another
  clang than 18, Apple's on a Mac, assembles each line as well, and the two
  object files are compared by what they say. A line is added with any first
  word and `GASTON_UPDATE_MAC_ASM=1` where clang 18 is.
- `TestMacOSAsmRefused`, `TestMacOSAsmSaid`: what is an error, and that it
  says why; and what gaston takes with a warning. Where gaston is stricter
  than clang, the test says so: a build version for another system, `@GOT`
  in a word that no relocation fits, a listed symbol set to one that the file
  does not define, sections of stubs. And where its object file is another
  than clang's:
  - A value that is loaded with `ldr Wn, =value` and with `ldr Xn, =value`
    has an entry of 4 bytes and one of 8 in the literal pool. clang 18 has
    one entry for both, of the size of the first load, and so loads 8 bytes
    of an entry of 4. For loads of one size the pool is clang's: one entry
    for a number or a symbol however often it is loaded, and one for each
    load of anything else.
  - A symbol that no directive lists and that is set to one that the file
    does not define (`.set _a, _f`): clang writes `_a` as an indirect symbol
    of this file alone, and `_f` undefined. gaston writes `_f`, so that a
    linker looks for it, and no indirect symbol.
  - `.cfi_def_cfa` with a negative offset: clang writes the offset as a
    number without a sign, which an unwinder reads as a very large one.
    gaston writes the signed form of the instruction, as it does for ELF.
  - `.cfi_val_offset`, which clang 18 does not know, is taken.
  - `.cfi_sections .debug_frame` writes nothing, where clang writes
    `__DWARF,__debug_frame`: `__eh_frame` says the same.
  - `.cfi_lsda` with an encoding that is not of 8 bytes (0x1b, 0x9b) is
    refused. clang writes the address of the table into the function's
    entry of `__compact_unwind` in as many bytes as the encoding has, so
    the entry is of 28 bytes and not of 32, and no linker reads the section.
  - If one frame uses `.cfi_lsda 0, sym` and another has no handler
    table, clang 18 shares a CIE between them. If the frame without a
    table comes first, the CIE lacks the `L` that tells the unwinder to
    read the table address. gaston keeps the two CIEs separate.
  - `.cfi_personality` with an encoding of 8 bytes (0, 0x9c) is accepted
    for a compact entry alone and refused when it needs `__eh_frame`.
    clang writes the routine as the distance to its entry in the table of
    addresses whatever the encoding says, in as many bytes as the encoding
    has, and no linker takes that distance in 8. With an encoding of 4
    bytes gaston writes what clang writes.
  - `@GOT` of a local label (`.cfi_personality 155, Lp`, `.long Lp@GOT - .`)
    is taken where a symbol that a linker sees is at the label's place, and
    names that symbol, as clang does. clang takes a label that is further
    on as well, and names the symbol before it: the program then has the
    address of that symbol. gaston refuses it.
  - A weak definition that would begin its section, in a file that does
    not say `.subsections_via_symbols`, is written after padding that
    keeps the first contents as aligned as they were (at least 4 bytes
    for code, at least 8 otherwise), so that Apple's linker can replace
    it (#185). The same padding is put before a weak thread-local
    descriptor that would begin `__DATA,__thread_vars`. clang leaves the
    definition at the start of the section.

  And one case in which two clangs differ: the difference of a symbol that
  is set to a label and another symbol in what the same symbol begins
  (`.set _a, _f`, `.alt_entry _g`, `.quad _a - _g`). clang 18 writes the two
  relocations of a difference, and gaston does; the clang of Xcode 16.4
  takes the number. What a linker makes of the two is the same.
- `TestMacOSAsmOfCompiler`: clang compiles `asm/compiled.c` to assembly at
  three levels of optimization, and gaston assembles that to clang's object
  file, with the tables for the unwinder and without them
  (`-fno-asynchronous-unwind-tables`).
- `TestMacOSAsmCommand`: a `.S` file sees the macros of the target; `-Wa,`
  options; `-S`.
- `TestMacOSAsmUnitObject`: `asm/unit.c`, a C file with assembly in it. What
  its object file says is `asm/unit.want`, and it links with `asm/unit_more.s`.
  A call in assembly to a function that other files see, a weak one among
  them, is a relocation as a call in C is; one to a function of the file
  alone is not.
- `TestMacOSAsmUnitStrings`: the string literals of a C file are in
  `__TEXT,__cstring` with or without assembly in the file, and what the
  assembly adds is all that differs.
- `TestMacOSAsmStatements`: an `asm` statement. X18 is the system's on macOS:
  gaston warns where a statement clobbers it or has an operand in it. clang
  warns of the first only.
- `TestMacOSAsmPackages`: the assembly that OpenSSL 3.0.15 (13 files, written
  by its perl scripts for `ios64`), GMP 6.3.0 (32 functions of `mpn/arm64`,
  through m4) and libffi 3.8.3 (`sysv.S`) have for arm64 macOS. The sources
  are not in the repository: the test takes them where
  `third-party/programs/fetch.sh` puts them, or under `$GASTON_ASM_SOURCES`,
  and is skipped without them. The configuration that each package's
  `configure` would write is in the test, written by hand. libffi's file has
  directives for the unwinder, and its object file has clang's sections for
  them.
- `TestMacOSAsmLinks`, on any host: gaston compiles, assembles and links
  `asm/run_main.c`, `asm/run_asm.s` and `asm/run_cpp.S`, and the program is in
  order (`checkMacProgram`). The C file has a weak function that the file of
  assembly defines too: the call in C and the call in an `asm` statement both
  reach the one of the assembly.
- `TestMacOSAsmRuns`, on a Mac: that program prints `asm/run.want`, made by
  gaston alone, by `cc`, and with the file of assembly assembled by one and
  the rest by the other.
- `TestMacOSAsmPrograms`, on a Mac: five programs of `testdata/asm`, those
  that are not of Linux alone, print what they print on Linux.

## Thread-local variables

`mactls_test.go` (GAST-150). macOS has no distance from a thread pointer: a
thread-local variable has a descriptor of three words, and the code calls the
function that the descriptor names to get the address of the thread's copy.

- The program is `tls_main.c` with `tls_other.c`: four threads and the first
  one write their own copies of variables that begin with a value and as
  zero, of the same file, of the other file and of one function. What it
  prints is `tls.want`. Nothing in it depends on the system: it is what the
  program prints on Linux compiled by gcc, by clang and by gaston.
- `TestMacOSThreadObject`, on any host: the sections (`__thread_data`,
  `__thread_vars`, `__thread_bss`), the symbols and the descriptors are those
  of clang's object file, and the code reaches the same variables by the same
  two relocations.
- `TestMacOSLinkPrograms` links the program on any host, with both files of
  gaston and with one of clang in each direction.
- `TestMacOSRunThreads`, on a Mac: the program with each file compiled by
  gaston, by clang `-O0` and by clang `-O2`, linked by the `cc` of the Mac and
  by gaston, prints `tls.want` in all nine pairings; the one of clang alone is
  among them.
- `TestMacOSThreadErrors`: the address of such a variable is no constant, the
  variable cannot be put in a section of the program's choosing, and the
  relocations of ELF's own descriptors, which assembly may ask for, are not
  taken for those of an access here.

## What else an object file says

`macattr_test.go` (GAST-151): constructors and destructors, sections that the
program names, weak references, symbols for the program only, symbols that a
linker keeps, tentative definitions.

- macOS has a list of what runs at the start, `__DATA,__mod_init_func`, and
  none for the end that a compiler still writes. A destructor is registered
  for the end by a constructor that the compiler makes, one for each priority,
  as clang's `__GLOBAL_init_101`; it calls `__cxa_atexit` (`macinit.go`).
- A section has the name of its segment before its own, as `"__DATA,__mine"`,
  with a type and attributes after it if the program gives them. The linker
  defines the two ends of one as `section$start$__DATA$__mine` and
  `section$end$__DATA$__mine`.
- `weak_import`, and `availability` from a macOS later than the one that the
  program is for, make a reference weak: the address is null where the
  symbol is missing. `used` and `retain` mark a symbol for the linker to
  keep. Mach-O has no alias: the attribute is an error, in clang's words.
- The program is `attr_main.c` with `attr_other.c`, and prints `attr.want`: on
  Linux too, compiled by gcc, by clang and by gaston, where only the names of
  the sections are others (`attr.h`).
- `TestMacOSAttrObject`, on any host with clang: the sections with their
  flags, the symbols, the order of the constructors and the order in which
  the destructors are registered are those of clang's object file.
- `TestMacOSAttrOrder`: priorities, and a function inside another one.
- `TestMacOSSectionNames`: the names that clang takes, read as it reads them,
  and those that it refuses, refused in its words; clang is asked for both.
  A section that a compiler for macOS has itself, as `__DATA,__mod_init_func`
  or `__DATA,__bss`, is of its type without the program saying so. What
  gaston refuses and clang takes is listed there: a section of a type that a
  linker fills or that thread-local variables have, `ifunc`, and `weakref`.
- `TestMacOSAttrSymbols`: what each attribute and option makes of a symbol,
  beside clang. Two differences are said there: clang puts what a file
  defines without a value into `__DATA,__common`, gaston into `__DATA,__bss`,
  and a linker puts both in one place.
- `TestMacOSLinkPrograms` links the program on any host, with both files of
  gaston and with one of clang in each direction; and `ld/link_*` compiled by
  gaston.
- `TestMacOSRunAttrs`, on a Mac: the program in nine pairings of gaston,
  clang `-O0` and clang `-O2`, linked by the `cc` of the Mac and by gaston.
- `TestMacOSRunMissing`, on a Mac: `attr_missing.c` refers to a function and
  a variable that no library has; it starts, and finds null addresses.

## What a program has at run time

`macruntime_test.go` (GAST-152). For Linux gaston's linker brings code of its
own when a program needs it, and the code generator calls it by name. On
macOS nothing is linked in: every name that an object file refers to is the
program's, the linker's or the system library's (`libSystem`).

| What a program uses | For Linux | For macOS |
|---|---|---|
| Arithmetic, comparison and conversion of `long double` | Calls of `__addtf3` and the like, which the linker has (`quadrt.go`) | A `long double` is a `double`: instructions |
| Product and quotient of complex numbers | Code of gaston's in the object file (`__gaston_muldc3`, ...); for `long double` the linker's `__multc3` and `__divtc3` | The code in the object file, for `long double` too |
| Division and conversion of `__int128` | Instructions | The same. clang calls `__divti3` and the like, which `libSystem` has |
| `__builtin_powi` | Code in the object file | The same. clang calls `__powidf2` |
| Exchange, fetch-and-modify, compare-and-swap | Calls of `__aarch64_cas8_acq_rel` and the like, which choose at run time (`lseatomics.go`) | The single instructions (`casal`, `swpal`, `ldaddal`, ..., `caspal` for 16 bytes): every processor that runs macOS has them, and clang has them so |
| `setjmp`, `longjmp` | The linker's, or the C library's | `libSystem`'s |
| `__builtin_setjmp`, `__builtin_longjmp` | Instructions | The same. clang has them not for this processor |
| `__builtin___clear_cache` | `__clear_cache`, which the linker has (`clearcache.go`) | `__clear_cache` of `libSystem`, as clang |
| A function of the C library by its `__builtin_` name | That function | That function, with the `_` that a C name has: `_memcpy`, `___memcpy_chk` |
| A structure copied or cleared, `alloca`, an array of variable length | Instructions | The same |
| A thread-local variable | A distance from the thread pointer | `__tlv_bootstrap` of `libSystem` (GAST-150) |
| A destructor | `.fini_array` | `__cxa_atexit` of `libSystem`, with the linker's `__dso_handle` (GAST-151) |
| `-finstrument-functions` | The hooks, which are the program's | The same |
| A nested function whose address is taken | Code on the stack, and `__clear_cache` | Refused: the stack is never executable (GAST-148) |
| An atomic object of 16 bytes with the `__atomic_` forms | Refused: the locks of libatomic are not provided (the `__sync_` forms are done) | The same; clang has instructions for it |
| An atomic object of another size than 1, 2, 4, 8, 16 bytes | Refused, for the same reason | The same; clang calls `__atomic_load` and the like of `libSystem` |
| `-fstack-protector` | Ignored with a warning | The same |

- `TestMacOSRuntimeNames`, on any host: a program for each row, and what its
  object file refers to. A name that only the linker for Linux has fails the
  test, and so does one that the program did not write and that the
  inventory there (`macRuntimeNames`) has not got. Where clang refers to the
  same names, clang's object file is read beside it. The atomic operations
  are looked for as instructions.
- `TestMacOSRuntimeLongDouble`: the tests of `long double` and of complex
  numbers that Linux has (`testdata/quad`, `testdata/complex`), compiled for
  macOS: none refers to the arithmetic of 16 bytes.
- The program is `runtime_main.c` with `runtime_other.c`, and prints
  `runtime.want`: on Linux too, compiled by gcc and by clang, and by gaston
  with `-musl` where gcc links the object files with its C library (the
  checked functions are not musl's, and a `long double` has to be the 16
  bytes that the library prints). No test runs it on Linux. Four
  threads count on what they share, each file with its own forms
  (`__atomic_`, `__sync_`), and a count that another thread came between
  would be seen in the sums.
- `TestMacOSLinkPrograms` links the program on any host, with both files of
  gaston and with one of clang in each direction.
- `TestMacOSRunRuntime`, on a Mac: the program in nine pairings of gaston,
  clang `-O0` and clang `-O2`, linked by the `cc` of the Mac and by gaston.
  clang is given no option that keeps it from the library, so its object
  files call `libSystem` where gaston's have instructions or code of their
  own. For what `libSystem` has not, as the quotient of complex numbers,
  clang has an archive of its own (`libclang_rt.osx.a`), which the `cc` of a
  Mac links every program with. gaston's object files need nothing of it;
  where one of clang's does, gaston's linker is given the archive by name.
- `TestMacOSRunHooks`, on a Mac: `runtime_hooks.c` with
  `-finstrument-functions` prints `runtime_hooks.want`.

## The headers

The headers of a program for macOS are Apple's, of the SDK, and the SDK is on
Macs only (#147, `sdk.go`). gaston looks for it as clang does: `-isysroot`,
then `$SDKROOT`, then `xcrun --show-sdk-path`, then the place of the command
line tools. The headers that are a compiler's own (`<stdarg.h>`,
`<stddef.h>`, `<float.h>`, `<arm_neon.h>` and the like) are in the binary, in
`macos/include`, and are searched before the SDK's.

- On Linux, `TestMacOSSDKSearch` makes an SDK of its own in a temporary
  directory. Nothing in it is Apple's: it has what the search looks at, and
  what Apple's headers write that is not ISO C, each as they write it (the
  availability macros, `__asm` names, nullability, `#pragma clang`).
  What a run on a Mac finds missing is added there, so that it is tested on
  Linux from then on.
- On a Mac, `TestMacOSSDKHeaders` compiles each header of `usr/include` and
  `usr/include/sys` of the SDK alone, and gaston has nothing to say of any
  that clang takes. Two that clang cannot take without blocks are named in
  the log and left out.
- On a Mac, `TestMacOSSDKLayout` (`maclayout_test.go`) makes a program for
  each of five groups of headers. It prints the size and alignment of their
  types, where the members are, and their constants: about 1,000 lines, and
  gaston's program prints what clang's prints. A name in its lists that the
  SDK does not have fails the test, since it would compare nothing.

To the headers gaston is GCC 13 and not clang: it does not define `__clang__`
or `__BLOCKS__`. It does say that `__has_feature` is defined, with 0 for
every feature, because the headers keep only that branch up
(`macosOperator` in `preproc.go` has the reason).

## What the linker reads

gaston's linker for macOS reads its inputs and finds every symbol (#153,
`macldobj.go`, `macldar.go`, `macldtbd.go`, `maclddylib.go`,
`macldresolve.go`). `macld_test.go` has the tests of that half, and
`testdata/mac/ld` their files.

- On Linux the inputs are made by gaston, by clang and by LLVM's tools for
  Mach-O (`apt-get install clang lld llvm`): object files, archives in each
  form that `llvm-ar` and `llvm-libtool-darwin` write, and libraries that
  `ld64.lld` links. What the readers say of a file is compared with what
  `llvm-nm`, `llvm-objdump` and `llvm-readtapi` say of it, or with a list.
  `gaston -ar` writes an archive of macOS for object files of macOS, and
  LLVM's linker links it.
- `ld/sdk` is an SDK of the tests' own, with nothing of Apple's: `.tbd` files
  in both forms (YAML and JSON) that say what the SDK's say, with a C library
  that hands on four others. `TestMacOSResolve` links a program against it.
- On a Mac, `TestMacOSAppleInputs` makes the same inputs with Apple's `ar`,
  `libtool` and `ld`, and reads them; Apple's `ld` links gaston's archive
  into a program that runs. `TestMacOSResolveSDK` links with the real SDK:
  what gaston finds for a program is what `dyld_info -fixups` shows of the
  program that `cc` makes of the same object files.
- `ld/apple` keeps what Apple's tools made, so that the readers are tested
  on it on Linux too (`TestMacOSAppleInputsKept`). The workflow keeps the
  files of each run as the artifact `apple-inputs`; to take newer ones:

      rm -r testdata/mac/ld/apple
      gh run download <run> -n apple-inputs -D testdata/mac/ld/apple

## The programs that the linker writes

The second half of the linker lays a program out, sets its references, and
signs it (#154, #155; `macldout.go`, `macldfixup.go`, `macldsyms.go`,
`macldsign.go`, and `macldrive.go` for the options). `macldout_test.go` has
its tests.

No Linux runs what it writes, so on Linux the tests read it.

- `checkMacProgram` is a checker of the tests' own. It reads the program with
  Go's `debug/macho` and by itself, and takes nothing from the linker but
  where each section went: the segments and sections; every word that dyld is
  to set, by following the chains; every reference of every object file, by
  decoding the instruction or the word that the program has there now (a
  call to a library must reach a stub whose entry of the table dyld sets to
  that symbol); the symbol table, the indirect symbols, the exports and the
  starts of the functions; and the signature, whose digests it takes again.
- LLVM's tools read the program too (`llvm-otool`, `llvm-objdump --macho`),
  and LLVM's linker links the same files: `TestMacOSLinkPrograms` requires
  that both programs take the same symbols from the same libraries in the
  same sections, and have the same symbols.
- The programs: `hello.c`; programs of two files, of gaston and of clang; and
  `ld/link_*`, which clang and gaston compile and which has one of each thing that a
  linker has to get right: addresses in data, of the program and of a
  library; thread-local variables, of this file, of another, with and
  without a first value; a constructor; tentative definitions; a weak
  definition and a weak reference; a hidden symbol; an archive; a distance
  between symbols and a distance to the table of addresses, in assembly.
- `ld/linksdk` is a second SDK of the tests' own, with the symbols of
  `libSystem` that these programs need.
- `TestMacOSLinkSameBytes` links object files that the repository keeps
  (`ld/apple`), so that nothing of the host is in the program, and compares
  its digest with one that is written in the test: the same bytes on arm64
  and on AMD64, on Linux and on a Mac.
- `TestMacOSLinkOptions`, `TestMacOSLinkErrors`, `TestMacOSLinkCommand`: what
  the options change, what is refused, and the command from sources to a
  program.

That the checker sees a mistake was tried by making nine in the linker, one at
a time (an address off by a few bytes in a stub, in a chain, in a distance, in
the place of a thread-local variable, ...): each failed at least 8 tests.

On a Mac the programs run.

- `TestMacOSLinkRuns` is M2 of #144: `gaston hello.c -o hello` with no tool of
  Apple's, and the program prints its lines. Apple's tools read it (`otool`,
  `nm`, `size`, `dyld_info`), and `codesign --verify` takes its signature,
  which `codesign -d` shows as ad hoc and signed by the linker. After `strip`
  it runs.
- What the system makes of the signature is asked beside the same program
  linked by `cc`: with one byte of a string changed, and linked with no
  signature at all (`-Wl,-no_adhoc_codesign`). `codesign --verify` must
  refuse all four, and the system must do with gaston's what it does with
  `cc`'s. Whether it runs them is not asked, because it is not the same
  everywhere: the Mac of the CI has System Integrity Protection off (the test
  logs `csrutil status`), and runs all four. A Mac as Apple ships it is
  expected to refuse them, and no run of these tests has been on one yet.
- That the system reads the digests is shown another way, which holds on
  every Mac. A signature can ask to be held to, with the flags `hard`, `kill`
  and `enforcement` of its code directory. Nothing signs the directory of an
  ad hoc signature, so the test sets the three flags in a copy of the program
  (`strictSignature`; `TestMacOSLinkStrictSignature` checks on any host that
  nothing else changes), and the digests stay the linker's. That copy must
  run. With one byte changed it must not: on the Mac of the CI the system
  kills it, as it kills the same copy of the program that `cc` linked.
- `TestMacOSLinkRunsFeatures`: `ld/link_*`, compiled by the clang of the Mac,
  prints the same linked by gaston as linked by `cc`.
- `TestMacOSLinkRunsInterop`, `TestMacOSLinkRunsRandom`,
  `TestMacOSLinkRunsTypes`: the tests named `TestMacOSRun...` again, with
  gaston's linker where those have `cc`.

### What a debugger reads

The linker joins the debug sections of the object files in the segment
`__DWARF` of the program (`macldwarf.go`), which Apple's linker does not do:
there they stay in the object files.

- `TestMacOSDebugSections` links the two files of `testdata/debug`, compiled by
  clang with DWARF 3, 4 and 5, and reads the program with Go's `debug/dwarf`:
  every unit, function, structure and line must be where the object file alone
  has it. `llvm-dwarfdump --verify` must find nothing wrong, and `-s` and
  `-Wl,-S` must leave the segment out.
- `TestMacOSDebugDamaged` cuts and changes each debug section at every byte.
- On a Mac, `TestMacOSRunDebugClang` links clang's objects, deletes them, and
  has lldb stop at a line and print variables of two functions.

With `-g` gaston writes lines, functions, variables and types, the same for
both systems (`debugline.go`, `debugtypes.go`, `dwarf5.go`, `dwarf5_test.go`):

- `TestDebugSameCode` compiles files of the corpus with `-g` and without, and
  compares the sections, symbols and relocations of the code.
- `TestDebugVerify`, `TestDebugPaths` and `TestDebugLevels` read objects for
  both systems with Go's `debug/dwarf` and with `llvm-dwarfdump --verify`.
- `TestDebugTypes` reads the type and the place of every variable of
  `testdata/debug/values.c` with Go's `debug/dwarf`, for both systems.
  `TestDebugGDBValues` and `TestDebugLLDBValues` stop in each of its functions
  and compare the values that gdb and lldb show, and
  `TestMacOSRunDebugValues` does it on a Mac.
- `TestDebugGDBSteps` and `TestDebugLLDBSteps` go through
  `testdata/debug/steps.c` with gdb and lldb on Linux.
  On a Mac, `TestMacOSRunDebugSteps` does it with lldb, in a program that
  gaston linked and in one that Apple's linker did, and expects the same lines.
- `TestDebugAssembly` and its like (`asmdebug_test.go`) do the same for a file
  of assembly (`asmdebug.go`), and `TestMacOSRunDebugAssembly` goes through
  `testdata/debug/asm.S` with lldb on a Mac.

## Libraries and plug-ins

The linker makes two more kinds of file (#156; `macldout.go`,
`macldexport.go`): a library that programs are linked with (`-dynamiclib`,
`-shared`) and a plug-in that a program loads when it runs (`-bundle`). They
are a program's file with three differences: no `__PAGEZERO`, and the
addresses begin at 0; no `LC_MAIN` and no loader; and a library says the name
that programs name it by (`LC_ID_DYLIB`).

| What the command says | What comes of it |
|---|---|
| `-dynamiclib`, `-shared`, `-Wl,-dylib` | A library |
| `-install_name NAME` | The name that a program which is linked with the library names it by; without it, the file as the command names it. `@rpath/`, `@loader_path/` and `@executable_path/` in it are dyld's to read, with the directories of `-rpath` |
| `-current_version N`, `-compatibility_version N` | The two versions of the library |
| `-bundle` | A plug-in |
| `-bundle_loader PROGRAM` | What the plug-in leaves undefined is looked for in that program first, and is then bound to the program that loads it |
| `-undefined dynamic_lookup` | What nothing defines is looked for in everything that is loaded, when the file is |
| `-exported_symbols_list FILE`, `-exported_symbol NAME` | Only these are exported. One that nothing defines is an error; one that a file hides is a warning |
| `-unexported_symbols_list FILE`, `-unexported_symbol NAME` | These are not exported |
| `-headerpad_max_install_names` | Room after the load commands for every name of a library to grow to 1024 bytes, which `install_name_tool` needs |
| `-single_module`, `-twolevel_namespace` | Nothing: it is what the linker does |
| `-flat_namespace` | A warning: the symbols stay bound as without it (see "The command as build systems use it") |

`macdyn_test.go` has the tests, and `dyn.h` says what the test program is: two
libraries, of which one uses the other and exports by a list; a plug-in in two
links; and the program, which starts threads, loads the plug-ins, calls them,
closes them, and asks `dlsym` what it finds.

- On Linux, `TestMacOSLinkLibraries` links the five files from gaston's object
  files and from clang's. Each is checked by `checkMacProgram`, which knows
  the three kinds; LLVM's tools read it; and LLVM's linker links the same
  object files against the libraries and the program that gaston's linker
  made, so it reads those too. Both linkers must take the same symbols from
  the same places and leave the same symbols.
- `TestMacOSLinkLibraryOptions` and `TestMacOSLinkLibraryCommand`: the
  options, from the linker and from the command, and what is refused.
- On a Mac, `TestMacOSRunLibraries` runs the program in six ways: all of it
  made by gaston; all of it by Apple's clang and linker; gaston's libraries
  with Apple's program and plug-ins; Apple's libraries with gaston's; gaston's
  object files linked by Apple's linker; and clang's linked by gaston's. It
  prints `dyn.want` each time: the constructors of the libraries run before
  the program's, every thread has its own copy of a thread-local variable of
  a library and all three files mean the same one, a plug-in calls back into
  the program, and its destructor runs when the program closes it. Apple's
  tools read every file that gaston's linker made (`otool`, `nm`,
  `dyld_info`), and `codesign --verify` takes its signature.
- `TestMacOSRunRenamedLibrary`: `install_name_tool -id` gives a library of
  gaston's a longer name. The library still loads, its signature still
  verifies, and a program that is linked afterwards names it by the new name.
- `TestMacOSRunChangedLibrary`: one byte of a library is changed. `codesign`
  refuses it, and the system does with gaston's library what it does with
  Apple's.
- `TestMacOSRunFramework`: a program that calls CoreFoundation, linked with
  `-framework CoreFoundation`.

## The unwinder

A C program runs without an unwinder, and on macOS one walks its stack all
the same: an exception of C++ or Objective-C that is thrown in what a C
function called passes through the frame of that function, and `backtrace()`,
a debugger and the report of a crash name the callers. gaston writes the
tables that the unwinder of the system reads (#160): the two sections of an
object file (`machounwind.go`; for assembly `asmcfi.go`), and the table of a
program, a library or a plug-in (`macldunwind.go`). `macunwind_test.go` has
the tests.

What was measured on a Mac before any table was written: `backtrace()`, a
handler of `SIGSEGV` and the report of the system all named the functions of
a program of gaston's, since they follow the frame records, which gaston's
code has. The exception did not pass: with no table the unwinder stops at the
first frame of C, and the program ends in `std::terminate`. So did a program
of clang's alone that gaston's linker had linked. The tables are for that.

- An object file has an entry of `__LD,__compact_unwind` for every function
  of the C code. The entry of a function says its frame in one word, the
  encoding, of which there are a few kinds. The kind with a frame record
  (`0x04000000`) says that the record is at the top of the frame, where
  clang puts it. gaston's record is at the bottom, with the variables above
  it, so the word would fit a function of gaston's only when its frame is
  the record alone. Every function of the C has the encoding `0x03000000`,
  "see `__TEXT,__eh_frame`", and an entry there in the call frame
  instructions of DWARF, which say exactly where the caller's stack pointer
  and the two registers are. A frame that is aligned to more than 16 bytes
  keeps the caller's stack pointer in a slot, and its entry says to read it
  there. An array of variable length and `alloca` change nothing: they move
  the stack pointer, and the frame is found from X29. gaston's C keeps
  nothing in the other registers that a function saves for its caller,
  except around an `asm` statement that names one of them. clang, for the
  same C, has `0x04000000` with the pairs of registers that it saved, and
  `0x02000000` with the size of the frame for a function that calls
  nothing; clang's own assembler, given the directives for a frame of
  gaston's shape, writes `0x03000000` too.
- The compact encoding describes a function as a whole, after the
  prologue and before the epilogue. A debugger that stops at any other
  instruction needs the steps, which only DWARF can say. Every function
  of the C therefore has the encoding `0x03000000` and an entry of
  `__eh_frame` that describes each instruction of the prologue and of
  every epilogue (#186). The object of `unwind_through.c` has 576 bytes
  of `__eh_frame` where it had 344. An `asm` statement that clobbers a
  callee-saved register has that register saved around the statement,
  and the entry says where from the save until every restore of that
  statement, including the stub of an `asm goto` (#182).
- The cost is an entry of `__eh_frame` for every function of the C, where
  a frame that is the record alone had none. Fifty functions that only
  call the one before them have 2816 bytes of `__eh_frame` in the object
  file, where they had 2016. The program of `unwind_stack.c` had 116
  bytes of `__unwind_info` and 296 of `__eh_frame` for its 7 functions
  with the tables that described calls, and clang's has 96 bytes of
  `__unwind_info`.
- The directives of assembly (`.cfi_startproc` and the rest) give the same
  two sections, as clang 18 writes them byte for byte: the encoding that
  LLVM computes from the directives, the routine and the table of handlers
  (`.cfi_personality`, `.cfi_lsda`), and an entry of `__eh_frame` only where
  the encoding cannot say the frame. `.cfi_sections .debug_frame` writes
  nothing for macOS, where clang writes `__DWARF,__debug_frame`. `.loc` and
  `.file` are read and dropped unless `-g` asks for debug information.
- The linker makes `__TEXT,__unwind_info`: every function in the order of
  the addresses, with its encoding, the routines that read tables of
  handlers (through the table of addresses, at most three), and where the
  table of handlers of each function is. An encoding that says "see
  `__eh_frame`" gets the place of the function's entry there, which the
  linker reads from the section after its references are set. Code that no
  file describes has an entry with the encoding 0, at which the unwinder
  stops. `__eh_frame` is copied whole, and a function that an entry there
  names is the one of the entry's own file: a weak definition that another
  file's replaced stays in the program as code that nothing calls, with
  what its file says of it in both sections. (Apple's linker leaves out
  what is said of it, and the code as well where the file says
  `.subsections_via_symbols`; of an object file of gaston's C, which does
  not, it keeps the code, and the entry of the function before it holds
  for it. LLVM's leaves out the code and keeps the entry of `__eh_frame`,
  which is then a second one of the definition that is called, with the
  frame of the other.) A routine for handlers has
  to be named as clang names it, by the encoding `0x9b`; LLVM's linker
  refuses another too. With `-no_compact_unwind` the program has no
  `__unwind_info` and keeps `__eh_frame`, as with Apple's linker.
- What Apple's linker does and gaston's does not: the form of a page with 4
  bytes for a function, functions that follow one another with one encoding
  put into one entry, and leaving out the entries of `__eh_frame` that
  nothing needs. The tables are larger for it, and say the same.

The tests:

- `TestMacOSUnwindObject`, on any host: the test reads the two sections of
  an object file itself, and the instructions of each function. What
  the sections say of the function, run as an unwinder runs the call frame
  instructions, is where the caller's stack pointer, X29 and X30 are at
  every instruction: each step of the prologue, the body, and each
  epilogue. `unwind_through.c` has a frame of each shape.
- `TestMacOSUnwindAsmSaved`, on any host: a function with an `asm` that
  clobbers X19 and D8. Inside the statement the entry says where both are
  saved; after it they are in their registers. A function with two such
  statements in a row describes each save on its own. An `asm goto` that
  clobbers X19 still names X19 as saved at the stub's restore, and not
  after it.
- `TestMacOSUnwindSharedEntry`: the entry that the functions of C code share
  in `__eh_frame` is the one that the assembler writes.
- `checkMacProgram`, by which every test that links a program reads it,
  looks each function of each object file up in `__unwind_info` as the
  unwinder does, and expects what the object file says of it: the encoding,
  the entry of `__eh_frame`, the routine by the word that dyld sets for it,
  and the table of handlers. Nothing else is in the table.
- `TestMacOSUnwindPrograms`, on any host: C++ of clang's with handlers
  around the C of `unwind_through.c`, compiled by gaston and by clang;
  1200 functions, which are three pages; assembly with a routine of its
  own, and with entries in a section that lacks the attribute of clang's; a
  function of the assembly of a C file; a weak definition that another
  file's replaces, and a weak name for code that has another name too; and
  a function of no bytes. LLVM's tools read each table, and it says of
  every function what the table of LLVM's linker says. `ld/linksdk` has a
  `libc++` with the eight symbols that the C++ needs.
- `TestMacOSUnwindErrors`: what the linker refuses of these sections.
- `TestMacOSUnwindStack`, on a Mac: `unwind_stack.c`, four calls deep,
  linked by gaston and by `cc`. `backtrace()` and `backtrace_symbols()` name
  the four functions and `main`, from the function and from a handler of
  the signal; the program dies of a write through a null pointer, and the
  report that the system writes in `~/Library/Logs/DiagnosticReports` names
  them; `dyld_info -unwind`, `objdump --unwind-info` and `unwinddump` read
  the table, and it has the functions.
- `TestMacOSUnwindException`, on a Mac: `unwind_throw.cc`, compiled by
  `clang++`, calls `through()` of `unwind_through.c`, which calls back, and
  what is called throws. The exception passes through the eight frames of
  the C to the handler, the destructors on the way run, and the registers
  that the C++ kept values in have them again. The C is gaston's or
  clang's, and the linker gaston's or Apple's: four programs that print
  `unwind_throw.want`.
- `TestMacOSUnwindLLDB`, on a Mac: `lldb --batch` stops at the first
  instruction and at the `ret` of `fourth` in `unwind_stack.c` and names
  `third`, `second`, `first` and `main`. The `ret` is found in the stopped
  process. With gaston's linker and with Apple's.
- `TestMacOSUnwindAsmException`, on a Mac: C++ of clang's keeps values in
  X19 to X28 and calls C of gaston whose `asm` changes those registers
  and then calls C++ that throws. The handler finds the values. With
  gaston's linker and with Apple's.

## The command as build systems use it

A program is built for macOS by setting `CC`, and what then runs the compiler
is libtool, autoconf, CMake or Meson, each with rules for "darwin" (#157;
`macldrive.go`, `identity.go`, `sdk.go`).

| What a build passes or asks | What gaston does |
|---|---|
| `-arch arm64`, `-mmacosx-version-min=`, `-isysroot`, `-iframework`, `-F`, `-framework`, `-dead_strip`, `-Wl,-dead_strip_dylibs`, `-Wl,-search_paths_first`, `-Wl,-rpath,`, `-Wl,-x`, `-fno-common`, `-pthread`, `-Qunused-arguments` | Taken, as before or with nothing to do |
| `-Wl,-S` | The program goes without the debug information of its objects |
| `-Wl,-force_load,ARCHIVE`, `-all_load` | Every member of the archive, or of every archive, is taken: how libtool puts one library into another. Such a link may have no other file |
| `-flat_namespace`, and with it `-undefined suppress` | A warning, and `-undefined dynamic_lookup`: a libtool from before macOS 11 passes the pair for every library. A symbol stays bound to the library that the linker found it in |
| `-ObjC`, `-fobjc-*` | Refused by name: there is no Objective-C |
| `-Wl,-soname`, `-Wl,--version-script`, `-Wl,-z,`, `-Wl,--dynamic-linker`, and every option with two dashes | Refused as an option of the linkers for Linux, in the words of Apple's linker (`ld: unknown option:`) and with what a Mac has in its place |
| No `-mcpu=` | The processor is apple-m1, as with clang, and `__ARM_FEATURE_ATOMICS`, `__ARM_FEATURE_CRC32`, `__ARM_FEATURE_AES` and the others say what it has. `-mcpu=apple-m1`, `apple-m2` and `apple-m3` are names for macOS only |
| `--version`, `-v` | A compiler that takes GCC's options, for macOS, with threads |
| `-Wl,--version` | Refused as Apple's linker refuses it. Meson asks this first, and takes a linker that answers for GNU ld |
| `-Wl,-v` | `@(#)PROGRAM:gaston  PROJECT:ld-1115.7.3`, the form by which Meson knows a linker with Apple's options and its version, and a line that says whose linker it is |
| `-print-search-dirs` | The directories of the SDK that a library is looked for in, as libtool reads them |
| `-print-libgcc-file-name`, `-print-file-name=` | clang's archive of routines, and a file of the SDK's libraries |
| `-v --help` | The options, `-isysroot` and `-mmacosx-version-min=` among them, which CMake looks for there |

**clang's archive.** The `cc` of a Mac links every program with
`libclang_rt.osx.a`, after the libraries: the quotient of two complex numbers
is in it, and more that clang's code calls and libSystem has not. gaston's
object files need nothing of it, but a build may link clang's. The archive is
not in the SDK but in the toolchain that the SDK belongs to
(`macRuntimeArchive`), and the linker reads it only when a symbol is still
missing after everything else. `-nostdlib` and `-nodefaultlibs` leave it out,
as with `cc`.

The tests are in `macdriver_test.go`.

- `TestMacOSDriverOptions` is the rule of `TestDriverOptions` for this target:
  an option is obeyed, has nothing to do, is warned about once, or is an
  error. On a Mac each row that says so is given to clang too, which must
  take or refuse it as gaston does.
- `TestMacOSProbes` asks what build systems ask, and reads the two answers
  about the linker as Meson reads them.
- `TestMacOSForceLoad`, `TestMacOSRuntimeArchive` and
  `TestMacOSDefaultProcessor` need no Mac either.
- On a Mac, `TestMacOSAppleTools` runs the tools that a build has around the
  compiler on what gaston wrote: `ar`, `ranlib` and `libtool` make archives of
  its object files, and it links them; `cc` links the archive of gaston's own
  `-ar`; `nm`, `otool` and `lipo` read its files; after `strip` and
  `install_name_tool` they still run, and `codesign` still takes them.
- `TestMacOSRunClangRuntime`: gaston names the archive that clang names, and
  links an object file of clang's that calls into it.
- `TestMacOSBuildCMake` and `TestMacOSBuildMeson` configure, build and test a
  project of two C files (`buildsys/`) with `CC="gaston
  --target=arm64-apple-macos"`: a library, a plug-in, an archive and two
  programs. CMake takes gaston for GNU 13.3.0, and Meson finds the linker
  `ld64 1115.7.3`.

Real packages are built by `cmd/buildsys -macos`
(`third-party/programs/README.md`). libffi 3.8.3 is patched before
`configure` so that it asks the compiler how a small structure is passed
on the stack (#180).

## The programs of others

The tests above are written for the target. Three commands hold it against
programs that were not, on a Mac, with the `cc` of the Mac as the reference
(#159). Each has a job of the workflow, which fails when a result is worse
than the tracked one, and the tracked results are the artifacts of such a job.

- `cmd/progtest -macos`: real programs with their workloads
  (`third-party/programs/README.md`, "On a Mac"; `results-macos.txt` there).
- `cmd/conformance -macos`: the execution tests of c-testsuite, GCC and
  TinyCC, linked by gaston and, with `-ld apple`, by Apple's linker
  (`third-party/conformance/README.md`, "On a Mac"; `results-macos.txt` there,
  and `TRIAGE.md` for what does not pass).
- `cmd/randprog -macos`: random programs of csmith
  (`third-party/programs/README.md`, "Random programs";
  `third-party/programs/randprog-macos/`).

## The files

| File | What it is |
|---|---|
| `types.c` | Assertions about the types that macOS has differently from Linux: `char`, `wchar_t`, `long double`, `int64_t`, and structures with bit-fields. One file is right for both targets. gaston checks it for both; gcc checks the Linux half (`GASTON_CHECK_GCC=1`), and clang the macOS half on a Mac. |
| `clang-macros.txt` | What Apple's clang predefines for `arm64-apple-macos13`, printed on a Mac. `TestMacOSMacrosAsClang` requires that each macro gaston predefines for macOS has the value in this list, but for the exceptions that `mac_test.go` names with their reasons. |
| `extend_*.c`, `valist_*.c`, `odd_*.c` | Programs in two files, one compiled by gaston and one by clang, for `TestMacOSCallInterop`: who extends a narrow argument; a `va_list` that one starts and the other reads; an argument of 16-byte alignment after an odd number of registers. |
| `nameless*`, `overalign*`, `packalign*`, `msstruct*` | The same for the layout of structures, each with a header for its two files: bit-fields without a name, bit-fields of a type that is aligned beyond its size, bit-fields with an alignment of their own under `#pragma pack`, and the Microsoft layout of bit-fields. |
| `object.c` | One of each thing that an object file of macOS says otherwise than one of Linux, for `TestMacOSObjectFile`. |
| (in `macweak_test.go`) | A weak definition that would begin its section, including a thread-local descriptor: the object file, gaston's linker, and on a Mac `cc` as well (#185). |
| `hello.c`, `libc_*.c` | Programs that call the C library of macOS; on a Mac only. |
| `nested.c`, `nested.want` | Nested functions, and whether X18 kept its value through them. |
| `ld/reader.c`, `ld/reader.s` | One of each thing that the linker reads of an object file: what a compiler writes, and what only an assembler does. |
| `ld/ar_*.c` | A program of four files, three of them members of an archive of which two are needed. |
| `ld/lib_*.c` | Two libraries, of which one hands the other on. |
| `ld/res_main.c`, `ld/sdk_uses.c` | Programs whose symbols are found in `ld/sdk`, and in the SDK of a Mac. |
| `ld/sdk/` | The tests' own SDK: `.tbd` files only. |
| `ld/link_main.c`, `ld/link_other.c`, `ld/link_asm.s`, `ld/link_member.c`, `ld/link_unused.c` | A program with one of each thing that the linker has to get right when it writes a program; it prints what it finds. clang compiles it, and gaston all of it but the file of assembly. |
| `ld/linksdk/` | A second SDK of the tests' own, for the programs that the linker writes. |
| `ld/apple/` | Archives, object files and libraries that Apple's tools made on a Mac. |
| `tls_main.c`, `tls_other.c`, `tls.want` | Thread-local variables in four threads, in two files that two compilers may compile, and what the program prints. |
| `attr_main.c`, `attr_other.c`, `attr.h`, `attr.want` | Constructors, destructors, sections of the program's own, weak definitions and references, in two files that two compilers may compile, and what the program prints. |
| `attr_missing.c` | References to a function and a variable that are missing where the program runs. |
| `runtime_main.c`, `runtime_other.c`, `runtime.h`, `runtime.want` | What a program has at run time without having written it: 128 bits, `long double`, complex numbers, jumps, atomic operations in four threads, what a compiler asks the C library for. Two files that two compilers may compile, and what the program prints. |
| `runtime_hooks.c`, `runtime_hooks.want` | A program whose functions report as they start and end (`-finstrument-functions`). |
| `dyn.h`, `dyn_inner.c`, `dyn_outer.c`, `dyn_outer.exp`, `dyn_plugin.c`, `dyn_main.c`, `dyn.want` | Two libraries, a plug-in and the program that uses them; the list of what one library exports; and what the program prints. |
| `buildsys/` | A project of two C files with its description for each of the two build systems, CMake and Meson: what it asks the compiler, and the kinds of file that it has it link. |
| `chars.c` | The types of `types.c` at run time: what the code and the constants make of them. |
| `unwind_stack.c`, `unwind_stack.want` | A program that prints its stack four calls deep, with `backtrace()`: as it runs, from the handler of a signal, or not at all, dying there for the system to report. |
| `unwind_through.c`, `unwind_throw.cc`, `unwind_throw.want` | C with a frame of each shape, between C++ that calls it and C++ that it calls back and that throws; and what the program prints. Neither file needs a header. |
| `unwind_asm.c` | An `asm` statement that clobbers X19 and D8, two statements in a row, and an `asm goto` that clobbers X19, for the entry of the unwinder around each statement. |
| `unwind_asm_throw.c`, `unwind_asm_throw.cc`, `unwind_asm_throw.want` | C whose `asm` changes X19 to X28 and calls C++ that throws, the C++ that keeps values in those registers, and what the program prints. |
| `asm/objects.txt` | Assembly for macOS, a case to a line, with the digest of the object file that clang 18 makes of it, or `refused`. Not written by hand but for the cases: `GASTON_UPDATE_MAC_ASM=1` fills the digests in. |
| `asm/compiled.c` | A C file for clang to compile to assembly, which gaston assembles. |
| `asm/unit.c`, `asm/unit_more.s`, `asm/unit.want` | A C file with assembly at file scope and in statements, what its object file says, and a file of assembly that it links with. |
| `asm/run_main.c`, `asm/run_asm.s`, `asm/run_cpp.S`, `asm/run.want` | A program of C and assembly for a Mac, and what it prints. |

`clang-macros.txt` is not written by hand. The workflow keeps the list of each
run as the artifact `clang-macros`; to take a newer one:

    gh run download <run> -n clang-macros -D testdata/mac

`TestMacOSLiveMacros` compares with the clang of the Mac that it runs on, so a
list that has grown old is noticed there.

## Not here yet

These come with the tickets that make something for them to test.

- A weak definition that a library exports is the library's own. Apple's
  linker has every reference to such a symbol looked up when the file is
  loaded, among all that is loaded, so that the first definition is the one
  for all (C++ needs that for what several files define alike). gaston's
  linker binds the reference in the file, as it does in a program.
- Libraries that hand another on (`-reexport_library`), frameworks as what
  the linker makes, and `.tbd` files as output.
- `#pragma clang attribute push`, by which Apple's headers give many
  declarations their availability at once (`API_AVAILABLE_BEGIN`), is not
  read: a function that came with a later macOS is then referred to as any
  other. Nor is the spelling in brackets, `[[clang::weak_import]]`.
- A flat namespace (`-flat_namespace`), in which a symbol is bound to
  whichever library has the name when the program runs.
- Objective-C: its files, `-ObjC` and `-fobjc-*`.
- Compact unwind for a C function whose frame is the record alone: the
  word cannot describe the prologue and the epilogue, so the function
  has an entry of `__eh_frame` (#186). Tables stay larger than clang's
  (#183).
