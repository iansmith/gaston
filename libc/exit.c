/* exit — run the atexit handlers, flush the streams, end the process.
 *
 * picolibc's exit.c leaves stdio alone because tinystdio registers nothing to
 * run at exit, so buffered output was lost. Files still open are flushed first,
 * newest first, then stdout. This definition comes before picolibc's in the
 * archive.
 */

struct __file;
extern struct __file *stdout;
extern int fflush(struct __file *);
extern void __bufio_flush_open(void);
extern void __call_exitprocs(int code, void *dso);
extern void _exit(int code);

void exit(int code) {
    __call_exitprocs(code, 0);
    __bufio_flush_open();
    fflush(stdout);
    _exit(code);
}
