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
   Nothing that is released needs a tool of Apple's.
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
5. **A nested function whose address is taken is an error.** gaston's way, a
   trampoline on the stack, cannot work where the stack is never executable.
   Nested functions that are only called work.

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
- **The assembler takes Apple's dialect** for this target and writes the
  object files that clang's assembler writes, byte for byte, with clang 18 as
  the one compared with on Linux. Where two versions of clang differ, the
  case is not in the table of digests.
- **The default processor is `apple-m1`**: every Mac with arm64 has what it
  has, and clang says so in the macros.
- **For the Linux target nothing changed**: the same bytes from the same
  input, checked by `cmd/hostcheck` on every ticket.

## What is not there

Objective-C, C++, Swift and blocks; Intel Macs, since there is no x86 code
generator; arm64e and pointer authentication; iOS and the other systems;
universal binaries; debug information and `.dSYM`; signing with an identity;
`-r`; the default runtime made of picolibc, which is for Linux; and
cross-compiling Mac programs on Linux as something that is tested: it works
for whoever has an SDK there, and the tests have only the hand-written ones.

## Where it is tested

No machine of the project is a Mac. A test either looks at what gaston writes
and runs anywhere (`debug/macho`, and readers of the linker's tables in the
tests), or needs a Mac (`needMac`) and runs in the workflow "macOS target" on
one of GitHub's, where the packages of `cmd/buildsys -macos` and the test
programs are built too. A change to this target is not checked until that
workflow has run it.
