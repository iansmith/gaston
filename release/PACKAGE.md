# gaston @VERSION@

gaston compiles C for Linux on AArch64 (arm64) and links the programs itself: static ones, or with `-musl` also shared libraries and dynamic ones.

The three packages differ in the machine that gaston **runs on**. All **make arm64 Linux programs**:

| package | runs on | makes programs for |
|---|---|---|
| `linux-arm64` | arm64 Linux | arm64 Linux |
| `linux-x86_64` | x86-64 Linux | arm64 Linux (a cross compiler) |
| `macos-arm64` | macOS on Apple silicon | arm64 Linux (a cross compiler) |

## Use

Unpack it anywhere. `bin/gaston` finds its headers and libraries in `lib/gaston` beside `bin`, so keep the two together; a symbolic link to `bin/gaston` from your `PATH` works.

    bin/gaston -musl hello.c -o hello

`-musl` compiles and links against musl 1.2.5, which is included, and is what a Linux program should use. The executable is static. On x86-64, copy it to an arm64 machine or run it with `qemu-aarch64`. On a Mac it is still a Linux program, which macOS does not run: copy it to an arm64 Linux machine, or run it in a Linux container or virtual machine.

macOS marks a file that a browser downloaded and refuses to start a program from it. If `bin/gaston` is refused, take the mark off the unpacked directory:

    xattr -dr com.apple.quarantine gaston-@VERSION@-macos-arm64

As the compiler of a build system:

    CC="/path/to/gaston/bin/gaston -musl" ./configure --host=aarch64-linux-musl

`bin/gaston --help` lists the options.

## Limits

- There is no x86 code generator.
- Shared libraries, and programs that use them, need `-musl`.
- `asm` statements, `asm` at file scope and `.s`/`.S` files are assembled by gaston. Global register variables, and SVE and SME instructions are errors.
- `long double` is gcc's under `-musl`: 16 bytes, IEEE binary128. Without `-musl` it has 16 bytes and the precision of `double`.
- It does not optimize: `-O2` is accepted, and programs that compute much run several times slower than gcc's.

More is in the README of the repository, <https://github.com/iansmith/gaston>.

gaston is under the MIT license, in `LICENSE`. `licenses/` has the licenses of the parts that are not gaston's own: musl, picolibc and newlib, and Go's runtime.
