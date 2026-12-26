# musl: sources and the gcc reference oracle

| Path | What |
|---|---|
| `fetch.sh` | populates `./musl` (1.2.5 tarball, sha256 pinned) and `./libc-test` (commit pinned) |
| `reference.sh` | builds both with gcc, runs the tests, rewrites `reference/` |
| `reference-shared.sh` | builds musl with gcc once more, with `libc.so`, into `build/musl-shared-ref/` |
| `libc-test-deferred.txt` | tests left out of the target set, none now; only the project owner adds entries |
| `gaston/` | baseline results of `cmd/libctest`, pure and both hybrid directions |
| `known-flaky.txt` | tests always reported `FLAKY`, with the reason |
| `reference/libc-test-static.txt` | `<suite>/<name> PASS\|FAIL\|TIMEOUT\|BUILDFAIL\|FLAKY` |
| `reference/libc-test-dynamic.txt` | the same of the dynamic programs, written by `cmd/libctest -mode dynamic-reference -update-baseline` |
| `reference/libc-objects.txt` | source file of every object in `libc.a`, plus the crt objects |
| `reference/libc-symbols.txt` | `<symbol> <nm type>` for every defined global/weak symbol in `libc.a` |
| `reference/libc-object-sizes.txt` | `<symbol> <bytes>` for those that are objects |
| `reference/libc-so-symbols.txt` | `<symbol> <binding> <kind> [<bytes>]` for what `libc.so` exports, written by `reference-shared.sh` to `build/musl-shared-ref/` |
| `gaston/symbol-differences.txt` | intended differences between the symbols of `build/libmusl.a` and the reference, with the reason |

`reference.sh` takes about 25 s on 16 cores (`RUNS`, default 3; `TIMEOUT`
per test, default 30 s; `JOBS`, default `nproc`). Everything it builds is under
`build/musl-ref/`; per-test output is in `build/musl-ref/logs/run<N>/`, build
errors in `logs/libc-test-build.log`. It takes its musl source from the verified
tarball in `build/dl/`, not from `./musl`, and its libc-test source from the
committed tree of `./libc-test`, so local edits or leftovers cannot leak in.

The reference results are the full gcc results. The deferred list in
`design/musl-support-plan.md` is **not** applied to them.

## Reference configuration

gcc 13.3.0 (Ubuntu 24.04, linux/arm64), musl configured with
`--disable-shared --enable-wrapper=gcc CC=gcc`, no extra flags. This gcc
defaults to PIE, so musl's configure sets `AOBJS = $(LOBJS)`: `libc.a` holds
the `-fPIC` (`.lo`) objects. gcc's own defaults (`-fstack-protector-strong`,
PIE, `-O0` for tests) apply to the tests.

`libc-objects.txt` has 1345 `libc.a` sources and 5 crt sources. 16 of them are
`.s`/`.S` files (aarch64 `crti`, `crtn`, `fenv`, `dlsym`, `tlsdesc`, `vfork`,
`setjmp`, `longjmp`, `restore`, `sigsetjmp`, `memcpy`, `memset`,
`__set_thread_area`, `__unmapself`, `clone`, `syscall_cp`).

## Comparing the symbols (`cmd/muslbuild`)

After a build in which every file compiled, `go run ./cmd/muslbuild` compares
the global and weak symbols of `build/libmusl.a` with the reference: which are
defined, whether strong or weak, function or object, and the size of objects. A
difference that `gaston/symbol-differences.txt` does not explain, and an entry
there that explains nothing, is printed as a `FINDING` and makes the exit status
nonzero.

Not compared is the section of an object. gaston writes constant objects and
objects initialized with zeros to `.data`, and tentative definitions as COMMON
symbols. The visibility differs for `__overflow` and `__uflow`, which musl makes
protected only `#ifdef __PIC__`, as gcc builds it.

## The shared library (`cmd/muslbuild`)

`cmd/muslbuild` compiles `src/` and `ldso/` once more with `-fPIC` and links
`build/libmusl.so`, which is `libc.so` and its loader in one file, as musl's
Makefile does (`-static` leaves it out). gaston's linker supplies what musl has
in assembly there: the entry `_dlstart`, the jump into the program, `dlsym` and
the functions of thread-local descriptors (`ldsoprims.go`). Every symbol that it
exports is compared with `reference/libc-so-symbols.txt`; a difference is a
`FINDING`. `-install` puts it into the sysroot as `lib/libc.so` with a link
`ld-musl-aarch64.so.1`. Programs look for the loader in `/lib`, or where
`-syslibdir <dir>` says.

## Running libc-test with gaston (`cmd/libctest`)

After `fetch.sh` and `reference.sh`, from the repository root:

    go run ./cmd/libctest                               # pure: gaston compiles and links
    go run ./cmd/libctest -mode hybrid                  # both cross-checks below
    go run ./cmd/libctest -mode hybrid -ld gaston       # the same, linked by gaston instead of GNU ld
    go run ./cmd/libctest -mode dynamic                 # dynamic programs on gaston's libc.so
    go run ./cmd/libctest -mode dynamic-hybrid          # the two cross-checks of these with gcc and GNU ld
    go run ./cmd/libctest -check                        # one gcc object at a time in 22 passing tests
    go run ./cmd/libctest -bisect functional/strtol     # which gaston objects break one test

Each run rebuilds gaston and `libmusl.a` first and publishes them to `build/`
(`-no-build` takes them from there). libc-test is built by its own Makefile,
with the harness as `CC` and `AR`; for gaston, gcc-only flags are dropped and
sources are compiled with `muslsrc.UserFlags`, musl as installed for gaston:
`-nostdinc`, `-musl` and its header directories.

Every run works in a directory of its own, `build/libctest/<what>/run.*`
(`<what>` is the mode, `bisect` or `check`), so two runs in one checkout do not
collide; `last` links to the most recent one that finished. The result files are
copied next to it, to `build/libctest/<mode>/`:

| Path | What |
|---|---|
| `libc-test-static.txt` | result file, format of `reference/` plus `CRASH` and `LINKFAIL` |
| `causes.txt` | every ranked cause; the console shows the top ten of each |
| `last/<mode>/logs/<suite>/<name>.log` | output of each test run; `logs/make.log` the build |
| `last/<mode>/obj/**/*.err` | compile and link diagnostics |

The exit status is 0 only when every target test (PASS in the reference,
not deferred) passes. A run also prints what got better or worse than the
baseline in `gaston/` (`libc-test-static.txt`, `libc-test-gcc-tests.txt`,
`libc-test-gcc-libc.txt`); `-update-baseline` rewrites it.

**Pure** mode is the finish line. Tests run through a gaston-built `runtest`
once that links and tells a passing program from a failing one; until then they
run directly, with the same timeout and the 100 KiB stack limit. The first line
of `causes.txt` says which.

**Hybrid** modes check that pure mode is not gaston agreeing with itself. GNU ld
links, and tests run through the reference's `runtest`.

- `gcc-tests`: the reference's `musl-gcc` compiles the tests with libc-test's own
  command lines; they link with gaston's `libmusl.a` and `crt1.o`, and with the
  routines gaston's linker emits, exported as relocatable objects by the root
  package's `TestExportMuslPrims`. The `api/` header checks of this mode involve
  no gaston code.
- `gcc-libc`: gaston compiles the tests; they link with the reference's `libc.a`
  and startup files.

**Dynamic** modes, after `reference-shared.sh`, build every test as a dynamic
program, and the libraries that some of them load. In `dynamic` everything is
gaston's; in `dynamic-gcc-tests` gcc and GNU ld make programs and libraries, on
gaston's `libc.so`; in `dynamic-gcc-libc` gaston makes them, on the reference's.
`-no-pie` links the programs at a fixed address. The `api/` checks compile
nothing else than in the static modes and are left out. `api/main` and
`musl/pleval` do not link with gcc either: one needs `api/unistd.o`, which does
not compile, the other a function that `libc.so` hides.

Most `math/*l` tests have tables of cases for a `long double` of 53 or 64 bits and
none for binary128: with either compiler they run and check nothing, and each
result file's summary counts them. `TestQuadPrograms` of the root package fills the gap: it
compares every `l` function of the library, real and complex, with what gcc's
build of musl gives (`testdata/quad/library.c`).

**Check** (`-check`, `-check-tests`) starts from tests built wholly by gaston,
linked by GNU ld, and replaces one object that the link took in (of the library,
a `common/` helper or the test) by gcc's at a time. The test must keep passing.
The result is `build/libctest/check/check.txt`.

**Bisect** replaces the same objects with the reference's until the test passes,
and prints a minimal such set.

**What the `api/` tests prove.** They only check that the headers declare what
they should, so they are worth as much as gaston's type checks.
`go run ./cmd/apimutate` changes each check in every way its declaration allows
(another type, a parameter more, `const`, the header left out) and lists each
change on which `gcc -pedantic-errors` and gaston disagree; `-sample n` makes
only `n` changes, as the Go tests do. It takes gaston from `build/gaston`.

## libc-test layout

Paths are relative to the libc-test root.

| Path | What |
|---|---|
| `src/functional/*.c`, `src/regression/*.c`, `src/musl/pleval.c` | one test per file, each with its own `main` |
| `src/math/*.c` | one test per function; vectors in `src/math/{crlibm,ucb,sanity,special}/*.h`. `src/math/gen/` is a vector generator, not tests |
| `src/api/*.c` | header checks, compile only; `src/api/main.c` is `int main(){}` |
| `src/common/*.c`, `*.h` | helpers, archived into `common/libtest.a`; `runtest.c` is also the per-test runner |
| `src/common/options.h.in` | run through `$(CC) -E` to make `common/options.h`, needed by `api/` |
| `src/*/<name>.mk` | per-test overrides of flags, objects and which binaries exist |
| `Makefile`, `config.mak.def` | all rules; `config.mak.def` is used unchanged as `config.mak` |

## Flags

`CC` is the `musl-gcc` wrapper from the reference install. Compile (cwd is the
libc-test root; `B` is the build directory):

    -I$B/common -Isrc/common -pipe -std=c99 -D_POSIX_C_SOURCE=200809L
    -Wall -Wno-unused-function -Wno-missing-braces -Wno-unused -Wno-overflow
    -Wno-unknown-pragmas -fno-builtin -frounding-math
    -Werror=implicit-function-declaration -Werror=implicit-int
    -Werror=pointer-sign -Werror=pointer-arith -g -D_FILE_OFFSET_BITS=64 -c

Additions:

- `api/*`: `-pedantic-errors -Werror -Wno-unused -D_XOPEN_SOURCE=700`. These
  are strict: any diagnostic fails the check.
- `musl/pleval`: `-w`.

Static link:

    -static -g <test>.o $B/common/libtest.a
    -lpthread -lm -lrt -lcrypt -ldl -lresolv -lutil -lpthread <extra objects>

- `functional/tls_align` also links `functional/tls_align_dso.o`, compiled with
  the flags above (no `-fPIC -DSHARED`). It is the only test with extra objects.
- `api/main` links all 79 `api/*.o`.
- musl ships all of the `-l` libraries except `libc.a` as empty archives.

What `musl-gcc -static` really passes to the linker, in order:

    Scrt1.o crti.o <gcc>/crtbeginS.o  <objects and -l flags>
    --start-group libgcc.a libgcc_eh.a libc.a --end-group  <gcc>/crtendS.o crtn.o

Headers come from the musl install and then gcc's own `include/`
(`-nostdinc -isystem`).

### libgcc

The reference leans on libgcc for binary128 `long double`; gaston's linker
supplies the same functions itself (`quadrt.go`). `libc.a` leaves
these undefined: `__addtf3 __divtf3 __eqtf2 __extenddftf2 __extendsftf2
__fixtfdi __fixtfsi __fixunstfsi __floatditf __floatsitf __floatunsitf __getf2
__gttf2 __letf2 __lttf2 __multf3 __netf2 __subtf3 __trunctfdf2 __trunctfsf2
__unordtf2`, and for complex code `__muldc3 __mulsc3 __multc3`. The test
objects additionally need `__floatunditf`.

## Building the same tests with another compiler

Use libc-test's Makefile rather than re-listing tests, as `reference.sh` does
in `ltmake()`:

- Run it on a copy of libc-test: a missing `config.mak` is created in the
  source directory.
- Pass `B=<dir> CC=<compiler>` and
  `{functional,regression,math,musl}.BINS_TEMPL=bin-static.exe`. Without the
  override, `functional`, `regression` and `musl` also build dynamic binaries,
  and `math` builds **only** dynamic ones. We link math tests statically.
- Build `common/libtest.a` first, then the `*-static.exe` targets. Do not use
  the `all` or `*.err` targets: each static `.err` depends on the dynamic one.
- A failed compile or link prints `BUILDERROR` but make still exits 0. Decide
  `BUILDFAIL` by whether the `.o`/`.exe` exists.
- `api/<name>` is `PASS` if `api/<name>.o` compiled. `api/main` is linked and
  run, using `'api/main-static.OBJS=$(api.OBJS)'`.

## Dynamic-only tests (in the dynamic reference alone)

A test is dynamic-only when its `.mk` sets `$(N).BINS:=$(B)/$(N).exe`:
`functional/dlopen`, `functional/tls_align_dlopen`,
`functional/tls_init_dlopen`, `regression/tls_get_new-dtv`. Files whose `.mk`
empties `BINS` (`*_dso.c`) are shared-object sources, not tests. The
`BINS_TEMPL` override above leaves both kinds alone.

## Running and pass/fail

    env -i PATH=/usr/bin:/bin HOME=<dir> runtest-static.exe -t 30 <test>-static.exe </dev/null

- cwd is a fresh empty directory per test and run; no arguments.
- **PASS means exit status 0.** `runtest` exits non-zero for a non-zero exit
  status, a signal or a timeout, and prints `FAIL <path> [status N]`,
  `[signal X]` or `[timed out]`; `[timed out]` becomes `TIMEOUT`.
- A passing test may print output. Math tests print lines starting with `X`
  for ulp errors upstream tolerates.
- `runtest` sets the child's stack limit to **100 KiB** (`RLIMIT_STACK`). Code
  with much larger stack frames than gcc's can fail here for that reason alone.
- `runtest`'s own default timeout is 5 s. We pass 30 s.
- Use the reference's `build/musl-ref/tests/common/runtest-static.exe` when
  testing another compiler, so the runner is not itself under test.

### What tests need from the host

No test needs arguments, data files or network access beyond loopback.

- `/bin/sh`: `popen`, `vfork`, `wordexp`, `execle-env`; `spawn` needs `echo` on
  `PATH`; `env` manipulates its own environment.
- Writable `/tmp` (`fdopen`, `wordexp`, `fflush-exit`,
  `ftello-unflushed-append`, `tmpfile` users).
- `/dev/shm` for POSIX semaphores and shared memory (`sem_open`,
  `pthread_cancel-points`, `sem_close-unmap`); SysV IPC (`ipc_*`); a loopback
  interface (`socket`).
- Run as an ordinary user. Running as root was not tried.

Nothing is long-running: the slowest, `regression/daemon-failure`, takes about
0.3 s, and no other test exceeds 0.2 s with gcc.

Tests of one run execute in parallel. Only static binaries run, and runs are
sequential, so no test runs twice at once. Do not run two copies of the script
or another libc-test run on the same host at the same time: SysV IPC keys and
shared-memory names are host-wide.

## Results against the gcc reference

| Test | Result | Why |
|---|---|---|
| `api/unistd` | BUILDFAIL | musl 1.2.5 `unistd.h` has no `_PC_TIMESTAMP_RESOLUTION` |
| `api/main` | BUILDFAIL | needs `api/unistd.o` |
| `functional/mntent` | FAIL | `mntent.c:45`, `mnt_opts` is not `"defaults"` |
| `functional/strptime` | FAIL | musl rejects `%F`, `%s`, `%z` and related formats |
| `functional/strtold` | FAIL | binary128 hex input differs in the last bit |
| `functional/wordexp` | FAIL | musl's shell-based `wordexp` differs on `$1`, `$*`, `$@` and more |
| `math/powf` | FAIL | wrong floating-point exception flags in directed rounding (`RU powf(FLT_MAX,1)`) |
| `regression/regex-backref-oob` | FAIL | `regexec` reports no match on multibyte backreference input |
| `regression/regexec-backref` | FAIL | `regexec` backreference match and offsets wrong |
| `functional/ipc_msg`, `ipc_sem`, `ipc_shm` | FLAKY | clock race in the test, see `known-flaky.txt` |

The "why" column summarizes the test output; root causes inside musl were not
investigated.
