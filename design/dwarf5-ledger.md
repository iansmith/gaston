# DWARF 5: decisions taken without asking

The work of adding debug information for gdb and lldb was done autonomously
(2027-01-01). Each entry is a question that would have gone to Ian, the answer
that was chosen, and why. What was decided before the work began is not
repeated: DWARF version 5 and no other (2026-12-29), and the stages A to E of
the plan that was accepted.

The stages: A, the linkers keep debug sections. B, lines and functions.
C, call frames. D, types and variables. E, the assembler and the levels of `-g`.

| # | Stage | Question | Answer | Why |
|---|---|---|---|---|
| 1 | all | Where does the work happen? | In the worktree `~/.t3/worktrees/gaston/dwarf5`, one branch a stage, `dwarf5/stage-…`. The primary checkout stays on master and is not touched. | Asked for. |
| 2 | all | Are gdb, lldb and LLVM's tools installed on the Linux host? | Yes: `apt-get install gdb lldb llvm lld`. | Structure tests cannot say that a debugger works. lldb on Linux also reads programs for macOS without running them, so most of the Mac side is checked before a Mac sees it. |
| 3 | all | May the pull requests be merged? | Yes, each after CI is green and after the simplify and code-review passes, at most two rounds. If the second round finds something significant it is fixed and the work stops there for a talk. | The standing permission given in this thread for the macOS tickets, with the same limits. |
| 4 | A | The plan makes a compressed input (`gcc -gz`) an error that names `-gz`. Is it one? | No. The sections are read, and written without compression. | Such an object links today, because its debug sections are dropped. An error would break a link that works, and Go's reader decompresses anyway. |
| 5 | A | Are equal strings merged, and section groups (`gcc -g3`) kept once? | No. | The result is right and only larger. To be measured when whole packages are built with `-g`. |
| 6 | A | What happens to a debug relocation against something that has no address? | The value is 0, and the link does not fail. | Debug information must not break a program that links without it. |
| 7 | A | An object for macOS has no relocations between its debug sections. How can the linker join two of them? | It reads the information as far as it must to find the distances, and moves them (`macldwarf.go`). | The other way, Apple's debug map, needs the object files to stay, and a `gaston -g hello.c -o hello` never has any. Relocations of gaston's own invention would make its objects unreadable for Apple's linker, `dsymutil` and lldb. |
| 8 | A | What if an object's debug information cannot be read? | That object goes without, with a warning. The link succeeds. | As 6. |
| 9 | A | Are clang's indexes of names (`__debug_names`, `__apple_names`) and macros kept? | No. | Joining indexes means building new ones. lldb makes its own where there is none. |
| 10 | A | Is the segment `__DWARF` mapped into memory? | Yes, read-only. | dyld refuses a segment that is larger in the file than in memory. A page that nothing reads is never loaded. |
| 11 | A | On macOS the load commands grow by the new segment, so the code begins at another address. Does that break "the machine code is the same"? | No. It is the same instructions in each object; in the program their distances to data differ, as with Apple's linker for any added section. | There is no place for a load command that moves nothing. |
| 12 | A | A weak variable is defined in two files for macOS. Which one does a debugger see? | The one that the program uses, in both files. Of two functions, each file keeps its own code. | A debugger that shows the copy nothing uses shows a wrong value. Code that nothing calls is described with its own length. |
| 13 | A | An optimizing GCC for macOS writes expressions that name another entry (`DW_OP_implicit_pointer`), which would have to be moved too. Does the linker read expressions? | No. A variable of that kind may be shown wrong. | clang writes none for C, gaston neither, and there is no such GCC here to test with. |
| 14 | A | The second review found seven more things. Is one of them significant, so that the work stops for a talk? | No. Two are limits of a Mach-O file (255 sections, 4 GiB) that no program here comes near; the others are about compilers and tools that write what gcc 13 and clang 18 do not. All seven are fixed. | None gives a wrong program, and none a wrong answer of a debugger for an object that the tests' compilers make. |
| 15 | B | Which line does a debugger show for the code of a macro? | The line in the program that uses it, not the one of the `#define`. | gcc and clang do so, and a debugger that jumps to a header in the middle of a statement is no help. |
| 16 | B | Does the closing brace of a function have code of its own, so that a breakpoint there works? | Yes, the epilogue of every return. | As with gcc. Without it a breakpoint on the brace went to the next function in the file. |
| 17 | B | Has the jump at the end of a loop's body or of an `if` branch a line? | No, unless the program has it (`break`, `continue`, `goto`). | On the line of the statement's head it would take the debugger back there for no reason; the steps are now those of gcc's code. |
| 18 | B | What is the name of the source in the debug information? | As in the command, with the working directory beside it. `-fdebug-prefix-map` and `-ffile-prefix-map` change both. No time, user or host name is written. | As gcc. Two builds of the same files in the same directory are the same bytes, and with a map also in two directories. |
| 19 | B | Which of `-g`, `-g0`, `-g1`, `-g3`, `-ggdb`, `-gdwarf-5` counts if there are several? | The last level. `-g1` and `-g3` are `-g` for now. `-gz` and `-gno-...` alone ask for nothing. | As gcc. The plan leaves the levels for stage E. |
| 20 | B | Have the routines that gaston adds to a program itself (division of complex numbers, what registers destructors on macOS) an entry? | No. | There is no source to show; a debugger steps over them. |
| 21 | B | How much does `-g` cost? | sqlite (a 9 MB file): 1.3% more time, 19% larger object. The limit of the plan was 5% of time. Without `-g` the object is the same bytes and takes the same time. | Measured on 2027-01-01, seven runs each. |
| 22 | B | Is the name of the symbol in the debug information where it is not the function's, as of a nested function (`f.3`) or of the local copy of an inline one (`f.inline`)? | Only if an asm label gave it. | As gcc. gdb takes that name for the only one, so `break f` would find nothing. With an asm label gdb has this fault with gcc's objects too. |
| 23 | B | Of which line is the jump at the end of a condition? | Of the condition's. | `do` and `while` of one loop are on two lines, and a debugger went back to the `do` after each test. |
| 24 | B | Is a finding of the second review significant, so that the work stops for a talk? | Yes: with `-ffile-prefix-map`, which the stage added, a file that has `#include __FILE__` did not compile. Two more were wrong steps of a debugger, and one was the name of a preprocessed file. All four are fixed and have tests, and the pull request is not merged. | The limit set for reviews. |
| 25 | B | May the stage change the Mac job of CI? | Yes: its last step prints again what the failed tests said. | The log is longer than what its readers show, and lldb runs only there. |
| 26 | B | How are the name and the directory of the source written, if not as gcc writes them? | As strings of `.debug_str`, on both systems. | gcc's form for them (`DW_FORM_line_strp`) is one that Apple's linker does not know: it takes the name for missing and crashes. |
| 27 | all | May #192 be merged after the significant finding of its second review, and the work go on with the stages C to E? | Yes, said by Ian on 2027-01-01. | Asked. |
| 28 | C | Is the table of call frames written on Linux without `-g`, as gcc does for C++ and some systems do for all code? | No. | Without `-g` nothing may change, and no C program needs it to run. |
| 29 | C | Is it `.debug_frame` or `.eh_frame`? | `.debug_frame`, version 4, which is not loaded. | The plan. `.eh_frame` would be in memory and change the addresses of the program. |
| 30 | C | Is it written for macOS too? | No. | `__eh_frame` is there already, for every function and with the same steps, also without `-g`. |
| 31 | C | Have the routines that gaston adds to an object an entry? | Yes, though none in the tables of functions and lines. The runtime that its linker adds has none. | A debugger has to get through them to the caller. |
| 32 | C | In the last instructions of `__builtin_longjmp` and of a `goto` out of a nested function, X29 is that of another frame already. Is that said? | No, the comment of `funcframe.go` says so. | It is wrong for macOS too, at three instructions that nobody stops at, and the fix would change the objects for macOS without `-g`. |
