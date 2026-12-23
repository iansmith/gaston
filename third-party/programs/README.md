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
inputs are in `workloads/`. The sources are never edited.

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

`lua-switch` and `sqlite-no-barrier` are the same two programs with a define
that avoids a construct gaston does not compile, so that the rest is still
checked: `-DLUA_USE_JUMPTABLE=0` and `-DSQLITE_MEMORY_BARRIER=0`.

## What the failures are (master after PR #90)

- `sqlite`: `__sync_synchronize` is not a builtin; no `__sync_*` or
  `__atomic_*` one is.

`sqlite-no-barrier` crashed on start until addresses stopped coming from a
literal pool at the start of `.text`: `sqlite3.c` has 2 MiB of code and a
PC-relative literal load reaches 1 MiB. It passes now.

`lua` failed to compile until a `static` array of label addresses (`&&label`)
was accepted; it passes now.
