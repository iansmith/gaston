# Differential conformance harness

Builds and runs every program of three corpora twice, with gcc (the reference)
and with the gaston in this checkout, and compares exit status and stdout.

## Usage

From the repository root, on linux/arm64 with gcc, git and Go:

```sh
third-party/conformance/fetch.sh     # once; pinned, sparse, into corpus/ (gitignored)
go run ./cmd/conformance             # about 40 s on 16 cores
```

The run builds gaston and a fresh picolibc archive (`build/conformance/`), then
writes `results.txt` and `details.tsv` (the reason for every non-PASS) there.
It does nothing under `go test ./...`.

After a compiler change, see what moved:

```sh
go run ./cmd/conformance -diff
```

It prints the tests that got better, those that got worse (passed in
`results.txt` and do not now, or are missing from a whole run) and those that
changed class otherwise, and exits 1 if any got worse. With `-run`, only the
selected tests are compared.

To refresh the committed baseline:

```sh
go run ./cmd/conformance -o third-party/conformance/results.txt
git diff third-party/conformance/results.txt
```

| flag | meaning |
|------|---------|
| `-libc musl` | test against the gaston-built musl instead of picolibc |
| `-run REGEXP` | only tests whose `<corpus>/<name>` matches |
| `-keep DIR` | keep each test's objects and binaries under DIR |
| `-no-build` | reuse the gaston and archive of the last run that finished |
| `-j N`, `-timeout D` | parallelism (default: cores) and run timeout (10s) |
| `-headers builtin` | gaston's own built-in headers instead of picolibc's |
| `-diff` | compare with the tracked `results.txt`; exit 1 if any test got worse |

Several runs can share a checkout: each builds in its own
`build/conformance/run.*`. `results.txt` and `details.tsv` are those of the run
that finished last; use `-o` to keep the results of one.

## Against the gaston-built musl

```sh
third-party/musl/fetch.sh            # once
go run ./cmd/conformance -libc musl [-diff]
```

This builds `libmusl.a` and `crt1.o` with `cmd/muslbuild` in the run's own
directory (with `-no-build`, only if they are absent), compiles each test with
the flags `cmd/libctest` uses (`muslsrc.UserFlags`) and links it with `-musl`.
It writes
`results-musl.txt` and `details-musl.tsv`, and `-diff` compares with the tracked
`results-musl.txt`. The reference is still gcc with the host's glibc.

## The compile-only suite

```sh
go run ./cmd/conformance -compile [-diff]
```

GCC's `gcc.c-torture/compile` tests have no program to run: each is compiled to
an object with `-c`, by gcc and by gaston, with `-fpermissive` and the headers
and flags the execute tests get. It writes `results-compile.txt` and
`details-compile.tsv`, and `-diff` compares with the tracked
`results-compile.txt`.

- The flags of `dg-options` and `dg-additional-options` go to both compilers.
  An option gaston does not have is left out and the test judged without it;
  the run names those options.
- `dg-do`, `dg-require-effective-target` and `dg-skip-if` make a test
  `SKIP-REF` when they name a target or feature this host does not have.
- Other directives (`dg-final`, `dg-add-options`, `dg-require-weak` and the
  rest) are ignored, and counted at the end of the run.
- `SKIP-FEATURE` is a failure whose message states a decision (`vector_size`,
  `scalar_storage_order`; inline asm with a template, an output of an empty one
  that nothing writes, `asm goto`), or a test listed in
  `skip-feature.txt` (nested functions).

## Corpora

| name | source | pin |
|------|--------|-----|
| c-testsuite | c-testsuite/c-testsuite `tests/single-exec` | 5c72756 |
| gcc-torture | gcc-mirror/gcc `gcc.c-torture/execute` | b71f1de (releases/gcc-13.3.0) |
| tinycc | TinyCC/tinycc `tests/tests2` | 812efdd |

`gcc.c-torture/execute/builtins/` is not run: its programs link against
GCC-specific helper files and check GCC's builtin expansion.

## How a test is judged

- Reference: `gcc -O0 -w -std=gnu11` plus the test's `dg-options`, `-lm -pthread`.
  A build failure, signal or timeout is `SKIP-REF`. A nonzero exit status is a
  normal expectation.
- gaston: `-c` with `-nostdinc` against the headers that match the archive (plus
  `libc/`), then `-link`, then run with a 512 MiB stack limit. Only `-D`,
  `-U` and `-fgnu89-inline` from `dg-options` are passed on.
- `LINK-FAIL`: `details.tsv` names the undefined symbols, and the archive member
  that refers to one if it is not the test itself.
- A compiler hang is `COMPILE-FAIL`.
- `skip-feature.txt` turns a non-PASS into `SKIP-FEATURE`, with a reason per test.

`SKIP-REF` reasons are in `details.tsv`.

See `TRIAGE.md` for the failure groups.
