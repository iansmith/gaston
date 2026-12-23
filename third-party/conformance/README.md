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

To refresh the committed baseline, or to see what changed since it:

```sh
go run ./cmd/conformance -o third-party/conformance/results.txt
git diff third-party/conformance/results.txt
```

| flag | meaning |
|------|---------|
| `-run REGEXP` | only tests whose `<corpus>/<name>` matches |
| `-keep DIR` | keep each test's objects and binaries under DIR |
| `-no-build` | reuse the previous gaston and archive |
| `-j N`, `-timeout D` | parallelism (default: cores) and run timeout (10s) |
| `-headers builtin` | gaston's own built-in headers instead of picolibc's |
| `-shim FILE.c` | triage only, see below |

Do not run two instances in one checkout: both rebuild `build/picolibc-ws`.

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
  `libc/`), then `-link`, then run with a 512 MiB stack limit. Only `-D`/`-U`
  from `dg-options` are passed on.
- `LINK-FAIL` includes a link that succeeded with an unresolved symbol referred
  to by the test's own object: gaston's linker only warns and patches in zero.
- A compiler hang is `COMPILE-FAIL`.
- `skip-feature.txt` turns a non-PASS into `SKIP-FEATURE`, with a reason per test.

`SKIP-REF` reasons are in `details.tsv`.

## Triage shim

Two library/linker gaps (no `_exit` in the archive; `__builtin_abort` and
friends left as ordinary calls) stop about 700 programs before they test
anything. `-shim third-party/conformance/triage-shim.c` supplies both, so the
failures behind them show:

```sh
go run ./cmd/conformance -shim third-party/conformance/triage-shim.c
```

`results.txt` is always generated without it. Once the gaps are fixed on master,
delete the shim.

See `TRIAGE.md` for the failure groups.
