# picolibc for the default link mode

`build-native.sh` builds `output/lib/libgastonc.a` from picolibc 1.8.6,
`gaston-picolibc.patch` and the sources in `libc/`; `--install` also refreshes
the tracked `output/`. The linker adds the startup code and the system calls that
programs need most (`emitPicolibcRuntime`).

## Known limit: functions the archive uses and nothing defines

A program that needs one of these library functions does not link in the default
mode, because an undefined symbol is an error. Link it against musl (`-musl`).

| archive member (source) | defines | undefined |
|---|---|---|
| `search/hash.c` | `__hash_open` | `fstat`, `stat` |
| `search/hash_page.c` | `__add_ovflpage` and others | `sigprocmask` |
| `stdlib/arc4random.c` | `arc4random`, `arc4random_buf` | `getentropy` |
| `stdlib/rpmatch.c` | `rpmatch` | `regexec` |
| `stdlib/system.c` | `system` | `execve`, `fork`, `wait` |
| `posix/nftw.c` | `nftw` | `access`, `closedir`, `lstat`, `opendir`, `readdir`, `stat` |
| `time/clock.c` | `clock` | `times` |
| `time/time.c` | `time` | `gettimeofday` |
| `time/wcsftime.c` | `wcsftime`, `wcsftime_l` | `swprintf` |
| `libm/common/exp10l.c` | `exp10l`, `pow10l` | `powl` |

## Complex numbers

Complex arithmetic needs no library: the compiler puts its own multiplication
and division in each object that uses them (`complexrt.go`), so programs with
`_Complex` values link and run in the default mode (`testdata/complex`).

The archive has no complex functions. `<complex.h>` is gaston's built-in header
here, with the macros that belong to the compiler: `complex`, `_Complex_I`, `I`,
`CMPLX`, `CMPLXF` and `CMPLXL`. It declares none of the 66 functions (`cabs`,
`creal`, `cexp`, ...), so a call to one is an error at the call, not at the
link; `__real__`, `__imag__` and `~z` do what `creal`, `cimag` and `conj` do.
There is no `<tgmath.h>` either. A program that needs them is built for musl
(`-musl`, with musl's headers), whose `src/complex` gaston compiles.
