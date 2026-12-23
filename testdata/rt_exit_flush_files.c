/* Streams still open at exit are flushed after the atexit handlers, newest
 * first and stdout last. Every stream here ends up on the process's stdout, so
 * anything left in a buffer is missing from the output. */
typedef struct _IO_FILE FILE;
extern int printf(const char *fmt, ...);
extern int fputs(const char *s, FILE *f);
extern int fclose(FILE *f);
extern FILE *fopen(const char *path, const char *mode);
extern FILE *fdopen(int fd, const char *mode);
extern int atexit(void (*fn)(void));

static FILE *a;

static void last(void) { fputs("atexit\n", a); }

int main(void) {
    FILE *b, *c, *d;
    a = fopen("/dev/stdout", "w");
    b = fopen("/dev/stdout", "w");
    c = fdopen(1, "w");
    d = fopen("/dev/stdout", "w");
    if (!a || !b || !c || !d) return 1;
    atexit(last);
    printf("stdout\n");
    fputs("a\n", a);
    fputs("b\n", b);
    fputs("c\n", c);
    fputs("d\n", d);
    /* Leave the middle of the list, then the head of it. */
    if (fclose(b) != 0) return 2;
    if (fclose(d) != 0) return 3;
    return 0;
}
