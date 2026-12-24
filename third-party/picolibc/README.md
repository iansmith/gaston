# picolibc for the default link mode

`build-native.sh` builds `output/lib/libgastonc.a` from picolibc 1.8.6,
`gaston-picolibc.patch` and the sources in `libc/`; `--install` also refreshes
the tracked `output/`. The linker adds the startup code and the system calls that
programs need most (`emitPicolibcRuntime`).

Those calls return what the kernel returns. `libc/read.c`, `write.c`, `close.c`,
`lseek.c`, `kill.c`, `open.c`, `unlink.c` and `sbrk.c` define the functions that
a program sees, with -1 and `errno` for a failure, over the linker's `__sys_`
names; a link without the archive still has the plain calls.

## WIDE STRINGS GIVE WRONG OUTPUT, WITHOUT AN ERROR

**In the default mode `printf` and `scanf` do not know the `l` of `%ls` and
`%lc`.** The program compiles, links, runs and prints or reads the wrong thing.
Link a program that uses wide characters against musl (`-musl`).

- `printf("%ls", L"wide")` prints `w`: the bytes of the wide string are read as
  a narrow one, up to the first zero byte.
- `%lc` writes the low byte of the character, also where musl would fail.
- `%S` and `%C` are printed as they stand.
- `scanf("%ls", w)` stores the bytes of the input into `w`, so that "abc"
  becomes the single element `0x636261`.

Where the format is a string literal the compiler warns
(`-Wdefault-runtime-wide-format`, on unless `-w` or `-Wno-` says otherwise); a
format that is made at run time gets no word.

picolibc 1.8.6 has none of this in its narrow `printf` and `scanf`: there is no
macro to set. Its wide streams, but for `fgetws`, are not in the archive either. Putting back the
sources that `gaston-picolibc.patch` removes was tried, and none of them is fit:

- `wprintf`, `swprintf` and the rest of the printing: the patch's `vfprintf.c`
  has no wide mode, so `vfwprintf.c` compiles to a second `vfprintf`.
- `wscanf` and the rest: the patched `vfscanf.c` and `conv_flt.c` do not compile
  with it, with gcc either.
- `fgetwc`, `getwchar`: they read four bytes of input as one character, so
  "abcd" is the single `0x64636261`. (`fgetws`, which did the same, is
  `libc/fgetws.c` instead and is in the archive.)
- `fputwc`, `putwchar`, `fputws`: ASCII is right, any other character is written
  as its low byte where musl reports an error.

`setlocale(LC_ALL, "C.UTF-8")` returns a null pointer:
picolibc has UTF-8 behind `_MB_CAPABLE`, which the build does not set:
setting it would change `mbtowc`, `wctomb` and `<ctype.h>` for every program. It has no
`mbrtoc16`, `c16rtomb`, `mbrtoc32` or `c32rtomb` at all, and so no `<uchar.h>`.
`headers_gaps_test.go` pins each of these.

## What the default runtime does not have

[`missing-from-musl.txt`](missing-from-musl.txt) lists every function that musl's
headers declare and a program cannot call in the default mode, by header: those
that nothing defines, and those the archive defines that do not link because
they use one of the first kind. Link such a program against musl (`-musl`).
`default_missing_test.go` makes the file and fails when it no longer matches the
archive.

Of what musl does not declare, `arc4random` and its forms (they need
`getentropy`), `rpmatch` (`regexec`) and the `__hash_open` database (`stat`,
`sigprocmask`) do not link either.

## Complex numbers

Complex arithmetic needs no library: the compiler puts its own multiplication
and division in each object that uses them (`complexrt.go`), so programs with
`_Complex` values link and run in the default mode (`testdata/complex`).

The functions of `<complex.h>` are picolibc's `newlib/libm/complex`: the 66 of
C11 in their double, float and long double forms, and `clog10`, `clog10f`,
`clog10l`. The long double ones are picolibc's own code, not the double ones
under another name, and work on gaston's long double, a double in 16 bytes.
Their results are not always those of the double functions: for 77 of the 3600
arguments of `testdata/musl_complex/funcs.c`, most of them with an infinity, a
NaN or a negative zero (`csqrt` 32, `ccosh` 23, `ctan` 6, `cacosh` 6, `cacos`
4, `casin` 4, `casinh` 2). That is the library's: compiled by gcc they return
the same. Nor are they musl's functions: 432 of the 601 lines that the
program prints for the double and float ones differ from musl's.
`<complex.h>` is gaston's built-in header here: the macros that belong to the
compiler (`complex`, `_Complex_I`, `I`, `CMPLX`, `CMPLXF`, `CMPLXL`) and the
declarations, `clog10` and its forms under `_GNU_SOURCE`.

`testdata/complex/funcs.want` is what `testdata/musl_complex/funcs.c` prints
when gcc compiled those functions; `complex-reference.sh` writes it from the
tree of a `build-native.sh --keep` run.

`<tgmath.h>` is built in too (`libc/tgmath.h` is the same text, for a program
built with picolibc's own headers and `-nostdinc`). Its macros select with
`_Generic`, as gcc's do with glibc's header (`testdata/complex/tgmath.c`). Two
of them select functions that the archive does not have, so the call does not
link: `frexp` with a long double argument (`frexpl`), and `nexttoward`
(`nexttoward`, `nexttowardf`, `nexttowardl`, which the built-in `<math.h>` does
not declare either). picolibc defines those four only where long double is
binary64 or its long double library (`libm/ld`) is built, and the archive is
built with neither.
