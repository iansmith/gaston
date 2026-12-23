/* tmpnam, unlink through remove, and getc and putc on the standard streams.
 * fopen is left out: gaston does not yet lay out its FILE correctly. */
typedef struct __file FILE;
extern FILE *stdin;
extern FILE *stdout;
extern char *tmpnam(char *s);
extern int open(const char *path, int flags, int mode);
extern int close(int fd);
extern int remove(const char *path);
extern int getc(FILE *f);
extern int putc(int c, FILE *f);
extern int printf(const char *fmt, ...);
extern int errno;

int main(void) {
    char name[64];
    int fd, c, gone, again;

    if (tmpnam(name) == 0) return 1;
    fd = open(name, 1 | 64, 420); /* O_WRONLY | O_CREAT, 0644 */
    if (fd < 0) return 2;
    close(fd);
    gone = remove(name);
    again = remove(name);
    printf("%d %d %d\n", gone, again, errno);

    while ((c = getc(stdin)) != -1)
        putc(c, stdout);
    return 0;
}
