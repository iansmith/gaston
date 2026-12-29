# Debug information for `-g`: plan, branch, tests and timing

Written 2026-12-29 against master `a247fd87` (version 1.1). The decision log
below is authoritative where the text and it differ.

**Goal:** `gaston -g` writes DWARF debug information, the linker keeps it, and
`addr2line`, gdb and valgrind show source files, line numbers, call stacks and
variables for programs that gaston compiled.

**Two conditions the work must meet:**

1. Without `-g`, every object and executable is the same bytes as today, in
   the same time.
2. With `-g`, the machine code is the same as without it. Only sections that
   are not loaded are added.

Contents: the decisions, where gaston stands, the stages, the work in the
code, the worktree and branch, testing that it is right, testing with timing,
and the slowest files with and without `-g`.

---

## Decision log

| # | Date | Decision | By |
|---|---|---|---|
| 1 | 2026-12-29 | **gaston writes DWARF version 5.** Not version 4, which this plan first recommended as the simpler one. Section 3.3a says what that means for each stage. | Ian Smith |
| 2 | 2026-12-29 | The timing hook `ztimelog.go` is committed to master, behind the build tag `timelog`. | Ian Smith |

A decision here is settled. What is still open is in section 2 and section 8.

---

## 1. Where gaston stands

| Fact | Where |
|---|---|
| `-g`, `-g0`..`-g3`, `-ggdb`, `-gdwarf-N`, `-gz` are accepted and do nothing | `flags.go:29` (`debugLevel`), `flags.go:170` |
| `-gsplit-dwarf` is ignored with "no debug information is written" | `flags.go:149` |
| An object has `.text .rodata .data .bss .symtab .strtab .rela.* .shstrtab` and no `.debug_*` | `objgen.go:5` (the fixed layout) |
| The linker drops every input section that is not loaded, and the relocations for it | `linker.go:284`, `linker.go:451` |
| `--strip-debug` and `-S` are accepted with "there is no debug information" | `linkflags.go:24`, `linkflags.go:26` |
| Executables and shared libraries have `.symtab` and `.strtab` since PR #143 | `execsymtab.go` (`fileTail`) |
| The assembler turns `.cfi_*` in a `.s` file into `.eh_frame` or `.debug_frame` | `asmcfi.go` |
| The assembler parses `.file` and `.loc`; its `-g` is accepted and does nothing | `asmdirective.go:260`, `asmdirective.go:1443`, `asmdriver.go:53` |
| No branch, tag, commit or pull request has DWARF code for C | searched 2026-12-29: all refs, all 2,198 commits, all 116 PRs |

So nothing exists to build on but the call frame encoder of the assembler. The
host has `readelf`, `objdump`, `addr2line`, `objcopy` and valgrind; gdb is not
installed (`sudo apt-get install gdb`).

---

## 2. The stages

One branch and one pull request for each stage. Each stage is useful by itself
and each has something to compare with.

| Stage | What | Shows as | Compare with |
|---|---|---|---|
| A | The linker keeps and relocates `.debug_*` sections of its inputs; `-S` and `--strip-debug` remove them | An executable linked by gaston from objects of `gcc -g` has gcc's debug information | GNU ld's link of the same objects |
| B | The compiler writes line numbers: `.debug_line`, and a `.debug_info` with the unit and its functions | `addr2line`, `gdb break file.c:12`, valgrind prints `file.c:12` | gcc's line table for the same file |
| C | Call frame information for C functions in `.debug_frame` | valgrind and gdb show the whole call stack, not only the innermost frame | the frame layout in `callconv.go` |
| D | Types and variables: globals, parameters, locals | `gdb print x`, `ptype struct s`, `info locals` | gcc's `.debug_info` for the same file |
| E | The rest: `-g1` and `-g3`, `-g` for `.s` files, `.loc` | as gcc | gcc |

A comes first because it needs nothing from the compiler and has an exact
reference. After A and B a program is debuggable by line. C is small and fixes
what valgrind could not do in PR #143. D is the largest.

**Decided:**

- **DWARF version 5** (decision 1). It is what gcc 13 writes by default, so
  gaston's sections and gcc's for the same file are compared as they are, with
  no option for gcc. The tools on the host read it: readelf 2.42, valgrind
  3.22 and `debug/dwarf` of Go 1.26. The linker of stage A takes any version,
  since it only joins and relocates.

**To decide before stage B:**

- **Names of files.** The AMD64 check compares gaston's output on two hosts byte
  for byte. A unit's directory (`DW_AT_comp_dir`) is an absolute path, so it
  differs between checkouts. There is no `-fdebug-prefix-map` or
  `-ffile-prefix-map` today; stage B needs one of them, and must write no
  time and no host name.
- **`.debug_frame` or `.eh_frame`.** `.eh_frame` is loaded and would change every
  executable, with or without `-g`. `.debug_frame` under `-g` only is
  recommended, which keeps condition 1.

---

## 3. The work in the code

### 3.1 Options (stage A and B)

- `flags.go`: keep the level that `debugLevel` matches now and drops. The last
  of several wins and `-g0` is off. `driver.go` gets the field.
- `linkflags.go`: `strip-debug` and `S` become real. `-s` already means no
  symbol table (`symNone` in `execsymtab.go`) and must drop debug sections too.
- The notes "no debug information is written" and "there is no debug
  information" go where the option is implemented.

### 3.2 The linker (stage A)

- `linker.go:284` skips a section without `SHF_ALLOC`, and `linker.go:451`
  skips the relocations for one. Sections named `.debug_*` are now read, joined
  by name in the order of the inputs, and relocated.
- The relocations in them are `R_AARCH64_ABS64` (an address), `R_AARCH64_ABS32`
  (an offset into another debug section) and `R_AARCH64_PREL32`. A relocation
  against code that is not in the output must give a value that tools take for
  "removed" (GNU ld writes 0, or 1 in `.debug_ranges`).
- `.debug_str` has `SHF_MERGE`. Joining without merging equal strings is
  correct and larger; merging can come later.
- The sections go after the last loaded byte, where `fileTail` in
  `execsymtab.go` puts `.symtab`. No program header changes, so the loaded image
  is the same.
- The same in the dynamic linker (`dynlink.go`, `dynout.go`, whose `write()`
  calls `fileTail`) and in `-r` (`relink.go`), which must pass the sections and
  their relocations on.
- An input section with `SHF_COMPRESSED` is "unsupported" today
  (`linker.go:287`); that stays, as an error that names `-gz`.

### 3.3 Line numbers (stage B)

- A node of the syntax tree has its position (`Node.Pos`, `ast.go:342`): a
  file and a line, no column (`srcPos`, `srcpos.go:20`). A token from a macro
  has the line of the definition and `call` for the use; the line table wants
  the line of the use.
- An instruction of the IR has no position (`Quad`, `ir.go:267`). Recommended:
  a new opcode, a marker quad `IRLine` with the file and the line, that
  `irgen.go` puts before the quads of each statement **only when `-g` is on**.
  `Quad` does not grow, and without `-g` the IR is what it is today.
  Every pass that goes through the quads must know the opcode:
  `frameshare.go:151` lists the opcodes that read and write nothing,
  `deadcode.go` removes quads, and `ir.go:230` (`irOpCount`) counts them.
- The code generator (`elfgen.go`, `genFunc` near line 845) records at a marker
  the offset of the next instruction. Two things move offsets: a function whose
  branches do not reach is generated again (`codeMark`, `rollback`), and
  `peepholeElim` takes instructions out. The records must follow both.
- `objgen.go` (`genCObject`) writes `.debug_line`, `.debug_line_str`,
  `.debug_abbrev`, a `.debug_info` with one unit and one entry for each
  function (name, file, line, first and last address), `.debug_str`, and their
  `.rela.*`. A function in a section of its own (`__attribute__((section))`)
  makes the unit's addresses a list of ranges, in `.debug_rnglists`. Functions
  that are not compiled (`ondemand.go`) have no entry.
- The producer string: "gaston" and the version, not gcc's.

### 3.3a What version 5 means (decision 1)

| Part | In version 5 | Stage |
|---|---|---|
| Unit header of `.debug_info` | version 5, then the unit type (`DW_UT_compile`), the address size, and the offset into `.debug_abbrev`: an order that version 4 does not have | B |
| `.debug_line` | version 5. The header says in which form the directories and the files are listed. Directory 0 is the unit's directory and file 0 is the unit's file, so the first other file is 1 | B |
| Names of files and directories | in `.debug_line_str`, referred to with `DW_FORM_line_strp`, as gcc does | B |
| Other strings | in `.debug_str` with `DW_FORM_strp` | B |
| Addresses | `DW_FORM_addr` with a relocation. Version 5 also has an index form (`DW_FORM_addrx` with `.debug_addr`, and `DW_FORM_strx` with `.debug_str_offsets`); gcc 13 uses those only with `-gsplit-dwarf`, and gaston does not write them | B |
| A unit with code in several sections | `DW_AT_ranges` into `.debug_rnglists`, which replaces `.debug_ranges` | B |
| `.debug_aranges` | still version 2 | B |
| `.debug_frame` | a CIE of version 4 belongs to DWARF 5. Check which version `frameTable` in `asmcfi.go` writes for `.cfi_sections .debug_frame` | C |
| A variable that is in its slot for part of a function | a block with a range, or a location list in `.debug_loclists`, which replaces `.debug_loc` | D |

For the linker (stage A) it means the sections to expect from gcc 13 are
`.debug_info`, `.debug_abbrev`, `.debug_line`, `.debug_line_str`,
`.debug_str`, `.debug_aranges`, `.debug_rnglists`, and with optimization
`.debug_loclists`. `.debug_line_str` has `SHF_MERGE` as `.debug_str` has. All
are handled by the one rule for names that start with `.debug_`.

What version 5 costs against 4: the line table header and the unit header are
longer to write, and there is one more string section. It changes nothing in
the timing plan of sections 6 and 7.

### 3.4 Call frames (stage C)

- The prologue is the same in every function (`callconv.go:308`): `sub sp`,
  then `stp x29, x30, [sp]`, then `x29 = sp`. After it the caller's frame is at
  `x29 + frameSize`, the saved `x29` at `[x29]` and the return address at
  `[x29 + 8]`.
- Two cases differ: a frame aligned to more than 16 (`frame.align`, where the
  entry value of `sp` is in the slot `frame.entrySP`) and a function with a
  variable length array (`frame.hasVLA`). In both `x29` is still the base.
- The encoders exist: `uleb`, `cfiOffset`, `cfiDefOffset` and `frameTable` in
  `asmcfi.go`.

### 3.5 Types and variables (stage D)

- A local is at a fixed offset from the frame base (`frame.offsets`,
  `arm64.go:34`), and so is a parameter after the prologue has stored it. With
  `x29` as `DW_AT_frame_base` the location of each is one `DW_OP_fbreg`.
- Locals that are never needed at the same time share a slot
  (`frameshare.go`; `IRLocal.Born`, `IRLocal.Dies`). The code must stay as it
  is (condition 2), so a variable is described as valid only between the
  addresses of its two quads: a block with a range, or a location list.
- The IR has too little of the type: `IRLocal` has a `TypeKind` and a struct
  tag (`ir.go:313`), and a parameter a `TypeKind` and a pointee. The full type
  is a `CType` (`ast.go:45`) on the declaration. Stage D carries the `CType`,
  or an index into a table of the unit's types, on `IRLocal`, `IRGlobal` and
  the parameters and return type of `IRFunc`.
- `CType` has no field for the name of a typedef, so until one is added a
  variable shows the type the typedef stands for.
- Only types that a described variable or function uses are written. A unit
  includes hundreds of types from headers that it never uses, and writing all
  of them is the usual reason `-g` is slow.

### 3.6 What else changes when it is done

`README.md:80` ("Debugging information"), `design/musl-support-plan.md:520`,
`design/GCC-COMPAT-GAPS.md`, `cmd/constructs/constructs.md` if it lists the
option, and the release notes.

---

## 4. A worktree and a branch

A worktree is a second checkout of the same repository, on its own branch, in
its own directory. master stays where it is and both can build at the same time.

### 4.1 Make it

```sh
cd /home/ubuntu/gaston
git fetch origin
git worktree add -b debug/a-linker ../gaston-debug origin/master
cd ../gaston-debug
```

Branch names: `debug/a-linker`, `debug/b-lines`, `debug/c-frames`,
`debug/d-types`. A later stage starts from `origin/master` after the earlier
one is merged.

### 4.2 Give it what git does not track

A worktree has only tracked files. The sources that the fetch scripts download
and the reference musl that gcc built are not in it. Link them from the main
checkout (tried on 2026-12-29: `go build` and `go run ./cmd/progtest -run
'^sqlite$'` pass in a worktree set up this way):

```sh
ln -s ../gaston/musl musl
ln -s ../gaston/libc-test libc-test
ln -s ../../../gaston/third-party/programs/src third-party/programs/src
ln -s ../../../gaston/third-party/conformance/corpus third-party/conformance/corpus
mkdir -p build
ln -s ../../gaston/build/musl-ref build/musl-ref
ln -s ../../gaston/build/musl-shared-ref build/musl-shared-ref
```

`.gitignore` names these as directories, and a link is not a directory, so git
would list them as untracked. Four lines in `.git/info/exclude` of the main
checkout, which every worktree shares, hide them. They are there on this
machine since 2026-12-29; on another clone add them once:

```
/musl
/libc-test
/third-party/programs/src
/third-party/conformance/corpus
```

The other way is to run `third-party/musl/fetch.sh`,
`third-party/musl/reference.sh`, `third-party/programs/fetch.sh` and
`third-party/conformance/fetch.sh` in the worktree, which downloads everything
again and builds the reference musl with gcc.

Each checkout has its own `build/`, so the harnesses of the two do not write
over each other. They do share the processors: do not measure time in one while
a harness runs in the other.

### 4.3 The timing hook

`ztimelog.go` (section 6) is committed to master (decision 2), so a worktree
made from a master that has it needs nothing more. It is behind the build tag
`timelog`, so a normal build does not contain it.

### 4.4 Work, check, pull request

- Every change to the compiler or the linker brings a program in `testdata/`
  and a test that fails without the change.
- Commit subjects start with the area, as the project's do: `[debug A] linker:
  ...`.
- Before the pull request: `go vet ./...`, `go test .`, and
  `go run ./cmd/checkall -total 8` (14 stages, about 20 minutes). For stages A
  and B also `go run ./cmd/buildsys -shards 4 -j 2 -timeout 60m` (about 42
  minutes): 29 of its packages compile with `-g`, so it is the run that
  exercises the new code. It must end with "0 worse".
- Push the branch and open the pull request against master. GitHub runs 7
  checks; the AMD64 one compares the output of two hosts.

### 4.5 When it is merged

```sh
cd /home/ubuntu/gaston && git pull
rm ../gaston-debug/musl ../gaston-debug/libc-test \
   ../gaston-debug/third-party/programs/src ../gaston-debug/third-party/conformance/corpus \
   ../gaston-debug/build/musl-ref ../gaston-debug/build/musl-shared-ref
git worktree remove --force ../gaston-debug
git branch -d debug/a-linker
git push origin --delete debug/a-linker
```

Remove the links first, as above, so that nothing can follow them into the
main checkout. `--force` is needed when the worktree still has files that git
does not track.

---

## 5. Testing that it is right

| What | How |
|---|---|
| The sections are well formed | Go's `debug/dwarf` and `debug/elf` read them in a test: every unit, every line table to its end. No tool outside the repository is needed. |
| The linker (stage A) | Compile `testdata` programs with `gcc -g -c`, link once with gaston and once with GNU ld, and compare `readelf --debug-dump=decodedline` and `addr2line` for every function. |
| Line numbers (stage B) | For each function of a test program, `addr2line -e prog <address>` names the line of its opening brace; the set of lines with code equals gcc's for the same file. |
| Call frames (stage C) | A program that crashes three calls deep under valgrind prints all three functions. Today it prints one. |
| Variables (stage D) | `gdb -batch -ex 'break f' -ex run -ex 'info locals' -ex 'print *p'` prints what the program stored. Needs gdb. |
| Condition 1 | `go run ./cmd/hostcheck -o before.txt` on master and `-o after.txt` on the branch give the same file. `cmd/progtest` compiles without `-g`, and its results do not change. |
| Condition 2 | For each test program, `objcopy --strip-debug` of the `-g` object has the same `.text`, `.rodata` and `.data` as the object without `-g`. |
| The same on two hosts | Two builds in two directories with the prefix map option give the same bytes. |
| Stripping | `-s`, `-S` and GNU `strip` each leave a program that runs. |

---

## 6. Testing with timing

### 6.1 The hook

`ztimelog.go`, with the build tag `timelog`, makes the compiler start itself
as a child and append one line for each run: wall seconds, user seconds, system
seconds, peak memory in KiB, exit status, directory, arguments, with tabs
between. The harnesses build the compiler with `go build` and give it an
environment of their own, so the tag is passed through `GOFLAGS` and the file
is `build/timelog.tsv` of the checkout:

```sh
rm -f build/timelog.tsv
GOFLAGS=-tags=timelog go run ./cmd/progtest -j 4                              # about 7 minutes
mv build/timelog.tsv build/timing/progtest.tsv
GOFLAGS=-tags=timelog go run ./cmd/buildsys -shards 4 -j 2 -timeout 60m       # about 42 minutes
mv build/timelog.tsv build/timing/buildsys.tsv
```

`cmd/progtest` compiles nothing with `-g`: it measures condition 1.
`cmd/buildsys` compiles 29 of its packages with `-g` (every one that uses
autoconf's default `-g -O2`, and curl with `-g -O0`): it measures the cost.

### 6.2 Totals for each package

```sh
awk -F'\t' '{ n = "(musl)"; if (match($6, /build\/buildsys\/[^\/]+/)) n = substr($6, RSTART+15, RLENGTH-15)
  a = " " $7 " "
  k = (a ~ / -c /) ? "compile" : (a ~ / -(E|S|M|MM) /) ? "preprocess" : (a ~ / -shared /) ? "shared-link" : "link"
  c[n " " k] += $2 + $3; r[n " " k]++ }
  END { for (x in c) printf "%8.1f s  %5d runs  %s\n", c[x], r[x], x }' build/timing/buildsys.tsv | sort -rn | head -30
```

Compare CPU seconds (user plus system), not wall seconds: four packages build
at a time and wall time depends on what else ran.

### 6.3 The numbers of master, 2026-12-29

The logs are `build/timing/timelog-progtest.tsv` and
`build/timing/timelog-buildsys.tsv` in the main checkout. The whole
`cmd/buildsys` run took 42 min 31 s; all compiles 4,120 CPU seconds in 23,112
runs, all links 452 in 10,604, all `-shared` links 4.7 in 257.

Packages that compile with `-g`, where the cost will show:

| Package | Compiles | CPU s | Links | CPU s |
|---|---|---|---|---|
| libunistring | 2,709 | 383.3 | 1,489 | 19.6 |
| coreutils | 1,307 | 252.5 | 1,006 | 50.5 |
| curl | 620 | 215.1 | 110 | 4.2 |
| guile | 676 | 183.8 | 480 | 21.0 |
| m4 | 851 | 132.0 | 648 | 29.0 |
| findutils | 853 | 82.0 | 629 | 23.1 |
| diffutils | 562 | 62.5 | 376 | 15.0 |
| grep | 570 | 56.0 | 386 | 15.5 |
| sed | 466 | 53.2 | 354 | 14.6 |
| tar | 468 | 41.3 | 285 | 12.8 |
| sqlite | 33 | 8.2 | 33 | 0.7 |

OpenSSL (677 s), Perl, CPython, git and BusyBox do not pass `-g`; their
numbers must not move.

Link time matters from stage A on: with `-g` every link copies and relocates
the debug sections of its inputs. coreutils has the most links.

---

## 7. The slowest files, with and without `-g`

These are the seven slowest single compiles of the whole test set. They need
the built trees of `cmd/buildsys` (for `config.h` and the files that the builds
generate), which are in the main checkout:

```sh
go run ./cmd/buildsys -run 'curl|python|perl|libunistring|sqlite|coreutils'   # only if build/buildsys is gone
```

### 7.1 Setup, in the checkout under test

```sh
T=/home/ubuntu/gaston/build/buildsys          # the built trees
mkdir -p build/timing
go build -o build/timing/gaston .             # the compiler under test, without the hook
ln -sfn $T/musl-sysroot build/timing/musl-sysroot
G=$PWD/build/timing/gaston
OUT=$PWD/build/timing/ab.o

ab() {   # ab DIR ARGUMENTS: three compiles with -g0 and three with -g
  local dir=$1; shift
  echo "## $dir ${@: -1}"
  for g in -g0 -g; do
    for i in 1 2 3; do
      ( cd "$T/$dir" && /usr/bin/time -f "%e s wall  %U+%S s cpu  %M KiB  $g" "$G" "$@" $g -o "$OUT" )
    done
    stat -c "  object: %s bytes" "$OUT"
  done
}
```

### 7.2 The seven compiles

The arguments are those of each package's build without the warning options
and the dependency options, which change neither the object nor the time
(checked: the objects have the sizes of the builds' own).

```sh
ab curl/tests/libtest -musl -DHAVE_CONFIG_H -I../../include -I../../lib -I../../src -I. -DDEBUGBUILD -DCURL_STATICLIB -D_GNU_SOURCE -O0 -c libtests.c
ab python -musl -fPIE -fno-strict-overflow -DNDEBUG -fwrapv -std=c11 -fvisibility=hidden -I./Include/internal -I. -I./Include -DTHREAD_STACK_SIZE=0x1000000 -fPIC -c Modules/unicodedata.c
ab python -musl -fPIE -fno-strict-overflow -DNDEBUG -fwrapv -std=c11 -fvisibility=hidden -I./Include/internal -I. -I./Include -DTHREAD_STACK_SIZE=0x1000000 -DPy_BUILD_CORE -c Python/frozen.c
ab perl -musl -fPIE -DPERL_CORE -D_GNU_SOURCE -fwrapv -fno-strict-aliasing -D_LARGEFILE_SOURCE -D_FILE_OFFSET_BITS=64 -D_FORTIFY_SOURCE=2 -std=c99 -O0 -c regcomp.c
ab libunistring/lib -musl -std=gnu23 -DHAVE_CONFIG_H -DNO_XMALLOC -I. -I.. -DIN_LIBUNISTRING -DDEPENDS_ON_LIBICONV=1 -O2 -c uniname/uniname.c
ab sqlite -musl -I. -D_REENTRANT=1 -DSQLITE_THREADSAFE=1 -DSQLITE_OMIT_LOAD_EXTENSION=1 -DSQLITE_ENABLE_MATH_FUNCTIONS -DSQLITE_ENABLE_FTS4 -DSQLITE_ENABLE_FTS5 -DSQLITE_ENABLE_RTREE -DSQLITE_ENABLE_GEOPOLY -DHAVE_FDATASYNC=1 -DHAVE_USLEEP=1 -DHAVE_LOCALTIME_R=1 -DHAVE_GMTIME_R=1 -DHAVE_DECL_STRERROR_R=1 -DHAVE_STRERROR_R=1 -DHAVE_POSIX_FALLOCATE=1 -DHAVE_STDINT_H=1 -DHAVE_INTTYPES_H=1 -O2 -c sqlite3.c
ab coreutils -musl -I. -I./lib -Ilib -Isrc -I./src -O2 -c lib/regex.c
```

The first takes about 55 seconds a compile, so the whole set takes about seven
minutes. Run it on an idle machine (`uptime`) and take the least of the three.

### 7.3 Today: `-g` changes nothing

master `a247fd87`, one compile each, idle machine. `-g0` and `-g` give the same
object and the same time within 2%.

| File | Wall s | CPU s | Peak memory | Object bytes |
|---|---|---|---|---|
| curl `tests/libtest/libtests.c` | 54.5 | 79.7 | 8.9 GiB | 2,743,800 |
| CPython `Modules/unicodedata.c` | 4.0 | 6.4 | 1.6 GiB | 1,163,784 |
| CPython `Python/frozen.c` | 2.8 | 4.4 | 1.0 GiB | 412,568 |
| Perl `regcomp.c` | 2.4 | 3.4 | 0.7 GiB | 2,424,392 |
| libunistring `uniname/uniname.c` | 2.5 | 3.4 | 1.3 GiB | 892,504 |
| SQLite `sqlite3.c` | 2.5 | 3.3 | 0.7 GiB | 2,980,144 |
| coreutils `lib/regex.c` | 1.8 | 3.0 | 0.25 GiB | 202,048 |

### 7.4 What `-g` costs gcc

The same commands with the reference compiler
(`build/musl-ref/sysroot/bin/musl-gcc`, gcc 13.3, without `-musl`, with `-O0 -w`
at the end), one compile each:

| File | `-g0` s | `-g` s | Time | Object `-g0` | Object `-g` | Size |
|---|---|---|---|---|---|---|
| curl `libtests.c` | 6.34 | 6.41 | +1% | 1,901,304 | 2,449,152 | +29% |
| CPython `unicodedata.c` | 0.76 | 0.78 | +3% | 1,145,888 | 1,201,680 | +5% |
| CPython `frozen.c` | 0.37 | 0.37 | 0% | 412,272 | 431,560 | +5% |
| Perl `regcomp.c` | 1.39 | 1.45 | +4% | 2,008,280 | 2,425,472 | +21% |
| SQLite `sqlite3.c` | 5.48 | 5.93 | +8% | 2,256,648 | 4,167,720 | +85% |
| coreutils `regex.c` | 0.45 | 0.47 | +4% | 135,328 | 263,600 | +95% |

`uniname.c` is not in the table: gcc 13 does not know `-std=gnu23`.

### 7.5 What to hold the work to

Proposed, to be agreed before stage B:

- **Without `-g`:** the objects of section 7.2 are the same bytes as master's,
  and each time is within 2% of section 7.3.
- **With `-g`, stage B (lines):** at most 5% more time on each file.
- **With `-g`, stage D (types and variables):** at most 10% more time on each
  file, which is about what gcc pays on the worst of them.
- **Memory:** `libtests.c` already needs 8.9 GiB on a host with 30 GiB (gcc: 1.2 GiB). A marker
  for each statement adds quads; its peak must not grow by more than 5%.
- **Links:** the link CPU seconds of coreutils (50.5 today) are reported with
  each stage from A on. There is no number to hold it to yet, since no link has
  carried debug sections.

Report for each stage: the table of 7.3 again with a `-g` column, the package
totals of 6.3 again, and the size of `src/ls` of coreutils and of the `sqlite3`
shell with and without `-g`.

---

## 8. Open questions

1. What `-gdwarf-2`, `-gdwarf-3` and `-gdwarf-4` do, now that gaston writes
   version 5 only: an error, or version 5 with a note. `-gdwarf-5` and plain
   `-g` are the same.
2. Whether a typedef's name gets a field in `CType` in stage D or later.
3. Whether `.debug_str` and `.debug_line_str` are merged in stage A or when
   sizes are measured.
4. Whether the commands of section 7 become a script under `cmd/`, so that
   they are run and not pasted.
5. The limits of section 7.5.
