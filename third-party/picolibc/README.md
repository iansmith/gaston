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
