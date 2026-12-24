# gaston

## Options

`gaston` with no arguments lists its options. `.S` and `.s` files are not assembled by gaston: they are passed to the host's `gcc`.

## Checking a change

```sh
go run ./cmd/checkall
```

runs every check a change has to pass and prints one line for each: whether it is no worse than its tracked baseline. It exits 1 if any stage is worse or did not finish. The full output of a stage is in `build/checkall/<stage>.log`. It takes about a quarter of an hour.

The stages, in order: `generate` (`go generate .` changes nothing), `vet` (build and vet), `archive` (the rebuilt picolibc archive is the tracked one), `test` (`go test ./...`), `muslbuild` (musl compiles and its symbols are the reference's), `conformance` and `conformance-musl`, `libctest-pure` and `libctest-hybrid`, `progtest` and `constructs`.

| flag | effect |
|---|---|
| `-install` | install the rebuilt archive and headers instead of comparing them: for a change that alters the code gaston generates |
| `-only a,b`, `-skip a,b` | run only, or all but, these stages |
| `-j N` | parallel jobs of every stage (default 4) |
| `-buildsys` | also build the programs with their own build systems |
| `-randprog A-B` | also compare the random programs of these seeds with gcc (needs csmith) |
| `-list` | print the commands and run nothing |
| `-refresh` | run nothing: copy the results of the last run over the tracked baselines and print what changed |

The host must be linux/arm64 with Go, gcc and git, and the sources the harnesses use must have been fetched: `third-party/musl/fetch.sh` and `reference.sh`, `third-party/conformance/fetch.sh` and `third-party/programs/fetch.sh`.
