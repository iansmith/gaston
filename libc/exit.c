/* exit — run the atexit handlers and the destructors, flush the streams, end
 * the process.
 *
 * picolibc's exit.c leaves stdio alone because tinystdio registers nothing to
 * run at exit, so buffered output was lost. Files still open are flushed first,
 * newest first, then stdout. This definition comes before picolibc's in the
 * archive.
 *
 * __libc_exit_fini is the linker's routine that calls the functions in
 * .fini_array, the last one first (initfini.go). The order is musl's: what
 * atexit registered, then the destructors, then the streams.
 */

struct __file;
extern struct __file *stdout;
extern int fflush(struct __file *);
extern void __bufio_flush_open(void);
extern void __call_exitprocs(int code, void *dso);
extern void __libc_exit_fini(void);
extern void _exit(int code);

void exit(int code) {
    __call_exitprocs(code, 0);
    __libc_exit_fini();
    __bufio_flush_open();
    fflush(stdout);
    _exit(code);
}
