# gaston @VERSION@

gaston compiles C for Linux on AArch64 (arm64) and links static executables itself.

The two packages differ in the machine that gaston **runs on**. Both **make arm64 programs**:

| package | runs on | makes programs for |
|---|---|---|
| `linux-arm64` | arm64 Linux | arm64 Linux |
| `linux-x86_64` | x86-64 Linux | arm64 Linux (a cross compiler) |

## Use

Unpack it anywhere. `bin/gaston` finds its headers and libraries in `lib/gaston` beside `bin`, so keep the two together; a symbolic link to `bin/gaston` from your `PATH` works.

    bin/gaston -musl hello.c -o hello

`-musl` compiles and links against musl 1.2.5, which is included, and is what a Linux program should use. The executable is static. On x86-64, copy it to an arm64 machine or run it with `qemu-aarch64`.

As the compiler of a build system:

    CC="/path/to/gaston/bin/gaston -musl" ./configure --host=aarch64-linux-musl

`bin/gaston --help` lists the options.

## Limits

- There is no x86 code generator.
- No shared libraries: `-shared` is an error.
- An `asm` statement may consist of the common integer instructions, loads, stores, barriers and hints. Labels, branches, floating-point and vector operands, `asm goto` and `asm` at file scope are errors.
- `.s` and `.S` files are passed to the host's `gcc`. On x86-64 that `gcc` makes x86 code or refuses the file, so put a `gcc` that is an arm64 cross compiler first in `PATH` if a program has such files.
- `long double` is gcc's under `-musl`: 16 bytes, IEEE binary128. Without `-musl` it has 16 bytes and the precision of `double`.
- It does not optimize: `-O2` is accepted, and programs that compute much run several times slower than gcc's.

More is in the README of the repository, <https://github.com/iansmith/gaston>.

gaston is under the MIT license, in `LICENSE`. `licenses/` has the licenses of the parts that are not gaston's own: musl, picolibc and newlib, and Go's runtime.
