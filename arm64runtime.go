// arm64runtime.go — A64 code of the routines that the linker supplies to a
// program of the default runtime: sbrk, the system calls, setjmp, the calls of
// the constructors and destructors, and the environment.
package main

// sbrkGlobalName is the synthetic BSS global for sbrk's current program break.
const sbrkGlobalName = "sbrk_cur_brk"

// emitSbrkFn emits sbrk(X0 = increment) → X0 = old_break or (void*)-1.
//
// Uses the Linux brk syscall (214 on ARM64).  On the first call
// (sbrk_cur_brk == 0), discovers the current break via brk(0).
//
// Register plan:
//   X19 = increment (saved)
//   X20 = &sbrk_cur_brk
//   X21 = old_brk
func (g *elfGen) emitSbrkFn() {
	cb := g.cb
	cb.defineLabel("sbrk")
	cb.defineLabel("__sys_sbrk")

	// Prologue.
	cb.emit(encSUBimm(regSP, regSP, 48))
	cb.emit(encSTP(regFP, regLR, regSP, 0))
	cb.emit(encSTP(regX19, regX20, regSP, 16))
	cb.emit(encSTP(regX21, 22, regSP, 32))
	cb.emit(encADDimm(regFP, regSP, 0))

	cb.emit(encMOVreg(regX19, regX0)) // X19 = increment

	cb.emitAddr(regX20, addrOfGlobal, sbrkGlobalName)

	// X21 = *X20 = cur_brk
	cb.emit(encLDRuoff(regX21, regX20, 0))
	cb.emitCBNZ(regX21, "sbrk_have_brk")

	// First call: brk(0) → discover current break.
	cb.emit(encMOVZ(regX0, 0, 0))
	cb.emitMOVimm(regX8, 214)
	cb.emit(encSVC(0))
	cb.emitCBNZ(regX0, "sbrk_init_ok")
	// failure
	cb.emit(encMOVN(regX0, 0, 0)) // X0 = -1
	cb.emitB("sbrk_epilogue")

	cb.defineLabel("sbrk_init_ok")
	cb.emit(encMOVreg(regX21, regX0))       // X21 = discovered break
	cb.emit(encSTRuoff(regX21, regX20, 0))  // store it

	cb.defineLabel("sbrk_have_brk")
	// if (increment == 0) return cur_brk
	cb.emit(encMOVreg(regX0, regX21))       // X0 = cur_brk (return value)
	cb.emitCBZ(regX19, "sbrk_epilogue")

	// new_brk = cur_brk + increment
	cb.emit(encADDreg(regX0, regX21, regX19)) // X0 = new_brk (arg to brk)
	cb.emitMOVimm(regX8, 214)
	cb.emit(encSVC(0))
	// X0 = actual new break.  On Linux, if brk fails it returns the old break.
	// Success: X0 >= X21 + X19.
	cb.emit(encADDreg(regX1, regX21, regX19)) // X1 = requested new_brk
	cb.emit(encCMPreg(regX0, regX1))           // cmp X0, X1
	cb.emitBcond(condGE, "sbrk_ok")            // if actual >= requested, OK

	// failure: return -1
	cb.emit(encMOVN(regX0, 0, 0))
	cb.emitB("sbrk_epilogue")

	cb.defineLabel("sbrk_ok")
	cb.emit(encSTRuoff(regX0, regX20, 0))    // update sbrk_cur_brk = actual
	cb.emit(encMOVreg(regX0, regX21))        // return old_brk

	cb.defineLabel("sbrk_epilogue")
	cb.emit(encLDP(regX21, 22, regSP, 32))
	cb.emit(encLDP(regX19, regX20, regSP, 16))
	cb.emit(encLDP(regFP, regLR, regSP, 0))
	cb.emit(encADDimm(regSP, regSP, 48))
	cb.emit(encRET())
}

// emitPosixSyscalls emits thin wrappers for the POSIX syscalls that picolibc
// needs: read, write, open, close, lseek, the process calls _exit, getpid and
// kill, and the raw openat and unlinkat that libc/open.c and libc/unlink.c
// turn into the errno-setting functions.  read, write, close, lseek and kill
// also answer to __sys_ names: libc/read.c and its siblings define the
// errno-setting functions over those, and take the plain names' place in a link
// with libgastonc.a.  Each is a leaf function that loads
// the syscall number into X8 and executes SVC #0.  Arguments are already in
// X0-X2 per the AAPCS64 calling convention, matching the Linux syscall ABI.
func (g *elfGen) emitPosixSyscalls() {
	cb := g.cb

	// ssize_t read(int fd, void *buf, size_t count)  — syscall 63
	cb.defineLabel("read")
	cb.defineLabel("__sys_read")
	cb.emitMOVimm(regX8, 63)
	cb.emit(encSVC(0))
	cb.emit(encRET())

	// ssize_t write(int fd, const void *buf, size_t count)  — syscall 64
	cb.defineLabel("write")
	cb.defineLabel("__sys_write")
	cb.emitMOVimm(regX8, 64)
	cb.emit(encSVC(0))
	cb.emit(encRET())

	// int open(const char *pathname, int flags, int mode)  — syscall 56
	cb.defineLabel("open")
	// ARM64 Linux uses openat (56) with AT_FDCWD=-100 in X0, path in X1.
	// But glibc's open() wrapper uses openat internally.  For simplicity,
	// ARM64 Linux doesn't have a plain "open" syscall — it only has openat (56).
	// open(path, flags, mode) = openat(AT_FDCWD, path, flags, mode)
	cb.emit(encMOVreg(regX3, regX2))  // mode → X3
	cb.emit(encMOVreg(regX2, regX1))  // flags → X2
	cb.emit(encMOVreg(regX1, regX0))  // pathname → X1
	cb.emitMOVimm(regX0, 0)           // AT_FDCWD = -100
	cb.emit(encSUBimm(regX0, regX0, 100))
	cb.emitMOVimm(regX8, 56)          // openat
	cb.emit(encSVC(0))
	cb.emit(encRET())

	// int close(int fd)  — syscall 57
	cb.defineLabel("close")
	cb.defineLabel("__sys_close")
	cb.emitMOVimm(regX8, 57)
	cb.emit(encSVC(0))
	cb.emit(encRET())

	// off_t lseek(int fd, off_t offset, int whence)  — syscall 62
	cb.defineLabel("lseek")
	cb.defineLabel("__sys_lseek")
	cb.emitMOVimm(regX8, 62)
	cb.emit(encSVC(0))
	cb.emit(encRET())

	// void _exit(int status)  — exit_group (94): end every thread, run nothing
	cb.defineLabel("_exit")
	cb.emitMOVimm(regX8, 94)
	cb.emit(encSVC(0))

	// long __sys_call(long number, long a, b, c, d, e, f) — any other call, for
	// the wrappers in libc/.
	cb.defineLabel("__sys_call")
	cb.emit(encMOVreg(regX8, regX0))
	for r := regX0; r < regX0+6; r++ {
		cb.emit(encMOVreg(r, r+1))
	}
	cb.emit(encSVC(0))
	cb.emit(encRET())

	for _, sc := range []struct {
		name string
		num  int64
	}{
		{"getpid", 172},
		{"kill", 129},
		{"__sys_openat", 56},
		{"__sys_unlinkat", 35},
		{"__sys_ioctl", 29},
	} {
		cb.defineLabel(sc.name)
		if sc.name == "kill" {
			cb.defineLabel("__sys_kill")
		}
		cb.emitMOVimm(regX8, sc.num)
		cb.emit(encSVC(0))
		cb.emit(encRET())
	}
}

// emitSetjmpFns emits setjmp and longjmp as inline ARM64 machine code.
//
// The jmp_buf layout matches picolibc's AArch64 definition (_JBLEN=22, _JBTYPE=long long,
// total 176 bytes).  Only integer callee-saved registers are saved; D8–D15 (slots 13–21)
// are reserved but not written because gaston-compiled code never keeps live values in
// those registers across function call boundaries.
//
// Offset layout (each slot is 8 bytes):
//   0: X19   8: X20   16: X21   24: X22   32: X23   40: X24
//  48: X25  56: X26   64: X27   72: X28   80: X29   88: X30/LR
//  96: SP
//
// See also: libc/setjmp_arm64.s — the canonical Plan 9 assembly source for this code.
func (g *elfGen) emitSetjmpFns() {
	cb := g.cb

	// setjmp(jmp_buf *env) → int
	// X0 = env pointer on entry; returns 0.
	cb.defineLabel("setjmp")
	cb.emit(encSTP(19, 20, regX0, 0))           // STP X19,X20,[X0,#0]
	cb.emit(encSTP(21, 22, regX0, 16))           // STP X21,X22,[X0,#16]
	cb.emit(encSTP(23, 24, regX0, 32))           // STP X23,X24,[X0,#32]
	cb.emit(encSTP(25, 26, regX0, 48))           // STP X25,X26,[X0,#48]
	cb.emit(encSTP(27, 28, regX0, 64))           // STP X27,X28,[X0,#64]
	cb.emit(encSTP(regFP, regLR, regX0, 80))     // STP X29,X30,[X0,#80] (FP, LR)
	cb.emit(encADDimm(regX1, regSP, 0))          // MOV X1, SP  (ADD X1, SP, #0)
	cb.emit(encSTRuoff(regX1, regX0, 96))        // STR X1,[X0,#96]  (save SP)
	cb.emitMOVimm(regX0, 0)                      // MOV X0, #0  (return 0)
	cb.emit(encRET())

	// longjmp(jmp_buf *env, int val)
	// X0 = env pointer, X1 = val; restores state and returns to setjmp caller.
	// If val == 0, returns 1 instead (setjmp must not return 0 on the longjmp path).
	cb.defineLabel("longjmp")
	cb.emit(encMOVreg(regX3, regX0))             // MOV X3, X0  (save env ptr)
	cb.emit(encMOVreg(regX2, regX1))             // MOV X2, X1  (save val)
	cb.emit(encLDP(19, 20, regX3, 0))            // LDP X19,X20,[X3,#0]
	cb.emit(encLDP(21, 22, regX3, 16))           // LDP X21,X22,[X3,#16]
	cb.emit(encLDP(23, 24, regX3, 32))           // LDP X23,X24,[X3,#32]
	cb.emit(encLDP(25, 26, regX3, 48))           // LDP X25,X26,[X3,#48]
	cb.emit(encLDP(27, 28, regX3, 64))           // LDP X27,X28,[X3,#64]
	cb.emit(encLDP(regFP, regLR, regX3, 80))     // LDP X29,X30,[X3,#80] (FP, LR)
	cb.emit(encLDRuoff(regX1, regX3, 96))        // LDR X1,[X3,#96]
	cb.emit(encADDimm(regSP, regX1, 0))          // MOV SP, X1  (ADD SP, X1, #0)
	// CBNZ X2, +2: if val != 0, skip the "use 1" instruction.
	// imm19=2 means jump 2 words forward (target is the MOV X0, X2 after the MOVZ).
	cb.emit(encCBNZ(regX2, 2))                   // CBNZ X2, done
	cb.emitMOVimm(regX2, 1)                      // MOV X2, #1  (val was 0; substitute 1)
	// done:
	cb.emit(encMOVreg(regX0, regX2))             // MOV X0, X2  (return val)
	cb.emit(encRET())
}

// emitInitArrays emits, for _start, the calls of the functions in
// .preinit_array and .init_array. It uses X19 and X20, which _start has no
// caller to preserve for.
func emitInitArrays(cb *codeBuilder) {
	for _, array := range []string{"__preinit_array", "__init_array"} {
		next, done := array+"_next", array+"_done"
		cb.emitAddr(regX19, addrOfGlobal, array+"_start")
		cb.emitAddr(regX20, addrOfGlobal, array+"_end")
		cb.defineLabel(next)
		cb.emit(encCMPreg(regX19, regX20))
		cb.emitBcond(condHS, done)
		cb.emit(encLDRuoff(regX9, regX19, 0))
		cb.emit(encADDimm(regX19, regX19, 8))
		cb.emit(encBLR(regX9))
		cb.emitB(next)
		cb.defineLabel(done)
	}
}

// emitExitFini emits __libc_exit_fini, which calls the functions in
// .fini_array from the last to the first, and the stand-in for exit, which
// calls it and ends the process with the status in X0.
func emitExitFini(cb *codeBuilder) {
	cb.defineLabel(noExit)
	cb.emit(encMOVreg(regX19, regX0))
	cb.emitBL(exitFini)
	cb.emit(encMOVreg(regX0, regX19))
	cb.emitB("_exit")

	cb.defineLabel(exitFini)
	cb.emit(encSUBimm(regSP, regSP, 32))
	cb.emit(encSTP(regFP, regLR, regSP, 0))
	cb.emit(encSTP(regX19, regX20, regSP, 16))
	cb.emit(encADDimm(regFP, regSP, 0))
	cb.emitAddr(regX19, addrOfGlobal, "__fini_array_end")
	cb.emitAddr(regX20, addrOfGlobal, "__fini_array_start")
	cb.defineLabel("__fini_array_next")
	cb.emit(encCMPreg(regX19, regX20))
	cb.emitBcond(condLS, "__fini_array_done")
	cb.emit(encSUBimm(regX19, regX19, 8))
	cb.emit(encLDRuoff(regX9, regX19, 0))
	cb.emit(encBLR(regX9))
	cb.emitB("__fini_array_next")
	cb.defineLabel("__fini_array_done")
	cb.emit(encLDP(regX19, regX20, regSP, 16))
	cb.emit(encLDP(regFP, regLR, regSP, 0))
	cb.emit(encADDimm(regSP, regSP, 32))
	cb.emit(encRET())
}

// emitEnvp sets a register to the address of the environment: SP points at
// argc, which argv and its null pointer follow. It uses x9.
func emitEnvp(cb *codeBuilder, rd int) {
	cb.emit(encLDRuoff(regX9, regSP, 0))
	cb.emit(encLSLimm(regX9, regX9, 3))
	cb.emit(encADDimm(rd, regSP, 16))
	cb.emit(encADDreg(rd, rd, regX9))
}

// emitPicolibcRuntime emits the runtime that every non-musl link gets: _start,
// sbrk, the POSIX syscall wrappers and setjmp/longjmp.
//
// These programs have a single thread, so its thread-local storage can be the
// template itself, which lies in writable memory. With setTP, _start loads the
// thread pointer that puts it there, the address named tpGlobalName. With
// lseFlag it sets the flag of lseatomics.go. With setEnviron it stores the
// address of the kernel's environment in environ (environ.go), before the
// constructors run.
func emitPicolibcRuntime(setTP, lseFlag, setEnviron bool) *codeBuilder {
	// The code refers to two addresses that the linker fills in after layout
	// (resolveAddrs): sbrk's current-break pointer sbrk_cur_brk, which lives
	// in BSS, and the thread pointer.
	cb := newCodeBuilder(nil)
	gen := &elfGen{
		cb:            cb,
		pendingParams: make([]paramArg, 0, 8),
		isGlobalPtr:   make(map[string]bool),
		funcRetType:   make(map[string]TypeKind),
	}

	// _start: environ = envp; __posix_stdio_init(); the constructors
	// (initfini.go); exit(main(argc, argv, envp)). At entry SP points at argc,
	// followed by the argv pointers, their null and the environment's.
	cb.defineLabel("_start")
	if lseFlag {
		emitLSEInit(cb)
	}
	if setTP {
		cb.emitAddr(regX9, addrOfGlobal, tpGlobalName)
		cb.emit(encMSRTPIDR(regX9))
	}
	if setEnviron {
		emitEnvp(cb, regX10)
		cb.emitAddr(regX9, addrOfGlobal, "environ")
		cb.emit(encSTRuoff(regX10, regX9, 0))
	}
	cb.emitBL("__posix_stdio_init")
	emitInitArrays(cb)
	emitEnvp(cb, regX2)
	cb.emit(encLDRuoff(regX0, regSP, 0))
	cb.emit(encADDimm(regX1, regSP, 8))
	cb.emitBL("main")
	cb.emitBL("exit")
	// Stands in for __posix_stdio_init in a link without the archive.
	cb.defineLabel(noStdioInit)
	cb.emit(encRET())
	emitExitFini(cb)

	gen.emitSbrkFn()
	gen.emitPosixSyscalls()
	gen.emitSetjmpFns()
	return cb
}

// emitStart is the entry point of an executable: that of muslprims.go, and in
// X1 the address of the dynamic section, which that of a static executable that
// is loaded anywhere passes on to the code that relocates it.
func (l *dynLinker) emitStart(cb *codeBuilder) {
	if l.lseFlag != nil {
		emitLSEInit(cb)
	}
	cb.emit(encMOVZ(regFP, 0, 0))
	cb.emit(encMOVZ(regLR, 0, 0))
	cb.emit(encADDimm(regX0, regSP, 0))
	cb.emitAddr(regX1, addrOfGlobal, "_DYNAMIC")
	cb.emit(encANDimmAlign16(regSP, regX0))
	cb.emitB(muslStartC)
}

// emitLSELibInit sets the flag by way of getauxval, if the program has it.
// getauxval's address is in the GOT.
func emitLSELibInit(cb *codeBuilder) {
	done := primLabel(lseInit, "done")
	cb.emitAddr(regX9, addrOfGlobal, "GOT:getauxval")
	cb.emit(encLDRuoff(regX9, regX9, 0))
	cb.emitCBZ(regX9, done)
	cb.emit(encSTPpre(regFP, regLR, regSP, -16))
	cb.emit(encMOVZ(regX0, auxHWCAP, 0))
	cb.emit(encBLR(regX9))
	cb.emit(encUBFM(regX0, regX0, hwcapAtomicsBit, hwcapAtomicsBit))
	cb.emitAddr(regX9, addrOfGlobal, lseFlagName)
	cb.emit(encSTRBuoff(regX0, regX9, 0))
	cb.emit(encLDPpost(regFP, regLR, regSP, 16))
	cb.defineLabel(done)
	cb.emit(encRET())
}
