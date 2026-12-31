# Real programs as an end-to-end check

`cmd/progtest` builds each program twice, with the reference's `musl-gcc
-static -O0 -ffp-contract=off` and with gaston `-musl` against a `libmusl.a`
built by the gaston of this checkout, runs a fixed workload with both and
compares standard output, standard error, exit status and the files written,
byte for byte.

    third-party/musl/fetch.sh
    third-party/musl/reference.sh      # the gcc-built musl
    third-party/programs/fetch.sh      # pinned tarballs, unpacked into src/
    go run ./cmd/progtest              # or -run 'zlib|pigz', -no-build, -j 4
    go run ./cmd/progtest -diff        # exit 1 if a program got worse than results.txt
    go run ./cmd/progtest -o third-party/programs/results.txt   # new baseline

Every run works in `build/progtest/run.*`; `build/progtest/last` keeps the
binaries, objects and outputs of the last one. `details.tsv` has one line for
each thing that differed. Classes: `PASS`, `COMPILE-FAIL`, `LINK-FAIL`,
`CRASH`, `WRONG-OUTPUT`, `TIMEOUT`.

The gcc build runs twice, and the harness stops if the two runs differ or a
step exits other than as the list says: such a workload would check nothing.

## Programs

The file lists, defines and steps are in `cmd/progtest/programs.go`; our own
inputs are in `workloads/`. The sources are never edited. A program whose
build rules write some of its sources has a `generate` function that does
what the rules do, into the build's generated directory (`generate.go`).

| Program | Workload |
|---|---|
| Lua 5.4.7 | 22 files of its test suite, one process each, and `bench.lua` |
| SQLite 3.46.1 | `script.sql` through the shell: joins, window functions, FTS5, R-Tree, JSON, printing of numbers |
| zlib 1.3.1 | `example`, and `minigzip` at six settings, there and back |
| bzip2 1.0.8 | the package's samples and a 3 MiB file |
| cJSON 1.7.18 | `test.c` and the 21 unit test programs |
| pigz 2.8 | threads: compression and decompression with 1, 4 and 8, with zopfli |
| MuJS 1.3.5 | `bench.js` |
| Monocypher 4.0.2 | `tests/test.c` |
| zstd 1.5.6 | the command line tool: levels 1 to 22, threads, `--long`, a trained dictionary |
| xxHash 0.8.2 | `xxhsum` with every algorithm, and checking the sums |
| libpng 1.6.43 | `pngtest`, `pngvalid`, `pngstest`, with zlib |
| QuickJS 2024-01-13 | `bench.js` and five of its test files |
| TinyCC 0.9.27 | `-c` and `-E` on C files; nothing it writes is run |
| expat 2.6.2 | its `runtests`, and `xmlwf` on a generated document |
| PCRE2 10.43 | `pcre2test` on test inputs 1, 2, 4, 5 and 6 |
| BearSSL 0.6 | the self-tests of `test_crypto.c` |
| libyaml 0.2.5 | the package's test programs on `doc.yaml` |
| GNU bc 1.07.1 | `bc -l` on `script.bc` |
| IJG JPEG 9f | `cjpeg`, `djpeg`, `jpegtran`, `rdjpgcom`, `wrjpgcom`: the package's `make check`, and the float and fast transforms, arithmetic coding, scaling, colormaps, lossless transformations |
| brotli 1.1.0 | the command line tool: qualities 0 to 11, windows of 16 to 26 bits, files and pipes |
| lz4 1.10.0 | the command line tool: levels, block modes, four threads, the legacy format; `frametest` and `fuzzer` with a fixed seed |
| miniz 3.0.2 | its six examples: zlib streams in memory and from files, the low-level API, a ZIP archive, a PNG |
| Oniguruma 6.9.9 | the eight test programs of its `make check` (UTF-8, EUC-JP, UTF-16, syntaxes, options, the POSIX API, regex sets, backward search) and its 15 samples; `config.h` is ours |
| sbase 0.1 | 96 Unix utilities, one binary each (all but `getconf`), in a session of 139 steps: text tools (`sed`, `grep`, `sort`, `join`, `ed`, `tr`, ...), sums, `od`, `uuencode`, `tar`, `find`, `xargs`, and work on a directory tree |
| LibTomMath 1.3.0 | 39 of its 42 unit tests (the other three take 29 of its 30 seconds), and then one of those three, `mp_montgomery_reduce`; `time()`, the seed, is ours |
| oksh 7.5 | the OpenBSD Korn shell on `oksh-run.sh`: expansion, arithmetic, functions, arrays, here documents, pipes, subshells, redirection, traps, signals and jobs, with itself as the only other program; `pconfig.h` is ours |
| pdpmake 2.0.3 | a POSIX make on three makefiles of ours, 20 runs: the macro assignments and substitutions, inference rules, out-of-date decisions on files with fixed times, `::` rules, includes, conditionals, a recursive call, `-n -q -s -k -i -e`, and errors; commands run under the machine's `/bin/sh` |
| byacc 20240109 | Berkeley Yacc on the 68 grammars of its test suite (36 are errors it must report), with `-g -r -t -l -P -i -s -p -o -H`; and four of the parsers the package ships as yacc wrote them, on a calculation |
| dash 0.5.12 | the Debian Almquist shell on `dash-run.sh`: 296 lines of output from the expansions, arithmetic, patterns, control flow, functions, `printf`, `echo` and `test`, here documents, pipes, redirection, variables and command lookup, traps, signals and jobs, with itself as the only other program; and seven runs with options. `config.h` is ours. The tarball has no generated source: the eleven files that `src/Makefile.am` writes are written the same way before each build, by the package's two shell scripts, the preprocessor and its four C programs, which gcc builds for both |
| dash 0.5.12, its generators | `dash-tools`: `mkinit`, `mknodes`, `mksyntax` and `mksignames`, built by each compiler and run as the build rules run them; the six files they write, which dash is compiled from, must be the same bytes |
| bmake 20230723 | the make of NetBSD on the 384 unit tests of its package that run on this machine, as its `make test` runs them: `bmake-tests.mk`, ours, starts the package's `unit-tests/Makefile` with the make under test, which runs every test in a make of its own and filters directories, process numbers and times out of the output; all of that output is compared, and which tests fail (one, in both builds). The commands run under the machine's `/bin/sh`, `sed`, `awk` and `diff`. `config.h` is ours |
| jq 1.7.1 | jq with the Oniguruma 6.9.8 of its tarball on the six test files of its `make check` (738 tests: the language, regular expressions, base64, the manual's examples; two of the manual's fail in both builds, which want `PAGER` in the environment); on `jq-run.jq`, ours: 379 lines from every function of libm that jq has at 17 digits, the reading and printing of numbers (decNumber for the long ones), strings, formats and regular expressions, dates through `strptime`, `strftime`, `mktime` and `gmtime`, paths and updates, sorting and grouping, recursion and loops of 200,000 steps; and 39 runs with the options, inputs and errors of the command line. jq's configure writes no `config.h`: the 89 `-D` options are what it answers with musl. Oniguruma's `config.h` is ours. `builtin.inc` and `config_opts.inc` are written with the `sed` commands of `Makefile.am` before each build |
| LibTomCrypt 1.18.2 | the library with LibTomMath 1.3.0 as its arithmetic, 592 files. `ltc-run.c`, ours, prints 777 lines that must be the same bytes: every hash on seven lengths with HMAC, PBKDF2 and HKDF; every block cipher in ECB, CBC, CTR, CFB and OFB with OMAC, PMAC, XCBC and F9, and GCM, CCM, EAX, OCB3 and XTS for those of 16 bytes; the stream ciphers, Poly1305, the BLAKE2 MACs and ChaCha20-Poly1305; every generator but the system's; base64, CRC-32, Adler-32, DER and big-number arithmetic; and RSA of 512 to 1536 bits, ECC on four curves, DSA and Diffie-Hellman with keys from a generator that is seeded with fixed bytes (keys, signatures, ciphertexts and shared secrets). And the package's `test`, one test function to a run, 18 of its 21 (not `dh_test` and `ecc_tests`, 164 of its 188 seconds under gcc; `katja_test` does nothing): they check themselves, take their keys from `/dev/urandom` and print times and the compiler's name, so only their exit status and standard error are compared |
| Mbed TLS 3.6.2 | the library as its Makefiles build it, 113 files, with the self-tests of the library (30 suites). `mbedtls` is the default configuration, which has inline asm for AArch64 in its constant-time code and its multiplication, and runs the self-tests; they say which implementation of AES and GCM they test, and in both builds it is the processor's instructions ("using AESCE"), through `<arm_neon.h>` under `#pragma GCC target` (reduction 9). `mbedtls-no-asm` runs 111 steps: the self-tests; `mbedtls-handshake.c`, ours, in which a client and a server of the library in one process make 14 connections of TLS 1.2 and 1.3 (ECDHE, DHE, RSA and PSK key exchange, six ciphers, five groups, a second ClientHello, client certificates, ALPN), send 57,388 bytes both ways and close, and 9 connections that must fail, with the errors and the verification flags; and 28 programs of the package on its test certificates, keys, requests and revocation lists: they parse and write keys (encrypted ones too), sign and verify with RSA and ECDSA, make certificate requests and certificates and verify the chains, encrypt and decrypt files with seven ciphers, and run the examples of the PSA interface. The 27 files they write are compared |
| TinyCC 0.9.27, compiling itself | `tcc-self`: the tcc of each build compiles `tcc.c` and `lib/lib-arm64.c`; the build's own linker and musl make a second tcc of those objects, which compiles `tcc.c` again and 82 programs of tcc's `tests/tests2` (all that its Makefile runs on arm64, but the two that need `tcc -run`); those are linked the same way and run. Every object must be the same bytes in both builds, and every program must print the same. The linking is the harness's: tcc 0.9.27 cannot link the musl that gcc built |
| stb (commit 2186693) | our `stb-run.c`: `stb_image` on 17 PNG, JPEG, BMP, GIF and PPM files, `stb_image_write` in five formats, and `stb_perlin`, `stb_rect_pack`, `stb_ds`, `stb_c_lexer`, `stb_divide`, `stb_dxt`, `stb_hexwave`. The package has a file `.NO_AI`: it is test input here and nothing of this work goes to that project, no issue, patch, report or comment |

A program that does not build as it is, or did not when it came here, has a
second entry that avoids the construct, so that the rest of it is still checked:

| Entry | What it changes, in both builds |
|---|---|
| `lua-switch` | `-DLUA_USE_JUMPTABLE=0` |
| `sqlite-no-barrier` | `-DSQLITE_MEMORY_BARRIER=0` |
| `xxhash-no-xxh3` | `-DXXH_NO_XXH3` (XXH3 has inline asm, reduction 6), and our `xxh-run.c` in place of `xxhsum`, which needs XXH3 |
| `quickjs-emscripten-stub` | `-DEMSCRIPTEN` (no computed goto, no `Atomics` object) and our `stdatomic-stub.h` |
| `tcc-no-clear-cache` | our function in place of `__clear_cache` |
| `ltm-32bit` | `-DMP_32BIT`: 28-bit digits with a 64-bit product, in place of the 128-bit product that `tommath.h` declares with `__attribute__((mode(TI)))`; the program's other digit size, kept since reduction 13 is fixed |
| `onig-no-ucn` | without `test_utf8` and `test_back`, whose patterns have `\u2126` in string literals (reduction 11, fixed: `onig` has them) |
| `mbedtls-no-asm` | a user configuration file, the package's own switch (`MBEDTLS_USER_CONFIG_FILE`), that takes out `MBEDTLS_HAVE_ASM` (inline asm, reduction 6) and `MBEDTLS_AESCE_C` (AES through `<arm_neon.h>`, reduction 9) |
| `brotli-no-rbit` | `-DBROTLI_BUILD_NO_RBIT`: a table in place of the `rbit` instruction, which `platform.h` writes as inline asm (reduction 6) |
| `stb-no-simd` | `-DSTBI_NO_SIMD`, the package's own switch: `stb_image.h` includes `<arm_neon.h>` on any AArch64; kept since reduction 9 is fixed |
| `tcc-tests2` | no second tcc: the tcc of each build compiles `lib-arm64.c` and the 80 programs of `tcc-self` that have no long double constant (all but `70_floating_point_literals` and `73_arm64`), and they are linked and run; kept since reduction 16 is fixed |

`bc` needed none in the end: it is written with K&R definitions, which compile
since PR #100, and it passes.

### On a Mac

`cmd/progtest -macos` is the same check for the target for macOS (#159;
`cmd/progtest/macos.go`). The reference is the `cc` of the Mac, Apple's clang,
with `-std=gnu17 -O0 -ffp-contract=off -mmacosx-version-min=13.0`, and gaston
is given `--target=arm64-apple-macos13`: both compile for macOS 13 with the
headers of the SDK and link with the C library of the system. Nothing is
static, and no library is built for the run.

    sh third-party/programs/fetch.sh lua-5.4.7 zlib-1.3.1 ...   # the workflow has the list
    go run ./cmd/progtest -macos
    go run ./cmd/progtest -macos -diff      # exit 1 if a program got worse than results-macos.txt

The programs are those of the list for Linux, and a test requires that each
is in the list for macOS or left out with a reason. The harness has the
answers of each configure script for Linux with musl; where a Mac answers
otherwise, the program has what its script says there:

| Program | For macOS |
|---|---|
| sbase | `-D_DARWIN_C_SOURCE`, and the names POSIX has for the times of a file as those of macOS (`-Dst_mtim=st_mtimespec` and the two others). Without `chroot`: POSIX took the function out, and the headers of macOS do not declare it under `_XOPEN_SOURCE=700`. Without the steps of three tools that do what is undefined, for which the program of `cc` is stopped on a Mac: `ed` copies the name of its file onto itself with `strcpy`, which the C library checks, and `sha224sum` and `sha512-224sum` write a digest of 32 and 64 bytes into a buffer of 28 on the stack, which clang guards |
| pdpmake | the same flags. Without the step in which make starts a make: the second one reads its options twice, from `MAKEFLAGS` and from its arguments, and `make.h` starts `getopt` again in between as GNU's wants it, which the package calls "hopelessly platform-dependent"; with the `getopt` of macOS the second reading finds nothing |
| oksh | `oksh-pconfig-macos.h`: no `reallocarray`, `setresuid`, `setresgid` or `getauxval`, so the package's own are compiled; `strtonum`, `stravis`, `strunvis` and the lists of signals are the system's. Without curses, as for Linux |
| dash | `dash-config-macos.h`: no `mempcpy`, no alias attribute, `st_mtimespec`, and `sigsetmask`. `strchrnul` is in macOS since 15.4 and the builds are for macOS 13, so dash has its own |
| bmake | `bmake-config-macos.h`: `getwd`, `sigvec`, `sysctl` and `<ranlib.h>`; `MACHINE` is `arm64` and `MACHINE_ARCH` is `arm`, as its `make-bootstrap.sh` has them on a Mac; and without the package's directory `missing`, whose `<sys/cdefs.h>` is for a system that has none |
| jq | without `drem`, `exp10`, `pow10`, `significand` and `tm.__tm_gmtoff`, with `__exp10` and `-D_DARWIN_C_SOURCE`; and `-D_REENTRANT`, which clang defines under the `-pthread` that configure passes there and `<math.h>` wants for `lgamma_r`. `jq-run.jq` is run without `pow10`, `significand` and `drem`, which jq then has not, and without `lgamma_r`: at 0 the one of macOS does not write the sign, and jq prints an `int` it never set |
| LibTomMath, LibTomCrypt | `ltm-unused.c`, ours, in both builds: four functions for random bytes on other systems, which `s_mp_rand_platform` calls behind conditions that are constant and false. gcc and gaston leave such a call out; clang without optimization keeps it, and its linker asks for the function. And `-D__STDC_IEC_559__=1`: the package takes a double apart by its bits where that or `__GCC_IEC_559` is defined and has no `mp_set_double` otherwise; gaston predefines the second, as gcc does, and clang neither, so without the flag the two builds are of different code |

Left out, with the reason in `macLeftOut`:

- TinyCC, four entries: 0.9.27 writes ELF and has no target for arm64 macOS.
- `onig`: `test_utf8` and `test_back` print `__LINE__` inside a macro call
  that takes several lines, for each of their 1,500 cases. clang has the line
  where the call begins there, and gcc, as gaston does, the line where it
  ends. `onig-no-ucn` is the same program without those two tests.

All 42 programs in the macOS baseline pass. The conformance suite on
the same target has 2,064 results with either linker, of which 1,948 are
PASS, 107 SKIP-REF and 6 SKIP-FEATURE. The remaining three are one CRASH
(`eeprof-1`), one WRONG-OUTPUT and one WRONG-EXIT. [The triage](../conformance/TRIAGE.md)
explains why none of the three indicates a compiler defect.

`results-macos.txt` is the baseline. It is not written on Linux: the job
"programs on a Mac" of the workflow `macos.yml` runs `-macos -diff` and keeps
its results as the artifact `progtest-macos`, and the file is that one:

    gh run download <run> -n progtest-macos -D /tmp/progtest-macos
    cp /tmp/progtest-macos/results-macos.txt third-party/programs/

## Their own build systems

`cmd/buildsys` builds zlib, zstd, libpng, PCRE2, bc and GNU sed, grep, make,
diffutils, gzip, xz, tar, ncurses, expat, SQLite, curl, coreutils,
GNU M4, pkgconf, GMP, libunistring, libffi, the Boehm-Demers-Weiser collector
and Guile with their own `configure` and `make` and `CC="gaston -musl"`,
BusyBox with its Kbuild, git with its Makefile, OpenSSL with its Configure and
CPython with its configure,
runs their tests and compares with `buildsys.txt`: one line for each step, and
one for each test that automake's or GNU make's test driver, an Autotest
suite or BusyBox's testsuite reports, and one for each script of git's and each recipe of OpenSSL's and each test module of CPython's. It exits 1 on
anything worse.

    go run ./cmd/buildsys                  # -run zstd, -j 4, -sysroot DIR, -timeout 30m
    go run ./cmd/buildsys -shards 4 -j 2   # four packages at a time, each with make -j 2
    go run ./cmd/buildsys -o third-party/programs/buildsys.txt   # new baseline

`-shards` changes how long a run takes and nothing else: there is one gaston and
one sysroot, a package starts when the one it needs is done, and the results are
printed, written and compared in the order of the list.

The builds are in `build/buildsys/<package>`, their output in
`build/buildsys/log`. The host needs make, sh, cp, gcc (for BusyBox's build tools) and
readelf (the tests of zstd) and perl (those of GNU make), and does not need
makeinfo. BusyBox needs awk, strip and the kernel's headers in `/usr/include`
besides, and python3 where there is no bzip2.

The baseline was made on a host with bzip2, zip, acl (getfacl, setfacl),
valgrind and cvs. Without them 6 tests of BusyBox fail and about 20 of sed,
diffutils, findutils and coreutils are skipped, which counts as worse.

expat's `runtests_cxx` is covered by neither compiler: the host has no C++
compiler, and a preset configure variable says there is one so that `runtests`
is built.

GNU Guile 3.0.12 is built from its release with the JIT on and shared
libraries, against GMP 6.3.0, libunistring 1.5, libffi 3.8.3 and bdwgc 8.2.12,
each built from its own release by the same compiler, with its own tests. GMP's
assembly for AArch64 needs m4, and GNU make's and Guile's configure look for libraries with
pkg-config; the host may have neither, so M4 1.4.21 and pkgconf 3.0.11 are packages, too,
and used from the build tree. gcc finds the kernel's headers, which libffi, bdwgc, M4 and Guile
include, in no sysroot of musl; a step links those of the host.
Three definitions are for musl and needed with musl-gcc as well (`cmd/buildsys/guile.go`
says why): `_LARGEFILE64_SOURCE`, `_LINUX_PRCTL_H` and `__getauxval=getauxval`.

Guile compiles its 349 files of Scheme three times. As by default that takes
make 33 minutes with gaston at `-j 4` (musl-gcc: 14.5). A normal run compiles all
files in all three stages, too, but takes over the release's three object files,
starts with the modules that every compilation runs and has the last two stages
at `-O1` (`workloads/buildsys-guile-make.sh`): 11 minutes (musl-gcc: 4). Its tests
are all of `make check`: 250 files with 52,661 single tests, whose results are
those after the default bootstrap. The step "compile" compares the checksums of 701
object files, among them five of the optimizing compiler, with those that the Guile built by
musl-gcc made. `-expensive` does the bootstrap as by default and compares 696.
`-O0` is no way to save more: a Guile hangs at its start with an `ice-9/boot-9`
compiled so, whichever compiler built it.

What fails fails with musl-gcc, too: musl's iconv writes `*` for what it cannot convert
(`encoding-*`, `iconv`, `reader`, the ports), it has no locale data (`i18n`, `time`) and no
`%s` in strptime, its O_ACCMODE includes O_PATH (`filesys`), and it has no
WAIT_ANY (`posix`). Two tests are given up now and then, by either's own choice: "re-guarding
non-immediates" and "statistical sample counts within expected range".

GNU make is built with `load` and with that Guile, and grep with the PCRE2 of
pcre2-shared, so features/load, features/loadapi, functions/guile and
grep's pcre tests run.

    go run ./cmd/buildsys -expensive -run '^(coreutils|grep|sed|findutils)$' -timeout 2h

runs what the GNU packages skip as expensive. Fails with gaston alone:
sed's newline-dfa-bug.sh, where valgrind reports musl's malloc in a static program
(`enframe`; musl-gcc -static gives the same report). Eleven of coreutils' tests skip because the
programs are static: LD_PRELOAD does nothing, and "ulimit -v" of 1000 KB
stops none of them. coreutils' factor is 11 to 12 times slower than gcc's:
t09.sh and t10.sh each factor one number of 128 bits with two large factors and
take it half an hour; both pass.

SQLite has no tests either. Its run step answers `workloads/buildsys-sqlite.sql`
(joins, grouping, window functions, recursive queries, REALs, transactions,
integrity checks) and must print `buildsys-sqlite.out`, the musl-gcc build's
279 lines, byte for byte. `quote()` of a REAL is left out: it writes more than 17
digits one way or another as `long double` is wider than `double` or not, which
it was not under `-musl` when the step was written.
`sqlite3.c` (257,679 lines) takes gaston 1.6 s and `musl-gcc -O0` 4.0 s.

BusyBox 1.36.1 is `make defconfig` without `tc`, whose source needs the CBQ
declarations that the kernel's headers have not had since 6.8 and compiles with
neither compiler. `workloads/buildsys-busybox-config.sh` gives the build what
it needs of the host: the kernel's headers, which no sysroot of musl has (links
to `/usr/include/linux`, `asm-generic`, `mtd` and the architecture's `asm`,
without the rest of `/usr/include`), and a bzip2 written with Python where the
host has none (the build packs its help texts with it). `busybox` is
`make CC="gaston -musl"`: the 568 compiles, Kbuild's `$(LD) -r` (LD is
`$(CC) -nostdlib`; it makes `applets/built-in.o` out of `applets.o`, reduction
18), the six links of `scripts/trylink` and the program are gaston's, and the
host's strip writes the `busybox` that is run. The host's gcc compiles only the
tools that the build runs (HOSTCC). Kbuild asks about 30 options with
`-S -o /dev/null` (reduction 19), `-std=gnu99`, `-Oz` and `-funsigned-char`
among them, and gaston's build has them all. The test step is BusyBox's `testsuite/runtest` on the 401 applets: 934
tests, of which 901 pass, 13 fail and 20 are skipped, the same ones with
gaston's build and with musl-gcc's (the 13: no bzip2 or zip on the host, no
CAP_SYS_NICE, and eight that fail for both). The names in `buildsys.txt` are the
testsuite's with `_` for what is not a word, and `~2` on one that is used twice
(`workloads/buildsys-busybox-test.sh`). Compiling and linking take gaston 36 s
and `musl-gcc -Oz` 30 s at `-j 2`; the testsuite takes 2 min 29 s on gaston's
program (3.6 MB) and 38 s on musl-gcc's (1.3 MB).

git 2.45.2 is `make CC="gaston -musl"` with its own Makefile and no configure
step, against the zlib of this run: 138 commands in one program, the test
helpers and the unit tests, about 500 files. It is built without what needs a
library that is not here or an interpreter (`NO_OPENSSL`, `NO_CURL`, `NO_EXPAT`,
`NO_GETTEXT`, `NO_PERL`, `NO_PYTHON`, `NO_TCLTK`) and with `NO_REGEX=NeedsStartEnd`,
its copy of glibc's regex, since musl's has no `REG_STARTEND`. Nothing had to be
fixed or reduced for it. The test step (`workloads/buildsys-git-test.sh`) runs
the unit tests and 298 of the 1,007 scripts of `t/`, chosen by number and
subject and not by result: all of `t0` and `t1` (the basics, git's own data
structures, object storage, the index, config, refs), and of `t2` to `t7`
(checkout, add, rebase, diff, apply, packs, transport between local
repositories, revision walking, merges, porcelain) the scripts whose number
ends in 0 and twenty large ones by name (18 more). Left out: the rest of `t2` to `t7`,
for the time, and `t8` and `t9` (blame, and CVS, Subversion, p4, fast-import,
most of which need Perl or a server). `buildsys.txt` has one line for each
script; what each counted is in the log. With gaston's build and with
musl-gcc's alike: 16,944 tests, 16,531 pass, 274 are skipped (a prerequisite
is missing, Perl most often), 134 are known breakages of git's, and 5 fail in
two scripts (`t0028`: musl's iconv writes UTF-16 and UTF-32 without the byte
order mark the test wants; `t0211`: two tests about `remote-curl` and
`http-fetch`, which `NO_CURL` leaves out); 12 scripts run nothing here (root,
Windows, macOS, a web server, reftable as the default). Compiling and linking
take gaston 38 s and `musl-gcc -O0` about 2 min at `-j 2`; the slice takes
3 min 40 s on gaston's git (8.1 MB) and 3 min on musl-gcc's (6.0 MB).

OpenSSL 3.0.15 is `./Configure linux-aarch64`
(Configure is a Perl program) and `make`: `libcrypto.so`, `libssl.so`, the
`openssl` program and the 244 programs of its tests, about 1,350 files. The
target is the machine's, with its assembly: `.S` files that Perl scripts of the
package write, which gaston assembles. `CFLAGS=-O0` replaces the target's `-O3`, for
the time of the reference build. `crypto/mem_sec.c` includes `<linux/mman.h>`,
so the configure step (`workloads/buildsys-openssl-config.sh`) gives the build
the kernel's headers, as BusyBox's does. Nothing had to be fixed or reduced: it
compiles and links as it is, with its `__int128`, its atomics and its
constructors. The test step (`workloads/buildsys-openssl-test.sh`) runs 107 of
the 256 recipes with OpenSSL's own harness, chosen by the number of the recipe,
which is its subject: 00 to 06 (the framework, the internal tests, ASN.1, BIO,
params, providers, the ciphers), 10 (`bntest` on its data, `exptest`), 15 (the
public-key algorithms) without the nine recipes that generate keys and
parameters with the command line tool, 30 (EVP: `evp_test` on its data files,
`evp_extra_test`, the KDFs), and `90-test_sslapi`, TLS with client and server
in one process. Left out, for the time: 20 and 25 (the command line tool on
certificates), 60 to 71 (X.509 verification, TLS through the proxy written in
Perl), 80 (CA, CMS, OCSP, `ssl_new`), the rest of 90, and 95 to 99. With
gaston's build and with musl-gcc's alike: 101 recipes pass with 471 tests, 5
are skipped (no FIPS module, rc5 and ACVP off), and
`02-test_errstr` fails 73 of its 137 comparisons, the same 73: it compares
`openssl errstr` with the error texts that Perl has from the host's libc, and
musl's are others. Configuring, compiling and linking take gaston 2 min 51 s
and `musl-gcc -O0` 1 min 17 s. AES-128-GCM runs at 4.1 GB/s in gaston's build and
at 4.3 in musl-gcc's, SHA-256 at 1.1 and 1.5, and RSA signs 250 and 536 times a
second.

These four are built the normal way, with shared libraries, by both compilers. As
gaston's programs are static unless they are asked for otherwise, `CC` has
`-fPIE -pie`, which is the default of gcc; gawk, which adds `-no-pie` itself, has
`-Wl,-Bdynamic`. The reference is musl-gcc of `reference-shared.sh`.

OpenSSL's libraries are shared and its programs and tests use them.

Perl 5.38.4 loads its extensions. Its Configure and makefiles run as they are.
The test step is its whole suite, 2,756 files: none fails, and gaston's build and
musl-gcc's agree on all of them.

GNU awk 5.3.1 loads its extensions too. It, findutils 4.10.0 and patch 2.7.6 run
their `make check`: 608, 364 and 44 tests, with the same result for each in
both builds.

CPython 3.12.7 loads the C modules of its library, with the shared zlib of this
run and no other library (`workloads/buildsys-python-config.sh`). Nothing had to
be fixed or reduced. Threads get a stack of 16 MiB: CPython lets C code recurse
10,000 deep, for which unoptimized code needs more than musl's 128 KiB, and more
than the usual 8 MiB in the first thread, so the test step raises that limit too
(without both, a dozen test modules crash in either build).

The test step (`workloads/buildsys-python-test.sh`) runs 275 of the suite's test
modules, 23,293 tests, with CPython's own runner. They are chosen by subject:
the types and statements, the parser and the compiler, the C API, and the
modules written in C, those of files, processes and threads among them. Left
out: what needs the network, a terminal, Tk or a library that is not
here (`_ctypes`, `_ssl`, `_sqlite3`, `_bz2`, `_lzma`, `dbm`, `readline`); the
libraries that are Python alone (`asyncio`, `email`, `http`, `importlib`,
`logging`, `unittest`, `urllib`, ...); `multiprocessing` and
`concurrent.futures`, for the time; and one test of `test_capi`, which uses a
`FILE` after closing it. gaston's build and musl-gcc's agree on every module:
270 pass and five fail, on what musl does otherwise than glibc (`buildsys.txt`
says what). At `-j 4` on a busy machine the package takes 6 min 30 s, the tests
5 min 21 s of that; with `musl-gcc -O0`, 4 min 11 s and 3 min 25 s.

The reference for a failure is the same run with another compiler, in
`build/buildsys/ref`, so that `config.h` and `config.status` of the two builds of
a package can be compared:

    go run ./cmd/buildsys -cc "$PWD/build/musl-ref/sysroot/bin/musl-gcc -static"

libtool takes `-static` off the command line, so for the packages that use it
(libpng, PCRE2, xz, expat, SQLite, curl) the reference is a script that runs `musl-gcc -static "$@"`.

### Where configure answers differently from musl-gcc

A build whose tests pass may still not be the reference's build. So each run
compares what every package's configure answered (the defines and substitutions
of `config.status`, the cache variables of `config.log`; for zlib and ncurses
their own header, Makefile flags and log) with the reference compiler's, cached
in `config/<package>.txt`. `buildsys-config.txt` has each difference with its
cause. A difference that is not in it, or has other values, is worse; one that is
gone is reported. The run writes what it found to `build/buildsys/config.txt`.

    go run ./cmd/buildsys -configure -run sed      # configure only, then compare
    go run ./cmd/buildsys -nobuild                 # compare the builds there are
    go run ./cmd/buildsys -cc "$REF" -refresh      # build with REF and cache its answers

### On a Mac

`cmd/buildsys -macos` is the same for the target for macOS (#157, #159;
`cmd/buildsys/macos.go`): CC is `gaston --target=arm64-apple-macos`, and the
reference is the `cc` of the Mac, Apple's clang. The packages are zlib,
libpng, PCRE2, xz, SQLite and curl, each with its static library alone and
with its shared library, which a step looks at with `otool` and `nm`; GMP and
libffi, whose shared libraries are looked at the same way; and OpenSSL,
CPython and Perl. The extension that the SQLite of the shared build loads is
a plug-in. libpng and CPython use the zlib of the system, which the SDK has.
libffi 3.8.3 is patched before `configure` with
`workloads/buildsys-libffi-darwin.patch`, so that its `configure` asks the
compiler how it passes a small structure on the stack (#180).

    sh third-party/programs/fetch.sh zlib-1.3.1 libpng-1.6.43 pcre2-10.43 xz-5.4.7 sqlite-autoconf-3460100 \
        curl-8.24.0 gmp-6.3.0 libffi-3.8.3 openssl-3.0.15 Python-3.12.7 perl-5.38.4
    go run ./cmd/buildsys -macos -cc /usr/bin/cc -refresh   # the reference, and what its configure runs answered
    go run ./cmd/buildsys -macos                            # gaston, compared with both baselines
    go run ./cmd/buildsys -macos -run '^perl$'              # one package

The reference is on the same machine, so its answers are not tracked: they
are in `build/buildsys-macos/config`, and a run with gaston needs the run of
the reference before it. Tracked are `buildsys-macos.txt`, the results, and
`buildsys-config-macos.txt`, the answers that differ, each with its cause.
What the reference does is not held to the baseline, which is gaston's: where
the two differ, the line of the baseline says why. The job "packages on a
Mac" of the workflow `macos.yml` runs both in four groups (the libraries,
OpenSSL, CPython, Perl), keeps the reference's results from one run to the
next while the harness and the image of the runner are the same, and keeps
the results, the differences and the logs as the artifacts
`buildsys-macos-<group>`.

Of the 6,243 answers of the sixteen builds that have a configure, 61 differ,
and none is about what the package then is. Most are of three kinds: the
compiler is asked whether it is clang, and gaston says that it is GCC (the
warnings, the options for speed and the name of the compiler follow from
that); Apple's linker says that `-single_module` is obsolete, which libtool
takes for a no, and gaston's takes the option; and gaston warns that
`-fno-rtti` is not for C, as gcc does, and clang does not. Three are about
`-S`, which writes no assembly: libffi and GMP read a directive from it. curl
asks for `__builtin_available`, which is clang's and gaston does not have.

With gaston as with the reference, every step passes, and of the 4,505
results these do not:

| Package | With gaston | With the `cc` of the Mac |
|---|---|---|
| libffi (882 tests) | 4 fail: small structures and small complex numbers passed on the stack. libffi takes gaston, which says that it is GCC, for GCC's port to Darwin, and lays them out as that does (#180) | all pass |
| CPython (275 test modules) | 3 fail, with SIGSEGV in the tests of deep recursion: the build has no `-O` | the same 3 |
| Perl (2,761 test files) | 1 fails: `04-xs-rpath-darwin.t` runs `$Config{cc}` as the name of one program, and CC here has `--target` in it. 1 more is skipped: there is no C++ compiler beside gaston | all pass |

The 107 recipes of OpenSSL, the tests of curl (static and shared) and of GMP
give the same with both. The shared library of libpng has a file of
assembly, `arm/filter_neon.S`, and OpenSSL and GMP have theirs, which gaston
assembles for macOS (#158). Perl found two things in the compiler, which are
fixed: `-E` named gaston's own headers as files in its line markers, which
Perl's `makedepend` then took for files to build, and the options
`-no-cpp-precomp` and `-force_flat_namespace` were not known.

A build with gaston takes longer than one with clang where configure is long
(curl: 12 minutes against 3.5), and the cause is not measured.

### Known differences that stay

- `-S` writes no assembly. The text of `-asm` is never assembled, so offering it
  to build systems would be a claim that nothing checks. `-S -o /dev/null`
  compiles and writes nothing, which is what Kbuild's `cc-option` needs; with a
  real output it is an error, so gzip's probe for an underscore before symbols
  fails and still answers right.
- `$CC -v` says "GCC ... is not GCC". zlib's configure looks for `gcc` in lower
  case, does not find it, and builds with `-O` and without `HAVE_HIDDEN`. No
  result changes.
- gaston does not optimize, so tests that compute much are slower: gzip's take
  3m18s against 43s with musl-gcc.
- `--param name=value` is accepted for the parameters GCC 13 has, and the value
  is not checked: `--param=ssp-buffer-size=0`, which gcc refuses as out of
  range, passes.
- No `-O` level defines `__OPTIMIZE__` or takes `__NO_INLINE__` away, as GCC
  does: gaston compiles as `gcc -O0` at every level, and code under
  `#ifdef __OPTIMIZE__` commonly relies on the optimizer removing calls of
  functions that are declared and nowhere defined (fortify wrappers,
  `BUILD_BUG`), which would then not link.
- `-march`, `-mcpu`, `#pragma GCC target` and the `target` attribute define the
  `__ARM_FEATURE_*` macros of GCC 13 for what they name (`armfeature.go`), but
  those of SVE and of memory tagging, which gaston does not have: code that
  asks for these takes its portable path.
- `-mstrict-align` is accepted with a warning, for kernels pass it, and changes
  no code: members of packed structures are read and written unaligned, and
  structures and unions are copied several bytes at a time whatever their
  alignment. It does undefine `__ARM_FEATURE_UNALIGNED`, which GCC 13 keeps.
- gaston has no workaround for erratum 835769 of some Cortex-A53 revisions, and
  `-mfix-cortex-a53-835769` warns; the host's GCC has it off by default too. (For
  erratum 843419 the linker has one, on by default as in the host's GCC.)
- `-Werror=name` cannot fire for a warning that gaston does not give. Of those
  GCC gives by default: `div-by-zero`, `shift-count-overflow`, `overflow`,
  `sizeof-array-argument`, `format`, `return-local-addr` and
  `free-nonheap-object`. Unknown `-Wno-` names and bad values of known options
  are taken without a word.

## Random programs

`cmd/randprog` compiles programs of csmith 2.3.0 with the reference and with
gaston against a musl that gaston built, runs both and compares output and exit
status. A seed names a program.

```
go run ./cmd/randprog -seeds 1-200 -j 3     # floating point and packed structs
go run ./cmd/randprog -seeds 57 -keep       # keep the files of a difference
go run ./cmd/randprog -framecheck           # with GASTON_FRAMECHECK=1
go run ./cmd/randprog -profile bitfields    # turn csmith towards one thing; -help lists the profiles
```

`-float=false` and `-packed=false` leave those out. A seed whose program the
reference builds runs over 10 seconds is `REF-TIMEOUT` and is not counted; any
class but that and `SAME` makes the exit status 1. Without csmith the command says
that it checked nothing and exits with status 0.

`-o FILE` writes a line for each seed with its class, and `-diff FILE` compares
with such a file of an earlier run: the exit status is then 1 only if a seed
that passed there fails.

### On a Mac

`cmd/randprog -macos` compares gaston `--target=arm64-apple-macos13` with the
`cc` of the Mac (#159; `cmd/randprog/macos.go`), which gets
`-ffp-contract=off -mmacosx-version-min=13.0`. csmith is Homebrew's, and
`-headers` says where its headers are:

    brew install csmith
    go run ./cmd/randprog -macos -headers "$(brew --prefix csmith)/include/csmith-2.3.0" -profile arith -seeds 1-120 -j 3

The job "random programs on a Mac" of the workflow `macos.yml` runs seeds 1 to
120 of every profile with `-diff` against `randprog-macos/<profile>.txt`, and
keeps its results as the artifact `randprog-macos`, where those files come
from. Of 840 seeds, 703 are SAME, 133 REF-TIMEOUT and 4 OUTPUT.
The four OUTPUT results are seeds 24, 26, 52 and 80 of `arith`. All four
convert a floating-point value to an integer outside the destination
type's range, which has undefined behavior. clang's
`-fsanitize=float-cast-overflow` reports the conversion in each program.
Use csmith 2.3.0 for `-diff` so that each seed names the same program.

## What the failures are (master after PR #122)

All 47 entries pass. `stb` does since `<arm_neon.h>` exists (reduction 9). `brotli`, `xxhash` and `mbedtls` pass since
gaston compiles the inline asm they have (reduction 6).
`onig` passes since universal character names exist (reduction 11).
`tcc-self` passes since `long double` is binary128 (reduction 16). Every other program passes as its authors wrote it, LibTomMath
with its 128-bit product among them.

Each failure is the first one the program meets, reduced to a file in
`reductions/`; the file's first comment says what gcc prints and what gaston
does. Compile them with the flags of `muslsrc.UserFlags`. The first line of each
says what to expect of both compilers in a form that `TestReductions`
(`reductions_test.go`) checks, so one that starts to pass fails the test until
its line says so. Those that are about a command line and not about a program
are scripts, run in an empty directory with `CC` set, and their first line is
held the same way (`TestReductionScripts`); those of the linker that are fixed
are tests of the compiler's own package and are named by their test. Ranked by how much
ordinary C each one stops:

| # | Reduction | What differs | Stops |
|---|---|---|---|
| 1 | `atomic-keyword.c` | fixed by PR #102 (it was: `_Atomic`, as qualifier or `_Atomic(T)`, is a syntax error) | any C11 program with atomics |
| 2 | `stdatomic-header.c` | fixed by PR #93 (it was: `<stdatomic.h>` is not found under `-nostdinc`, so under `-musl`) | quickjs, which now stops on 4 |
| 3 | `knr-definition.c` | fixed by PR #100 (it was: a K&R function definition is a syntax error) | bc, which passes now |
| 4 | `range-designator.c` | fixed by PR #103 (it was: `[a ... b] =` is a syntax error (GNU)) | quickjs, which compiles now |
| 5 | `undef-option.c` | fixed by PR #95 (it was: `-U NAME` defines NAME as empty) | found while looking for a way past 6 |
| 6 | `inline-asm.c`, `inline-asm-yield.c`, `inline-asm-carry.c` | fixed for the instructions in the table of `asmtable.go` (it was: inline asm with instructions is an error) | xxhash, brotli and mbedtls, and curl and coreutils under `cmd/buildsys`, which all compile now |
| 7 | `clear-cache.c` | fixed by PR #102 (it was: no `__clear_cache`; the linker supplies it now) | tcc, which passes now |
| 8 | `implicit-declaration.c` | fixed by PR #109 (it was: a call to an undeclared function is an error; gcc 13 accepts it with a warning, gcc 14 does not) | pcre2, until `-DHAVE_UNISTD_H=1` |
| 9 | `neon-header.c` | fixed (it was: `<arm_neon.h>` is refused) | stb, and any program that includes it on `__aarch64__` alone; most have a switch for a portable path |
| 10 | `typeof-literal.c` | fixed by PR #105 (it was: a compound literal whose type name has `typeof(expression)` in it: "type has no size") | a macro that takes the address of a value of any type, `(__typeof__(v)[1]){v}` |
| 11 | `universal-character-name.c` | fixed by PR #112 (it was: `\uXXXX` and `\UXXXXXXXX` in a string literal or character constant: "universal character names are not supported") | onig, which passes now |
| 12 | `known-condition.c` | fixed by PR #109 (it was: the call behind `if (x && 0)` is compiled, so the function has to exist; gcc -O0 drops it) | ltm, which passes now |
| 13 | `mode-attribute.c` | fixed by PR #108 (it was: `__attribute__((mode(TI)))` and the other integer modes are an error; before batch 29 they were ignored, and the 128-bit product silently had 64 bits) | ltm |
| 14 | `iec-559-macros.c` | fixed by PR #109 for the names gcc itself predefines (it was: `__GCC_IEC_559` and `__FLT_EVAL_METHOD__` are not predefined); `<stdc-predef.h>` is glibc's and is not included, as under musl-gcc | ltm and ltm-32bit, which pass now |
| 15 | `movw-relocation.s` | fixed by PR #109 (it was: the linker refuses `R_AARCH64_MOVW_UABS_*`, an absolute address in the immediates of MOVZ and MOVK); an object for the assembler, since neither gcc nor gaston writes that from C | tcc-self: every object TinyCC writes |
| 16 | `long-double-size.c` | fixed: `long double` is binary128 under `-musl` (it was: 8 bytes, since musl was built with `-mlong-double-64`; gcc's has 16) | tcc-self, which passes now: a tcc built that way refused every long double constant ("can't cross compile long double constants"), `tcc.c` has some, so it could not compile itself |
| 17 | `unused-static-inline.c` | fixed by PR #112 (it was: a static function that is declared inline is compiled although nothing refers to it, so what it calls has to exist; gcc compiles it only if something compiled refers to it, at -O0 too) | dash-tools: `mksyntax.c` includes `parser.h`, whose inline functions call into the parser; any file that includes a header for part of what it defines |
| 18 | `relocatable-link.sh` | fixed on this branch (it was: `-r` is refused, "not supported: the linker makes executables only"); `relink.go` links objects into one object, held to GNU ld's `-r` by `TestRelocatableAgainstLd` | busybox: Kbuild links the objects of a directory into `built-in.o` with `$(LD) -r`, and LD is `$(CC) -nostdlib` |
| 19 | `cc-option-probe.sh` | fixed on this branch (it was: `-S` is an unrecognized option, so Kbuild's `cc-option`, which compiles nothing with `-S -o /dev/null -xc /dev/null`, hears "no" about every option); `-S` with the output thrown away is a whole compile that writes nothing, and with another output an error | no build, and that is the harm: BusyBox was built without the 30 options that its `Makefile.flags` asks about, `-std=gnu99` and `-funsigned-char` among them, and nothing said so |
| 20 | `TestArchiveUnderAnyName` | fixed on this branch (it was: an archive whose name ends in `.o` is read as an object, "open archival/built-in.o: EOF"; Kbuild's `built-in.o` of a directory without objects is an archive with no members) | busybox, at its link |
| 21 | `TestLinkVerbose` | fixed on this branch (it was: "the linker does not implement '--verbose'") | busybox: the last link of `scripts/trylink` has `-Wl,--verbose` |
| 22 | `TestExecutableSections` | fixed on this branch (it was: an executable has no section headers, and GNU strip answers "the input file has no sections") | busybox, and any build that strips what it installs |
| 23 | `weak-call.sh` | fixed on this branch (it was: a call of a weak function in the file that defines it is bound to that definition with no relocation, so a strong definition in another file is not the one called; through a pointer it was) | none: found while testing `-r` against GNU ld (musl's `weak_alias` is an alias, and those calls were relocated) |
| 24 | `TestExecutableSymbols` | fixed on this branch (it was: an executable and a shared library have no symbol table, so `nm` answers "no symbols" and valgrind prints `???` for every function; and valgrind read nothing of a static executable, whose memory of zeros had a segment of its own with nothing in the file) | no build: sed's and BusyBox's tests under valgrind run as before, and their reports name the function |

### Known differences that stop no program

- `-E` prints an identifier that was written with a universal character name
  in UTF-8 (`\u00e9` and `é` both come out as `é`); gcc 13 prints
  `\U000000e9` for both. The object file's symbol is the UTF-8 name in both
  compilers, so the two link with each other.
- gcc warns about an identifier that is not in Unicode normalization form C
  (`-Wnormalized`); gaston does not.
- A static function that is declared inline or `always_inline` and that nothing
  refers to is checked but not compiled (reduction 17), so an error that only
  code generation has is not reported in it. Those are all of the kind "gaston
  does not provide this", where gcc accepts the function: "access to an _Atomic
  object of N bytes needs the locks of libatomic", and the back end's own
  limits (an operand that no instruction encodes). Every constraint that gcc
  diagnoses in such a function is found before code generation and is still
  reported (`TestOnDemandErrors`).

`sqlite` and `sqlite-no-barrier` pass since PR #90 (code of any size) and
PR #92 (the `__sync_*` and `__atomic_*` builtins).

`_Atomic` is the C11 qualifier and specifier since PR #102, and `x++` on an
atomic object is one atomic operation.

`quickjs` passes since PR #107. It compiled since PR #103 and ended in
`InternalError: stack overflow`: QuickJS allows itself 256 KB of stack and every
temporary had its own stack slot for the whole function, so `JS_CallInternal`
took 43,552 bytes against gcc -O0's 1,696. Temporaries that are not needed at
the same time share storage now, and it takes 3,344.

`tcc-self` passes since `long double` is binary128 under `-musl` (reduction 16):
gaston's tcc and gcc's write the same bytes for `tcc.c`, twice over, and for all
82 programs, which print the same.
