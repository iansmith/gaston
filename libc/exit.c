/* exit — run the atexit handlers, flush stdout, end the process.
 *
 * picolibc's exit.c leaves stdio alone because tinystdio registers nothing to
 * run at exit, so a partial line in stdout's buffer was lost. tinystdio keeps
 * no list of open streams: a file opened with fopen is flushed only by fclose
 * or fflush. This definition comes before picolibc's in the archive.
 */

struct __file;
extern struct __file *stdout;
extern int fflush(struct __file *);
extern void __call_exitprocs(int code, void *dso);
extern void _exit(int code);

void exit(int code) {
    __call_exitprocs(code, 0);
    fflush(stdout);
    _exit(code);
}
