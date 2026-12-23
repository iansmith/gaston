/* stderr is its own unbuffered stream on fd 2. stdout is fully buffered when
 * fd 1 is not a terminal and line buffered when it is, so what the two print
 * arrives in the same order as under gcc. */
typedef struct _IO_FILE FILE;
extern FILE *stdout, *stderr;
extern int printf(const char *fmt, ...);
extern int fprintf(FILE *f, const char *fmt, ...);
extern int fputs(const char *s, FILE *f);
extern int fputc(int c, FILE *f);
extern int putchar(int c);
extern int puts(const char *s);
extern int fflush(FILE *f);

int main(void) {
    if (stderr == stdout) return 1;
    printf("out 1\n");
    fprintf(stderr, "err %d\n", 1);
    puts("out 2");
    fputs("err ", stderr);
    fputc('2', stderr);
    fputc('\n', stderr);
    printf("out ");
    fflush(stdout);
    fprintf(stderr, "err 3\n");
    printf("3\n");
    putchar('4');
    putchar('\n');
    fputs("err without newline", stderr);
    return 0;
}
